//
//  space.m
//  Mimi
//
//  Copyright © 2025 Mimi. All rights reserved.
//

#import "constants.h"
#import "dockswipe.h"
#import "dropzone.h"
#import "mimi.h"
#import "mimi_log.h"

#import <ApplicationServices/ApplicationServices.h>
#import <Cocoa/Cocoa.h>
#import <CoreFoundation/CoreFoundation.h>
#import <Foundation/Foundation.h>
#import <dispatch/dispatch.h>
#import <dlfcn.h>
#import <mach-o/dyld.h>
#import <mach-o/loader.h>
#import <mach-o/nlist.h>
#import <mach/mach_time.h>
#import <objc/message.h>
#import <objc/objc.h>
#import <objc/runtime.h>

#pragma mark - SkyLight External Declarations

// Private SkyLight / WindowServer symbols (not in the public SDK).
extern int SLSMainConnectionID(void);
extern CFArrayRef SLSCopyManagedDisplaySpaces(int cid);
extern CFStringRef SLSCopyManagedDisplayForSpace(int cid, uint64_t sid);
extern uint64_t SLSManagedDisplayGetCurrentSpace(int cid, CFStringRef uuid);
extern int SLSGetSpaceManagementMode(int cid);
extern CGError SLSSetActiveMenuBarDisplayIdentifier(int cid, CFStringRef uuid, CFStringRef repeat_uuid);
extern CFStringRef SLSCopyActiveMenuBarDisplayIdentifier(int cid);
extern CGError SLSGetCurrentCursorLocation(int cid, CGPoint *point);
extern AXError _AXUIElementGetWindow(AXUIElementRef element, CGWindowID *out);
// SLSMoveWindowsToManagedSpace reports nothing, so a caller that needs to know
// whether a window moved reads where it is afterwards.
extern void SLSMoveWindowsToManagedSpace(int cid, CFArrayRef window_list, uint64_t sid);

#pragma mark - Run Loop Helpers

static void mimiEnsureApplication(void) {
	static dispatch_once_t onceToken;
	dispatch_once(&onceToken, ^{
		@autoreleasepool {
			[NSApplication sharedApplication];
		}
	});
}

static void mimiPumpRunLoop(CFTimeInterval seconds) { CFRunLoopRunInMode(kCFRunLoopDefaultMode, seconds, false); }

#pragma mark - Display / Space Helpers

/// Translate a display ID to its UUID string.
/// @param did Display identifier
/// @return Retained CFStringRef (caller must CFRelease), or NULL on failure
static CFStringRef mimiDisplayUUID(uint32_t did) {
	CFUUIDRef uuidRef = CGDisplayCreateUUIDFromDisplayID(did);
	if (!uuidRef) {
		return NULL;
	}

	CFStringRef uuidStr = CFUUIDCreateString(NULL, uuidRef);
	CFRelease(uuidRef);

	return uuidStr;
}

/// Translate a display UUID string back to a display ID.
/// @param uuid UUID string
/// @return Display ID, or 0 on failure
static uint32_t mimiDisplayIDFromUUID(CFStringRef uuid) {
	if (!uuid) {
		return 0;
	}

	CFUUIDRef uuidRef = CFUUIDCreateFromString(NULL, uuid);
	if (!uuidRef) {
		return 0;
	}

	uint32_t did = CGDisplayGetDisplayIDFromUUID(uuidRef);
	CFRelease(uuidRef);

	return did;
}

/// Get the current Mission Control space for a display.
/// @param did Display identifier
/// @return Space ID, or 0 on failure
static uint64_t mimiDisplaySpaceID(uint32_t did) {
	CFStringRef uuid = mimiDisplayUUID(did);
	if (!uuid) {
		return 0;
	}

	uint64_t sid = SLSManagedDisplayGetCurrentSpace(SLSMainConnectionID(), uuid);
	CFRelease(uuid);

	return sid;
}

/// Return the center point of a display's bounds (in CG coordinates).
static CGPoint mimiDisplayCenter(uint32_t did) {
	CGRect bounds = CGDisplayBounds(did);

	return (CGPoint){bounds.origin.x + bounds.size.width / 2.0, bounds.origin.y + bounds.size.height / 2.0};
}

/// Return the display ID that currently contains the cursor.
static uint32_t mimiCursorDisplayID(void) {
	CGPoint cursor = CGPointZero;
	CGError cursorErr = SLSGetCurrentCursorLocation(SLSMainConnectionID(), &cursor);
	if (cursorErr != kCGErrorSuccess) {
		// When SkyLight fails, the point holds nothing useful, so read the
		// cursor from Core Graphics, which uses the same global coordinates.
		MimiLog(MimiLogLevelDebug, @"cursor location unavailable from SkyLight", @{@"cg_error" : @(cursorErr)});

		CGEventRef event = CGEventCreate(NULL);
		if (!event)
			return CGMainDisplayID();

		cursor = CGEventGetLocation(event);
		CFRelease(event);
	}

	uint32_t matchingDisplays[16];
	uint32_t matchingCount = 0;

	CGError err = CGGetDisplaysWithPoint(cursor, 16, matchingDisplays, &matchingCount);
	if (err == kCGErrorSuccess && matchingCount > 0) {
		return matchingDisplays[0];
	}

	// Fall back to the main display if the cursor is somehow outside every display.
	return CGMainDisplayID();
}

/// Set the active menu bar display, which updates which display is the
/// "focused" one for Space purposes.
static void mimiSetActiveMenuBarDisplay(uint32_t did) {
	CFStringRef uuid = mimiDisplayUUID(did);
	if (!uuid) {
		return;
	}

	SLSSetActiveMenuBarDisplayIdentifier(SLSMainConnectionID(), uuid, uuid);
	CFRelease(uuid);
}

#pragma mark - Public Space API

/// SLSCopyManagedDisplaySpaces space "type": a full-screen application space,
/// as opposed to a user desktop (0) or a system space.
static const int kMimiSpaceTypeFullScreen = 4;

