package action

import (
	"cmp"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/geometry"
	"github.com/y3owk1n/mimi/internal/native"
	"github.com/y3owk1n/mimi/internal/permissions"
	"github.com/y3owk1n/mimi/internal/systray"
)

// nativeDesktop is the Desktop macOS itself: the adapter between the actions'
// values and internal/native's handles.
//
// It owns every window reference behind the ids it hands out, by window
// number, for as long as the window server has the window. An application
// is asked for its windows only when the server lists a number the desktop
// has not seen: a round trip into an application waits on its main thread,
// and the one just activated is busy, so a pass that asks every application
// waits on the slowest one. No action above this seam ever holds, or has to
// release, a native reference.
type nativeDesktop struct {
	// mu is held for writing while the window set changes, and for reading
	// while a window is looked up in it. A call into an application runs on a
	// reference of its own, and does not hold mu.
	mu      sync.RWMutex
	lastID  WindowID
	windows map[WindowID]*native.Element
	// entries is what the desktop knows of each window by number.
	entries map[uint32]*windowEntry
	// missing is when an application last failed to list a number the
	// window server has for it, so it is not asked again at once.
	missing map[uint32]missingMark
	// known is the last enumeration, and knownAt when it was taken.
	known   []Window
	knownAt time.Time
	// frames is the frame each window was last read at or written to,
	// as the application reported it, for the windows of the last
	// enumeration. framesMu covers it, since frames are written to several
	// windows at once. It covers titles and asking too.
	framesMu sync.Mutex
	frames   map[WindowID]geometry.Rect
	// unanswered holds the windows whose application did not answer the last
	// frame write in time.
	unanswered map[WindowID]bool
	// titles is the last title each window's application gave for it.
	titles map[WindowID]string
	// asking holds the pid of each application that has not answered a title
	// read yet.
	asking map[int]bool
	// listed is the window server's list by number, taken with the last
	// enumeration. It answers titles when the server names them, without a
	// round trip into the application. WindowFrame and atSize ask the window
	// server for a frame each time, since a window can move after the
	// enumeration took the list.
	listed map[uint32]native.ListedWindow
	// minimized holds what each application last said about its minimized
	// windows.
	minimized minimizedReads
	// askingFront is whether a query still waits for the application in front
	// to name its focused window.
	askingFront atomic.Bool
}

// missingMark records that the application with pid did not list a window when
// it was asked.
type missingMark struct {
	pid   int
	asked time.Time
}

// windowEntry is one window the desktop holds a reference to.
type windowEntry struct {
	id      WindowID
	element *native.Element
	pid     int
	// isWindow is whether it is a real top-level window rather than a sheet
	// or a popup. It never changes.
	isWindow bool
	// isStandard is whether it is a real window and not a palette or a panel.
	isStandard bool
}

// knownWindowsFor is how long an enumeration is trusted by number. Within
// it a window may close, and its write fails, but it does not leave the
// space unnoticed.
const knownWindowsFor = time.Second

// missingFor is how long an application is left alone after it did not
// list a window the window server has for it.
const missingFor = 2 * time.Second

// frontWait is how long the window query waits for the application in front to
// name its focused window.
const frontWait = 100 * time.Millisecond

// titleWait is how long a title read waits when the last title is known. On a
// busy machine a background application can take over a second to answer, and
// every action queued behind the read waits too.
const titleWait = 50 * time.Millisecond

// learning is what a listing does about a window the desktop has not seen.
type learning int

const (
	// learnNothing leaves the window out.
	learnNothing learning = iota
	// learnAlways asks the window's application for it.
	learnAlways
	// learnAndMark asks too, and marks a window the application does not list
	// as missing. It asks for a marked window again only after missingFor.
	learnAndMark
)

// queryDesktop is the desktop the daemon answers its windows query from. It
// shares what the actions and the tiling engine have learned. It asks for a
// window marked missing too, because a window closed and reopened within
// missingFor keeps the mark. It marks no window itself. A query can run before
// an application lists its new window, and the mark would keep that window out
// of the layout.
type queryDesktop struct{ *nativeDesktop }

// FocusableWindows is nativeDesktop's, without the missing marks.
func (d queryDesktop) FocusableWindows() ([]Window, int, error) {
	windows, focused, _ := d.listOnScreen(learnAlways)

	return windows, focused, nil
}

// MinimizedWindows is nativeDesktop's, with the last answer of an application
// too busy to give a new one.
func (d queryDesktop) MinimizedWindows() ([]MinimizedWindow, error) {
	return d.minimized.windows(native.RegularApplicationPIDs()), nil
}

