//nolint:testpackage // sets the resize grace, which is not configuration
package tiling

import (
	"context"
	"fmt"
	"maps"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/events"
)

// easeOut is the easing the tests animate with.
const easeOut = "ease-out"

// clampingDesktop is a desktop of two windows, the second of which refuses
// any width under its minimum the way a window with a minimum size does.
type clampingDesktop struct {
	mu       sync.Mutex
	frames   map[uint32]action.Frame
	minWidth float64
	applies  [][]action.WindowFrame
	// lateReads is how many reads after an apply still report the frames
	// from before it, the way an application that has not finished
	// resizing does. previous holds those frames.
	lateReads int
	previous  map[uint32]action.Frame
	// passingReads is how many reads after the next apply report window 2
	// at passing instead, the way an application still resizing on its own
	// shows a size on the way. Apply arms it from passingAfterApply.
	passingReads      int
	passingAfterApply int
	passing           action.Frame
	// unanswered is whether window 2 is listed as one whose application has
	// not answered its last write.
	unanswered bool
}

func (d *clampingDesktop) Windows() (action.WindowsInfo, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	frames := d.frames
	if d.lateReads > 0 && d.previous != nil {
		d.lateReads--
		frames = d.previous
	}

	if d.passingReads > 0 {
		d.passingReads--
		frames = maps.Clone(frames)
		frames[2] = d.passing
	}

	return action.WindowsInfo{Focused: 0, Windows: []action.WindowEntry{
		{Number: 1, PID: 10, App: "A", Display: 1, Frame: frames[1]},
		{Number: 2, PID: 20, App: "B", Display: 1, Frame: frames[2], Unanswered: d.unanswered},
	}}, nil
}

func (d *clampingDesktop) Displays() ([]action.DisplayEntry, error) {
	return []action.DisplayEntry{{
		Index:   1,
		ID:      1,
		Frame:   action.Frame{Width: 1000, Height: 1000},
		Visible: action.Frame{Width: 1000, Height: 1000},
	}}, nil
}

func (d *clampingDesktop) ActiveSpaces() (map[uint32]int, error) { return map[uint32]int{1: 1}, nil }

func (d *clampingDesktop) ActiveSpaceIDs() (map[uint32]uint64, error) {
	return map[uint32]uint64{1: 1001}, nil
}

func (d *clampingDesktop) FullScreenDisplays() (map[uint32]bool, error) {
	return map[uint32]bool{}, nil
}

func (d *clampingDesktop) Margins() (action.MarginsInfo, error) { return action.MarginsInfo{}, nil }

func (d *clampingDesktop) Focus(uint32) error { return nil }

func (d *clampingDesktop) Apply(frames []action.WindowFrame, _ *action.Animation) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.applies = append(d.applies, frames)
	d.passingReads, d.passingAfterApply = d.passingAfterApply, 0

	d.previous = map[uint32]action.Frame{}
	maps.Copy(d.previous, d.frames)

	for _, frame := range frames {
		landed := frame.Frame
		if frame.Number == 2 && landed.Width < d.minWidth {
			landed.Width = d.minWidth
		}

		d.frames[frame.Number] = landed
	}

	return nil
}

func (d *clampingDesktop) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()

	return len(d.applies)
}

func (d *clampingDesktop) widthAsked(pass int, number uint32) float64 {
	d.mu.Lock()
	defer d.mu.Unlock()

	for _, frame := range d.applies[pass] {
		if frame.Number == number {
			return frame.Frame.Width
		}
	}

	return -1
}

// waitForApplies waits until the engine has applied the desktop want times,
// then a little longer so a pass that should not come has the chance to.
func (d *clampingDesktop) waitForApplies(t *testing.T, want int, why string) {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)
	for d.count() < want && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	time.Sleep(200 * time.Millisecond)

	if got := d.count(); got != want {
		t.Fatalf("%s: applied %d times, want %d", why, got, want)
	}
}

