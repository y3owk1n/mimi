package action

import (
	"cmp"
	"slices"
	"sync"

	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/geometry"
)

// defaultExecutor is what the package-level Execute runs on: the Executor
// bound to defaultDesktop, the desktop mimi is actually running on.
//
//nolint:gochecknoglobals // there is one machine, and one desktop on it
var (
	defaultDesktop  = newNativeDesktop()
	defaultExecutor = NewExecutor(defaultDesktop)
)

// Executor runs actions against one desktop.
//
// Every action goes through the desktop it holds, which is what lets the
// branch logic below be exercised without a Mac under it.
type Executor struct {
	desktop Desktop

	// animation moves windows in the background; nil until the first
	// animated apply_frames.
	animationMu sync.Mutex
	animation   *animator

	// changes is the last change resize_window or move_window_to_display
	// made to each window, by number.
	changesMu sync.Mutex
	changes   map[uint32]WindowChange
	// sizes is the frame each window had before actions resized it, by
	// number. changesMu guards it.
	sizes map[uint32]previousSize

	parked parkedSpace

	activations activations
	// writes runs the calls that move or resize a window.
	writes appCalls
}

// NewExecutor returns an Executor that drives the given desktop.
func NewExecutor(desktop Desktop) *Executor {
	return &Executor{
		desktop: desktop,
		changes: map[uint32]WindowChange{},
		sizes:   map[uint32]previousSize{},
	}
}

// FocusWindow cycles keyboard focus through focusable windows on the active
// space. When a direction is set ("up", "down", "left", "right"), it moves
// focus spatially to the nearest window in that direction. Otherwise it cycles
// forward or backward through the sorted window list. With SameApp, only the
// windows of the application owning the focused window take part, in either
// mode.
func (e *Executor) FocusWindow(args FocusWindowArgs) error {
	windows, focusedIndex, err := e.focusCandidates(args.SameApp)
	if err != nil {
		return err
	}

	if args.Recent {
		return e.focusRecent(windows, focusedIndex)
	}

	if args.Direction != "" {
		dir, err := parseFocusDirection(args.Direction)
		if err != nil {
			return err
		}

		return e.focusDirectional(windows, focusedIndex, dir)
	}

	targetIndex := cycleTarget(focusedIndex, len(windows), args.Backward)

	err = e.activateWindow(windows[targetIndex])
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeActionFailed, "failed to activate window")
	}

	return nil
}

// FocusFloating focuses the window of floating that was in front last, or the
// one of tiled when a floating window has focus. With Cycle it goes on to the
// next floating window instead.
func (e *Executor) FocusFloating(args FocusWindowArgs, floating, tiled []uint32) error {
	err := validateFocusWindowArgs(args)
	if err != nil {
		return err
	}

	windows, focusedIndex, err := e.focusCandidates(args.SameApp)
	if err != nil {
		return err
	}

	var floats, tiles []Window

	focused := -1

	for index, win := range windows {
		switch {
		case slices.Contains(floating, win.Number):
			if index == focusedIndex {
				focused = len(floats)
			}

			floats = append(floats, win)
		case slices.Contains(tiled, win.Number):
			tiles = append(tiles, win)
		}
	}

	if focused >= 0 && args.Cycle {
		return e.activateWindow(floats[cycleTarget(focused, len(floats), false)])
	}

	side, missing := floats, "no floating window on this space"
	if focused >= 0 {
		side, missing = tiles, "no tiled window to go back to on this space"
	}

	if len(side) == 0 {
		return derrors.New(derrors.CodeActionFailed, missing)
	}

	return e.activateWindow(slices.MinFunc(side, func(left, right Window) int {
		return cmp.Compare(left.Order, right.Order)
	}))
}

// FocusSpace focuses the Mission Control space at the given 1-based index.
func (e *Executor) FocusSpace(index int) error {
	err := e.desktop.EnsureAccessible()
	if err != nil {
		return err
	}

	if e.desktop.MissionControlActive() {
		return derrors.New(
			derrors.CodeActionFailed,
			"cannot switch spaces while Mission Control is active",
		)
	}

	err = e.ensureSpaceExists(index)
	if err != nil {
		return err
	}

	e.dropWaitingFocus()

	err = e.desktop.FocusSpace(index)
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeActionFailed, "failed to focus space")
	}

	e.desktop.RefreshWorkspaceTitle()

	return e.focusFrontWindowOn(index)
}

// MoveWindowToSpace moves the frontmost window to the space at the given
// 1-based index, and with follow set switches to that space afterwards and
// raises the moved window there.
//
// The switch is the same one the space action makes, so a window that was
// moved but could not be followed is reported as such and stays where it was
// moved to: the move landed, and undoing it would be a second surprise.
//
// The raise is needed because macOS refocuses the next window on the space
// the window left the moment it goes, and then brings whatever was last in
// front on the destination space forward when the switch lands. Without it
// the user follows the window and ends up in another application.
func (e *Executor) MoveWindowToSpace(index int, follow bool) error {
	return e.moveToSpace(index, follow, func() (Window, error) {
		return e.desktop.MoveWindowToSpace(index, follow)
	})
}

