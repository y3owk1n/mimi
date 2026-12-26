package action_test

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/geometry"
)

// steppingDesktop is a fake desktop that can step frames: it records every
// step per window, how the enhanced interface was switched, and how many
// frames it wrote while their application's interface was on. It signals
// each application's report as it lands.
type steppingDesktop struct {
	*fakeDesktop

	mu        sync.Mutex
	steps     map[action.WindowID][]geometry.Rect
	enhanced  []bool
	off       map[int]bool
	writtenOn int
	reports   []action.StepReport
	landed    chan action.StepReport
	// fail picks the steps that fail without being written, as when their
	// application answers too late. It is given each step's number, counted
	// from 1 across every window, and its frame. nil fails none.
	fail    func(step int, frame geometry.Rect) bool
	stepped int
	// writing is how long a write takes, 0 for none.
	writing time.Duration
}

func newSteppingDesktop() *steppingDesktop {
	return steppingOver(desktopWithListedWindows())
}

// steppingOver wraps fake in a desktop that can step frames.
func steppingOver(fake *fakeDesktop) *steppingDesktop {
	return &steppingDesktop{
		fakeDesktop: fake,
		steps:       map[action.WindowID][]geometry.Rect{},
		off:         map[int]bool{},
		landed:      make(chan action.StepReport, 16),
	}
}

func (d *steppingDesktop) SetWindowFrame(windowID action.WindowID, frame geometry.Rect) error {
	time.Sleep(d.writing)

	d.mu.Lock()
	for index := range d.windows {
		if d.windows[index].id == windowID && !d.off[d.windows[index].pid] {
			d.writtenOn++
		}
	}
	d.mu.Unlock()

	return d.fakeDesktop.SetWindowFrame(windowID, frame)
}

func (d *steppingDesktop) StepWindowFrame(windowID action.WindowID, frame geometry.Rect) error {
	d.mu.Lock()
	d.stepped++
	failed := d.fail != nil && d.fail(d.stepped, frame)
	d.steps[windowID] = append(d.steps[windowID], frame)
	d.mu.Unlock()

	if failed {
		return derrors.New(derrors.CodeAccessibilityFailed, "failed to set window position")
	}

	return d.SetWindowFrame(windowID, frame)
}

func (d *steppingDesktop) FinishSteps(report action.StepReport) {
	d.mu.Lock()
	d.reports = append(d.reports, report)
	d.mu.Unlock()

	d.landed <- report
}

func (d *steppingDesktop) SetEnhancedUI(pid int, enabled bool) (bool, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()

	was := !d.off[pid]
	d.enhanced = append(d.enhanced, enabled)
	d.off[pid] = !enabled

	return was, true
}

// enhancedSwitches waits until the interface has been switched count times
// and returns the switches in order, failing the test past the deadline.
// An application's interface is switched back on after its steps report,
// so a read taken as soon as they land can miss the last switch.
func (d *steppingDesktop) enhancedSwitches(t *testing.T, count int) []bool {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)

	for {
		d.mu.Lock()
		switches := append([]bool(nil), d.enhanced...)
		d.mu.Unlock()

		if len(switches) >= count || time.Now().After(deadline) {
			return switches
		}

		time.Sleep(5 * time.Millisecond)
	}
}

// waitLanded waits for count applications to report, failing the test past
// the deadline.
func (d *steppingDesktop) waitLanded(t *testing.T, count int) {
	t.Helper()

	deadline := time.After(2 * time.Second)

	for range count {
		select {
		case <-d.landed:
		case <-deadline:
			t.Fatal("the animation never landed")
		}
	}
}

// waitUnderway waits for the window's first step, failing the test past the
// deadline.
func (d *steppingDesktop) waitUnderway(t *testing.T, id action.WindowID) {
	t.Helper()

	deadline := time.Now().Add(time.Second)
	for len(d.stepsOf(id)) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the window never set off")
		}

		time.Sleep(time.Millisecond)
	}
}