// TestEngine_Run_LearnsAMinimumSizeAndReplaysOnce pins the contract: a
// window that lands wider than asked is reported to the layout with its
// minSize on the next input, that input comes at once as a relayout pass,
// and a layout that then honors the minimum raises no further pass.
func TestEngine_Run_LearnsAMinimumSizeAndReplaysOnce(t *testing.T) {
	t.Parallel()

	desktop := &clampingDesktop{
		frames: map[uint32]action.Frame{
			1: {Width: 500, Height: 500},
			2: {X: 500, Width: 500, Height: 500},
		},
		minWidth: 600,
	}
	engine := New(desktop, nil, nil)
	engine.resizeGrace = 50 * time.Millisecond
	engine.Update(config.TilingConfig{
		Enabled:     true,
		DebounceMS:  10,
		TimeoutSecs: 5,
		// Two columns: the second as wide as its minimum when one is known,
		// else half.
		Layout: `jq -c '(.windows[1].minSize.width // 500) as $w | {frames: [` +
			`{number: 1, frame: {x: 0, y: 0, width: (1000 - $w), height: 1000}}, ` +
			`{number: 2, frame: {x: (1000 - $w), y: 0, width: $w, height: 1000}}], state: null}'`,
	}, "/bin/sh")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sub := make(events.Subscriber, 8)
	done := make(chan struct{})

	go func() {
		engine.Run(ctx, sub)
		close(done)
	}()

	// Startup asks for two halves, the window refuses, and the engine
	// replays with the minimum known. Then nothing more.
	desktop.waitForApplies(t, 2, "startup and the pass that learned the minimum")

	if got := desktop.widthAsked(0, 2); got != 500 {
		t.Fatalf("first pass asked width %v for window 2, want 500", got)
	}

	if got := desktop.widthAsked(1, 2); got != 600 {
		t.Fatalf("second pass asked width %v for window 2, want its minimum 600", got)
	}

	if got := desktop.widthAsked(1, 1); got != 400 {
		t.Fatalf("second pass asked width %v for window 1, want the rest 400", got)
	}

	inputs, _, err := engine.Preview(ctx, Event{Kind: EventPreview})
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}

	if inputs[0].Windows[1].MinSize == nil || inputs[0].Windows[1].MinSize.Width != 600 ||
		inputs[0].Windows[1].MinSize.Height != 0 {
		t.Fatalf("minSize = %+v, want width 600 and no height", inputs[0].Windows[1].MinSize)
	}

	if inputs[0].Windows[0].MinSize != nil {
		t.Fatalf(
			"minSize = %+v for the window that took its frame, want none",
			inputs[0].Windows[0].MinSize,
		)
	}

	// The application lowers its minimum. The next pass writes the old
	// minimum, the window takes it, and the hint stays: taking what was
	// asked says nothing about anything smaller.
	desktop.mu.Lock()
	desktop.minWidth = 300
	desktop.mu.Unlock()

	sub <- events.Event{Kind: events.WindowFocus, PID: 10}

	desktop.waitForApplies(t, 3, "a pass after the minimum dropped")

	if got := desktop.widthAsked(2, 2); got != 600 {
		t.Fatalf("third pass asked width %v for window 2, want the remembered 600", got)
	}

	cancel()
	<-done
}

// TestEngine_Run_ForgetsAMinimumTheWindowNoLongerHas pins that a window which
// later takes a frame smaller than the one it refused loses its minimum, so
// the engine stops handing it to the layout. That holds on a pass where no
// other window refuses anything.
func TestEngine_Run_ForgetsAMinimumTheWindowNoLongerHas(t *testing.T) {
	t.Parallel()

	desktop := &clampingDesktop{
		frames: map[uint32]action.Frame{
			1: {Width: 500, Height: 500},
			2: {X: 500, Width: 500, Height: 500},
		},
		minWidth: 600,
	}
	engine := New(desktop, nil, nil)
	engine.resizeGrace = 50 * time.Millisecond
	engine.Update(config.TilingConfig{
		Enabled:     true,
		DebounceMS:  10,
		TimeoutSecs: 5,
		// The layout asks for two halves whatever the windows report, so a
		// later pass asks below the minimum the second window refused at first.
		Layout: `jq -c '{frames: [{number: 1, frame: {x: 0, y: 0, width: 500, height: 1000}}, ` +
			`{number: 2, frame: {x: 500, y: 0, width: 500, height: 1000}}], state: null}'`,
	}, "/bin/sh")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sub := make(events.Subscriber, 8)
	done := make(chan struct{})

	go func() {
		engine.Run(ctx, sub)
		close(done)
	}()

	desktop.waitForApplies(t, 2, "startup and the pass that learned the minimum")

	if got := minSizeOfSecond(t, engine); got == nil || got.Width != 600 {
		t.Fatalf("minSize = %+v, want width 600", got)
	}

	desktop.mu.Lock()
	desktop.minWidth = 300
	desktop.mu.Unlock()

	sub <- events.Event{Kind: events.WindowFocus, PID: 10}

	desktop.waitForApplies(t, 3, "a pass after the minimum dropped")

	// The engine forgets only after its confirming read, a while after the
	// apply.
	got := minSizeOfSecond(t, engine)
	for deadline := time.Now().Add(3 * time.Second); got != nil && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)

		got = minSizeOfSecond(t, engine)
	}

	if got != nil {
		t.Fatalf("minSize = %+v after the window took less, want none", got)
	}

	cancel()
	<-done
}

