package mousefocus_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/mousefocus"
	"github.com/y3owk1n/mimi/internal/native"
)

// listed is the windows of the fake desktop. Windows 1 and 2 are side by side.
// The pointer never finds the others, which can only be in front: 3 and 5 are
// inside window 2, and 4 is partly outside it. Window 5 is on top.
//
//nolint:gochecknoglobals // read only
var listed = map[uint32]native.ListedWindow{
	1: {Number: 1, Frame: native.Frame{W: 500, H: 500}},
	2: {Number: 2, Frame: native.Frame{X: 500, W: 500, H: 500}},
	3: {Number: 3, Frame: native.Frame{X: 600, Y: 100, W: 200, H: 200}},
	4: {Number: 4, Frame: native.Frame{X: 400, Y: 100, W: 200, H: 200}},
	5: {Number: 5, Frame: native.Frame{X: 600, Y: 100, W: 200, H: 200}, Layer: native.OnTopLayer},
}

// fakeDesktop has the listed windows and records every focus.
type fakeDesktop struct {
	mu        sync.Mutex
	front     uint32
	focused   []uint32
	buttonDwn bool
	started   int
	stopped   int
}

func (d *fakeDesktop) desktop() mousefocus.Desktop {
	return mousefocus.Desktop{
		WindowAt: func(p native.Point) (native.ListedWindow, bool) {
			switch {
			case p.X < 500:
				return listed[1], true
			case p.X < 1000:
				return listed[2], true
			default:
				return native.ListedWindow{}, false
			}
		},
		Frontmost: func() (native.ListedWindow, bool) {
			d.mu.Lock()
			defer d.mu.Unlock()

			front, found := listed[d.front]

			return front, found
		},
		ButtonDown: func() bool {
			d.mu.Lock()
			defer d.mu.Unlock()

			return d.buttonDwn
		},
		Focus: func(number uint32) error {
			d.mu.Lock()
			defer d.mu.Unlock()

			d.front = number
			d.focused = append(d.focused, number)

			return nil
		},
		Start: func() bool {
			d.mu.Lock()
			defer d.mu.Unlock()

			d.started++

			return true
		},
		Stop: func() {
			d.mu.Lock()
			defer d.mu.Unlock()

			d.stopped++
		},
	}
}

func (d *fakeDesktop) focusedWindows() []uint32 {
	d.mu.Lock()
	defer d.mu.Unlock()

	return append([]uint32(nil), d.focused...)
}

// runEngine starts an enabled engine and returns the channel to move the
// pointer on, and a wait that gives a settle the time to happen.
func runEngine(t *testing.T, desktop *fakeDesktop, enabled bool) (chan native.Point, func()) {
	t.Helper()

	engine := mousefocus.New(desktop.desktop(), nil, nil)
	engine.Update(config.MouseConfig{FocusFollowsMouse: enabled})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	moves := make(chan native.Point, 1)
	go engine.Run(ctx, moves)

	return moves, func() { time.Sleep(120 * time.Millisecond) }
}

func TestEngine_FocusesTheWindowThePointerRestsOn(t *testing.T) {
	t.Parallel()

	desktop := &fakeDesktop{front: 1}
	moves, settled := runEngine(t, desktop, true)

	moves <- native.Point{X: 700, Y: 100}

	settled()

	// Resting on the same window again focuses nothing more.
	moves <- native.Point{X: 800, Y: 200}

	settled()

	if got := desktop.focusedWindows(); len(got) != 1 || got[0] != 2 {
		t.Fatalf("focused = %v, want [2]", got)
	}
}

