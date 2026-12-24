//nolint:testpackage // sets the resize grace, as resize_test does
package tiling

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/events"
)

// fillLayout gives every window the whole of its display, and keeps the event
// as its state.
const fillLayout = `jq -c '.display.visible as $box | ` +
	`{frames: [.windows[] | {number, frame: $box}], state: .event}'`

// movingDesktop is a snappingDesktop with two displays side by side, which
// reports the change an action made.
type movingDesktop struct {
	*snappingDesktop

	changeMu  sync.Mutex
	changedAt time.Time
	toDisplay bool
}

func newMovingDesktop() *movingDesktop {
	// The menu bar keeps a window that fills its display from looking like
	// a full screen one.
	left := action.Frame{Y: 30, Width: 1000, Height: 970}
	right := action.Frame{X: 1000, Y: 30, Width: 1000, Height: 970}

	return &movingDesktop{snappingDesktop: &snappingDesktop{
		frame: action.Frame{Width: 500, Height: 500},
		displays: []action.DisplayEntry{
			{Index: 1, ID: 1, Frame: action.Frame{Width: 1000, Height: 1000}, Visible: left},
			{
				Index:   2,
				ID:      2,
				Frame:   action.Frame{X: 1000, Width: 1000, Height: 1000},
				Visible: right,
			},
		},
	}}
}

func (d *movingDesktop) ActiveSpaces() (map[uint32]int, error) {
	return map[uint32]int{1: 1, 2: 2}, nil
}

func (d *movingDesktop) ActiveSpaceIDs() (map[uint32]uint64, error) {
	return map[uint32]uint64{1: 1001, 2: 1002}, nil
}

func (d *movingDesktop) WindowChanges(since time.Time) []action.WindowChange {
	d.changeMu.Lock()
	defer d.changeMu.Unlock()

	if !d.changedAt.After(since) {
		return nil
	}

	return []action.WindowChange{{Number: 1, ToDisplay: d.toDisplay}}
}

func (d *movingDesktop) noteChange(toDisplay bool) {
	d.changeMu.Lock()
	defer d.changeMu.Unlock()

	d.changedAt, d.toDisplay = time.Now(), toDisplay
}

// moveToRight moves the window to the right display, as
// move_window_to_display does.
func (d *movingDesktop) moveToRight() {
	d.move(1000)
	d.noteChange(true)
}

// widen makes the window by points wider, as resize_window does.
func (d *movingDesktop) widen(by float64) {
	d.mu.Lock()
	d.frame.Width += by
	d.mu.Unlock()

	d.noteChange(false)
}

// wantOnRight fails the test unless the window fills the right display.
func (d *movingDesktop) wantOnRight(t *testing.T) {
	t.Helper()

	d.mu.Lock()
	defer d.mu.Unlock()

	if want := d.displays[1].Visible; d.frame != want {
		t.Errorf("window frame = %+v, want %+v", d.frame, want)
	}
}

// runMoving starts an engine on desktop with a grace no test outlasts.
func runMoving(t *testing.T, desktop *movingDesktop, layout string) chan events.Event {
	t.Helper()

	engine := New(desktop, nil, nil)
	engine.resizeGrace = time.Minute
	engine.Update(config.TilingConfig{
		Enabled:        true,
		RelayoutOnDrag: true,
		DebounceMS:     10,
		TimeoutSecs:    5,
		Layout:         layout,
		// The engine reads its frames back after twice this.
		Animation: config.AnimationConfig{Enabled: true, DurationMS: 100, Easing: "ease-out"},
	}, "/bin/sh")

	sub := make(chan events.Event, 4)

	go engine.Run(t.Context(), sub)

	return sub
}

