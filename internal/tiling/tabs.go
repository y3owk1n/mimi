package tiling

import (
	"context"
	"slices"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/events"
)

// Point is a place on the desktop, in window coordinates.
type Point struct {
	X, Y float64
}

// TabDrop is a tab the user let go of: whose it is, where the pointer was, and
// the tabs it was dropped among, if any.
type TabDrop struct {
	Number uint32
	At     Point
	// Into is a window of the stack the tab was dropped on, or 0 when it was
	// dropped outside every bar.
	Into uint32
	// Index is the place among that stack's other windows.
	Index int
}

// heldTab is a tab the user is dragging outside every bar.
type heldTab struct {
	number uint32
	at     Point
}

// HoldTab notes where the pointer holds a window's tab, outside every bar.
// DropPreview then answers for it as it does for a dragged window.
func (e *Engine) HoldTab(number uint32, at Point) {
	e.held.Store(&heldTab{number: number, at: at})
}

// ReleaseTab forgets the tab HoldTab noted.
func (e *Engine) ReleaseTab() {
	e.held.Store(nil)
}

// DropTab runs the pass for a tab the user let go of. Among a stack's tabs it
// is a tab_move. Anywhere else it is a window_move, with the window where the
// tab was dropped, so a layout that knows a dragged window knows this too.
func (e *Engine) DropTab(ctx context.Context, drop TabDrop) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if drop.Into != 0 {
		return e.passLocked(ctx, Event{
			Kind: EventTabMove, Windows: []uint32{drop.Number},
			Into: drop.Into, Index: &drop.Index, at: &drop.At,
		})
	}

	e.sampleModifiersLocked()

	event := e.tabOutLocked(drop.Number, drop.At)
	e.dragMods = nil

	return e.passLocked(ctx, event)
}

// MoveOutOfStack runs the pass for a tab dropped at the right edge of its
// stack.
func (e *Engine) MoveOutOfStack(ctx context.Context, number uint32) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	for _, stacks := range e.stacks {
		for _, stack := range stacks {
			if !slices.Contains(stack.Windows, number) {
				continue
			}

			frame := stack.Frame

			return e.passLocked(ctx, e.tabOutLocked(number, Point{
				X: frame.X + frame.Width - 1,
				Y: frame.Y + frame.Height/2,
			}))
		}
	}

	return derrors.Newf(derrors.CodeActionFailed, "window %d is in no stack", number)
}

// tabOutLocked is the event for a tab dragged out of its bar to at. The caller
// holds the lock.
func (e *Engine) tabOutLocked(number uint32, at Point) Event {
	return Event{
		Kind: string(events.WindowMove), Windows: []uint32{number},
		Modifiers: e.dragMods, Tab: true, at: &at,
	}
}

// carriedLocked is the windows as read, except that the one whose tab was
// dragged has a frame centered on the pointer. The window itself never moved.
// The caller holds the lock.
func (e *Engine) carriedLocked(event Event, read desktopRead) []action.WindowEntry {
	windows := read.windows.Windows
	if event.at == nil {
		return windows
	}

	index := slices.IndexFunc(windows, func(win action.WindowEntry) bool {
		return slices.Contains(event.Windows, win.Number)
	})
	if index < 0 {
		return windows
	}

	windows = slices.Clone(windows)
	win := &windows[index]

	win.Frame.X = event.at.X - win.Frame.Width/2 //nolint:mnd // the middle
	// giveBackTaken adds the bar's height at the top later.
	win.Frame.Y = event.at.Y - (win.Frame.Height-e.taken[win.Number])/2 //nolint:mnd // the middle
	win.Space = read.spaces[displayOf(win.Frame, read.displays)]

	return windows
}

// droppedLoose is the frame for a window whose tab was dragged out and that
// the layout then gave up, as an Option-drag does. It goes where the tab was
// dropped, below the menu bar.
func droppedLoose(event Event, inputs []Input, outputs []Output) []action.WindowFrame {
	if !event.Tab {
		return nil
	}

	for index, input := range inputs {
		for _, win := range input.Windows {
			if !slices.Contains(event.Windows, win.Number) ||
				!slices.Contains(outputs[index].Unmanaged, win.Number) {
				continue
			}

			frame := win.Frame
			frame.Y = max(frame.Y, input.Display.Visible.Y)

			return []action.WindowFrame{{Number: win.Number, Frame: frame}}
		}
	}

	return nil
}
