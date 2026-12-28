package action

import (
	"math"
	"time"

	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/geometry"
)

// maxPreviousSizes is how many windows' previous sizes are kept. The oldest
// goes first, so windows that closed do not pile up.
const maxPreviousSizes = 200

// settlePoll is how often settleSize looks at a window, settledReads how many
// reads in a row must agree, and settleReads how many it makes before it takes
// the frame as it is.
const (
	settlePoll   = 10 * time.Millisecond
	settledReads = 15
	settleReads  = 100
)

// undershoot is how far a write may take a window past the frame asked for
// before it lands. MimiSetWindowFrame writes a shrinking width and height 24
// points short first.
const undershoot = 2 * 24

// previousSize is the frame a window had before actions resized it.
type previousSize struct {
	before geometry.Rect
	// after is where the last action left the window. A window that is
	// somewhere else was moved by the user, and before no longer applies.
	after  geometry.Rect
	filled bool
	at     time.Time
}

// placeWindow writes a window's frame and remembers the one it had.
func (e *Executor) placeWindow(win Window, current, frame geometry.Rect, filled bool) error {
	err := e.writeFrame(win, frame)
	if err != nil {
		return err
	}

	e.rememberSize(win.Number, current, frame, filled)

	now, err := e.desktop.WindowFrame(win.ID)
	if err == nil && !geometry.SameFrame(now, frame) {
		go e.settleSize(win, current, frame)
	}

	return nil
}

// settleSize waits for a window to land and remembers where it did. The window
// server reports the old frame for some milliseconds after a write, and a busy
// application stays at a size in between for longer. An application may also
// take another size than the one asked for, as a terminal does. After the
// undershoot every step brings the window nearer to asked, so a step away from
// it is the user moving the window.
func (e *Executor) settleSize(win Window, old, asked geometry.Rect) {
	landed := asked
	left := apart(old, asked) + undershoot
	agreed := 0

	for range settleReads {
		time.Sleep(settlePoll)

		now, err := e.desktop.WindowFrame(win.ID)
		if err != nil {
			return
		}

		if now == old {
			continue
		}

		if apart(now, asked) > left {
			return
		}

		left = apart(now, asked)

		if now == landed {
			agreed++
		} else {
			agreed = 0
		}

		if !e.noteLanding(win.Number, landed, now) || agreed >= settledReads {
			return
		}

		landed = now
	}

	if landed == asked {
		e.noteLanding(win.Number, asked, old)
	}
}

// apart is how many points the edges and sizes of two frames differ by.
func apart(first, second geometry.Rect) float64 {
	return math.Abs(first.X-second.X) + math.Abs(first.Y-second.Y) +
		math.Abs(first.W-second.W) + math.Abs(first.H-second.H)
}

// noteLanding remembers now as where the last action left a window, in place of
// was. It reports false when a later action remembered another frame.
func (e *Executor) noteLanding(number uint32, was, now geometry.Rect) bool {
	e.changesMu.Lock()
	defer e.changesMu.Unlock()

	held, ok := e.sizes[number]
	if !ok || held.after != was {
		return false
	}

	held.after = now
	e.sizes[number] = held

	return true
}

// writeFrame writes one window's frame and records that an action did.
func (e *Executor) writeFrame(win Window, frame geometry.Rect) error {
	defer e.animator().hold(win.PID, win.ID)()
	defer enhancedUIOff(e.desktop, win.PID)()

	err := e.desktop.SetWindowFrame(win.ID, frame)
	if err != nil {
		return err
	}

	e.noteWindowChange(win.Number, false)

	return nil
}

// rememberSize keeps the frame a window had before the first of a run of
// actions, so restoring after two of them goes back to where the user had it.
func (e *Executor) rememberSize(number uint32, current, after geometry.Rect, filled bool) {
	e.changesMu.Lock()
	defer e.changesMu.Unlock()

	before := current
	if held, ok := e.sizes[number]; ok && geometry.SameFrame(held.after, current) {
		before = held.before
	}

	if len(e.sizes) >= maxPreviousSizes {
		oldest := number

		for other, held := range e.sizes {
			if oldest == number || held.at.Before(e.sizes[oldest].at) {
				oldest = other
			}
		}

		delete(e.sizes, oldest)
	}

	e.sizes[number] = previousSize{before: before, after: after, filled: filled, at: time.Now()}
}

// previousSizeOf is what is remembered for a window that is still where an
// action left it.
func (e *Executor) previousSizeOf(number uint32, current geometry.Rect) (previousSize, bool) {
	e.changesMu.Lock()
	defer e.changesMu.Unlock()

	held, ok := e.sizes[number]
	if !ok || !geometry.SameFrame(held.after, current) {
		return previousSize{}, false
	}

	return held, true
}

// goBack writes the frame a window had, and forgets it once that worked.
func (e *Executor) goBack(win Window, held previousSize) error {
	err := e.writeFrame(win, held.before)
	if err != nil {
		return err
	}

	e.changesMu.Lock()
	defer e.changesMu.Unlock()

	delete(e.sizes, win.Number)

	return nil
}

// MaximizeWindow fills the display with a window. Run again while the window
// still fills it, it puts back the frame the window had. The daemon remembers
// that frame, so a CLI running alone only fills.
func (e *Executor) MaximizeWindow(args WindowArgs) error {
	fill, err := ParseResizePresetArg("fill")
	if err != nil {
		return err
	}

	return e.changeFrame(args.Number, func(_ *appCall, number uint32) error {
		win, current, err := e.windowAndFrame(WindowArgs{Number: number})
		if err != nil {
			return err
		}

		if e.filled(win.Number) {
			held, ok := e.previousSizeOf(win.Number, current)
			if ok {
				return e.goBack(win, held)
			}
		}

		screen, err := e.desktop.ScreenAt(current)
		if err != nil {
			return err
		}

		frame := geometry.Resize(current, screen, geometry.Request{Preset: fill})

		return e.placeWindow(win, current, frame, true)
	})
}

// RestoreWindow puts back the frame a window had before actions resized it.
func (e *Executor) RestoreWindow(args WindowArgs) error {
	return e.changeFrame(args.Number, func(_ *appCall, number uint32) error {
		win, current, err := e.windowAndFrame(WindowArgs{Number: number})
		if err != nil {
			return err
		}

		held, ok := e.previousSizeOf(win.Number, current)
		if !ok {
			return derrors.New(
				derrors.CodeActionFailed,
				"no previous size to restore: mimi has not resized this window, or it moved since. Only the daemon remembers sizes",
			)
		}

		return e.goBack(win, held)
	})
}

// filled reports whether MaximizeWindow was the last action on a window.
func (e *Executor) filled(number uint32) bool {
	e.changesMu.Lock()
	defer e.changesMu.Unlock()

	return e.sizes[number].filled
}

// windowAndFrame is the window args names and the frame it has now.
func (e *Executor) windowAndFrame(args WindowArgs) (Window, geometry.Rect, error) {
	win, err := e.windowFor(args)
	if err != nil {
		return Window{}, geometry.Rect{}, err
	}

	frame, err := e.desktop.WindowFrame(win.ID)
	if err != nil {
		return Window{}, geometry.Rect{}, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to get window frame",
		)
	}

	return win, frame, nil
}
