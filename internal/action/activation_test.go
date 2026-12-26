package action_test

import (
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/geometry"
)

// promptly is the longest an action may take when an application is not
// responding.
const promptly = 300 * time.Millisecond

// stalledDesktop is a fake desktop on which one application does not answer
// until resume is closed. Its answer after that is late.
type stalledDesktop struct {
	*fakeDesktop

	pid int
	// inFront is whether that application has the window in front.
	inFront bool
	resume  chan struct{}
	late    error

	callsMu sync.Mutex
	// activated is every window an application was asked to focus, in order.
	activated []action.WindowID
	// written is the x of every frame an application applied, in order.
	written []float64
	// unanswered is whether the stalled application did not answer the last
	// frame write in time.
	unanswered bool
}

func (d *stalledDesktop) FrameUnanswered(windowID action.WindowID) bool {
	index, err := d.indexOf(windowID)
	if err != nil || d.windows[index].pid != d.pid {
		return false
	}

	d.callsMu.Lock()
	defer d.callsMu.Unlock()

	return d.unanswered
}

func (d *stalledDesktop) ActivateWindow(windowID action.WindowID) error {
	d.callsMu.Lock()
	d.activated = append(d.activated, windowID)
	d.callsMu.Unlock()

	index, err := d.indexOf(windowID)
	if err != nil {
		return err
	}

	if d.windows[index].pid == d.pid {
		return d.waitFor(d.pid)
	}

	return d.fakeDesktop.ActivateWindow(windowID)
}

func (d *stalledDesktop) SetWindowFrame(windowID action.WindowID, frame geometry.Rect) error {
	d.mu.Lock()
	index, err := d.indexOf(windowID)
	stalled := err == nil && d.windows[index].pid == d.pid
	d.mu.Unlock()

	if stalled {
		err = d.waitFor(d.pid)
	}

	d.callsMu.Lock()
	defer d.callsMu.Unlock()

	if stalled {
		d.unanswered = derrors.IsCode(err, derrors.CodeTimeout)
	}

	if err != nil {
		return err
	}

	d.written = append(d.written, frame.X)

	return d.fakeDesktop.SetWindowFrame(windowID, frame)
}

func (d *stalledDesktop) RaiseWindow(pid int, number uint32) error {
	if pid == d.pid {
		return d.waitFor(pid)
	}

	return d.fakeDesktop.RaiseWindow(pid, number)
}

func (d *stalledDesktop) FrontmostWindow() (action.Window, error) {
	if d.inFront {
		<-d.resume
	}

	return d.fakeDesktop.FrontmostWindow()
}

func (d *stalledDesktop) waitFor(pid int) error {
	if pid != d.pid {
		return nil
	}

	<-d.resume

	return d.late
}

// desktopWithStalledApp has window 1 of a responding application in front,
// and windows 2 to 4 of one that is not responding. Both have a window on
// space 1.
func desktopWithStalledApp(focused int) *stalledDesktop {
	return &stalledDesktop{
		fakeDesktop: desktopWithApp(focused),
		pid:         appPID,
		inFront:     focused != 0,
		resume:      make(chan struct{}),
	}
}

// wantPrompt fails unless run succeeds without waiting for the
// application that is not responding.
func wantPrompt(t *testing.T, run func() error) {
	t.Helper()

	started := time.Now()

	err := run()
	if err != nil {
		t.Fatalf("action error = %v, want nil", err)
	}

	if took := time.Since(started); took > promptly {
		t.Fatalf("action took %v, want at most %v", took, promptly)
	}
}

