//go:build integration

// This checks how focus follows mouse finds the window under the pointer, with
// the live window server. On macOS 27.3 a visible Dock has a window over the
// whole display. mimi must still find the window beneath it.

package baseline_test

import (
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/native"
)

func TestWindowAtPoint_FindsTheWindowUnderAVisibleDock(t *testing.T) {
	pids := launchHelper(t, 1)

	deadline := time.Now().Add(launchTimeout)

	for {
		front, found := native.FrontWindow()
		if found && pids[front.PID] {
			center := native.Point{
				X: front.Frame.X + front.Frame.W/2,
				Y: front.Frame.Y + front.Frame.H/2,
			}

			under, found := native.WindowAtPoint(center)
			if !found || under.Number != front.Number {
				t.Fatalf(
					"the window at the center of window %d is %d, found %t",
					front.Number, under.Number, found,
				)
			}

			return
		}

		if time.Now().After(deadline) {
			t.Skipf("%s did not come to the front within %s", helperApp, launchTimeout)
		}

		time.Sleep(pollInterval)
	}
}
