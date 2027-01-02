package tiling

import (
	"slices"
	"strings"
)

// spaceLister is a Desktop that can list every space by the window server's
// identifier, the ones not in front included.
type spaceLister interface {
	SpaceIDs() ([]uint64, error)
}

// spanner is a Desktop that can tell when every display shows the same space,
// which is when Displays have separate Spaces is off.
type spanner interface {
	SpacesSpanDisplays() bool
}

// visit is what the last pass on one space of one display found there.
type visit struct {
	windows []uint32
	// at is the count of writes when the engine last kept it.
	at uint64
}

// keepVisitLocked files the windows a pass found on the space of input. Past
// maxKeptStates it drops the visit longest ago. The caller holds the lock.
func (e *Engine) keepVisitLocked(input Input) {
	if input.spaceID == 0 {
		return
	}

	windows := make([]uint32, 0, len(input.Windows))
	for _, win := range input.Windows {
		windows = append(windows, win.Number)
	}

	e.writes++
	e.visits[spaceKeyPrefix(input.Display.ID, input.spaceID)] = visit{
		windows: windows,
		at:      e.writes,
	}

	for len(e.visits) > maxKeptStates {
		oldest, oldestAt := "", uint64(0)

		for key, held := range e.visits {
			if oldest == "" || held.at < oldestAt {
				oldest, oldestAt = key, held.at
			}
		}

		delete(e.visits, oldest)
	}
}

// adoptLocked gives a space the states and the layout it had before, when it has
// moved to another display or is new. macOS gives a display another identifier
// when it connects again. It also makes a new first space for the display, and
// moves the other spaces back from the displays that held them. inFront is the
// space in front on each display. The caller holds the lock.
func (e *Engine) adoptLocked(input Input, inFront map[uint32]uint64) {
	if input.spaceID == 0 {
		return
	}

	was, before := e.visitBeforeLocked(input, inFront)
	if was == "" {
		return
	}

	now := spaceKeyPrefix(input.Display.ID, input.spaceID)
	e.dropStatesLocked(now)

	for _, key := range e.stateKeysLocked() {
		command, ok := strings.CutPrefix(key, was)
		if ok {
			e.keepState(now+command, e.states[key])
		}
	}

	// A layout the user set for this space stays, the configured one included.
	if chosen, ok := e.chosen[before]; ok && !e.picked[input.spaceID] {
		e.chosen[input.spaceID] = chosen
	}

	// This counts as a visit, so nothing adopts over a later choice or reset.
	e.writes++
	e.visits[now] = visit{windows: e.visits[was].windows, at: e.writes}

	e.logger.Debugw("layout state moved to another space", "from", was, "to", now)
}

// visitBeforeLocked finds what input's space was before, as the key of that
// visit and its space, or "" when it finds none. It is the same space on a
// display that no longer shows it, when that visit is the later one. For a
// space with no visit, it is otherwise the latest one that is gone and has more
// than half of its windows here. The caller holds the lock.
func (e *Engine) visitBeforeLocked(input Input, inFront map[uint32]uint64) (string, uint64) {
	own, seen := e.visits[spaceKeyPrefix(input.Display.ID, input.spaceID)]

	// When spaces span displays, each display keeps states of its own for a
	// space. Only a display with none takes the ones of a display that is gone.
	if spans, can := e.desktop.(spanner); can && seen && spans.SpacesSpanDisplays() {
		return "", 0
	}

	was, before := e.latestVisitLocked(func(display uint32, space uint64, held visit) bool {
		return space == input.spaceID && inFront[display] != space && held.at > own.at
	})
	if was != "" || seen || len(e.visits) == 0 {
		return was, before
	}

	lister, can := e.desktop.(spaceLister)
	if !can {
		return "", 0
	}

	spaces, err := lister.SpaceIDs()
	if err != nil {
		e.logger.Debugw("spaces not listed", "err", err)

		return "", 0
	}

	return e.latestVisitLocked(func(_ uint32, space uint64, held visit) bool {
		shared := 0

		for _, win := range input.Windows {
			if slices.Contains(held.windows, win.Number) {
				shared++
			}
		}

		return !slices.Contains(spaces, space) && shared*2 > len(held.windows)
	})
}

// latestVisitLocked is the key and the space of the latest visit that matches,
// or "". The caller holds the lock.
func (e *Engine) latestVisitLocked(
	matches func(display uint32, space uint64, held visit) bool,
) (string, uint64) {
	var (
		latest string
		newest uint64
		sid    uint64
	)

	for key, held := range e.visits {
		display, space, _, ok := splitStateKey(key)
		if ok && held.at > newest && matches(display, space, held) {
			latest, newest, sid = key, held.at, space
		}
	}

	return latest, sid
}

// dropStatesLocked forgets the states whose key starts with prefix, and reports
// how many there were. The caller holds the lock.
func (e *Engine) dropStatesLocked(prefix string) int {
	dropped := 0

	for key := range e.states {
		if strings.HasPrefix(key, prefix) {
			delete(e.states, key)
			delete(e.writtenAt, key)

			dropped++
		}
	}

	return dropped
}
