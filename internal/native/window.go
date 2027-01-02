package native

/*
#include "mimi.h"
#include <stdlib.h>
*/
import "C"

import (
	"unsafe"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// Element represents a UI element in the macOS accessibility hierarchy.
type Element struct {
	ref unsafe.Pointer
	// number is the window's number when the element was listed with it, or 0.
	// Reading it from the element is a round trip into the application.
	number uint32
}

// AllFocusableOnActiveSpace returns focusable windows on the active space.
func AllFocusableOnActiveSpace() ([]*Element, error) {
	wins, _, err := AllFocusableOnActiveSpaceWithFocused()

	return wins, err
}

// AllFocusableOnActiveSpaceWithFocused returns focusable windows on the active
// space along with the 0-based index of the currently focused window, or -1
// if no window is focused (or the focused window is not focusable). This
// avoids N additional CGO trips to find the current index after enumeration.
func AllFocusableOnActiveSpaceWithFocused() ([]*Element, int, error) {
	var count C.int
	var focused C.int
	windows := C.MimiGetAllFocusableWindowsOnActiveSpaceWithFocused(&count, &focused)
	if windows == nil || count == 0 {
		if windows != nil {
			C.free(unsafe.Pointer(windows))
		}

		return []*Element{}, int(focused), nil
	}
	defer C.free(unsafe.Pointer(windows)) //nolint:nlreturn

	countInt := int(count)
	windowSlice := (*[1 << 30]unsafe.Pointer)(unsafe.Pointer(windows))[:countInt:countInt]
	result := make([]*Element, countInt)

	for index := range result {
		result[index] = &Element{ref: windowSlice[index]}
	}

	return result, int(focused), nil
}

// FrontmostWindow returns the frontmost window.
func FrontmostWindow() *Element {
	ref := C.MimiGetFrontmostWindow()
	if ref == nil {
		return nil
	}

	element := &Element{ref: ref}
	element.number = element.Number()

	return element
}

// Activate brings the window's application to the foreground and sets focus.
func (e *Element) Activate() error {
	if e.ref == nil {
		return derrors.New(
			derrors.CodeAccessibilityFailed,
			"cannot activate window: element reference is nil",
		)
	}

	result := C.MimiActivateWindow(e.ref) //nolint:nlreturn
	if result == 0 {
		return derrors.New(derrors.CodeAccessibilityFailed, "failed to activate window")
	}

	return nil
}

// Release releases the element reference.
func (e *Element) Release() {
	if e.ref != nil {
		C.MimiReleaseElement(e.ref)
		e.ref = nil
	}
}

// Retain returns another reference to the same element, released on its own.
func (e *Element) Retain() *Element {
	C.MimiRetainElement(e.ref)

	return &Element{ref: e.ref, number: e.number}
}

// ReleaseAll releases all elements in a slice.
func ReleaseAll(elements []*Element) {
	for _, element := range elements {
		if element != nil {
			element.Release()
		}
	}
}

// Equal checks if this element refers to the same underlying UI element as another.
func (e *Element) Equal(other *Element) bool {
	if e == nil && other == nil {
		return true
	}
	if e == nil || other == nil {
		return false
	}
	if e.ref == nil && other.ref == nil {
		return true
	}
	if e.ref == nil || other.ref == nil {
		return false
	}

	if e.ref == other.ref {
		return true
	}

	result := C.MimiAreElementsEqual(e.ref, other.ref) //nolint:nlreturn

	return result == 1
}

// PID returns the process ID of the application that owns the window. It is how
// a caller tells one application's windows from another's — the integration
// baseline uses it to confirm it only ever drives windows it opened itself.
func (e *Element) PID() (int, error) {
	if e.ref == nil {
		return 0, derrors.New(
			derrors.CodeAccessibilityFailed,
			"cannot get window pid: element reference is nil",
		)
	}

	pid := int(C.MimiGetWindowPID(e.ref)) //nolint:nlreturn // cgo call expansion
	if pid <= 0 {
		return 0, derrors.New(derrors.CodeAccessibilityFailed, "failed to get window pid")
	}

	return pid, nil
}

// IsRealWindow reports whether the window is a top-level window the user
// sees as standalone. A browser extension's popup is not, though
// Accessibility calls it a window. The second result is whether the window is
// also not a palette or a panel.
func (e *Element) IsRealWindow() (bool, bool) {
	if e.ref == nil {
		return false, false
	}

	kind := C.MimiWindowIsReal(e.ref) //nolint:nlreturn // cgo call expansion

	return kind != 0, kind == standardWindow
}

// Number returns the window server's number for the window, which is stable
// for the window's lifetime and the same however the window was reached, or 0
// when it has none. It is a round trip into the application only for an
// element that was not listed with its number.
func (e *Element) Number() uint32 {
	if e.ref == nil {
		return 0
	}

	if e.number != 0 {
		return e.number
	}

	return uint32(C.MimiGetWindowNumber(e.ref)) //nolint:nlreturn // cgo call expansion
}

// Title returns the window's title, whether the application answered with one,
// and whether the element refers to no window any more. An application too busy
// to answer gives neither.
func (e *Element) Title() (string, bool, bool) {
	if e.ref == nil {
		return "", false, true
	}

	var gone C.bool

	cTitle := C.MimiCopyWindowTitle(e.ref, &gone) //nolint:nlreturn // cgo call expansion
	if cTitle == nil {
		return "", false, bool(gone)
	}
	defer C.free(unsafe.Pointer(cTitle)) //nolint:nlreturn

	return C.GoString(cTitle), true, false
}

// WindowServerFrame reads one window's current frame from the window server.
func WindowServerFrame(number uint32) (Frame, bool) {
	var values [4]C.double
	if !bool(C.MimiGetWindowServerFrame(C.uint32_t(number), &values[0])) {
		return Frame{}, false
	}

	return Frame{
		X: float64(values[0]), Y: float64(values[1]),
		W: float64(values[2]), H: float64(values[3]),
	}, true
}

// GetFrame returns the window's position and size [x, y, w, h] in screen coordinates.
func (e *Element) GetFrame() (float64, float64, float64, float64, error) {
	if e.ref == nil {
		return 0, 0, 0, 0, derrors.New(
			derrors.CodeAccessibilityFailed,
			"cannot get window frame: element reference is nil",
		)
	}

	frame := C.MimiGetWindowFrame(e.ref) //nolint:nlreturn
	if frame == nil {
		return 0, 0, 0, 0, derrors.New(
			derrors.CodeAccessibilityFailed,
			"failed to get window frame",
		)
	}

	defer C.free(unsafe.Pointer(frame)) //nolint:nlreturn

	frameArr := (*[4]C.double)(unsafe.Pointer(frame))

	return float64(
			frameArr[0],
		), float64(
			frameArr[1],
		), float64(
			frameArr[2],
		), float64(
			frameArr[3],
		), nil
}

// SetFrame sets the window's position (x, y) and size (w, h) in screen coordinates.
func (e *Element) SetFrame(posX, posY, width, height float64) error {
	if e.ref == nil {
		return derrors.New(
			derrors.CodeAccessibilityFailed,
			"cannot set window frame: element reference is nil",
		)
	}

	result := C.MimiSetWindowFrame(
		e.ref,
		C.double(posX),
		C.double(posY),
		C.double(width),
		C.double(height), //nolint:nlreturn
	)

	return writeError(result, "failed to set window frame")
}

// SetPosition moves the window to (x, y) in screen coordinates, leaving its
// size alone: one round trip into the application where SetFrame makes
// three.
func (e *Element) SetPosition(posX, posY float64) error {
	if e.ref == nil {
		return derrors.New(
			derrors.CodeAccessibilityFailed,
			"cannot set window position: element reference is nil",
		)
	}

	result := C.MimiSetWindowPosition(
		e.ref,
		C.double(posX),
		C.double(posY), //nolint:nlreturn
	)

	return writeError(result, "failed to set window position")
}

// Close presses the window's close button, which is what a Command-W does.
// The application may ask to save first, and may not close at all.
func (e *Element) Close() error {
	if e.ref == nil {
		return derrors.New(
			derrors.CodeAccessibilityFailed,
			"cannot close window: element reference is nil",
		)
	}

	result := C.MimiCloseWindow(e.ref) //nolint:nlreturn
	if result == 0 {
		return derrors.New(derrors.CodeAccessibilityFailed, "failed to close window")
	}

	return nil
}

// SetMinimized minimizes the window to the Dock, or restores it.
func (e *Element) SetMinimized(minimized bool) error {
	if e.ref == nil {
		return derrors.New(
			derrors.CodeAccessibilityFailed,
			"cannot minimize window: element reference is nil",
		)
	}

	result := C.MimiSetWindowMinimized(e.ref, cBool(minimized)) //nolint:nlreturn
	if result == 0 {
		return derrors.New(derrors.CodeAccessibilityFailed, "failed to minimize window")
	}

	return nil
}

// Minimized reports whether the window is minimized to the Dock.
func (e *Element) Minimized() (bool, error) {
	if e.ref == nil {
		return false, derrors.New(
			derrors.CodeAccessibilityFailed,
			"cannot read minimized: element reference is nil",
		)
	}

	state := C.MimiWindowIsMinimized(e.ref) //nolint:nlreturn

	switch state {
	case 1:
		return true, nil
	case 0:
		return false, nil
	default:
		return false, derrors.New(
			derrors.CodeAccessibilityFailed,
			"failed to read whether the window is minimized",
		)
	}
}

// FullScreen reports whether the window is in native full screen.
func (e *Element) FullScreen() (bool, error) {
	if e.ref == nil {
		return false, derrors.New(
			derrors.CodeAccessibilityFailed,
			"cannot read full screen: element reference is nil",
		)
	}

	state := C.MimiWindowIsFullScreen(e.ref) //nolint:nlreturn

	switch state {
	case 1:
		return true, nil
	case 0:
		return false, nil
	default:
		return false, derrors.New(
			derrors.CodeAccessibilityFailed,
			"failed to read whether the window is full screen",
		)
	}
}

// SetFullScreen puts the window into native full screen, or takes it out.
// macOS animates the change and moves the window to a space of its own.
func (e *Element) SetFullScreen(fullScreen bool) error {
	if e.ref == nil {
		return derrors.New(
			derrors.CodeAccessibilityFailed,
			"cannot set full screen: element reference is nil",
		)
	}

	result := C.MimiSetWindowFullScreen(e.ref, cBool(fullScreen)) //nolint:nlreturn
	if result == 0 {
		return derrors.New(
			derrors.CodeAccessibilityFailed,
			"failed to change the window's full screen state",
		)
	}

	return nil
}

// cBool is a Go bool as the C functions take one.
func cBool(value bool) C.int {
	if value {
		return 1
	}

	return 0
}

// ListedWindow is one window as the window server lists it: its number, its
// frame in screen coordinates, its owner, its layer, whether the owner is a
// regular, visible application, its alpha, and its title when the window server gives
// it, which it does only with Screen Recording granted.
type ListedWindow struct {
	Number  uint32
	Frame   Frame
	PID     int
	Layer   int
	Regular bool
	Alpha   float64
	Title   string
	Named   bool
}

// WindowList lists every window the window server has, front to back, in
// one call: on screen only, or on every space. No application is asked
// anything.
func WindowList(onScreenOnly bool) []ListedWindow {
	var (
		count C.int
		names **C.char
	)

	flag := C.int(0)
	if onScreenOnly {
		flag = 1
	}

	rows := C.MimiCopyWindowList(flag, &count, &names) //nolint:nlreturn // cgo call expansion
	if rows == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(rows)) //nolint:nlreturn

	total := int(count)
	perWindow := int(C.MIMI_WINDOW_DOUBLES)
	values := unsafe.Slice((*C.double)(unsafe.Pointer(rows)), total*perWindow)
	titles := unsafe.Slice(names, total)
	windows := make([]ListedWindow, total)

	for index := range windows {
		row := values[index*perWindow : (index+1)*perWindow]
		windows[index] = ListedWindow{
			Number: uint32(row[0]),
			Frame: Frame{
				X: float64(row[1]),
				Y: float64(row[2]),
				W: float64(row[3]),
				H: float64(row[4]),
			},
			Named:   row[5] != 0,
			PID:     int(row[6]),
			Layer:   int(row[7]),
			Regular: row[8] != 0,
			Alpha:   float64(row[9]),
			Title:   C.GoString(titles[index]),
		}

		C.free(unsafe.Pointer(titles[index]))
	}

	C.free(unsafe.Pointer(names))

	return windows
}

