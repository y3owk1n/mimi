package tiling

import (
	"maps"
	"math"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
)

// landingLimit is how long the read-back after an apply waits for
// the windows to land. If an application answers no step for that long,
// the engine reads its windows where they are.
const landingLimit = 5 * time.Second

// roundingSlack is how much larger than asked a window may land before the
// engine takes that as a minimum. A terminal rounds its size to whole cells, so
// it lands up to half a cell larger, at any size.
const roundingSlack = 24.0

// learnedMinSizeAge is how long the engine keeps a minimum it learned before
// it asks the window for less again. It drops an older one only as a window
// opens or closes, when the layout moves the windows anyway.
const learnedMinSizeAge = 5 * time.Minute

// learnedMinSize is a minimum the engine learned, and when.
type learnedMinSize struct {
	size action.MinSize
	at   time.Time
}

// readMinSizesLocked reads the smallest size of each window from a desktop
// that can tell. The caller holds the lock.
func (e *Engine) readMinSizesLocked(windows action.WindowsInfo) {
	desktop, ok := e.desktop.(minSizer)
	if !ok {
		return
	}

	numbers := make([]uint32, 0, len(windows.Windows))
	for _, win := range windows.Windows {
		numbers = append(numbers, win.Number)
	}

	e.reported = desktop.MinSizes(numbers)
}

// minSizeLocked is the smallest size a window takes: on each axis the larger
// of what the window server reports and what the engine learned. The caller
// holds the lock.
func (e *Engine) minSizeLocked(number uint32) action.MinSize {
	reported, learned := e.reported[number], e.minSizes[number].size

	return action.MinSize{
		Width:  math.Max(reported.Width, learned.Width),
		Height: math.Max(reported.Height, learned.Height),
	}
}

// expireMinSizesLocked drops the minimums the engine learned a while ago. A
// layout gives a window its minimum, so nothing else would show that the
// window takes less by now. The caller holds the lock.
func (e *Engine) expireMinSizesLocked() {
	maps.DeleteFunc(e.minSizes, func(_ uint32, learned learnedMinSize) bool {
		return time.Since(learned.at) > learnedMinSizeAge
	})
}

// animationSettle is how long after an animated apply the windows have
// landed, with a margin for a slow application; 0 without an animation.
func (e *Engine) animationSettle() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.animation == nil {
		return 0
	}

	const margin = 2

	return time.Duration(e.animation.DurationMS) * time.Millisecond * margin
}

// confirmRefusal is how long after a window is first seen larger than it
// was asked to be that it is read again before that counts as a refusal.
// Safari, Firefox and a terminal apply a size on their own main thread,
// and a read taken as they are still at it sees the old size, which is
// not a minimum. A window that has refused is still larger on the second
// read.
const confirmRefusal = 500 * time.Millisecond

