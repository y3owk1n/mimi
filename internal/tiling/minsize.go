package tiling

import (
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
)

// landingLimit is how long the read-back after an apply waits for
// the windows to land. If an application answers no step for that long,
// the engine reads its windows where they are.
const landingLimit = 5 * time.Second

// SetStore names the file the engine keeps what it has learned of
// applications' minimums in, and reads what an earlier daemon left there.
// A file that cannot be read starts the engine with nothing, as no file
// does.
func (e *Engine) SetStore(path string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.store = path

	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			e.logger.Warnw(
				"learned minimums discarded",
				"reason",
				"unreadable",
				"path",
				path,
				"err",
				err,
			)
		}

		return
	}

	var kept minSizeStore

	err = json.Unmarshal(data, &kept)
	if err != nil {
		e.logger.Warnw("learned minimums discarded", "reason", "unreadable", "path", path)

		return
	}

	if kept.Version != minSizeStoreVersion {
		// A store without this version was written by a build that could
		// learn a minimum from a window that had not finished resizing.
		// The engine drops what it holds and learns again.
		e.logger.Infow("learned minimums discarded", "reason", "older_build", "path", path)

		return
	}

	e.appMinSizes = kept.Apps
	if e.appMinSizes == nil {
		e.appMinSizes = map[string]action.MinSize{}
	}
}

// minSizeStoreVersion is the version of the store on disk. It moved to 2
// when a refusal started to need a second read to be believed, so what an
// earlier build learned is dropped rather than carried on.
const minSizeStoreVersion = 2

// minSizeStore is the file the applications' minimums are kept in.
type minSizeStore struct {
	Version int                       `json:"version"`
	Apps    map[string]action.MinSize `json:"apps"`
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
		}
	})
}

// refusedLocked is the asked frame of every window that is larger than it
// on an axis. The caller holds the lock.
func (e *Engine) refusedLocked(windows action.WindowsInfo) []action.WindowFrame {
	var suspect []action.WindowFrame

	for _, win := range windows.Windows {
		asked, ok := e.requested[win.Number]
		if !ok || win.Unanswered {
			continue
		}

		if win.Frame.Width > asked.Width+samePoint || win.Frame.Height > asked.Height+samePoint {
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
		minSize, ok := e.minSizes[win.Number]
		if !ok || win.Unanswered {
			continue
		}

		if _, asked := e.requested[win.Number]; !asked {
			continue
		}

		if win.Frame.Width < minSize.Width-samePoint ||
			win.Frame.Height < minSize.Height-samePoint {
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
			e.learnMinSize(win.Number, win.BundleID, win.Display, asked, win.Frame) {
			learned = true
		}
	}

	if learned {
		e.saveMinSizes()

		select {
		case e.wake <- Event{Kind: EventRelayout}:
		default:
		}
	}
}

// learnMinSize updates the minimum kept for number from what was asked and
// what landed, and reports whether the minimum grew on either axis. Only
// growth asks for a pass: a layout that honors the minimum lands the
// window where it asked, and one that ignores it lands it where it did
// last time, so neither learns again and the passes stop.
func (e *Engine) learnMinSize(
	number uint32,
	bundleID string,
	display int,
	asked, landed action.Frame,
) bool {
	// A window with no record of its own starts from its application's,
	// which is what the layout was handed for it. Landing at that is
	// expected, and asks for no pass.
	minSize, known := e.minSizes[number]
	if !known {
		minSize = e.appMinSizes[bundleID]
	}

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

	// No window has a minimum as large as its display. A window landed at
	// that size took a frame that never applied, and is not a refusal.
	wholeWidth := visible.Width > 0 && landed.Width >= visible.Width-samePoint
	wholeHeight := visible.Height > 0 && landed.Height >= visible.Height-samePoint

	grew := false

	switch {
	case wholeWidth:
	case landed.Width > asked.Width+samePoint:
		grew = grew || landed.Width > minSize.Width+samePoint
		minSize.Width = landed.Width
	case landed.Width < minSize.Width-samePoint:
		minSize.Width = 0
	}

	switch {
	case wholeHeight:
	case landed.Height > asked.Height+samePoint:
		grew = grew || landed.Height > minSize.Height+samePoint
		minSize.Height = landed.Height
	case landed.Height < minSize.Height-samePoint:
		minSize.Height = 0
	}

	if was := e.minSizes[number]; was != minSize {
		e.logger.Debugw(
			"window minimum changed",
			"window", number,
			"asked_w", asked.Width, "asked_h", asked.Height,
			"landed_w", landed.Width, "landed_h", landed.Height,
			"was_w", was.Width, "was_h", was.Height,
			"now_w", minSize.Width, "now_h", minSize.Height,
		)
	}

	if minSize == (action.MinSize{}) {
		delete(e.minSizes, number)
	} else {
		if _, held := e.minSizes[number]; !held && len(e.minSizes) >= maxKeptMinSizes {
			for other := range e.minSizes {
				delete(e.minSizes, other)

				break
			}
		}

		e.minSizes[number] = minSize
	}

	if grew && bundleID != "" {
		app := e.appMinSizes[bundleID]
		app.Width = math.Max(app.Width, minSize.Width)
		app.Height = math.Max(app.Height, minSize.Height)
		e.appMinSizes[bundleID] = app
	}

	return grew
}

// saveMinSizes writes the applications' minimums to the store, when there
// is one. A write that fails is logged, and loses only the memory across a
// restart. The caller holds the lock.
func (e *Engine) saveMinSizes() {
	if e.store == "" {
		return
	}

	data, err := json.Marshal(minSizeStore{Version: minSizeStoreVersion, Apps: e.appMinSizes})
	if err != nil {
		return
	}

	err = os.MkdirAll(filepath.Dir(e.store), storeDirMode)
	if err != nil {
		e.logger.Warnw("learned minimums not saved", "path", e.store, "err", err)

		return
	}

	err = writeStore(e.store, data)
	if err != nil {
		e.logger.Warnw("learned minimums not saved", "path", e.store, "err", err)
	}
}

// writeStore writes data to a temporary file and renames it over path. A
// daemon stopped mid-write then leaves the previous store, not a truncated
// one that the next start discards.
func writeStore(path string, data []byte) error {
	tmpFile, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}

	tmpPath := tmpFile.Name()

	_, err = tmpFile.Write(data)
	if err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)

		return err
	}

	// CreateTemp makes the file 0600, and the store has always been 0644.
	err = tmpFile.Chmod(storeFileMode)
	if err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)

		return err
	}

	err = tmpFile.Close()
	if err != nil {
		_ = os.Remove(tmpPath)

		return err
	}

	err = os.Rename(tmpPath, path)
	if err != nil {
		_ = os.Remove(tmpPath)
	}

	return err
}

// storeDirMode and storeFileMode are the permissions of the store and the
// directory made for it: the user's own, readable by all, as the socket's
// directory is.
const (
	storeDirMode  = 0o755
	storeFileMode = 0o644
)

// maxKeptMinSizes bounds the minimums the engine remembers. A window on
// another space is not listed by any read, so a minimum cannot be dropped
// when its window closes without being dropped when its space is merely
// left, and then it would be relearned, an overlap at a time, on every
// return. The bound is instead: a desktop has far fewer windows than this,
// and a stale entry costs one wrong frame on a number the window server
// happens to reuse.
const maxKeptMinSizes = 512
