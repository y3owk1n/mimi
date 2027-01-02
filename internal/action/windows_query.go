package action

import (
	"math"

	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/geometry"
	"github.com/y3owk1n/mimi/internal/native"
)

// WindowEntry is one window as the window listing reports it: the window
// server's number, which is what apply_frames takes back, the application
// behind it, and its frame in window coordinates.
type WindowEntry struct {
	Number   uint32 `json:"number"`
	PID      int    `json:"pid"`
	App      string `json:"app"`
	BundleID string `json:"bundleId"`
	Title    string `json:"title"`
	Frame    Frame  `json:"frame"`
	// Order is where the window sits in the stacking order among the windows
	// listed here: 0 for the one in front, counting back from there. The
	// listing itself is ordered by position rather than by this, so a caller
	// that wants the window on top reads it here.
	Order int `json:"order"`
	// OnTop is whether the window stays over the normal ones, as a browser's
	// picture in picture video does. No layout gets such a window.
	OnTop bool `json:"onTop,omitempty"`
	// Space is the 1-based Mission Control index of the space the window is
	// on, or 0 when it is on every space.
	Space int `json:"space"`
	// Display is the 1-based index, as move_window_to_display counts them,
	// of the display holding the window's center, or the nearest one when
	// the center is off every display. 0 when no display could be read.
	Display int `json:"display"`
	// MinSize is the smallest size the window takes, 0 on an axis
	// where it is not known. Absent outside a layout input, and when it is
	// known on neither axis.
	MinSize *MinSize `json:"minSize,omitempty"`
	// Unanswered is whether the application has not answered the last write of
	// the window's frame. The window can then still move away from Frame.
	Unanswered bool `json:"-"`
}

// MinSize is the smallest size a window takes. The window server reports it
// for most windows. An application can also refuse a size only when it is asked
// for it, and the tiling engine learns that one from the size the window kept.
type MinSize struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// WindowsInfo is what a windows query reports: every focusable window on the
// active space, in the order focus cycles through them, and the index of the
// focused one among them, or -1 when none holds focus.
type WindowsInfo struct {
	Focused int           `json:"focused"`
	Windows []WindowEntry `json:"windows"`
}

// DisplayEntry is one display as the displays query reports it: its 1-based
// index in the order move_window_to_display counts them, its identifier, and
// its frames in window coordinates.
type DisplayEntry struct {
	Index   int    `json:"index"`
	ID      uint32 `json:"id"`
	Frame   Frame  `json:"frame"`
	Visible Frame  `json:"visible"`
}

// MinimizedEntry is one window in the Dock as the minimized query reports
// it: its number, which unminimize_window takes, its owner, and its title.
type MinimizedEntry struct {
	Number   uint32 `json:"number"`
	PID      int    `json:"pid"`
	App      string `json:"app"`
	BundleID string `json:"bundleId"`
	Title    string `json:"title"`
}

// MinimizedInfo is what a minimized query reports: every window in the
// Dock, of every regular application, on any space.
type MinimizedInfo struct {
	Windows []MinimizedEntry `json:"windows"`
}

// QueryMinimized lists the minimized windows of the desktop mimi is running
// on.
func QueryMinimized() (MinimizedInfo, error) {
	return defaultExecutor.QueryMinimized()
}

// QueryMinimized lists every window in the Dock. It reads through
// Accessibility, so it checks the permission first.
func (e *Executor) QueryMinimized() (MinimizedInfo, error) {
	err := e.desktop.EnsureAccessible()
	if err != nil {
		return MinimizedInfo{}, err
	}

	windows, err := e.desktop.MinimizedWindows()
	if err != nil {
		return MinimizedInfo{}, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to list minimized windows",
		)
	}

	info := MinimizedInfo{Windows: make([]MinimizedEntry, 0, len(windows))}

	for _, win := range windows {
		app, _ := e.desktop.ApplicationInfo(win.PID)
		info.Windows = append(info.Windows, MinimizedEntry{
			Number:   win.Number,
			PID:      win.PID,
			App:      app.Name,
			BundleID: app.BundleID,
			Title:    win.Title,
		})
	}

	return info, nil
}

