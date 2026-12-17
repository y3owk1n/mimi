package native

/*
#include <stdlib.h>
#include "mimi.h"
*/
import "C"

import (
	"sync"
	"unsafe"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// FocusSpace focuses the Mission Control space at the given 1-based index.
//
// The index is expected to name a space that exists — the range check is the
// caller's, made once above this package rather than once per entry point.
func FocusSpace(index int) error {
	sid := uint64(C.MimiMissionControlSpaceID(C.int(index)))
	if sid == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to resolve Mission Control space at index %d",
			index,
		)
	}

	did := uint32(C.MimiSpaceDisplayID(C.uint64_t(sid)))
	if did == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to resolve display for Mission Control space at index %d",
			index,
		)
	}

	// A jump of several spaces swipes through each space between, and macOS
	// reports every one. The history ignores those reports and records only
	// the space the switch ends on.
	history.hold()
	defer func() {
		history.release()
		noteActiveSpace()
	}()

	switch C.MimiFocusSpaceUsingGesture(C.uint32_t(did), C.uint64_t(sid)) {
	case 0:
		return derrors.New(derrors.CodeActionFailed, "failed to focus Mission Control space")
	case C.kMimiSpaceGestureUnresolved:
		return unresolvedSpaceError(index)
	}

	// The gesture reports that it was posted, not that the Dock took it.
	// Reading the space in front back is what shows a dropped swipe.
	inFront := func() uint64 { return uint64(C.MimiDisplayActiveSpaceID(C.uint32_t(did))) }
	if !awaitSpace(inFront, sid) {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"space %d did not come in front within %s, the display is still on space %d",
			index,
			spaceSettleTimeout,
			SpaceIndexes()[inFront()],
		)
	}

	return nil
}

// unresolvedSpaceError reports a switch that posted no swipe, because mimi
// could not find the space in front and the target among one display's
// spaces.
func unresolvedSpaceError(index int) error {
	hint := ""
	if C.MimiSpacesSpanDisplays() != 0 {
		hint = ", and Displays have separate Spaces is off in System Settings, Desktop & Dock"
	}

	return derrors.Newf(
		derrors.CodeActionFailed,
		"could not count the swipes from the space in front to space %d%s",
		index,
		hint,
	)
}

// CursorDisplayID is the display the pointer is on, 0 when none.
func CursorDisplayID() uint32 {
	return uint32(C.MimiCursorDisplayID())
}

// SpaceCount returns the total number of Mission Control spaces.
func SpaceCount() int {
	return int(C.MimiCountMissionControlSpaces())
}

// ActiveSpaceIndex returns the 1-based index of the space you are on, the one
// in front on the display with keyboard focus. The cursor may be on another
// display.
func ActiveSpaceIndex() (int, error) {
	count := SpaceCount()
	if count == 0 {
		return 0, derrors.New(
			derrors.CodeActionFailed,
			"failed to enumerate Mission Control spaces",
		)
	}

	activeID := uint64(C.MimiActiveSpaceID())
	if activeID == 0 {
		return 0, derrors.New(derrors.CodeActionFailed, "failed to resolve active space ID")
	}

	for i := 1; i <= count; i++ {
		sid := uint64(C.MimiMissionControlSpaceID(C.int(i)))
		if sid == activeID {
			return i, nil
		}
	}

	return 0, derrors.New(derrors.CodeActionFailed, "active space not found in space enumeration")
}

// ActiveSpaceIndexes reports the 1-based Mission Control index of the space
// in front on each of the given displays, leaving out a display whose space
// cannot be resolved.
func ActiveSpaceIndexes(displayIDs []uint32) map[uint32]int {
	indexes := SpaceIndexes()
	active := make(map[uint32]int, len(displayIDs))

	for _, did := range displayIDs {
		sid := uint64(C.MimiDisplayActiveSpaceID(C.uint32_t(did)))
		if index, ok := indexes[sid]; ok {
			active[did] = index
		}
	}

	return active
}

// ActiveSpaceIDs reports the window server's own identifier for the space in
// front on each of the given displays, leaving out a display whose space
// cannot be resolved.
//
// The window server assigns the identifier when the space is created and
// never changes it. ActiveSpaceIndexes reports where that space sits in
// Mission Control instead, which is the number a user counts. A caller that
// remembers something about a space keys it by the identifier, because adding
// or removing a space changes the index of every space after it.
func ActiveSpaceIDs(displayIDs []uint32) map[uint32]uint64 {
	active := make(map[uint32]uint64, len(displayIDs))

	for _, did := range displayIDs {
		sid := uint64(C.MimiDisplayActiveSpaceID(C.uint32_t(did)))
		if sid != 0 {
			active[did] = sid
		}
	}

	return active
}

