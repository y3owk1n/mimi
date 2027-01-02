//
//  window.m
//  mimi
//

#import "mimi.h"
#import "mimi_log.h"

#import <Cocoa/Cocoa.h>
#import <CoreGraphics/CoreGraphics.h>
#import <stdatomic.h>

extern AXError _AXUIElementGetWindow(AXUIElementRef element, CGWindowID *out);

/// Process identifiers of every process owning an on-screen, layer-0 window,
/// in ascending order. This is the source of the applications to enumerate, so
/// it is deliberately fetched fresh on every call.
static NSArray<NSNumber *> *mimiOnScreenWindowOwnerPIDs(void) {
	CFArrayRef windowList = CGWindowListCopyWindowInfo(
	    kCGWindowListOptionOnScreenOnly | kCGWindowListExcludeDesktopElements, kCGNullWindowID);
	if (!windowList)
		return @[];

	NSMutableSet<NSNumber *> *pids = [NSMutableSet set];
	CFIndex count = CFArrayGetCount(windowList);
	for (CFIndex i = 0; i < count; i++) {
		CFDictionaryRef info = CFArrayGetValueAtIndex(windowList, i);
		if (!info)
			continue;

		CFNumberRef layerRef = CFDictionaryGetValue(info, kCGWindowLayer);
		if (!layerRef)
			continue;

		int layer = 0;
		if (!CFNumberGetValue(layerRef, kCFNumberIntType, &layer) || layer != 0)
			continue;

		CFNumberRef pidRef = CFDictionaryGetValue(info, kCGWindowOwnerPID);
		if (!pidRef)
			continue;

		int pid = 0;
		if (!CFNumberGetValue(pidRef, kCFNumberIntType, &pid) || pid <= 0)
			continue;

		[pids addObject:@(pid)];
	}

	CFRelease(windowList);
	return [pids.allObjects sortedArrayUsingSelector:@selector(compare:)];
}

void *MimiGetFrontmostWindow(void) {
	@autoreleasepool {
		AXUIElementRef focusedApp = (AXUIElementRef)MimiGetFocusedApplication();
		AXUIElementRef appRef = focusedApp;
		bool shouldReleaseAppRef = false;

		if (!appRef) {
			// Last resort only. NSWorkspace answers this out of state it
			// refreshes from the main thread's run loop, which neither the CLI
			// nor an action-serving daemon thread pumps, so it can name an
			// application that is no longer frontmost. The Accessibility path
			// above is the one that is always current.
			NSRunningApplication *front = [NSWorkspace sharedWorkspace].frontmostApplication;
			if (!front)
				return NULL;

			pid_t pid = front.processIdentifier;
			appRef = AXUIElementCreateApplication(pid);
			if (!appRef)
				return NULL;

			shouldReleaseAppRef = true;
		}

		CFArrayRef windowAttrs = CFArrayCreate(
		    NULL,
		    (CFTypeRef[]){
		        kAXFocusedWindowAttribute,
		        kAXWindowsAttribute,
		    },
		    2, &kCFTypeArrayCallBacks);
		if (!windowAttrs) {
			if (shouldReleaseAppRef && appRef)
				CFRelease(appRef);
			else if (focusedApp)
				CFRelease(focusedApp);
			return NULL;
		}

		CFArrayRef windowValues = NULL;
		AXError batchError = AXUIElementCopyMultipleAttributeValues(appRef, windowAttrs, 0, &windowValues);
		CFRelease(windowAttrs);

		AXUIElementRef window = NULL;
		CFArrayRef windows = NULL;

		if (batchError == kAXErrorSuccess && windowValues && CFArrayGetCount(windowValues) >= 2) {
			// An application with no focused window answers with an AXValue that holds
			// an error, so only an AX element counts as the focused window.
			CFTypeRef focusedVal = (CFTypeRef)CFArrayGetValueAtIndex(windowValues, 0);
			if (focusedVal && CFGetTypeID(focusedVal) == AXUIElementGetTypeID()) {
				window = (AXUIElementRef)focusedVal;
				CFRetain(window);
			}

			CFTypeRef windowsVal = (CFTypeRef)CFArrayGetValueAtIndex(windowValues, 1);
			if (windowsVal && CFGetTypeID(windowsVal) == CFArrayGetTypeID()) {
				windows = (CFArrayRef)windowsVal;
				CFRetain(windows);
			}
		}

		if (windowValues)
			CFRelease(windowValues);

		if (shouldReleaseAppRef && appRef) {
			CFRelease(appRef);
		}

		if (window) {
			if (focusedApp)
				CFRelease(focusedApp);
			if (windows)
				CFRelease(windows);
			return (void *)window;
		}

		if (windows && CFArrayGetCount(windows) > 0) {
			AXUIElementRef firstWindow = (AXUIElementRef)CFArrayGetValueAtIndex(windows, 0);
			CFRetain(firstWindow);
			CFRelease(windows);
			if (focusedApp)
				CFRelease(focusedApp);
			return (void *)firstWindow;
		}

		if (windows)
			CFRelease(windows);

		if (focusedApp)
			CFRelease(focusedApp);

		return NULL;
	}
}

