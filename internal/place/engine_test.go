package place_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/events"
	"github.com/y3owk1n/mimi/internal/place"
)

// move is one move the fake desktop was asked for.
type move struct {
	kind   string
	number uint32
	target int
	follow bool
}

// fakeDesktop lists whatever windows a test puts in it and records moves.
type fakeDesktop struct {
	mu      sync.Mutex
	windows []place.Window
	moves   []move
	// spaces and displays are where each window is now, by number; 1
	// when unset.
	spaces   map[uint32]int
	displays map[uint32]int
	// spanning is whether every display shows the same space.
	spanning bool
	// hidden is a window on a space that is not in front until it moves to
	// another space.
	hidden uint32
}

func (d *fakeDesktop) desktop() place.Desktop {
	return place.Desktop{
		Windows: func() []uint32 {
			d.mu.Lock()
			defer d.mu.Unlock()

			numbers := make([]uint32, 0, len(d.windows))
			for _, win := range d.windows {
				numbers = append(numbers, win.Number)
			}

			return numbers
		},
		WindowsOf: func(pid int) []place.Window {
			d.mu.Lock()
			defer d.mu.Unlock()

			var mine []place.Window

			for _, win := range d.windows {
				if win.PID == pid {
					mine = append(mine, win)
				}
			}

			return mine
		},
		Applications: func() []int {
			d.mu.Lock()
			defer d.mu.Unlock()

			seen := map[int]bool{}

			var pids []int

			for _, win := range d.windows {
				if !seen[win.PID] {
					seen[win.PID] = true
					pids = append(pids, win.PID)
				}
			}

			return pids
		},
		Located: func(win place.Window) (int, int) {
			d.mu.Lock()
			defer d.mu.Unlock()

			space, display := 1, 1

			if known, ok := d.spaces[win.Number]; ok {
				space = known
			}

			if known, ok := d.displays[win.Number]; ok {
				display = known
			}

			return space, display
		},
		Application: func(pid int) (string, string) {
			if pid == 10 {
				return "Slack", "com.tinyspeck.slackmacgap"
			}

			return "Other", "com.example.other"
		},
		MoveToSpace: func(_ int, number uint32, space int, follow bool) error {
			d.record(move{toSpace, number, space, follow})
			d.show(number)

			return nil
		},
		MoveToDisplay: func(_ int, number uint32, display int, follow bool) error {
			if d.isHidden(number) {
				return errHidden
			}

			d.record(move{toDisplay, number, display, follow})

			return nil
		},
		SpacesSpanDisplays: func() bool { return d.spanning },
	}
}

func (d *fakeDesktop) isHidden(number uint32) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.hidden == number
}

func (d *fakeDesktop) show(number uint32) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.hidden == number {
		d.hidden = 0
	}
}

func (d *fakeDesktop) record(m move) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.moves = append(d.moves, m)
}

func (d *fakeDesktop) open(win place.Window) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.windows = append(d.windows, win)
}

func (d *fakeDesktop) recorded() []move {
	d.mu.Lock()
	defer d.mu.Unlock()

	return append([]move(nil), d.moves...)
}

// runEngine starts an engine with rules over a desktop that already holds
// one Slack window on its rule's space, and returns the channel to raise
// events on and the engine for a reload.
func runEngine(
	t *testing.T,
	desktop *fakeDesktop,
	rules []config.TilingRule,
) (events.Subscriber, *place.Engine) {
	t.Helper()

	desktop.open(place.Window{PID: 10, Number: 1, Width: 800, Height: 600})
	desktop.mu.Lock()
	desktop.spaces = map[uint32]int{1: 3}
	desktop.mu.Unlock()

	engine := place.New(desktop.desktop(), nil)
	engine.Update(rules)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	sub := make(events.Subscriber, 4)
	go engine.Run(ctx, sub)

	settle()

	return sub, engine
}

const (
	toSpace   = "space"
	toDisplay = "display"
	slackGlob = "com.tinyspeck.*"
)

var errHidden = errors.New("window is not on the active space")

func settle() { time.Sleep(150 * time.Millisecond) }

func TestEngine_PlacesANewWindowOnceWhereItsRuleSays(t *testing.T) {
	t.Parallel()

	desktop := &fakeDesktop{}
	sub, _ := runEngine(t, desktop, []config.TilingRule{{BundleID: slackGlob, Space: 3}})

	// The window already open is left alone.
	sub <- events.Event{Kind: events.WindowCreated, PID: 10}

	settle()

	desktop.open(place.Window{PID: 10, Number: 2, Width: 800, Height: 600})

	sub <- events.Event{Kind: events.WindowCreated, PID: 10}

	settle()

	// The same window reported again is not moved again.
	sub <- events.Event{Kind: events.WindowCreated, PID: 10}

	settle()

	want := []move{{toSpace, 2, 3, true}}
	if got := desktop.recorded(); len(got) != 1 || got[0] != want[0] {
		t.Fatalf("moves = %v, want %v", got, want)
	}
}

func TestEngine_PlacesTheWindowsOfAnApplicationItReachedLate(t *testing.T) {
	t.Parallel()

	desktop := &fakeDesktop{}
	sub, _ := runEngine(t, desktop, []config.TilingRule{{BundleID: slackGlob, Space: 3}})

	desktop.open(place.Window{PID: 10, Number: 2, Width: 800, Height: 600})

	sub <- events.Event{Kind: events.AXAttached, PID: 10}

	settle()

	want := move{toSpace, 2, 3, true}
	if got := desktop.recorded(); len(got) != 1 || got[0] != want {
		t.Fatalf("moves = %v, want %v", got, want)
	}
}

