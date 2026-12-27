package action_test

import (
	"testing"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/geometry"
)

// rowOfWindows lays count windows out left to right, 100 points wide and 100
// apart, so that "the window to the right" is unambiguous.
func rowOfWindows(count, focused int) *fakeDesktop {
	desktop := desktopWithWindows(count, focused)
	for index := range desktop.windows {
		desktop.windows[index].frame = geometry.Rect{
			X: float64(index * 100), Y: 0, W: 100, H: 100,
		}
	}

	return desktop
}

func TestExecutor_FocusWindow_ForwardCyclingWrapsToFirst(t *testing.T) {
	t.Parallel()

	desktop := desktopWithWindows(3, 2)

	err := action.NewExecutor(desktop).FocusWindow(action.FocusWindowArgs{})
	if err != nil {
		t.Fatalf("FocusWindow() error = %v, want nil", err)
	}

	wantFocused(t, desktop, 1)
}

// TestExecutor_FocusWindow_RecentGoesBack pins that recent focuses the window
// that was in front before the focused one, wherever it is in the cycle.
func TestExecutor_FocusWindow_RecentGoesBack(t *testing.T) {
	t.Parallel()

	desktop := desktopWithWindows(4, 1)
	for index, order := range []int{3, 0, 2, 1} {
		desktop.windows[index].order = order
	}

	err := action.NewExecutor(desktop).FocusWindow(action.FocusWindowArgs{Recent: true})
	if err != nil {
		t.Fatalf("FocusWindow(recent) error = %v, want nil", err)
	}

	wantFocused(t, desktop, 4)
}

func TestExecutor_FocusWindow_BackwardCyclingWrapsToLast(t *testing.T) {
	t.Parallel()

	desktop := desktopWithWindows(3, 0)

	err := action.NewExecutor(desktop).FocusWindow(action.FocusWindowArgs{Backward: true})
	if err != nil {
		t.Fatalf("FocusWindow() error = %v, want nil", err)
	}

	wantFocused(t, desktop, 3)
}

// TestExecutor_FocusWindow_DoesNotRefreshWorkspaceTitle guards the scope of
// mimi#98's fix: focusing a window never moves it between spaces, so it must
// not touch the systray's workspace title the way space and
// move_window_to_space do.
func TestExecutor_FocusWindow_DoesNotRefreshWorkspaceTitle(t *testing.T) {
	t.Parallel()

	desktop := desktopWithWindows(3, 2)

	err := action.NewExecutor(desktop).FocusWindow(action.FocusWindowArgs{})
	if err != nil {
		t.Fatalf("FocusWindow() error = %v, want nil", err)
	}

	wantRefreshCalls(t, desktop, 0)
}

func TestExecutor_FocusWindow_UnfocusedDesktopFallsBackToFirstWindow(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		backward bool
	}{
		{name: "forward", backward: false},
		{name: "backward", backward: true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			desktop := desktopWithWindows(3, -1)

			err := action.NewExecutor(desktop).
				FocusWindow(action.FocusWindowArgs{Backward: testCase.backward})
			if err != nil {
				t.Fatalf("FocusWindow() error = %v, want nil", err)
			}

			wantFocused(t, desktop, 1)
		})
	}
}

func TestExecutor_FocusWindow_DirectionalSkipsAWindowWhoseFrameCannotBeRead(t *testing.T) {
	t.Parallel()

	desktop := rowOfWindows(3, 0)
	desktop.windows[1].frameErr = derrors.New(
		derrors.CodeAccessibilityFailed,
		"failed to get window frame",
	)

	err := action.NewExecutor(desktop).
		FocusWindow(action.FocusWindowArgs{Direction: directionRight})
	if err != nil {
		t.Fatalf("FocusWindow() error = %v, want nil", err)
	}

	wantFocused(t, desktop, 3)
}

func TestExecutor_FocusWindow_DirectionalErrorsWhenNothingLiesThatWay(t *testing.T) {
	t.Parallel()

	desktop := rowOfWindows(3, 0)

	err := action.NewExecutor(desktop).FocusWindow(action.FocusWindowArgs{Direction: directionLeft})
	if err == nil {
		t.Fatal("FocusWindow() error = nil, want an error")
	}

	if !derrors.IsCode(err, derrors.CodeActionFailed) {
		t.Fatalf("FocusWindow() error = %v, want an action failure", err)
	}

	wantFocused(t, desktop, 1)
}

func TestExecutor_FocusWindow_ErrorsWhenTheActiveSpaceHasNoFocusableWindows(t *testing.T) {
	t.Parallel()

	desktop := desktopWithWindows(0, -1)

	err := action.NewExecutor(desktop).FocusWindow(action.FocusWindowArgs{})
	if err == nil {
		t.Fatal("FocusWindow() error = nil, want an error")
	}

	if !derrors.IsCode(err, derrors.CodeActionFailed) {
		t.Fatalf("FocusWindow() error = %v, want an action failure", err)
	}
}
