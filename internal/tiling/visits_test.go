package tiling_test

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// TestEngine_Pass_KeepsTheStateOfAReconnectedDisplay pins that a display macOS
// names anew when it connects again keeps the state of its spaces, and that a
// space the user made starts from null.
func TestEngine_Pass_KeepsTheStateOfAReconnectedDisplay(t *testing.T) {
	t.Parallel()

	const kept = `{"kept":true}`

	for _, test := range []struct {
		name    string
		display uint32
		space   uint64
		spaces  []uint64
		windows []uint32
		want    string
	}{
		{"same space, new display", 8, 5000, []uint64{1, 5000}, []uint32{9}, kept},
		{"new space with the windows", 8, 6000, []uint64{1, 6000}, []uint32{1, 2, 4}, kept},
		{"same display, new space with the windows", 7, 6000, []uint64{1, 6000}, []uint32{1, 2, 3}, kept},
		{"new space with few of the windows", 8, 6000, []uint64{1, 6000}, []uint32{1}, noState},
		{"new space beside the old one", 7, 6000, []uint64{1, 5000, 6000}, []uint32{1, 2, 3}, noState},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			desktop := newDesktop()
			desktop.windows = windowsNumbered(1, 2, 3)
			desktop.spaceIDs = map[uint32]uint64{7: 5000}

			engine := tiling.New(desktop, nil, nil)
			engine.Update(enabled(`jq -c '{frames: [], state: {kept: true}}'`), shell)

			err := engine.Pass(ctx, tiling.Event{Kind: created})
			if err != nil {
				t.Fatalf("Pass() error = %v", err)
			}

			desktop.displays[0].ID = test.display
			desktop.spaceIDs = map[uint32]uint64{test.display: test.space}
			desktop.allSpaces = test.spaces
			desktop.windows = windowsNumbered(test.windows...)

			inputs, _, err := engine.Preview(ctx, tiling.Event{Kind: tiling.EventPreview})
			if err != nil {
				t.Fatalf("Preview() error = %v", err)
			}

			if got := string(inputs[0].State); got != test.want {
				t.Fatalf("state = %s, want %s", got, test.want)
			}
		})
	}
}

// windowsNumbered is a window of one application for each number.
func windowsNumbered(numbers ...uint32) action.WindowsInfo {
	info := action.WindowsInfo{}
	for _, number := range numbers {
		info.Windows = append(info.Windows, action.WindowEntry{
			Number: number, PID: 10, App: "A", Frame: action.Frame{Width: 500, Height: 500},
		})
	}

	return info
}

// countLayout counts its passes in the state.
const countLayout = `jq -c '{frames: [], state: ((.state // 0) + 1)}'`

// TestEngine_Pass_TakesTheLatestStateOfASpaceThatMoved pins that a space brings
// the state from the display it was on last, and not an older one.
func TestEngine_Pass_TakesTheLatestStateOfASpaceThatMoved(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	desktop := newDesktop()
	desktop.windows = windowsNumbered(1, 2, 3)
	desktop.allSpaces = []uint64{1, 5000}

	engine := tiling.New(desktop, nil, nil)
	engine.Update(enabled(countLayout), shell)

	show := func(display uint32, spaces map[uint32]uint64) string {
		t.Helper()

		desktop.displays[0].ID = display
		desktop.spaceIDs = spaces

		inputs, _, err := engine.Preview(ctx, tiling.Event{Kind: tiling.EventPreview})
		if err != nil {
			t.Fatalf("Preview() error = %v", err)
		}

		err = engine.Pass(ctx, tiling.Event{Kind: created})
		if err != nil {
			t.Fatalf("Pass() error = %v", err)
		}

		return string(inputs[0].State)
	}

	got := []string{
		show(7, map[uint32]uint64{7: 5000}),
		show(9, map[uint32]uint64{9: 5000}),
		// Display 9 is still there and shows another space.
		show(8, map[uint32]uint64{8: 5000, 9: 1}),
		show(9, map[uint32]uint64{9: 5000}),
	}

	if want := []string{noState, "1", "2", "3"}; !slices.Equal(got, want) {
		t.Fatalf("states = %v, want %v", got, want)
	}
}

// spanningDesktop is a desktop whose displays all show the same space.
type spanningDesktop struct{ *fakeDesktop }

func (spanningDesktop) SpacesSpanDisplays() bool { return true }