// Size is a width and a height in points.
type Size struct {
	W, H float64
}

// MinSizes is the smallest size the application allows each window, by
// window number. It has 0 on an axis the window server knows no minimum for, and
// leaves out a window with none on either axis.
func MinSizes(numbers []uint32) map[uint32]Size {
	if len(numbers) == 0 {
		return nil
	}

	values := make([]float64, len(numbers)*2) //nolint:mnd // a width and a height
	C.MimiReadMinSizes(
		(*C.uint32_t)(unsafe.Pointer(&numbers[0])),
		C.int(len(numbers)),
		(*C.double)(unsafe.Pointer(&values[0])),
	)

	sizes := make(map[uint32]Size, len(numbers))

	for index, number := range numbers {
		size := Size{W: values[index*2], H: values[index*2+1]}
		if size != (Size{}) {
			sizes[number] = size
		}
	}

	return sizes
}

// ApplicationWindow is one of an application's windows as Accessibility
// lists it. IsWindow is whether it is a real top-level window and not a sheet or
// a popup. IsStandard is whether it is also not a palette or a panel.
type ApplicationWindow struct {
	Element    *Element
	Number     uint32
	IsWindow   bool
	IsStandard bool
}

// minimizedInTime is Minimized, reporting false instead of an error when the
// application did not answer in time.
func (e *Element) minimizedInTime() (bool, bool) {
	state := C.MimiWindowIsMinimized(e.ref) //nolint:nlreturn

	return state == 1, state != minimizedUnanswered
}

