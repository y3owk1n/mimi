//go:build integration

package baseline_test

import (
	"encoding/json"
	"syscall"
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/permissions"
)

// stalledQueryLimit is well under the 1.5 seconds macOS waits on one
// Accessibility call to an application that does not answer.
const stalledQueryLimit = time.Second

// stalledFor is how long the test lists windows while the application is
// stalled. macOS gives up on the worker's first call after 1.5 seconds, and
// the animation step starts then.
const stalledFor = 2500 * time.Millisecond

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
		entry, ok := helperEntry(t, pids, action.QueryWindows)
		// The frame changes while the window is still opening.
		settled := entry == before
		before = entry

		return ok && settled && entry.Title != ""
	}) {
		t.Skipf("the helper's window was not listed within %s", launchTimeout)
	}

	stallHelper(t, pids)

	// An animation step waits on the stalled application too. The listings
	// below go on until that step has started.
	away := before.Frame
	away.X += 40

	err := action.ExecuteCommand(action.Command{
		Name: action.NameApplyFrames,
		ApplyFrames: action.ApplyFramesArgs{
			Frames:    []action.WindowFrame{{Number: before.Number, Frame: away}},
			Animation: &action.Animation{DurationMS: 100, Easing: "linear"},
		},
	})
	if err != nil {
		t.Fatalf("could not send the stalled window on its way: %v", err)
	}

	listings := map[string]func() (action.WindowsInfo, error){
		"in process":         action.QueryWindows,
		"through the daemon": daemonWindows,
	}

	for until := time.Now().Add(stalledFor); time.Now().Before(until); {
		for name, list := range listings {
			began := time.Now()
			after, ok := helperEntry(t, pids, list)
			took := time.Since(began)

			if !ok {
				t.Fatalf("%s: the stalled application's window is missing from the listing", name)
			}

			if took > stalledQueryLimit {
				t.Errorf("%s: the listing took %s, want under %s", name, took, stalledQueryLimit)
			}

			if after.Frame != before.Frame || after.Title != before.Title {
				t.Errorf("%s: listed frame %v and title %q, want %v and %q",
					name, after.Frame, after.Title, before.Frame, before.Title)
			}
		}

		time.Sleep(pollInterval)
	}
}

// TestQueryWindow_AnswersWhileTheFrontApplicationIsStalled stops the
// application in front after one window query, and asks again.
func TestQueryWindow_AnswersWhileTheFrontApplicationIsStalled(t *testing.T) {
	if !permissions.Check().Accessibility {
		t.Skip("Accessibility permission is not granted; windows cannot be enumerated")
	}

	pids := launchHelper(t, 1)

	var before action.WindowEntry

	if !waitFor(launchTimeout, func() bool {
		entry, ok := helperEntry(t, pids, action.QueryWindows)
		if !ok || action.FocusWindowNumber(entry.Number) != nil {
			return false
		}

		var front action.WindowEntry

		err := daemonAnswer(action.QueryKindWindow, &front)
		settled := front == before
		before = front

		return err == nil && settled && front.Number == entry.Number && front.Title != ""
	}) {
		t.Skipf("the helper's window did not come to the front within %s", launchTimeout)
	}

	stallHelper(t, pids)

	for range 3 {
		var after action.WindowEntry

		wantWithin(t, stalledQueryLimit, func() error {
			return daemonAnswer(action.QueryKindWindow, &after)
		})

		if after != before {
			t.Errorf("the window query answered %+v, want %+v", after, before)
		}
	}
}

// TestQueryMinimized_AnswersWhileAnApplicationIsStalled stops an application
// that has a minimized window after one query, and asks again.
func TestQueryMinimized_AnswersWhileAnApplicationIsStalled(t *testing.T) {
	if !permissions.Check().Accessibility {
		t.Skip("Accessibility permission is not granted; windows cannot be enumerated")
	}

	pids := launchHelper(t, 1)

	var number uint32

	if !waitFor(launchTimeout, func() bool {
		entry, ok := helperEntry(t, pids, action.QueryWindows)
		number = entry.Number

		return ok
	}) {
		t.Skipf("the helper's window was not listed within %s", launchTimeout)
	}

	err := action.ExecuteCommand(action.Command{
		Name:   action.NameMinimizeWindow,
		Window: action.WindowArgs{Number: number},
	})
	if err != nil {
		t.Fatalf("could not minimize the window: %v", err)
	}

	if !waitFor(launchTimeout, func() bool { return helperMinimized(t, pids) }) {
		t.Fatalf("the minimized window was not listed within %s", launchTimeout)
	}

	stallHelper(t, pids)

	for range 3 {
		var listed bool

		wantWithin(t, stalledQueryLimit, func() error {
			listed = helperMinimized(t, pids)

			return nil
		})

		if !listed {
			t.Errorf("the stalled application's minimized window is missing from the listing")
		}
	}
}

// stallHelper stops the helper's processes until the test ends.
func stallHelper(t *testing.T, pids map[int]bool) {
	t.Helper()

	for pid := range pids {
		err := syscall.Kill(pid, syscall.SIGSTOP)
		if err != nil {
			t.Fatalf("cannot stop the helper: %v", err)
		}

		// Runs before the cleanup that quits the helper, which a stopped
		// process would not hear.
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGCONT) })
	}
}

// wantWithin fails unless query succeeds within limit.
func wantWithin(t *testing.T, limit time.Duration, query func() error) {
	t.Helper()

	began := time.Now()

	err := query()
	if err != nil {
		t.Fatalf("query error = %v, want nil", err)
	}

	if took := time.Since(began); took > limit {
		t.Errorf("the query took %s, want under %s", took, limit)
	}
}

// helperMinimized is whether the daemon's minimized query lists a window of
// the helper.
func helperMinimized(t *testing.T, pids map[int]bool) bool {
	t.Helper()

	var info action.MinimizedInfo

	err := daemonAnswer(action.QueryKindMinimized, &info)
	if err != nil {
		t.Fatalf("could not list the minimized windows: %v", err)
	}

	for _, win := range info.Windows {
		if pids[win.PID] {
			return true
		}
	}

	return false
}

// daemonAnswer reads one query into info as the daemon answers it.
func daemonAnswer(kind action.QueryKind, info any) error {
	answer, err := action.AnswerQuery(kind)
	if err != nil {
		return err
	}

	return json.Unmarshal(answer, info)
}

// daemonWindows is the windows query as the daemon answers it.
func daemonWindows() (action.WindowsInfo, error) {
	var info action.WindowsInfo

	err := daemonAnswer(action.QueryKindWindows, &info)

	return info, err
}

// helperEntry is the helper's window as list reports it.
func helperEntry(
	t *testing.T,
	pids map[int]bool,
	list func() (action.WindowsInfo, error),
) (action.WindowEntry, bool) {
	t.Helper()

	info, err := list()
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