// TestEngine_Pass_KeepsTheStateOfADisplayWhenAnotherOneGoes pins that with one
// space over every display, a display keeps its state when another one that ran
// later is unplugged, and that one has its state back when it returns.
func TestEngine_Pass_KeepsTheStateOfADisplayWhenAnotherOneGoes(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	desktop := newDesktop()
	desktop.windows = windowsNumbered(1, 2, 3)
	desktop.allSpaces = []uint64{5000}

	engine := tiling.New(spanningDesktop{desktop}, nil, nil)
	engine.Update(enabled(countLayout), shell)

	passes := func(display uint32, count int) string {
		t.Helper()

		desktop.displays[0].ID = display
		desktop.spaceIDs = map[uint32]uint64{display: 5000}

		inputs, _, err := engine.Preview(ctx, tiling.Event{Kind: tiling.EventPreview})
		if err != nil {
			t.Fatalf("Preview() error = %v", err)
		}

		for range count {
			err = engine.Pass(ctx, tiling.Event{Kind: created})
			if err != nil {
				t.Fatalf("Pass() error = %v", err)
			}
		}

		return string(inputs[0].State)
	}

	passes(7, 1)
	// Display 8 is new, so it starts from the state of 7, which is gone.
	passes(8, 3)

	if got := passes(7, 0); got != "1" {
		t.Fatalf("state = %s, want 1", got)
	}

	if got := passes(9, 0); got != "4" {
		t.Fatalf("state = %s, want 4", got)
	}
}

// TestEngine_Reset_LastsThroughAReconnect pins that a display that connects
// again after a reset starts from null, and not from an older state.
func TestEngine_Reset_LastsThroughAReconnect(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	desktop := newDesktop()
	engine := tiling.New(desktop, nil, nil)
	engine.Update(enabled(countLayout), shell)

	connect := func(display uint32, space uint64, windows ...uint32) {
		desktop.displays[0].ID = display
		desktop.spaceIDs = map[uint32]uint64{display: space}
		desktop.allSpaces = []uint64{1, space}
		desktop.windows = windowsNumbered(windows...)
	}

	connect(7, 5000, 1, 2, 3)

	err := engine.Pass(ctx, tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	connect(8, 6000, 1, 2)

	err = engine.Pass(ctx, tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	_, err = engine.Reset(false)
	if err != nil {
		t.Fatalf("Reset() error = %v", err)
	}

	connect(9, 7000, 1, 2, 3)

	inputs, _, err := engine.Preview(ctx, tiling.Event{Kind: tiling.EventPreview})
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}

	if got := string(inputs[0].State); got != noState {
		t.Fatalf("state = %s, want %s", got, noState)
	}
}

// TestEngine_ChooseLayout_WinsOverTheLayoutBeforeAReconnect pins that a layout
// chosen right after a display connects again is the one that runs, also when
// macOS moves the windows back after that, and when mimi restarts in between.
func TestEngine_ChooseLayout_WinsOverTheLayoutBeforeAReconnect(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name    string
		empty   bool
		restart bool
		want    float64
	}{
		{name: boxesLayout, want: 200},
		{name: action.LayoutDefault, want: 300},
		{name: boxesLayout, empty: true, want: 200},
		{name: action.LayoutDefault, empty: true, want: 300},
		{name: boxesLayout, empty: true, restart: true, want: 200},
		{name: action.LayoutDefault, empty: true, restart: true, want: 300},
	} {
		t.Run(
			fmt.Sprintf("%s, empty %t, restart %t", test.name, test.empty, test.restart),
			func(t *testing.T) {
				t.Parallel()

				ctx := context.Background()
				desktop := newDesktop()
				desktop.windows = windowsNumbered(1)
				desktop.spaceIDs = map[uint32]uint64{7: 5000}
				desktop.allSpaces = []uint64{1, 5000}

				cfg := enabled(filepath.Join(layoutDir(t), rowsLayout+".sh"))
				path := filepath.Join(t.TempDir(), "tiling.json")

				start := func() *tiling.Engine {
					engine := tiling.New(desktop, nil, nil)
					engine.Remember(path, "login")
					engine.Update(cfg, shell)

					return engine
				}

				engine := start()

				_, err := engine.ChooseLayout(ctx, wideLayout)
				if err != nil {
					t.Fatalf("ChooseLayout(%s) error = %v", wideLayout, err)
				}

				// The engine reads the windows back after a pass.
				engine.Wait()

				desktop.displays[0].ID = 8
				desktop.spaceIDs = map[uint32]uint64{8: 6000}
				desktop.allSpaces = []uint64{1, 6000}

				if test.empty {
					desktop.windows = windowsNumbered()
				}

				_, err = engine.ChooseLayout(ctx, test.name)
				if err != nil {
					t.Fatalf("ChooseLayout(%s) error = %v", test.name, err)
				}

				engine.Wait()

				if test.restart {
					engine = start()
				}

				desktop.windows = windowsNumbered(1)

				err = engine.Pass(ctx, tiling.Event{Kind: created})
				if err != nil {
					t.Fatalf("Pass() error = %v", err)
				}

				got := desktop.applied[len(desktop.applied)-1][0].Frame.Width
				if got != test.want {
					t.Fatalf("width = %v, want %v", got, test.want)
				}
			},
		)
	}
}