// SpaceEntry is one space as the spaces query reports it: its 1-based index
// in the order the space actions count, the window server's identifier for
// it, the display it belongs to as move_window_to_display counts them, whether
// it is the space in front on that display, whether it is a full-screen
// application space, and the real windows on it by number, front to back.
type SpaceEntry struct {
	Index      int      `json:"index"`
	ID         uint64   `json:"id"`
	Display    int      `json:"display"`
	Visible    bool     `json:"visible"`
	FullScreen bool     `json:"fullScreen"`
	Windows    []uint32 `json:"windows"`
}

// SpacesInfo is what a spaces query reports: every space in Mission Control
// order and the index into Spaces of the one in front on the display holding
// the cursor, or -1 when it is not among them.
type SpacesInfo struct {
	Focused int          `json:"focused"`
	Spaces  []SpaceEntry `json:"spaces"`
}

// MarginsInfo is what a margins query reports: the system tiled-window
// margins setting, and the margin size in points, which resize_window
// applies and a layout may default its gap to.
type MarginsInfo struct {
	Enabled bool    `json:"enabled"`
	Size    float64 `json:"size"`
}

// QueryMargins reports the system tiled-window margins setting of the
// desktop mimi is running on.
func QueryMargins() (MarginsInfo, error) {
	return defaultExecutor.QueryMargins()
}

// QueryMargins reads the system tiled-window margins setting, the way
// resize_window does before applying it. It reads screens, not windows, so
// no Accessibility is needed.
func (e *Executor) QueryMargins() (MarginsInfo, error) {
	// The origin of window coordinates is on the primary display; the
	// setting is system-wide, so any screen reports it.
	screen, err := e.desktop.ScreenAt(geometry.Rect{X: 0, Y: 0, W: 1, H: 1})
	if err != nil {
		return MarginsInfo{}, err
	}

	return MarginsInfo{Enabled: screen.MarginsEnabled, Size: screen.MarginSize}, nil
}

// QuerySpaces lists every Mission Control space of the desktop mimi is
// running on.
func QuerySpaces() (SpacesInfo, error) {
	return defaultExecutor.QuerySpaces()
}

// QuerySpaces lists every space in Mission Control order with the display
// it belongs to and the windows on it. It reads the window server, as
// QuerySpace does, so no Accessibility is needed.
func (e *Executor) QuerySpaces() (SpacesInfo, error) {
	spaces, err := e.desktop.Spaces()
	if err != nil {
		return SpacesInfo{}, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to enumerate Mission Control spaces",
		)
	}

	displays, err := e.QueryDisplays()
	if err != nil {
		return SpacesInfo{}, err
	}

	displayIndexes := make(map[uint32]int, len(displays))
	for _, display := range displays {
		displayIndexes[display.ID] = display.Index
	}

	focused, err := e.desktop.ActiveSpaceIndex()
	if err != nil {
		return SpacesInfo{}, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to resolve the active space",
		)
	}

	info := SpacesInfo{Focused: -1, Spaces: make([]SpaceEntry, len(spaces))}

	for index, space := range spaces {
		if index+1 == focused {
			info.Focused = index
		}

		windows := e.desktop.WindowsOnSpace(space.ID)
		if windows == nil {
			windows = []uint32{}
		}

		info.Spaces[index] = SpaceEntry{
			Index:      index + 1,
			ID:         space.ID,
			Display:    displayIndexes[space.DisplayID],
			Visible:    space.Visible,
			FullScreen: space.FullScreen,
			Windows:    windows,
		}
	}

	return info, nil
}

// QueryActiveSpaces reports the space in front on every display of the
// desktop mimi is running on.
func QueryActiveSpaces() (map[uint32]int, error) {
	return defaultExecutor.QueryActiveSpaces()
}

// QueryActiveSpaceIDs reports which space is in front on every display of the
// desktop mimi is running on.
func QueryActiveSpaceIDs() (map[uint32]uint64, error) {
	return defaultExecutor.QueryActiveSpaceIDs()
}

