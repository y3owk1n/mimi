package action_test

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/geometry"
)

// framesAt is a payload that puts each window, by number, at left.
func framesAt(left float64, numbers ...uint32) action.ApplyFramesArgs {
	var args action.ApplyFramesArgs

	for _, number := range numbers {
		args.Frames = append(args.Frames, action.WindowFrame{
			Number: number,
			Frame:  action.Frame{X: left, Width: 400, Height: 300},
		})
	}

	return args
}

// TestExecutor_ApplyFrames_DoesNotWaitForAStalledApplication pins that a
// window of a responding application is in place when the action returns, and
// that the stalled one counts as on its way until it lands.
func TestExecutor_ApplyFrames_DoesNotWaitForAStalledApplication(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		desktop := desktopWithStalledApp(0)
		executor := action.NewExecutor(desktop)
		executor.FinishInBackground()

		wantPrompt(t, func() error { return executor.ApplyFrames(framesAt(50, 10, 20)) })

		if !slices.Equal(desktop.written, []float64{50}) {
			t.Fatalf("frames written = %v, want one", desktop.written)
		}

		if _, landed := executor.WaitForFrames(0); landed {
			t.Error("every window is reported as landed while one application is stalled")
		}

		close(desktop.resume)
		synctest.Wait()

		if _, landed := executor.WaitForFrames(0); !landed || len(desktop.written) != 2 {
			t.Errorf("landed = %v with %d frames written, want both", landed, len(desktop.written))
		}
	})
}

// TestExecutor_ApplyFrames_LatestFrameWinsAfterAStall pins that a stalled
// application gets the latest frame once it answers, and none in between.
func TestExecutor_ApplyFrames_LatestFrameWinsAfterAStall(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		desktop := desktopWithStalledApp(0)
		executor := action.NewExecutor(desktop)
		executor.FinishInBackground()

		for _, x := range []float64{50, 60, 70} {
			wantPrompt(t, func() error { return executor.ApplyFrames(framesAt(x, 20)) })
		}

		close(desktop.resume)
		synctest.Wait()

		if want := []float64{50, 70}; !slices.Equal(desktop.written, want) {
			t.Fatalf("frames written = %v, want %v", desktop.written, want)
		}
	})
}

func TestExecutor_ResizeWindow_DoesNotWaitForAStalledApplication(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		desktop := desktopWithStalledApp(1)
		desktop.screen = geometry.Screen{
			Visible:       geometry.Rect{W: 1000, H: 800},
			PrimaryHeight: 800,
		}

		defer synctest.Wait()
		defer close(desktop.resume)

		executor := action.NewExecutor(desktop)
		executor.FinishInBackground()

		wantPrompt(t, func() error {
			return executor.ResizeWindow(geometry.Request{}, action.WindowArgs{})
		})
	})
}

// TestExecutor_ApplyFrames_ReportsAFailureInTime pins that a frame the
// application refuses still fails the action.
func TestExecutor_ApplyFrames_ReportsAFailureInTime(t *testing.T) {
	t.Parallel()

	desktop := desktopWithApp(0)
	desktop.windows[1].setFrameErr = derrors.New(derrors.CodeAccessibilityFailed, "boom")

	executor := action.NewExecutor(desktop)
	executor.FinishInBackground()

	err := executor.ApplyFrames(framesAt(50, 10, 20))
	if !derrors.IsCode(err, derrors.CodeActionFailed) {
		t.Fatalf("apply_frames error = %v, want a frame not applied", err)
	}
}

// steppingStalledDesktop is a stalledDesktop that can step frames.
type steppingStalledDesktop struct {
	*stalledDesktop
}

func (d *steppingStalledDesktop) StepWindowFrame(id action.WindowID, frame geometry.Rect) error {
	return d.SetWindowFrame(id, frame)
}

func (d *steppingStalledDesktop) FinishSteps(action.StepReport) {}

func (d *steppingStalledDesktop) SetEnhancedUI(int, bool) (bool, bool) { return false, false }

// TestExecutor_WindowActions_QueuedOneKeepsItsWindow pins that an action on
// the window in front that waits for an earlier action still changes that
// window after the user has focused another.
func TestExecutor_WindowActions_QueuedOneKeepsItsWindow(t *testing.T) {
	t.Parallel()

	tests := map[string]func(executor *action.Executor) error{
		"resize": func(executor *action.Executor) error {
			return executor.ResizeWindow(geometry.Request{}, action.WindowArgs{})
		},
		"move to a display": func(executor *action.Executor) error {
			return executor.MoveWindowToDisplay(action.DisplayArg{Direction: 1})
		},
	}

	for name, act := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				desktop := desktopWithStalledApp(1)
				desktop.inFront = false
				desktop.displays = []action.Display{leftDisplay, rightDisplay}
				desktop.screen = geometry.Screen{
					Visible:       geometry.Rect{W: 1000, H: 800},
					PrimaryHeight: 800,
				}
				inFront, other := desktop.windows[1].id, desktop.windows[0].id

				executor := action.NewExecutor(desktop)
				executor.FinishInBackground()

				wantPrompt(t, func() error { return executor.ApplyFrames(framesAt(50, 20)) })
				wantPrompt(t, func() error { return act(executor) })

				desktop.frontmost = other
				close(desktop.resume)
				synctest.Wait()

				if len(desktop.frameWrites) < 2 || slices.Contains(desktop.frameWrites, other) {
					t.Fatalf("windows written = %v, want only %v", desktop.frameWrites, inFront)
				}
			})
		})
	}
}

