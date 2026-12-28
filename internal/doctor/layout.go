package doctor

import (
	"context"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// LayoutRun is one layout command run on a sample input: how many frames it
// returned for how many windows, whether it printed nothing at all, and why it
// failed when it did.
type LayoutRun struct {
	Command string
	Frames  int
	Windows int
	Empty   bool
	Err     error
}

// sampleCounts is how many windows the samples have. A layout can work for one
// or two and break on more.
//
//nolint:gochecknoglobals // a fixed list
var sampleCounts = []int{1, 2, 5}

// RunLayout runs one layout command on each sample input, as a one-shot program
// through shell, without reading the desktop. It says whether the layout
// answers before the daemon runs it. It returns the first run without frames,
// or the last run when all have some.
func RunLayout(ctx context.Context, shell, command string, timeout time.Duration) LayoutRun {
	var run LayoutRun

	for _, count := range sampleCounts {
		run = runSample(ctx, shell, command, timeout, count)
		if run.Err != nil || run.Frames == 0 {
			break
		}
	}

	return run
}

func runSample(
	ctx context.Context,
	shell, command string,
	timeout time.Duration,
	count int,
) LayoutRun {
	input := sampleInput(count)
	program := tiling.Program{Shell: shell, Command: command, Timeout: timeout}

	out, err := program.Reduce(ctx, input)
	run := LayoutRun{Command: command, Windows: len(input.Windows), Err: err}

	if err != nil {
		return run
	}

	run.Frames = len(out.Frames)
	run.Empty = out.Frames == nil && out.State == nil

	return run
}

// The sample desktop: one display of a MacBook's size with the menu bar
// taken off the top, and windows splitting the rest.
const (
	sampleWidth   = 1440
	sampleHeight  = 900
	sampleMenuBar = 25
)

// sampleInput is a preview event for count windows side by side on one
// display, the shape the daemon's first pass on a space sends.
func sampleInput(count int) tiling.Input {
	display := action.DisplayEntry{
		Index: 1,
		ID:    1,
		Frame: action.Frame{Width: sampleWidth, Height: sampleHeight},
		Visible: action.Frame{
			Y:      sampleMenuBar,
			Width:  sampleWidth,
			Height: sampleHeight - sampleMenuBar,
		},
	}

	width := display.Visible.Width / float64(count)
	windows := make([]action.WindowEntry, 0, count)

	for index := range count {
		windows = append(windows, action.WindowEntry{
			Number:   uint32(index + 1),
			PID:      index + 1,
			App:      "Sample",
			BundleID: "com.example.sample",
			Title:    "Window",
			Order:    index,
			Space:    1,
			Display:  1,
			Frame: action.Frame{
				X:      float64(index) * width,
				Y:      display.Visible.Y,
				Width:  width,
				Height: display.Visible.Height,
			},
		})
	}

	return tiling.Input{
		Version:  tiling.InputVersion,
		Event:    tiling.Event{Kind: tiling.EventPreview},
		Display:  display,
		Space:    1,
		Displays: []action.DisplayEntry{display},
		Windows:  windows,
		State:    []byte("null"),
	}
}
