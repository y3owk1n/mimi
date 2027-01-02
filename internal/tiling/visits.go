package tiling

import (
	"slices"
	"strings"

	"github.com/y3owk1n/mimi/internal/action"
)

// spaceLister is a Desktop that can list every space by the window server's
// identifier, the ones not in front included.
type spaceLister interface {
	SpaceIDs() ([]uint64, error)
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

// adoptLocked gives a space that no pass has visited the states and the layout
// it had before. macOS gives a display another identifier when it connects
// again. It also makes a new first space for the display, and moves the other
// spaces back from the displays that held them. The caller holds the lock.
func (e *Engine) adoptLocked(input Input, displays []action.DisplayEntry) {
	now := spaceKeyPrefix(input.Display.ID, input.spaceID)
	if _, seen := e.visits[now]; seen || input.spaceID == 0 {
		return
	}

	was, before := e.visitBeforeLocked(input, displays)
	if was == "" {
		return
	}

	for _, key := range e.stateKeysLocked() {
		command, ok := strings.CutPrefix(key, was)
		if !ok {
			continue
		}

		if _, held := e.states[now+command]; !held {
			e.keepState(now+command, e.states[key])
		}
	}

	if chosen, ok := e.chosen[before]; ok {
		e.chosen[input.spaceID] = chosen
	}

	e.logger.Debugw("layout state moved to another space", "from", was, "to", now)
}

// visitBeforeLocked finds what input's space was before, as the key of that
// visit and its space, or "" when it finds none. It is the same space on a
// display that is gone. Otherwise it is a space that is gone, with more than
// half of its windows here. The caller holds the lock.
func (e *Engine) visitBeforeLocked(input Input, displays []action.DisplayEntry) (string, uint64) {
	lister, can := e.desktop.(spaceLister)
	if !can || len(e.visits) == 0 {
		return "", 0
	}

	spaces, err := lister.SpaceIDs()
	if err != nil {
		e.logger.Debugw("spaces not listed", "err", err)

		return "", 0
	}

	var (
		best      string
		bestSpace uint64
		// bestRank puts the same space first, then the one with the most
		// windows in common, then the latest visit.
		bestRank []uint64
	)

	for key, held := range e.visits {
		display, space, _, ok := splitStateKey(key)
		if !ok {
			continue
		}

		connected := slices.ContainsFunc(displays, func(d action.DisplayEntry) bool {
			return d.ID == display
		})
		same := space == input.spaceID && !connected

		shared := uint64(0)

		for _, win := range input.Windows {
			if slices.Contains(held.windows, win.Number) {
				shared++
			}
		}

		if !same && (slices.Contains(spaces, space) || shared*2 <= uint64(len(held.windows))) {
			continue
		}

		rank := []uint64{0, shared, held.at}
		if same {
			rank[0] = 1
		}

		if slices.Compare(rank, bestRank) > 0 {
			best, bestSpace, bestRank = key, space, rank
		}
	}

	return best, bestSpace
}