/// Get the total number of Mission Control spaces across all displays
/// in their current ordering.
int MimiCountMissionControlSpaces(void) {
	@autoreleasepool {
		CFArrayRef displaySpaces = SLSCopyManagedDisplaySpaces(SLSMainConnectionID());
		if (!displaySpaces) {
			return 0;
		}

		int total = 0;
		CFIndex displayCount = CFArrayGetCount(displaySpaces);
		for (CFIndex i = 0; i < displayCount; i++) {
			CFDictionaryRef displayRef = (CFDictionaryRef)CFArrayGetValueAtIndex(displaySpaces, i);
			CFArrayRef spacesRef = (CFArrayRef)CFDictionaryGetValue(displayRef, CFSTR("Spaces"));
			if (!spacesRef) {
				continue;
			}

			total += (int)CFArrayGetCount(spacesRef);
		}

		CFRelease(displaySpaces);

		return total;
	}
}

MimiSpace *MimiCopySpaces(int *count) {
	*count = 0;
	@autoreleasepool {
		CFArrayRef displaySpaces = SLSCopyManagedDisplaySpaces(SLSMainConnectionID());
		if (!displaySpaces)
			return NULL;

		int total = MimiCountMissionControlSpaces();
		if (total == 0) {
			CFRelease(displaySpaces);
			return NULL;
		}

		MimiSpace *result = (MimiSpace *)calloc(total, sizeof(MimiSpace));
		if (!result) {
			CFRelease(displaySpaces);
			return NULL;
		}

		int filled = 0;
		CFIndex displayCount = CFArrayGetCount(displaySpaces);
		for (CFIndex i = 0; i < displayCount; i++) {
			CFDictionaryRef displayRef = (CFDictionaryRef)CFArrayGetValueAtIndex(displaySpaces, i);
			CFArrayRef spacesRef = (CFArrayRef)CFDictionaryGetValue(displayRef, CFSTR("Spaces"));
			if (!spacesRef)
				continue;

			CFStringRef uuid = (CFStringRef)CFDictionaryGetValue(displayRef, CFSTR("Display Identifier"));
			uint32_t did = uuid ? mimiDisplayIDFromUUID(uuid) : 0;

			uint64_t current = 0;
			CFDictionaryRef currentRef = (CFDictionaryRef)CFDictionaryGetValue(displayRef, CFSTR("Current Space"));
			CFNumberRef currentID = currentRef ? (CFNumberRef)CFDictionaryGetValue(currentRef, CFSTR("id64")) : NULL;
			if (currentID)
				CFNumberGetValue(currentID, CFNumberGetType(currentID), &current);

			CFIndex spacesCount = CFArrayGetCount(spacesRef);
			for (CFIndex j = 0; j < spacesCount && filled < total; j++) {
				CFDictionaryRef spaceRef = (CFDictionaryRef)CFArrayGetValueAtIndex(spacesRef, j);
				MimiSpace *space = &result[filled++];
				space->display = did;

				CFNumberRef sidRef = (CFNumberRef)CFDictionaryGetValue(spaceRef, CFSTR("id64"));
				if (sidRef)
					CFNumberGetValue(sidRef, CFNumberGetType(sidRef), &space->id);

				int type = 0;
				CFNumberRef typeRef = (CFNumberRef)CFDictionaryGetValue(spaceRef, CFSTR("type"));
				if (typeRef && CFNumberGetValue(typeRef, kCFNumberIntType, &type))
					space->fullScreen = type == kMimiSpaceTypeFullScreen;

				space->current = space->id != 0 && space->id == current;
			}
		}

		CFRelease(displaySpaces);
		*count = filled;
		return result;
	}
}

/// Get the space ID at the given 1-based Mission Control index.
uint64_t MimiMissionControlSpaceID(int index) {
	if (index < 1) {
		return 0;
	}

	@autoreleasepool {
		CFArrayRef displaySpaces = SLSCopyManagedDisplaySpaces(SLSMainConnectionID());
		if (!displaySpaces) {
			return 0;
		}

		uint64_t result = 0;
		int counter = 1;

		CFIndex displayCount = CFArrayGetCount(displaySpaces);
		for (CFIndex i = 0; i < displayCount; i++) {
			CFDictionaryRef displayRef = (CFDictionaryRef)CFArrayGetValueAtIndex(displaySpaces, i);
			CFArrayRef spacesRef = (CFArrayRef)CFDictionaryGetValue(displayRef, CFSTR("Spaces"));
			if (!spacesRef) {
				continue;
			}

			CFIndex spacesCount = CFArrayGetCount(spacesRef);
			for (CFIndex j = 0; j < spacesCount; j++) {
				if (counter == index) {
					CFDictionaryRef spaceRef = (CFDictionaryRef)CFArrayGetValueAtIndex(spacesRef, j);
					CFNumberRef sidRef = (CFNumberRef)CFDictionaryGetValue(spaceRef, CFSTR("id64"));
					if (sidRef) {
						CFNumberGetValue(sidRef, CFNumberGetType(sidRef), &result);
					}

					CFRelease(displaySpaces);

					return result;
				}

				counter++;
			}
		}

		CFRelease(displaySpaces);

		return 0;
	}
}

/// Get the display ID that owns a given space.
uint32_t MimiSpaceDisplayID(uint64_t sid) {
	CFStringRef uuid = SLSCopyManagedDisplayForSpace(SLSMainConnectionID(), sid);
	if (!uuid) {
		return 0;
	}

	uint32_t did = mimiDisplayIDFromUUID(uuid);
	CFRelease(uuid);

	return did;
}

uint64_t MimiDisplayActiveSpaceID(uint32_t did) { return mimiDisplaySpaceID(did); }

uint64_t MimiActiveSpaceID(void) {
	CFStringRef uuid = SLSCopyActiveMenuBarDisplayIdentifier(SLSMainConnectionID());
	uint32_t did = mimiDisplayIDFromUUID(uuid);
	if (uuid) {
		CFRelease(uuid);
	}

	// With displays sharing one set of spaces the identifier names no
	// display, and every display shows the same space anyway.
	if (!did) {
		did = mimiCursorDisplayID();
	}

	return mimiDisplaySpaceID(did);
}