// FrontmostWindow is nativeDesktop's when the application in front answers
// within frontWait. After that it is the first window of that application in
// the window server's order. An action does not use this, since it could then
// close or move a window other than the focused one.
func (d queryDesktop) FrontmostWindow() (Window, error) {
	// The listing refreshes the titles the window server names, which
	// WindowTitle prefers.
	windows, _, _ := d.KnownOnScreen()

	if d.askingFront.CompareAndSwap(false, true) {
		answered := make(chan struct{})

		var (
			window Window
			err    error
		)

		go func() {
			defer close(answered)
			defer d.askingFront.Store(false)

			window, err = d.nativeDesktop.FrontmostWindow()
		}()

		timer := time.NewTimer(frontWait)
		defer timer.Stop()

		select {
		case <-answered:
			return window, err
		case <-timer.C:
		}
	}

	front, _, err := d.FrontWindow()
	if err != nil {
		return Window{}, err
	}

	slices.SortFunc(windows, func(left, right Window) int {
		return cmp.Compare(left.Order, right.Order)
	})

	index := slices.IndexFunc(
		windows,
		func(win Window) bool { return win.PID == front.PID && !win.OnTop },
	)
	if index < 0 {
		return d.nativeDesktop.FrontmostWindow()
	}

	return windows[index], nil
}

// newNativeDesktop returns the Desktop backed by macOS.
func newNativeDesktop() *nativeDesktop {
	return &nativeDesktop{
		windows:    map[WindowID]*native.Element{},
		entries:    map[uint32]*windowEntry{},
		missing:    map[uint32]missingMark{},
		frames:     map[WindowID]geometry.Rect{},
		titles:     map[WindowID]string{},
		unanswered: map[WindowID]bool{},
		asking:     map[int]bool{},
	}
}

// EnsureAccessible reports whether macOS still lets mimi drive the desktop.
func (d *nativeDesktop) EnsureAccessible() error {
	return permissions.FriendlyError(permissions.Check())
}

// FocusableWindows enumerates the focusable windows on the active space:
// the window server's on-screen windows at the ordinary layer owned by a
// regular, visible application, that Accessibility calls windows, and the
// standard windows such an application keeps on top. They are ordered top to
// bottom, then left to right, then by application, and the focused one is the
// frontmost of them. The window server orders its list front to back, and the
// window with keyboard focus is in front of every other application's. A window
// on top counts only when native.FocusedOnTop names it. Asking the
// Accessibility server every time was measured to wait on the application just
// activated.
func (d *nativeDesktop) FocusableWindows() ([]Window, int, error) {
	windows, focused, _ := d.listOnScreen(learnAndMark)

	return windows, focused, nil
}

// KnownOnScreen lists the on-screen windows the desktop has learned already,
// with their frames as the window server lists them, asking no application
// anything: what a preview run at every step of a drag reads, since an
// application being dragged answers Accessibility only when it gets round
// to it. A window not learned yet is left out until the next full listing.
func (d *nativeDesktop) KnownOnScreen() ([]Window, int, map[uint32]geometry.Rect) {
	return d.listOnScreen(learnNothing)
}

// listing indexes a window list by number.
func listing(windows []native.ListedWindow) map[uint32]native.ListedWindow {
	listed := make(map[uint32]native.ListedWindow, len(windows))
	for _, window := range windows {
		listed[window.Number] = window
	}

	return listed
}

// KnownWindows is the last enumeration, when it is recent.
func (d *nativeDesktop) KnownWindows() []Window {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if time.Since(d.knownAt) > knownWindowsFor {
		return nil
	}

	return d.known
}

// FindApplication resolves a bundle identifier or a name to a running pid.
func (d *nativeDesktop) FindApplication(query string) (int, error) {
	return native.FindApplication(query)
}

// ApplicationWindows lists an application's real windows on every space,
// front to back, with each space id resolved to its Mission Control index.
func (d *nativeDesktop) ApplicationWindows(pid int) ([]AppWindow, error) {
	found, err := native.ApplicationWindows(pid)
	if err != nil {
		return nil, err
	}

	indexes := native.SpaceIndexes()
	windows := make([]AppWindow, len(found))

	for index, window := range found {
		windows[index] = AppWindow{Number: window.Number, SpaceIndex: indexes[window.SpaceID]}
	}

	return windows, nil
}

// MinimizedWindows lists every window in the Dock.
func (d *nativeDesktop) MinimizedWindows() ([]MinimizedWindow, error) {
	var reads minimizedReads

	return reads.windows(native.RegularApplicationPIDs()), nil
}

