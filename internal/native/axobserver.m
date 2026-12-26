#import "axobserver.h"

#include "_cgo_export.h"
#import "eventkinds.h"
#import "mimi.h"
#import "mimi_log.h"
#import "workspace.h"

#import <ApplicationServices/ApplicationServices.h>
#import <Cocoa/Cocoa.h>

extern AXError _AXUIElementGetWindow(AXUIElementRef element, CGWindowID *out);

@interface AXEntry : NSObject
@property AXObserverRef observer;
@property AXUIElementRef appElement;
@property pid_t pid;
// The serial queue that reads the application's events. Reading an event
// calls into the application several times, and each call can take over a
// second when the application is busy. Each application has its own queue,
// so a busy one delays only its own events. Only code on this queue uses
// knownRealWindows and lastFocused.
@property dispatch_queue_t queue;
// Every AXUIElementRef that has passed the strict create filter
// (AXWindow role, parent == app element, has close button), mapped to
// the window's number as a CFNumber, read while the window was open.
// At destroy time, the element's attributes are unreadable
// (kAXErrorAPIDisabled / kAXErrorInvalidUIElement, since the element
// has been torn down), so we can't filter on role, parent, or close button
// at destroy time. Instead, the create handler records every element it
// has confirmed to be a real top-level window here, and the destroy
// handler looks the destroyed element up. A hit means "we saw this
// element get created as a real window"; a miss means "we never saw this
// element, or it was a tab/transient overlay and was correctly rejected
// on the create path".
//
// CFHash/CFEqual on AXUIElementRef is pointer identity on the
// underlying accessibility object, which is stable across the
// create → destroy lifecycle (the OS hands us the same opaque
// pointer in both callbacks). An entry survives even when the
// element's attributes no longer do. So does its number, which
// window_closed reports because the closed window no longer has one.
@property CFMutableDictionaryRef knownRealWindows;
// The window the last window_focus was dispatched for, retained. A focus
// change within an application posts both kAXFocusedWindowChangedNotification
// and kAXMainWindowChangedNotification for one window, and this lets the
// second of the pair through only when it names another window.
@property AXUIElementRef lastFocused;
@end
@implementation AXEntry

- (void)dealloc {
	if (_observer) {
		CFRelease(_observer);
	}
	if (_appElement) {
		CFRelease(_appElement);
	}
	if (_knownRealWindows) {
		CFRelease(_knownRealWindows);
	}
	if (_lastFocused) {
		CFRelease(_lastFocused);
	}
}

@end

// Callbacks, installs and removals use gEntries on the observers' run loop.
static NSMutableDictionary<NSNumber *, AXEntry *> *gEntries;

// axWindowCenter reads the window's center into *x and *y, and reports
// whether it could. Two attribute reads, like the title read below.
static BOOL axWindowCenter(AXUIElementRef element, double *x, double *y) {
	CFTypeRef positionValue = NULL;
	CFTypeRef sizeValue = NULL;
	CGPoint origin = CGPointZero;
	CGSize size = CGSizeZero;
	BOOL read = NO;
	if (AXUIElementCopyAttributeValue(element, kAXPositionAttribute, &positionValue) == kAXErrorSuccess &&
	    positionValue) {
		if (CFGetTypeID(positionValue) == AXValueGetTypeID() &&
		    AXUIElementCopyAttributeValue(element, kAXSizeAttribute, &sizeValue) == kAXErrorSuccess && sizeValue &&
		    CFGetTypeID(sizeValue) == AXValueGetTypeID()) {
			read = AXValueGetValue((AXValueRef)positionValue, kAXValueCGPointType, &origin) &&
			       AXValueGetValue((AXValueRef)sizeValue, kAXValueCGSizeType, &size);
		}
		CFRelease(positionValue);
	}
	if (sizeValue) {
		CFRelease(sizeValue);
	}
	if (read) {
		*x = origin.x + size.width / 2;
		*y = origin.y + size.height / 2;
	}
	return read;
}

// axWindowNumber is the window server's number for element, the one the
// actions and queries take. It is 0 when the element no longer reports
// one, as after the window has closed.
static CGWindowID axWindowNumber(AXUIElementRef element) {
	CGWindowID number = 0;
	if (_AXUIElementGetWindow(element, &number) != kAXErrorSuccess) {
		return 0;
	}
	return number;
}

