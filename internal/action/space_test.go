package action_test

import (
	"strings"
	"testing"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// spaceCount is how many Mission Control spaces the space tests run against;
// three is the smallest number with a middle to step through.
const spaceCount = 3

// desktopWithSpaces builds a desktop of three spaces sitting on the active one,
// with a single window on space 1 for move_window_to_space to carry.
func desktopWithSpaces(active int) *fakeDesktop {
	desktop := desktopWithWindows(1, 0)
	desktop.spaceCount = spaceCount
	desktop.activeSpace = active
	desktop.windowSpace = 1

	return desktop
}

func TestExecutor_Space_NextAndPrevWrapAround(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		active int
		arg    string
		want   int
	}{
		{name: "next from the last space wraps to the first", active: 3, arg: nextKeyword, want: 1},
		{name: "prev from the first space wraps to the last", active: 1, arg: prevKeyword, want: 3},
		{name: "next in the middle steps forward", active: 1, arg: nextKeyword, want: 2},
		{name: "prev in the middle steps back", active: 3, arg: prevKeyword, want: 2},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			desktop := desktopWithSpaces(testCase.active)

			err := action.NewExecutor(desktop).ExecuteCommand(
				spaceCommandFor(t, action.NameSpace, testCase.arg),
			)
			if err != nil {
				t.Fatalf("ExecuteCommand(space %q) error = %v, want nil", testCase.arg, err)
			}

			if desktop.activeSpace != testCase.want {
				t.Fatalf("active space = %d, want %d", desktop.activeSpace, testCase.want)
			}
		})
	}
}

func TestExecutor_Space_OutOfRangeNumberIsInvalidInput(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		action action.Name
	}{
		{name: string(action.NameSpace), action: action.NameSpace},
		{name: string(action.NameMoveWindowToSpace), action: action.NameMoveWindowToSpace},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			desktop := desktopWithSpaces(2)

			err := action.NewExecutor(desktop).ExecuteCommand(
				spaceCommandFor(t, testCase.action, "9"),
			)
			if err == nil {
				t.Fatal("ExecuteCommand() error = nil, want an error")
			}

			if !derrors.IsCode(err, derrors.CodeInvalidInput) {
				t.Fatalf("ExecuteCommand() error = %v, want invalid input", err)
			}

			if desktop.activeSpace != 2 {
				t.Fatalf("active space = %d, want it left on 2", desktop.activeSpace)
			}

			if desktop.windowSpace != 1 {
				t.Fatalf("window space = %d, want it left on 1", desktop.windowSpace)
			}
		})
	}
}

func TestExecutor_Space_MissionControlRefusesBothActions(t *testing.T) {
	t.Parallel()

	t.Run("space", func(t *testing.T) {
		t.Parallel()

		desktop := desktopWithSpaces(2)
		desktop.missionControlActive = true

		err := action.NewExecutor(desktop).FocusSpace(3)
		if err == nil {
			t.Fatal("FocusSpace() error = nil, want an error")
		}

		if !derrors.IsCode(err, derrors.CodeActionFailed) {
			t.Fatalf("FocusSpace() error = %v, want an action failure", err)
		}

		if desktop.activeSpace != 2 {
			t.Fatalf("active space = %d, want it left on 2", desktop.activeSpace)
		}
	})

	t.Run("move_window_to_space", func(t *testing.T) {
		t.Parallel()

		desktop := desktopWithSpaces(2)
		desktop.missionControlActive = true

		err := action.NewExecutor(desktop).MoveWindowToSpace(3, false)
		if err == nil {
			t.Fatal("MoveWindowToSpace() error = nil, want an error")
		}

		if !derrors.IsCode(err, derrors.CodeActionFailed) {
			t.Fatalf("MoveWindowToSpace() error = %v, want an action failure", err)
		}

		if desktop.windowSpace != 1 {
			t.Fatalf("window space = %d, want it left on 1", desktop.windowSpace)
		}
	})
}

func TestExecutor_MoveWindowToSpace_MovesTheWindow(t *testing.T) {
	t.Parallel()

	desktop := desktopWithSpaces(1)

	err := action.NewExecutor(desktop).MoveWindowToSpace(3, false)
	if err != nil {
		t.Fatalf("MoveWindowToSpace() error = %v, want nil", err)
	}

	if desktop.windowSpace != 3 {
		t.Fatalf("window space = %d, want 3", desktop.windowSpace)
	}
}

