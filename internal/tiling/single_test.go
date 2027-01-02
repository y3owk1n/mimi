package tiling_test

import (
	"context"
	"slices"
	"testing"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// focusedKind is the event some layouts here answer with no frame.
const focusedKind = "window_focus"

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

// TestEngine_Pass_GivesTheLayoutItsOwnWidthBack pins that the layout reads the
// width it gave a narrowed window, so a drag of the bottom edge is not taken for
// one of a side. A width the user dragged stays. A pass with no frame changes
// nothing.
func TestEngine_Pass_GivesTheLayoutItsOwnWidthBack(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	desktop := newDesktop()
	desktop.windows = action.WindowsInfo{Windows: []action.WindowEntry{
		{Number: 1, PID: 10, App: "A", Frame: action.Frame{Width: 500, Height: 500}},
	}}

	cfg := enabled(
		`jq -c 'if .event.kind == "window_focus" then {} else {frames: [{number: 1, frame: {x: 10, y: 20, width: 1000, height: 500}}]} end'`,
	)
	cfg.SingleMaxWidth = 600

	engine := tiling.New(desktop, nil, nil)
	engine.Update(cfg, shell)

	for _, kind := range []string{created, focusedKind} {
		err := engine.Pass(ctx, tiling.Event{Kind: kind})
		if err != nil {
			t.Fatalf("Pass() error = %v", err)
		}
	}

	// The engine reads the windows back after a pass.
	engine.Wait()

	for _, test := range []struct{ now, want action.Frame }{
		{
			now:  action.Frame{X: 210, Y: 20, Width: 600, Height: 400},
			want: action.Frame{X: 10, Y: 20, Width: 1000, Height: 400},
		},
		{
			now:  action.Frame{X: 210, Y: 20, Width: 700, Height: 500},
			want: action.Frame{X: 210, Y: 20, Width: 700, Height: 500},
		},
	} {
		desktop.windows.Windows[0].Frame = test.now

		inputs, _, err := engine.Preview(ctx, tiling.Event{Kind: tiling.EventPreview})
		if err != nil {
			t.Fatalf("Preview() error = %v", err)
		}

		if got := inputs[0].Windows[0].Frame; got != test.want {
			t.Errorf("frame = %+v, want %+v", got, test.want)
		}
	}
}

// TestEngine_Pass_LimitsAWindowTheLastLayoutFloated pins that the limit counts a
// window that a layout places while it repeats it from the last layout's list.
func TestEngine_Pass_LimitsAWindowTheLastLayoutFloated(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	desktop := newDesktop()
	desktop.windows = action.WindowsInfo{Windows: []action.WindowEntry{
		{Number: 1, PID: 10, App: "A", Frame: action.Frame{Width: 500, Height: 500}},
	}}

	engine := tiling.New(desktop, nil, nil)

	for _, layout := range []string{
		`jq -c '{unmanaged: [1]}'`,
		`jq -c '{unmanaged, frames: [{number: 1, frame: {x: 10, y: 20, width: 1000, height: 500}}]}'`,
	} {
		cfg := enabled(layout)
		cfg.SingleMaxWidth = 600
		engine.Update(cfg, shell)

		err := engine.Pass(ctx, tiling.Event{Kind: created})
		if err != nil {
			t.Fatalf("Pass() error = %v", err)
		}
	}

	if got := desktop.applied[0][0].Frame.Width; got != 600 {
		t.Fatalf("width = %v, want 600", got)
	}
}

// roundingDesktop is a desktop whose windows take a width 5 points under the one
// asked for, as a terminal does when it rounds to whole characters.
type roundingDesktop struct{ *fakeDesktop }

func (d roundingDesktop) Apply(frames []action.WindowFrame, animation *action.Animation) error {
	frames = slices.Clone(frames)
	for index := range frames {
		frames[index].Frame.Width -= 5
	}

	return d.fakeDesktop.Apply(frames, animation)
}

// TestEngine_Pass_GivesTheWidthBackToAWindowThatRoundsIt pins the same for a
// terminal, which takes the nearest width of whole characters.
func TestEngine_Pass_GivesTheWidthBackToAWindowThatRoundsIt(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	desktop := newDesktop()
	desktop.windows = action.WindowsInfo{Windows: []action.WindowEntry{
		{Number: 1, PID: 10, App: "A", Frame: action.Frame{Width: 500, Height: 500}},
	}}

	cfg := enabled(
		`jq -c '{frames: [{number: 1, frame: {x: 10, y: 20, width: 1000, height: 500}}]}'`,
	)
	cfg.SingleMaxWidth = 600

	engine := tiling.New(roundingDesktop{desktop}, nil, nil)
	engine.Update(cfg, shell)

	err := engine.Pass(ctx, tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	// The engine reads the windows back after a pass.
	engine.Wait()

	desktop.windows.Windows[0].Frame.Height = 400

	inputs, _, err := engine.Preview(ctx, tiling.Event{Kind: tiling.EventPreview})
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}

	want := action.Frame{X: 10, Y: 20, Width: 1000, Height: 400}
	if got := inputs[0].Windows[0].Frame; got != want {
		t.Errorf("frame = %+v, want %+v", got, want)
	}
}

// TestEngine_Pass_KeepsTheWidthTheUserGaveANarrowedWindow pins that the layout
// reads the width the user gave a narrowed window, also after a pass that placed
// nothing, and the width of a window that floats.
func TestEngine_Pass_KeepsTheWidthTheUserGaveANarrowedWindow(t *testing.T) {
	t.Parallel()

	resized := action.Frame{X: 210, Y: 20, Width: 700, Height: 500}
	narrowed := action.Frame{X: 210, Y: 20, Width: 600, Height: 500}

	for name, test := range map[string]struct {
		answer string
		now    action.Frame
	}{
		"a pass that only focuses": {answer: `{focus: 1}`, now: resized},
		"floating and resized":     {answer: `{unmanaged: [1]}`, now: resized},
		"floating at the limit":    {answer: `{unmanaged: [1]}`, now: narrowed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			desktop := newDesktop()
			desktop.windows = action.WindowsInfo{Windows: []action.WindowEntry{
				{Number: 1, PID: 10, App: "A", Frame: action.Frame{Width: 500, Height: 500}},
			}}

			cfg := enabled(
				`jq -c 'if .event.kind == "window_focus" then ` + test.answer +
					` else {frames: [{number: 1, frame: {x: 10, y: 20, width: 1000, height: 500}}]} end'`,
			)
			cfg.SingleMaxWidth = 600

			engine := tiling.New(desktop, nil, nil)
			engine.Update(cfg, shell)

			for _, kind := range []string{created, focusedKind} {
				err := engine.Pass(ctx, tiling.Event{Kind: kind})
				if err != nil {
					t.Fatalf("Pass() error = %v", err)
				}

				// The engine reads the windows back after a pass.
				engine.Wait()

				desktop.windows.Windows[0].Frame = test.now
			}

			inputs, _, err := engine.Preview(ctx, tiling.Event{Kind: tiling.EventPreview})
			if err != nil {
				t.Fatalf("Preview() error = %v", err)
			}

			if got := inputs[0].Windows[0].Frame; got != test.now {
				t.Errorf("frame = %+v, want %+v", got, test.now)
			}
		})
	}
}
