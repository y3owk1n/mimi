package permissions

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=14.0
#cgo LDFLAGS: -mmacosx-version-min=14.0 -framework Cocoa -framework ApplicationServices
#include <stdlib.h>
#include "permissions.h"
*/
import "C"

import (
	"time"
	"unsafe"

	derrors "github.com/y3owk1n/mimi/internal/errors"
	// MimiLog, which permissions.m calls, is defined in native.
	_ "github.com/y3owk1n/mimi/internal/native"
)

// ConfigOnboardingChoice represents the user's choice in the config onboarding alert.
type ConfigOnboardingChoice int

// AccessibilityStartupChoice represents the user's choice in the startup permission alert.
type AccessibilityStartupChoice int

const (
	// ConfigOnboardingCreate indicates the user chose to create a config file.
	ConfigOnboardingCreate ConfigOnboardingChoice = 1
	// ConfigOnboardingQuit indicates the user chose to quit.
	ConfigOnboardingQuit ConfigOnboardingChoice = 2

	// AccessibilityStartupGranted indicates accessibility permission is granted.
	AccessibilityStartupGranted AccessibilityStartupChoice = 1
	// AccessibilityStartupQuit indicates the user chose to quit.
	AccessibilityStartupQuit AccessibilityStartupChoice = 2
	// AccessibilityStartupRestartRequired indicates mimi has the permission, and has to start again to use it.
	AccessibilityStartupRestartRequired AccessibilityStartupChoice = 3
)

// CheckResult holds the results of a permissions check.
type CheckResult struct {
	Accessibility    bool
	AccessibilityMsg string
}

// Check verifies that mimi may control every app through Accessibility. On
// macOS 27.3 a grant for chosen apps only does not count.
func Check() CheckResult {
	trusted := C.MimiCheckAccessibilityPermissions() != 0
	res := CheckResult{Accessibility: trusted}
	if !trusted {
		res.AccessibilityMsg = `Accessibility permission is required for window/space actions and window focus events.

  Grant it in:
    System Settings -> Privacy & Security -> Accessibility -> enable "mimi"
    On macOS 27.3 the list is System & App Protection Override. Click +,
    pick mimi under Recently Requested, then Override System Protections.
    Choose Apps is not enough.

  After granting, restart mimi (or re-run the action command).
  Window events (on_window_focus, on_window_title_change, etc.) and
  action commands (focus_window, space, move_window_to_space) will be
  unavailable until the permission is granted.`
	}

	return res
}

// ShowConfigOnboardingAlert displays startup guidance for creating the first config file.
func ShowConfigOnboardingAlert(configPath string) ConfigOnboardingChoice {
	cPath := C.CString(configPath)
	defer C.free(unsafe.Pointer(cPath)) //nolint:nlreturn

	return ConfigOnboardingChoice(C.MimiShowConfigOnboardingAlert(cPath))
}

// grantPoll is how often the startup alert looks for the permission.
const grantPoll = time.Second

// ShowAccessibilityStartupAlert asks for the accessibility permission. It
// closes by itself once mimi has it. macOS may not tell a running process of a
// new permission, so granted asks in a process of its own.
func ShowAccessibilityStartupAlert(granted func() bool) AccessibilityStartupChoice {
	closed := make(chan struct{})
	defer close(closed)

	go watchGrant(
		closed,
		grantPoll,
		func() bool { return Check().Accessibility || granted() },
		func() { C.MimiAccessibilityWasGranted() },
	)

	return AccessibilityStartupChoice(C.MimiShowAccessibilityPermissionStartupAlert())
}

// watchGrant looks for the permission until it finds it, and tells once. It
// stops without telling when closed closes, even in the middle of a look.
func watchGrant(closed <-chan struct{}, every time.Duration, granted func() bool, tell func()) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-closed:
			return
		case <-ticker.C:
		}

		if !granted() {
			continue
		}

		select {
		case <-closed:
		default:
			tell()
		}

		return
	}
}

// FriendlyError returns an error if accessibility permission is denied.
func FriendlyError(r CheckResult) error {
	if r.Accessibility {
		return nil
	}

	return derrors.New(derrors.CodeAccessibilityDenied, r.AccessibilityMsg)
}