// UnminimizeWindow restores a window from the Dock and brings it to the front.
func (d *nativeDesktop) UnminimizeWindow(pid int, number uint32) error {
	return native.UnminimizeWindow(pid, number)
}

// RaiseWindow brings one of an application's windows to the front by number.
func (d *nativeDesktop) RaiseWindow(pid int, number uint32) error {
	return native.RaiseWindowNumber(pid, number)
}

// DropWaitingFocus stops a focus that still waits for its application.
func (d *nativeDesktop) DropWaitingFocus() {
	native.DropWaitingFocus()
}

// ReopenApplication reopens an application as a Dock click does.
func (d *nativeDesktop) ReopenApplication(pid int) error {
	return native.ReopenApplication(pid)
}

// HideApplication hides an application, as Command-H does.
func (d *nativeDesktop) HideApplication(pid int) error {
	return native.HideApplication(pid)
}

// ShowOnEverySpace puts an application's windows on every space.
func (d *nativeDesktop) ShowOnEverySpace(pid int) error {
	return native.ShowOnEverySpace(pid)
}

// FrontWindow returns the window in front as the window server lists it.
func (d *nativeDesktop) FrontWindow() (Window, geometry.Rect, error) {
	front, found := native.FrontWindow()
	if !found {
		return Window{}, geometry.Rect{}, derrors.New(
			derrors.CodeActionFailed,
			"no active window found",
		)
	}

	return Window{PID: front.PID, Number: front.Number}, rectOf(front.Frame), nil
}

// FrontmostWindow returns the window currently in front.
func (d *nativeDesktop) FrontmostWindow() (Window, error) {
	element := native.FrontmostWindow()
	if element == nil {
		return Window{}, derrors.New(derrors.CodeActionFailed, "no active window found")
	}

	// As in FocusableWindows, a window whose owning process cannot be read is
	// still the window in front; the pid is reported as 0 rather than the
	// window refused.
	pid, pidErr := element.PID()
	if pidErr != nil {
		pid = 0
	}

	number := element.Number()

	d.mu.Lock()
	defer d.mu.Unlock()

	// The window in front is kept like any other, by number; one without a
	// number is held until the next enumeration evicts it.
	if entry, ok := d.entries[number]; ok && number != 0 {
		element.Release()

		return Window{ID: entry.id, PID: pid, Number: number}, nil
	}

	isWindow, isStandard := element.IsRealWindow()

	d.lastID++
	d.windows[d.lastID] = element
	d.entries[number] = &windowEntry{
		id:         d.lastID,
		element:    element,
		pid:        pid,
		isWindow:   isWindow,
		isStandard: isStandard,
	}

	return Window{ID: d.lastID, PID: pid, Number: number}, nil
}

// WindowFrame reads one window's frame.
func (d *nativeDesktop) WindowFrame(windowID WindowID) (geometry.Rect, error) {
	var frame geometry.Rect

	err := d.withWindow(windowID, func(element *native.Element) error {
		// The window server's answer is where the window is on screen
		// now, and costs no round trip into the application.
		if current, ok := native.WindowServerFrame(element.Number()); ok {
			frame = rectOf(current)
			d.rememberFrame(windowID, frame)

			return nil
		}

		posX, posY, width, height, err := element.GetFrame()
		if err != nil {
			return err
		}

		frame = geometry.Rect{X: posX, Y: posY, W: width, H: height}
		d.rememberFrame(windowID, frame)

		return nil
	})
	if err != nil {
		d.forget(windowID)
	}

	return frame, err
}

// WindowTitle reads one window's title. When the application is slow to
// answer, WindowTitle returns the last title it gave and keeps the late answer
// for the next read. When the window's reference is dead, WindowTitle forgets
// the window and returns an error.
func (d *nativeDesktop) WindowTitle(windowID WindowID) (string, error) {
	var (
		named string
		held  *native.Element
	)

	err := d.withWindow(windowID, func(element *native.Element) error {
		if listed, ok := d.listedWindow(element); ok && listed.Named {
			named = listed.Title
		}

		held = element.Retain()

		return nil
	})
	if err != nil {
		return "", err
	}

	title, err := d.askTitle(windowID, held)

	// The window server names windows only with Screen Recording granted. The
	// read above runs even then, because it is what finds a dead reference.
	if err == nil && named != "" {
		title = named
	}

	return title, err
}

// ApplicationInfo describes the running application with the given pid.
func (d *nativeDesktop) ApplicationInfo(pid int) (AppInfo, error) {
	info, err := native.LookupApplication(pid)
	if err != nil {
		return AppInfo{}, err
	}

	return AppInfo{Name: info.Name, BundleID: info.BundleID}, nil
}

