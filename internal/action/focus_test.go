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

// TestExecutor_FocusFloating_SwitchesSides pins floating with windows 2 and 4
// tiled, 1, 3, 5 and 6 floating, and 1 to 3 of one app. It goes to the window of
// the other side that was in front last, and with cycle through every floating
// one.
func TestExecutor_FocusFloating_SwitchesSides(t *testing.T) {
	t.Parallel()

	floating, tiled := []uint32{1, 3, 5, 6}, []uint32{2, 4}
	switches := action.FocusWindowArgs{Floating: true}
	cycles := action.FocusWindowArgs{Floating: true, Cycle: true}
	sameApp := action.FocusWindowArgs{Floating: true, SameApp: true}

	cases := []struct {
		name     string
		focused  int
		floating []uint32
		tiled    []uint32
		args     action.FocusWindowArgs
		want     action.WindowID
	}{
		{"from a tiled window", 1, floating, tiled, switches, 5},
		{"from a tiled window, cycling", 1, floating, tiled, cycles, 5},
		{"from a floating window", 4, floating, tiled, switches, 4},
		{"on to the next floating window", 2, floating, tiled, cycles, 5},
		{"past the last floating window", 5, floating, tiled, cycles, 1},
		{"with no window in front", -1, floating, tiled, switches, 5},
		{"the only floating window stays", 0, []uint32{1}, []uint32{2, 3, 4, 5, 6}, cycles, 1},
		{"within the app", 1, floating, tiled, sameApp, 3},
		{"past a window in neither list", 1, []uint32{1, 3, 6}, tiled, switches, 3},
		{"no floating window", 1, nil, []uint32{1, 2, 3, 4, 5, 6}, switches, 0},
		{"no tiled window", 1, []uint32{1, 2, 3, 4, 5, 6}, nil, switches, 0},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			desktop := desktopWithWindows(6, test.focused)
			// Window 5 was in front last among the floating ones, and 4 among
			// the tiled ones.
			for index, order := range []int{5, 3, 4, 2, 1, 6} {
				desktop.windows[index].order = order
				desktop.windows[index].number = uint32(index + 1)

				if index < 3 {
					desktop.windows[index].pid = 100
				}
			}

			err := action.NewExecutor(desktop).FocusFloating(test.args, test.floating, test.tiled)
			if test.want == 0 {
				if err == nil {
					t.Fatal("FocusFloating() error = nil, want one")
				}

				return
			}

			if err != nil {
				t.Fatalf("FocusFloating() error = %v, want nil", err)
			}

			wantFocused(t, desktop, test.want)
		})
	}
}

// TestExecutor_FocusWindow_OnTop pins which words reach a window on top, such as
// a picture in picture video. Window 3 is on top. It is in front of every other
// window with or without the focus.
func TestExecutor_FocusWindow_OnTop(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		focused int
		args    action.FocusWindowArgs
		want    action.WindowID
	}{
		{"next goes to it", 1, action.FocusWindowArgs{}, 3},
		{"a direction goes past it", 1, action.FocusWindowArgs{Direction: "right"}, 4},
		{"a direction starts from it", 2, action.FocusWindowArgs{Direction: "left"}, 2},
		{"recent goes past it", 1, action.FocusWindowArgs{Recent: true}, 1},
		{"recent goes back from it", 2, action.FocusWindowArgs{Recent: true}, 2},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			desktop := rowOfWindows(4, test.focused)
			desktop.windows[2].onTop = true

			for index, order := range []int{2, 1, 0, 3} {
				desktop.windows[index].order = order
			}

			err := action.NewExecutor(desktop).FocusWindow(test.args)
			if err != nil {
				t.Fatalf("FocusWindow() error = %v, want nil", err)
			}

			wantFocused(t, desktop, test.want)
		})
	}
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
