package stackbar_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/events"
	"github.com/y3owk1n/mimi/internal/native"
	"github.com/y3owk1n/mimi/internal/stackbar"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// fakeDrawer records what it was asked to draw.
type fakeDrawer struct {
	mu     sync.Mutex
	syncs  [][]stackbar.Bar
	clears int
}

func (d *fakeDrawer) Sync(bars []stackbar.Bar, _ *action.Animation) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.syncs = append(d.syncs, bars)
}

func (d *fakeDrawer) Clear() {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.clears++
}

func (d *fakeDrawer) last() []stackbar.Bar {
	d.mu.Lock()
	defer d.mu.Unlock()

	if len(d.syncs) == 0 {
		return nil
	}

	return d.syncs[len(d.syncs)-1]
}

func (d *fakeDrawer) counts() (int, int) {
	d.mu.Lock()
	defer d.mu.Unlock()

	return len(d.syncs), d.clears
}

const windowTitle = "title"

// What the fake desktop records for a close and a focus.
const (
	closed2  = "close 2"
	focused3 = "focus 3"
)

var errRefused = errors.New("refused")

func enabled() config.StackbarConfig {
	return config.StackbarConfig{Enabled: true, Height: 28}
}

func stackOf(active uint32, windows ...uint32) tiling.PlacedStack {
	members := make([]tiling.StackMember, len(windows))
	for index, number := range windows {
		members[index] = tiling.StackMember{Number: number, PID: 10, App: "App", Title: windowTitle}
	}

	return tiling.PlacedStack{
		Windows: windows, Active: active,
		Frame:   action.Frame{X: 10, Y: 20, Width: 300, Height: 400},
		Members: members,
	}
}

// TestTracker_Show_DrawsATabPerWindow pins what reaches the drawer: a bar in
// the reserved top of the stack's frame, a tab for every window in it, and
// which one is in front.
func TestTracker_Show_DrawsATabPerWindow(t *testing.T) {
	t.Parallel()

	draw := &fakeDrawer{}
	tracker := stackbar.New(draw, nil, nil)
	tracker.Update(enabled())

	stack := stackOf(4243, 4242, 4243, 4244)
	stack.Members[2].Title = ""
	tracker.Show([]tiling.PlacedStack{stack}, nil)

	bars := draw.last()
	if len(bars) != 1 {
		t.Fatalf("drew %d bars, want 1", len(bars))
	}

	bar := bars[0]
	if len(bar.Tabs) != 3 || bar.Front != 4243 || bar.Active != 1 {
		t.Fatalf("bar = %+v, want 3 tabs with 4243 in front", bar)
	}

	if bar.Tabs[0].Title != windowTitle || bar.Tabs[2].Title != "App" {
		t.Fatalf("tabs = %+v, want titles, and the application's name without one", bar.Tabs)
	}

	want := stack.Frame
	want.Height = tracker.Reserve(stack)

	if bar.Frame.X != want.X || bar.Frame.Y != want.Y || bar.Frame.Width != want.Width ||
		bar.Frame.Height >= want.Height {
		t.Fatalf("bar frame = %+v, want it within %+v", bar.Frame, want)
	}
}

// TestTracker_Show_MarksTheFirstWhenActiveIsNotAMember pins that a layout
// naming a window that is not in the stack still gets a bar beside one that is.
func TestTracker_Show_MarksTheFirstWhenActiveIsNotAMember(t *testing.T) {
	t.Parallel()

	draw := &fakeDrawer{}
	tracker := stackbar.New(draw, nil, nil)
	tracker.Update(enabled())

	tracker.Show([]tiling.PlacedStack{stackOf(9999, 4242, 4243)}, nil)

	if bars := draw.last(); len(bars) != 1 || bars[0].Front != 4242 || bars[0].Active != 0 {
		t.Fatalf("bars = %+v, want the first window marked", bars)
	}
}

// TestTracker_Reserve_StaysTheSameWhicheverWindowIsInFront pins that switching
// between the windows of a stack moves none of them.
func TestTracker_Reserve_StaysTheSameWhicheverWindowIsInFront(t *testing.T) {
	t.Parallel()

	tracker := stackbar.New(&fakeDrawer{}, nil, nil)
	tracker.Update(enabled())

	for _, active := range []uint32{1, 2, 3} {
		if got := tracker.Reserve(stackOf(active, 1, 2, 3)); got != 28 {
			t.Fatalf("Reserve() with %d in front = %v, want 28", active, got)
		}
	}
}

// TestTracker_Show_LeavesAShortStackAlone pins that a stack too short to spare
// the room gets no bar and gives up no height.
func TestTracker_Show_LeavesAShortStackAlone(t *testing.T) {
	t.Parallel()

	draw := &fakeDrawer{}
	tracker := stackbar.New(draw, nil, nil)
	tracker.Update(enabled())

	short := stackOf(1, 1, 2)
	short.Frame.Height = 80
	tracker.Show([]tiling.PlacedStack{short}, nil)

	if got := tracker.Reserve(short); got != 0 {
		t.Fatalf("Reserve() = %v, want 0", got)
	}

	if bars := draw.last(); len(bars) != 0 {
		t.Fatalf("drew %+v, want no bar", bars)
	}
}