func (d *steppingDesktop) stepsOf(id action.WindowID) []geometry.Rect {
	d.mu.Lock()
	defer d.mu.Unlock()

	return append([]geometry.Rect(nil), d.steps[id]...)
}

func (d *steppingDesktop) frameOf(index int) geometry.Rect {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.windows[index].frame
}

func TestExecutor_ApplyFrames_StepsEveryWindowHomeInTheBackground(t *testing.T) {
	t.Parallel()

	desktop := newSteppingDesktop()
	desktop.windows = append(desktop.windows, fakeWindow{id: 3, pid: 101, number: 4244})
	still := false
	animation := action.Animation{DurationMS: 60, Easing: "ease-out"}
	targets := []action.WindowFrame{
		{Number: 4242, Frame: action.Frame{X: 300, Y: 25, Width: 640, Height: 1055}},
		{Number: 4243, Frame: action.Frame{X: 940, Y: 25, Width: 640, Height: 1055}},
		{Number: 4244, Frame: action.Frame{Width: 100, Height: 100}, Animate: &still},
	}

	started := time.Now()

	err := action.NewExecutor(desktop).
		ExecuteCommand(animatedApplyFramesCommand(&animation, targets...))
	if err != nil {
		t.Fatalf("ExecuteCommand(apply_frames) error = %v, want nil", err)
	}

	if returned := time.Since(started); returned >= 60*time.Millisecond {
		t.Errorf("apply_frames returned after %s, want before the animation ends", returned)
	}

	if desktop.frameOf(2) != rectOf(targets[2].Frame) {
		t.Errorf(
			"the window left out of the animation is at %+v, want placed at once",
			desktop.frameOf(2),
		)
	}

	desktop.waitLanded(t, 2)

	for index, win := range desktop.windows {
		want := rectOf(targets[index].Frame)
		if got := desktop.frameOf(index); got != want {
			t.Errorf("window %d landed at %+v, want %+v", win.number, got, want)
		}
	}

	for _, windowID := range []action.WindowID{1, 2} {
		steps := desktop.stepsOf(windowID)
		if len(steps) < 2 {
			t.Errorf("window %d moved in %d steps, want several", windowID, len(steps))
		}

		finish := desktop.frameOf(int(windowID) - 1)
		for index := 1; index < len(steps); index++ {
			if remaining(steps[index], finish) > remaining(steps[index-1], finish) {
				t.Errorf(
					"window %d stepped backwards from %+v to %+v",
					windowID,
					steps[index-1],
					steps[index],
				)
			}
		}
	}

	if len(desktop.stepsOf(3)) != 0 {
		t.Errorf(
			"the window left out of the animation was stepped %d times",
			len(desktop.stepsOf(3)),
		)
	}

	// Each of the two applications has its interface switched off, then
	// back on. Placing the window that skips the animation switches its
	// application's interface off and on once more.
	switchedOff, switchedOn := 0, 0
	for _, enabled := range desktop.enhancedSwitches(t, 6) {
		if enabled {
			switchedOn++
		} else {
			switchedOff++
		}
	}

	if switchedOff != 3 || switchedOn != 3 {
		t.Errorf(
			"enhanced interface switched off %d and on %d times, want 3 and 3",
			switchedOff,
			switchedOn,
		)
	}

	desktop.mu.Lock()
	writtenOn := desktop.writtenOn
	desktop.mu.Unlock()

	if writtenOn != 0 {
		t.Errorf("%d frames written with the enhanced interface on, want 0", writtenOn)
	}
}

