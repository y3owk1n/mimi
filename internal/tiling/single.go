package tiling

import (
	"math"
	"slices"

	"github.com/y3owk1n/mimi/internal/action"
)

// narrowing is a frame the width limit changed. The layout gave the window the
// width from, and the engine asked for the width to. The window got the width
// landed, because a terminal rounds its width to whole characters.
type narrowing struct {
	number uint32
	from   float64
	to     float64
	landed float64
}

// limitSingleLocked narrows the frame of the only window out tiles to
// tiling.single_max_width points, in the middle of the frame the layout gave it,
// and returns what it changed. A window that cannot get that narrow gets its
// smallest width. The caller holds the lock.
func (e *Engine) limitSingleLocked(input Input, out Output) narrowing {
	maxWidth := float64(e.layouts.SingleMaxWidth)
	if maxWidth <= 0 {
		return narrowing{}
	}

	var (
		single action.WindowEntry
		count  int
	)

	floating := e.leftAloneLocked(input, out)

	for _, win := range input.Windows {
		if !slices.Contains(floating, win.Number) {
			single = win
			count++
		}
	}

	if count != 1 {
		return narrowing{}
	}

	if single.MinSize != nil {
		maxWidth = max(maxWidth, single.MinSize.Width)
	}

	for index := range out.Frames {
		frame := &out.Frames[index]
		if frame.Number == single.Number && frame.Frame.Width > maxWidth {
			narrowed := narrowing{
				number: single.Number,
				from:   frame.Frame.Width,
				to:     maxWidth,
				landed: maxWidth,
			}
			frame.Frame.X += narrowed.side()
			frame.Frame.Width = maxWidth

			return narrowed
		}
	}

	return narrowing{}
}

// side is the room the limit left on each side of the window.
func (n narrowing) side() float64 { return (n.from - n.to) / 2 } //nolint:mnd // two sides

// keepNarrowedLocked records what the limit changed in the frames of out. A
// window with no frame did not move, so its record stays until it floats. The
// caller holds the lock.
func (e *Engine) keepNarrowedLocked(input Input, out Output) {
	for _, frame := range out.Frames {
		delete(e.narrowed, frame.Number)
	}

	for _, number := range e.leftAloneLocked(input, out) {
		delete(e.narrowed, number)
	}

	if out.narrowed.number != 0 {
		e.narrowed[out.narrowed.number] = out.narrowed
	}
}

// keepLandedWidthsLocked records the width each narrowed window got, once the
// engine has read back the frames of the last pass. It skips a window that pass
// did not place, and every window while the user holds a mouse button, since the
// width may be the user's then. The caller holds the lock.
func (e *Engine) keepLandedWidthsLocked() {
	if e.mouseDown != nil && e.mouseDown() {
		return
	}

	for number, narrowed := range e.narrowed {
		if _, placed := e.requested[number]; placed {
			narrowed.landed = e.applied[number].Width
			e.narrowed[number] = narrowed
		}
	}
}

// giveBackWidth gives a window the width limit narrowed the width its layout
// gave it, in the inputs, as giveBackTaken does for the height of a tab bar. A
// window the user made wider or narrower since keeps its own. The caller holds
// the lock.
func (e *Engine) giveBackWidth(win *action.WindowEntry) {
	narrowed, ok := e.narrowed[win.Number]
	if !ok {
		return
	}

	unchanged := func(width float64) bool { return math.Abs(win.Frame.Width-width) <= samePoint }
	if unchanged(narrowed.to) || unchanged(narrowed.landed) {
		win.Frame.X -= narrowed.side()
		win.Frame.Width = narrowed.from
	}
}