// Space management mode 1 is "Displays have separate Spaces" on.
int MimiSpacesSpanDisplays(void) { return SLSGetSpaceManagementMode(SLSMainConnectionID()) != 1; }

/// Whether the space in front on a display is a full-screen application
/// space, which holds one window or a split-view pair that macOS itself lays out.
int MimiDisplaySpaceIsFullScreen(uint32_t did) {
	@autoreleasepool {
		CFStringRef uuid = mimiDisplayUUID(did);
		if (!uuid) {
			return 0;
		}

		CFArrayRef displaySpaces = SLSCopyManagedDisplaySpaces(SLSMainConnectionID());
		if (!displaySpaces) {
			CFRelease(uuid);

			return 0;
		}

		int fullScreen = 0;
		CFIndex displayCount = CFArrayGetCount(displaySpaces);
		for (CFIndex i = 0; i < displayCount; i++) {
			CFDictionaryRef displayRef = (CFDictionaryRef)CFArrayGetValueAtIndex(displaySpaces, i);
			CFStringRef identifier = (CFStringRef)CFDictionaryGetValue(displayRef, CFSTR("Display Identifier"));
			if (!identifier || CFStringCompare(identifier, uuid, 0) != kCFCompareEqualTo) {
				continue;
			}

			CFDictionaryRef current = (CFDictionaryRef)CFDictionaryGetValue(displayRef, CFSTR("Current Space"));
			CFNumberRef typeRef = current ? (CFNumberRef)CFDictionaryGetValue(current, CFSTR("type")) : NULL;
			int type = 0;
			if (typeRef && CFNumberGetValue(typeRef, kCFNumberIntType, &type)) {
				fullScreen = type == kMimiSpaceTypeFullScreen;
			}

			break;
		}

		CFRelease(displaySpaces);
		CFRelease(uuid);

		return fullScreen;
	}
}

#pragma mark - Gesture-Based Space Focus

// Private Core Graphics event field IDs used to synthesize a high-velocity
// horizontal dock swipe that the Dock treats as a real multi-finger swipe
// gesture. These constants are not part of the public SDK and require
// suppressing -Wdeprecated-declarations around the implementation.
static const int kMimiCGSEventTypeField = 55;              // kCGSEventTypeField
static const int kMimiCGSEventDockControl = 30;            // kCGSEventDockControl
static const int kMimiCGEventGestureHIDType = 110;         // kCGEventGestureHIDType
static const int kMimiIOHIDEventTypeDockSwipe = 23;        // kIOHIDEventTypeDockSwipe
static const int kMimiCGEventGestureSwipeMotion = 123;     // kCGEventGestureSwipeMotion
static const int kMimiCGGestureMotionHorizontal = 1;       // kCGGestureMotionHorizontal
static const int kMimiCGEventGestureSwipeProgress = 124;   // kCGEventGestureSwipeProgress
static const int kMimiCGEventGestureSwipeVelocityX = 129;  // kCGEventGestureSwipeVelocityX
static const int kMimiCGEventGesturePhase = 132;           // kCGEventGesturePhase
static const int kMimiCGSGesturePhaseBegan = 1;            // kCGSGesturePhaseBegan
static const int kMimiCGSGesturePhaseChanged = 2;          // kCGSGesturePhaseChanged
static const int kMimiCGSGesturePhaseEnded = 4;            // kCGSGesturePhaseEnded

// Additional fields the Dock requires on macOS 27+, alongside the serialized
// IOHID payload built in dockswipe.m. See MimiDockSwipeRequiresAugmentation.
static const int kMimiCGEventGestureSwipePositionX = 125;     // kCGEventGestureSwipePositionX
static const int kMimiCGEventGesturePhaseAlias = 134;         // kCGEventGesturePhaseAlias
static const int kMimiCGEventGestureZoomDeltaY = 138;         // kCGEventGestureZoomDeltaY
static const int kMimiCGEventSourceUnixProcessIDAlias = 169;  // kCGEventSourceUnixProcessIDAlias
static const double kMimiDockSwipeAugmentedZoomDeltaY = 3.0;  // empirically required
static const double kMimiDockSwipeAugmentedPositionX = 0.1;   // empirically required
static const double kMimiDockSwipeVelocity = 9999.0;          // high enough to skip the animation

/// Return the 1-based index of a space among its display's spaces, or 0 when
/// no display holds it. display receives that display's position in the
/// managed display list. The lookup matches the space by id, not the display
/// by UUID, because with "Displays have separate Spaces" off the list names its
/// one display "Main".
static int mimiLocalSpaceIndex(uint64_t sid, CFIndex *display) {
	CFArrayRef displaySpaces = SLSCopyManagedDisplaySpaces(SLSMainConnectionID());
	if (!displaySpaces) {
		return 0;
	}

	int localIndex = 0;
	CFIndex displayCount = CFArrayGetCount(displaySpaces);
	for (CFIndex i = 0; i < displayCount && localIndex == 0; i++) {
		CFDictionaryRef displayRef = (CFDictionaryRef)CFArrayGetValueAtIndex(displaySpaces, i);
		CFArrayRef spacesRef = (CFArrayRef)CFDictionaryGetValue(displayRef, CFSTR("Spaces"));
		if (!spacesRef) {
			continue;
		}

		CFIndex spacesCount = CFArrayGetCount(spacesRef);
		for (CFIndex j = 0; j < spacesCount; j++) {
			CFDictionaryRef spaceRef = (CFDictionaryRef)CFArrayGetValueAtIndex(spacesRef, j);
			CFNumberRef sidRef = (CFNumberRef)CFDictionaryGetValue(spaceRef, CFSTR("id64"));
			uint64_t curSid = 0;
			if (sidRef && CFNumberGetValue(sidRef, kCFNumberSInt64Type, &curSid) && curSid == sid) {
				localIndex = (int)j + 1;
				*display = i;
				break;
			}
		}
	}

	CFRelease(displaySpaces);
	return localIndex;
}

