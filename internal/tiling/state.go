package tiling

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// SpaceState is what the engine remembers for one display and one space: the
// state the layout last returned there, and enough about the space to say
// which one it is.
//
// DisplayID and SpaceID name the space the way the engine files it. Display and
// Space are the same two as the user counts them at the time of the read, which
// is what the layout was told. Both are reported because only the first pair is
// an identity and only the second is recognizable.
type SpaceState struct {
	// Display is the display as every command counts it, or 0 when it is not
	// connected now. DisplayID is the window server's own identifier for it.
	Display   int    `json:"display"`
	DisplayID uint32 `json:"displayId"`
	SpaceID   uint64 `json:"spaceId"`
	// Space is 0 when that space is not in front on any display now, which
	// is every space but the ones the user is looking at.
	Space int `json:"space"`
	// Layout is the program the state belongs to, as [tiling] names it.
	Layout string          `json:"layout"`
	State  json.RawMessage `json:"state"`
}

// State is everything the engine remembers. Spaces is one entry per display
// and space it has run a layout for, ordered by display and then by space so
// that two reads of an unchanged desktop print the same bytes.
//
// This is a read of the daemon's own memory rather than of the desktop, which
// is why it is not a query and why a CLI with no daemon to ask has nothing to
// report.
type State struct {
	Spaces []SpaceState `json:"spaces"`
	// Unmanaged is every window the layout said it is leaving alone, by
	// number. The engine keeps one set for the desktop rather than one per
	// space, because a window number names a window wherever it is.
	Unmanaged []uint32 `json:"unmanaged"`
	// MinSizes is the smallest size each window has been seen to accept,
	// by number, for the windows the engine has asked for less and watched
	// refuse. Absent when it has learned none.
	MinSizes map[uint32]action.MinSize `json:"minSizes,omitempty"`
	// AppMinSizes is the largest minimum any window of an application has
	// shown, by bundle identifier: what a new window of that application
	// is handed before it has refused anything itself. Absent when none.
	AppMinSizes map[string]action.MinSize `json:"appMinSizes,omitempty"`
}

// State is what the engine is holding right now.
func (e *Engine) State() State {
	e.mu.Lock()
	defer e.mu.Unlock()

	held := State{
		Spaces:    make([]SpaceState, 0, len(e.states)),
		Unmanaged: make([]uint32, 0, len(e.unmanaged)),
	}

	inFront := e.spacesInFront()
	indexes := e.displayIndexes()

	for key, state := range e.states {
		display, sid, command, ok := splitStateKey(key)
		if !ok {
			continue
		}

		held.Spaces = append(held.Spaces, SpaceState{
			Display:   indexes[display],
			DisplayID: display,
			SpaceID:   sid,
			Space:     inFront[sid],
			Layout:    command,
			State:     state,
		})
	}

	slices.SortFunc(held.Spaces, func(left, right SpaceState) int {
		if left.DisplayID != right.DisplayID {
			return cmp.Compare(left.DisplayID, right.DisplayID)
		}

		if left.SpaceID != right.SpaceID {
			return cmp.Compare(left.SpaceID, right.SpaceID)
		}

		return cmp.Compare(left.Layout, right.Layout)
	})

	if len(e.minSizes) > 0 {
		held.MinSizes = maps.Clone(e.minSizes)
	}

	if len(e.appMinSizes) > 0 {
		held.AppMinSizes = maps.Clone(e.appMinSizes)
	}

	for number := range e.unmanaged {
		held.Unmanaged = append(held.Unmanaged, number)
	}

	slices.Sort(held.Unmanaged)

	return held
}

// Reset forgets what the layout returned for the space in front on every
// display, and which windows float there, so the next pass there starts from
// null. It reports how many entries it dropped. With all set it forgets every
// space instead.
//
// This is the way out of a layout that has tied its own state in a knot.
// Without it the only way was restarting the daemon, which threw away every
// display's state rather than the one that had gone wrong.
func (e *Engine) Reset(all bool) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	// A minimum is a window's rather than a space's, and a wrong one is
	// as much a knot as a wrong state, so any reset forgets them all, the
	// applications' included, and the store with them.
	clear(e.minSizes)
	clear(e.appMinSizes)
	e.saveMinSizes()

	if all {
		dropped := len(e.states)

		clear(e.states)
		clear(e.writtenAt)
		clear(e.unmanaged)

		return dropped, nil
	}

	ids, err := e.desktop.ActiveSpaceIDs()
	if err != nil {
		return 0, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to resolve which space to reset",
		)
	}

	// The space in front may have changed since the last pass.
	inFront, err := e.readWindows(e.titles)
	if err != nil {
		return 0, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to read the windows of the space to reset",
		)
	}

	for _, win := range inFront.Windows {
		delete(e.unmanaged, win.Number)
	}

	dropped := 0

	for display, sid := range ids {
		prefix := spaceKeyPrefix(display, sid)

		for key := range e.states {
			if !strings.HasPrefix(key, prefix) {
				continue
			}

			delete(e.states, key)
			delete(e.writtenAt, key)

			dropped++
		}
	}

	return dropped, nil
}