// axRememberWindow records element in knownRealWindows with its number. A
// window already recorded keeps the number it had when this read finds none.
static void axRememberWindow(AXEntry *entry, AXUIElementRef element) {
	int64_t number = axWindowNumber(element);
	if (number == 0 && CFDictionaryContainsKey(entry.knownRealWindows, element)) {
		return;
	}
	CFNumberRef value = CFNumberCreate(NULL, kCFNumberSInt64Type, &number);
	CFDictionarySetValue(entry.knownRealWindows, element, value);
	CFRelease(value);
}

static void dispatchAXEventNumbered(int kind, pid_t pid, AXUIElementRef element, CGWindowID number) {
	CFTypeRef titleRef = NULL;
	AXUIElementCopyAttributeValue(element, kAXTitleAttribute, &titleRef);
	const char *title = "";
	if (titleRef) {
		if (CFGetTypeID(titleRef) == CFStringGetTypeID()) {
			title = [(__bridge NSString *)titleRef UTF8String];
			if (!title)
				title = "";
		}
		CFRelease(titleRef);
	}

	NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
	const char *appName = app ? [app.localizedName UTF8String] : "";
	const char *bundleID = app ? [app.bundleIdentifier UTF8String] : "";

	// The element's pointer identity is stable across a window's lifetime
	// (the same reason knownRealWindows can key on it), so it serves as a
	// per-window id. The Go side keys the resize debounce on it, so two
	// windows of one app that happen to share a title no longer collide.
	unsigned long long windowID = (unsigned long long)(uintptr_t)element;

	double centerX = 0;
	double centerY = 0;
	int hasCenter = axWindowCenter(element, &centerX, &centerY) ? 1 : 0;

	goAXEvent(
	    kind, (char *)appName, (char *)bundleID, (int)pid, (char *)title, windowID, number, hasCenter, centerX,
	    centerY);
}

// axRememberedNumber is the number knownRealWindows holds for element, or 0.
static CGWindowID axRememberedNumber(AXEntry *entry, AXUIElementRef element) {
	CFNumberRef remembered = CFDictionaryGetValue(entry.knownRealWindows, element);
	int64_t number = 0;
	if (remembered) {
		CFNumberGetValue(remembered, kCFNumberSInt64Type, &number);
	}
	return (CGWindowID)number;
}

// dispatchAXEvent reports element with its number. A closing window may no
// longer report one, and then the event carries the number remembered
// while it was open.
static void dispatchAXEvent(int kind, AXEntry *entry, AXUIElementRef element) {
	CGWindowID number = axWindowNumber(element);
	if (number == 0) {
		number = axRememberedNumber(entry, element);
	}
	dispatchAXEventNumbered(kind, entry.pid, element, number);
}

// axDispatchFocus dispatches window_focus for element unless the last one
// dispatched for this application named the same window.
static void axDispatchFocus(AXEntry *entry, AXUIElementRef element) {
	if (entry.lastFocused) {
		if (CFEqual(entry.lastFocused, element)) {
			return;
		}
		CFRelease(entry.lastFocused);
	}
	entry.lastFocused = (AXUIElementRef)CFRetain(element);
	dispatchAXEvent(MIMI_KIND_WINDOW_FOCUS, entry, element);
}

