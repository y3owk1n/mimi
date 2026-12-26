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

	for pid := range pids {
		err := syscall.Kill(pid, syscall.SIGSTOP)
		if err != nil {
			t.Fatalf("cannot stop the helper: %v", err)
		}

		// Runs before the cleanup that quits the helper, which a stopped
		// process would not hear.
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGCONT) })
	}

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

// daemonWindows is the windows query as the daemon answers it.
func daemonWindows() (action.WindowsInfo, error) {
	var info action.WindowsInfo

	answer, err := action.AnswerQuery(action.QueryKindWindows)
	if err != nil {
		return info, err
	}

	return info, json.Unmarshal(answer, &info)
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