// TestEngine_Run_KeepsAMinimumThroughASizeOnTheWay pins that the engine reads
// again before it forgets a minimum. Terminal, while it changes its font,
// reports a size far below its minimum for a moment after an apply.
// Forgetting the minimum from that read would cost a refusal on the next pass
// to learn it back.
func TestEngine_Run_KeepsAMinimumThroughASizeOnTheWay(t *testing.T) {
	t.Parallel()

	desktop := &clampingDesktop{
		frames: map[uint32]action.Frame{
			1: {Width: 500, Height: 500},
			2: {X: 500, Width: 500, Height: 500},
		},
		minWidth: 600,
	}
	engine := New(desktop, nil, nil)
	engine.resizeGrace = 50 * time.Millisecond
	engine.Update(config.TilingConfig{
		Enabled:     true,
		DebounceMS:  10,
		TimeoutSecs: 5,
		Layout: `jq -c '{frames: [{number: 1, frame: {x: 0, y: 0, width: 500, height: 1000}}, ` +
			`{number: 2, frame: {x: 500, y: 0, width: 500, height: 1000}}], state: null}'`,
	}, "/bin/sh")

	sub := make(events.Subscriber, 8)

	go engine.Run(t.Context(), sub)

	desktop.waitForApplies(t, 2, "startup and the pass that learned the minimum")

	desktop.mu.Lock()
	desktop.passingAfterApply = 1
	desktop.passing = action.Frame{X: 500, Width: 200, Height: 200}
	desktop.mu.Unlock()

	sub <- events.Event{Kind: events.WindowFocus, PID: 10}

	desktop.waitForApplies(t, 3, "a pass that reads a size on the way")
	time.Sleep(confirmRefusal + 500*time.Millisecond)

	if got := minSizeOfSecond(t, engine); got == nil || got.Width != 600 {
		t.Fatalf("minSize = %+v after a size on the way, want width 600 kept", got)
	}

	if got := desktop.count(); got != 3 {
		t.Fatalf("applied %d times, want 3: nothing was learned again", got)
	}
}

// TestEngine_Run_DoesNotLearnFromAFrameTheWindowServerClamped pins that a
// window landing larger than asked has not always refused anything. A window
// as large as its display took a frame that never applied, since no minimum
// is that big. The window server clamps a window asked for a frame past the
// display's edge, since it keeps part of every window on screen. The engine
// learns no minimum from either and runs no extra pass.
func TestEngine_Run_DoesNotLearnFromAFrameTheWindowServerClamped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		minWidth float64
		secondX  int
	}{
		{name: "a window as large as its display", minWidth: 1000, secondX: 500},
		{name: "a frame asked past the display's edge", minWidth: 600, secondX: 600},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			desktop := &clampingDesktop{
				frames: map[uint32]action.Frame{
					1: {Width: 500, Height: 500},
					2: {X: 500, Width: 500, Height: 500},
				},
				minWidth: testCase.minWidth,
			}
			engine := New(desktop, nil, nil)
			engine.resizeGrace = 50 * time.Millisecond
			engine.Update(config.TilingConfig{
				Enabled:     true,
				DebounceMS:  10,
				TimeoutSecs: 5,
				Layout: `jq -c '{frames: [{number: 1, frame: {x: 0, y: 0, width: 500, height: 1000}}, ` +
					fmt.Sprintf(
						`{number: 2, frame: {x: %d, y: 0, width: 500, height: 1000}}], state: null}'`,
						testCase.secondX,
					),
			}, "/bin/sh")

			sub := make(events.Subscriber, 8)

			go engine.Run(t.Context(), sub)

			// Long enough for the read-back, the confirming read, and the
			// pass a wrongly learned minimum would have asked for.
			desktop.waitForApplies(t, 1, "startup alone")
			time.Sleep(confirmRefusal + 500*time.Millisecond)

			if got := desktop.count(); got != 1 {
				t.Fatalf("applied %d times, want 1: a clamped frame is not a refusal", got)
			}

			if got := minSizeOfSecond(t, engine); got != nil {
				t.Fatalf("minSize = %+v, want none", got)
			}
		})
	}
}

