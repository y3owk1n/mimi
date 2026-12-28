package tiling_test

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// twoWindowDesktop is newDesktop with a second window, which is the fewest a
// stack can be made of.
func twoWindowDesktop() *fakeDesktop {
	desktop := newDesktop()
	desktop.windows = action.WindowsInfo{Focused: 0, Windows: []action.WindowEntry{
		{Number: 1, PID: 10, App: "A", Frame: action.Frame{Width: 500, Height: 500}},
		{Number: 2, PID: 11, App: "B", Frame: action.Frame{X: 500, Width: 500, Height: 500}},
	}}

	return desktop
}

// land puts the windows where the first Apply asked, as the window server would.
func (d *fakeDesktop) land() {
	d.mu.Lock()
	defer d.mu.Unlock()

	for index := range d.windows.Windows {
		d.windows.Windows[index].Frame = d.applied[0][index].Frame
	}
}

// heard collects what the engine tells about stacks, and reserves a fixed
// height for each.
type heard struct {
	mu      sync.Mutex
	stacks  [][]tiling.PlacedStack
	clears  int
	reserve float64
}

func (h *heard) Reserve(tiling.PlacedStack) float64 { return h.reserve }

func (h *heard) Show(stacks []tiling.PlacedStack, _ *action.Animation) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.stacks = append(h.stacks, stacks)
}

func (h *heard) Clear() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.stacks = append(h.stacks, nil)
	h.clears++
}

func (h *heard) last() []tiling.PlacedStack {
	h.mu.Lock()
	defer h.mu.Unlock()

	if len(h.stacks) == 0 {
		return nil
	}

	return h.stacks[len(h.stacks)-1]
}

// stacking is a layout that puts both windows in one place and names that a
// stack, which is what a stacking layout does.
const stacking = `jq -c '{frames: [` +
	`{number: 1, frame: {x: 0, y: 0, width: 500, height: 500}},` +
	`{number: 2, frame: {x: 0, y: 0, width: 500, height: 500}}], ` +
	`stacks: [{windows: [1, 2], active: 2}], state: {stacked: true}}'`