// The bounds of every on-screen window by number, from the window server.
static NSDictionary<NSNumber *, NSValue *> *mimiOnScreenBounds(void) {
	NSMutableDictionary<NSNumber *, NSValue *> *bounds = [NSMutableDictionary dictionary];
	CFArrayRef list = CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly, kCGNullWindowID);
	for (NSDictionary *info in (__bridge NSArray *)list) {
		CGRect rect;
		if (CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)info[(id)kCGWindowBounds], &rect)) {
			bounds[info[(id)kCGWindowNumber]] = [NSValue valueWithBytes:&rect objCType:@encode(CGRect)];
		}
	}
	if (list) {
		CFRelease(list);
	}
	return bounds;
}

static CGPoint getWindowPosition(AXUIElementRef window) {
	CFTypeRef positionValue = NULL;
	if (AXUIElementCopyAttributeValue(window, kAXPositionAttribute, &positionValue) == kAXErrorSuccess &&
	    positionValue) {
		CGPoint point = CGPointZero;
		if (CFGetTypeID(positionValue) == AXValueGetTypeID()) {
			AXValueGetValue((AXValueRef)positionValue, kAXValueCGPointType, &point);
		}
		CFRelease(positionValue);
		return point;
	}
	return CGPointZero;
}

// The application's windows that are focusable and on the active space, or
// NULL for a process that is not a regular, visible application. The
// window list and each window's attributes are round trips into the
// application.
static CFMutableArrayRef mimiCollectFocusableWindowsOfApplication(pid_t pid) {
	@autoreleasepool {
		NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
		if (!app || app.activationPolicy != NSApplicationActivationPolicyRegular || app.hidden)
			return NULL;

		AXUIElementRef appElement = AXUIElementCreateApplication(pid);
		if (!appElement)
			return NULL;

		CFTypeRef windowsValue = NULL;
		AXError error = AXUIElementCopyAttributeValue(appElement, kAXWindowsAttribute, &windowsValue);
		CFRelease(appElement);
		if (error != kAXErrorSuccess || !windowsValue)
			return NULL;
		if (CFGetTypeID(windowsValue) != CFArrayGetTypeID()) {
			CFRelease(windowsValue);
			return NULL;
		}

		CFMutableArrayRef collected = CFArrayCreateMutable(NULL, 0, &kCFTypeArrayCallBacks);
		CFArrayRef windows = (CFArrayRef)windowsValue;
		CFIndex windowCount = CFArrayGetCount(windows);

		for (CFIndex i = 0; i < windowCount; i++) {
			AXUIElementRef window = (AXUIElementRef)CFArrayGetValueAtIndex(windows, i);
			if (!window)
				continue;

			CFStringRef attrs[] = {
			    kAXRoleAttribute,
			    kAXMinimizedAttribute,
			    CFSTR("AXWindowIsOnActiveSpace"),
			};
			CFArrayRef attrArray = CFArrayCreate(NULL, (const void **)attrs, 3, &kCFTypeArrayCallBacks);
			if (!attrArray)
				continue;

			CFArrayRef values = NULL;
			AXUIElementCopyMultipleAttributeValues(window, attrArray, 0, &values);
			CFRelease(attrArray);

			if (!values) {
				continue;
			}

			bool shouldInclude = false;

			if (CFArrayGetCount(values) > 0) {
				CFTypeRef roleVal = (CFTypeRef)CFArrayGetValueAtIndex(values, 0);
				if (roleVal && CFGetTypeID(roleVal) == CFStringGetTypeID() &&
				    CFStringCompare((CFStringRef)roleVal, CFSTR("AXWindow"), 0) == kCFCompareEqualTo) {
					shouldInclude = true;
				}
			}

			if (shouldInclude && CFArrayGetCount(values) > 1) {
				CFTypeRef minVal = (CFTypeRef)CFArrayGetValueAtIndex(values, 1);
				if (minVal && CFGetTypeID(minVal) == CFBooleanGetTypeID() && CFBooleanGetValue((CFBooleanRef)minVal)) {
					shouldInclude = false;
				}
			}

			if (shouldInclude && CFArrayGetCount(values) > 2) {
				CFTypeRef spaceVal = (CFTypeRef)CFArrayGetValueAtIndex(values, 2);
				if (spaceVal && CFGetTypeID(spaceVal) == CFBooleanGetTypeID() &&
				    !CFBooleanGetValue((CFBooleanRef)spaceVal)) {
					shouldInclude = false;
				}
			}

			CFRelease(values);

			if (shouldInclude) {
				CFArrayAppendValue(collected, window);
			}
		}

		CFRelease(windowsValue);
		return collected;
	}
}

