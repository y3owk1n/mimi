package action

import (
	"github.com/y3owk1n/mimi/internal/geometry"
)

// WindowID identifies one window on the desktop for as long as the desktop
// that handed it out keeps it. It is opaque on purpose: an action may pass one
// back to the desktop it came from and compare two of them, and nothing else.
type WindowID uint64

// Window is a window as the actions see it — plain data, with no native
// reference and so no lifetime of its own. The desktop that enumerated it owns
// whatever handle stands behind the id.
type Window struct {
	// ID names the window in later calls to the desktop it came from.
	ID WindowID
	// PID is the process ID of the application the window belongs to, which is
	// how one application's windows are told from another's.
	PID int
	// Number is the window server's number for the window: stable for the
	// window's lifetime and the same however the window was reached, which is
	// how a window found one way is recognized when found another. It is 0
	// when the desktop cannot read it.
	Number uint32
	// Order is where the window sits in the stacking order, 0 for the one in
	// front and counting back from there, among the windows this listing
	// reports. The window server lists windows front to back and the listing
	// is then sorted by position, so this is read off the listing before that
	// sort and is the only record of it left.
	Order int
	// OnTop is whether the window stays over the normal ones, as a browser's
	// picture in picture video does.
	OnTop bool
}

// AppWindow is one window of an application as the window server lists it:
// its number, and the 1-based index of the space it is on, or 0 when it is on
// every space or none. It carries no handle: a window on another space cannot
// be driven until that space is in front, which is what RaiseWindow needs.
type AppWindow struct {
	Number     uint32
	SpaceIndex int
}

// MinimizedWindow is one window in the Dock, as the desktop lists it.
type MinimizedWindow struct {
	PID    int
	Number uint32
	Title  string
}

// AppInfo describes the application behind a pid as the queries report it:
// its localized name and its bundle identifier, either "" when macOS does not
// report it.
type AppInfo struct {
	Name     string
	BundleID string
}

// Space is one Mission Control space as the desktop lists it: which space it
// is, the display it belongs to, whether it is a full-screen application
// space, and whether it is the one in front on its display. The display is 0
// when displays share their spaces.
type Space struct {
	ID         uint64
	DisplayID  uint32
	FullScreen bool
	Visible    bool
}

// Display is one connected display as the actions see it: an identifier to
// hand back to the desktop, and its frames in screen coordinates.
type Display struct {
	// ID names the display in later calls to the desktop it came from.
	ID uint32
	// Frame is the whole display, in screen (y-up) coordinates.
	Frame geometry.Rect
	// Visible is the frame less the menu bar and the Dock, in the same
	// coordinates: the area a window is placed within.
	Visible geometry.Rect
}