// minSizeOfSecond is the minimum the engine would hand the layout for the
// clamping desktop's second window, or nil for none.
func minSizeOfSecond(t *testing.T, engine *Engine) *action.MinSize {
	t.Helper()

	inputs, _, err := engine.Preview(t.Context(), Event{Kind: EventPreview})
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}

	return inputs[0].Windows[1].MinSize
}

// TestEngine_Reset_ForgetsMinimums pins that a reset drops learned
// minimums along with the state, and that a minimum survives a pass that
// does not list its window, which is what leaving its space does.
func TestEngine_Reset_ForgetsMinimums(t *testing.T) {
	t.Parallel()

	desktop := &clampingDesktop{
		frames: map[uint32]action.Frame{
			1: {Width: 500, Height: 500},
			2: {X: 500, Width: 500, Height: 500},
		},
		minWidth: 600,
	}
	engine := New(desktop, nil, nil)
	engine.minSizes[7] = learnedMinSize{size: action.MinSize{Width: 900}, at: time.Now()}
	engine.Update(config.TilingConfig{
		Enabled:     true,
		TimeoutSecs: 5,
		Layout: `jq -c '{frames: [{number: 1, frame: {x: 0, y: 0, width: 500, height: 1000}}, ` +
			`{number: 2, frame: {x: 500, y: 0, width: 500, height: 1000}}], state: null}'`,
	}, "/bin/sh")

	err := engine.Pass(context.Background(), Event{Kind: EventRelayout})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	engine.Wait()

	if got := engine.minSizes[7].size; got != (action.MinSize{Width: 900}) {
		t.Fatalf("minSize for a window on another space = %+v after a pass, want kept", got)
	}

	if got := engine.minSizes[2].size; got != (action.MinSize{Width: 600}) {
		t.Fatalf("minSize = %+v, want width 600", got)
	}

	_, err = engine.Reset(false)
	if err != nil {
		t.Fatalf("Reset() error = %v", err)
	}

	if len(engine.minSizes) != 0 {
		t.Fatalf("minSizes = %v after a reset, want none", engine.minSizes)
	}
}

// TestEngine_Run_KeepsAnAskedPassUnderAnOwnResizeEcho pins the loop: the
// relayout the engine asks for on learning a minimum still runs when one
// of its own writes echoes back as a resize event in the meantime.
func TestEngine_Run_KeepsAnAskedPassUnderAnOwnResizeEcho(t *testing.T) {
	t.Parallel()

	desktop := &clampingDesktop{
		frames: map[uint32]action.Frame{
			1: {Width: 500, Height: 500},
			2: {X: 500, Width: 500, Height: 500},
		},
		minWidth: 600,
	}
	engine := New(desktop, nil, nil)
	engine.resizeGrace = time.Second
	engine.Update(config.TilingConfig{
		Enabled:        true,
		RelayoutOnDrag: true,
		DebounceMS:     50,
		TimeoutSecs:    5,
		Layout: `jq -c '(.windows[1].minSize.width // 500) as $w | {frames: [` +
			`{number: 1, frame: {x: 0, y: 0, width: (1000 - $w), height: 1000}}, ` +
			`{number: 2, frame: {x: (1000 - $w), y: 0, width: $w, height: 1000}}], state: null}'`,
	}, "/bin/sh")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sub := make(events.Subscriber, 8)
	done := make(chan struct{})

	go func() {
		engine.Run(ctx, sub)
		close(done)
	}()

	deadline := time.Now().Add(3 * time.Second)
	for desktop.count() < 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	// The startup write echoes back as a resize while the relayout the
	// readback asked for is still waiting out the debounce.
	time.Sleep(10 * time.Millisecond)

	sub <- events.Event{Kind: events.WindowResize, PID: 20}

	deadline = time.Now().Add(3 * time.Second)
	for desktop.count() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	if got := desktop.count(); got != 2 {
		t.Fatalf("applied %d times, want the relayout to have run under the echo", got)
	}

	if got := desktop.widthAsked(1, 2); got != 600 {
		t.Fatalf("second pass asked width %v for window 2, want its minimum 600", got)
	}

	cancel()
	<-done
}