// writeUnanswered is what a frame write returns for an application that did
// not answer in time.
const writeUnanswered = -1

// writeError is the error of a frame write with this result, nil for a write
// that succeeded. An application that did not answer in time gives CodeTimeout.
func writeError(result C.int, message string) error {
	switch result {
	case 1:
		return nil
	case writeUnanswered:
		return derrors.New(derrors.CodeTimeout, message+": the application is not responding")
	default:
		return derrors.New(derrors.CodeAccessibilityFailed, message)
	}
}

// minimizedUnanswered is MimiWindowIsMinimized's answer for an application
// that did not answer in time.
const minimizedUnanswered = -2

// standardWindow is what MimiWindowIsReal and MimiCopyApplicationWindowElements
// give for a real window with the standard subrole.
const standardWindow = 2

// ApplicationWindowElements asks one application for its windows: a round
// trip into it, so a caller asks only when it must. It reports false when the
// application did not answer in time, and the list may then lack windows or
// have a real window as none.
func ApplicationWindowElements(pid int) ([]ApplicationWindow, bool) {
	var (
		count       C.int
		numbers     *C.uint
		realWindows *C.int
		answered    C.bool
	)

	elements := C.MimiCopyApplicationWindowElements(
		C.int(pid),
		&count,
		&numbers,
		&realWindows,
		&answered, //nolint:nlreturn
	)
	if elements == nil {
		return nil, bool(answered)
	}

	total := int(count)
	refs := unsafe.Slice((*unsafe.Pointer)(unsafe.Pointer(elements)), total)
	ids := unsafe.Slice(numbers, total)
	isWindow := unsafe.Slice(realWindows, total)
	windows := make([]ApplicationWindow, total)

	for index := range windows {
		windows[index] = ApplicationWindow{
			Element:    &Element{ref: refs[index], number: uint32(ids[index])},
			Number:     uint32(ids[index]),
			IsWindow:   isWindow[index] != 0,
			IsStandard: isWindow[index] == standardWindow,
		}
	}

	C.free(unsafe.Pointer(elements))
	C.free(unsafe.Pointer(numbers))
	C.free(unsafe.Pointer(realWindows))

	return windows, bool(answered)
}

