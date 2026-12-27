package stackbar

import (
	"context"
	"slices"
	"time"

	"github.com/y3owk1n/mimi/internal/native"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// Desktop does what the user asks of a window through its tab.
type Desktop interface {
	Focus(number uint32) error
	Close(number uint32) error
	Minimize(number uint32) error
	// HoldTab previews where a tab dragged off its bar would land, and
	// ReleaseTab ends that.
	HoldTab(number uint32, at tiling.Point)
	ReleaseTab()
	// DropTab hands a dragged tab to the layout.
	DropTab(ctx context.Context, drop tiling.TabDrop) error
	// MoveOut asks the layout to take a window out of its stack.
	MoveOut(ctx context.Context, number uint32) error
}

// closeWait is how long a window may take to close before it counts as asking
// the user something, such as whether to save.
const closeWait = 700 * time.Millisecond

// answer does what the user asked of a tab.
func (t *Tracker) answer(ctx context.Context, evt native.StackTabEvent) {
	var err error

	switch evt.Kind {
	case native.StackTabChosen:
		err = t.choose(evt.Number)
	case native.StackTabClosed:
		err = t.closeAll(evt.Number)
	case native.StackTabOthersClosed:
		err = t.closeOthers(evt.Number)
	case native.StackTabMinimized:
		t.leave(evt.Number)
		err = t.desk.Minimize(evt.Number)
	case native.StackTabMovedOut:
		err = t.desk.MoveOut(ctx, evt.Number)
	case native.StackTabHeld:
		t.desk.HoldTab(evt.Number, tiling.Point{X: evt.X, Y: evt.Y})
	case native.StackTabReleased:
		t.desk.ReleaseTab()
	case native.StackTabDropped:
		t.desk.ReleaseTab()
		err = t.desk.DropTab(ctx, tiling.TabDrop{
			Number: evt.Number, At: tiling.Point{X: evt.X, Y: evt.Y},
			Into: evt.Into, Index: evt.Index,
		})
		// The bar shows the tab where it was dropped. The layout may have
		// left it where it was, or the pass may not have run.
		t.redraw()
	}

	if err != nil {
		t.logger.Debugw("tab not acted on", "asked", evt.Kind, "window", evt.Number, "err", err)
	}
}

// choose focuses the window of a clicked tab. The tab is marked at once, since
// the pass the focus wakes comes a moment later. If the window cannot be
// focused, the mark goes back.
func (t *Tracker) choose(number uint32) error {
	t.mu.Lock()

	before, passes := t.shown, t.passes

	if bar, tab := t.findLocked(number); tab >= 0 {
		t.shown = slices.Clone(t.shown)
		for index := range t.shown {
			t.shown[index].Focused = index == bar
		}

		t.shown[bar].Active = tab
		t.draw.Sync(t.shown, nil)
	}

	t.mu.Unlock()

	err := t.desk.Focus(number)
	if err == nil {
		return nil
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if t.passes == passes && len(t.shown) > 0 {
		t.shown = before
		t.draw.Sync(before, nil)
	}

	return err
}

// closeAll closes windows. One still there after closeWait gets focus, since
// its application may be asking a question behind the window in front.
func (t *Tracker) closeAll(numbers ...uint32) error {
	var failed error

	for _, number := range numbers {
		t.leave(number)

		err := t.desk.Close(number)
		if err != nil {
			failed = err
		}
	}

	time.AfterFunc(closeWait, func() {
		for _, number := range numbers {
			t.mu.Lock()
			_, tab := t.findLocked(number)
			t.mu.Unlock()

			if tab >= 0 {
				_ = t.choose(number)

				return
			}
		}
	})

	return failed
}

// closeOthers closes every window in the stack but number.
func (t *Tracker) closeOthers(number uint32) error {
	t.mu.Lock()
	bar, tab := t.findLocked(number)

	var others []uint32

	if tab >= 0 {
		for index, other := range t.shown[bar].Tabs {
			if index != tab {
				others = append(others, other.Number)
			}
		}
	}

	t.mu.Unlock()

	err := t.choose(number)
	if err != nil {
		return err
	}

	return t.closeAll(others...)
}

// leave focuses the tab beside number when number has focus, as closing a
// window's own tab does. macOS would pick a window anywhere on the desktop.
func (t *Tracker) leave(number uint32) {
	t.mu.Lock()

	bar, tab := t.findLocked(number)
	if tab < 0 || !t.shown[bar].Focused || t.shown[bar].Active != tab {
		t.mu.Unlock()

		return
	}

	beside := tab + 1
	if beside == len(t.shown[bar].Tabs) {
		beside = tab - 1
	}

	next := t.shown[bar].Tabs[beside].Number
	t.mu.Unlock()

	_ = t.choose(next)
}

// redraw draws the bars as the last pass left them.
func (t *Tracker) redraw() {
	t.mu.Lock()
	defer t.mu.Unlock()

	if len(t.shown) > 0 {
		t.draw.Sync(t.shown, nil)
	}
}

// findLocked is the bar and the tab of a window, or a tab of -1 when it has
// none. The caller holds the lock.
func (t *Tracker) findLocked(number uint32) (int, int) {
	for index, bar := range t.shown {
		tab := slices.IndexFunc(bar.Tabs, func(tab Tab) bool { return tab.Number == number })
		if tab >= 0 {
			return index, tab
		}
	}

	return 0, -1
}
