package tiling

import (
	"context"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/events"
)

// dragHeld reports whether the user is still holding a drag, and while
// they are, notes the modifier keys held with it.
func (e *Engine) dragHeld() bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	held := e.mouseDown != nil && e.mouseDown()
	if held {
		e.sampleModifiersLocked()
	}

	return held
}

// errDragBegan is what a pass that yields returns when the user began to drag a
// window while the layout ran. It has applied nothing. It has no code, because
// errors.Is takes any two errors with the same code for the same error.
var errDragBegan = errors.New("a drag began during the pass")

// dragging reports whether the user is holding a window away from where the
// engine placed it.
func (e *Engine) dragging() bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.draggingLocked()
}

// draggingLocked is dragging for a caller that holds the lock.
func (e *Engine) draggingLocked() bool {
	if e.mouseDown == nil || !e.mouseDown() || len(e.applied) == 0 {
		return false
	}

	e.sampleModifiersLocked()

	windows, _, ok := e.readForDragLocked()
	if !ok {
		return false
	}

	_, dragged := e.draggedLocked(windows)

	return len(dragged) > 0
}

// dragBeganLocked reports whether the user began to drag a window since the
// pass that started at start read the desktop, and may have dropped it already.
// The caller holds the lock.
func (e *Engine) dragBeganLocked(start time.Time) bool {
	if e.draggingLocked() {
		return true
	}

	if e.sinceMouseUp == nil || e.sinceMouseUp() > time.Since(start) {
		return false
	}

	windows, _, ok := e.readForDragLocked()
	if !ok {
		return false
	}

	_, dragged := e.draggedLocked(windows)

	// The button also comes up after a click, so the window has to have moved.
	return slices.ContainsFunc(windows.Windows, func(win action.WindowEntry) bool {
		was, read := e.seen[win.Number]

		return read && slices.Contains(dragged, win.Number) && !sameFrame(was.frame, win.Frame)
	})
}

// sampleModifiersLocked records the modifier keys held now as the drag's.
// The caller holds the lock.
func (e *Engine) sampleModifiersLocked() {
	if e.modifiers == nil {
		return
	}

	e.dragMods = e.modifiers()
}

// takeDragModifiers is the modifiers the drag in progress was last seen
// with, and forgets them.
func (e *Engine) takeDragModifiers() []string {
	e.mu.Lock()
	defer e.mu.Unlock()

	mods := e.dragMods
	e.dragMods = nil

	return mods
}

// isDrag reports whether kind is one a user's drag raises.
func isDrag(kind string) bool {
	return kind == string(events.WindowMove) || kind == string(events.WindowResize)
}

// userDragged decides what a settled drag was, reporting the windows the
// user dragged, none when the drag was not the user's, and whether it was a
// move or a resize. Within the grace after an apply it is the engine's own
// write landing, possibly snapped by the application, so the frames are
// read back again and remembered. After it, the user's windows are the
// placed ones that are no longer where they were placed.
//
// The kind comes from where the windows ended up, not from which
// notifications macOS sent: an application that snaps its size to a grid
// resizes itself a little on every move, and raises both. A drag that
// changed position more than it changed size is a move; anything else,
// which includes a dragged edge, is a resize.
//
// A window entering or leaving full screen raises the same events, and
// nothing is a drag then. macOS animates the space switch and reports every
// window on the display at a frame along the way, so those frames are
// neither compared nor remembered. The switch raises the event that lays
// the space out.
func (e *Engine) userDragged() (string, []uint32) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.onDrag.Load() || len(e.applied) == 0 {
		return "", nil
	}

	windows, displays, ok := e.readForDragLocked()
	if !ok {
		return "", nil
	}

	// A display plugged in or unplugged moves every window macOS has to
	// find a new home for, all at once and none of it the user's doing.
	// The desktop is laid out afresh instead, which places those windows
	// by the layout's own reckoning rather than by where they landed.
	if e.displays != "" && displaySignature(displays) != e.displays {
		return EventRelayout, nil
	}

	kind, dragged := e.actionDraggedLocked(windows)
	if kind != "" {
		return kind, dragged
	}

	if e.ownWriteLocked() {
		e.rememberFrames(windows, false)
		e.keepLandedWidthsLocked()

		return "", nil
	}

	kind, dragged = e.draggedLocked(windows)
	if kind == "" {
		// No managed window moved, so what moved was a plain drag of a
		// window the layout has given up. Where that landed is where the
		// next drag of it is measured from.
		e.rememberFrames(windows, false)
	}

	return kind, dragged
}

// readForDragLocked reads the windows and displays a drag is told from, and
// reports false when nothing can be told from them. The caller holds the lock.
func (e *Engine) readForDragLocked() (action.WindowsInfo, []action.DisplayEntry, bool) {
	windows, displays, fullScreen, err := e.readDesktop()
	if err != nil {
		e.logger.Debugw("drag not classified, desktop unreadable", "err", err)

		return windows, displays, false
	}

	return windows, displays, !inFullScreenTransition(windows.Windows, displays, fullScreen)
}