// Internal helper: returns CFArrayRef of focusable windows on the active
// space. On success, sets *outCount to the number of windows and (if
// requested) *outFocusedIndex to the 0-based index of the focused window, or
// -1 if no window is focused / none matches.
static CFArrayRef mimiCollectFocusableWindowsOnActiveSpace(int *outCount, int *outFocusedIndex) {
	if (!outCount)
		return NULL;

	@autoreleasepool {
		*outCount = 0;
		if (outFocusedIndex)
			*outFocusedIndex = -1;

		// The applications to walk are derived from the window list, not from
		// -[NSWorkspace runningApplications]. That array is only refreshed
		// while the *main* thread's run loop runs, and nothing here can
		// guarantee that: the CLI never pumps it, and the daemon pumps it on
		// its own observer thread while actions are served from another. In a
		// process that does not pump it, the array stays frozen at its first
		// read and every application launched afterwards is invisible for the
		// life of the process. CGWindowListCopyWindowInfo carries no such
		// dependency and was already being fetched here anyway.
		//
		// The per-pid NSRunningApplication lookup below is answered live
		// rather than from that array, which is what lets the activation
		// policy and hidden filters stay exactly as they were. Dropping them
		// and taking the window list alone would widen enumeration to
		// processes that own a layer-0 window without being applications —
		// border drawers and overlays, which have no AX window list to walk.
		NSArray<NSNumber *> *ownerPIDs = mimiOnScreenWindowOwnerPIDs();
		CFMutableArrayRef windowsCollector = CFArrayCreateMutable(NULL, 0, &kCFTypeArrayCallBacks);
		if (!windowsCollector)
			return NULL;

		// Track the focused window in app-element form so we can match it
		// against the collected list in a single pass after enumeration.
		// Uses CFEqual (via MimiAreElementsEqual) for matching since
		// AXUIElementRef equality is based on the underlying CFType, not
		// pointer identity.
		AXUIElementRef focusedWindow = NULL;
		AXUIElementRef focusedApp = (AXUIElementRef)MimiGetFocusedApplication();
		if (focusedApp) {
			CFTypeRef focusedVal = NULL;
			if (AXUIElementCopyAttributeValue(focusedApp, kAXFocusedWindowAttribute, &focusedVal) == kAXErrorSuccess &&
			    focusedVal) {
				if (CFGetTypeID(focusedVal) == AXUIElementGetTypeID()) {
					focusedWindow = (AXUIElementRef)CFRetain(focusedVal);
				}
				CFRelease(focusedVal);
			}
			CFRelease(focusedApp);
		}

		// Each application is asked on a thread of its own, since a window
		// list is a round trip into the application, and one that is busy,
		// as the one just focused tends to be, answers late. The windows
		// are then collected in application order, as one thread would.
		NSUInteger appCount = ownerPIDs.count;
		CFMutableArrayRef *perApp = calloc(appCount, sizeof(CFMutableArrayRef));
		dispatch_apply(appCount, dispatch_get_global_queue(QOS_CLASS_USER_INTERACTIVE, 0), ^(size_t index) {
			perApp[index] = mimiCollectFocusableWindowsOfApplication((pid_t)ownerPIDs[index].intValue);
		});
		for (NSUInteger index = 0; index < appCount; index++) {
			if (!perApp[index]) {
				continue;
			}
			CFArrayAppendArray(windowsCollector, perApp[index], CFRangeMake(0, CFArrayGetCount(perApp[index])));
			CFRelease(perApp[index]);
		}
		free(perApp);

		// After enumeration, find the focused window's position in the
		// collected list via CFEqual (matches the Go-side equality check
		// used by window.Element.Equal).
		if (outFocusedIndex && focusedWindow) {
			CFIndex total = CFArrayGetCount(windowsCollector);
			for (CFIndex i = 0; i < total; i++) {
				AXUIElementRef w = (AXUIElementRef)CFArrayGetValueAtIndex(windowsCollector, i);
				if (CFEqual(w, focusedWindow)) {
					*outFocusedIndex = (int)i;
					break;
				}
			}
		}
		if (focusedWindow) {
			CFRelease(focusedWindow);
		}

		*outCount = (int)CFArrayGetCount(windowsCollector);
		if (*outCount == 0) {
			CFRelease(windowsCollector);
			return NULL;
		}

		return windowsCollector;
	}
}

