//go:build integration

package baseline_test

import (
	"syscall"
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/permissions"
)

// stalledQueryLimit is well under the 1.5 seconds macOS waits on one
// Accessibility call to an application that does not answer.
const stalledQueryLimit = time.Second

// TestQueryWindows_AnswersWhileAnApplicationIsStalled stops an application
// whose window mimi has listed before. The next listing has to come back
// without waiting for it, with the window's frame and title as they were.
func TestQueryWindows_AnswersWhileAnApplicationIsStalled(t *testing.T) {
	if !permissions.Check().Accessibility {
		t.Skip("Accessibility permission is not granted; windows cannot be enumerated")
	}

	pids := launchHelper(t, 1)

	var before action.WindowEntry

	if !waitFor(launchTimeout, func() bool {
		entry, ok := helperEntry(t, pids)
		before = entry

		return ok && entry.Title != ""
	}) {
		t.Skipf("the helper's window was not listed within %s", launchTimeout)
	}

	for pid := range pids {
		err := syscall.Kill(pid, syscall.SIGSTOP)
		if err != nil {
			t.Fatalf("cannot stop the helper: %v", err)
		}

		// Runs before the cleanup that quits the helper, which a stopped
		// process would not hear.
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGCONT) })
	}

	for range 2 {
		began := time.Now()
		after, ok := helperEntry(t, pids)
		took := time.Since(began)

		if !ok {
			t.Fatal("the stalled application's window is missing from the listing")
		}

		if took > stalledQueryLimit {
			t.Errorf("the listing took %s, want under %s", took, stalledQueryLimit)
		}

		if after.Frame != before.Frame || after.Title != before.Title {
			t.Errorf("listed frame %v and title %q, want %v and %q",
				after.Frame, after.Title, before.Frame, before.Title)
		}
	}
}

// helperEntry is the helper's window as the windows query lists it.
func helperEntry(t *testing.T, pids map[int]bool) (action.WindowEntry, bool) {
	t.Helper()

	info, err := action.QueryWindows()
	if err != nil {
		t.Fatalf("could not list the windows: %v", err)
	}

	for _, win := range info.Windows {
		if pids[win.PID] {
			return win, true
		}
	}

	return action.WindowEntry{}, false
}