// TestExecutor_Space_RefreshesWorkspaceTitleOnSuccess pins the fix for
// mimi#98: a successful space switch or window move refreshes the systray's
// workspace title through the same Desktop seam regardless of which path
// (daemon or direct execution) drove the desktop.
func TestExecutor_Space_RefreshesWorkspaceTitleOnSuccess(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		action action.Name
	}{
		{name: string(action.NameSpace), action: action.NameSpace},
		{name: string(action.NameMoveWindowToSpace), action: action.NameMoveWindowToSpace},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			desktop := desktopWithSpaces(1)

			err := action.NewExecutor(desktop).ExecuteCommand(
				spaceCommandFor(t, testCase.action, "2"),
			)
			if err != nil {
				t.Fatalf("ExecuteCommand(%s) error = %v, want nil", testCase.name, err)
			}

			wantRefreshCalls(t, desktop, 1)
		})
	}
}

// TestExecutor_Space_DoesNotRefreshWorkspaceTitleOnFailure checks the refresh
// is tied to a change actually landing: neither an out-of-range space number
// nor Mission Control refusing the action should touch the systray title.
func TestExecutor_Space_DoesNotRefreshWorkspaceTitleOnFailure(t *testing.T) {
	t.Parallel()

	t.Run("out of range", func(t *testing.T) {
		t.Parallel()

		for _, name := range []action.Name{action.NameSpace, action.NameMoveWindowToSpace} {
			desktop := desktopWithSpaces(2)

			err := action.NewExecutor(desktop).ExecuteCommand(spaceCommandFor(t, name, "9"))
			if err == nil {
				t.Fatalf("ExecuteCommand(%s) error = nil, want an error", name)
			}

			wantRefreshCalls(t, desktop, 0)
		}
	})

	t.Run("mission control active", func(t *testing.T) {
		t.Parallel()

		desktop := desktopWithSpaces(2)
		desktop.missionControlActive = true

		err := action.NewExecutor(desktop).FocusSpace(3)
		if err == nil {
			t.Fatal("FocusSpace() error = nil, want an error")
		}

		err = action.NewExecutor(desktop).MoveWindowToSpace(3, false)
		if err == nil {
			t.Fatal("MoveWindowToSpace() error = nil, want an error")
		}

		wantRefreshCalls(t, desktop, 0)
	})

	t.Run("underlying desktop error", func(t *testing.T) {
		t.Parallel()

		desktop := desktopWithSpaces(2)
		desktop.focusSpaceErr = derrors.New(derrors.CodeActionFailed, "boom")
		desktop.moveErr = derrors.New(derrors.CodeActionFailed, "boom")

		err := action.NewExecutor(desktop).FocusSpace(3)
		if err == nil {
			t.Fatal("FocusSpace() error = nil, want an error")
		}

		err = action.NewExecutor(desktop).MoveWindowToSpace(3, false)
		if err == nil {
			t.Fatal("MoveWindowToSpace() error = nil, want an error")
		}

		wantRefreshCalls(t, desktop, 0)
	})
}

// TestExecutor_MoveWindowToSpace_FollowSwitchesToTheDestination pins what
// --follow adds: the window lands on the destination and so does focus,
// through the same switch the space action makes.
func TestExecutor_MoveWindowToSpace_FollowSwitchesToTheDestination(t *testing.T) {
	t.Parallel()

	desktop := desktopWithSpaces(1)

	err := action.NewExecutor(desktop).MoveWindowToSpace(3, true)
	if err != nil {
		t.Fatalf("MoveWindowToSpace(3, follow) error = %v, want nil", err)
	}

	if desktop.windowSpace != 3 {
		t.Fatalf("window space = %d, want 3", desktop.windowSpace)
	}

	if desktop.activeSpace != 3 {
		t.Fatalf("active space = %d, want 3", desktop.activeSpace)
	}

	wantRefreshCalls(t, desktop, 1)
}

// TestExecutor_MoveWindowToSpace_WithoutFollowStaysPut is the behavior every
// existing hotkey relies on: the window leaves, the current space stays in
// front.
func TestExecutor_MoveWindowToSpace_WithoutFollowStaysPut(t *testing.T) {
	t.Parallel()

	desktop := desktopWithSpaces(1)

	err := action.NewExecutor(desktop).MoveWindowToSpace(3, false)
	if err != nil {
		t.Fatalf("MoveWindowToSpace(3) error = %v, want nil", err)
	}

	if desktop.activeSpace != 1 {
		t.Fatalf("active space = %d, want it left on 1", desktop.activeSpace)
	}
}