void **MimiGetAllFocusableWindowsOnActiveSpaceWithFocused(int *count, int *focusedIndex) {
	if (!count)
		return NULL;
	if (focusedIndex)
		*focusedIndex = -1;

	@autoreleasepool {
		CFArrayRef windowsCollector = mimiCollectFocusableWindowsOnActiveSpace(count, focusedIndex);
		if (!windowsCollector)
			return NULL;

		CFIndex total = *count;
		NSMutableDictionary<NSValue *, NSValue *> *positions = [NSMutableDictionary dictionaryWithCapacity:total];
		NSMutableDictionary<NSValue *, NSNumber *> *pids = [NSMutableDictionary dictionaryWithCapacity:total];
		// A position read through Accessibility is a round trip into the
		// window's application, and one just activated answers late. The
		// window server knows where every window is, in one call for all
		// of them; a window it does not list, one without a number, is
		// asked itself.
		NSDictionary<NSNumber *, NSValue *> *onScreen = mimiOnScreenBounds();
		for (CFIndex i = 0; i < total; i++) {
			AXUIElementRef w = (AXUIElementRef)CFArrayGetValueAtIndex(windowsCollector, i);
			CGWindowID number = 0;
			NSValue *known = nil;
			if (_AXUIElementGetWindow(w, &number) == kAXErrorSuccess && number != 0) {
				known = onScreen[@(number)];
			}
			CGPoint pos;
			if (known) {
				CGRect bounds;
				[known getValue:&bounds];
				pos = bounds.origin;
			} else {
				pos = getWindowPosition(w);
			}
			positions[[NSValue valueWithPointer:w]] = [NSValue valueWithBytes:&pos objCType:@encode(CGPoint)];

			pid_t pid = 0;
			AXUIElementGetPid(w, &pid);
			pids[[NSValue valueWithPointer:w]] = @(pid);
		}

		NSArray *sortedWindows =
		    [(__bridge NSArray *)windowsCollector sortedArrayUsingComparator:^NSComparisonResult(id obj1, id obj2) {
			    AXUIElementRef w1 = (__bridge AXUIElementRef)obj1;
			    AXUIElementRef w2 = (__bridge AXUIElementRef)obj2;

			    NSValue *key1 = [NSValue valueWithPointer:w1];
			    NSValue *key2 = [NSValue valueWithPointer:w2];

			    CGPoint p1 = CGPointZero;
			    CGPoint p2 = CGPointZero;
			    [positions[key1] getValue:&p1];
			    [positions[key2] getValue:&p2];

			    if (p1.y < p2.y)
				    return NSOrderedAscending;
			    if (p1.y > p2.y)
				    return NSOrderedDescending;
			    if (p1.x < p2.x)
				    return NSOrderedAscending;
			    if (p1.x > p2.x)
				    return NSOrderedDescending;

			    int pid1 = [pids[key1] intValue];
			    int pid2 = [pids[key2] intValue];
			    if (pid1 < pid2)
				    return NSOrderedAscending;
			    if (pid1 > pid2)
				    return NSOrderedDescending;

			    return NSOrderedSame;
		    }];

		void **result = (void **)malloc(total * sizeof(void *));
		if (!result) {
			CFRelease(windowsCollector);
			return NULL;
		}

		// Sort focusedIndex to match the new sorted order, since the
		// focused window's index in the returned array is what callers
		// will use to identify "the current window."
		int sortedFocusedIndex = -1;
		if (focusedIndex && *focusedIndex >= 0) {
			AXUIElementRef focusedWin =
			    (AXUIElementRef)CFArrayGetValueAtIndex(windowsCollector, (CFIndex)*focusedIndex);
			for (CFIndex i = 0; i < total; i++) {
				AXUIElementRef w = (__bridge AXUIElementRef)sortedWindows[i];
				if (CFEqual(w, focusedWin)) {
					sortedFocusedIndex = (int)i;
					break;
				}
			}
		}

		for (CFIndex i = 0; i < total; i++) {
			result[i] = (void *)(__bridge AXUIElementRef)sortedWindows[i];
			CFRetain(result[i]);
		}

		CFRelease(windowsCollector);

		if (focusedIndex)
			*focusedIndex = sortedFocusedIndex;

		return result;
	}
}

int MimiGetWindowPID(void *window) {
	if (!window)
		return 0;

	pid_t pid = 0;
	if (AXUIElementGetPid((AXUIElementRef)window, &pid) != kAXErrorSuccess)
		return 0;

	return (int)pid;
}

