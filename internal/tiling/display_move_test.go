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
// reports the display moves an action made.
type movingDesktop struct {
	*snappingDesktop

	movedMu sync.Mutex
	movedAt time.Time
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

func (d *movingDesktop) DisplayMoves(since time.Time) []uint32 {
	d.movedMu.Lock()
	defer d.movedMu.Unlock()

	if !d.movedAt.After(since) {
		return nil
	}

	return []uint32{1}
}

// moveToRight moves the window to the right display, as
// move_window_to_display does.
func (d *movingDesktop) moveToRight() {
	d.move(1000)

	d.movedMu.Lock()
	defer d.movedMu.Unlock()

	d.movedAt = time.Now()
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
	}, "/bin/sh")

	sub := make(chan events.Event, 4)

	go engine.Run(t.Context(), sub)

	waitForCount(t, desktop.snappingDesktop, 1)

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
// it left.
func TestEngine_Run_KeepsADisplayMoveMadeDuringAPass(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	started, moved := filepath.Join(dir, "started"), filepath.Join(dir, "moved")

	// The layout run for the focus event waits until the window has moved.
	layout := `input=$(cat); case "$input" in *'"window_focus"'*) touch '` + started +
		`'; while [ ! -e '` + moved + `' ]; do sleep 0.01; done;; esac; ` +
		`printf '%s' "$input" | ` + fillLayout

	desktop := newMovingDesktop()
	sub := runMoving(t, desktop, layout)

	sub <- events.Event{Kind: events.WindowFocus, PID: 10}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, err := os.Stat(started)
		if err == nil {
			break
		}

		time.Sleep(5 * time.Millisecond)
	}

	desktop.moveToRight()

	err := os.WriteFile(moved, nil, 0o600)
	if err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	sub <- events.Event{Kind: events.WindowMove, PID: 10}

	waitForCount(t, desktop.snappingDesktop, 2)
	time.Sleep(200 * time.Millisecond)

	desktop.wantOnRight(t)
}