// TestExecutor_MoveWindowToSpace_AFailedFollowReportsTheWindowAsMoved: the
// move landed before the switch failed, so the error says so and the window
// is not pulled back, and the systray still learns the window's new space.
func TestExecutor_MoveWindowToSpace_AFailedFollowReportsTheWindowAsMoved(t *testing.T) {
	t.Parallel()

	desktop := desktopWithSpaces(1)
	desktop.focusSpaceErr = derrors.New(derrors.CodeActionFailed, "swipe failed")

	err := action.NewExecutor(desktop).MoveWindowToSpace(3, true)
	if err == nil {
		t.Fatal("MoveWindowToSpace(3, follow) error = nil, want the follow failure")
	}

	if !derrors.IsCode(err, derrors.CodeActionFailed) {
		t.Fatalf("error = %v, want an action failure", err)
	}

	if !strings.Contains(err.Error(), "window moved") {
		t.Fatalf("error = %q, want it to say the window moved", err.Error())
	}

	if desktop.windowSpace != 3 {
		t.Fatalf("window space = %d, want it left on 3", desktop.windowSpace)
	}

	if desktop.activeSpace != 1 {
		t.Fatalf("active space = %d, want it left on 1", desktop.activeSpace)
	}

	wantRefreshCalls(t, desktop, 1)
}

// TestExecuteCommand_MoveWindowToSpace_CarriesFollowOverTheWire checks the
// flag survives the trip a decoded payload makes: a command built with follow
// and run through ExecuteCommand, as the daemon runs it, follows.
func TestExecuteCommand_MoveWindowToSpace_CarriesFollowOverTheWire(t *testing.T) {
	t.Parallel()

	desktop := desktopWithSpaces(1)

	cmd, err := action.NewMoveWindowToSpaceCommand([]string{nextKeyword}, true)
	if err != nil {
		t.Fatalf("NewMoveWindowToSpaceCommand(next, follow) error = %v, want nil", err)
	}

	if !cmd.MoveWindowToSpace.Follow {
		t.Fatal("the command does not carry follow")
	}

	err = action.NewExecutor(desktop).ExecuteCommand(cmd)
	if err != nil {
		t.Fatalf("ExecuteCommand(move_window_to_space next --follow) error = %v, want nil", err)
	}

	if desktop.windowSpace != 2 || desktop.activeSpace != 2 {
		t.Fatalf(
			"window space = %d, active space = %d, want both 2",
			desktop.windowSpace,
			desktop.activeSpace,
		)
	}
}

// TestExecutor_MoveWindowToSpace_FollowRaisesTheMovedWindow pins the fix for
// following a window to a space and landing in another application: macOS
// brings the destination space's last frontmost window forward when the
// switch lands, so the moved window has to be raised again afterwards.
func TestExecutor_MoveWindowToSpace_FollowRaisesTheMovedWindow(t *testing.T) {
	t.Parallel()

	desktop := desktopWithSpaces(1)
	desktop.windows[0].number = 42
	moved := desktop.windows[0].id

	err := action.NewExecutor(desktop).MoveWindowToSpace(3, true)
	if err != nil {
		t.Fatalf("MoveWindowToSpace(3, follow) error = %v, want nil", err)
	}

	if desktop.activeSpace != 3 || desktop.windowSpace != 3 {
		t.Fatalf(
			"active space = %d, window space = %d, want both 3",
			desktop.activeSpace,
			desktop.windowSpace,
		)
	}

	wantFocused(t, desktop, moved)
	wantRefreshCalls(t, desktop, 1)
}

// TestExecutor_MoveWindowToSpace_WithoutFollowDoesNotRaise checks the raise
// is tied to following: a plain move leaves focus where macOS put it.
func TestExecutor_MoveWindowToSpace_WithoutFollowDoesNotRaise(t *testing.T) {
	t.Parallel()

	desktop := desktopWithSpaces(1)

	err := action.NewExecutor(desktop).MoveWindowToSpace(3, false)
	if err != nil {
		t.Fatalf("MoveWindowToSpace(3) error = %v, want nil", err)
	}

	if desktop.frontmost != 0 {
		t.Fatalf("frontmost = %d, want no window raised", desktop.frontmost)
	}
}