int MimiWindowIsReal(void *window) {
	pid_t pid = 0;
	if (!window || AXUIElementGetPid((AXUIElementRef)window, &pid) != kAXErrorSuccess) {
		return 0;
	}

	AXUIElementRef appElement = AXUIElementCreateApplication(pid);
	if (!appElement) {
		return 0;
	}
	bool real = MimiAXIsRealWindow((AXUIElementRef)window, appElement);
	CFRelease(appElement);
	if (!real)
		return 0;

	return MimiAXIsStandardWindow((AXUIElementRef)window) ? 2 : 1;
}

bool MimiGetWindowServerFrame(uint32_t number, double *result) {
	if (!number)
		return false;

	@autoreleasepool {
		CFArrayRef list = CGWindowListCopyWindowInfo(kCGWindowListOptionIncludingWindow, number);
		if (!list)
			return false;

		CGRect rect;
		bool found = false;
		if (CFArrayGetCount(list) == 1) {
			NSDictionary *info = (__bridge NSDictionary *)CFArrayGetValueAtIndex(list, 0);
			found = CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)info[(id)kCGWindowBounds], &rect);
		}
		CFRelease(list);
		if (!found)
			return false;

		result[0] = rect.origin.x;
		result[1] = rect.origin.y;
		result[2] = rect.size.width;
		result[3] = rect.size.height;
		return true;
	}
}

double *MimiGetWindowFrame(void *window) {
	if (!window)
		return NULL;

	@autoreleasepool {
		AXUIElementRef axWindow = (AXUIElementRef)window;

		double *result = (double *)malloc(4 * sizeof(double));
		if (!result)
			return NULL;

		result[0] = 0;
		result[1] = 0;
		result[2] = 0;
		result[3] = 0;

		CFTypeRef positionValue = NULL;
		AXError posError = AXUIElementCopyAttributeValue(axWindow, kAXPositionAttribute, &positionValue);
		if (posError == kAXErrorInvalidUIElement) {
			// The window is gone, whatever the window server still lists.
			free(result);
			return NULL;
		}
		if (posError == kAXErrorSuccess && positionValue) {
			CGPoint point;
			if (AXValueGetValue((AXValueRef)positionValue, kAXValueCGPointType, &point)) {
				result[0] = point.x;
				result[1] = point.y;
			}
			CFRelease(positionValue);
		}

		CFTypeRef sizeValue = NULL;
		AXError sizeError = AXUIElementCopyAttributeValue(axWindow, kAXSizeAttribute, &sizeValue);
		if (sizeError == kAXErrorSuccess && sizeValue) {
			CGSize size;
			if (AXValueGetValue((AXValueRef)sizeValue, kAXValueCGSizeType, &size)) {
				result[2] = size.width;
				result[3] = size.height;
			}
			CFRelease(sizeValue);
		}

		return result;
	}
}

double *MimiCopyWindowList(int onScreenOnly, int *count, char ***names) {
	if (!count) {
		return NULL;
	}
	*count = 0;
	if (names) {
		*names = NULL;
	}

	@autoreleasepool {
		CGWindowListOption option = onScreenOnly ? kCGWindowListOptionOnScreenOnly : kCGWindowListOptionAll;
		CFArrayRef list = CGWindowListCopyWindowInfo(option, kCGNullWindowID);
		if (!list) {
			return NULL;
		}
		CFIndex total = CFArrayGetCount(list);
		double *rows = calloc((size_t)total * MIMI_WINDOW_DOUBLES, sizeof(double));
		char **titles = calloc((size_t)total + 1, sizeof(char *));
		// Whether each owner is a regular, visible application, looked up
		// once per owner: it is what makes a window's owner an application
		// rather than a border drawer or an overlay.
		NSMutableDictionary<NSNumber *, NSNumber *> *regular = [NSMutableDictionary dictionary];
		int kept = 0;
		for (NSDictionary *info in (__bridge NSArray *)list) {
			CGRect rect;
			if (!CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)info[(id)kCGWindowBounds], &rect)) {
				continue;
			}
			NSNumber *pid = info[(id)kCGWindowOwnerPID];
			NSNumber *isRegular = regular[pid];
			if (!isRegular) {
				NSRunningApplication *app =
				    [NSRunningApplication runningApplicationWithProcessIdentifier:(pid_t)pid.intValue];
				isRegular = @(app && app.activationPolicy == NSApplicationActivationPolicyRegular && !app.hidden);
				regular[pid] = isRegular;
			}
			double *row = rows + (size_t)kept * MIMI_WINDOW_DOUBLES;
			row[0] = [info[(id)kCGWindowNumber] doubleValue];
			row[1] = rect.origin.x;
			row[2] = rect.origin.y;
			row[3] = rect.size.width;
			row[4] = rect.size.height;
			// The name is absent without Screen Recording; "" then.
			NSString *name = info[(id)kCGWindowName];
			row[5] = name != nil;
			row[6] = pid.doubleValue;
			row[7] = [info[(id)kCGWindowLayer] doubleValue];
			row[8] = isRegular.boolValue;
			row[9] = [info[(id)kCGWindowAlpha] doubleValue];
			titles[kept] = strdup(name ? name.UTF8String : "");
			kept++;
		}
		CFRelease(list);
		*count = kept;
		if (names) {
			*names = titles;
		} else {
			for (int i = 0; i < kept; i++) {
				free(titles[i]);
			}
			free(titles);
		}
		return rows;
	}
}