// TestEngine_LeavesAWindowItWouldHide pins that the focused window keeps the
// focus when the window under the pointer would hide it.
func TestEngine_LeavesAWindowItWouldHide(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		front uint32
		want  []uint32
	}{
		"all of it is inside":   {front: 3},
		"part of it is outside": {front: 4, want: []uint32{2}},
		"it stays on top":       {front: 5, want: []uint32{2}},
		"no window is in front": {want: []uint32{2}},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			desktop := &fakeDesktop{front: test.front}
			moves, settled := runEngine(t, desktop, true)

			moves <- native.Point{X: 700, Y: 400}

			settled()

			if got := desktop.focusedWindows(); !slices.Equal(got, test.want) {
				t.Fatalf("focused = %v, want %v", got, test.want)
			}
		})
	}
}

func TestEngine_LeavesFocusAloneWhileAButtonIsDownOrOverNothing(t *testing.T) {
	t.Parallel()

	desktop := &fakeDesktop{front: 1, buttonDwn: true}
	moves, settled := runEngine(t, desktop, true)

	moves <- native.Point{X: 700, Y: 100}

	settled()

	desktop.mu.Lock()
	desktop.buttonDwn = false
	desktop.mu.Unlock()

	moves <- native.Point{X: 1500, Y: 100}

	settled()

	if got := desktop.focusedWindows(); len(got) != 0 {
		t.Fatalf("focused = %v, want none", got)
	}
}

func TestEngine_SkipsAFocusWhoseWindowLeftThePointerWhileQueued(t *testing.T) {
	t.Parallel()

	desktop := &fakeDesktop{front: 1}
	fake := desktop.desktop()
	windowAt := fake.WindowAt

	var switchMu sync.Mutex

	switched := false
	fake.WindowAt = func(point native.Point) (native.ListedWindow, bool) {
		switchMu.Lock()
		defer switchMu.Unlock()

		if switched {
			return listed[3], true
		}

		return windowAt(point)
	}

	// An action ahead in the queue switches spaces, so window 3 is under
	// the pointer by the time the focus runs.
	serialize := func(fn func() error) error {
		switchMu.Lock()
		switched = true
		switchMu.Unlock()

		return fn()
	}

	engine := mousefocus.New(fake, serialize, nil)
	engine.Update(config.MouseConfig{FocusFollowsMouse: true})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	moves := make(chan native.Point, 1)
	go engine.Run(ctx, moves)

	moves <- native.Point{X: 700, Y: 100}

	time.Sleep(120 * time.Millisecond)

	if got := desktop.focusedWindows(); len(got) != 0 {
		t.Fatalf("focused = %v, want none", got)
	}
}

func TestEngine_SkipsAFocusThatWouldHideAWindowFocusedWhileQueued(t *testing.T) {
	t.Parallel()

	desktop := &fakeDesktop{front: 1}

	// An action ahead in the queue focuses window 3, which is inside the
	// window under the pointer.
	serialize := func(fn func() error) error {
		desktop.mu.Lock()
		desktop.front = 3
		desktop.mu.Unlock()

		return fn()
	}

	engine := mousefocus.New(desktop.desktop(), serialize, nil)
	engine.Update(config.MouseConfig{FocusFollowsMouse: true})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	moves := make(chan native.Point, 1)
	go engine.Run(ctx, moves)

	moves <- native.Point{X: 700, Y: 400}

	time.Sleep(120 * time.Millisecond)

	if got := desktop.focusedWindows(); len(got) != 0 {
		t.Fatalf("focused = %v, want none", got)
	}
}

func TestEngine_Update_StartsAndStopsThePointerTap(t *testing.T) {
	t.Parallel()

	desktop := &fakeDesktop{front: 1}
	engine := mousefocus.New(desktop.desktop(), nil, nil)

	engine.Update(config.MouseConfig{FocusFollowsMouse: true})
	engine.Update(config.MouseConfig{FocusFollowsMouse: true})
	engine.Update(config.MouseConfig{FocusFollowsMouse: false})

	desktop.mu.Lock()
	defer desktop.mu.Unlock()

	if desktop.started != 1 || desktop.stopped != 1 {
		t.Fatalf("started %d, stopped %d, want 1 and 1", desktop.started, desktop.stopped)
	}
}
