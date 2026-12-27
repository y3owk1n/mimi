#import "permissions.h"

#import "../native/mimi_log.h"

#import <ApplicationServices/ApplicationServices.h>
#import <Cocoa/Cocoa.h>
#import <dlfcn.h>
#import <stdatomic.h>

static int MimiRunOnMainThreadSync(int (^block)(void)) {
	if ([NSThread isMainThread]) {
		return block();
	}
	__block int result = 0;
	dispatch_sync(dispatch_get_main_queue(), ^{
		result = block();
	});
	return result;
}

// MimiAppBundleID returns the bundle ID of the app this binary sits in, or nil
// for a binary outside an app. The main bundle has no ID when mimi runs
// through a symlink such as Homebrew's, so follow the link first.
static NSString *MimiAppBundleID(void) {
	NSString *binary = NSBundle.mainBundle.executablePath.stringByResolvingSymlinksInPath;
	NSString *contents = binary.stringByDeletingLastPathComponent.stringByDeletingLastPathComponent;

	return [NSBundle bundleWithPath:contents.stringByDeletingLastPathComponent].bundleIdentifier;
}

// MimiResetPermissionDecision clears the TCC decision macOS holds for mimi
// under service, so that the next request prompts again. An unsigned build
// is a new program to TCC on every rebuild, while System Settings keeps
// showing the old entry as allowed. Without the reset the request never
// prompts and mimi never gets the permission. tccutil finds an entry only by
// bundle ID, so mimi resets nothing for a binary outside an app. Resetting
// Mimi.app there would take the permission away from an installed copy.
static int MimiResetPermissionDecision(NSString *service) {
	NSString *bundleID = MimiAppBundleID();
	if (bundleID == nil) {
		MimiLog(
		    MimiLogLevelWarn, @"permission not reset, this binary is not in an app bundle", @{@"service" : service});
		return 0;
	}

	NSTask *task = [[NSTask alloc] init];
	task.launchPath = @"/usr/bin/tccutil";
	task.arguments = @[ @"reset", service, bundleID ];

	@try {
		[task launch];
		[task waitUntilExit];

		int status = [task terminationStatus];
		if (status != 0) {
			MimiLog(
			    MimiLogLevelWarn, @"permission reset failed, the system prompt may not appear",
			    @{@"service" : service,
				  @"status" : @(status)});
			return 0;
		}
	} @catch (NSException *exception) {
		MimiLog(
		    MimiLogLevelWarn, @"permission reset failed, the system prompt may not appear",
		    @{@"service" : service, @"exception" : exception.name});
		return 0;
	}

	return 1;
}