func TestExecutor_WaitForFrames_ReturnsOnceTheWindowsLand(t *testing.T) {
	t.Parallel()

	desktop := newSteppingDesktop()
	executor := action.NewExecutor(desktop)

	if _, landed := executor.WaitForFrames(0); !landed {
		t.Fatal("WaitForFrames reported a window on its way before any animation")
	}

	animation := action.Animation{DurationMS: 60, Easing: linearEasing}
	target := action.WindowFrame{
		Number: 4242,
		Frame:  action.Frame{X: 300, Y: 25, Width: 640, Height: 1055},
	}

	started := time.Now()

	err := executor.ExecuteCommand(animatedApplyFramesCommand(&animation, target))
	if err != nil {
		t.Fatalf("ExecuteCommand(apply_frames) error = %v, want nil", err)
	}

	if _, landed := executor.WaitForFrames(0); landed {
		t.Error("WaitForFrames(0) reported landed as the window set off")
	}

	landedAt, landed := executor.WaitForFrames(2 * time.Second)
	if !landed {
		t.Fatal("WaitForFrames timed out, want the window landed")
	}

	if landedAt.Before(started.Add(60 * time.Millisecond)) {
		t.Errorf("landed %s after the apply, want after the animation", landedAt.Sub(started))
	}

	if got := desktop.frameOf(0); got != rectOf(target.Frame) {
		t.Errorf("window landed at %+v, want %+v", got, rectOf(target.Frame))
	}
}

func TestExecutor_ApplyFrames_SendsAWindowWhoseStepFailedOnToItsFinish(t *testing.T) {
	t.Parallel()

	target := action.WindowFrame{
		Number: 4242,
		Frame:  action.Frame{X: 300, Y: 25, Width: 640, Height: 1055},
	}
	finish := rectOf(target.Frame)

	for _, testCase := range []struct {
		name string
		fail func(step int, frame geometry.Rect) bool
	}{
		{
			name: "a step on the way",
			fail: func(step int, _ geometry.Rect) bool { return step == 2 },
		},
		{
			name: "the first write of the finish",
			fail: func() func(int, geometry.Rect) bool {
				failed := false

				return func(_ int, frame geometry.Rect) bool {
					if frame != finish || failed {
						return false
					}

					failed = true

					return true
				}
			}(),
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			desktop := newSteppingDesktop()
			desktop.fail = testCase.fail
			animation := action.Animation{DurationMS: 60, Easing: linearEasing}

			err := action.NewExecutor(desktop).
				ExecuteCommand(animatedApplyFramesCommand(&animation, target))
			if err != nil {
				t.Fatalf("ExecuteCommand(apply_frames) error = %v, want nil", err)
			}

			desktop.waitLanded(t, 1)

			if got := desktop.frameOf(0); got != finish {
				t.Errorf("window landed at %+v after a failed step, want %+v", got, finish)
			}

			desktop.mu.Lock()
			failed := desktop.reports[0].Failed
			desktop.mu.Unlock()

			if failed != 0 {
				t.Errorf(
					"report counted %d failed windows, want 0 once the finish was written",
					failed,
				)
			}
		})
	}
}

