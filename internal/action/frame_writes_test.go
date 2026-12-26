package action_test

import (
	"slices"
	"testing"
	"testing/synctest"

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