func TestEngine_LeavesAWindowNoRuleNames(t *testing.T) {
	t.Parallel()

	desktop := &fakeDesktop{}
	sub, _ := runEngine(t, desktop, []config.TilingRule{{BundleID: slackGlob, Space: 3}})

	desktop.open(place.Window{PID: 11, Number: 5, Width: 800, Height: 600})

	sub <- events.Event{Kind: events.WindowCreated, PID: 11}

	settle()

	if got := desktop.recorded(); len(got) != 0 {
		t.Fatalf("moves = %v, want none", got)
	}
}

func TestEngine_MovesToADisplayWithoutFollowingWhenTold(t *testing.T) {
	t.Parallel()

	// The window open at startup is on display 2 already, so only the new
	// one moves.
	desktop := &fakeDesktop{displays: map[uint32]int{1: 2}}
	sub, _ := runEngine(
		t,
		desktop,
		[]config.TilingRule{{App: "Slack", Display: 2, Follow: new(false)}},
	)

	desktop.open(place.Window{PID: 10, Number: 2, Width: 800, Height: 600})

	sub <- events.Event{Kind: events.WindowCreated, PID: 10}

	settle()

	want := move{toDisplay, 2, 2, false}
	if got := desktop.recorded(); len(got) != 1 || got[0] != want {
		t.Fatalf("moves = %v, want %v", got, want)
	}
}

// TestEngine_MovesToBothOnlyWhenSpacesSpanDisplays covers a rule that names a
// space and a display. The window open at startup is on the space already,
// and the new one is in neither place.
func TestEngine_MovesToBothOnlyWhenSpacesSpanDisplays(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		spanning bool
		want     []move
	}{
		{"separate", false, []move{{toSpace, 2, 3, true}}},
		{"spanning", true, []move{
			{toDisplay, 1, 2, false},
			{toDisplay, 2, 2, false},
			{toSpace, 2, 3, true},
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			desktop := &fakeDesktop{spanning: test.spanning}
			sub, _ := runEngine(
				t,
				desktop,
				[]config.TilingRule{{BundleID: slackGlob, Space: 3, Display: 2}},
			)

			desktop.open(place.Window{PID: 10, Number: 2, Width: 800, Height: 600})

			sub <- events.Event{Kind: events.WindowCreated, PID: 10}

			settle()

			if got := desktop.recorded(); !slices.Equal(got, test.want) {
				t.Fatalf("moves = %v, want %v", got, test.want)
			}
		})
	}
}

// TestEngine_MovesAHiddenWindowToItsDisplayAfterItsSpace covers a window that
// the display move reaches only once the space move brings it to the front.
func TestEngine_MovesAHiddenWindowToItsDisplayAfterItsSpace(t *testing.T) {
	t.Parallel()

	desktop := &fakeDesktop{spanning: true, hidden: 1}
	runEngine(t, desktop, []config.TilingRule{{BundleID: slackGlob, Space: 4, Display: 2}})

	want := []move{{toSpace, 1, 4, false}, {toDisplay, 1, 2, false}}
	if got := desktop.recorded(); !slices.Equal(got, want) {
		t.Fatalf("moves = %v, want %v", got, want)
	}
}

func TestEngine_SweepsOpenWindowsIntoPlaceOnStartAndOnRuleChange(t *testing.T) {
	t.Parallel()

	desktop := &fakeDesktop{}
	// A second Slack window is open on the wrong space before the engine
	// starts.
	desktop.open(place.Window{PID: 10, Number: 2, Width: 800, Height: 600})

	_, engine := runEngine(t, desktop, []config.TilingRule{{BundleID: slackGlob, Space: 3}})

	want := []move{{toSpace, 2, 3, false}}
	if got := desktop.recorded(); len(got) != 1 || got[0] != want[0] {
		t.Fatalf("moves after start = %v, want %v, without follow", got, want)
	}

	// A reload with the same rules sweeps nothing.
	engine.Update([]config.TilingRule{{BundleID: slackGlob, Space: 3}})
	settle()

	if got := desktop.recorded(); len(got) != 1 {
		t.Fatalf("moves after an unchanged reload = %v, want the one from startup", got)
	}

	// A reload that changes the destination sweeps again.
	engine.Update([]config.TilingRule{{BundleID: slackGlob, Space: 4}})
	settle()

	if got := desktop.recorded(); len(got) != 3 || got[1].target != 4 || got[2].target != 4 {
		t.Fatalf("moves after a changed reload = %v, want both windows sent to space 4", got)
	}
}

// TestEngine_KindFilterAnswersWhileReadingWindows pins that the bus filter
// never waits for the engine to read an application's windows. The daemon's
// router asks it about every event, so a filter that waited would delay
// every other subscriber's events while a slow application answered.
func TestEngine_KindFilterAnswersWhileReadingWindows(t *testing.T) {
	t.Parallel()

	var reading sync.Once

	inRead := make(chan struct{})
	release := make(chan struct{})

	fake := &fakeDesktop{}
	desktop := fake.desktop()
	windowsOf := desktop.WindowsOf
	desktop.WindowsOf = func(pid int) []place.Window {
		reading.Do(func() { close(inRead) })
		<-release

		return windowsOf(pid)
	}

	engine := place.New(desktop, nil)
	engine.Update([]config.TilingRule{{BundleID: slackGlob, Space: 3}})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	t.Cleanup(func() { close(release) })

	sub := make(events.Subscriber, 1)
	go engine.Run(ctx, sub)

	sub <- events.Event{Kind: events.WindowCreated, PID: 10}

	<-inRead

	answered := make(chan bool, 1)

	go func() { answered <- engine.KindFilter()(events.WindowCreated) }()

	select {
	case admitted := <-answered:
		if !admitted {
			t.Error("KindFilter refused window_created with a rule that places windows")
		}
	case <-time.After(time.Second):
		t.Error("KindFilter waited for the window read to end")
	}
}