func TestExecutor_ApplyFrames_SendsAWindowOnItsWayOnToItsNewFrame(t *testing.T) {
	t.Parallel()

	desktop := newSteppingDesktop()
	animation := action.Animation{DurationMS: 400, Easing: "linear"}
	executor := action.NewExecutor(desktop)

	first := action.WindowFrame{
		Number: 4242,
		Frame:  action.Frame{X: 500, Y: 25, Width: 960, Height: 1055},
	}
	second := action.WindowFrame{
		Number: 4242,
		Frame:  action.Frame{X: 100, Y: 25, Width: 960, Height: 1055},
	}

	err := executor.ExecuteCommand(animatedApplyFramesCommand(&animation, first))
	if err != nil {
		t.Fatalf("first apply_frames error = %v", err)
	}

	// Send the second frame once the window has passed its x, so the window
	// has to turn back. A fixed sleep let a slow runner send it before the
	// first step, and the window then never turned.
	deadline := time.Now().Add(time.Second)
	for !slices.ContainsFunc(desktop.stepsOf(1), func(step geometry.Rect) bool {
		return step.X > second.Frame.X
	}) {
		if time.Now().After(deadline) {
			t.Fatal("the window never set off towards the first frame")
		}

		time.Sleep(time.Millisecond)
	}

	err = executor.ExecuteCommand(animatedApplyFramesCommand(&animation, second))
	if err != nil {
		t.Fatalf("second apply_frames error = %v", err)
	}

	// One application, one run: the second frame joined the first's worker.
	desktop.waitLanded(t, 1)

	if got := desktop.frameOf(0); got != rectOf(second.Frame) {
		t.Errorf("window landed at %+v, want the later frame %+v", got, rectOf(second.Frame))
	}

	steps := desktop.stepsOf(1)
	if len(steps) < 3 {
		t.Fatalf("window moved in %d steps, want several", len(steps))
	}

	// It set off towards the first frame, then turned back without ever
	// reaching it.
	turned := false
	for index := 1; index < len(steps); index++ {
		if steps[index].X < steps[index-1].X {
			turned = true
		}

		if steps[index].X >= 500 {
			t.Errorf("window reached the first frame at %+v before turning", steps[index])
		}
	}

	if !turned {
		t.Error("window never turned towards the later frame")
	}

	select {
	case <-desktop.landed:
		t.Error("the later frame ran as a second animation, want it to join the first")
	case <-time.After(150 * time.Millisecond):
	}
}

// A stalled application can take seconds to answer a step. The next apply sends
// its window on without waiting for that answer, and the window still ends at
// the later frame.
func TestExecutor_ApplyFrames_DoesNotWaitForAStalledStep(t *testing.T) {
	t.Parallel()

	const stall = 500 * time.Millisecond

	desktop := newSteppingDesktop()
	desktop.writing = stall
	animation := action.Animation{DurationMS: 50, Easing: linearEasing}
	executor := action.NewExecutor(desktop)

	first := action.WindowFrame{
		Number: 4242,
		Frame:  action.Frame{X: 500, Y: 25, Width: 960, Height: 1055},
	}
	second := action.WindowFrame{
		Number: 4242,
		Frame:  action.Frame{X: 100, Y: 25, Width: 960, Height: 1055},
	}

	err := executor.ExecuteCommand(animatedApplyFramesCommand(&animation, first))
	if err != nil {
		t.Fatalf("first apply_frames error = %v", err)
	}

	desktop.waitUnderway(t, 1)

	began := time.Now()

	err = executor.ExecuteCommand(animatedApplyFramesCommand(&animation, second))
	if err != nil {
		t.Fatalf("second apply_frames error = %v", err)
	}

	if took := time.Since(began); took > stall/2 {
		t.Errorf("second apply_frames took %s while a step was stalled for %s", took, stall)
	}

	desktop.waitLanded(t, 1)

	if got := desktop.frameOf(0); got != rectOf(second.Frame) {
		t.Errorf("window landed at %+v, want the later frame %+v", got, rectOf(second.Frame))
	}
}