void **MimiCopyApplicationWindowElements(int pid, int *count, unsigned int **numbers, int **windows, bool *answered) {
	if (!count || !answered) {
		return NULL;
	}
	*count = 0;
	*answered = true;

	@autoreleasepool {
		AXUIElementRef appElement = AXUIElementCreateApplication((pid_t)pid);
		if (!appElement) {
			return NULL;
		}
		CFTypeRef value = NULL;
		AXError error = AXUIElementCopyAttributeValue(appElement, kAXWindowsAttribute, &value);
		if (error != kAXErrorSuccess || !value) {
			*answered = error != kAXErrorCannotComplete;
			CFRelease(appElement);
			return NULL;
		}
		if (CFGetTypeID(value) != CFArrayGetTypeID()) {
			CFRelease(value);
			CFRelease(appElement);
			return NULL;
		}
		CFArrayRef list = (CFArrayRef)value;
		CFIndex total = CFArrayGetCount(list);
		void **elements = calloc((size_t)total + 1, sizeof(void *));
		unsigned int *ids = calloc((size_t)total + 1, sizeof(unsigned int));
		int *realWindows = calloc((size_t)total + 1, sizeof(int));
		int kept = 0;
		for (CFIndex i = 0; i < total; i++) {
			AXUIElementRef window = (AXUIElementRef)CFArrayGetValueAtIndex(list, i);
			if (!window) {
				continue;
			}
			CGWindowID number = 0;
			AXError numberError = _AXUIElementGetWindow(window, &number);
			if (numberError != kAXErrorSuccess || number == 0) {
				if (numberError == kAXErrorCannotComplete)
					*answered = false;
				continue;
			}
			elements[kept] = (void *)CFRetain(window);
			ids[kept] = number;
			if (MimiAXReadRealWindow(window, appElement, answered))
				realWindows[kept] = MimiAXIsStandardWindow(window) ? 2 : 1;
			kept++;
		}
		CFRelease(value);
		CFRelease(appElement);
		*count = kept;
		*numbers = ids;
		*windows = realWindows;
		return elements;
	}
}

int MimiSetWindowPosition(void *window, double x, double y) {
	if (!window)
		return 0;

	@autoreleasepool {
		CGPoint point = CGPointMake((CGFloat)x, (CGFloat)y);
		AXValueRef positionValue = AXValueCreate(kAXValueCGPointType, &point);
		if (!positionValue)
			return 0;

		AXError posError = AXUIElementSetAttributeValue((AXUIElementRef)window, kAXPositionAttribute, positionValue);
		CFRelease(positionValue);
		if (posError != kAXErrorSuccess) {
			MimiLog(MimiLogLevelDebug, @"AX write failed", @{@"attribute" : @"AXPosition", @"ax_error" : @(posError)});
			return posError == kAXErrorCannotComplete ? -1 : 0;
		}

		return 1;
	}
}

int MimiCloseWindow(void *window) {
	if (!window)
		return 0;

	@autoreleasepool {
		CFTypeRef button = NULL;
		AXError err = AXUIElementCopyAttributeValue((AXUIElementRef)window, kAXCloseButtonAttribute, &button);
		if (err != kAXErrorSuccess || !button) {
			MimiLog(MimiLogLevelDebug, @"AX read failed", @{@"attribute" : @"AXCloseButton", @"ax_error" : @(err)});
			return 0;
		}

		err = AXUIElementPerformAction((AXUIElementRef)button, kAXPressAction);
		CFRelease(button);
		if (err != kAXErrorSuccess) {
			MimiLog(MimiLogLevelDebug, @"AX action failed", @{@"action" : @"AXPress", @"ax_error" : @(err)});
			return 0;
		}

		return 1;
	}
}

int MimiWindowIsMinimized(void *window) {
	if (!window)
		return -1;

	CFTypeRef value = NULL;
	AXError err = AXUIElementCopyAttributeValue((AXUIElementRef)window, kAXMinimizedAttribute, &value);
	if (err == kAXErrorCannotComplete)
		return -2;
	if (err != kAXErrorSuccess || !value)
		return -1;

	int minimized = CFGetTypeID(value) == CFBooleanGetTypeID() && CFBooleanGetValue((CFBooleanRef)value);
	CFRelease(value);
	return minimized;
}