// TestTracker_Run_PutsAChangedTitleInItsTab pins that a title changes without
// a pass, and that one for a window with no tab draws nothing.
func TestTracker_Run_PutsAChangedTitleInItsTab(t *testing.T) {
	t.Parallel()

	draw := &fakeDrawer{}
	tracker := stackbar.New(draw, nil, nil)
	tracker.Update(enabled())

	if tracker.KindFilter()(events.WindowTitleChange) {
		t.Fatal("asked for title changes with no bar up")
	}

	tracker.Show([]tiling.PlacedStack{stackOf(1, 1, 2)}, nil)

	if !tracker.KindFilter()(events.WindowTitleChange) {
		t.Fatal("asked for no title changes with a bar up")
	}

	sub := make(chan events.Event, 2)
	sub <- events.Event{Kind: events.WindowTitleChange, WindowNumber: 9, WindowTitle: "other"}

	sub <- events.Event{Kind: events.WindowTitleChange, WindowNumber: 2, WindowTitle: " new\nline "}

	close(sub)
	tracker.Run(context.Background(), sub, nil)

	if syncs, _ := draw.counts(); syncs != 2 {
		t.Fatalf("drew %d times, want once for the stack and once for the title", syncs)
	}

	if tabs := draw.last()[0].Tabs; tabs[0].Title != windowTitle || tabs[1].Title != "new line" {
		t.Fatalf("tabs = %+v, want the second retitled", tabs)
	}
}

// TestTracker_Show_DrawsNothingWhileDisabled pins that the indicator is off by
// default and costs a pass nothing when it is.
func TestTracker_Show_DrawsNothingWhileDisabled(t *testing.T) {
	t.Parallel()

	draw := &fakeDrawer{}
	tracker := stackbar.New(draw, nil, nil)

	tracker.Show([]tiling.PlacedStack{stackOf(4242, 4242, 4243)}, nil)

	if syncs, clears := draw.counts(); syncs != 0 || clears != 0 {
		t.Fatalf("drew %d times and cleared %d while disabled, want neither", syncs, clears)
	}
}

// TestTracker_Update_ClearsWhatIsDrawnWhenSwitchedOff pins that switching the
// indicator off takes it off screen at once, rather than leaving it until a
// pass that may never come.
func TestTracker_Update_ClearsWhatIsDrawnWhenSwitchedOff(t *testing.T) {
	t.Parallel()

	draw := &fakeDrawer{}
	tracker := stackbar.New(draw, nil, nil)
	tracker.Update(enabled())
	tracker.Show([]tiling.PlacedStack{stackOf(4242, 4242, 4243)}, nil)

	off := enabled()
	off.Enabled = false
	tracker.Update(off)

	if _, clears := draw.counts(); clears != 1 {
		t.Fatalf("cleared %d times, want 1", clears)
	}

	// And again is not another call into the window server.
	tracker.Update(off)

	if _, clears := draw.counts(); clears != 1 {
		t.Fatalf("cleared %d times after a second off, want 1", clears)
	}
}

// TestTracker_Show_StopsDrawingWhenTheStacksGo pins that a pass with no stack
// takes the last one off screen, and that the pass after it draws again. A bar
// on a space that was not in front is still up, and its windows may be gone.
func TestTracker_Show_StopsDrawingWhenTheStacksGo(t *testing.T) {
	t.Parallel()

	draw := &fakeDrawer{}
	tracker := stackbar.New(draw, nil, nil)
	tracker.Update(enabled())

	tracker.Show([]tiling.PlacedStack{stackOf(4242, 4242, 4243)}, nil)
	tracker.Show(nil, nil)

	syncs, _ := draw.counts()
	if syncs != 2 {
		t.Fatalf("drew %d times, want the stack and then nothing", syncs)
	}

	if bars := draw.last(); len(bars) != 0 {
		t.Fatalf("last draw = %+v, want no bars", bars)
	}

	tracker.Show(nil, nil)

	if syncs, _ := draw.counts(); syncs != 3 {
		t.Fatalf("drew %d times, want a second pass with no stack to draw again", syncs)
	}

	tracker.Clear()
	tracker.Show(nil, nil)

	if syncs, clears := draw.counts(); syncs != 3 || clears != 1 {
		t.Fatalf("drew %d times after %d clears, want nothing drawn after one", syncs, clears)
	}
}

// fakeDesktop records what a tab asked for, in order.
type fakeDesktop struct {
	mu      sync.Mutex
	calls   []string
	refuses error
	// onFocus, when set, runs inside each Focus.
	onFocus func()
}

func (d *fakeDesktop) Focus(number uint32) error {
	if d.onFocus != nil {
		d.onFocus()
	}

	return d.did("focus %d", number)
}

func (d *fakeDesktop) Close(number uint32) error    { return d.did("close %d", number) }
func (d *fakeDesktop) Minimize(number uint32) error { return d.did("minimize %d", number) }

func (d *fakeDesktop) HoldTab(number uint32, at tiling.Point) {
	_ = d.did("hold %d at %v,%v", number, at.X, at.Y)
}