// While one window's step is stalled, a later apply can send another window of
// the same application back to where it is. The stalled worker must not write
// the movement that apply ended.
func TestExecutor_ApplyFrames_DropsAMovementEndedDuringAStalledStep(t *testing.T) {
	t.Parallel()

	desktop := newSteppingDesktop()
	desktop.writing = 200 * time.Millisecond
	desktop.windows[1].pid = desktop.windows[0].pid

	animation := action.Animation{DurationMS: 50, Easing: linearEasing}
	executor := action.NewExecutor(desktop)

	away := make([]action.WindowFrame, 0, len(desktop.windows))
	home := make([]action.WindowFrame, 0, len(desktop.windows))

	for _, window := range desktop.windows {
		frame := action.Frame{
			X:      window.frame.X,
			Y:      window.frame.Y,
			Width:  window.frame.W,
			Height: window.frame.H,
		}
		home = append(home, action.WindowFrame{Number: window.number, Frame: frame})

		frame.X += 300
		away = append(away, action.WindowFrame{Number: window.number, Frame: frame})
	}

	err := executor.ExecuteCommand(animatedApplyFramesCommand(&animation, away...))
	if err != nil {
		t.Fatalf("first apply_frames error = %v", err)
	}

	// Either window can be written first.
	deadline := time.Now().Add(time.Second)
	for len(desktop.stepsOf(desktop.windows[0].id))+
		len(desktop.stepsOf(desktop.windows[1].id)) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no window set off")
		}

		time.Sleep(time.Millisecond)
	}

	err = executor.ExecuteCommand(animatedApplyFramesCommand(&animation, home...))
	if err != nil {
		t.Fatalf("second apply_frames error = %v", err)
	}

	desktop.waitLanded(t, 1)

	for index, entry := range home {
		if got := desktop.frameOf(index); got != rectOf(entry.Frame) {
			t.Errorf("window %d landed at %+v, want %+v", entry.Number, got, rectOf(entry.Frame))
		}
	}
}

// A frame placed at once ends the animation the window was on, which would
// otherwise carry it back to the earlier frame. The write is slower than a
// step, so the animation's end falls inside it, and the enhanced interface has
// to stay off until the write is done.
func TestExecutor_ApplyFrames_KeepsAWindowPlacedAtOnceWhileOnItsWay(t *testing.T) {
	t.Parallel()

	animation := &action.Animation{DurationMS: action.MaxAnimationMS, Easing: linearEasing}
	first := action.WindowFrame{
		Number: 4242,
		Frame:  action.Frame{X: 500, Y: 25, Width: 960, Height: 1055},
	}
	second := action.WindowFrame{
		Number: 4242,
		Frame:  action.Frame{X: 100, Y: 25, Width: 960, Height: 1055},
	}
	excluded := second
	excluded.Animate = new(bool)

	tests := []struct {
		name      string
		frame     action.WindowFrame
		animation *action.Animation
	}{
		{name: "left out of the animation", frame: excluded, animation: animation},
		{name: "no animation", frame: second},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			desktop := newSteppingDesktop()
			desktop.writing = 50 * time.Millisecond
			executor := action.NewExecutor(desktop)

			err := executor.ExecuteCommand(animatedApplyFramesCommand(animation, first))
			if err != nil {
				t.Fatalf("first apply_frames error = %v", err)
			}

			desktop.waitUnderway(t, 1)

			err = executor.ExecuteCommand(
				animatedApplyFramesCommand(testCase.animation, testCase.frame),
			)
			if err != nil {
				t.Fatalf("second apply_frames error = %v", err)
			}

			desktop.waitLanded(t, 1)

			if got := desktop.frameOf(0); got != rectOf(second.Frame) {
				t.Errorf("window ended at %+v, want %+v", got, rectOf(second.Frame))
			}

			desktop.mu.Lock()
			defer desktop.mu.Unlock()

			if desktop.writtenOn != 0 {
				t.Errorf("%d frames were written with the enhanced interface on", desktop.writtenOn)
			}
		})
	}
}