// SetWindowFrame moves and resizes one window. A window the application
// last reported at the size asked for is only moved: each write is a round
// trip into the application, some ten milliseconds for a heavy one, and a
// move is the common case, as a layout that scrolls or swaps two windows
// of a size makes.
func (d *nativeDesktop) SetWindowFrame(windowID WindowID, frame geometry.Rect) error {
	return d.writeFrame(windowID, func(element *native.Element) error {
		if d.atSize(element, windowID, frame) {
			err := element.SetPosition(frame.X, frame.Y)
			if err != nil {
				return err
			}
		} else {
			err := element.SetFrame(frame.X, frame.Y, frame.W, frame.H)
			if err != nil {
				return err
			}
		}

		d.rememberFrame(windowID, frame)

		return nil
	})
}

// StepWindowFrame writes one step of a window's frame. When mimi last wrote
// the window at the step's size, it only moves the window. Unlike
// SetWindowFrame, it does not ask the window server whether that size held.
func (d *nativeDesktop) StepWindowFrame(windowID WindowID, frame geometry.Rect) error {
	return d.writeFrame(windowID, func(element *native.Element) error {
		last, known := d.rememberedSize(windowID)
		if known && sameLength(last.W, frame.W) && sameLength(last.H, frame.H) {
			err := element.SetPosition(frame.X, frame.Y)
			if err != nil {
				return err
			}
		} else {
			err := element.SetFrame(frame.X, frame.Y, frame.W, frame.H)
			if err != nil {
				return err
			}
		}

		d.rememberFrame(windowID, frame)

		return nil
	})
}

// FrameUnanswered reports whether a window's application did not answer the
// last frame write in time.
func (d *nativeDesktop) FrameUnanswered(windowID WindowID) bool {
	d.framesMu.Lock()
	defer d.framesMu.Unlock()

	return d.unanswered[windowID]
}

// FinishSteps logs what an application's steps cost, after its last step.
func (d *nativeDesktop) FinishSteps(report StepReport) {
	native.LogAnimationSteps(
		report.Windows,
		report.Frames,
		report.Failed,
		report.Elapsed,
		report.Slowest,
	)
}

// SetEnhancedUI turns an application's enhanced accessibility interface on
// or off, reporting whether it was on.
func (d *nativeDesktop) SetEnhancedUI(pid int, enabled bool) (bool, bool) {
	return native.SetEnhancedUserInterface(pid, enabled)
}

// samePoint is how far two lengths may differ and still be the same as
// macOS stores them, in whole points.
const samePoint = 0.5

// sameLength is whether two lengths agree in whole points.
func sameLength(a, b float64) bool {
	return math.Abs(a-b) < samePoint
}

// ActivateWindow raises a window's application and focuses the window.
func (d *nativeDesktop) ActivateWindow(id WindowID) error {
	return d.driveWindow(id, func(element *native.Element) error {
		return element.Activate()
	})
}

// ScreenAt describes the screen the given window sits on.
func (d *nativeDesktop) ScreenAt(window geometry.Rect) (geometry.Screen, error) {
	displays, err := native.Displays()
	if err != nil {
		return geometry.Screen{}, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to get screen frame",
		)
	}

	frames := make([]geometry.Rect, len(displays))
	for index, display := range displays {
		frames[index] = rectOf(display.Frame)
	}

	index, primaryHeight := geometry.ScreenAt(window, frames)

	return geometry.Screen{
		Visible:        rectOf(displays[index].Visible),
		PrimaryHeight:  primaryHeight,
		MarginsEnabled: native.TiledWindowMarginsEnabled(),
		MarginSize:     native.TiledWindowMarginSize(),
	}, nil
}

// Displays lists the connected displays in the order macOS reports them.
func (d *nativeDesktop) Displays() ([]Display, error) {
	found, err := native.Displays()
	if err != nil {
		return nil, err
	}

	displays := make([]Display, len(found))
	for index, display := range found {
		displays[index] = Display{
			ID:      display.ID,
			Frame:   rectOf(display.Frame),
			Visible: rectOf(display.Visible),
		}
	}

	return displays, nil
}

// CloseWindow presses the window's close button.
func (d *nativeDesktop) CloseWindow(windowID WindowID) error {
	return d.withWindow(windowID, func(element *native.Element) error {
		return element.Close()
	})
}

// SetWindowMinimized minimizes the window, or restores it.
func (d *nativeDesktop) SetWindowMinimized(windowID WindowID, minimized bool) error {
	return d.withWindow(windowID, func(element *native.Element) error {
		return element.SetMinimized(minimized)
	})
}