// axHandle reads the window a notification is about and dispatches its event.
// It runs on the entry's queue.
static void axHandle(AXEntry *entry, AXUIElementRef element, CFStringRef notification) {
	@autoreleasepool {
		if (CFEqual(notification, kAXWindowCreatedNotification)) {
			// kAXWindowCreatedNotification is documented as firing
			// for real top-level windows, but in practice some apps
			// (notably Safari) fire it for things that have
			// AXWindow role in the app's AX tree but are not
			// "true" windows the user perceives as standalone:
			// URL bar autocomplete dropdowns, popovers, detached
			// panels, and tabs. Tabs in particular are exposed by
			// Safari as top-level windows in the AX tree (with a
			// close button, title, and the ability to be focused)
			// even though you perceive them as sub-windows of a
			// larger Safari window.
			//
			// MimiAXIsRealWindow layers the signals that tell
			// them apart (role, parent is the app element, has a
			// close button).
			//
			// Once all three checks pass, we add the element's
			// AXUIElementRef to entry.knownRealWindows. The destroy
			// handler uses that set as its source of truth, since
			// by the time the destroy notification fires, the
			// element's role, parent, and close button are all
			// unreadable (the element has been torn down).
			if (!MimiAXIsRealWindow(element, entry.appElement)) {
				return;
			}

			// This is a real top-level window. Record it so the
			// destroy handler can fire window_closed for it (at
			// destroy time, the element's own attributes are gone).
			axRememberWindow(entry, element);
			dispatchAXEvent(MIMI_KIND_WINDOW_CREATED, entry, element);

			return;
		}

		if (CFEqual(notification, kAXUIElementDestroyedNotification)) {
			// The OS fires kAXUIElementDestroyedNotification for any
			// element in the app's accessibility subtree that gets
			// torn down — that includes top-level windows, sheets,
			// popovers, web content, toolbars, sidebars, URL bar
			// autocomplete, etc. We only want to fire window_closed
			// for windows the user was interacting with — true
			// top-level windows the user can interact with and drag
			// around.
			//
			// Filtering on the destroyed element's own attributes
			// does not work: by the time this callback fires, the
			// element is already torn down and AXUIElementCopyAttributeValue
			// returns kAXErrorAPIDisabled / kAXErrorInvalidUIElement
			// (-25202) for role, title, parent, close button —
			// everything. We saw this in the diagnostic log:
			// "destroy: role=UNREADABLE … dropping on parent
			// unreadable, err=-25202".
			//
			// Instead, the create handler records every element
			// it confirms to be a real top-level window in
			// entry.knownRealWindows, keyed by AXUIElementRef.
			// At destroy time we look the destroyed element up
			// there. A hit means "we saw this element get
			// created as a real window"; a miss means "we never saw this
			// element, or it was a tab/transient overlay and
			// was correctly rejected on the create path".
			//
			// This is the only way to get a deterministic close
			// signal in the current macOS accessibility API.
			if (!CFDictionaryContainsKey(entry.knownRealWindows, element)) {
				// Never confirmed as a real window on the create
				// path (or already removed by an earlier destroy).
				// Drop.
				return;
			}

			// The closed window no longer reports its number, so
			// window_closed carries the one read while it was open.
			CGWindowID number = axRememberedNumber(entry, element);
			CFDictionaryRemoveValue(entry.knownRealWindows, element);
			dispatchAXEventNumbered(MIMI_KIND_WINDOW_CLOSED, entry.pid, element, number);

			return;
		}

		if (CFEqual(notification, kAXFocusedWindowChangedNotification)) {
			// Delivered on the app element directly when the app's
			// focused window attribute changes. Not subject to
			// descendant fan-out for unrelated sub-views.
			axDispatchFocus(entry, element);

			return;
		}

		if (CFEqual(notification, kAXMainWindowChangedNotification)) {
			// Switching native tabs in the frontmost application, or
			// closing the tab in front, posts only this notification.
			// Each tab is a window of its own, and the focused window
			// attribute does not report the change. An ordinary focus
			// change also posts it, right after the focused window
			// notification, and axDispatchFocus drops that repeat.
			if (!MimiAXIsRealWindow(element, entry.appElement)) {
				return;
			}
			// The seed leaves out a tab that was hidden when the
			// observer attached, since the application lists only the
			// tab in front, and bringing that tab to the front posts no
			// creation. Recording it here lets closing it fire
			// window_closed.
			axRememberWindow(entry, element);
			axDispatchFocus(entry, element);

			return;
		}

		if (CFEqual(notification, kAXTitleChangedNotification)) {
			// Title changes fan out to descendants, and a role-only
			// filter is not enough: transient overlays like Safari's
			// tab-hover preview popup have AXWindow role too. Apply
			// the full real-window check.
			if (!MimiAXIsRealWindow(element, entry.appElement)) {
				return;
			}
			dispatchAXEvent(MIMI_KIND_WINDOW_TITLE_CHANGE, entry, element);

			return;
		}

		if (CFEqual(notification, kAXWindowResizedNotification)) {
			// Same fan-out, and role alone is not enough here
			// either: Safari keeps a single tab-hover preview popup
			// (AXWindow role, no close button) alive while the
			// cursor slides along the tab bar and resizes it per
			// tab, which fired a window_resize hook for every tab
			// the cursor crossed. Apply the full real-window check.
			if (!MimiAXIsRealWindow(element, entry.appElement)) {
				return;
			}
			dispatchAXEvent(MIMI_KIND_WINDOW_RESIZING, entry, element);

			return;
		}

		if (CFEqual(notification, kAXMovedNotification)) {
			// A drag: the same fan-out and the same overlays as a
			// resize, so the same real-window check.
			if (!MimiAXIsRealWindow(element, entry.appElement)) {
				return;
			}
			dispatchAXEvent(MIMI_KIND_WINDOW_MOVING, entry, element);

			return;
		}

		if (CFEqual(notification, kAXWindowMiniaturizedNotification)) {
			// Delivered on the window itself. The same real-window
			// check as the others keeps sheets and overlays out.
			if (!MimiAXIsRealWindow(element, entry.appElement)) {
				return;
			}
			dispatchAXEvent(MIMI_KIND_WINDOW_MINIMIZE, entry, element);

			return;
		}

		if (CFEqual(notification, kAXWindowDeminiaturizedNotification)) {
			if (!MimiAXIsRealWindow(element, entry.appElement)) {
				return;
			}
			dispatchAXEvent(MIMI_KIND_WINDOW_UNMINIMIZE, entry, element);

			return;
		}
	}
}