// MimiPresentAlert runs alert as a modal, restores the accessory activation
// policy, and returns the button pressed. inFront activates mimi and floats the
// alert until the user goes to another app.
static NSModalResponse MimiPresentAlert(NSAlert *alert, BOOL inFront) {
	NSWindow *window = [alert window];

	[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
	[window center];
	if (inFront) {
		[window setLevel:NSFloatingWindowLevel];
		[window makeKeyAndOrderFront:nil];
		[NSApp activateIgnoringOtherApps:YES];
	} else {
		// Showing a modal raises it above other apps, so lower it after that.
		NSTimer *lower = [NSTimer timerWithTimeInterval:0.3
		                                        repeats:NO
		                                          block:^(NSTimer *timer) {
			                                          [window setLevel:NSNormalWindowLevel];
		                                          }];
		[[NSRunLoop currentRunLoop] addTimer:lower forMode:NSModalPanelRunLoopMode];
	}

	id resigned = [[NSNotificationCenter defaultCenter] addObserverForName:NSApplicationDidResignActiveNotification
	                                                                object:nil
	                                                                 queue:nil
	                                                            usingBlock:^(NSNotification *note) {
		                                                            [window setLevel:NSNormalWindowLevel];
	                                                            }];

	NSModalResponse response = [alert runModal];

	[[NSNotificationCenter defaultCenter] removeObserver:resigned];
	[window orderOut:nil];
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
	return response;
}

// MimiCheckAccessibilityPermissions reports whether mimi may control every
// app. Since macOS 27.3 AXIsProcessTrusted is also true when the user allowed
// only some apps, so ask about all of them there. The constants are looked up
// at runtime because older SDKs do not declare them.
int MimiCheckAccessibilityPermissions(void) {
	@autoreleasepool {
		CFStringRef *target = (CFStringRef *)dlsym(RTLD_DEFAULT, "kAXTrustedCheckOptionTargetBundleIdentifier");
		CFStringRef *allApps = (CFStringRef *)dlsym(RTLD_DEFAULT, "kAXTrustedCheckTargetAllApplications");
		if (!target || !allApps) {
			return AXIsProcessTrusted() ? 1 : 0;
		}

		NSDictionary *options = @{(__bridge id)(*target) : (__bridge id)(*allApps)};
		return AXIsProcessTrustedWithOptions((__bridge CFDictionaryRef)options) ? 1 : 0;
	}
}

// macOS 27.3 shows no Accessibility prompt.
static BOOL MimiPermissionPromptRemoved(void) {
	static const NSOperatingSystemVersion macOS273 = {27, 3, 0};
	return [[NSProcessInfo processInfo] isOperatingSystemAtLeastVersion:macOS273];
}

// MimiOpenAccessibilitySettings opens the pane that lists the apps allowed
// to control the Mac. macOS 27.3 calls it System & App Protection Override.
static void MimiOpenAccessibilitySettings(void) {
	NSURL *url = [NSURL URLWithString:@"x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"];
	if (url == nil || ![[NSWorkspace sharedWorkspace] openURL:url]) {
		MimiLog(MimiLogLevelWarn, @"accessibility settings pane did not open", nil);
	}
}

static void MimiRequestAccessibilityPermissions(void) {
	@autoreleasepool {
		MimiResetPermissionDecision(@"Accessibility");

		// On macOS 27.3 the request shows no dialog, but it still lists mimi
		// under Recently Requested. Open the pane where the user adds it.
		NSDictionary *options = @{(__bridge id)kAXTrustedCheckOptionPrompt : @YES};
		AXIsProcessTrustedWithOptions((__bridge CFDictionaryRef)options);
		if (MimiPermissionPromptRemoved() && !MimiCheckAccessibilityPermissions()) {
			MimiOpenAccessibilitySettings();
		}
	}
}

// accessibilityGranted is set once the user allows mimi, and
// accessibilityAlertUp is whether the alert asking for it is on screen. Only
// the main thread uses the second.
static atomic_bool accessibilityGranted;
static BOOL accessibilityAlertUp;

// MimiAccessibilityWasGranted closes the startup alert. The alert runs inside a
// block on the main queue, so another block there would wait for it. The alert's
// run loop takes this one.
void MimiAccessibilityWasGranted(void) {
	atomic_store(&accessibilityGranted, true);
	CFRunLoopPerformBlock(CFRunLoopGetMain(), (__bridge CFStringRef)NSModalPanelRunLoopMode, ^{
		if (accessibilityAlertUp) {
			[NSApp abortModal];
		}
	});
	CFRunLoopWakeUp(CFRunLoopGetMain());
}

// MimiShowAccessibilityPermissionStartupAlert asks for Accessibility until the
// user allows it or quits. It returns 1 when mimi can go on, 2 to quit, and 3
// when mimi has the permission but this process does not see it yet.
int MimiShowAccessibilityPermissionStartupAlert(void) {
	return MimiRunOnMainThreadSync(^int {
		@autoreleasepool {
			[NSApplication sharedApplication];

			BOOL inSettings = MimiPermissionPromptRemoved();
			NSString *steps =
			    inSettings
			        ? @"In System Settings, click +, pick Mimi under Recently Requested, then click Override System "
			          @"Protections, not Choose Apps."
			        : @"Click Request Permission, then turn on Mimi in System Settings.";
			BOOL asked = NO;

			while (!atomic_load(&accessibilityGranted) && MimiCheckAccessibilityPermissions() != 1) {
				NSAlert *alert = [[NSAlert alloc] init];
				alert.messageText = @"Accessibility Permission Needed";
				alert.informativeText = [@"Mimi needs Accessibility permission to move, resize and focus windows, "
				                         @"and to know when they change.\n\n"
				    stringByAppendingFormat:@"%@ Mimi then starts by itself.", steps];
				alert.alertStyle = NSAlertStyleWarning;

				[alert addButtonWithTitle:inSettings ? @"Open System Settings" : @"Request Permission"];
				[alert addButtonWithTitle:@"Quit"];

				// After the first request, the alert stays behind System Settings.
				accessibilityAlertUp = YES;
				NSModalResponse response = MimiPresentAlert(alert, !asked);
				accessibilityAlertUp = NO;

				if (response == NSAlertFirstButtonReturn) {
					MimiRequestAccessibilityPermissions();
					asked = YES;
				} else if (response == NSAlertSecondButtonReturn) {
					return 2;
				}
			}

			return MimiCheckAccessibilityPermissions() == 1 ? 1 : 3;
		}
	});
}

int MimiShowConfigOnboardingAlert(const char *configPath) {
	return MimiRunOnMainThreadSync(^int {
		@autoreleasepool {
			[NSApplication sharedApplication];

			NSString *path = configPath ? [NSString stringWithUTF8String:configPath] : @"~/.config/mimi/config.toml";

			NSAlert *alert = [[NSAlert alloc] init];
			alert.messageText = @"Welcome to Mimi";
			alert.informativeText =
			    [NSString stringWithFormat:@"No configuration file found.\n\nCreate a starter config at:\n%@", path];
			alert.alertStyle = NSAlertStyleInformational;

			[alert addButtonWithTitle:@"Create Config"];
			[alert addButtonWithTitle:@"Quit"];

			NSModalResponse response = MimiPresentAlert(alert, YES);

			if (response == NSAlertFirstButtonReturn) {
				return 1;
			} else if (response == NSAlertSecondButtonReturn) {
				return 2;
			}

			return 2;
		}
	});
}