// WindowFullScreen reports whether the window is in native full screen.
func (d *nativeDesktop) WindowFullScreen(windowID WindowID) (bool, error) {
	var fullScreen bool

	err := d.withWindow(windowID, func(element *native.Element) error {
		var err error

		fullScreen, err = element.FullScreen()

		return err
	})

	return fullScreen, err
}

// SetWindowFullScreen puts the window into native full screen, or takes it
// out.
func (d *nativeDesktop) SetWindowFullScreen(windowID WindowID, fullScreen bool) error {
	return d.withWindow(windowID, func(element *native.Element) error {
		return element.SetFullScreen(fullScreen)
	})
}

// ActivateDisplay makes the display the active one for the menu bar and
// event routing.
func (d *nativeDesktop) ActivateDisplay(id uint32) {
	native.ActivateDisplay(id)
}

// rectOf is a native frame as the geometry holds it.
func rectOf(frame native.Frame) geometry.Rect {
	return geometry.Rect{X: frame.X, Y: frame.Y, W: frame.W, H: frame.H}
}

// MissionControlActive reports whether Mission Control or App Expose is open.
func (d *nativeDesktop) MissionControlActive() bool {
	return native.MissionControlActive()
}

// SpaceCount is how many Mission Control spaces exist.
func (d *nativeDesktop) SpaceCount() int {
	return native.SpaceCount()
}

// ActiveSpaceIndex is the 1-based index of the space in front.
func (d *nativeDesktop) ActiveSpaceIndex() (int, error) {
	return native.ActiveSpaceIndex()
}

// displayIDs is the id of every connected display.
func displayIDs() ([]uint32, error) {
	displays, err := native.Displays()
	if err != nil {
		return nil, err
	}

	ids := make([]uint32, len(displays))
	for index, display := range displays {
		ids[index] = display.ID
	}

	return ids, nil
}

// ActiveSpaces is the space in front on every display.
func (d *nativeDesktop) ActiveSpaces() (map[uint32]int, error) {
	ids, err := displayIDs()
	if err != nil {
		return nil, err
	}

	return native.ActiveSpaceIndexes(ids), nil
}

// ActiveSpaceIDs is the window server's identifier for the space in front on
// every display.
func (d *nativeDesktop) ActiveSpaceIDs() (map[uint32]uint64, error) {
	ids, err := displayIDs()
	if err != nil {
		return nil, err
	}

	return native.ActiveSpaceIDs(ids), nil
}

func (d *nativeDesktop) RecentSpaceID() (uint64, bool) {
	return native.RecentSpaceID()
}

func (d *nativeDesktop) SpaceSwitchCount() uint64 {
	return native.SpaceSwitchCount()
}

func (d *nativeDesktop) FullScreenDisplays() (map[uint32]bool, error) {
	ids, err := displayIDs()
	if err != nil {
		return nil, err
	}

	return native.FullScreenDisplays(ids), nil
}

// Spaces lists every Mission Control space in Mission Control order.
func (d *nativeDesktop) Spaces() ([]Space, error) {
	found := native.Spaces()
	if len(found) == 0 {
		return nil, derrors.New(
			derrors.CodeActionFailed,
			"failed to enumerate Mission Control spaces",
		)
	}

	spaces := make([]Space, len(found))
	for index, space := range found {
		spaces[index] = Space{
			ID:         space.ID,
			DisplayID:  space.DisplayID,
			FullScreen: space.FullScreen,
			Visible:    space.Current,
		}
	}

	return spaces, nil
}

// WindowSpaceID is the identifier of the one space a window is on, or 0.
func (d *nativeDesktop) WindowSpaceID(number uint32) uint64 {
	return native.WindowSpaceID(number)
}

// WindowOwnerPID is the pid of the window's application, or 0.
func (d *nativeDesktop) WindowOwnerPID(number uint32) int {
	return native.WindowOwnerPID(number)
}

// WindowsOnSpace lists the real windows on one space, front to back.
func (d *nativeDesktop) WindowsOnSpace(id uint64) []uint32 {
	return native.WindowsOnSpace(id)
}

// FocusSpace switches to the space at the given 1-based index.
func (d *nativeDesktop) FocusSpace(index int) error {
	return native.FocusSpace(index)
}

// MoveWindowToSpace moves the frontmost window to the space at the given
// 1-based index and reports which window it moved.
func (d *nativeDesktop) MoveWindowToSpace(index int, follow bool) (Window, error) {
	pid, number, err := native.MoveWindowToSpace(index, follow)
	if err != nil {
		return Window{}, err
	}

	return Window{PID: pid, Number: number}, nil
}