// Desktop is everything the actions need from macOS: the permission to drive
// it, the windows on it, the screens under them, and the Mission Control
// spaces beside it.
//
// Windows cross this boundary as values rather than handles, which keeps the
// native reference — and its release — on the desktop's side of it.
type Desktop interface {
	// EnsureAccessible reports whether the actions may drive this desktop at
	// all, returning an error describing what is missing when they may not.
	// It is checked per action rather than once at startup, because the
	// permission behind it can be revoked while mimi runs.
	EnsureAccessible() error

	// FocusableWindows lists the focusable windows on the active space, in the
	// order focus cycles through them, along with the 0-based index of the
	// focused window — or -1 when no window in the list holds focus.
	FocusableWindows() ([]Window, int, error)

	// KnownWindows is what the last FocusableWindows call reported, in the
	// same order, when it was recent enough to still trust, else nil. An
	// action that names its windows by number can find them here without
	// asking every application again: an enumeration is a round trip into
	// each one, and an application just activated answers late.
	KnownWindows() []Window

	// WindowFrame reads one window's frame, in window coordinates. It is its
	// own call rather than part of the enumeration because reading a frame
	// costs a round trip to the owning application, and the cycling path never
	// needs one.
	WindowFrame(id WindowID) (geometry.Rect, error)

	// WindowTitle reads one window's title, "" when it has none. Like
	// WindowFrame it is its own call: it costs a round trip to the owning
	// application, and only the window listing needs it.
	WindowTitle(id WindowID) (string, error)

	// ApplicationInfo describes the running application with the given pid,
	// reporting an error when no application has it.
	ApplicationInfo(pid int) (AppInfo, error)

	// ActivateWindow raises a window's application and gives the window
	// keyboard focus.
	ActivateWindow(id WindowID) error

	// DropWaitingFocus stops an ActivateWindow or RaiseWindow that still waits
	// for its application, before its next call into it.
	DropWaitingFocus()

	// FrontmostWindow is the window in front, which is the one the window
	// actions that take no window act on. It reports an error when there is
	// none.
	FrontmostWindow() (Window, error)

	// FrontWindow is the window in front in the window server's order, by pid
	// and number, with its frame. It asks an application only when that one is
	// in front with a window on top, and waits up to 100 ms for each answer. The
	// Window has no ID. FrontWindow reports an error when no window is in front.
	FrontWindow() (Window, geometry.Rect, error)

	// SetWindowFrame moves and resizes one window.
	SetWindowFrame(id WindowID, frame geometry.Rect) error

	// FrameUnanswered reports whether a window's application did not answer
	// the last frame write in time. It can still apply that frame.
	FrameUnanswered(id WindowID) bool

	// CloseWindow presses a window's close button. The application decides
	// what follows. It may ask to save, or keep the window open.
	CloseWindow(id WindowID) error

	// SetWindowMinimized minimizes a window to the Dock, or restores it.
	SetWindowMinimized(id WindowID, minimized bool) error

	// WindowFullScreen reports whether a window is in native full screen.
	WindowFullScreen(id WindowID) (bool, error)

	// SetWindowFullScreen puts a window into native full screen, or takes
	// it out.
	SetWindowFullScreen(id WindowID, fullScreen bool) error

	// ScreenAt describes the screen the given window frame sits on, including
	// the system's tiled-window margin settings, which are part of what the
	// geometry resizes against. It stands on several reads, and names the one
	// that failed in its error, so callers pass that error on unwrapped.
	ScreenAt(window geometry.Rect) (geometry.Screen, error)

	// Displays lists every connected display, in no particular order; the
	// actions order them themselves.
	Displays() ([]Display, error)

	// ActivateDisplay makes a display the active one for the menu bar and
	// event routing, which is what a window landing on it expects.
	ActivateDisplay(id uint32)

	// FindApplication resolves a bundle identifier or an application name to
	// the pid of the running application it names, reporting an error when
	// nothing running matches.
	FindApplication(query string) (int, error)

	// ApplicationWindows lists an application's real windows on every space,
	// front to back, which is most recently used first. Minimized and
	// auxiliary windows are left out.
	ApplicationWindows(pid int) ([]AppWindow, error)

	// MinimizedWindows lists every window in the Dock, of every regular
	// application.
	MinimizedWindows() ([]MinimizedWindow, error)

	// UnminimizeWindow restores one of an application's windows from the
	// Dock, by number, and brings it to the front.
	UnminimizeWindow(pid int, number uint32) error

	// RaiseWindow brings one of an application's windows to the front by
	// number. It works for a window on the active space and reports an
	// error for one that is not: the caller switches first.
	RaiseWindow(pid int, number uint32) error

	// ReopenApplication reopens an application as a Dock click would. An
	// application with no window opens one and comes to the front.
	ReopenApplication(pid int) error

	// HideApplication hides an application, as Command-H does.
	HideApplication(pid int) error

	// ShowOnEverySpace puts an application's windows on every space of their
	// display, and the ones it opens later too.
	ShowOnEverySpace(pid int) error

	// MissionControlActive reports whether Mission Control or App Expose is
	// open, which is the state the space actions refuse to run in.
	MissionControlActive() bool

	// SpaceCount is how many Mission Control spaces exist, or 0 when they
	// cannot be enumerated.
	SpaceCount() int

	// ActiveSpaceIndex is the 1-based index of the space in front.
	ActiveSpaceIndex() (int, error)

	// ActiveSpaces is the 1-based index of the space in front on every
	// connected display, keyed by display id. With displays sharing one
	// space every entry is the same index.
	ActiveSpaces() (map[uint32]int, error)

	// ActiveSpaceIDs is the window server's own identifier for the space in
	// front on every connected display, keyed by display id, leaving out a
	// display whose space cannot be resolved. ActiveSpaces reports where a
	// space sits in Mission Control. This reports which space it is. Adding
	// or removing a space changes the first number and not the second, so a
	// caller that remembers something about a space keys it by this one.
	ActiveSpaceIDs() (map[uint32]uint64, error)

	// RecentSpaceID is the window server's identifier for the space you
	// were on before the last switch, or 0 when none has been seen. The bool
	// is false when this process does not watch space changes, which only
	// the daemon does.
	RecentSpaceID() (uint64, bool)

	// SpaceSwitchCount is how many times the space you are on has changed
	// since the daemon started watching. It stays 0 in a process that does
	// not watch space changes.
	SpaceSwitchCount() uint64

	// FullScreenDisplays is the set of connected displays, by id, whose
	// space in front is a full-screen application space. macOS lays that
	// space out itself, for one window or a split-view pair.
	FullScreenDisplays() (map[uint32]bool, error)

	// Spaces lists every Mission Control space in the order the space
	// actions count them, display by display, or an error when they cannot
	// be enumerated.
	Spaces() ([]Space, error)

	// WindowSpaceID is the window server's identifier for the one space a
	// window is on, or 0 when it is on every space or on none.
	WindowSpaceID(number uint32) uint64

	// WindowOwnerPID is the pid of the application that owns the window with
	// this number, on any space, or 0 when no window has it.
	WindowOwnerPID(number uint32) int

	// WindowsOnSpace lists the real, unminimized windows on one space by
	// number, front to back.
	WindowsOnSpace(id uint64) []uint32

	// FocusSpace switches to the Mission Control space at the given 1-based
	// index, which the caller has already checked against SpaceCount.
	FocusSpace(index int) error

	// MoveWindowNumberToSpace moves one window, by number, to the Mission
	// Control space at the given 1-based index, which the caller has already
	// checked against SpaceCount. It reaches a window on any space. With
	// follow set the display may already show that space on return.
	MoveWindowNumberToSpace(number uint32, index int, follow bool) error

	// MoveApplicationToSpace moves every window of application pid, on any
	// space and minimized ones included, to the Mission Control space at the
	// given 1-based index, which the caller has already checked against
	// SpaceCount. The display stays where it is.
	MoveApplicationToSpace(pid int, index int) error

	// MoveWindowToSpace moves the frontmost window to the Mission Control
	// space at the given 1-based index, which the caller has already checked
	// against SpaceCount, and reports the window it moved. The window's ID is
	// not meaningful afterwards: the window has left the active space, so
	// only its PID and Number identify it, and those are what RaiseWindow
	// takes once that space is in front. With follow set the display may
	// already show that space on return.
	MoveWindowToSpace(index int, follow bool) (Window, error)

	// RefreshWorkspaceTitle brings any on-screen UI for the active space (the
	// systray's title, on the desktop macOS itself runs) up to date after a
	// space change. It is a no-op wherever there is nothing on screen to
	// update, so every caller of FocusSpace or MoveWindowToSpace may call it
	// unconditionally on success.
	RefreshWorkspaceTitle()
}
