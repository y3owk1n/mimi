package tiling //nolint:testpackage // sets the resize grace, as resize_test does

import (
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/events"
)

// stallingDesktop is a snappingDesktop whose animated apply stalls. The
// window stops partway and reaches its frame only after delay, as when its
// application is slow to answer a step. Once the window has landed, every
// read of the windows takes readDelay.
type stallingDesktop struct {
	*snappingDesktop

	delay     time.Duration
	readDelay time.Duration

	landingMu sync.Mutex
	landed    chan struct{}
	landedAt  time.Time
}

func (d *stallingDesktop) Apply(frames []action.WindowFrame, animation *action.Animation) error {
	if animation == nil {
		return d.snappingDesktop.Apply(frames, nil)
	}

	finish := frames[0].Frame

	d.mu.Lock()
	d.applies++
	d.frame.X = (d.frame.X + finish.X) / 2
	d.mu.Unlock()

	landed := make(chan struct{})

	d.landingMu.Lock()
	d.landed = landed
	d.landingMu.Unlock()

	time.AfterFunc(d.delay, func() {
		d.mu.Lock()
		d.frame = finish
		d.mu.Unlock()

		d.landingMu.Lock()
		d.landedAt = time.Now()
		d.landingMu.Unlock()

		close(landed)
	})

	return nil
}

func (d *stallingDesktop) Windows() (action.WindowsInfo, error) {
	if _, landed := d.WaitLanded(0); landed && d.readDelay > 0 {
		time.Sleep(d.readDelay)
	}

	return d.snappingDesktop.Windows()
}

func (d *stallingDesktop) WaitLanded(timeout time.Duration) (time.Time, bool) {
	d.landingMu.Lock()
	landed := d.landed
	d.landingMu.Unlock()

	if landed == nil {
		return time.Time{}, true
	}

	select {
	case <-landed:
	default:
		select {
		case <-landed:
		case <-time.After(timeout):
			return time.Time{}, false
		}
	}

	d.landingMu.Lock()
	defer d.landingMu.Unlock()

	return d.landedAt, true
}

// waitForLanding waits for the window to land, failing the test past the
// deadline.
func (d *stallingDesktop) waitForLanding(t *testing.T) {
	t.Helper()

	if _, landed := d.WaitLanded(2 * time.Second); !landed {
		t.Fatal("the window never landed")
	}
}

// startStalling runs an engine with animation and relayout_on_drag on over
// a stallingDesktop, and waits for its startup pass to set the window off.
func startStalling(t *testing.T, desktop *stallingDesktop) chan<- events.Event {
	t.Helper()

	engine := New(desktop, nil, nil)
	engine.resizeGrace = 100 * time.Millisecond
	engine.Update(config.TilingConfig{
		Enabled:        true,
		RelayoutOnDrag: true,
		DebounceMS:     10,
		TimeoutSecs:    5,
		Layout:         placeOneWindow,
		Animation: config.AnimationConfig{
			Enabled:    true,
			DurationMS: 10,
			Easing:     "linear",
		},
	}, "/bin/sh")

	sub := make(chan events.Event, 4)

	go engine.Run(t.Context(), sub)

	waitForCount(t, desktop.snappingDesktop, 1)

	return sub
}

// TestEngine_Run_TakesALateLandingForItsOwnWrite pins that the engine runs
// no pass for its own late landing. The window's application is slow to
// answer a step, so the animation lands after the resize grace. A move
// raised on the way runs no pass. The move its last step raises runs none
// either, even when the engine reads the windows before its read-back has
// stored where the window landed.
func TestEngine_Run_TakesALateLandingForItsOwnWrite(t *testing.T) {
	t.Parallel()

	desktop := &stallingDesktop{
		snappingDesktop: &snappingDesktop{frame: action.Frame{X: 400, Width: 800, Height: 800}},
		delay:           300 * time.Millisecond,
		readDelay:       50 * time.Millisecond,
	}
	sub := startStalling(t, desktop)

	// The window moves on the way, past the grace and before it lands.
	time.Sleep(150 * time.Millisecond)

	sub <- events.Event{Kind: events.WindowMove, PID: 10}

	desktop.waitForLanding(t)

	sub <- events.Event{Kind: events.WindowMove, PID: 10}

	time.Sleep(300 * time.Millisecond)

	if applies := desktop.count(); applies != 1 {
		t.Fatalf("laid out %d times for the engine's own late landing, want none", applies-1)
	}
}

// TestEngine_Run_ReadsBackWhereALateLandingEnded pins that the engine
// reads back where a late window landed, not where it stalled. A move well
// after the landing, with the window still where it landed, runs no pass.
func TestEngine_Run_ReadsBackWhereALateLandingEnded(t *testing.T) {
	t.Parallel()

	desktop := &stallingDesktop{
		snappingDesktop: &snappingDesktop{frame: action.Frame{X: 400, Width: 800, Height: 800}},
		delay:           300 * time.Millisecond,
	}
	sub := startStalling(t, desktop)

	desktop.waitForLanding(t)
	time.Sleep(200 * time.Millisecond)

	sub <- events.Event{Kind: events.WindowMove, PID: 10}

	time.Sleep(200 * time.Millisecond)

	if applies := desktop.count(); applies != 1 {
		t.Fatalf("laid out %d times for a window where it landed, want none", applies-1)
	}
}

// TestEngine_DropPreview_IgnoresTheEnginesOwnMoves pins that a window the
// engine is still moving into place is not taken for a dragged one, and that
// a drag shows once it has landed.
func TestEngine_DropPreview_IgnoresTheEnginesOwnMoves(t *testing.T) {
	t.Parallel()

	desktop := &stallingDesktop{
		snappingDesktop: &snappingDesktop{frame: action.Frame{X: 400, Width: 800, Height: 800}},
		delay:           300 * time.Millisecond,
	}
	engine := New(desktop, nil, nil)
	engine.Update(config.TilingConfig{
		Enabled:        true,
		RelayoutOnDrag: true,
		TimeoutSecs:    5,
		Layout:         placeOneWindow,
		Animation: config.AnimationConfig{
			Enabled:    true,
			DurationMS: 10,
			Easing:     "linear",
		},
	}, "/bin/sh")

	err := engine.Pass(t.Context(), Event{Kind: EventRelayout})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	target, found, err := engine.DropPreview(t.Context())
	if found || err != nil {
		t.Fatalf("DropPreview() on the way = %+v, %v, err %v, want no drag", target, found, err)
	}

	// Wait for the read-back too, or it could remember the drag below as
	// where the window landed.
	desktop.waitForLanding(t)
	engine.Wait()

	desktop.mu.Lock()
	desktop.frame.X += 200
	desktop.mu.Unlock()

	_, found, err = engine.DropPreview(t.Context())
	if !found || err != nil {
		t.Fatalf("DropPreview() of a drag after the landing = %v, err %v, want a drop", found, err)
	}
}