/// Return the sign macOS 27 reads from its raw HID dock-swipe payload. The
/// setting reverses synthetic swipes too, so it cannot use the gesture's
/// logical direction unchanged.
static double mimiAugmentedDockSwipeSign(double sign) {
	bool naturalScrolling = true;
	CFPropertyListRef value =
	    CFPreferencesCopyAppValue(CFSTR("com.apple.swipescrolldirection"), kCFPreferencesAnyApplication);
	if (value) {
		if (CFGetTypeID(value) == CFBooleanGetTypeID()) {
			naturalScrolling = CFBooleanGetValue((CFBooleanRef)value);
		}

		CFRelease(value);
	}

	return naturalScrolling ? -sign : sign;
}

#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"

/// Build one phase of a synthetic dock swipe for macOS 27+, carrying both the
/// extra gesture fields and the serialized IOHID payload the Dock now reads.
/// @param phase kCGSGesturePhase value for this event
/// @param rawSign Direction as the Dock's raw HID payload reads it
/// @return Retained CGEventRef (caller must CFRelease), or NULL on failure
static CGEventRef mimiCreateAugmentedDockSwipeEvent(int phase, double rawSign) {
	CGEventRef event = CGEventCreate(NULL);
	if (!event) {
		return NULL;
	}

	CGEventSetIntegerValueField(event, kMimiCGSEventTypeField, kMimiCGSEventDockControl);
	CGEventSetIntegerValueField(event, kMimiCGEventGestureHIDType, kMimiIOHIDEventTypeDockSwipe);
	CGEventSetIntegerValueField(event, kMimiCGEventGestureSwipeMotion, kMimiCGGestureMotionHorizontal);
	CGEventSetIntegerValueField(event, kMimiCGEventGesturePhase, phase);
	CGEventSetIntegerValueField(event, kMimiCGEventGesturePhaseAlias, phase);

	CGEventSetDoubleValueField(event, kMimiCGEventGestureSwipeProgress, rawSign);
	CGEventSetDoubleValueField(event, kMimiCGEventGestureSwipePositionX, kMimiDockSwipeAugmentedPositionX);
	CGEventSetDoubleValueField(event, kMimiCGEventGestureZoomDeltaY, kMimiDockSwipeAugmentedZoomDeltaY);
	CGEventSetDoubleValueField(event, kMimiCGEventSourceUnixProcessIDAlias, (double)mach_absolute_time());

	// Only the ending phase carries velocity, matching a real trackpad lift.
	if (phase == kMimiCGSGesturePhaseEnded) {
		CGEventSetDoubleValueField(event, kMimiCGEventGestureSwipeVelocityX, rawSign * kMimiDockSwipeVelocity);
	}

	CGEventRef augmented = MimiDockSwipeAugment(event);
	CFRelease(event);

	return augmented;
}

/// Post one whole synthetic swipe as the began/changed/ended phase sequence a
/// real trackpad produces. macOS 27 rejects the abbreviated began/ended pair
/// the legacy path gets away with.
/// @return true if every phase was posted
static bool mimiPostAugmentedDockSwipe(double sign) {
	static const int phases[] = {kMimiCGSGesturePhaseBegan, kMimiCGSGesturePhaseChanged, kMimiCGSGesturePhaseEnded};
	double rawSign = mimiAugmentedDockSwipeSign(sign);

	for (size_t i = 0; i < sizeof(phases) / sizeof(phases[0]); i++) {
		CGEventRef event = mimiCreateAugmentedDockSwipeEvent(phases[i], rawSign);
		if (!event) {
			return false;
		}

		CGEventPost(kCGSessionEventTap, event);
		CFRelease(event);
	}

	return true;
}

#pragma clang diagnostic pop

static bool mimiSwitchHoldingWindow(uint32_t did, uint64_t sid);

/// Focus a space using a synthetic high-velocity horizontal dock swipe
/// gesture to skip the standard Mission Control swipe animation — macOS
/// exposes no public API to activate a space directly.
///
/// Technique attribution: reverse-engineered from BetterTouchTool. Prior
/// art: https://github.com/jurplel/InstantSpaceSwitcher and the wacom-driver-fix
/// project by thenickdude.
int MimiFocusSpaceUsingGesture(uint32_t new_did, uint64_t new_sid) {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"

	mimiEnsureApplication();

	uint32_t curDid = mimiCursorDisplayID();
	CGPoint point = mimiDisplayCenter(new_did);
	bool focusDisplay = curDid != new_did;

	if (focusDisplay) {
		CGWarpMouseCursorPosition(point);
		// Give the system a moment to process the warp before querying the
		// current space on the target display.
		mimiPumpRunLoop(kMimiSpaceGestureProcessingDelay);
	}

	// After any warp, resolve the swipe count using per-display local space
	// indices. Swipe gestures navigate spaces on the active display only, so
	// the global Mission Control index distance is wrong when crossing displays.
	uint64_t fromSid = mimiDisplaySpaceID(new_did);
	CFIndex fromDisplay = -1;
	CFIndex toDisplay = -1;
	int fromIdx = mimiLocalSpaceIndex(fromSid, &fromDisplay);
	int toIdx = mimiLocalSpaceIndex(new_sid, &toDisplay);

	// Without both spaces on one display there is no swipe count to post.
	if (fromIdx == 0 || toIdx == 0 || fromDisplay != toDisplay) {
		MimiLog(
		    MimiLogLevelDebug, @"space gesture, local index unresolved",
		    @{@"display" : @(new_did),
			  @"from_index" : @(fromIdx),
			  @"to_index" : @(toIdx)});

		return kMimiSpaceGestureUnresolved;
	}

	int count = abs(toIdx - fromIdx);
	if (count == 0) {
		// Already on the correct local space on the target display. Make sure
		// the menu bar is on the right display when crossing displays.
		mimiPumpRunLoop(kMimiSpaceGestureProcessingDelay);

		if (focusDisplay) {
			mimiSetActiveMenuBarDisplay(new_did);
		}

		return 1;
	}

	if (!focusDisplay && MimiLeftMouseButtonDown() && mimiSwitchHoldingWindow(new_did, new_sid)) {
		return 1;
	}

	double sign = (toIdx - fromIdx) > 0 ? 1.0 : -1.0;

	if (MimiDockSwipeRequiresAugmentation()) {
		// Post every swipe back to back. A pause on a space the jump passes
		// through lets that space's app start activating. On macOS 27.3 the
		// activation finishes after the jump, and macOS slides the display back.
		for (int i = 0; i < count; i++) {
			if (!mimiPostAugmentedDockSwipe(sign)) {
				return 0;
			}
		}
	} else {
		CGEventRef event = CGEventCreate(NULL);
		if (!event) {
			return 0;
		}

		CGEventSetIntegerValueField(event, kMimiCGSEventTypeField, kMimiCGSEventDockControl);
		CGEventSetIntegerValueField(event, kMimiCGEventGestureHIDType, kMimiIOHIDEventTypeDockSwipe);
		CGEventSetIntegerValueField(event, kMimiCGEventGestureSwipeMotion, kMimiCGGestureMotionHorizontal);
		CGEventSetDoubleValueField(event, kMimiCGEventGestureSwipeProgress, sign);
		CGEventSetDoubleValueField(event, kMimiCGEventGestureSwipeVelocityX, sign * kMimiDockSwipeVelocity);

		for (int i = 0; i < count; i++) {
			CGEventSetIntegerValueField(event, kMimiCGEventGesturePhase, kMimiCGSGesturePhaseBegan);
			CGEventPost(kCGSessionEventTap, event);
			CGEventSetIntegerValueField(event, kMimiCGEventGesturePhase, kMimiCGSGesturePhaseEnded);
			CGEventPost(kCGSessionEventTap, event);
			mimiPumpRunLoop(kMimiSpaceGestureProcessingDelay);
		}

		CFRelease(event);
	}

	mimiPumpRunLoop(kMimiSpaceGestureProcessingDelay * (CFTimeInterval)count + kMimiSpaceGestureProcessingDelay);

	if (focusDisplay) {
		mimiSetActiveMenuBarDisplay(new_did);
	}

	return 1;

#pragma clang diagnostic pop
}