// TestEngine_Run_KeepsASpaceSwitchPassUnderItsMoveEchoes pins that the
// engine lays out a space switch even when the windows it slides raise moves
// before the debounce ends, as activating an application on another space
// does.
func TestEngine_Run_KeepsASpaceSwitchPassUnderItsMoveEchoes(t *testing.T) {
	t.Parallel()

	desktop := &clampingDesktop{
		frames: map[uint32]action.Frame{
			1: {Width: 500, Height: 500},
			2: {X: 500, Width: 500, Height: 500},
		},
	}
	engine := New(desktop, nil, nil)
	engine.resizeGrace = time.Second
	engine.Update(config.TilingConfig{
		Enabled:        true,
		RelayoutOnDrag: true,
		DebounceMS:     50,
		TimeoutSecs:    5,
		Layout:         `jq -c '{frames: [.windows[] | {number, frame}], state: null}'`,
	}, "/bin/sh")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sub := make(events.Subscriber, 8)
	done := make(chan struct{})

	go func() {
		engine.Run(ctx, sub)
		close(done)
	}()

	deadline := time.Now().Add(3 * time.Second)
	for desktop.count() < 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	sub <- events.Event{Kind: events.WorkspaceChanged}

	time.Sleep(10 * time.Millisecond)

	sub <- events.Event{Kind: events.WindowMove, PID: 20}

	deadline = time.Now().Add(3 * time.Second)
	for desktop.count() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	if got := desktop.count(); got != 2 {
		t.Fatalf("applied %d times, want the space switch laid out under the move", got)
	}

	cancel()
	<-done
}

// TestEngine_Run_DoesNotLearnFromAWindowStillResizing pins the read-back
// against an application that applies a size late: the first read sees the
// old, larger frame, and a minimum learned from it would be wrong. The
// engine reads again before believing a refusal, and learns nothing.
func TestEngine_Run_DoesNotLearnFromAWindowStillResizing(t *testing.T) {
	t.Parallel()

	desktop := &clampingDesktop{
		frames: map[uint32]action.Frame{
			1: {Width: 500, Height: 1000},
			2: {X: 500, Width: 500, Height: 1000},
		},
		lateReads: 2,
	}
	engine := New(desktop, nil, nil)
	engine.resizeGrace = 50 * time.Millisecond
	engine.Update(config.TilingConfig{
		Enabled:     true,
		DebounceMS:  10,
		TimeoutSecs: 5,
		Layout: `jq -c '{frames: [` +
			`{number: 1, frame: {x: 0, y: 0, width: 500, height: 500}}, ` +
			`{number: 2, frame: {x: 500, y: 0, width: 500, height: 500}}], state: null}'`,
	}, "/bin/sh")

	ctx := t.Context()

	sub := make(events.Subscriber, 8)

	go engine.Run(ctx, sub)

	deadline := time.Now().Add(3 * time.Second)
	for desktop.count() < 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	// Long enough for the read-back, the confirming read, and the pass a
	// wrongly learned minimum would have asked for.
	time.Sleep(confirmRefusal + 500*time.Millisecond)

	if got := desktop.count(); got != 1 {
		t.Fatalf("applied %d times, want 1: a late resize is not a refusal", got)
	}

	engine.mu.Lock()
	defer engine.mu.Unlock()

	if len(engine.minSizes) != 0 {
		t.Fatalf("learned %v, want nothing", engine.minSizes)
	}
}

// TestEngine_Run_DoesNotLearnFromAnUnansweredFrame pins that a window whose
// application has not answered its last write teaches no minimum. The window
// keeps its old size while the application is not responding.
func TestEngine_Run_DoesNotLearnFromAnUnansweredFrame(t *testing.T) {
	t.Parallel()

	desktop := &clampingDesktop{
		frames: map[uint32]action.Frame{
			1: {Width: 500, Height: 1000},
			2: {X: 400, Width: 600, Height: 1000},
		},
		minWidth:   600,
		unanswered: true,
	}
	engine := New(desktop, nil, nil)
	engine.resizeGrace = 50 * time.Millisecond
	engine.Update(config.TilingConfig{
		Enabled:     true,
		DebounceMS:  10,
		TimeoutSecs: 5,
		Layout: `jq -c '{frames: [` +
			`{number: 1, frame: {x: 0, y: 0, width: 500, height: 1000}}, ` +
			`{number: 2, frame: {x: 500, y: 0, width: 500, height: 1000}}], state: null}'`,
	}, "/bin/sh")

	go engine.Run(t.Context(), make(events.Subscriber, 8))

	desktop.waitForApplies(t, 1, "startup")
	time.Sleep(confirmRefusal + 500*time.Millisecond)

	engine.mu.Lock()
	defer engine.mu.Unlock()

	if len(engine.minSizes) != 0 {
		t.Fatalf("learned %v, want nothing", engine.minSizes)
	}

	if got := engine.applied[2]; got.Width != 500 {
		t.Fatalf("window 2 is placed at %+v, want the frame it was asked to take", got)
	}
}