func TestExecutor_Focus_DoesNotWaitForAStalledApplication(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		focused int
		focus   func(executor *action.Executor) error
	}{
		"focus_window on it": {
			focus: func(executor *action.Executor) error { return executor.FocusWindowNumber(20) },
		},
		"focus_app on it": {
			focus: func(executor *action.Executor) error { return executor.FocusApp(appQuery) },
		},
		"focus_app away from it": {
			focused: 1,
			focus:   func(executor *action.Executor) error { return executor.FocusApp("Notes") },
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				desktop := desktopWithStalledApp(test.focused)
				desktop.apps["Notes"] = otherPID
				desktop.appWindows[otherPID] = []action.AppWindow{
					appWindowFor(desktop.fakeDesktop, otherWindow, 1),
				}

				defer synctest.Wait()
				defer close(desktop.resume)

				executor := action.NewExecutor(desktop)
				executor.FinishInBackground()

				wantPrompt(t, func() error { return test.focus(executor) })
			})
		})
	}
}

// TestExecutor_Focus_NewerFocusReplacesAWaitingOne pins that a focus still
// waiting its turn does not take focus back from a window focused after it.
func TestExecutor_Focus_NewerFocusReplacesAWaitingOne(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		desktop := desktopWithStalledApp(0)
		executor := action.NewExecutor(desktop)
		executor.FinishInBackground()

		for _, number := range []uint32{20, 30, 10} {
			wantPrompt(t, func() error { return executor.FocusWindowNumber(number) })
		}

		close(desktop.resume)
		synctest.Wait()

		want := []action.WindowID{appWindowOnSpaceTwo, otherWindow}
		if !slices.Equal(desktop.activated, want) {
			t.Fatalf("activated = %v, want %v", desktop.activated, want)
		}

		wantFocused(t, desktop.fakeDesktop, otherWindow)
	})
}

// TestExecutor_Focus_AnotherActionDropsAWaitingFocus pins that a focus still
// waiting its turn is dropped by an action that moves focus without focusing a
// window itself.
func TestExecutor_Focus_AnotherActionDropsAWaitingFocus(t *testing.T) {
	t.Parallel()

	tests := map[string]func(executor *action.Executor) error{
		"focus_app reopens an application": func(executor *action.Executor) error {
			return executor.FocusApp("Notes")
		},
		"space switches to a space": func(executor *action.Executor) error {
			return executor.FocusSpace(2)
		},
	}

	for name, act := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				desktop := desktopWithStalledApp(0)
				desktop.apps["Notes"] = otherPID

				executor := action.NewExecutor(desktop)
				executor.FinishInBackground()

				for _, number := range []uint32{20, 30} {
					wantPrompt(t, func() error { return executor.FocusWindowNumber(number) })
				}

				err := act(executor)
				if err != nil {
					t.Fatalf("action error = %v, want nil", err)
				}

				close(desktop.resume)
				synctest.Wait()

				want := []action.WindowID{appWindowOnSpaceTwo}
				if !slices.Equal(desktop.activated, want) {
					t.Fatalf("activated = %v, want %v", desktop.activated, want)
				}
			})
		})
	}
}

// TestExecutor_Focus_WaitsWithoutABackground pins that a command run without
// the daemon waits, since its process ends when the action returns.
func TestExecutor_Focus_WaitsWithoutABackground(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		desktop := desktopWithStalledApp(0)
		desktop.late = derrors.New(derrors.CodeAccessibilityFailed, "boom")

		time.AfterFunc(5*time.Second, func() { close(desktop.resume) })

		err := action.NewExecutor(desktop).FocusWindowNumber(20)
		if !derrors.IsCode(err, derrors.CodeAccessibilityFailed) {
			t.Fatalf("focus error = %v, want the application's failure", err)
		}
	})
}

// TestExecutor_Focus_ReportsAFailureInTime pins that a focus the application
// refuses still fails the action.
func TestExecutor_Focus_ReportsAFailureInTime(t *testing.T) {
	t.Parallel()

	desktop := desktopWithApp(0)
	desktop.windows[1].activateErr = derrors.New(derrors.CodeAccessibilityFailed, "boom")

	executor := action.NewExecutor(desktop)
	executor.FinishInBackground()

	err := executor.FocusWindowNumber(20)
	if !derrors.IsCode(err, derrors.CodeAccessibilityFailed) {
		t.Fatalf("focus error = %v, want the application's failure", err)
	}
}