#pragma mark - Mach-O / Symbol Resolution Helpers

static struct mach_header_64 *mimi_macho_find_image_header(const char *target_name, uint64_t *slide) {
	uint32_t image_count = _dyld_image_count();
	for (uint32_t i = 0; i < image_count; ++i) {
		const char *image_name = _dyld_get_image_name(i);
		if (!image_name)
			continue;
		if (strcmp(image_name, target_name) == 0) {
			*slide = _dyld_get_image_vmaddr_slide(i);
			return (struct mach_header_64 *)_dyld_get_image_header(i);
		}
	}
	return NULL;
}

static struct segment_command_64 *mimi_macho_find_linkedit_segment(struct mach_header_64 *header) {
	uint64_t offset = sizeof(struct mach_header_64);
	for (uint32_t i = 0; i < header->ncmds; ++i) {
		struct load_command *cmd = (struct load_command *)(((uint8_t *)header) + offset);
		if (cmd->cmd == LC_SEGMENT_64) {
			struct segment_command_64 *segment = (struct segment_command_64 *)cmd;
			if (strcmp(segment->segname, SEG_LINKEDIT) == 0) {
				return segment;
			}
		}
		offset += cmd->cmdsize;
	}
	return NULL;
}

static struct symtab_command *mimi_macho_find_symtab_command(struct mach_header_64 *header) {
	uint64_t offset = sizeof(struct mach_header_64);
	for (uint32_t i = 0; i < header->ncmds; ++i) {
		struct load_command *cmd = (struct load_command *)(((uint8_t *)header) + offset);
		if (cmd->cmd == LC_SYMTAB) {
			return (struct symtab_command *)cmd;
		}
		offset += cmd->cmdsize;
	}
	return NULL;
}

static void *mimi_macho_find_symbol(const char *target_image, const char *target_symbol) {
	uint64_t slide = 0;
	struct mach_header_64 *header = mimi_macho_find_image_header(target_image, &slide);
	if (!header)
		return NULL;
	struct segment_command_64 *linkedit_segment = mimi_macho_find_linkedit_segment(header);
	if (!linkedit_segment)
		return NULL;
	struct symtab_command *symtab_command = mimi_macho_find_symtab_command(header);
	if (!symtab_command)
		return NULL;
	uint32_t symbol_count = symtab_command->nsyms;
	void *symbol_str = (void *)(linkedit_segment->vmaddr - linkedit_segment->fileoff) + symtab_command->stroff + slide;
	void *symbol_sym = (void *)(linkedit_segment->vmaddr - linkedit_segment->fileoff) + symtab_command->symoff + slide;
	for (uint32_t i = 0; i < symbol_count; ++i) {
		struct nlist_64 *list = (void *)symbol_sym + (i * sizeof(struct nlist_64));
		char *symbol_name = (char *)symbol_str + list->n_un.n_strx;
		if (strcmp(symbol_name, target_symbol) == 0) {
			return (void *)(list->n_value + slide);
		}
	}
	return NULL;
}

#pragma mark - Public Display Helpers

/// Return the display ID that currently contains the cursor.
uint32_t MimiCursorDisplayID(void) { return mimiCursorDisplayID(); }

/// Activate a display by setting it as the active menu bar display.
/// This keeps WindowServer's event routing state coherent when windows
/// are moved across displays.
void MimiActivateDisplay(uint32_t did) { mimiSetActiveMenuBarDisplay(did); }

#pragma mark - Window-to-Space Movement

// Private SkyLight API — undocumented, unsupported, may break on any
// macOS update. Dynamically resolved so the tool degrades gracefully, but
// no guarantees are made about future compatibility.
@protocol SLSBridgedMoveWindowsToManagedSpaceOperationProtocol <NSObject>
- (instancetype)initWithWindows:(id)windows spaceID:(uint64_t)spaceID;
@end

extern CFArrayRef SLSCopySpacesForWindows(int cid, int mask, CFArrayRef windows);
// Binds every window of a process to one space, as the Dock's Assign To menu
// does, and moves them there. Space 0 drops the binding and leaves the
// windows where they are. It reports success either way.
extern CGError SLSProcessAssignToSpace(int cid, pid_t pid, uint64_t sid);
extern CGError SLSGetSymbolicHotKeyValue(int hotKey, unichar *character, unichar *keyCode, uint64_t *modifiers);
extern bool SLSIsSymbolicHotKeyEnabled(int hotKey);
extern CGError SLSSetSymbolicHotKeyEnabled(int hotKey, bool enabled);