// ResizeWindow resizes and repositions the window args names, the frontmost
// by default, to satisfy req.
//
// It reads the window and its screen from the desktop, hands both to the pure
// geometry, and writes back the frame it returns.
func (e *Executor) ResizeWindow(req geometry.Request, args WindowArgs) error {
	return e.changeFrame(args.Number, func(_ *appCall, number uint32) error {
		return e.resizeWindow(req, WindowArgs{Number: number})
	})
}

// MoveWindowNumberToSpace moves one window, by number, to the space at the
// given 1-based index, on whatever space the window is now. With follow set
// the destination space comes to the front and the window is focused there.
func (e *Executor) MoveWindowNumberToSpace(pid int, number uint32, index int, follow bool) error {
	return e.moveToSpace(index, follow, func() (Window, error) {
		return Window{PID: pid, Number: number},
			e.desktop.MoveWindowNumberToSpace(number, index, follow)
	})
}

// MoveApplicationToSpace moves every window of application pid to the space
// at index. With follow it switches there and raises window number.
func (e *Executor) MoveApplicationToSpace(pid int, number uint32, index int, follow bool) error {
	return e.moveToSpace(index, follow, func() (Window, error) {
		return Window{PID: pid, Number: number}, e.desktop.MoveApplicationToSpace(pid, index)
	})
}

// moveToSpace runs move once the space exists, then follows the window it
// names there when asked.
func (e *Executor) moveToSpace(index int, follow bool, move func() (Window, error)) error {
	err := e.desktop.EnsureAccessible()
	if err != nil {
		return err
	}

	if e.desktop.MissionControlActive() {
		return derrors.New(
			derrors.CodeActionFailed,
			"cannot move window while Mission Control is active",
		)
	}

	err = e.ensureSpaceExists(index)
	if err != nil {
		return err
	}

	moved, err := move()
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeActionFailed, "failed to move window")
	}

	defer e.desktop.RefreshWorkspaceTitle()

	if !follow {
		return nil
	}

	e.dropWaitingFocus()

	err = e.desktop.FocusSpace(index)
	if err != nil {
		return derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"window moved, but failed to follow it to space %d",
			index,
		)
	}

	err = e.raiseWindow(moved.PID, moved.Number)
	if err != nil {
		return derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"window moved to space %d, but failed to focus it there",
			index,
		)
	}

	return nil
}

// sameApplicationOnly narrows windows to those owned by the same application
// as windows[focusedIndex], keeping their order, and reports where the focused
// window now sits. It is the focused window that names the application: with
// nothing focused there is no application to stay within, and a window whose
// owner cannot be read (pid 0) names none either.
func sameApplicationOnly(windows []Window, focusedIndex int) ([]Window, int, error) {
	if focusedIndex < 0 || focusedIndex >= len(windows) {
		return nil, -1, derrors.New(
			derrors.CodeActionFailed,
			"no focused window, so no application to stay within",
		)
	}

	pid := windows[focusedIndex].PID
	if pid == 0 {
		return nil, -1, derrors.New(
			derrors.CodeActionFailed,
			"cannot tell which application owns the focused window",
		)
	}

	kept := make([]Window, 0, len(windows))
	keptFocused := -1

	for index, win := range windows {
		if win.PID != pid {
			continue
		}

		if index == focusedIndex {
			keptFocused = len(kept)
		}

		kept = append(kept, win)
	}

	return kept, keptFocused, nil
}

// focusFrontWindowOn gives keyboard focus to the front window of the space at
// the given 1-based index, unless focus is already on that space. A switch to
// a space already showing on another display only moves the cursor, so focus
// would otherwise stay on the display it was on. An empty space has no window
// to take focus, so focus stays where it was and mimi parks the space.
func (e *Executor) focusFrontWindowOn(index int) error {
	spaces, err := e.desktop.Spaces()
	if err != nil || index > len(spaces) {
		e.parked.set(0, 0, false, 0)

		return nil //nolint:nilerr // the switch landed, and focus is only a follow-up to it
	}

	target := spaces[index-1].ID
	e.parked.leaveFor(target)

	front, _, err := e.desktop.FrontWindow()
	if err == nil && e.desktop.WindowSpaceID(front.Number) == target {
		return nil
	}

	number, err := e.frontNumberOn(target)
	if err != nil {
		return err
	}

	if number == 0 {
		e.parkOn(target)

		return nil
	}

	err = e.FocusWindowNumber(number)
	if err != nil {
		return derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"switched to space %d but could not focus its front window",
			index,
		)
	}

	return nil
}

// frontNumberOn is the number of the front window on the space with this
// identifier, or 0 when it has none. A window on top is on every space and in
// front of every other, so it does not count.
func (e *Executor) frontNumberOn(space uint64) (uint32, error) {
	numbers := e.desktop.WindowsOnSpace(space)
	if len(numbers) == 0 {
		return 0, nil
	}

	listed, _, err := e.desktop.FocusableWindows()
	if err != nil {
		return 0, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to get focusable windows",
		)
	}

	for _, number := range numbers {
		if !slices.ContainsFunc(listed, func(win Window) bool {
			return win.OnTop && win.Number == number
		}) {
			return number, nil
		}
	}

	return 0, nil
}