// passActionsLocked runs a pass for the changes actions made since the last
// one, if there are any. A pass for another event reads the changed frames but
// does not tell the layout of the change, so the layout would undo it. The
// caller holds the lock.
func (e *Engine) passActionsLocked(ctx context.Context) error {
	if !e.onDrag.Load() || len(e.actionChangesLocked()) == 0 {
		return nil
	}

	windows, displays, ok := e.readForDragLocked()
	if !ok || (e.displays != "" && displaySignature(displays) != e.displays) {
		return nil
	}

	kind, dragged := e.actionDraggedLocked(windows)
	if kind == "" {
		return nil
	}

	return e.passLocked(ctx, Event{Kind: kind, Windows: dragged})
}

// draggedLocked is the windows in windows that are no longer where the
// engine placed them, and whether, taken together, they were moved or
// resized.
//
// A window the layout has stopped managing counts only while a modifier key
// is held. A plain drag of a floated window is the user putting it where
// they like. A drag with a key held asks the layout to tile it again. The
// caller holds the lock.
func (e *Engine) draggedLocked(windows action.WindowsInfo) (string, []uint32) {
	var (
		dragged []uint32
		resized bool
	)

	for _, win := range windows.Windows {
		if e.unmanaged[win.Number] && len(e.dragMods) == 0 {
			continue
		}

		placed, ok := e.applied[win.Number]
		if !ok || sameFrame(placed, win.Frame) {
			continue
		}

		dragged = append(dragged, win.Number)

		moved := math.Abs(win.Frame.X-placed.X) + math.Abs(win.Frame.Y-placed.Y)
		sized := math.Abs(win.Frame.Width-placed.Width) + math.Abs(win.Frame.Height-placed.Height)

		if sized >= moved {
			resized = true
		}
	}

	if len(dragged) == 0 {
		return "", nil
	}

	if resized {
		return string(events.WindowResize), dragged
	}

	return string(events.WindowMove), dragged
}

// actionChangesLocked is the managed windows an action resized or moved to
// another display since the last pass read the desktop. The user asked for
// those changes, so they count inside the grace too. The caller holds the
// lock.
func (e *Engine) actionChangesLocked() []action.WindowChange {
	changer, ok := e.desktop.(windowChanger)
	if !ok {
		return nil
	}

	return slices.DeleteFunc(
		changer.WindowChanges(e.readAt),
		func(change action.WindowChange) bool {
			_, placed := e.applied[change.Number]

			return !placed || e.unmanaged[change.Number]
		},
	)
}

// actionDraggedLocked is draggedLocked for only the windows an action changed.
// A move to another display is a move whatever it did to the size. The caller
// holds the lock.
func (e *Engine) actionDraggedLocked(windows action.WindowsInfo) (string, []uint32) {
	changes := e.actionChangesLocked()

	var moved []uint32

	for _, change := range changes {
		if change.ToDisplay {
			moved = append(moved, change.Number)
		}
	}

	if len(moved) > 0 {
		return string(events.WindowMove), moved
	}

	windows.Windows = slices.DeleteFunc(
		slices.Clone(windows.Windows),
		func(win action.WindowEntry) bool {
			return !changed(changes, win.Number)
		},
	)

	return e.draggedLocked(windows)
}

// withoutChanged is frames without those of the windows an action changed
// after since, when the pass behind frames read the desktop. Such a frame does
// not count the change, so the window stays where the action put it until the
// next pass.
func (e *Engine) withoutChanged(
	frames []action.WindowFrame,
	since time.Time,
) []action.WindowFrame {
	changer, ok := e.desktop.(windowChanger)
	if !ok {
		return frames
	}

	changes := changer.WindowChanges(since)

	return slices.DeleteFunc(slices.Clone(frames), func(frame action.WindowFrame) bool {
		return changed(changes, frame.Number)
	})
}

// changed reports whether changes has window number.
func changed(changes []action.WindowChange, number uint32) bool {
	return slices.ContainsFunc(changes, func(change action.WindowChange) bool {
		return change.Number == number
	})
}

// ownWriteLocked reports whether the windows' frames are still the
// engine's own write landing. They are within the grace after an apply.
// An animation outlasts that grace when an application is slow to answer
// a step. So they also are while any window is still on its way, and
// within the grace after the last one landed. The caller holds the lock.
func (e *Engine) ownWriteLocked() bool {
	if time.Since(e.appliedAt) < e.resizeGrace {
		return true
	}

	lander, ok := e.desktop.(lander)
	if !ok {
		return false
	}

	landedAt, landed := lander.WaitLanded(0)

	return !landed || time.Since(landedAt) < e.resizeGrace
}