// rememberLater reads back where the windows the engine placed actually
// are, and keeps that. Nothing in the pass needs the answer, so the read
// runs after the pass has returned rather than holding it, and it keeps
// what it read only while the apply it was started for is the latest.
//
// The engine reads a window seen larger than asked once more after
// confirmRefusal before it learns a minimum from it. It does the same for a
// window seen smaller than its minimum before it forgets that minimum, since
// an application still resizing on its own reports sizes on the way. It
// learns and forgets nothing while the user holds a mouse button, since the
// size then is the user's. After an animated apply, an application can drop the last steps
// of the animation, so a window still larger after the second read gets its
// frame written once more without animation, and is read a third time.
func (e *Engine) rememberLater(appliedAt time.Time) {
	// The pass replaces the titles map rather than writing to it, so the map
	// taken here does not change while the reads below use it.
	titles := e.titles
	readAt := e.readAt

	e.background.Go(func() {
		// An animated apply returns as the windows set off, so the read
		// waits for them to land. An application slow to answer lands its
		// windows late, animated or not, and the read waits for that too.
		time.Sleep(e.animationSettle())

		if lander, ok := e.desktop.(lander); ok {
			lander.WaitLanded(landingLimit)
		}

		windows, err := e.readWindows(titles)
		if err != nil {
			e.logger.Debugw("frames not read back, windows unreadable", "err", err)

			return
		}

		e.mu.Lock()

		if !e.appliedAt.Equal(appliedAt) {
			e.mu.Unlock()

			return
		}

		e.rememberFrames(windows, false)
		e.keepLandedWidthsLocked()
		suspect := e.refusedLocked(windows)
		shrunk := e.shrunkLocked(windows)
		animated := e.animation != nil
		e.mu.Unlock()

		if len(suspect) == 0 && !shrunk {
			return
		}

		time.Sleep(confirmRefusal)

		windows, err = e.readWindows(titles)
		if err != nil {
			e.logger.Debugw("frames not read back, windows unreadable", "err", err)

			return
		}

		if animated {
			e.mu.Lock()
			current := e.appliedAt.Equal(appliedAt)
			suspect = e.refusedLocked(windows)
			e.mu.Unlock()

			if !current {
				return
			}
		}

		if animated && len(suspect) > 0 {
			err := e.run(func() error {
				suspect = e.withoutChanged(suspect, readAt)
				// The user may have paused tiling since.
				if len(suspect) == 0 || !e.enabled.Load() {
					return nil
				}

				return e.desktop.Apply(suspect, nil)
			})
			if err != nil {
				e.logger.Debugw(
					"rewriting suspect frames failed",
					"count",
					len(suspect),
					"err",
					err,
				)
			}

			time.Sleep(confirmRefusal)

			windows, err = e.readWindows(titles)
			if err != nil {
				return
			}
		}

		e.mu.Lock()
		defer e.mu.Unlock()

		held := e.mouseDown != nil && e.mouseDown()
		if e.appliedAt.Equal(appliedAt) && !held {
			e.rememberFrames(windows, true)
			e.keepLandedWidthsLocked()
		}
	})
}

// refusedLocked is the asked frame of every window that is larger than it
// on an axis, and larger than the window server says it has to be. The caller
// holds the lock.
func (e *Engine) refusedLocked(windows action.WindowsInfo) []action.WindowFrame {
	var suspect []action.WindowFrame

	for _, win := range windows.Windows {
		asked, ok := e.requested[win.Number]
		if !ok || win.Unanswered {
			continue
		}

		least := e.reported[win.Number]
		if win.Frame.Width > math.Max(asked.Width, least.Width)+samePoint ||
			win.Frame.Height > math.Max(asked.Height, least.Height)+samePoint {
			suspect = append(suspect, action.WindowFrame{Number: win.Number, Frame: asked})
		}
	}

	return suspect
}

// shrunkLocked reports whether a window the engine placed is smaller on an
// axis than the minimum the engine learned for it. That window may no longer
// have the minimum. The caller holds the lock.
func (e *Engine) shrunkLocked(windows action.WindowsInfo) bool {
	for _, win := range windows.Windows {
		learned, ok := e.minSizes[win.Number]
		if !ok || win.Unanswered {
			continue
		}

		if _, asked := e.requested[win.Number]; !asked {
			continue
		}

		if win.Frame.Width < learned.size.Width-samePoint ||
			win.Frame.Height < learned.size.Height-samePoint {
			return true
		}
	}

	return false
}

