//
//  element.m
//  mimi
//

#import "mimi.h"
#import "mimi_log.h"

extern int SLSMainConnectionID(void);
extern CGError _SLPSGetFrontProcess(ProcessSerialNumber *psn);
extern CGError SLSGetConnectionIDForPSN(int cid, ProcessSerialNumber *psn, int *connection);
extern CGError SLSConnectionGetPID(int connection, pid_t *pid);
extern AXError _AXUIElementGetWindow(AXUIElementRef element, CGWindowID *number);

#import <Cocoa/Cocoa.h>

void *MimiGetFocusedApplication(void) {
	@autoreleasepool {
		AXUIElementRef systemWide = AXUIElementCreateSystemWide();
		if (systemWide) {
			AXUIElementRef focusedApp = NULL;
			AXError error =
			    AXUIElementCopyAttributeValue(systemWide, kAXFocusedApplicationAttribute, (CFTypeRef *)&focusedApp);

			CFRelease(systemWide);

			if (error == kAXErrorSuccess && focusedApp) {
				return (void *)focusedApp;
			}

			MimiLog(
			    MimiLogLevelDebug, @"AX focused application unavailable, asking NSWorkspace",
			    @{@"ax_error" : @(error)});
		}

		// Last resort only. NSWorkspace answers this out of state it refreshes
		// from the main thread's run loop, which neither the CLI nor an
		// action-serving daemon thread pumps, so it can name an application
		// that is no longer frontmost. The system-wide Accessibility query
		// above is the one that is always current.
		NSRunningApplication *front = [NSWorkspace sharedWorkspace].frontmostApplication;
		if (!front)
			return NULL;

		pid_t pid = front.processIdentifier;
		AXUIElementRef axApp = AXUIElementCreateApplication(pid);
		return (void *)axApp;
	}
}

bool MimiAXIsStandardWindow(AXUIElementRef window) {
	CFTypeRef subrole = NULL;
	if (AXUIElementCopyAttributeValue(window, kAXSubroleAttribute, &subrole) != kAXErrorSuccess || !subrole)
		return false;
	bool standard = CFEqual(subrole, kAXStandardWindowSubrole);
	CFRelease(subrole);
	return standard;
}

// How long a read in MimiFocusedStandardWindow waits for the application, in
// seconds.
static const float kMimiFocusedWindowTimeout = 0.1f;

uint32_t MimiFocusedStandardWindow(int pid) {
	AXUIElementRef app = AXUIElementCreateApplication((pid_t)pid);
	if (!app)
		return 0;
	AXUIElementSetMessagingTimeout(app, kMimiFocusedWindowTimeout);
	CFTypeRef window = NULL;
	AXError error = AXUIElementCopyAttributeValue(app, kAXFocusedWindowAttribute, &window);
	CFRelease(app);
	if (error != kAXErrorSuccess || !window)
		return 0;

	CGWindowID number = 0;
	if (CFGetTypeID(window) == AXUIElementGetTypeID()) {
		AXUIElementSetMessagingTimeout((AXUIElementRef)window, kMimiFocusedWindowTimeout);
		if (MimiAXIsStandardWindow((AXUIElementRef)window))
			_AXUIElementGetWindow((AXUIElementRef)window, &number);
	}
	CFRelease(window);
	return number;
}

int MimiFrontmostPid(void) {
	ProcessSerialNumber psn = {0, 0};
	int connection = 0;
	pid_t front = 0;
	if (_SLPSGetFrontProcess(&psn) == kCGErrorSuccess &&
	    SLSGetConnectionIDForPSN(SLSMainConnectionID(), &psn, &connection) == kCGErrorSuccess &&
	    SLSConnectionGetPID(connection, &front) == kCGErrorSuccess && front > 0)
		return front;

	void *app = MimiGetFocusedApplication();
	if (!app)
		return 0;
	pid_t pid = 0;
	AXUIElementGetPid((AXUIElementRef)app, &pid);
	CFRelease((AXUIElementRef)app);
	return pid;
}

void MimiRetainElement(void *element) {
	if (element) {
		CFRetain((AXUIElementRef)element);
	}
}

void MimiReleaseElement(void *element) {
	if (element) {
		CFRelease((AXUIElementRef)element);
	}
}

int MimiAreElementsEqual(void *element1, void *element2) {
	if (!element1 || !element2)
		return element1 == element2;

	return CFEqual((AXUIElementRef)element1, (AXUIElementRef)element2) ? 1 : 0;
}

// axRead reads one attribute, or returns NULL. It sets answered to false when
// the application did not answer in time.
static CFTypeRef axRead(AXUIElementRef element, CFStringRef attribute, bool *answered) {
	CFTypeRef value = NULL;
	AXError error = AXUIElementCopyAttributeValue(element, attribute, &value);
	if (error == kAXErrorCannotComplete)
		*answered = false;

	return error == kAXErrorSuccess ? value : NULL;
}

static bool axElementHasWindowRole(AXUIElementRef element, bool *answered) {
	CFTypeRef roleRef = axRead(element, kAXRoleAttribute, answered);
	bool isWindow = false;
	if (roleRef) {
		if (CFGetTypeID(roleRef) == CFStringGetTypeID() &&
		    CFStringCompare((CFStringRef)roleRef, CFSTR("AXWindow"), 0) == kCFCompareEqualTo) {
			isWindow = true;
		}
		CFRelease(roleRef);
	}

	return isWindow;
}

// MimiAXIsRealWindow reports whether the element is a top-level window the
// user sees as standalone. It needs the AXWindow role, the app element as
// its AX parent, and a close button. Transient AXWindow-role elements fail
// at least one check. Safari's tab-hover preview (subrole AXUnknown) and
// Chromium's extension popup have the app as parent but no close button.
// Tabs have a tab group as parent. URL bar autocomplete has no close button.
// An unreadable parent or close button fails the check, because a real
// top-level window has both and a false positive costs more than a rare
// miss. The answer holds only while the element is alive, since its
// attributes are unreadable at destroy time (see knownRealWindows in
// axobserver.m).
bool MimiAXIsRealWindow(AXUIElementRef element, AXUIElementRef appElement) {
	bool answered = true;
	return MimiAXReadRealWindow(element, appElement, &answered);
}

bool MimiAXReadRealWindow(AXUIElementRef element, AXUIElementRef appElement, bool *answered) {
	if (!axElementHasWindowRole(element, answered)) {
		return false;
	}

	CFTypeRef parentRef = axRead(element, kAXParentAttribute, answered);
	if (!parentRef) {
		return false;
	}
	bool parentIsApp = CFEqual(parentRef, appElement);
	CFRelease(parentRef);
	if (!parentIsApp) {
		return false;
	}

	CFTypeRef closeButtonRef = axRead(element, kAXCloseButtonAttribute, answered);
	bool hasCloseButton = closeButtonRef != NULL;
	if (closeButtonRef) {
		CFRelease(closeButtonRef);
	}

	return hasCloseButton;
}