// Symbolic hotkeys for Move left a space, Move right a space, and Switch to
// Desktop 1, the first of sixteen numbered in a row.
static const int kMimiHotKeySpaceLeft = 79;
static const int kMimiHotKeySpaceRight = 81;
static const int kMimiHotKeyDesktop1 = 118;
static const int kMimiHotKeyDesktopCount = 16;

// CoreDockSendDragWindowMessage messages. Between start and end the Dock
// takes the window along on every space switch, as when you hold a window by
// its title bar and switch. End clears the Dock's held window, whatever
// window it names. While the Dock holds a window it drops every dock swipe.
static const int kMimiDockDragWindowStart = 1;
static const int kMimiDockDragWindowEnd = 2;
typedef void (*MimiDockDragWindowFn)(int message, uint32_t window);

static const CFTimeInterval kMimiDockCarryTimeout = 1.5;
static const CFTimeInterval kMimiDockCarryDwell = 0.15;

/// SLSCopySpacesForWindows mask for current, other, and full-screen spaces.
static const int kMimiSpacesMaskAll = 0x7;

static MimiDockDragWindowFn mimiDockDragWindow(void) {
	static MimiDockDragWindowFn fn = NULL;
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		fn = (MimiDockDragWindowFn)dlsym(RTLD_DEFAULT, "CoreDockSendDragWindowMessage");
	});

	return fn;
}

static bool mimiAwaitWindowOnSpace(uint32_t number, uint64_t sid, CFTimeInterval timeout) {
	CFAbsoluteTime deadline = CFAbsoluteTimeGetCurrent() + timeout;
	while (MimiSpaceForWindowNumber(number) != sid) {
		if (CFAbsoluteTimeGetCurrent() >= deadline) {
			return false;
		}

		mimiPumpRunLoop(0.005);
	}

	return true;
}

static bool mimiAwaitDisplaySpaceChange(uint32_t did, uint64_t from, CFTimeInterval timeout) {
	CFAbsoluteTime deadline = CFAbsoluteTimeGetCurrent() + timeout;
	while (mimiDisplaySpaceID(did) == from) {
		if (CFAbsoluteTimeGetCurrent() >= deadline) {
			return false;
		}

		mimiPumpRunLoop(0.005);
	}

	return true;
}

/// Move a window with the SkyLight calls that worked up to macOS 27.2. On
/// 27.3 WindowManager rejects the bridged operation from any client but the
/// Dock, and the older call moves only the caller's own windows, so both are
/// skipped there.
static bool mimiMoveWindowBySkyLight(uint32_t number, uint64_t sid) {
	static const NSOperatingSystemVersion macOS273 = {27, 3, 0};
	if ([[NSProcessInfo processInfo] isOperatingSystemAtLeastVersion:macOS273]) {
		return false;
	}

	CGWindowID windowId = number;
	CFNumberRef windowNumber = CFNumberCreate(NULL, kCFNumberSInt32Type, &windowId);
	if (!windowNumber) {
		return false;
	}
	CFArrayRef windowList = CFArrayCreate(NULL, (const void **)&windowNumber, 1, &kCFTypeArrayCallBacks);
	CFRelease(windowNumber);
	if (!windowList) {
		return false;
	}

	static int64_t (*SLSPerformAsynchronousBridgedWindowManagementOperation)(void *) = NULL;
	static dispatch_once_t onceToken;
	dispatch_once(&onceToken, ^{
		SLSPerformAsynchronousBridgedWindowManagementOperation = (int64_t (*)(void *))mimi_macho_find_symbol(
		    "/System/Library/PrivateFrameworks/SkyLight.framework/Versions/A/SkyLight",
		    "__"
		    "ZL54SLSPerformAsynchronousBridgedWindowManagementOperationP47SLSAsynchronousBridgedWindowManagementOperati"
		    "on");
	});

	Class cls = SLSPerformAsynchronousBridgedWindowManagementOperation
	                ? objc_getClass("SLSBridgedMoveWindowsToManagedSpaceOperation")
	                : Nil;

	// Which path moves windows depends on the macOS release, and a move
	// that does nothing is easier to explain knowing which one ran.
	static dispatch_once_t pathOnce;
	dispatch_once(&pathOnce, ^{
		MimiLog(
		    MimiLogLevelInfo, @"window to space move path chosen", @{
			    @"bridged" : @(cls != Nil),
			    @"bridged_symbol" : @(SLSPerformAsynchronousBridgedWindowManagementOperation != NULL),
		    });
	});

	id operation = cls ? [(id<SLSBridgedMoveWindowsToManagedSpaceOperationProtocol>)[cls alloc]
	                         initWithWindows:(__bridge id)windowList
	                                 spaceID:sid]
	                   : nil;
	if (operation) {
		SLSPerformAsynchronousBridgedWindowManagementOperation((__bridge void *)operation);
	} else {
		SLSMoveWindowsToManagedSpace(SLSMainConnectionID(), windowList, sid);
	}

	CFRelease(windowList);

	// Neither call reports anything, so the move worked only if the window
	// is on the space once the window server has processed it.
	return mimiAwaitWindowOnSpace(number, sid, kMimiMoveWindowProcessingDelay);
}

/// The windows of a process that sit on a space, minimized ones included.
/// These are the windows SLSProcessAssignToSpace moves.
static NSArray<NSNumber *> *mimiProcessSpaceWindows(pid_t pid) {
	NSArray<NSDictionary *> *windows = CFBridgingRelease(
	    CGWindowListCopyWindowInfo(kCGWindowListOptionAll | kCGWindowListExcludeDesktopElements, kCGNullWindowID));

	NSMutableArray<NSNumber *> *onSpaces = [NSMutableArray array];
	for (NSDictionary *info in windows) {
		if ([info[(__bridge NSString *)kCGWindowOwnerPID] intValue] != pid ||
		    [info[(__bridge NSString *)kCGWindowLayer] intValue] != 0) {
			continue;
		}

		NSNumber *number = info[(__bridge NSString *)kCGWindowNumber];
		NSArray *spaces = number ? CFBridgingRelease(SLSCopySpacesForWindows(
		                               SLSMainConnectionID(), kMimiSpacesMaskAll, (__bridge CFArrayRef) @[ number ]))
		                         : nil;
		if (spaces.count > 0) {
			[onSpaces addObject:number];
		}
	}

	return onSpaces;
}