// spacesInFront is where each space that is in front on some display sits in
// Mission Control, by identifier. A space that is not in front anywhere is
// absent, and so is every space when the desktop will not say, which costs
// the read those numbers and nothing else. The caller holds the lock.
func (e *Engine) spacesInFront() map[uint64]int {
	ids, err := e.desktop.ActiveSpaceIDs()
	if err != nil {
		return nil
	}

	spaces, err := e.desktop.ActiveSpaces()
	if err != nil {
		return nil
	}

	inFront := make(map[uint64]int, len(ids))
	for display, sid := range ids {
		inFront[sid] = spaces[display]
	}

	return inFront
}

// displayIndexes is each connected display's place as the commands count them,
// by identifier. It is empty when the displays cannot be read.
func (e *Engine) displayIndexes() map[uint32]int {
	displays, err := e.desktop.Displays()
	if err != nil {
		return nil
	}

	indexes := make(map[uint32]int, len(displays))
	for _, display := range displays {
		indexes[display.ID] = display.Index
	}

	return indexes
}

// stateKeyParts is how many parts a state key has: display, space, program.
const stateKeyParts = 3

// splitStateKey reads back the display, the space and the program a state
// key names. The program is a command line and may hold slashes of its own,
// so it is whatever follows the second one.
func splitStateKey(key string) (uint32, uint64, string, bool) {
	parts := strings.SplitN(key, "/", stateKeyParts)
	if len(parts) != stateKeyParts {
		return 0, 0, "", false
	}

	display, err := strconv.ParseUint(parts[0], 10, 32)
	if err != nil {
		return 0, 0, "", false
	}

	sid, err := strconv.ParseUint(parts[1], 10, 64)
	if err != nil {
		return 0, 0, "", false
	}

	return uint32(display), sid, parts[2], true
}

// stateKey names the state for one display, the space in front on it and
// the program that runs there, and reports whether that space could be
// named at all. Keying by program means a space switched to another layout
// starts that layout from null, and finds the old one's state again when
// switched back.
//
// The key names the space by the window server's identifier rather than by
// its place in Mission Control. Adding or removing a space changes the place
// of every space after it, so a key built on the place would hand a layout
// the state it built for another space. A space the window server will not
// identify is named by nothing, and its state is neither kept nor read, so
// two such spaces on one display cannot be given each other's state.
func (e *Engine) stateKey(input Input) (string, bool) {
	if input.spaceID == 0 {
		return "", false
	}

	return stateKeyOf(
		input.Display.ID,
		input.spaceID,
		e.layoutOfLocked(input),
	), true
}

// stateKeyOf is the key naming one display, one space and one program,
// which is the one place the shape of a state key is decided. splitStateKey
// reads it back, and spaceKeyPrefix is the part naming the space alone.
func stateKeyOf(display uint32, spaceID uint64, command string) string {
	return spaceKeyPrefix(display, spaceID) + command
}

// spaceKeyPrefix is the start every state key for one display and space
// shares, whatever program the state belongs to.
func spaceKeyPrefix(display uint32, spaceID uint64) string {
	return fmt.Sprintf("%d/%d/", display, spaceID)
}

// maxKeptStates is how many display-and-space states the engine remembers at
// once. A desktop has a handful of spaces and a few displays at most, so
// ordinary use never reaches the bound. It is here because a user creates and
// destroys spaces over a daemon's lifetime, and nothing else drops the state
// of a space that is gone.
const maxKeptStates = 64

// keepState files what the layout returned for one display and space, making
// room by dropping the state written longest ago when the map is full. The
// caller holds the lock.
func (e *Engine) keepState(key string, state json.RawMessage) {
	e.writes++
	e.states[key] = state
	e.writtenAt[key] = e.writes

	for len(e.states) > maxKeptStates {
		oldest, oldestAt := "", uint64(0)

		for candidate, at := range e.writtenAt {
			if oldest == "" || at < oldestAt {
				oldest, oldestAt = candidate, at
			}
		}

		delete(e.states, oldest)
		delete(e.writtenAt, oldest)
	}
}