// TestEngine_Pass_TellsTheStacksALayoutNamed pins that a stack reaches
// whatever draws it, with the frame its windows share, since that frame is
// the one thing the layout does not repeat in the stack itself.
func TestEngine_Pass_TellsTheStacksALayoutNamed(t *testing.T) {
	t.Parallel()

	desktop := twoWindowDesktop()
	desktop.windows.Windows[0].Title = "first"
	told := &heard{}

	engine := tiling.New(desktop, nil, nil)
	engine.SetStacks(told)
	engine.Update(enabled(stacking), shell)

	err := engine.Pass(context.Background(), tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	stacks := told.last()
	if len(stacks) != 1 {
		t.Fatalf("told %d stacks, want 1: %+v", len(stacks), stacks)
	}

	stack := stacks[0]
	if len(stack.Windows) != 2 || stack.Active != 2 || !stack.Focused {
		t.Fatalf("stack = %+v, want windows [1 2] active 2 with focus", stack)
	}

	want := action.Frame{Width: 500, Height: 500}
	if stack.Frame != want {
		t.Fatalf("stack frame = %+v, want %+v", stack.Frame, want)
	}

	members := []tiling.StackMember{
		{Number: 1, PID: 10, App: "A", Title: "first"},
		{Number: 2, PID: 11, App: "B"},
	}
	if !slices.Equal(stack.Members, members) {
		t.Fatalf("stack members = %+v, want %+v", stack.Members, members)
	}
}

// TestEngine_Pass_DropsTheStacksOfASpaceWithNoWindows pins that the tab bar goes
// with the last windows, since a space with none runs no layout.
func TestEngine_Pass_DropsTheStacksOfASpaceWithNoWindows(t *testing.T) {
	t.Parallel()

	desktop := twoWindowDesktop()
	told := &heard{}

	engine := tiling.New(desktop, nil, nil)
	engine.SetStacks(told)
	engine.Update(enabled(stacking), shell)

	err := engine.Pass(context.Background(), tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	desktop.mu.Lock()
	desktop.windows = action.WindowsInfo{Focused: -1}
	desktop.mu.Unlock()

	err = engine.Pass(context.Background(), tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() with no windows error = %v", err)
	}

	if stacks := told.last(); len(stacks) != 0 {
		t.Fatalf("told %+v, want no stacks", stacks)
	}
}

// TestEngine_Pass_TakesTheReservedHeightOffEveryMember pins that the room for
// the tab bar comes off the top of every window in the stack.
func TestEngine_Pass_TakesTheReservedHeightOffEveryMember(t *testing.T) {
	t.Parallel()

	desktop := twoWindowDesktop()

	engine := tiling.New(desktop, nil, nil)
	engine.SetStacks(&heard{reserve: 28})
	engine.Update(enabled(stacking), shell)

	err := engine.Pass(context.Background(), tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	want := action.Frame{Y: 28, Width: 500, Height: 472}

	for _, frame := range desktop.applied[0] {
		if frame.Frame != want {
			t.Fatalf("window %d got %+v, want %+v", frame.Number, frame.Frame, want)
		}
	}
}

// TestEngine_Pass_HandsTheStacksBack pins that a layout is told the stacks it
// named last time, so one that lost its own state can pick them up again.
func TestEngine_Pass_HandsTheStacksBack(t *testing.T) {
	t.Parallel()

	desktop := twoWindowDesktop()

	engine := tiling.New(desktop, nil, nil)
	engine.Update(enabled(stacking), shell)

	ctx := context.Background()

	err := engine.Pass(ctx, tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	inputs, _, err := engine.Preview(ctx, tiling.Event{Kind: tiling.EventPreview})
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}

	if len(inputs[0].Stacks) != 1 {
		t.Fatalf("input carried %d stacks, want 1", len(inputs[0].Stacks))
	}

	if got := inputs[0].Stacks[0]; len(got.Windows) != 2 || got.Active != 2 {
		t.Fatalf("input stack = %+v, want windows [1 2] active 2", got)
	}
}

// TestEngine_Pass_DropsAStackItCannotDraw pins what a stack is refused
// for. One is a member with no frame or a different one, whose tab would name a
// window that is somewhere else. The other is a stack of one, which is every
// window in every layout.
func TestEngine_Pass_DropsAStackItCannotDraw(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		layout string
	}{
		{
			name: "a member with no frame",
			layout: `jq -c '{frames: [{number: 1, frame: {x: 0, y: 0, width: 500, height: 500}}], ` +
				`stacks: [{windows: [1, 2], active: 1}], state: {}}'`,
		},
		{
			name: "a member maximized over the others",
			layout: `jq -c '{frames: [{number: 1, frame: {x: 0, y: 0, width: 500, height: 500}}, ` +
				`{number: 2, frame: {x: 0, y: 0, width: 1000, height: 500}}], ` +
				`stacks: [{windows: [1, 2], active: 2}], state: {}}'`,
		},
		{
			name: "a stack of one",
			layout: `jq -c '{frames: [{number: 1, frame: {x: 0, y: 0, width: 500, height: 500}}], ` +
				`stacks: [{windows: [1], active: 1}], state: {}}'`,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			desktop := twoWindowDesktop()
			told := &heard{}

			engine := tiling.New(desktop, nil, nil)
			engine.SetStacks(told)
			engine.Update(enabled(testCase.layout), shell)

			// The frames still apply; only the stack is refused.
			err := engine.Pass(context.Background(), tiling.Event{Kind: created})
			if err != nil {
				t.Fatalf("Pass() error = %v", err)
			}

			if stacks := told.last(); len(stacks) != 0 {
				t.Fatalf("told %+v, want no stack", stacks)
			}

			if len(desktop.applied) != 1 {
				t.Fatalf(
					"applied %d times, want the frames to have been written",
					len(desktop.applied),
				)
			}
		})
	}
}

// TestEngine_Pass_ShowsTheLayoutAStackedWindowWhereItPutIt pins that the room
// taken for the tab bar never reaches the layout. Its next input has the frame
// it returned.
func TestEngine_Pass_ShowsTheLayoutAStackedWindowWhereItPutIt(t *testing.T) {
	t.Parallel()

	desktop := twoWindowDesktop()
	told := &heard{reserve: 28}

	engine := tiling.New(desktop, nil, nil)
	engine.SetStacks(told)
	engine.Update(enabled(stacking), shell)

	ctx := context.Background()

	err := engine.Pass(ctx, tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	desktop.land()

	// A reload changed the height. The windows still have the old one off.
	told.reserve = 40

	inputs, _, err := engine.Preview(ctx, tiling.Event{Kind: tiling.EventPreview})
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}

	want := action.Frame{Width: 500, Height: 500}
	for _, win := range inputs[0].Windows {
		if win.Frame != want {
			t.Fatalf("window %d is at %+v in the input, want %+v", win.Number, win.Frame, want)
		}
	}
}

// reportingTwoWindows is a desktop whose windows report a smallest size.
type reportingTwoWindows struct {
	*fakeDesktop

	least action.MinSize
}

func (d *reportingTwoWindows) MinSizes(numbers []uint32) map[uint32]action.MinSize {
	sizes := map[uint32]action.MinSize{}
	for _, number := range numbers {
		sizes[number] = d.least
	}

	return sizes
}

// TestEngine_Pass_AddsTheTabBarToTheMinimumHeight pins that a stacked window
// at its smallest height still has it with the tab bar's room off its frame.
func TestEngine_Pass_AddsTheTabBarToTheMinimumHeight(t *testing.T) {
	t.Parallel()

	desktop := &reportingTwoWindows{
		fakeDesktop: twoWindowDesktop(),
		least:       action.MinSize{Width: 300, Height: 200},
	}

	engine := tiling.New(desktop, nil, nil)
	engine.SetStacks(&heard{reserve: 28})
	engine.Update(enabled(stacking), shell)

	err := engine.Pass(t.Context(), tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	inputs, _, err := engine.Preview(t.Context(), tiling.Event{Kind: tiling.EventPreview})
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}

	want := action.MinSize{Width: 300, Height: 228}
	for _, win := range inputs[0].Windows {
		if win.MinSize == nil || *win.MinSize != want {
			t.Fatalf("minSize of window %d = %+v, want %+v", win.Number, win.MinSize, want)
		}
	}
}