// FullScreenDisplays reports which of the given displays show a full-screen
// application space in front. macOS lays that window out itself, so nothing
// else should move it.
func FullScreenDisplays(displayIDs []uint32) map[uint32]bool {
	fullScreen := make(map[uint32]bool, len(displayIDs))

	for _, did := range displayIDs {
		if C.MimiDisplaySpaceIsFullScreen(C.uint32_t(did)) != 0 {
			fullScreen[did] = true
		}
	}

	return fullScreen
}

// MoveWindowToSpace moves the frontmost window to the space at the given
// 1-based index and returns the pid and window number of the window it moved,
// which is what a caller that follows the window needs to raise it again once
// the destination space is in front. The number is 0 when the window server
// reports none.
//
// With follow set the display may already show that space on return, since
// a move on macOS 27.3 can switch to it. Without follow the display ends on
// the space it was on.
//
// As with FocusSpace, the index is expected to name a space that exists.
func MoveWindowToSpace(index int, follow bool) (int, uint32, error) {
	sid := uint64(C.MimiMissionControlSpaceID(C.int(index)))
	if sid == 0 {
		return 0, 0, derrors.Newf(
			derrors.CodeActionFailed,
			"failed to resolve Mission Control space at index %d",
			index,
		)
	}

	frontmost := FrontmostWindow()
	if frontmost == nil {
		return 0, 0, derrors.New(
			derrors.CodeActionFailed,
			"no active window found to move",
		)
	}

	defer frontmost.Release()

	// Read the identity before the move: once the window leaves the active
	// space its application stops listing it through Accessibility.
	pid, err := frontmost.PID()
	if err != nil {
		return 0, 0, err
	}

	number := frontmost.Number()

	history.hold()
	stay := stayFlag(follow)
	moved := C.MimiMoveWindowToSpace(frontmost.ref, C.uint64_t(sid), stay) //nolint:nlreturn
	history.release()
	noteActiveSpace()

	switch moved {
	case C.MimiMoveFailed:
		return 0, 0, derrors.New(derrors.CodeActionFailed, "failed to move window to space")
	case C.MimiMoveDisplayNotBack:
		return 0, 0, displayNotBackError(index)
	}

	targetDid := uint32(C.MimiSpaceDisplayID(C.uint64_t(sid)))
	if targetDid != 0 && targetDid != uint32(C.MimiCursorDisplayID()) {
		C.MimiActivateDisplay(C.uint32_t(targetDid))
	}

	return pid, number, nil
}

// MoveWindowNumberToSpace moves a window to the space at the given 1-based
// index by its window server number, which reaches a window on any space,
// where MoveWindowToSpace reaches the frontmost through Accessibility. Follow
// works as it does there.
func MoveWindowNumberToSpace(number uint32, index int, follow bool) error {
	sid := uint64(C.MimiMissionControlSpaceID(C.int(index)))
	if sid == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to resolve Mission Control space at index %d",
			index,
		)
	}

	history.hold()
	result := C.MimiMoveWindowNumberToSpace(C.uint32_t(number), C.uint64_t(sid), stayFlag(follow))
	history.release()
	noteActiveSpace()

	switch result {
	case C.MimiMoveFailed:
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to move window %d to space %d",
			number,
			index,
		)
	case C.MimiMoveDisplayNotBack:
		return displayNotBackError(index)
	}

	return nil
}

// displayNotBackError reports a move without follow that left the display
// on the destination.
func displayNotBackError(index int) error {
	return derrors.Newf(
		derrors.CodeActionFailed,
		"the window is on space %d, but the display did not come back from it",
		index,
	)
}

// MoveApplicationToSpace moves every window of application pid to the space
// at index, minimized ones and ones on other spaces included. macOS moves
// them at once and the display stays where it is.
func MoveApplicationToSpace(pid int, index int) error {
	sid := uint64(C.MimiMissionControlSpaceID(C.int(index)))
	if sid == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to resolve Mission Control space at index %d",
			index,
		)
	}

	if C.MimiMoveApplicationToSpace(C.int(pid), C.uint64_t(sid)) == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to move application %d to space %d",
			pid,
			index,
		)
	}

	return nil
}

