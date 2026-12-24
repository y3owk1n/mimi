//nolint:testpackage // sets the resize grace, as resize_test does
package tiling

import (
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/events"
)

// movingDesktop is a snappingDesktop that reports the display moves an action
// made.
type movingDesktop struct {
	*snappingDesktop

	movedMu sync.Mutex
	movedAt time.Time
}

func (d *movingDesktop) TakeDisplayMoves(since time.Time) []uint32 {
	d.movedMu.Lock()
	defer d.movedMu.Unlock()

	if !d.movedAt.After(since) {
		return nil
	}

	d.movedAt = time.Time{}

	return []uint32{1}
}

// moveToDisplay moves the window as move_window_to_display does.
func (d *movingDesktop) moveToDisplay(dx float64) {
	d.move(dx)

	d.movedMu.Lock()
	defer d.movedMu.Unlock()

	d.movedAt = time.Now()
}

// TestEngine_Run_LaysOutADisplayMoveInsideTheGrace pins that a window an
// action moves to another display is laid out there, even right after a pass,
// when any other move is taken for the engine's own write. The engine's own
// write for it runs no further pass.
func TestEngine_Run_LaysOutADisplayMoveInsideTheGrace(t *testing.T) {
	t.Parallel()

	desktop := &movingDesktop{
		snappingDesktop: &snappingDesktop{frame: action.Frame{Width: 500, Height: 500}},
	}
	engine := New(desktop, nil, nil)
	engine.resizeGrace = time.Minute
	engine.Update(config.TilingConfig{
		Enabled:        true,
		RelayoutOnDrag: true,
		DebounceMS:     10,
		TimeoutSecs:    5,
		Layout: `jq -c '{frames: [{number: 1, frame: {x: 0, y: 0, width: 800, height: 800}}], ` +
			`state: {last: .event.kind, windows: .event.windows}}'`,
	}, "/bin/sh")

	sub := make(chan events.Event, 4)

	go engine.Run(t.Context(), sub)

	waitForCount(t, desktop.snappingDesktop, 1)

	desktop.moveToDisplay(2000)

	sub <- events.Event{Kind: events.WindowMove, PID: 10}

	waitForCount(t, desktop.snappingDesktop, 2)

	inputs, _, err := engine.Preview(t.Context(), Event{Kind: EventPreview})
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}

	if got, want := string(inputs[0].State), `{"last":"window_move","windows":[1]}`; got != want {
		t.Errorf("state = %s, want %s", got, want)
	}

	sub <- events.Event{Kind: events.WindowMove, PID: 10}

	time.Sleep(200 * time.Millisecond)

	if applies := desktop.count(); applies != 2 {
		t.Errorf("laid out %d times after the move, want once", applies-1)
	}
}
