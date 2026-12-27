package tiling_test

import (
	"context"
	"testing"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// echoing stacks both windows, and on a tab event gives window 2 a frame made
// of what the event said, so a test can read it back.
const echoing = `jq -c 'if .event.kind == "tab_move" then
	{frames: [{number: .event.windows[0], frame: {x: .event.into, y: .event.index, width: 100, height: 100}}], state: {}}
elif .event.tab then
	{frames: [.windows[] | select(.number == 2) | {number, frame}], state: {}}
else
	{frames: [.windows[] | {number, frame: {x: 0, y: 0, width: 500, height: 500}}],
	 stacks: [{windows: [1, 2], active: 2}], state: {}}
end'`

func stackedEngine(t *testing.T, layout string) (*tiling.Engine, *fakeDesktop) {
	t.Helper()

	desktop := twoWindowDesktop()

	engine := tiling.New(desktop, nil, nil)
	engine.SetStacks(&heard{reserve: 28})
	engine.Update(enabled(layout), shell)

	err := engine.Pass(context.Background(), tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	desktop.land()

	return engine, desktop
}

// TestEngine_DropTab_TellsTheLayoutWhere pins both ways a tab can be dropped.
// Among tabs it is a tab_move with the stack and the place. Anywhere else it is
// a window_move, with the window centered on the pointer, though the window
// itself never moved.
func TestEngine_DropTab_TellsTheLayoutWhere(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		drop tiling.TabDrop
		want action.Frame
	}{
		{
			"among tabs",
			tiling.TabDrop{Number: 2, Into: 1, Index: 0},
			action.Frame{X: 1, Y: 0, Width: 100, Height: 100},
		},
		{
			"outside",
			tiling.TabDrop{Number: 2, At: tiling.Point{X: 700, Y: 400}},
			action.Frame{X: 450, Y: 150, Width: 500, Height: 500},
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			engine, desktop := stackedEngine(t, echoing)

			err := engine.DropTab(context.Background(), test.drop)
			if err != nil {
				t.Fatalf("DropTab() error = %v", err)
			}

			applied := desktop.applied[len(desktop.applied)-1]
			if len(applied) != 1 || applied[0].Number != 2 || applied[0].Frame != test.want {
				t.Fatalf("applied %+v, want window 2 at %+v", applied, test.want)
			}
		})
	}
}

// TestEngine_DropTab_PutsAFloatedWindowWhereItWasDropped pins that a layout that
// gives the window up, as an Option-drag does, still sees it placed.
func TestEngine_DropTab_PutsAFloatedWindowWhereItWasDropped(t *testing.T) {
	t.Parallel()

	floating := `jq -c 'if .event.tab then {frames: [], unmanaged: [2], state: {}} else
		{frames: [.windows[] | {number, frame: {x: 0, y: 0, width: 500, height: 500}}],
		 stacks: [{windows: [1, 2], active: 2}], state: {}} end'`
	engine, desktop := stackedEngine(t, floating)

	err := engine.DropTab(
		context.Background(),
		tiling.TabDrop{Number: 2, At: tiling.Point{X: 700, Y: 400}},
	)
	if err != nil {
		t.Fatalf("DropTab() error = %v", err)
	}

	applied := desktop.applied[len(desktop.applied)-1]

	want := action.Frame{X: 450, Y: 150, Width: 500, Height: 500}
	if len(applied) != 1 || applied[0].Frame != want {
		t.Fatalf("applied %+v, want window 2 at %+v", applied, want)
	}
}

// TestEngine_DropPreview_AnswersForAHeldTab pins that the drop zone shows where
// a tab dragged off its bar would land, though no window moved.
func TestEngine_DropPreview_AnswersForAHeldTab(t *testing.T) {
	t.Parallel()

	engine, _ := stackedEngine(t, echoing)
	engine.HoldTab(2, tiling.Point{X: 700, Y: 400})

	target, found, err := engine.DropPreview(context.Background())
	if err != nil || !found || target.Number != 2 || target.Frame.X != 450 {
		t.Fatalf("DropPreview() = %+v, %t, %v, want window 2 at x 450", target, found, err)
	}

	engine.ReleaseTab()

	_, found, _ = engine.DropPreview(context.Background())
	if found {
		t.Fatal("DropPreview() found a drag after the tab was let go of")
	}
}

// TestEngine_Pass_ReportsAFloatedWindowWhereItIs pins that once the layout
// floats a stacked window, its reported frame no longer includes the room for
// the tab bar.
func TestEngine_Pass_ReportsAFloatedWindowWhereItIs(t *testing.T) {
	t.Parallel()

	floating := `jq -c 'if .event.kind == "command" then {frames: [], unmanaged: [2], state: {}}
	elif .event.kind == "relayout" then
		{frames: [.windows[] | select(.number == 2) | {number: 1, frame}], unmanaged: [2], state: {}}
	else
		{frames: [.windows[] | {number, frame: {x: 0, y: 0, width: 500, height: 500}}],
		 stacks: [{windows: [1, 2], active: 2}], state: {}} end'`
	engine, desktop := stackedEngine(t, floating)

	for _, kind := range []string{"command", "relayout"} {
		err := engine.Pass(context.Background(), tiling.Event{Kind: kind})
		if err != nil {
			t.Fatalf("Pass(%s) error = %v", kind, err)
		}
	}

	applied := desktop.applied[len(desktop.applied)-1]

	want := action.Frame{X: 0, Y: 28, Width: 500, Height: 472}
	if len(applied) != 1 || applied[0].Frame != want {
		t.Fatalf("applied %+v, want the frame window 2 has, %+v", applied, want)
	}
}