// axCallback runs on the observers' run loop and hands each notification to its
// application's queue.
static void axCallback(AXObserverRef observer, AXUIElementRef element, CFStringRef notification, void *refcon) {
	AXEntry *entry = gEntries[@((pid_t)(intptr_t)refcon)];
	if (!entry) {
		return;
	}
	CFRetain(element);
	CFRetain(notification);
	dispatch_async(entry.queue, ^{
		axHandle(entry, element, notification);
		CFRelease(notification);
		CFRelease(element);
	});
}

// axSeedKnownRealWindows records the application's real windows that are
// already open when the observer attaches. The destroy handler fires
// window_closed only for elements in knownRealWindows, and the create
// handler is the only other writer. Without this, closing a window that was
// open before the daemon reached its application fired no hook and ran no
// layout pass.
static void axSeedKnownRealWindows(AXEntry *entry) {
	CFTypeRef value = NULL;
	if (AXUIElementCopyAttributeValue(entry.appElement, kAXWindowsAttribute, &value) != kAXErrorSuccess || !value) {
		return;
	}
	if (CFGetTypeID(value) != CFArrayGetTypeID()) {
		CFRelease(value);

		return;
	}

	CFArrayRef windows = (CFArrayRef)value;
	CFIndex count = CFArrayGetCount(windows);
	for (CFIndex i = 0; i < count; i++) {
		AXUIElementRef window = (AXUIElementRef)CFArrayGetValueAtIndex(windows, i);
		if (window && MimiAXIsRealWindow(window, entry.appElement)) {
			axRememberWindow(entry, window);
		}
	}

	CFRelease(value);
}