// TestExecutor_MoveWindowToSpace_FollowReportsRaiseFailure checks a raise
// that fails after the move and switch landed is reported as an action
// failure, with the window left where it was moved to.
func TestExecutor_MoveWindowToSpace_FollowReportsRaiseFailure(t *testing.T) {
	t.Parallel()

	desktop := desktopWithSpaces(1)
	desktop.raiseErr = derrors.New(derrors.CodeAccessibilityFailed, "boom")

	err := action.NewExecutor(desktop).MoveWindowToSpace(3, true)
	if err == nil {
		t.Fatal("MoveWindowToSpace(3, follow) error = nil, want an error")
	}

	if !derrors.IsCode(err, derrors.CodeActionFailed) {
		t.Fatalf("MoveWindowToSpace(3, follow) error = %v, want an action failure", err)
	}

	if desktop.activeSpace != 3 || desktop.windowSpace != 3 {
		t.Fatalf(
			"active space = %d, window space = %d, want both 3",
			desktop.activeSpace,
			desktop.windowSpace,
		)
	}

	wantRefreshCalls(t, desktop, 1)
}

// desktopWithRecentSpace is desktopWithSpaces watching space changes, with
// recent as the space you were on before the last switch. The ids are not
// derived from the indexes, so a passing test shows the executor looks the
// space up by id.
func desktopWithRecentSpace(active int, recent uint64) *fakeDesktop {
	desktop := desktopWithSpaces(active)
	desktop.spaces = []action.Space{{ID: 71}, {ID: 42}, {ID: 93}}
	desktop.watchingSpaces = true
	desktop.recentSpaceID = recent

	return desktop
}

func TestExecutor_Recent_GoesToTheSpaceYouWereOnBefore(t *testing.T) {
	t.Parallel()

	t.Run(string(action.NameSpace), func(t *testing.T) {
		t.Parallel()

		desktop := desktopWithRecentSpace(1, 93)

		err := action.NewExecutor(desktop).ExecuteCommand(
			spaceCommandFor(t, action.NameSpace, recentKeyword),
		)
		if err != nil {
			t.Fatalf("ExecuteCommand(space recent) error = %v, want nil", err)
		}

		if desktop.activeSpace != 3 {
			t.Fatalf("active space = %d, want 3", desktop.activeSpace)
		}
	})

	t.Run(string(action.NameMoveWindowToSpace), func(t *testing.T) {
		t.Parallel()

		desktop := desktopWithRecentSpace(1, 42)

		err := action.NewExecutor(desktop).ExecuteCommand(
			spaceCommandFor(t, action.NameMoveWindowToSpace, recentKeyword),
		)
		if err != nil {
			t.Fatalf("ExecuteCommand(move_window_to_space recent) error = %v, want nil", err)
		}

		if desktop.windowSpace != 2 {
			t.Fatalf("window space = %d, want 2", desktop.windowSpace)
		}
	})
}

func TestExecutor_Recent_RefusesWithoutASpaceToGoBackTo(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		watching bool
		recent   uint64
		want     derrors.Code
	}{
		{
			name:     "no daemon watching spaces",
			watching: false,
			recent:   0,
			want:     derrors.CodeNotSupported,
		},
		{
			name:     "no switch seen yet",
			watching: true,
			recent:   0,
			want:     derrors.CodeActionFailed,
		},
		{
			name:     "the space was removed",
			watching: true,
			recent:   555,
			want:     derrors.CodeActionFailed,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			desktop := desktopWithRecentSpace(2, testCase.recent)
			desktop.watchingSpaces = testCase.watching

			err := action.NewExecutor(desktop).ExecuteCommand(
				spaceCommandFor(t, action.NameSpace, recentKeyword),
			)
			if !derrors.IsCode(err, testCase.want) {
				t.Fatalf(
					"ExecuteCommand(space recent) error = %v, want code %s",
					err,
					testCase.want,
				)
			}

			if desktop.activeSpace != 2 {
				t.Fatalf("active space = %d, want it left on 2", desktop.activeSpace)
			}
		})
	}
}

func TestSpaceArg_RecentTakesNoSameDisplay(t *testing.T) {
	t.Parallel()

	arg, err := action.ParseSpaceArg(action.NameSpace, []string{recentKeyword})
	if err != nil {
		t.Fatalf("ParseSpaceArg(recent) error = %v, want nil", err)
	}

	_, err = arg.SameDisplayOnly(action.NameSpace)
	if !derrors.IsCode(err, derrors.CodeInvalidInput) {
		t.Fatalf("SameDisplayOnly() error = %v, want invalid input", err)
	}
}

