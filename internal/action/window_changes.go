package action

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

// windowChangeKept is how long a window change is remembered. A tiling pass
// asks about changes made since the pass before it read the windows, and a
// change raises an event that runs a pass well within this.
const windowChangeKept = time.Minute

// WindowChange is a window whose frame an action set.
type WindowChange struct {
	Number uint32
	// ToDisplay is whether the action moved the window to another display.
	ToDisplay bool

	at time.Time
}

// noteWindowChange records that an action set the frame of a window, and
// forgets the changes too old to matter.
func (e *Executor) noteWindowChange(number uint32, toDisplay bool) {
	e.changesMu.Lock()
	defer e.changesMu.Unlock()

	now := time.Now()

	maps.DeleteFunc(e.changes, func(_ uint32, change WindowChange) bool {
		return now.Sub(change.at) > windowChangeKept
	})

	e.changes[number] = WindowChange{Number: number, ToDisplay: toDisplay, at: now}
}

// WindowChanges returns the windows resize_window and move_window_to_display
// changed after since, with the last change of each, by number. The tiling
// engine asks, because it cannot tell such a change from its own write by the
// frame.
func (e *Executor) WindowChanges(since time.Time) []WindowChange {
	e.changesMu.Lock()
	defer e.changesMu.Unlock()

	var changes []WindowChange

	for _, change := range e.changes {
		if change.at.After(since) {
			changes = append(changes, change)
		}
	}

	slices.SortFunc(changes, func(a, b WindowChange) int { return cmp.Compare(a.Number, b.Number) })

	return changes
}

// WindowChanges is Executor.WindowChanges on the desktop mimi is running on.
func WindowChanges(since time.Time) []WindowChange {
	return defaultExecutor.WindowChanges(since)
}