// axInstallBlock attaches the observer to pid, reporting whether every
// notification is now subscribed. An application that has just launched
// answers Accessibility with kAXErrorCannotComplete until its run loop is up;
// an observer with no subscriptions would sit there for the application's
// whole run and report nothing, so the attempt is torn down and reported as
// failed for the caller to retry.
static bool axInstallBlock(int pid) {
	if (!gEntries)
		gEntries = [NSMutableDictionary new];

	NSNumber *key = @(pid);
	if (gEntries[key])
		return true;

	AXUIElementRef appElement = AXUIElementCreateApplication(pid);
	if (!appElement)
		return false;

	AXObserverRef observer = NULL;
	AXError err = AXObserverCreate(pid, axCallback, &observer);
	if (err != kAXErrorSuccess) {
		MimiLog(MimiLogLevelDebug, @"AXObserverCreate failed", @{@"pid" : @(pid), @"ax_error" : @(err)});
		CFRelease(appElement);

		return false;
	}

	CFStringRef notifications[] = {
	    kAXWindowCreatedNotification,      kAXUIElementDestroyedNotification,   kAXFocusedWindowChangedNotification,
	    kAXTitleChangedNotification,       kAXWindowResizedNotification,        kAXMovedNotification,
	    kAXWindowMiniaturizedNotification, kAXWindowDeminiaturizedNotification, kAXMainWindowChangedNotification,
	};
	size_t notifCount = sizeof(notifications) / sizeof(notifications[0]);
	for (size_t i = 0; i < notifCount; i++) {
		AXError addErr = AXObserverAddNotification(observer, appElement, notifications[i], (void *)(intptr_t)pid);
		if (addErr != kAXErrorSuccess) {
			MimiLog(
			    MimiLogLevelDebug, @"AXObserverAddNotification failed",
			    @{@"notification" : (__bridge NSString *)notifications[i],
				  @"pid" : @(pid),
				  @"ax_error" : @(addErr)});
			CFRelease(observer);
			CFRelease(appElement);

			return false;
		}
	}

	CFRunLoopRef rl = GetRunLoop();
	if (rl) {
		CFRunLoopAddSource(rl, AXObserverGetRunLoopSource(observer), kCFRunLoopDefaultMode);
	}

	AXEntry *entry = [AXEntry new];
	entry.observer = observer;
	entry.appElement = appElement;
	entry.pid = pid;
	entry.knownRealWindows =
	    CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	entry.queue = dispatch_queue_create(
	    "mimi.axobserver",
	    dispatch_queue_attr_make_with_qos_class(DISPATCH_QUEUE_SERIAL, QOS_CLASS_USER_INTERACTIVE, 0));
	// The seed runs before any notification. axCallback drops notifications
	// until gEntries has the entry.
	dispatch_async(entry.queue, ^{
		axSeedKnownRealWindows(entry);
	});
	gEntries[key] = entry;

	return true;
}

static void axRemoveBlock(int pid) {
	NSNumber *key = @(pid);
	AXEntry *entry = gEntries[key];
	if (!entry)
		return;

	CFRunLoopRef rl = GetRunLoop();
	if (rl) {
		CFRunLoopRemoveSource(rl, AXObserverGetRunLoopSource(entry.observer), kCFRunLoopDefaultMode);
	}
	// Blocks already on the queue retain the entry, so their events are still
	// dispatched.
	[gEntries removeObjectForKey:key];
}

bool AXInstallObserver(int pid) {
	__block bool ok = false;
	dispatch_semaphore_t sem = dispatch_semaphore_create(0);
	CFRunLoopRef rl = GetRunLoop();
	if (!rl)
		return false;

	CFRunLoopPerformBlock(rl, kCFRunLoopDefaultMode, ^{
		ok = axInstallBlock(pid);
		dispatch_semaphore_signal(sem);
	});
	CFRunLoopWakeUp(rl);
	dispatch_semaphore_wait(sem, DISPATCH_TIME_FOREVER);

	return ok;
}

void AXRemoveObserver(int pid) {
	CFRunLoopRef rl = GetRunLoop();
	if (!rl)
		return;

	dispatch_semaphore_t sem = dispatch_semaphore_create(0);
	CFRunLoopPerformBlock(rl, kCFRunLoopDefaultMode, ^{
		axRemoveBlock(pid);
		dispatch_semaphore_signal(sem);
	});
	CFRunLoopWakeUp(rl);
	dispatch_semaphore_wait(sem, DISPATCH_TIME_FOREVER);
}

void AXRemoveAllObservers(void) {
	if (!gEntries)
		return;

	CFRunLoopRef rl = GetRunLoop();
	if (!rl)
		return;

	dispatch_semaphore_t sem = dispatch_semaphore_create(0);
	CFRunLoopPerformBlock(rl, kCFRunLoopDefaultMode, ^{
		NSArray *keys = [gEntries allKeys];
		for (NSNumber *key in keys) {
			axRemoveBlock([key intValue]);
		}
		dispatch_semaphore_signal(sem);
	});
	CFRunLoopWakeUp(rl);
	dispatch_semaphore_wait(sem, DISPATCH_TIME_FOREVER);
	gEntries = nil;
}
