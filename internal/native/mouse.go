package native

/*
#include "mimi.h"
#include "mouse.h"
*/
import "C"

import (
	"os"
	"slices"
)

// Point is where the pointer is, in window coordinates.
type Point struct {
	X, Y float64
}

// mouseMoves carries the pointer's position out of the tap. It holds one
// point, so a reader that is behind gets the latest and never a backlog.
//
//nolint:gochecknoglobals // one tap per process
var mouseMoves = make(chan Point, 1)

// MouseMoves is where the pointer's positions arrive while the monitor
// runs. A position nobody has read yet is replaced by the next.
func MouseMoves() <-chan Point { return mouseMoves }

// StartMouseMonitor starts reporting pointer moves on MouseMoves. It
// reports false when the window server refused the tap, which it does
// without Accessibility.
func StartMouseMonitor() bool {
	return C.MimiMouseMonitorStart() != 0
}

// StopMouseMonitor stops reporting pointer moves.
func StopMouseMonitor() {
	C.MimiMouseMonitorStop()
}

//export goMouseMoved
func goMouseMoved(x, y C.double) {
	point := Point{X: float64(x), Y: float64(y)}

	select {
	case mouseMoves <- point:
		return
	default:
	}

	// Drop the stale point and put the fresh one in its place.
	select {
	case <-mouseMoves:
	default:
	}

	select {
	case mouseMoves <- point:
	default:
	}
}

// WindowAtPoint is the window under the point, by owner and number: the
// frontmost layer 0 window of a regular application whose frame holds
// the point. It reads the window server only. When a menu, a popover, a
// floating panel or a system prompt is in front at that point, it returns
// nothing, so the pointer resting there does not focus the window beneath.
func WindowAtPoint(point Point) (int, uint32, bool) {
	return WindowAmong(WindowList(true), point, os.Getpid(), isStackbar)
}

// popUpMenuLayer is the window server's layer for an open menu.
const popUpMenuLayer = 101

// WindowAmong is WindowAtPoint over windows listed front to back. The
// first window whose frame holds the point decides: a layer 0 window of a
// regular application is returned, anything else returns nothing. Windows
// owned by self (mimi's borders), windows with alpha 0, and windows below
// layer 0 (the desktop) are skipped. A window of self's that solid reports, and an
// open menu, still count, so the pointer on a tab bar or its menu does not
// focus the window behind it.
func WindowAmong(
	windows []ListedWindow,
	point Point,
	self int,
	solid func(number uint32) bool,
) (int, uint32, bool) {
	for _, win := range windows {
		own := win.PID == self
		if (own && !solid(win.Number) && win.Layer != popUpMenuLayer) ||
			win.Alpha == 0 || win.Layer < 0 {
			continue
		}

		frame := win.Frame
		if point.X < frame.X || point.X >= frame.X+frame.W || point.Y < frame.Y ||
			point.Y >= frame.Y+frame.H {
			continue
		}

		if own || win.Layer != 0 || !win.Regular {
			return 0, 0, false
		}

		return win.PID, win.Number, true
	}

	return 0, 0, false
}

// FrontWindowNumber is the number of the window in front, or 0 when there
// is none: the frontmost application's first regular window as the window
// server lists them, front to back, or the one FocusedOnTop names.
func FrontWindowNumber() uint32 {
	front, _ := FrontWindow()

	return front.Number
}

// FrontWindow is the window FrontWindowNumber names, as the window server
// lists it. It reports false when there is none.
func FrontWindow() (ListedWindow, bool) {
	pid := int(C.MimiFrontmostPid())
	if pid == 0 {
		return ListedWindow{}, false
	}

	windows := WindowList(true)
	onTop := focusedOnTop(windows, pid)

	for _, win := range windows {
		normal := win.PID == pid && win.Layer == 0 && win.Regular && win.Alpha > 0
		if win.Number == onTop || (onTop == 0 && normal) {
			return win, true
		}
	}

	return ListedWindow{}, false
}

// OnTopLayer is the window server's layer for a window that stays over the
// normal ones, such as a browser's picture in picture video.
const OnTopLayer = 3

// FocusedOnTop is the number of the window on top that has keyboard focus, or 0
// when another window or a palette has it. windows is a WindowList of the
// screen. A window on top is in front with or without the focus, so only its
// application can tell. mimi asks only when the application in front has such a
// window. Safari can name a window that lost the focus, so for a normal window
// mimi uses the order of the window server.
func FocusedOnTop(windows []ListedWindow) uint32 {
	return focusedOnTop(windows, int(C.MimiFrontmostPid()))
}

func focusedOnTop(windows []ListedWindow, pid int) uint32 {
	onTop := func(win ListedWindow) bool {
		return win.PID == pid && win.Layer == OnTopLayer && win.Regular && win.Alpha > 0
	}
	if pid == 0 || !slices.ContainsFunc(windows, onTop) {
		return 0
	}

	number := uint32(C.MimiFocusedStandardWindow(C.int(pid)))
	if !slices.ContainsFunc(windows, func(win ListedWindow) bool {
		return win.Number == number && onTop(win)
	}) {
		return 0
	}

	return number
}