// QuerySpaceIDs lists the window server's identifier of every space on the
// desktop mimi is running on, in Mission Control order.
func QuerySpaceIDs() ([]uint64, error) {
	spaces, err := defaultExecutor.desktop.Spaces()
	if err != nil {
		return nil, err
	}

	ids := make([]uint64, 0, len(spaces))
	for _, space := range spaces {
		ids = append(ids, space.ID)
	}

	return ids, nil
}

// QuerySpacesSpanDisplays reports whether every display shows the same space,
// as they do when Displays have separate Spaces is off.
func QuerySpacesSpanDisplays() bool { return native.SpacesSpanDisplays() }

// QueryFullScreenDisplays reports the displays of the desktop mimi is
// running on that show a full-screen space in front.
func QueryFullScreenDisplays() (map[uint32]bool, error) {
	return defaultExecutor.QueryFullScreenDisplays()
}

// QueryFullScreenDisplays reports the displays whose space in front is a
// full-screen application space, keyed by display id, through SkyLight with
// no Accessibility needed. A layout leaves those displays alone, since
// macOS lays a full-screen window out itself.
func (e *Executor) QueryFullScreenDisplays() (map[uint32]bool, error) {
	displays, err := e.desktop.FullScreenDisplays()
	if err != nil {
		return nil, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to resolve the full-screen displays",
		)
	}

	return displays, nil
}

// QueryActiveSpaces reports the space in front on every display, keyed by
// display id, the way QuerySpace reports the cursor's: through SkyLight, with
// no Accessibility needed.
func (e *Executor) QueryActiveSpaces() (map[uint32]int, error) {
	spaces, err := e.desktop.ActiveSpaces()
	if err != nil {
		return nil, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to resolve the active spaces",
		)
	}

	if len(spaces) == 0 {
		return nil, derrors.New(
			derrors.CodeActionFailed,
			"failed to enumerate Mission Control spaces",
		)
	}

	return spaces, nil
}

// QueryActiveSpaceIDs reports which space is in front on every display, keyed
// by display id, the way QueryActiveSpaces reports where that space sits.
//
// A display whose space cannot be resolved is left out rather than reported
// as 0, so a caller keyed by this never takes two such displays for one.
func (e *Executor) QueryActiveSpaceIDs() (map[uint32]uint64, error) {
	spaces, err := e.desktop.ActiveSpaceIDs()
	if err != nil {
		return nil, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to resolve the active space identifiers",
		)
	}

	return spaces, nil
}

// QueryWindows lists the focusable windows on the active space of the desktop
// mimi is running on.
func QueryWindows() (WindowsInfo, error) {
	return defaultExecutor.QueryWindows()
}

// QueryWindowsWithTitles is QueryWindows with the titles in known taken
// as they are, by window number, so only the windows not in it are asked
// for theirs: a title is a round trip into the application, and a preview
// run at every step of a drag has no use for a fresh one.
func QueryWindowsWithTitles(known map[uint32]string) (WindowsInfo, error) {
	return defaultExecutor.QueryWindowsWithTitles(known)
}

// ExpectWindow makes the next listing ask the application with pid for its
// windows, even when that application did not list one a moment ago. The tiling
// engine calls it when the application creates a window.
func ExpectWindow(pid int) {
	defaultDesktop.expectWindow(pid)
}

// QueryMinSizes reads the smallest size of each window from the window
// server, leaving out a window it knows no minimum for.
func QueryMinSizes(numbers []uint32) map[uint32]MinSize {
	read := native.MinSizes(numbers)

	sizes := make(map[uint32]MinSize, len(read))
	for number, size := range read {
		sizes[number] = MinSize{Width: size.W, Height: size.H}
	}

	return sizes
}

// QueryDisplays lists the connected displays of the desktop mimi is running
// on.
func QueryDisplays() ([]DisplayEntry, error) {
	return defaultExecutor.QueryDisplays()
}