int MimiSetWindowMinimized(void *window, int minimized) {
	if (!window)
		return 0;

	AXError err = AXUIElementSetAttributeValue(
	    (AXUIElementRef)window, kAXMinimizedAttribute, minimized ? kCFBooleanTrue : kCFBooleanFalse);
	if (err != kAXErrorSuccess) {
		MimiLog(MimiLogLevelDebug, @"AX write failed", @{@"attribute" : @"AXMinimized", @"ax_error" : @(err)});
		return 0;
	}

	return 1;
}

static CFStringRef kMimiAXFullScreenAttribute = CFSTR("AXFullScreen");

int MimiWindowIsFullScreen(void *window) {
	if (!window)
		return -1;

	CFTypeRef value = NULL;
	AXError err = AXUIElementCopyAttributeValue((AXUIElementRef)window, kMimiAXFullScreenAttribute, &value);
	if (err != kAXErrorSuccess || !value)
		return -1;

	int fullScreen = CFGetTypeID(value) == CFBooleanGetTypeID() && CFBooleanGetValue((CFBooleanRef)value);
	CFRelease(value);
	return fullScreen;
}

int MimiSetWindowFullScreen(void *window, int fullScreen) {
	if (!window)
		return 0;

	AXError err = AXUIElementSetAttributeValue(
	    (AXUIElementRef)window, kMimiAXFullScreenAttribute, fullScreen ? kCFBooleanTrue : kCFBooleanFalse);
	if (err != kAXErrorSuccess) {
		MimiLog(MimiLogLevelDebug, @"AX write failed", @{@"attribute" : @"AXFullScreen", @"ax_error" : @(err)});
		return 0;
	}

	return 1;
}

// A shrinking window gets its size before its position, so that it never
// overhangs the display between the two writes. The window server keeps
// every window partly on screen, and a write that would push one past an
// edge is clamped, which can change the size as well as the position.
//
// The first size write undershoots the target by this much, and the exact
// size follows once the window has moved. Near the bottom of a display,
// macOS 27 ignores a shrink of a few points, and the last steps of an
// animation that keeps a window's bottom edge in place are all such
// shrinks, so the window would stop short of its size. The window takes a
// shrink this large, and takes any grow.
static const double kMimiShrinkUndershoot = 24.0;

static AXError MimiWriteSize(AXUIElementRef window, double w, double h) {
	CGSize size = CGSizeMake((CGFloat)w, (CGFloat)h);
	AXValueRef value = AXValueCreate(kAXValueCGSizeType, &size);
	if (!value)
		return kAXErrorFailure;

	AXError err = AXUIElementSetAttributeValue(window, kAXSizeAttribute, value);
	CFRelease(value);

	return err;
}

static AXError MimiWritePosition(AXUIElementRef window, double x, double y) {
	CGPoint point = CGPointMake((CGFloat)x, (CGFloat)y);
	AXValueRef value = AXValueCreate(kAXValueCGPointType, &point);
	if (!value)
		return kAXErrorFailure;

	AXError err = AXUIElementSetAttributeValue(window, kAXPositionAttribute, value);
	CFRelease(value);

	return err;
}

int MimiSetWindowFrame(void *window, double x, double y, double w, double h) {
	if (!window)
		return 0;

	@autoreleasepool {
		AXUIElementRef axWindow = (AXUIElementRef)window;

		CGSize was = CGSizeZero;
		CFTypeRef current = NULL;
		if (AXUIElementCopyAttributeValue(axWindow, kAXSizeAttribute, &current) == kAXErrorSuccess && current) {
			AXValueGetValue((AXValueRef)current, kAXValueCGSizeType, &was);
			CFRelease(current);
		}

		int narrower = w < was.width;
		int shorter = h < was.height;
		AXError posError;
		AXError lastError;

		if (narrower || shorter) {
			MimiWriteSize(axWindow, narrower ? w - kMimiShrinkUndershoot : w, shorter ? h - kMimiShrinkUndershoot : h);
			posError = MimiWritePosition(axWindow, x, y);
			lastError = MimiWriteSize(axWindow, w, h);
		} else {
			// A growing window moves first, so the larger size lands
			// where there is room for it. The second move corrects any
			// shift the application made while applying the size.
			posError = MimiWritePosition(axWindow, x, y);
			AXError sizeError = MimiWriteSize(axWindow, w, h);
			lastError = MimiWritePosition(axWindow, x, y);
			if (sizeError == kAXErrorCannotComplete)
				lastError = sizeError;
		}

		if (posError == kAXErrorCannotComplete || lastError == kAXErrorCannotComplete) {
			MimiLog(
			    MimiLogLevelDebug, @"AX write failed",
			    @{@"attribute" : @"AXFrame",
				  @"ax_error" : @(kAXErrorCannotComplete)});
			return -1;
		}

		// A window that refuses its size still moved. A fixed-size window
		// crossing to another display lands there at the size it keeps,
		// and a caller that cares about the size reads the frame back, so
		// only a refused move is logged.
		if (posError != kAXErrorSuccess) {
			MimiLog(MimiLogLevelDebug, @"AX write failed", @{@"attribute" : @"AXPosition", @"ax_error" : @(posError)});
			return 0;
		}

		return 1;
	}
}