// MoveApplicationToSpace moves every window of an application to a space.
func (d *nativeDesktop) MoveApplicationToSpace(pid int, index int) error {
	return native.MoveApplicationToSpace(pid, index)
}

// MoveWindowNumberToSpace moves a window to a space by number.
func (d *nativeDesktop) MoveWindowNumberToSpace(number uint32, index int, follow bool) error {
	return native.MoveWindowNumberToSpace(number, index, follow)
}

// RefreshWorkspaceTitle brings the systray's title up to date with the active
// space. internal/systray already no-ops this when the tray is disabled or
// was never started, which is what keeps it harmless to call from a CLI
// invocation with no daemon running.
func (d *nativeDesktop) RefreshWorkspaceTitle() {
	systray.RefreshWorkspaceTitle()
}

// withWindow runs apply on its own reference to the window behind windowID,
// because a later lookup can release the desktop's reference. It does not hold
// mu while apply runs, so an application slow to answer blocks no other call.
func (d *nativeDesktop) withWindow(
	windowID WindowID,
	apply func(*native.Element) error,
) error {
	d.mu.RLock()

	element := d.windows[windowID]
	if element != nil {
		element = element.Retain()
	}

	d.mu.RUnlock()

	if element == nil {
		return derrors.Newf(
			derrors.CodeAccessibilityFailed,
			"window %d is no longer available",
			uint64(windowID),
		)
	}

	defer element.Release()

	return apply(element)
}

// driveWindow is withWindow for a write. When the write fails, it reads the
// window's title, because that read forgets a window whose reference is dead.
func (d *nativeDesktop) driveWindow(
	windowID WindowID,
	apply func(*native.Element) error,
) error {
	err := d.withWindow(windowID, apply)
	if err != nil {
		_, _ = d.WindowTitle(windowID)
	}

	return err
}

// writeFrame is driveWindow for a write of the window's frame. It records
// whether the application answered the write in time.
func (d *nativeDesktop) writeFrame(
	windowID WindowID,
	write func(*native.Element) error,
) error {
	err := d.driveWindow(windowID, write)

	d.mu.RLock()
	defer d.mu.RUnlock()

	d.framesMu.Lock()
	defer d.framesMu.Unlock()

	if _, held := d.windows[windowID]; held && derrors.IsCode(err, derrors.CodeTimeout) {
		d.unanswered[windowID] = true
	} else {
		delete(d.unanswered, windowID)
	}

	return err
}

// titleAnswer is what a title read came back with.
type titleAnswer struct {
	title string
	err   error
}

// askTitle asks the application for the title of the window element refers to,
// and releases element. When the last title is known, it waits titleWait at
// most, and does not ask at all while an earlier read has no answer. The read
// runs without mu, so a late one blocks no other call.
func (d *nativeDesktop) askTitle(windowID WindowID, element *native.Element) (string, error) {
	pid, _ := element.PID()

	d.framesMu.Lock()
	last, known := d.titles[windowID]
	waiting := d.asking[pid]
	d.asking[pid] = true
	d.framesMu.Unlock()

	if known && waiting {
		element.Release()

		return last, nil
	}

	answers := make(chan titleAnswer, 1)

	go func() {
		title, answered, gone := element.Title()
		element.Release()
		d.keepTitle(windowID, pid, title, answered)

		switch {
		case gone:
			d.forget(windowID)

			answers <- titleAnswer{err: derrors.Newf(
				derrors.CodeAccessibilityFailed,
				"window %d is no longer available",
				uint64(windowID),
			)}
		case answered:
			answers <- titleAnswer{title: title}
		default:
			answers <- titleAnswer{title: last}
		}
	}()

	if !known {
		answer := <-answers

		return answer.title, answer.err
	}

	timer := time.NewTimer(titleWait)
	defer timer.Stop()

	select {
	case answer := <-answers:
		return answer.title, answer.err
	case <-timer.C:
		return last, nil
	}
}

// keepTitle ends a title read of the application with pid. It keeps the title
// when the application answered and the desktop still holds the window.
func (d *nativeDesktop) keepTitle(windowID WindowID, pid int, title string, answered bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	d.framesMu.Lock()
	defer d.framesMu.Unlock()

	delete(d.asking, pid)

	if _, held := d.windows[windowID]; held && answered {
		d.titles[windowID] = title
	}
}