/// Assign a process to a space, which moves every window it has there at
/// once with no space switch, then drop the binding so its new windows open
/// where they normally would. Returns true once every window in windows is
/// on the space.
static bool mimiAssignProcessToSpace(pid_t pid, NSArray<NSNumber *> *windows, uint64_t sid) {
	int cid = SLSMainConnectionID();
	SLSProcessAssignToSpace(cid, pid, sid);
	bool moved = true;
	for (NSNumber *number in windows) {
		moved = mimiAwaitWindowOnSpace(number.unsignedIntValue, sid, kMimiMoveWindowProcessingDelay) && moved;
	}
	SLSProcessAssignToSpace(cid, pid, 0);

	return moved;
}

/// Move a window by assigning its application to the space. That moves
/// every window the application has, so it runs only when the window is the
/// only one.
static bool mimiMoveWindowByProcess(uint32_t number, uint64_t sid) {
	pid_t pid = (pid_t)MimiWindowOwnerPID(number);
	if (pid <= 0) {
		return false;
	}

	NSArray<NSNumber *> *windows = mimiProcessSpaceWindows(pid);

	return windows.count == 1 && windows.firstObject.unsignedIntValue == number &&
	       mimiAssignProcessToSpace(pid, windows, sid);
}

/// The N of the Switch to Desktop N shortcut that shows space sid, or 0 when
/// it has none. macOS numbers the desktops of all displays in one sequence
/// and skips full-screen spaces.
static int mimiDesktopShortcutNumber(uint64_t sid) {
	NSArray *displaySpaces = CFBridgingRelease(SLSCopyManagedDisplaySpaces(SLSMainConnectionID()));
	int desktop = 0;
	for (NSDictionary *display in displaySpaces) {
		for (NSDictionary *space in display[@"Spaces"]) {
			if ([space[@"type"] intValue] == kMimiSpaceTypeFullScreen) {
				continue;
			}

			desktop++;
			if ([space[@"id64"] unsignedLongLongValue] == sid) {
				return desktop <= kMimiHotKeyDesktopCount ? desktop : 0;
			}
		}
	}

	return 0;
}

/// The shortcut number the Dock carry uses for space sid. It is 0 with
/// several displays, where the carry uses the arrows.
static int mimiDesktopNumber(uint64_t sid) {
	NSArray *displaySpaces = CFBridgingRelease(SLSCopyManagedDisplaySpaces(SLSMainConnectionID()));

	return displaySpaces.count == 1 ? mimiDesktopShortcutNumber(sid) : 0;
}

/// Press a symbolic hotkey's key with its modifiers, as the keyboard would.
static bool mimiPostSymbolicHotKey(int hotKey) {
	unichar character = 0;
	unichar keyCode = 0;
	uint64_t modifiers = 0;
	if (SLSGetSymbolicHotKeyValue(hotKey, &character, &keyCode, &modifiers) != kCGErrorSuccess) {
		return false;
	}

	CGEventRef down = CGEventCreateKeyboardEvent(NULL, keyCode, true);
	CGEventRef up = CGEventCreateKeyboardEvent(NULL, keyCode, false);
	if (down && up) {
		CGEventSetFlags(down, (CGEventFlags)modifiers);
		CGEventSetFlags(up, (CGEventFlags)modifiers);
		CGEventPost(kCGHIDEventTap, down);
		CGEventPost(kCGHIDEventTap, up);
	}

	if (down) {
		CFRelease(down);
	}
	if (up) {
		CFRelease(up);
	}

	return down && up;
}

/// Switch to a space with its Switch to Desktop N shortcut. macOS drops
/// swipes while the mouse button is down. The shortcut still works then, and
/// macOS moves a dragged window to the space too.
/// @return false if the space has no such shortcut
static bool mimiSwitchHoldingWindow(uint32_t did, uint64_t sid) {
	int desktop = mimiDesktopShortcutNumber(sid);
	if (desktop == 0) {
		return false;
	}

	// The numbered shortcuts are off by default. Turn this one on for the
	// press, and off again once the switch starts.
	int hotKey = kMimiHotKeyDesktop1 + desktop - 1;
	bool enabled = SLSIsSymbolicHotKeyEnabled(hotKey);
	if (!enabled) {
		SLSSetSymbolicHotKeyEnabled(hotKey, true);
	}

	uint64_t before = mimiDisplaySpaceID(did);
	if (mimiPostSymbolicHotKey(hotKey)) {
		mimiAwaitDisplaySpaceChange(did, before, kMimiDockCarryTimeout);
	}

	if (!enabled) {
		SLSSetSymbolicHotKeyEnabled(hotKey, false);
	}

	return true;
}