// serializedDesktop counts the applies that run outside the serializer.
type serializedDesktop struct {
	*clampingDesktop

	inside  atomic.Bool
	outside atomic.Int32
}

func (d *serializedDesktop) Apply(frames []action.WindowFrame, animation *action.Animation) error {
	if !d.inside.Load() {
		d.outside.Add(1)
	}

	return d.clampingDesktop.Apply(frames, animation)
}

// TestEngine_Run_RewritesARefusedFrameThroughTheSerializer pins that the
// frame the engine writes again after an animated apply goes through the
// serializer, so it never interleaves with an action from the socket.
func TestEngine_Run_RewritesARefusedFrameThroughTheSerializer(t *testing.T) {
	t.Parallel()

	desktop := &serializedDesktop{clampingDesktop: &clampingDesktop{
		frames: map[uint32]action.Frame{
			1: {Width: 500, Height: 500},
			2: {X: 500, Width: 500, Height: 500},
		},
		minWidth: 600,
	}}

	var serializeMu sync.Mutex

	serialize := func(work func() error) error {
		serializeMu.Lock()
		defer serializeMu.Unlock()

		desktop.inside.Store(true)
		defer desktop.inside.Store(false)

		return work()
	}

	engine := New(desktop, serialize, nil)
	engine.Update(config.TilingConfig{
		Enabled:     true,
		DebounceMS:  10,
		TimeoutSecs: 5,
		Animation:   config.AnimationConfig{Enabled: true, DurationMS: 10, Easing: easeOut},
		Layout: `jq -c '{frames: [` +
			`{number: 1, frame: {x: 0, y: 0, width: 500, height: 1000}}, ` +
			`{number: 2, frame: {x: 500, y: 0, width: 500, height: 1000}}], state: null}'`,
	}, "/bin/sh")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})

	go func() {
		engine.Run(ctx, make(events.Subscriber))
		close(done)
	}()

	// Startup asks for window 2 at half, the window keeps its minimum, and
	// the engine writes the frame once more without animation.
	desktop.waitForApplies(t, 2, "startup and the rewrite of the refused frame")

	if got := desktop.outside.Load(); got != 0 {
		t.Fatalf("%d applies ran outside the serializer, want none", got)
	}

	cancel()
	<-done
}

// TestEngine_Pause_StopsTheRewriteOfARefusedFrame pins that a pause also stops
// the frame the engine would write again a moment after an animated apply.
func TestEngine_Pause_StopsTheRewriteOfARefusedFrame(t *testing.T) {
	t.Parallel()

	desktop := &clampingDesktop{
		frames: map[uint32]action.Frame{
			1: {Width: 500, Height: 500},
			2: {X: 500, Width: 500, Height: 500},
		},
		minWidth: 600,
	}

	engine := New(desktop, nil, nil)
	engine.Update(config.TilingConfig{
		Enabled:     true,
		TimeoutSecs: 5,
		Animation:   config.AnimationConfig{Enabled: true, DurationMS: 10, Easing: easeOut},
		Layout: `jq -c '{frames: [` +
			`{number: 1, frame: {x: 0, y: 0, width: 500, height: 1000}}, ` +
			`{number: 2, frame: {x: 500, y: 0, width: 500, height: 1000}}], state: null}'`,
	}, "/bin/sh")

	err := engine.Pass(context.Background(), Event{Kind: EventStartup})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	err = engine.Pause()
	if err != nil {
		t.Fatalf("Pause() error = %v", err)
	}

	engine.background.Wait()
	desktop.waitForApplies(t, 1, "the pass, and nothing after the pause")
}

// reportingDesktop is a clampingDesktop whose window server reports a smallest
// width for window 2.
type reportingDesktop struct {
	*clampingDesktop

	reported float64
}

