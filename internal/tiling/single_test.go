package tiling_test

import (
	"context"
	"testing"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// TestEngine_Pass_LimitsTheWidthOfASingleWindow pins that single_max_width
// narrows a window the layout tiles alone, in the middle of its frame, and no
// other window.
func TestEngine_Pass_LimitsTheWidthOfASingleWindow(t *testing.T) {
	t.Parallel()

	const (
		fill  = `jq -c '{frames: [.windows[] | {number, frame: {x: 10, y: 20, width: 1000, height: 500}}]}'`
		float = `jq -c '{unmanaged: [2], frames: [{number: 1, frame: {x: 10, y: 20, width: 1000, height: 500}}]}'`
	)

	wide := action.Frame{X: 10, Y: 20, Width: 1000, Height: 500}
	narrow := action.Frame{X: 210, Y: 20, Width: 600, Height: 500}

	for _, test := range []struct {
		name     string
		layout   string
		windows  uint32
		maxWidth int
		minWidth float64
		want     action.Frame
	}{
		{name: "one window", layout: fill, windows: 1, maxWidth: 600, want: narrow},
		{name: "one window beside a floating one", layout: float, windows: 2, maxWidth: 600, want: narrow},
		{name: "two windows", layout: fill, windows: 2, maxWidth: 600, want: wide},
		{name: "a limit past the frame", layout: fill, windows: 1, maxWidth: 1200, want: wide},
		{name: "no limit", layout: fill, windows: 1, want: wide},
		{
			name: "a window with a larger minimum", layout: fill, windows: 1, maxWidth: 600, minWidth: 800,
			want: action.Frame{X: 110, Y: 20, Width: 800, Height: 500},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			desktop := newDesktop()
			desktop.windows = action.WindowsInfo{}

			for number := range test.windows {
				desktop.windows.Windows = append(desktop.windows.Windows, action.WindowEntry{
					Number: number + 1,
					PID:    10,
					App:    "A",
					Frame:  action.Frame{Width: 500, Height: 500},
				})
			}

			cfg := enabled(test.layout)
			cfg.SingleMaxWidth = test.maxWidth

			engine := tiling.New(&reportingTwoWindows{
				fakeDesktop: desktop, least: action.MinSize{Width: test.minWidth},
			}, nil, nil)
			engine.Update(cfg, shell)

			err := engine.Pass(context.Background(), tiling.Event{Kind: created})
			if err != nil {
				t.Fatalf("Pass() error = %v", err)
			}

			if got := desktop.applied[0][0].Frame; got != test.want {
				t.Fatalf("frame = %+v, want %+v", got, test.want)
			}
		})
	}
}