// TestExecutor_ApplyFrames_AnimatedFrameWinsOverAStalledOne pins that a
// window sent back to where it is on screen ends there, although its stalled
// application has not applied an earlier write.
func TestExecutor_ApplyFrames_AnimatedFrameWinsOverAStalledOne(t *testing.T) {
	t.Parallel()

	home := framesAt(0, 20)
	home.Animation = &action.Animation{DurationMS: 100, Easing: linearEasing}

	tests := map[string]struct {
		late error
		want []float64
	}{
		"the write lands late": {want: []float64{50, 0}},
		"the write fails late": {
			late: derrors.New(derrors.CodeTimeout, "boom"),
			want: []float64{0},
		},
	}

	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				desktop := &steppingStalledDesktop{desktopWithStalledApp(0)}
				desktop.windows[1].frame = geometry.Rect{W: 400, H: 300}
				desktop.late = testCase.late

				executor := action.NewExecutor(desktop)
				executor.FinishInBackground()

				wantPrompt(t, func() error { return executor.ApplyFrames(framesAt(50, 20)) })

				if testCase.late != nil {
					close(desktop.resume)
					synctest.Wait()

					desktop.late = nil
				}

				wantPrompt(t, func() error { return executor.ApplyFrames(home) })

				if testCase.late == nil {
					close(desktop.resume)
				}

				time.Sleep(time.Second)
				synctest.Wait()

				if !slices.Equal(desktop.written, testCase.want) {
					t.Fatalf("frames written = %v, want %v", desktop.written, testCase.want)
				}
			})
		})
	}
}

// TestExecutor_ApplyFrames_FailureIsNeverLost pins that a write that fails
// as the action stops waiting for it is returned or logged.
func TestExecutor_ApplyFrames_FailureIsNeverLost(
	t *testing.T,
) { //nolint:paralleltest // sets the package logger
	core, logs := observer.New(zap.WarnLevel)
	action.SetLogger(zap.New(core).Sugar())

	defer action.SetLogger(nil)

	for range 200 {
		synctest.Test(t, func(t *testing.T) {
			desktop := desktopWithStalledApp(0)
			desktop.late = derrors.New(derrors.CodeAccessibilityFailed, "boom")

			executor := action.NewExecutor(desktop)
			executor.FinishInBackground()

			// The application answers at the moment the action gives up.
			time.AfterFunc(250*time.Millisecond, func() { close(desktop.resume) })

			err := executor.ApplyFrames(framesAt(50, 20))

			synctest.Wait()

			if logged := logs.TakeAll(); err == nil && len(logged) == 0 {
				t.Fatal("the write failed, and the action neither returned nor logged it")
			}
		})
	}
}

// TestExecutor_QueryWindows_MarksUnansweredFrames pins that a listing tells
// which windows may still move to a frame written before it.
func TestExecutor_QueryWindows_MarksUnansweredFrames(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		desktop := desktopWithStalledApp(0)
		executor := action.NewExecutor(desktop)
		executor.FinishInBackground()

		wantPrompt(t, func() error { return executor.ApplyFrames(framesAt(50, 10, 20)) })
		wantUnanswered(t, executor, 20)

		desktop.late = derrors.New(derrors.CodeTimeout, "boom")
		close(desktop.resume)
		synctest.Wait()
		wantUnanswered(t, executor, 20)

		desktop.late = nil

		wantPrompt(t, func() error { return executor.ApplyFrames(framesAt(60, 20)) })
		wantUnanswered(t, executor)
	})
}

// wantUnanswered fails unless, of windows 10 and 20, the ones in want are
// listed as unanswered.
func wantUnanswered(t *testing.T, executor *action.Executor, want ...uint32) {
	t.Helper()

	info, err := executor.QueryWindows()
	if err != nil {
		t.Fatalf("QueryWindows() error = %v, want nil", err)
	}

	var got []uint32

	for _, win := range info.Windows {
		if win.Unanswered && win.Number <= 20 {
			got = append(got, win.Number)
		}
	}

	if !slices.Equal(got, want) {
		t.Fatalf("unanswered windows = %v, want %v", got, want)
	}
}