// TestEngine_Run_LaysOutADisplayMoveInsideTheGrace pins that a window an
// action moves to another display is laid out there, even right after a pass,
// when any other move is taken for the engine's own write. The engine's own
// write for it runs no further pass.
func TestEngine_Run_LaysOutADisplayMoveInsideTheGrace(t *testing.T) {
	t.Parallel()

	desktop := newMovingDesktop()
	sub := runMoving(t, desktop, fillLayout)

	waitForCount(t, desktop.snappingDesktop, 1)
	desktop.moveToRight()

	sub <- events.Event{Kind: events.WindowMove, PID: 10}

	waitForCount(t, desktop.snappingDesktop, 2)
	desktop.wantOnRight(t)

	sub <- events.Event{Kind: events.WindowMove, PID: 10}

	time.Sleep(200 * time.Millisecond)

	if applies := desktop.count(); applies != 2 {
		t.Errorf("laid out %d times after the move, want once", applies-1)
	}
}

// TestEngine_Run_KeepsADisplayMoveMadeDuringAPass pins that a pass which read
// the window before an action moved it does not write it back to the display
// it left, and that the window is laid out on the new one. That holds for the
// first pass too, before the engine has placed the window at all.
func TestEngine_Run_KeepsADisplayMoveMadeDuringAPass(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		// during is the event whose pass the move lands in.
		during string
		// before is how many applies come before that pass.
		before int
	}{
		{name: "a later pass", during: string(events.WindowFocus), before: 1},
		{name: "the first pass", during: EventStartup, before: 0},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			started, moved := filepath.Join(dir, "started"), filepath.Join(dir, "moved")

			// The layout run for that event waits until the window has moved.
			layout := `input=$(cat); case "$input" in *'"` + testCase.during + `"'*) touch '` +
				started + `'; while [ ! -e '` + moved + `' ]; do sleep 0.01; done;; esac; ` +
				`printf '%s' "$input" | ` + fillLayout

			desktop := newMovingDesktop()
			sub := runMoving(t, desktop, layout)

			waitForCount(t, desktop.snappingDesktop, testCase.before)

			if testCase.before > 0 {
				sub <- events.Event{Kind: events.WindowFocus, PID: 10}
			}

			waitForFile(t, started)
			desktop.moveToRight()

			err := os.WriteFile(moved, nil, 0o600)
			if err != nil {
				t.Fatalf("WriteFile() error = %v", err)
			}

			sub <- events.Event{Kind: events.WindowMove, PID: 10}

			waitForCount(t, desktop.snappingDesktop, testCase.before+1)
			time.Sleep(200 * time.Millisecond)

			desktop.wantOnRight(t)
		})
	}
}

// TestEngine_Run_TellsTheLayoutOfADisplayMoveOnce pins that a layout which
// answers a display move with no frames is not told of it again on the next
// move event.
func TestEngine_Run_TellsTheLayoutOfADisplayMoveOnce(t *testing.T) {
	t.Parallel()

	told := filepath.Join(t.TempDir(), "told")
	layout := `input=$(cat); case "$input" in *'"window_move"'*) echo x >>'` + told +
		`'; echo '{}';; *) printf '%s' "$input" | ` + fillLayout + `;; esac`

	desktop := newMovingDesktop()
	sub := runMoving(t, desktop, layout)

	waitForCount(t, desktop.snappingDesktop, 1)
	desktop.moveToRight()

	sub <- events.Event{Kind: events.WindowMove, PID: 10}

	waitForFile(t, told)
	time.Sleep(200 * time.Millisecond)

	first, err := os.ReadFile(told)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	sub <- events.Event{Kind: events.WindowMove, PID: 10}

	time.Sleep(200 * time.Millisecond)

	second, err := os.ReadFile(told)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	if len(second) != len(first) {
		t.Errorf(
			"layout runs for the move = %d bytes, then %d, want no more",
			len(first),
			len(second),
		)
	}
}

// waitForFile waits until path exists.
func waitForFile(t *testing.T, path string) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, err := os.Stat(path)
		if err == nil {
			return
		}

		time.Sleep(5 * time.Millisecond)
	}

	t.Fatalf("waited for %s", filepath.Base(path))
}