// rememberFrame keeps the frame when the desktop still holds the window.
func (d *nativeDesktop) rememberFrame(windowID WindowID, frame geometry.Rect) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	d.framesMu.Lock()
	defer d.framesMu.Unlock()

	if _, held := d.windows[windowID]; held {
		d.frames[windowID] = frame
	}
}

// atSize reports whether the window already has the size of frame, so
// that a write need only move it. The remembered size is the one mimi
// last wrote, and an application can drop a write. atSize checks a match
// there against the window server, which shows the size the window kept and
// costs no round trip into the application.
func (d *nativeDesktop) atSize(
	element *native.Element,
	windowID WindowID,
	frame geometry.Rect,
) bool {
	last, known := d.rememberedSize(windowID)
	if !known || !sameLength(last.W, frame.W) || !sameLength(last.H, frame.H) {
		return false
	}

	current, ok := native.WindowServerFrame(element.Number())
	if !ok {
		return true
	}

	return sameLength(current.W, frame.W) && sameLength(current.H, frame.H)
}

// rememberedSize is the size the window was last read at or written to,
// when it was. There is none after an unanswered write, which can still land.
func (d *nativeDesktop) rememberedSize(windowID WindowID) (geometry.Rect, bool) {
	d.framesMu.Lock()
	defer d.framesMu.Unlock()

	frame, ok := d.frames[windowID]

	return frame, ok && !d.unanswered[windowID]
}

// listing is the window server's entry for a window, when it has one.
func (d *nativeDesktop) listedWindow(element *native.Element) (native.ListedWindow, bool) {
	number := element.Number()
	if number == 0 {
		return native.ListedWindow{}, false
	}

	d.mu.RLock()
	defer d.mu.RUnlock()

	window, ok := d.listed[number]

	return window, ok
}

// learn asks each application that owns a window in onScreen the desktop has
// not seen for its windows, at once, and keeps a reference to every one that
// has a number. It holds mu only before and after asking, so an application
// slow to answer blocks no other call.
func (d *nativeDesktop) learn(onScreen []native.ListedWindow, learn learning) {
	pids := d.unknownOwners(onScreen, learn)
	if len(pids) == 0 {
		return
	}

	results := make(chan []native.ApplicationWindow, len(pids))

	for pid := range pids {
		go func(pid int) {
			windows, _ := native.ApplicationWindowElements(pid)
			results <- windows
		}(pid)
	}

	learned := make([]native.ApplicationWindow, 0, len(pids))
	for range pids {
		learned = append(learned, <-results...)
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	for _, window := range learned {
		if _, ok := d.entries[window.Number]; ok {
			window.Element.Release()

			continue
		}

		pid, err := window.Element.PID()
		if err != nil {
			pid = 0
		}

		d.lastID++
		d.windows[d.lastID] = window.Element
		d.entries[window.Number] = &windowEntry{
			id:         d.lastID,
			element:    window.Element,
			pid:        pid,
			isWindow:   window.IsWindow,
			isStandard: window.IsStandard,
		}
		delete(d.missing, window.Number)
	}
}

// evictLocked releases the windows the window server no longer has. The
// caller holds mu.
func (d *nativeDesktop) evictLocked(all []native.ListedWindow) {
	alive := make(map[uint32]bool, len(all))
	for _, window := range all {
		alive[window.Number] = true
	}

	for number, entry := range d.entries {
		if alive[number] {
			continue
		}

		entry.element.Release()
		delete(d.windows, entry.id)
		delete(d.entries, number)

		d.framesMu.Lock()
		delete(d.frames, entry.id)
		delete(d.unanswered, entry.id)
		delete(d.titles, entry.id)
		d.framesMu.Unlock()
	}

	for number := range d.missing {
		if !alive[number] {
			delete(d.missing, number)
		}
	}
}

// forget drops one window from the cache, so the next enumeration asks its
// application again. An application that closes a window and reopens it
// can keep the window server's number and yet hand Accessibility a new
// element, and the old one answers nothing from then on.
func (d *nativeDesktop) forget(windowID WindowID) {
	d.mu.Lock()
	defer d.mu.Unlock()

	element, ok := d.windows[windowID]
	if !ok {
		return
	}

	for number, entry := range d.entries {
		if entry.id == windowID {
			delete(d.entries, number)
		}
	}

	delete(d.windows, windowID)
	element.Release()

	d.framesMu.Lock()
	delete(d.frames, windowID)
	delete(d.unanswered, windowID)
	delete(d.titles, windowID)
	d.framesMu.Unlock()
}

// expectWindow drops the missing marks of an application's windows, so the
// next listing asks that application again.
func (d *nativeDesktop) expectWindow(pid int) {
	d.mu.Lock()
	defer d.mu.Unlock()

	for number, mark := range d.missing {
		if mark.pid == pid {
			delete(d.missing, number)
		}
	}
}

// releaseAll drops every window reference the desktop holds.
func (d *nativeDesktop) releaseAll() {
	d.mu.Lock()
	defer d.mu.Unlock()

	for _, element := range d.windows {
		element.Release()
	}

	clear(d.windows)
	clear(d.entries)
}

// unknownOwners evicts the windows the window server no longer has, and is the
// applications, by pid, that own a window in onScreen the desktop has not seen.
// Unless learn is learnAlways, a window marked missing does not count.
func (d *nativeDesktop) unknownOwners(
	onScreen []native.ListedWindow,
	learn learning,
) map[int]bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.evictLocked(native.WindowList(false))

	unknown := map[int]bool{}

	for _, window := range onScreen {
		if !listable(window) {
			continue
		}

		if _, ok := d.entries[window.Number]; ok {
			continue
		}

		mark, marked := d.missing[window.Number]
		if marked && learn != learnAlways && time.Since(mark.asked) < missingFor {
			continue
		}

		unknown[window.PID] = true
	}

	return unknown
}