// QueryWindows lists every focusable window on the active space with the
// frame apply_frames would overwrite.
//
// It reads through Accessibility, as focus_window does, so it checks the
// permission first and lists exactly the windows focus_window cycles. A
// window whose frame cannot be read is asked for once more, in a second
// enumeration, since a window an application closed and reopened can keep
// its number under a new element; one still unreadable is left out, as
// without a frame there is nothing a layout can do with it, and the listing
// is more useful complete than refused. A missing title or application is
// reported as "" and the window kept.
func (e *Executor) QueryWindows() (WindowsInfo, error) {
	return e.QueryWindowsWithTitles(nil)
}

// knownLister is a desktop that can list the windows it has learned with
// their frames, asking no application anything.
type knownLister interface {
	KnownOnScreen() ([]Window, int, map[uint32]geometry.Rect)
}

// QueryWindowsWithTitles is QueryWindows taking the titles in known as they
// are, by window number. On a desktop that can list its learned windows
// without asking the applications, that is the whole listing: a window
// without a known title is left out, since it is one the last full listing
// did not see. Elsewhere only the windows not in known are asked.
func (e *Executor) QueryWindowsWithTitles(known map[uint32]string) (WindowsInfo, error) {
	err := e.desktop.EnsureAccessible()
	if err != nil {
		return WindowsInfo{}, err
	}

	if lister, ok := e.desktop.(knownLister); ok && known != nil {
		info := e.listKnown(lister, known)
		e.locateWindows(info.Windows)

		return info, nil
	}

	info, retry, err := e.listWindows(known)
	if err == nil && retry {
		info, _, err = e.listWindows(known)
	}

	if err != nil {
		return info, err
	}

	e.locateWindows(info.Windows)

	return info, nil
}

// locateWindows fills in each window's space and display. The listing is
// still useful without them, so a display that cannot be read leaves every
// window's display 0, and a window the window server places on no one space
// leaves its space 0.
func (e *Executor) locateWindows(windows []WindowEntry) {
	if len(windows) == 0 {
		return
	}

	displays, err := e.QueryDisplays()
	if err != nil {
		logger().Debugw("windows listed without their display", "err", err)
	}

	spaceIndexes := map[uint64]int{}

	spaces, err := e.desktop.Spaces()
	if err != nil {
		logger().Debugw("windows listed without their space", "err", err)
	}

	for index, space := range spaces {
		spaceIndexes[space.ID] = index + 1
	}

	for index := range windows {
		win := &windows[index]
		win.Space = spaceIndexes[e.desktop.WindowSpaceID(win.Number)]

		if display, ok := DisplayOf(win.Frame, displays); ok {
			win.Display = display.Index
		}
	}
}

// half is the divisor that finds the center of a frame.
const half = 2

// DisplayOf is the display whose frame holds the center of frame, or, when
// none does, the one that center is nearest, and false with no displays. A
// window a layout parks off the edge of a display stays that display's.
func DisplayOf(frame Frame, displays []DisplayEntry) (DisplayEntry, bool) {
	centerX := frame.X + frame.Width/half
	centerY := frame.Y + frame.Height/half

	var (
		nearest  DisplayEntry
		found    bool
		distance = math.Inf(1)
	)

	for _, display := range displays {
		bounds := display.Frame
		outsideX := math.Max(bounds.X-centerX, math.Max(0, centerX-(bounds.X+bounds.Width)))
		outsideY := math.Max(bounds.Y-centerY, math.Max(0, centerY-(bounds.Y+bounds.Height)))

		if outsideX == 0 && outsideY == 0 {
			return display, true
		}

		if d := outsideX*outsideX + outsideY*outsideY; d < distance {
			nearest, distance, found = display, d, true
		}
	}

	return nearest, found
}

