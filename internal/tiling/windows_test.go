package tiling_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// TestEngine_Placement_SaysWhoPlacesEachWindow pins what mimi tiling windows
// prints: tiled, floating, kept out and stacked windows while tiling runs, and
// only the mode while it is paused or off.
func TestEngine_Placement_SaysWhoPlacesEachWindow(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	desktop := twoWindowDesktop()
	desktop.windows.Windows = append(
		desktop.windows.Windows,
		action.WindowEntry{
			Number: 3,
			PID:    12,
			App:    "C",
			Frame:  action.Frame{Width: 100, Height: 100},
		},
		action.WindowEntry{
			Number: 4,
			PID:    13,
			App:    "D",
			Frame:  action.Frame{Width: 100, Height: 100},
		},
	)

	engine := tiling.New(desktop, nil, nil)
	engine.SetFrontmost(func() uint32 { return 1 })

	none := tiling.NoPlacement()
	if got := engine.Placement(); !reflect.DeepEqual(got, none) {
		t.Fatalf("Placement() with tiling off = %+v, want %+v", got, none)
	}

	manage := false
	cfg := enabled(`jq -c '{frames: [` +
		`{number: 1, frame: {x: 0, y: 0, width: 500, height: 500}},` +
		`{number: 2, frame: {x: 0, y: 0, width: 500, height: 500}}],` +
		`stacks: [{windows: [2, 1], active: 1}], unmanaged: [3], state: {}}'`)
	cfg.Rules = []config.TilingRule{{App: "D", Manage: &manage}}
	engine.Update(cfg, shell)

	err := engine.Pass(ctx, tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	want := tiling.Placement{
		Mode: tiling.ModeOn, Layout: "jq", Tiled: []uint32{1, 2}, Floating: []uint32{3},
		KeptOut: []uint32{4}, Stacks: [][]uint32{{2, 1}},
	}
	if got := engine.Placement(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Placement() = %+v, want %+v", got, want)
	}

	err = engine.Pause()
	if err != nil {
		t.Fatalf("Pause() error = %v", err)
	}

	none.Mode = tiling.ModePaused
	if got := engine.Placement(); !reflect.DeepEqual(got, none) {
		t.Fatalf("Placement() while paused = %+v, want %+v", got, none)
	}
}

// TestEngine_Placement_LeavesOutWhatNoLayoutHas pins that a window on a display
// with no layout is not taken for one a rule keeps out, and that a stack goes
// from the report with its space.
func TestEngine_Placement_LeavesOutWhatNoLayoutHas(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	desktop := twoWindowDesktop()

	engine := tiling.New(desktop, nil, nil)
	engine.SetFrontmost(func() uint32 { return 1 })
	engine.Update(enabled(stacking), shell)

	err := engine.Pass(ctx, tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	if got := engine.Placement().Stacks; !reflect.DeepEqual(got, [][]uint32{{1, 2}}) {
		t.Fatalf("Placement() stacks = %v, want 1 and 2 in one", got)
	}

	// The user goes to a space where another window is in full screen.
	desktop.mu.Lock()
	desktop.windows.Windows = []action.WindowEntry{
		{Number: 5, PID: 14, App: "E", Frame: action.Frame{Width: 500, Height: 500}},
	}
	desktop.fullScreen = map[uint32]bool{7: true}
	desktop.mu.Unlock()

	err = engine.Pass(ctx, tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	got := engine.Placement()
	if len(got.Tiled)+len(got.Floating)+len(got.KeptOut)+len(got.Stacks) != 0 {
		t.Fatalf("Placement() = %+v, want nothing in the lists", got)
	}
}