func (d *reportingDesktop) MinSizes([]uint32) map[uint32]action.MinSize {
	d.mu.Lock()
	defer d.mu.Unlock()

	return map[uint32]action.MinSize{2: {Width: d.reported}}
}

// sharing is a layout that gives window 2 its minimum, or half.
const sharing = `jq -c '([.windows[1].minSize.width // 0, 500] | max) as $w | {frames: [` +
	`{number: 1, frame: {x: 0, y: 0, width: (1000 - $w), height: 1000}}, ` +
	`{number: 2, frame: {x: (1000 - $w), y: 0, width: $w, height: 1000}}], state: null}'`

// halving is a layout that gives each window half, whatever it needs.
const halving = `jq -c '{frames: [{number: 1, frame: {x: 0, y: 0, width: 500, height: 1000}}, ` +
	`{number: 2, frame: {x: 500, y: 0, width: 500, height: 1000}}], state: null}'`

// runLayout starts an engine on desktop with layout, and returns it with the
// channel that sends it events.
func runLayout(t *testing.T, desktop Desktop, layout string) (*Engine, events.Subscriber) {
	t.Helper()

	engine := New(desktop, nil, nil)
	engine.resizeGrace = 50 * time.Millisecond
	engine.Update(config.TilingConfig{
		Enabled: true, DebounceMS: 10, TimeoutSecs: 5, Layout: layout,
	}, "/bin/sh")

	sub := make(events.Subscriber, 8)

	go engine.Run(t.Context(), sub)

	return engine, sub
}

func twoHalves(minWidth float64) *clampingDesktop {
	return &clampingDesktop{
		frames: map[uint32]action.Frame{
			1: {Width: 500, Height: 1000},
			2: {X: 500, Width: 500, Height: 1000},
		},
		minWidth: minWidth,
	}
}

// TestEngine_Run_GivesTheReportedMinimumOnTheFirstPass pins that a layout
// makes room for a window before the window refuses anything, and that it
// follows a minimum the application changes, both ways.
func TestEngine_Run_GivesTheReportedMinimumOnTheFirstPass(t *testing.T) {
	t.Parallel()

	desktop := &reportingDesktop{clampingDesktop: twoHalves(600), reported: 600}
	_, sub := runLayout(t, desktop, sharing)

	desktop.waitForApplies(t, 1, "startup")
	time.Sleep(confirmRefusal + 300*time.Millisecond)

	for pass, want := range []float64{600, 550, 700} {
		if pass > 0 {
			desktop.mu.Lock()
			desktop.minWidth, desktop.reported = want, want
			desktop.mu.Unlock()

			sub <- events.Event{Kind: events.WindowFocus, PID: 10}
		}

		desktop.waitForApplies(t, pass+1, "one pass each, with nothing to learn")

		if got := desktop.widthAsked(pass, 2); got != want {
			t.Fatalf("pass %d asked width %v for window 2, want its minimum %v", pass, got, want)
		}
	}
}

// TestEngine_Run_AsksOnceWhenALayoutIgnoresTheReportedMinimum pins that a
// window at its reported minimum is no refusal. The engine has nothing to
// learn from it, so it asks for no other pass. Window 1 lands late, which makes
// the engine read every window a second time.
func TestEngine_Run_AsksOnceWhenALayoutIgnoresTheReportedMinimum(t *testing.T) {
	t.Parallel()

	desktop := &reportingDesktop{clampingDesktop: twoHalves(600), reported: 600}
	desktop.frames[1] = action.Frame{Width: 900, Height: 1000}
	desktop.lateReads = 1
	engine, _ := runLayout(t, desktop, halving)

	desktop.waitForApplies(t, 1, "startup")
	time.Sleep(confirmRefusal + 500*time.Millisecond)

	if got := desktop.count(); got != 1 {
		t.Fatalf("applied %d times, want 1", got)
	}

	if got := engine.State().MinSizes; len(got) != 0 {
		t.Fatalf("learned %v, want nothing", got)
	}
}

// TestEngine_Run_LearnsWhatTheReportedMinimumLeavesOut pins that a window
// which keeps more than the window server says still gets its room.
func TestEngine_Run_LearnsWhatTheReportedMinimumLeavesOut(t *testing.T) {
	t.Parallel()

	desktop := &reportingDesktop{clampingDesktop: twoHalves(700), reported: 600}
	runLayout(t, desktop, sharing)

	desktop.waitForApplies(t, 2, "startup and the pass that learned the minimum")

	if first, second := desktop.widthAsked(0, 2), desktop.widthAsked(1, 2); first != 600 ||
		second != 700 {
		t.Fatalf("asked widths %v then %v for window 2, want 600 then 700", first, second)
	}
}