// listKnown lists the learned windows with the titles in known, from the
// window server alone.
func (e *Executor) listKnown(lister knownLister, known map[uint32]string) WindowsInfo {
	windows, focused, frames := lister.KnownOnScreen()
	info := WindowsInfo{Focused: -1, Windows: make([]WindowEntry, 0, len(windows))}

	for index, win := range windows {
		title, titled := known[win.Number]
		if !titled {
			continue
		}

		frame, listed := frames[win.Number]
		if !listed {
			continue
		}

		app, _ := e.desktop.ApplicationInfo(win.PID)

		if index == focused {
			info.Focused = len(info.Windows)
		}

		info.Windows = append(info.Windows, WindowEntry{
			Number:     win.Number,
			PID:        win.PID,
			App:        app.Name,
			BundleID:   app.BundleID,
			Title:      title,
			Frame:      frameOf(frame),
			Order:      win.Order,
			OnTop:      win.OnTop,
			Unanswered: e.frameUnanswered(win),
		})
	}

	return info
}

// listWindows is one enumeration, reporting whether a frame or title read failed.
// Titles in known are taken as they are.
func (e *Executor) listWindows(known map[uint32]string) (WindowsInfo, bool, error) {
	windows, focused, err := e.desktop.FocusableWindows()
	if err != nil {
		return WindowsInfo{}, false, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to get focusable windows",
		)
	}

	info := WindowsInfo{Focused: -1, Windows: make([]WindowEntry, 0, len(windows))}
	retry := false

	for index, win := range windows {
		frame, frameErr := e.desktop.WindowFrame(win.ID)
		if frameErr != nil {
			retry = true

			continue
		}

		title, ok := known[win.Number]
		if !ok {
			var titleErr error

			title, titleErr = e.desktop.WindowTitle(win.ID)
			if titleErr != nil {
				retry = true

				continue
			}
		}

		app, _ := e.desktop.ApplicationInfo(win.PID)

		if index == focused {
			info.Focused = len(info.Windows)
		}

		info.Windows = append(info.Windows, WindowEntry{
			Number:     win.Number,
			PID:        win.PID,
			App:        app.Name,
			BundleID:   app.BundleID,
			Title:      title,
			Frame:      frameOf(frame),
			Order:      win.Order,
			OnTop:      win.OnTop,
			Unanswered: e.frameUnanswered(win),
		})
	}

	return info, retry, nil
}

// QueryDisplays lists the connected displays, numbered the way
// move_window_to_display counts them, with their frames in window
// coordinates so a layout can place windows on them directly. It needs no
// Accessibility permission: it reads the screens, not any window.
func (e *Executor) QueryDisplays() ([]DisplayEntry, error) {
	displays, err := e.desktop.Displays()
	if err != nil {
		return nil, derrors.Wrapf(err, derrors.CodeActionFailed, "failed to enumerate displays")
	}

	if len(displays) == 0 {
		return nil, derrors.New(derrors.CodeActionFailed, "no displays found")
	}

	// The origin of window coordinates is the top-left corner of the primary
	// display, so the screen at it is the primary one, which is where the
	// height relating the two coordinate systems comes from.
	screen, err := e.desktop.ScreenAt(geometry.Rect{X: 0, Y: 0, W: 1, H: 1})
	if err != nil {
		return nil, err
	}

	orderDisplays(displays)

	return displayEntries(displays, screen.PrimaryHeight), nil
}

// displayEntries is displays, already in order, as a query prints them.
func displayEntries(displays []Display, primaryHeight float64) []DisplayEntry {
	entries := make([]DisplayEntry, len(displays))
	for index, display := range displays {
		entries[index] = DisplayEntry{
			Index:   index + 1,
			ID:      display.ID,
			Frame:   frameOf(geometry.WindowBounds(display.Frame, primaryHeight)),
			Visible: frameOf(geometry.WindowBounds(display.Visible, primaryHeight)),
		}
	}

	return entries
}

// frameOf is a rect as a query prints it.
func frameOf(rect geometry.Rect) Frame {
	return Frame{X: rect.X, Y: rect.Y, Width: rect.W, Height: rect.H}
}

// rectOfFrame is a printed frame as the geometry holds it.
func rectOfFrame(frame Frame) geometry.Rect {
	return geometry.Rect{X: frame.X, Y: frame.Y, W: frame.Width, H: frame.Height}
}
