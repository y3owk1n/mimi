//go:build integration

// This checks how focus follows mouse finds the window under the pointer, with
// the live window server. On macOS 27.3 a visible Dock has a window over the
// whole display. mimi must still find the window beneath it.

package baseline_test

import (
	"slices"
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/native"
)

// dockLayer is the window server's layer for the Dock.
const dockLayer = 20

// dockCovers reports whether a window of the Dock is over the point.
func dockCovers(point native.Point) bool {
	return slices.ContainsFunc(native.WindowList(true), func(win native.ListedWindow) bool {
		frame := win.Frame

		return win.Layer == dockLayer && point.X >= frame.X && point.X < frame.X+frame.W &&
			point.Y >= frame.Y && point.Y < frame.Y+frame.H
	})
}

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

			if !dockCovers(center) {
				t.Skip(
					"the Dock has no window over the point, as when it is hidden",
				)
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