func TestExecutor_ApplyFrames_WritesWithTheEnhancedInterfaceOffWithoutAnAnimation(t *testing.T) {
	t.Parallel()

	desktop := newSteppingDesktop()
	targets := []action.WindowFrame{
		{Number: 4242, Frame: action.Frame{X: 10, Y: 10, Width: 945, Height: 1060}},
		{Number: 4243, Frame: action.Frame{X: 965, Y: 10, Width: 945, Height: 1060}},
	}

	err := action.NewExecutor(desktop).ExecuteCommand(applyFramesCommandFor(t, targets...))
	if err != nil {
		t.Fatalf("ExecuteCommand(apply_frames) error = %v, want nil", err)
	}

	for index, target := range targets {
		if got, want := desktop.frameOf(index), rectOf(target.Frame); got != want {
			t.Errorf("window %d landed at %+v, want %+v", target.Number, got, want)
		}
	}

	desktop.mu.Lock()
	writtenOn := desktop.writtenOn
	desktop.mu.Unlock()

	if writtenOn != 0 {
		t.Errorf("%d frames written with the enhanced interface on, want 0", writtenOn)
	}

	// Each of the two applications has its interface switched off, then
	// back on.
	switchedOff, switchedOn := 0, 0
	for _, enabled := range desktop.enhancedSwitches(t, 4) {
		if enabled {
			switchedOn++
		} else {
			switchedOff++
		}
	}

	if switchedOff != 2 || switchedOn != 2 {
		t.Errorf(
			"enhanced interface switched off %d and on %d times, want 2 and 2",
			switchedOff,
			switchedOn,
		)
	}
}

// windowActionCase is an action that writes the frontmost window's frame, and
// a desktop to run it on.
type windowActionCase struct {
	name    string
	desktop func() *fakeDesktop
	command func(t *testing.T) action.Command
}

func windowActionCases() []windowActionCase {
	return []windowActionCase{
		{
			name:    "resize_window",
			desktop: desktopWithOneWindow,
			command: func(t *testing.T) action.Command {
				t.Helper()

				return resizeCommandFor(t, action.ResizeWindowArgs{Width: 400, WidthSet: true})
			},
		},
		{
			// The first write lands short, so the move writes twice.
			name: "move_window_to_display",
			desktop: func() *fakeDesktop {
				desktop := desktopWithDisplays()
				desktop.windows[0].clampsFirstWrite = true

				return desktop
			},
			command: func(t *testing.T) action.Command {
				t.Helper()

				return displayCommandFor(t, nextKeyword)
			},
		},
	}
}

// A window action ends the animation its window was on, which would otherwise
// carry the window back to the animation's frame. Another window of the same
// application still reaches its own frame.
func TestExecutor_WindowActions_KeepAWindowPlacedWhileOnItsWay(t *testing.T) {
	t.Parallel()

	for _, testCase := range windowActionCases() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			fake := testCase.desktop()
			fake.windows[0].number = 4242
			other := fake.windows[0]
			other.id = 2
			other.number = 4243
			fake.windows = append(fake.windows, other)
			desktop := steppingOver(fake)
			desktop.writing = 5 * time.Millisecond
			executor := action.NewExecutor(desktop)
			finish := action.Frame{X: 500, Y: 100, Width: 700, Height: 600}

			err := executor.ExecuteCommand(animatedApplyFramesCommand(
				&action.Animation{DurationMS: 300, Easing: linearEasing},
				action.WindowFrame{Number: 4242, Frame: finish},
				action.WindowFrame{Number: 4243, Frame: finish},
			))
			if err != nil {
				t.Fatalf("ExecuteCommand(apply_frames) error = %v", err)
			}

			desktop.waitUnderway(t, fake.windows[0].id)

			err = executor.ExecuteCommand(testCase.command(t))
			if err != nil {
				t.Fatalf("ExecuteCommand(%s) error = %v", testCase.name, err)
			}

			placed := desktop.frameOf(0)

			desktop.waitLanded(t, 1)

			if got := desktop.frameOf(0); got != placed {
				t.Errorf("window ended at %+v, want it left at %+v", got, placed)
			}

			if got := desktop.frameOf(1); got != rectOf(finish) {
				t.Errorf("the other window ended at %+v, want %+v", got, rectOf(finish))
			}

			desktop.mu.Lock()
			defer desktop.mu.Unlock()

			if desktop.writtenOn != 0 {
				t.Errorf("%d frames were written with the enhanced interface on", desktop.writtenOn)
			}
		})
	}
}