func (d *fakeDesktop) ReleaseTab() { _ = d.did("release") }

func (d *fakeDesktop) DropTab(_ context.Context, drop tiling.TabDrop) error {
	return d.did("drop %d into %d at %d", drop.Number, drop.Into, drop.Index)
}

func (d *fakeDesktop) MoveOut(_ context.Context, number uint32) error {
	return d.did("move out %d", number)
}

func (d *fakeDesktop) did(format string, args ...any) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.calls = append(d.calls, fmt.Sprintf(format, args...))

	return d.refuses
}

// ask runs the tracker over one thing asked of a tab.
func ask(tracker *stackbar.Tracker, evt native.StackTabEvent) {
	asked := make(chan native.StackTabEvent)
	sub := make(chan events.Event)

	go func() {
		asked <- evt

		close(sub)
	}()

	tracker.Run(context.Background(), sub, asked)
}

// TestTracker_Run_FocusesTheWindowOfAClickedTab pins that a click marks the tab
// before its window has focus, and that the mark goes back when the window
// cannot be focused.
func TestTracker_Run_FocusesTheWindowOfAClickedTab(t *testing.T) {
	t.Parallel()

	for name, failure := range map[string]error{"focused": nil, "refused": errRefused} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			draw := &fakeDrawer{}
			markedFirst := false
			desk := &fakeDesktop{refuses: failure, onFocus: func() {
				markedFirst = draw.last()[0].Active == 1
			}}

			tracker := stackbar.New(draw, desk, nil)
			tracker.Update(enabled())
			tracker.Show([]tiling.PlacedStack{stackOf(1, 1, 2)}, nil)

			ask(tracker, native.StackTabEvent{Kind: native.StackTabChosen, Number: 2})

			if !slices.Equal(desk.calls, []string{"focus 2"}) || !markedFirst {
				t.Fatalf(
					"did %v, tab marked first %t, want focus 2 and true",
					desk.calls,
					markedFirst,
				)
			}

			want := 1
			if failure != nil {
				want = 0
			}

			if got := draw.last()[0].Active; got != want {
				t.Fatalf("active tab = %d, want %d", got, want)
			}
		})
	}
}

// TestTracker_Run_DoesWhatATabIsAsked pins what each thing the user can do to a
// tab does to the windows. Closing or minimizing the window with focus goes to
// the tab beside it first, and closing any other leaves focus alone.
func TestTracker_Run_DoesWhatATabIsAsked(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		evt  native.StackTabEvent
		want []string
	}{
		{
			"close the focused one",
			native.StackTabEvent{Kind: native.StackTabClosed, Number: 2},
			[]string{focused3, closed2},
		},
		{
			"close one behind",
			native.StackTabEvent{Kind: native.StackTabClosed, Number: 3},
			[]string{"close 3"},
		},
		{
			"close the others",
			native.StackTabEvent{Kind: native.StackTabOthersClosed, Number: 3},
			[]string{focused3, "close 1", closed2},
		},
		{
			"minimize the focused one",
			native.StackTabEvent{Kind: native.StackTabMinimized, Number: 2},
			[]string{focused3, "minimize 2"},
		},
		{
			"move out",
			native.StackTabEvent{Kind: native.StackTabMovedOut, Number: 2},
			[]string{"move out 2"},
		},
		{
			"hold outside the bar",
			native.StackTabEvent{Kind: native.StackTabHeld, Number: 2, X: 5, Y: 6},
			[]string{"hold 2 at 5,6"},
		},
		{
			"drop among tabs",
			native.StackTabEvent{Kind: native.StackTabDropped, Number: 2, Into: 1, Index: 1},
			[]string{"release", "drop 2 into 1 at 1"},
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			desk := &fakeDesktop{}
			tracker := stackbar.New(&fakeDrawer{}, desk, nil)
			tracker.Update(enabled())

			stack := stackOf(2, 1, 2, 3)
			stack.Focused = true
			tracker.Show([]tiling.PlacedStack{stack}, nil)

			ask(tracker, test.evt)

			desk.mu.Lock()
			defer desk.mu.Unlock()

			if !slices.Equal(desk.calls, test.want) {
				t.Fatalf("did %v, want %v", desk.calls, test.want)
			}
		})
	}
}

// TestTracker_Run_FocusesAWindowThatStaysOpen pins that a window still there
// after its tab was closed gets focus, since its application may be asking
// whether to save.
func TestTracker_Run_FocusesAWindowThatStaysOpen(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		desk := &fakeDesktop{}
		tracker := stackbar.New(&fakeDrawer{}, desk, nil)
		tracker.Update(enabled())
		tracker.Show([]tiling.PlacedStack{stackOf(1, 1, 2)}, nil)

		ask(tracker, native.StackTabEvent{Kind: native.StackTabClosed, Number: 2})
		time.Sleep(time.Second)
		synctest.Wait()

		if want := []string{closed2, "focus 2"}; !slices.Equal(desk.calls, want) {
			t.Fatalf("did %v, want %v", desk.calls, want)
		}
	})
}