// rememberFrames keeps where the windows the engine placed are in windows,
// and with learn set, what each refused: a window that landed larger than
// it was asked to be has a minimum, which the next input tells the layout.
// Learning one asks for another pass, so the layout can make room for it
// now rather than on the next event. A window that later takes a smaller
// size forgets the axis, since an application's minimum moves with its
// content.
//
// Only a read taken once the frames have landed may learn: one taken while
// an animation is still stepping them sees a size on the way, and would
// learn it, then forget it a moment later.
//
// A window an action changed since the pass is skipped. Its frame is the
// user's, and the next pass compares it with where the engine placed the
// window. A window whose application has not answered the last write is
// skipped too, and keeps the frame it was asked to take. The caller holds the
// lock.
func (e *Engine) rememberFrames(windows action.WindowsInfo, learn bool) {
	learned := false
	changes := e.actionChangesLocked()

	for _, win := range windows.Windows {
		if _, ok := e.applied[win.Number]; !ok && !e.unmanaged[win.Number] {
			continue
		}

		if win.Unanswered || changed(changes, win.Number) {
			continue
		}

		e.applied[win.Number] = win.Frame

		if !learn {
			continue
		}

		if asked, ok := e.requested[win.Number]; ok &&
			e.learnMinSize(win.Number, win.Display, asked, win.Frame) {
			learned = true
		}
	}

	if learned {
		e.askForPass()
	}
}

// askForPass runs the layout again after this pass, for a minimum the layout
// did not know.
func (e *Engine) askForPass() {
	select {
	case e.wake <- Event{Kind: EventRelayout}:
	default:
	}
}

// learnMinSize updates the minimum kept for number from what was asked and
// what landed, and reports whether the minimum grew on either axis. Only
// growth asks for a pass: a layout that honors the minimum lands the
// window where it asked, and one that ignores it lands it where it did
// last time, so neither learns again and the passes stop.
func (e *Engine) learnMinSize(number uint32, display int, asked, landed action.Frame) bool {
	// The window server clamps a frame asked for past the edge of the
	// display, and what lands is the clamp's size, not a minimum.
	visible := e.visible[display]
	if visible.Width > 0 && (asked.X < visible.X-samePoint ||
		asked.X+asked.Width > visible.X+visible.Width+samePoint) {
		return false
	}

	if visible.Height > 0 && (asked.Y < visible.Y-samePoint ||
		asked.Y+asked.Height > visible.Y+visible.Height+samePoint) {
		return false
	}

	was, reported := e.minSizes[number], e.reported[number]
	now := action.MinSize{
		Width: learnAxis(
			was.size.Width, reported.Width, asked.Width, landed.Width, visible.Width),
		Height: learnAxis(
			was.size.Height, reported.Height, asked.Height, landed.Height, visible.Height),
	}

	if was.size != now {
		e.logger.Debugw(
			"window minimum changed",
			"window", number,
			"asked_w", asked.Width, "asked_h", asked.Height,
			"landed_w", landed.Width, "landed_h", landed.Height,
			"was_w", was.size.Width, "was_h", was.size.Height,
			"now_w", now.Width, "now_h", now.Height,
		)
	}

	if now == (action.MinSize{}) {
		delete(e.minSizes, number)

		return false
	}

	if was.size == now {
		return false
	}

	if was.at.IsZero() && len(e.minSizes) >= maxKeptMinSizes {
		for other := range e.minSizes {
			delete(e.minSizes, other)

			break
		}
	}

	e.minSizes[number] = learnedMinSize{size: now, at: time.Now()}

	return now.Width > was.size.Width+samePoint || now.Height > was.size.Height+samePoint
}

// learnAxis is the minimum to keep on one axis of a window that landed at
// landed when asked for asked. learned is the minimum kept so far, and reported
// the one the window server gives, which the engine has no need to learn.
func learnAxis(learned, reported, asked, landed, visible float64) float64 {
	switch {
	case visible > 0 && landed >= visible-samePoint:
		// No window has a minimum as large as its display. This one took a
		// frame that never applied.
		return learned
	case landed > asked+roundingSlack && landed > reported+samePoint:
		return landed
	case landed < learned-samePoint:
		return 0
	default:
		return learned
	}
}

// maxKeptMinSizes bounds the minimums the engine learned. A window on
// another space is not listed by any read, so a minimum cannot be dropped
// when its window closes without being dropped when its space is merely
// left, and then it would be relearned, an overlap at a time, on every
// return. The bound is instead: a desktop has far fewer windows than this,
// and a stale entry costs one wrong frame on a number the window server
// happens to reuse.
const maxKeptMinSizes = 512