func TestExecutor_WindowActions_WriteWithTheEnhancedInterfaceOff(t *testing.T) {
	t.Parallel()

	for _, testCase := range windowActionCases() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			desktop := steppingOver(testCase.desktop())

			err := action.NewExecutor(desktop).ExecuteCommand(testCase.command(t))
			if err != nil {
				t.Fatalf("ExecuteCommand(%s) error = %v, want nil", testCase.name, err)
			}

			desktop.mu.Lock()
			writtenOn := desktop.writtenOn
			switches := append([]bool(nil), desktop.enhanced...)
			desktop.mu.Unlock()

			if writtenOn != 0 {
				t.Errorf("%d frames written with the enhanced interface on, want 0", writtenOn)
			}

			if !slices.Equal(switches, []bool{false, true}) {
				t.Errorf("enhanced interface switched %v, want off then back on", switches)
			}
		})
	}
}

func TestExecutor_ApplyFrames_LeavesAWindowAlreadyHomeAlone(t *testing.T) {
	t.Parallel()

	desktop := newSteppingDesktop()
	animation := action.Animation{DurationMS: 60, Easing: linearEasing}

	err := action.NewExecutor(desktop).ExecuteCommand(animatedApplyFramesCommand(
		&animation,
		action.WindowFrame{
			Number: 4242,
			Frame:  action.Frame{X: 0, Y: 25, Width: 960, Height: 1055},
		},
	))
	if err != nil {
		t.Fatalf("ExecuteCommand(apply_frames) error = %v, want nil", err)
	}

	select {
	case <-desktop.landed:
		t.Error("a window already at its frame ran an animation")
	case <-time.After(150 * time.Millisecond):
	}

	if steps := desktop.stepsOf(1); len(steps) != 0 {
		t.Errorf("a window already at its frame was stepped %d times", len(steps))
	}

	if switches := desktop.enhancedSwitches(t, 0); len(switches) != 0 {
		t.Errorf("enhanced interface switched %d times, want untouched", len(switches))
	}
}

func TestExecutor_ApplyFrames_ReportsTheWindowThatRefused(t *testing.T) {
	t.Parallel()

	desktop := newSteppingDesktop()
	desktop.windows[1].setFrameErr = derrors.New(derrors.CodeAccessibilityFailed, "refused")
	desktop.windows[1].frameErr = derrors.New(derrors.CodeAccessibilityFailed, "gone")
	animation := action.Animation{DurationMS: 20, Easing: "linear"}

	err := action.NewExecutor(desktop).ExecuteCommand(animatedApplyFramesCommand(
		&animation,
		action.WindowFrame{
			Number: 4242,
			Frame:  action.Frame{X: 10, Y: 25, Width: 960, Height: 1055},
		},
		action.WindowFrame{
			Number: 4243,
			Frame:  action.Frame{X: 970, Y: 25, Width: 960, Height: 1055},
		},
		action.WindowFrame{Number: 9999, Frame: action.Frame{Width: 100, Height: 100}},
	))
	if !derrors.IsCode(err, derrors.CodeActionFailed) {
		t.Fatalf("ExecuteCommand(apply_frames) error = %v, want CodeActionFailed", err)
	}

	desktop.waitLanded(t, 1)

	if got := desktop.frameOf(0); got.X != 10 {
		t.Errorf("the window that answered landed at %+v, want x 10", got)
	}
}

// remaining is how far a frame still has to go to finish, along every edge.
func remaining(frame, finish geometry.Rect) float64 {
	abs := func(value float64) float64 {
		if value < 0 {
			return -value
		}

		return value
	}

	return abs(
		finish.X-frame.X,
	) + abs(
		finish.Y-frame.Y,
	) + abs(
		finish.W-frame.W,
	) + abs(
		finish.H-frame.H,
	)
}

func rectOf(frame action.Frame) geometry.Rect {
	return geometry.Rect{X: frame.X, Y: frame.Y, W: frame.Width, H: frame.Height}
}