// desktopWithFocusOnOtherDisplay has two spaces, each in front on its own
// display, with keyboard focus on window 1 on space 1. Window 2 is the front
// window of space 2.
func desktopWithFocusOnOtherDisplay() *fakeDesktop {
	desktop := desktopWithWindows(2, 0)
	desktop.windows[0].number = 1
	desktop.windows[1].number = 2
	desktop.spaceCount = 2
	desktop.activeSpace = 1
	desktop.spaces = []action.Space{{ID: 71, DisplayID: 1}, {ID: 42, DisplayID: 2}}
	desktop.windowSpaceIDs = map[uint32]uint64{1: 71, 2: 42}
	desktop.spaceWindows = map[uint64][]uint32{71: {1}, 42: {2}}

	return desktop
}

func TestExecutor_Space_FocusesTheFrontWindowOfTheTargetSpace(t *testing.T) {
	t.Parallel()

	desktop := desktopWithFocusOnOtherDisplay()

	err := action.NewExecutor(desktop).ExecuteCommand(spaceCommandFor(t, action.NameSpace, "2"))
	if err != nil {
		t.Fatalf("ExecuteCommand(space 2) error = %v, want nil", err)
	}

	wantFocused(t, desktop, 2)
}

// TestExecutor_Space_GoesPastAWindowOnTop pins that a space switch does not
// focus a picture in picture video. Such a video is on every space and in front
// of every window.
func TestExecutor_Space_GoesPastAWindowOnTop(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		onSpace []uint32
		want    action.WindowID
	}{
		"to the window behind it":  {[]uint32{3, 2}, 2},
		"and an empty space parks": {[]uint32{3}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			desktop := desktopWithFocusOnOtherDisplay()
			desktop.windows = append(
				desktop.windows,
				fakeWindow{id: 3, pid: 103, number: 3, onTop: true},
			)
			desktop.spaceWindows[42] = test.onSpace

			err := action.NewExecutor(desktop).
				ExecuteCommand(spaceCommandFor(t, action.NameSpace, "2"))
			if err != nil {
				t.Fatalf("ExecuteCommand(space 2) error = %v, want nil", err)
			}

			wantFocused(t, desktop, test.want)
		})
	}
}

func TestExecutor_Space_LeavesFocusAloneWhenItIsAlreadyThere(t *testing.T) {
	t.Parallel()

	desktop := desktopWithFocusOnOtherDisplay()
	desktop.windowSpaceIDs[1] = 42

	err := action.NewExecutor(desktop).ExecuteCommand(spaceCommandFor(t, action.NameSpace, "2"))
	if err != nil {
		t.Fatalf("ExecuteCommand(space 2) error = %v, want nil", err)
	}

	wantFocused(t, desktop, 1)
}

func TestExecutor_Space_EmptyTargetSpaceKeepsFocus(t *testing.T) {
	t.Parallel()

	desktop := desktopWithFocusOnOtherDisplay()
	delete(desktop.spaceWindows, 42)

	err := action.NewExecutor(desktop).ExecuteCommand(spaceCommandFor(t, action.NameSpace, "2"))
	if err != nil {
		t.Fatalf("ExecuteCommand(space 2) error = %v, want nil", err)
	}

	if desktop.activeSpace != 2 {
		t.Fatalf("active space = %d, want 2", desktop.activeSpace)
	}

	wantFocused(t, desktop, 1)
}

// desktopWithEmptySpaceOnOtherDisplay has spaces 1 and 2 on one display, each
// with a window, and an empty space 3 on another display. Focus is on space 2,
// and a switch to the empty space leaves it there.
func desktopWithEmptySpaceOnOtherDisplay() *fakeDesktop {
	desktop := desktopWithWindows(2, 1)
	desktop.windows[0].number = 1
	desktop.windows[1].number = 2
	desktop.spaceCount = 3
	desktop.activeSpace = 2
	desktop.spaces = []action.Space{
		{ID: 71, DisplayID: 1},
		{ID: 42, DisplayID: 1},
		{ID: 93, DisplayID: 2},
	}
	desktop.windowSpaceIDs = map[uint32]uint64{1: 71, 2: 42}
	desktop.spaceWindows = map[uint64][]uint32{71: {1}, 42: {2}}
	desktop.emptySpaceKeepsFocus = true
	desktop.watchingSpaces = true

	return desktop
}