// ensureSpaceExists is the one range check both space actions share. A space
// number outside the Mission Control range is invalid input, and stays invalid
// input — neither caller may wrap it into something else.
func (e *Executor) ensureSpaceExists(index int) error {
	count := e.desktop.SpaceCount()
	if count == 0 {
		return derrors.New(derrors.CodeActionFailed, "failed to enumerate Mission Control spaces")
	}

	if index < 1 || index > count {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"space number %d is out of range; valid range is 1..%d",
			index,
			count,
		)
	}

	return nil
}

// resizeWindow is ResizeWindow, waiting for the application.
func (e *Executor) resizeWindow(req geometry.Request, args WindowArgs) error {
	win, current, err := e.windowAndFrame(args)
	if err != nil {
		return err
	}

	// ScreenAt says which of the reads behind it failed, so this one passes
	// the error along rather than wrapping that detail out of sight.
	screen, err := e.desktop.ScreenAt(current)
	if err != nil {
		return err
	}

	return e.placeWindow(win, current, geometry.Resize(current, screen, req), false)
}

// focusDirectional moves focus to the window nearest windows[currentIndex] in
// the given direction. currentIndex may be -1 when no window is focused. A
// window on top is over the others and not beside them. Focus can move from it
// but not to it.
func (e *Executor) focusDirectional(
	windows []Window,
	currentIndex int,
	dir geometry.Direction,
) error {
	// The frame stays nil for a window that is not a target or that cannot be
	// read. Every index here is then an index into windows.
	frames := make([]*geometry.Rect, len(windows))

	for index, win := range windows {
		if win.OnTop && index != currentIndex {
			continue
		}

		frame, err := e.desktop.WindowFrame(win.ID)
		if err != nil {
			continue
		}

		frames[index] = &frame
	}

	if currentIndex < 0 || currentIndex >= len(frames) || frames[currentIndex] == nil {
		return derrors.New(
			derrors.CodeActionFailed,
			"current window not found; cannot determine spatial navigation target",
		)
	}

	target, found := geometry.Nearest(frames, currentIndex, dir)
	if !found {
		return derrors.New(
			derrors.CodeActionFailed,
			"no window found in that direction",
		)
	}

	return e.activateWindow(windows[target])
}

// focusRecent focuses the window nearest the front after the focused one. The
// window server keeps windows in the order they were last in front, except for
// one on top, which is always in front and does not count.
func (e *Executor) focusRecent(windows []Window, focusedIndex int) error {
	recent := -1

	for index, win := range windows {
		if index != focusedIndex && !win.OnTop &&
			(recent < 0 || win.Order < windows[recent].Order) {
			recent = index
		}
	}

	if recent < 0 {
		return derrors.New(derrors.CodeActionFailed, "no other window to go back to on this space")
	}

	err := e.activateWindow(windows[recent])
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeActionFailed, "failed to activate window")
	}

	return nil
}

// focusCandidates is the windows on the active space that can take focus and
// the index of the focused one, with sameApp only those of its application.
func (e *Executor) focusCandidates(sameApp bool) ([]Window, int, error) {
	err := e.desktop.EnsureAccessible()
	if err != nil {
		return nil, -1, err
	}

	windows, focusedIndex, err := e.desktop.FocusableWindows()
	if err != nil {
		return nil, -1, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to get focusable windows",
		)
	}

	if len(windows) == 0 {
		return nil, -1, derrors.New(
			derrors.CodeActionFailed,
			"no focusable windows found on the active space",
		)
	}

	if sameApp {
		return sameApplicationOnly(windows, focusedIndex)
	}

	return windows, focusedIndex, nil
}

// cycleTarget is the index focus moves to when cycling through count windows
// from focusedIndex, which is -1 when no window holds focus.
func cycleTarget(focusedIndex, count int, backward bool) int {
	switch {
	case focusedIndex < 0:
		// No focused window found in the list (e.g. the frontmost app has no
		// focusable AX window). Default to the first window.
		return 0
	case backward:
		if focusedIndex-1 < 0 {
			return count - 1
		}

		return focusedIndex - 1
	default:
		if focusedIndex+1 >= count {
			return 0
		}

		return focusedIndex + 1
	}
}

// animator is the executor's background animation, made on first use.
func (e *Executor) animator() *animator {
	e.animationMu.Lock()
	defer e.animationMu.Unlock()

	if e.animation == nil {
		e.animation = newAnimator()
	}

	return e.animation
}

// MoveWindowNumberToSpace moves a window by number to a space on the
// desktop mimi is running on.
func MoveWindowNumberToSpace(pid int, number uint32, index int, follow bool) error {
	return defaultExecutor.MoveWindowNumberToSpace(pid, number, index, follow)
}