// listable is whether a listing takes the window. It takes the windows of a
// regular, visible application at the ordinary layer or on top.
func listable(window native.ListedWindow) bool {
	return window.Regular && (window.Layer == 0 || window.Layer == native.OnTopLayer)
}

// listOnScreen is the on-screen listing behind FocusableWindows and
// KnownOnScreen. learn says what to do about the windows the desktop has not
// seen.
func (d *nativeDesktop) listOnScreen(learn learning) ([]Window, int, map[uint32]geometry.Rect) {
	onScreen := native.WindowList(true)

	// Both can wait for an application, so they come before the lock.
	focusedOnTop := uint32(0)

	if learn != learnNothing {
		d.learn(onScreen, learn)
		focusedOnTop = native.FocusedOnTop(onScreen)
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	windows := make([]Window, 0, len(onScreen))
	focused := uint32(0)
	unlisted := 0

	for _, window := range onScreen {
		if !listable(window) {
			continue
		}

		entry, ok := d.entries[window.Number]
		if !ok {
			if learn == learnAndMark {
				d.missing[window.Number] = missingMark{pid: window.PID, asked: time.Now()}
				unlisted++
			}

			continue
		}

		onTop := window.Layer == native.OnTopLayer
		if !entry.isWindow || (onTop && !entry.isStandard) {
			continue
		}

		if focused == 0 && (!onTop || window.Number == focusedOnTop) {
			focused = window.Number
		}

		// onScreen is the window server's own front-to-back order, and the
		// sort below replaces it with one by position, so the place in the
		// stack is recorded here while it is still known.
		windows = append(windows, Window{
			ID:     entry.id,
			PID:    entry.pid,
			Number: window.Number,
			Order:  len(windows),
			OnTop:  onTop,
		})
	}

	frames := make(map[uint32]geometry.Rect, len(onScreen))
	for _, window := range onScreen {
		frame := window.Frame
		frames[window.Number] = geometry.Rect{X: frame.X, Y: frame.Y, W: frame.W, H: frame.H}
	}

	sortByPosition(windows, frames)

	focusedIndex := -1
	for index, window := range windows {
		if window.Number == focused {
			focusedIndex = index
		}
	}

	// A query can finish after an action has switched spaces, so its list would
	// replace the newer one that the actions look windows up in.
	if learn == learnAndMark {
		d.known = windows
		d.knownAt = time.Now()
	}

	d.listed = listing(onScreen)

	// An application that does not list a window it has on screen keeps it
	// out of every action until the window shows up in its list.
	if unlisted > 0 {
		logger().Debugw("windows on screen not listed by their application", "count", unlisted)
	}

	return windows, focusedIndex, frames
}

// sortByPosition puts windows in the order a cycle visits them, top to bottom
// and then left to right. Windows in the same place go by number, since their
// stacking order changes with each step of the cycle.
func sortByPosition(windows []Window, frames map[uint32]geometry.Rect) {
	slices.SortFunc(windows, func(left, right Window) int {
		leftFrame, rightFrame := frames[left.Number], frames[right.Number]

		return cmp.Or(
			cmp.Compare(leftFrame.Y, rightFrame.Y),
			cmp.Compare(leftFrame.X, rightFrame.X),
			cmp.Compare(left.PID, right.PID),
			cmp.Compare(left.Number, right.Number),
		)
	})
}
