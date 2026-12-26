package native

/*
#include "dockswipe.h"
*/
import "C"

// DockSwipeAugmented reports whether a synthetic dock swipe on this macOS
// must carry the serialized IOHID payload macOS 27 began reading, after the
// MIMI_FORCE_DOCK_SWIPE_AUGMENTATION override when it is set. It is what
// mimi doctor prints so a user near that boundary can see which encoding a
// space switch is sent with.
func DockSwipeAugmented() bool {
	return bool(C.MimiDockSwipeRequiresAugmentation())
}

// DockSwipeGestureOff reports whether macOS drops every space switch because
// Swipe between full-screen applications is off in Trackpad settings.
func DockSwipeGestureOff() bool {
	return bool(C.MimiDockSwipeGestureOff())
}

// swipeGestureHint is what an error about a dropped swipe adds when the
// trackpad setting is why, and "" when it is not.
func swipeGestureHint() string {
	if !DockSwipeGestureOff() {
		return ""
	}

	return ", and Swipe between full-screen applications is off in System Settings, Trackpad"
}