// TestEngine_Run_DoesNotLearnFromARoundedSize pins that a terminal, which
// lands a few points larger than asked to fit whole cells, gets no minimum.
// With one it could not get narrower again.
func TestEngine_Run_DoesNotLearnFromARoundedSize(t *testing.T) {
	t.Parallel()

	desktop := twoHalves(515)
	engine, _ := runLayout(t, desktop, sharing)

	desktop.waitForApplies(t, 1, "startup")
	time.Sleep(confirmRefusal + 500*time.Millisecond)

	if got := engine.State().MinSizes; len(got) != 0 || desktop.count() != 1 {
		t.Fatalf("learned %v in %d passes, want nothing in 1", got, desktop.count())
	}
}

// TestEngine_Run_AsksForLessAgainAfterAWhile pins the way out of a learned
// minimum. A layout never asks for less than it, so the engine drops an old one
// when a window opens or closes. Any other event keeps it, since the window
// may still need it and would overlap for a moment.
func TestEngine_Run_AsksForLessAgainAfterAWhile(t *testing.T) {
	t.Parallel()

	desktop := twoHalves(600)
	engine, sub := runLayout(t, desktop, sharing)

	desktop.waitForApplies(t, 2, "startup and the pass that learned the minimum")

	desktop.mu.Lock()
	desktop.minWidth = 0
	desktop.mu.Unlock()

	sub <- events.Event{Kind: events.WindowClosed, PID: 10}

	desktop.waitForApplies(t, 3, "a window closed soon after")

	engine.mu.Lock()
	engine.minSizes[2] = learnedMinSize{
		size: action.MinSize{Width: 600},
		at:   time.Now().Add(-learnedMinSizeAge - time.Second),
	}
	engine.mu.Unlock()

	sub <- events.Event{Kind: events.WindowFocus, PID: 10}

	desktop.waitForApplies(t, 4, "a focus change a while after")

	sub <- events.Event{Kind: events.WindowClosed, PID: 10}

	desktop.waitForApplies(t, 5, "a window closed a while after")

	for pass, want := range []float64{500, 600, 600, 600, 500} {
		if got := desktop.widthAsked(pass, 2); got != want {
			t.Errorf("pass %d asked width %v for window 2, want %v", pass, got, want)
		}
	}
}

// barStacker takes 28 points off every stack.
type barStacker struct{}

func (barStacker) Show([]PlacedStack, *action.Animation) {}
func (barStacker) Clear()                                {}
func (barStacker) Reserve(PlacedStack) float64           { return 28 }

// shortDesktop is a desktop whose windows report a smallest height of 200.
type shortDesktop struct{ *clampingDesktop }

func (d *shortDesktop) MinSizes([]uint32) map[uint32]action.MinSize {
	return map[uint32]action.MinSize{1: {Height: 200}, 2: {Height: 200}}
}

// TestEngine_Run_MakesRoomForANewTabBarOverAShortStack pins that a stack the
// layout made as short as its windows go gets the tab bar's room on top. The
// first input cannot have it, since there was no bar.
func TestEngine_Run_MakesRoomForANewTabBarOverAShortStack(t *testing.T) {
	t.Parallel()

	desktop := &shortDesktop{twoHalves(0)}
	engine := New(desktop, nil, nil)
	engine.SetStacks(barStacker{})
	engine.Update(config.TilingConfig{
		Enabled: true, DebounceMS: 10, TimeoutSecs: 5,
		Layout: `jq -c '{x: 0, y: 0, width: 1000, height: .windows[1].minSize.height} as $f | ` +
			`{frames: [{number: 1, frame: $f}, {number: 2, frame: $f}], ` +
			`stacks: [{windows: [1, 2], active: 1}], state: null}'`,
	}, "/bin/sh")

	go engine.Run(t.Context(), make(events.Subscriber, 8))

	desktop.waitForApplies(t, 2, "startup and the pass that makes room for the bar")

	desktop.mu.Lock()
	defer desktop.mu.Unlock()

	for pass, want := range []float64{172, 200} {
		if got := desktop.applies[pass][1].Frame.Height; got != want {
			t.Errorf("pass %d asked height %v for window 2, want %v", pass, got, want)
		}
	}
}