func TestExecutor_Space_NextStepsOnFromAnEmptySpaceFocusCouldNotFollow(t *testing.T) {
	t.Parallel()

	desktop := desktopWithEmptySpaceOnOtherDisplay()
	executor := action.NewExecutor(desktop)

	err := executor.ExecuteCommand(spaceCommandFor(t, action.NameSpace, nextKeyword))
	if err != nil {
		t.Fatalf("first space next error = %v, want nil", err)
	}

	if desktop.activeSpace != 2 {
		t.Fatalf(
			"active space = %d after switching to the empty space, want focus left on 2",
			desktop.activeSpace,
		)
	}

	err = executor.ExecuteCommand(spaceCommandFor(t, action.NameSpace, nextKeyword))
	if err != nil {
		t.Fatalf("second space next error = %v, want nil", err)
	}

	if desktop.activeSpace != 1 {
		t.Fatalf(
			"active space = %d, want 1, the space after the empty space 3",
			desktop.activeSpace,
		)
	}
}

func TestExecutor_Space_NextForgetsTheEmptySpaceOnceFocusMoves(t *testing.T) {
	t.Parallel()

	desktop := desktopWithEmptySpaceOnOtherDisplay()
	executor := action.NewExecutor(desktop)

	err := executor.ExecuteCommand(spaceCommandFor(t, action.NameSpace, "3"))
	if err != nil {
		t.Fatalf("space 3 error = %v, want nil", err)
	}

	desktop.activeSpace = 1

	err = executor.ExecuteCommand(spaceCommandFor(t, action.NameSpace, nextKeyword))
	if err != nil {
		t.Fatalf("space next error = %v, want nil", err)
	}

	if desktop.activeSpace != 2 {
		t.Fatalf(
			"active space = %d, want 2, the space after the one focus moved to",
			desktop.activeSpace,
		)
	}
}

func TestExecutor_Recent_FromAnEmptySpaceGoesBackToTheSpaceThatKeptFocus(t *testing.T) {
	t.Parallel()

	desktop := desktopWithEmptySpaceOnOtherDisplay()
	desktop.activeSpace = 1
	desktop.recentSpaceID = 42
	executor := action.NewExecutor(desktop)

	err := executor.ExecuteCommand(spaceCommandFor(t, action.NameSpace, "3"))
	if err != nil {
		t.Fatalf("space 3 error = %v, want nil", err)
	}

	err = executor.ExecuteCommand(spaceCommandFor(t, action.NameSpace, recentKeyword))
	if err != nil {
		t.Fatalf("space recent error = %v, want nil", err)
	}

	if desktop.activeSpace != 1 {
		t.Fatalf("active space = %d, want 1, the space that kept focus", desktop.activeSpace)
	}

	// Focus never left space 1, so only the parked space sends recent back
	// to the empty space 3. prev from there lands on space 2.
	err = executor.ExecuteCommand(spaceCommandFor(t, action.NameSpace, recentKeyword))
	if err != nil {
		t.Fatalf("second space recent error = %v, want nil", err)
	}

	err = executor.ExecuteCommand(spaceCommandFor(t, action.NameSpace, prevKeyword))
	if err != nil {
		t.Fatalf("space prev error = %v, want nil", err)
	}

	if desktop.activeSpace != 2 {
		t.Fatalf(
			"active space = %d after recent then prev, want 2, the space before the empty space 3",
			desktop.activeSpace,
		)
	}
}

func TestExecutor_Space_NextForgetsTheEmptySpaceAfterFocusLeftAndCameBack(t *testing.T) {
	t.Parallel()

	desktop := desktopWithEmptySpaceOnOtherDisplay()
	executor := action.NewExecutor(desktop)

	err := executor.ExecuteCommand(spaceCommandFor(t, action.NameSpace, "3"))
	if err != nil {
		t.Fatalf("space 3 error = %v, want nil", err)
	}

	// The trackpad goes to space 1 and back to space 2 before the next
	// command. Focus ends where it was, but the space you are on changed
	// twice.
	desktop.spaceSwitches += 2

	err = executor.ExecuteCommand(spaceCommandFor(t, action.NameSpace, nextKeyword))
	if err != nil {
		t.Fatalf("space next error = %v, want nil", err)
	}

	// next from space 2 is the empty space 3, which leaves focus on 2. Next
	// from the forgotten space 3 would have wrapped to space 1.
	if desktop.activeSpace != 2 {
		t.Fatalf(
			"active space = %d, want 2, after next from space 2 to the empty space 3",
			desktop.activeSpace,
		)
	}
}
