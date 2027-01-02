package native

/*
#include "mimi.h"
#include <stdlib.h>
*/
import "C"

import (
	"unsafe"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// AppWindow is one window of an application as the window server lists it:
// its number, and the id of the space it is on, which is 0 when it is on
// every space or none.
type AppWindow struct {
	Number  uint32
	SpaceID uint64
}

// FindApplication resolves a bundle identifier or a localized application
// name, case-insensitively, to the pid of the running application it names.
func FindApplication(query string) (int, error) {
	cQuery := C.CString(query)
	defer C.free(unsafe.Pointer(cQuery)) //nolint:nlreturn

	pid := int(C.MimiFindApplication(cQuery))
	if pid == 0 {
		return 0, derrors.Newf(
			derrors.CodeActionFailed,
			"no running application named %q",
			query,
		)
	}

	return pid, nil
}

// RegularApplicationPIDs lists the running applications a user sees in the
// Dock and the app switcher, by pid, which are the ones whose windows the
// daemon observes.
func RegularApplicationPIDs() []int {
	var count C.int

	cPIDs := C.MimiCopyRegularApplicationPIDs(&count)
	if cPIDs == nil || count == 0 {
		if cPIDs != nil {
			C.free(unsafe.Pointer(cPIDs))
		}

		return nil
	}
	defer C.free(unsafe.Pointer(cPIDs)) //nolint:nlreturn

	countInt := int(count)
	cSlice := (*[1 << 20]C.int)(unsafe.Pointer(cPIDs))[:countInt:countInt]
	pids := make([]int, countInt)

	for index, pid := range cSlice {
		pids[index] = int(pid)
	}

	return pids
}

// ApplicationInfo describes a running application by pid: its localized name
// and its bundle identifier. Either is "" when macOS does not report it.
type ApplicationInfo struct {
	Name     string
	BundleID string
}

// LookupApplication describes the running application with the given pid,
// reporting an error when no application has it.
func LookupApplication(pid int) (ApplicationInfo, error) {
	cName := C.MimiCopyApplicationName(C.int(pid))
	if cName == nil {
		return ApplicationInfo{}, derrors.Newf(
			derrors.CodeActionFailed,
			"no running application with pid %d",
			pid,
		)
	}
	defer C.free(unsafe.Pointer(cName)) //nolint:nlreturn

	info := ApplicationInfo{Name: C.GoString(cName)}

	cBundle := C.MimiCopyApplicationBundleID(C.int(pid))
	if cBundle != nil {
		info.BundleID = C.GoString(cBundle)

		C.free(unsafe.Pointer(cBundle))
	}

	return info, nil
}

// ApplicationWindows lists an application's real, unminimized windows on
// every space, front to back, which is most recently used first.
func ApplicationWindows(pid int) ([]AppWindow, error) {
	var count C.int

	rows := C.MimiCopyApplicationWindows(C.int(pid), &count)
	if rows == nil || count == 0 {
		if rows != nil {
			C.free(unsafe.Pointer(rows))
		}

		return nil, nil
	}
	defer C.free(unsafe.Pointer(rows)) //nolint:nlreturn

	values := unsafe.Slice(rows, int(count))
	windows := make([]AppWindow, int(count))

	for index, row := range values {
		windows[index] = AppWindow{
			Number:  uint32(row.number),
			SpaceID: uint64(row.space),
		}
	}

	return windows, nil
}

// RaiseWindowNumber brings one of an application's windows to the front by
// its window server number. The window has to be on the active space: that
// is when its application lists it through Accessibility.
func RaiseWindowNumber(pid int, number uint32) error {
	if C.MimiRaiseWindowNumber(C.int(pid), C.uint32_t(number)) == 0 {
		return derrors.Newf(
			derrors.CodeAccessibilityFailed,
			"window %d of application %d could not be raised",
			number,
			pid,
		)
	}

	return nil
}

// DropWaitingFocus stops an Activate or RaiseWindowNumber that still waits
// for its application, before its next call into it.
func DropWaitingFocus() {
	C.MimiBeginActivation()
}

// ReopenApplication reopens an application as a Dock click would. An
// application with no window opens one and comes to the front.
func ReopenApplication(pid int) error {
	if C.MimiReopenApplication(C.int(pid)) == 0 {
		return derrors.Newf(derrors.CodeActionFailed, "failed to reopen application %d", pid)
	}

	return nil
}

// HideApplication hides an application, as Command-H does.
func HideApplication(pid int) error {
	if C.MimiHideApplication(C.int(pid)) == 0 {
		return derrors.Newf(derrors.CodeActionFailed, "application %d is not running", pid)
	}

	return nil
}

// ShowOnEverySpace puts every window of an application on every space of its
// display, and the ones it opens later too. It lasts until the application quits
// or MoveApplicationToSpace moves it.
func ShowOnEverySpace(pid int) error {
	if C.MimiShowOnEverySpace(C.int(pid)) == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"macOS did not put application %d on every space",
			pid,
		)
	}

	return nil
}

// SpaceIndexes maps every Mission Control space id to its 1-based index.
func SpaceIndexes() map[uint64]int {
	spaces := Spaces()
	indexes := make(map[uint64]int, len(spaces))

	for index, space := range spaces {
		if space.ID != 0 {
			indexes[space.ID] = index + 1
		}
	}

	return indexes
}

// SetEnhancedUserInterface turns an application's enhanced accessibility
// interface on or off, under which some applications animate every move
// they are given. It reports whether the setting was on, and ok false when
// the application has no such setting.
func SetEnhancedUserInterface(pid int, enabled bool) (bool, bool) {
	on := 0
	if enabled {
		on = 1
	}

	result := int(C.MimiSetEnhancedUserInterface(C.int(pid), C.int(on)))

	return result == 1, result >= 0
}