uint32_t MimiGetWindowNumber(void *window) {
	if (!window)
		return 0;

	CGWindowID number = 0;
	if (_AXUIElementGetWindow((AXUIElementRef)window, &number) != kAXErrorSuccess)
		return 0;

	return (uint32_t)number;
}

char *MimiCopyWindowTitle(void *window, bool *gone) {
	*gone = false;
	if (!window)
		return NULL;

	CFTypeRef value = NULL;
	AXError error = AXUIElementCopyAttributeValue((AXUIElementRef)window, kAXTitleAttribute, &value);
	*gone = error == kAXErrorInvalidUIElement;
	if (error != kAXErrorSuccess || !value)
		return NULL;

	char *title = NULL;
	if (CFGetTypeID(value) == CFStringGetTypeID()) {
		const char *utf8 = [(__bridge NSString *)value UTF8String];
		if (utf8)
			title = strdup(utf8);
	}
	CFRelease(value);

	return title;
}

static _Atomic uint64_t gActivationTurn;

uint64_t MimiBeginActivation(void) { return atomic_fetch_add(&gActivationTurn, 1) + 1; }

bool MimiActivationReplaced(uint64_t turn) { return atomic_load(&gActivationTurn) != turn; }

int MimiActivateWindow(void *window) { return MimiActivateWindowInTurn(window, MimiBeginActivation()); }

int MimiActivateWindowInTurn(void *window, uint64_t turn) {
	if (!window)
		return 0;

	@autoreleasepool {
		AXUIElementRef axWindow = (AXUIElementRef)window;

		pid_t pid;
		AXError pidErr = AXUIElementGetPid(axWindow, &pid);
		if (pidErr != kAXErrorSuccess) {
			MimiLog(MimiLogLevelDebug, @"window not activated, its pid is unreadable", @{@"ax_error" : @(pidErr)});
			return 0;
		}

		NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
		if (!app) {
			MimiLog(MimiLogLevelDebug, @"window not activated, its application is not running", @{@"pid" : @(pid)});
			return 0;
		}

		[app activateWithOptions:0];

		AXError mainErr = AXUIElementSetAttributeValue(axWindow, kAXMainAttribute, kCFBooleanTrue);
		if (mainErr != kAXErrorSuccess) {
			MimiLog(
			    MimiLogLevelDebug, @"AX write failed",
			    @{@"attribute" : @"AXMain",
				  @"pid" : @(pid),
				  @"ax_error" : @(mainErr)});
		}
		if (MimiActivationReplaced(turn))
			return 1;

		AXError focusErr = AXUIElementSetAttributeValue(axWindow, kAXFocusedAttribute, kCFBooleanTrue);
		if (focusErr != kAXErrorSuccess) {
			MimiLog(
			    MimiLogLevelDebug, @"AX write failed",
			    @{@"attribute" : @"AXFocused",
				  @"pid" : @(pid),
				  @"ax_error" : @(focusErr)});
		}

		if (MimiActivationReplaced(turn))
			return 1;

		AXError raiseError = AXUIElementPerformAction(axWindow, kAXRaiseAction);
		if (raiseError != kAXErrorSuccess) {
			MimiLog(
			    MimiLogLevelDebug, @"AX action failed",
			    @{@"action" : @"AXRaise",
				  @"pid" : @(pid),
				  @"ax_error" : @(raiseError)});
		}

		// Some applications do not support raising their windows, and return
		// one of the two unsupported errors. When the main and focused writes
		// above succeeded, the window has focus, so that is not a failure.
		bool raiseUnsupported = raiseError == kAXErrorActionUnsupported || raiseError == kAXErrorAttributeUnsupported;
		bool focused = mainErr == kAXErrorSuccess && focusErr == kAXErrorSuccess;

		return (raiseError == kAXErrorSuccess || (raiseUnsupported && focused)) ? 1 : 0;
	}
}