// stayFlag tells a move whether the display may stay on the target space. A
// move that switches spaces to carry the window returns to the start without
// it.
func stayFlag(follow bool) C.int {
	if follow {
		return 1
	}

	return 0
}

// EndDockWindowCarry makes the Dock let go of a window it holds for a move.
// A move that died midway leaves the Dock dropping every space swipe until
// then.
func EndDockWindowCarry() {
	C.MimiEndDockWindowCarry()
}

// Space is one Mission Control space as the window server lists it: its
// identifier, the display it belongs to, whether it is a full-screen
// application space, and whether it is the one in front on its display.
type Space struct {
	ID         uint64
	DisplayID  uint32
	FullScreen bool
	Current    bool
}

// Spaces lists every Mission Control space in Mission Control order, display
// by display, or nothing when they cannot be enumerated.
func Spaces() []Space {
	var count C.int

	rows := C.MimiCopySpaces(&count)
	if rows == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(rows)) //nolint:nlreturn

	values := unsafe.Slice(rows, int(count))
	spaces := make([]Space, int(count))

	for index, row := range values {
		spaces[index] = Space{
			ID:         uint64(row.id),
			DisplayID:  uint32(row.display),
			FullScreen: row.fullScreen != 0,
			Current:    row.current != 0,
		}
	}

	return spaces
}

// WindowSpaceID is the window server's identifier for the one space a window
// is on, or 0 when it is on every space or on none.
func WindowSpaceID(number uint32) uint64 {
	return uint64(C.MimiSpaceForWindowNumber(C.uint32_t(number)))
}

// WindowOwnerPID is the pid of the application that owns the window with
// this number, on any space, or 0 when no window has it.
func WindowOwnerPID(number uint32) int {
	return int(C.MimiWindowOwnerPID(C.uint32_t(number)))
}

// WindowsOnSpace lists the real, unminimized windows on one space by number,
// in theorder, front to back.
func WindowsOnSpace(id uint64) []uint32 {
	var count C.int

	rows := C.MimiCopyRealWindowNumbersOnSpace(C.uint64_t(id), &count)
	if rows == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(rows)) //nolint:nlreturn

	values := unsafe.Slice(rows, int(count))
	numbers := make([]uint32, int(count))

	for index, row := range values {
		numbers[index] = uint32(row)
	}

	return numbers
}

// spaceHistory is what space recent reads: the space you are on and the one
// you were on before. Every space change and every move of keyboard focus to
// another display updates it. Only the daemon watches for either, so watching
// is false in any other process, such as a one-shot CLI.
type spaceHistory struct {
	mu       sync.Mutex
	current  uint64
	recent   uint64
	switches uint64
	watching bool
	held     bool
}

// history is this process's space history.
//
//nolint:gochecknoglobals // one desktop per process
var history spaceHistory

// start begins the history at sid, the space you are on now, with nothing to
// go back to yet.
func (h *spaceHistory) start(sid uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.current = sid
	h.watching = true
}

// note makes sid the current space and the old current space the recent one.
// It ignores sid when it is already current, because macOS can report one
// switch twice. A switch to a space on another display posts both a display
// change and a space change.
func (h *spaceHistory) note(sid uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.held || sid == 0 || sid == h.current {
		return
	}

	h.recent, h.current = h.current, sid
	h.switches++
}

// switchCount is how many times note has moved the history along.
func (h *spaceHistory) switchCount() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.switches
}

// hold makes note ignore every space until release, for the length of a
// switch mimi makes itself.
func (h *spaceHistory) hold() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.held = true
}

// release ends hold.
func (h *spaceHistory) release() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.held = false
}

// last is the space you were on before the last switch, or 0 when none has
// been seen, and whether this history is watching at all.
func (h *spaceHistory) last() (uint64, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.recent, h.watching
}

// RecentSpaceID is the space you were on before the last switch, or 0 when
// none has been seen. The bool is false when this process does not watch
// space changes, which only the daemon does.
func RecentSpaceID() (uint64, bool) {
	return history.last()
}

// SpaceSwitchCount is how many times the space you are on has changed since
// the daemon started watching. It stays 0 in any other process.
func SpaceSwitchCount() uint64 {
	return history.switchCount()
}

// watchSpaces starts the history at the space you are on now.
func watchSpaces() {
	history.start(uint64(C.MimiActiveSpaceID()))
}

// noteActiveSpace records the space you are on.
func noteActiveSpace() {
	history.note(uint64(C.MimiActiveSpaceID()))
}
