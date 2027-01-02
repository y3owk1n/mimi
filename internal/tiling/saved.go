package tiling

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// savedState is one layout's state as the file holds it, under its state key.
type savedState struct {
	Key   string          `json:"key"`
	State json.RawMessage `json:"state"`
}

// savedVisit is one visit as the file holds it, under its key.
type savedVisit struct {
	Key     string   `json:"key"`
	Windows []uint32 `json:"windows"`
}

// saved is what the engine keeps in a file, so that a restart of the daemon
// loses none of it.
type saved struct {
	// Session is the login the rest belongs to. The window server numbers the
	// windows and spaces anew for the next one.
	Session string `json:"session"`
	// States is in the order the layouts wrote them, oldest first.
	States []savedState `json:"states"`
	// Visits is in the order the passes ran, oldest first.
	Visits    []savedVisit `json:"visits"`
	Unmanaged []uint32     `json:"unmanaged"`
	// Chosen is the layouts the user switched spaces to, and ChosenFor the
	// layouts of the config at that time.
	Chosen    map[uint64]string `json:"chosen"`
	ChosenFor string            `json:"chosenFor"`
	// Picked is the spaces whose layout the user set, also to default.
	Picked []uint64 `json:"picked"`
}

// Remember reads what an earlier daemon saved in the file at path, and saves
// there after each change from now on. It ignores a file from another login
// than session. Call it before the first Update. Without it, or with no
// session, the engine saves nothing.
func (e *Engine) Remember(path, session string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if session == "" {
		e.logger.Warn("layouts will not survive a restart, macOS did not name the login session")

		return
	}

	e.savePath, e.session = path, session

	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}

	var held saved
	if err == nil {
		err = json.Unmarshal(data, &held)
	}

	if err != nil {
		e.logger.Warnw("saved layouts not read, starting without them", "err", err)

		return
	}

	if held.Session != session {
		return
	}

	for _, state := range held.States {
		e.keepState(state.Key, state.State)
	}

	for _, at := range held.Visits {
		e.writes++
		e.visits[at.Key] = visit{windows: at.Windows, at: e.writes}
	}

	for _, number := range held.Unmanaged {
		e.unmanaged[number] = true
	}

	for _, space := range held.Picked {
		e.picked[space] = true
	}

	e.chosen, e.chosenFor = held.Chosen, held.ChosenFor
	e.lastSaved = data

	e.logger.Infow("layouts restored", "states", len(held.States), "switched", len(held.Chosen))
}

// saveLocked writes the file again when what it holds has changed. A failed
// write costs the next daemon the change and nothing else. The caller holds the
// lock.
func (e *Engine) saveLocked() {
	if e.savePath == "" {
		return
	}

	data, err := json.Marshal(e.savedLocked())
	if err == nil && bytes.Equal(data, e.lastSaved) {
		return
	}

	if err == nil {
		err = replaceFile(e.savePath, data)
	}

	if err != nil {
		e.logger.Warnw("layouts not saved", "err", err)

		return
	}

	e.lastSaved = data
}

// savedLocked is what the file should hold now. The caller holds the lock.
func (e *Engine) savedLocked() saved {
	held := saved{
		Session:   e.session,
		States:    make([]savedState, 0, len(e.states)),
		Visits:    make([]savedVisit, 0, len(e.visits)),
		Unmanaged: make([]uint32, 0, len(e.unmanaged)),
		Chosen:    e.chosen,
		ChosenFor: e.chosenFor,
		Picked:    slices.Sorted(maps.Keys(e.picked)),
	}

	for _, key := range e.stateKeysLocked() {
		held.States = append(held.States, savedState{Key: key, State: e.states[key]})
	}

	for key, at := range e.visits {
		held.Visits = append(held.Visits, savedVisit{Key: key, Windows: at.windows})
	}

	slices.SortFunc(held.Visits, func(left, right savedVisit) int {
		return cmp.Compare(e.visits[left.Key].at, e.visits[right.Key].at)
	})

	for number := range e.unmanaged {
		held.Unmanaged = append(held.Unmanaged, number)
	}

	slices.Sort(held.Unmanaged)

	return held
}

// stateKeysLocked is the key of every state, the one written longest ago first.
// The caller holds the lock.
func (e *Engine) stateKeysLocked() []string {
	return slices.SortedFunc(maps.Keys(e.states), func(left, right string) int {
		return cmp.Compare(e.writtenAt[left], e.writtenAt[right])
	})
}

// replaceFile writes data to path in one step, so a daemon that stops halfway
// leaves the old file. Only the user can read it, because a layout may keep
// window titles in its state.
func replaceFile(path string, data []byte) error {
	err := os.MkdirAll(filepath.Dir(path), 0o755) //nolint:mnd
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeActionFailed, "failed to create the directory")
	}

	// CreateTemp makes a new file that only the user can read, and follows no
	// link another user left in a shared directory.
	next, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeActionFailed, "failed to create the next file")
	}

	_, err = next.Write(data)

	err = errors.Join(err, next.Close())
	if err == nil {
		err = os.Rename(next.Name(), path)
	}

	if err != nil {
		_ = os.Remove(next.Name())

		return derrors.Wrapf(err, derrors.CodeActionFailed, "failed to replace the layouts")
	}

	return nil
}