// Frame is a rectangle in NSScreen coordinates: y-up, origin at the primary
// display's bottom-left.
type Frame struct {
	X, Y, W, H float64
}

// Display is one connected display: its identifier, its full frame and its
// visible frame (the full frame less the menu bar and the Dock).
type Display struct {
	ID      uint32
	Frame   Frame
	Visible Frame
}

// Displays lists every connected display, in the order macOS reports them. The
// first is the primary one, whose bottom-left corner is the origin.
func Displays() ([]Display, error) {
	var count C.int

	rows := C.MimiCopyScreenFrames(&count)
	if rows == nil || count == 0 {
		if rows != nil {
			C.free(unsafe.Pointer(rows))
		}

		return nil, derrors.New(derrors.CodeAccessibilityFailed, "failed to enumerate displays")
	}
	defer C.free(unsafe.Pointer(rows)) //nolint:nlreturn

	perDisplay := int(C.MIMI_SCREEN_DOUBLES)
	total := int(count) * perDisplay
	values := unsafe.Slice((*C.double)(unsafe.Pointer(rows)), total)
	displays := make([]Display, int(count))

	for index := range displays {
		row := values[index*perDisplay : (index+1)*perDisplay]
		displays[index] = Display{
			ID: uint32(row[0]),
			Frame: Frame{
				X: float64(row[1]),
				Y: float64(row[2]),
				W: float64(row[3]),
				H: float64(row[4]),
			},
			Visible: Frame{
				X: float64(row[5]),
				Y: float64(row[6]),
				W: float64(row[7]),
				H: float64(row[8]),
			},
		}
	}

	return displays, nil
}

// ActivateDisplay makes the given display the active one for the menu bar
// and event routing, as a window move across displays leaves it.
func ActivateDisplay(id uint32) {
	C.MimiActivateDisplay(C.uint32_t(id))
}

// TiledWindowMarginsEnabled reports whether the system tiled window margins setting is enabled.
func TiledWindowMarginsEnabled() bool {
	return bool(C.MimiTiledWindowMarginsEnabled())
}

// TiledWindowMarginSize returns the tiled window margin size in points.
func TiledWindowMarginSize() float64 {
	return float64(C.MimiTiledWindowMarginSize())
}

// ReduceMotion reports whether Reduce Motion is on in System Settings.
func ReduceMotion() bool {
	return bool(C.MimiReduceMotion())
}

// MissionControlActive reports whether Mission Control or App Expose is open.
func MissionControlActive() bool {
	return bool(C.MimiIsMissionControlActive())
}