/// Move a window by having the Dock hold it while the space shortcut
/// switches to the space, which is how the Dock carries a window dragged by
/// its title bar. The Dock moves the window as the switch starts, but the
/// switch slides as a keyboard one does. The window must be on the space in
/// front on the target's display. With stay false the display returns to
/// the space it was on.
static MimiMoveResult mimiCarryWindowWithDock(uint32_t number, uint64_t sid, bool stay) {
	MimiDockDragWindowFn drag = mimiDockDragWindow();
	uint32_t did = MimiSpaceDisplayID(sid);
	uint64_t from = MimiSpaceForWindowNumber(number);
	CFIndex fromDisplay = -1;
	CFIndex toDisplay = -1;
	int fromIdx = from ? mimiLocalSpaceIndex(from, &fromDisplay) : 0;
	int toIdx = mimiLocalSpaceIndex(sid, &toDisplay);
	if (!drag || did == 0 || from != mimiDisplaySpaceID(did) || fromIdx == 0 || toIdx == 0 ||
	    fromDisplay != toDisplay) {
		MimiLog(
		    MimiLogLevelDebug, @"dock carry unavailable", @{
			    @"window" : @(number),
			    @"from_index" : @(fromIdx),
			    @"to_index" : @(toIdx),
			    @"in_front" : @(from != 0 && from == mimiDisplaySpaceID(did))
		    });

		return MimiMoveFailed;
	}

	int desktop = mimiDesktopNumber(sid);
	int hotKey =
	    desktop ? kMimiHotKeyDesktop1 + desktop - 1 : (toIdx > fromIdx ? kMimiHotKeySpaceRight : kMimiHotKeySpaceLeft);
	int presses = desktop ? 1 : abs(toIdx - fromIdx);

	// The numbered shortcuts are off by default. Turn the one in use on for
	// the press and back off after.
	bool enabled = SLSIsSymbolicHotKeyEnabled(hotKey);
	if (!enabled) {
		SLSSetSymbolicHotKeyEnabled(hotKey, true);
	}

	// When the window is the last one on its space, its application stays
	// active there with no window. On the way back macOS would switch to the
	// window again. Give the desktop focus first, as clicking an empty space
	// does, so the Dock brings the desktop back instead.
	NSArray *fromWindows = CFBridgingRelease(MimiCopyRealWindowsOnSpaces((__bridge CFArrayRef) @[ @(from) ], NULL));
	if (!stay && fromWindows.count == 1 && [fromWindows.firstObject unsignedIntValue] == number) {
		[[NSRunningApplication runningApplicationsWithBundleIdentifier:@"com.apple.finder"].firstObject
		    activateWithOptions:0];
		mimiPumpRunLoop(kMimiSpaceGestureProcessingDelay);
	}

	// End first, in case a carry that crashed left the Dock holding a window.
	drag(kMimiDockDragWindowEnd, 0);
	drag(kMimiDockDragWindowStart, number);
	mimiPumpRunLoop(kMimiSpaceGestureProcessingDelay);

	bool switched = true;
	for (int i = 0; i < presses && switched; i++) {
		uint64_t before = mimiDisplaySpaceID(did);
		switched = mimiPostSymbolicHotKey(hotKey) && mimiAwaitDisplaySpaceChange(did, before, kMimiDockCarryTimeout);
	}

	drag(kMimiDockDragWindowEnd, number);
	if (!enabled) {
		SLSSetSymbolicHotKeyEnabled(hotKey, false);
	}

	bool moved = MimiSpaceForWindowNumber(number) == sid;
	MimiLog(
	    MimiLogLevelDebug, @"dock carry finished", @{
		    @"window" : @(number),
		    @"desktop" : @(desktop),
		    @"presses" : @(presses),
		    @"switched" : @(switched),
		    @"moved" : @(moved)
	    });

	if (stay) {
		return moved ? MimiMoveDone : MimiMoveFailed;
	}

	// Arriving on a space activates the application in front there. If mimi
	// leaves before that finishes, macOS switches back to that space when it
	// does, so wait first.
	mimiPumpRunLoop(kMimiDockCarryDwell);

	// The Dock drops a swipe that comes too soon after it lets go, so post
	// the way back until the display shows the start again.
	for (int attempt = 0; attempt < 3 && mimiDisplaySpaceID(did) != from; attempt++) {
		uint64_t current = mimiDisplaySpaceID(did);
		MimiFocusSpaceUsingGesture(did, from);
		mimiAwaitDisplaySpaceChange(did, current, kMimiDockCarryTimeout / 5);
	}

	// The Dock focused the window on the space it went to, so its
	// application would bring the display back to it. Focus the next window
	// on the space it left, as macOS does when a window leaves a space.
	for (NSNumber *other in fromWindows) {
		uint32_t next = other.unsignedIntValue;
		if (next != number) {
			MimiRaiseWindowNumber(MimiWindowOwnerPID(next), next);
			break;
		}
	}

	if (!moved) {
		return MimiMoveFailed;
	}

	return mimiDisplaySpaceID(did) == from ? MimiMoveDone : MimiMoveDisplayNotBack;
}

int MimiMoveWindowToSpace(void *windowElement, uint64_t spaceID, int stay) {
	if (!windowElement) {
		return 0;
	}

	CGWindowID windowId = 0;
	AXError err = _AXUIElementGetWindow((AXUIElementRef)windowElement, &windowId);
	if (err != kAXErrorSuccess || windowId == 0) {
		MimiLog(MimiLogLevelDebug, @"_AXUIElementGetWindow failed", @{@"ax_error" : @(err), @"window" : @(windowId)});
		return 0;
	}

	return MimiMoveWindowNumberToSpace(windowId, spaceID, stay);
}

int MimiMoveWindowNumberToSpace(uint32_t number, uint64_t spaceID, int stay) {
	if (number == 0) {
		return MimiMoveFailed;
	}

	mimiEnsureApplication();

	if (MimiSpaceForWindowNumber(number) == spaceID) {
		return MimiMoveDone;
	}

	if (mimiMoveWindowBySkyLight(number, spaceID) || mimiMoveWindowByProcess(number, spaceID)) {
		return MimiMoveDone;
	}

	MimiMoveResult result = mimiCarryWindowWithDock(number, spaceID, stay != 0);
	if (result != MimiMoveFailed) {
		return result;
	}

	MimiLog(
	    MimiLogLevelDebug, @"window not on its new space after the move",
	    @{@"window" : @(number),
		  @"space" : @(spaceID)});

	return MimiMoveFailed;
}

int MimiMoveApplicationToSpace(int pid, uint64_t spaceID) {
	@autoreleasepool {
		NSArray<NSNumber *> *windows = mimiProcessSpaceWindows((pid_t)pid);
		if (windows.count == 0) {
			MimiLog(MimiLogLevelDebug, @"application has no window on a space", @{@"pid" : @(pid)});
			return 0;
		}

		return mimiAssignProcessToSpace((pid_t)pid, windows, spaceID) ? 1 : 0;
	}
}

void MimiEndDockWindowCarry(void) {
	MimiDockDragWindowFn drag = mimiDockDragWindow();
	if (drag) {
		drag(kMimiDockDragWindowEnd, 0);
	}
}
