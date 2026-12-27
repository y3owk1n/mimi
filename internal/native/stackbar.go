package native

/*
#include "stackbar.h"

#include <stdlib.h>
*/
import "C"

import (
	"time"
	"unsafe"
)

// StackTab is one window in a stack, as its tab shows it.
type StackTab struct {
	Number uint32
	PID    int
	Title  string
}

// Stackbar is one tab bar: its frame in window coordinates, the window in
// front, and a tab for every window in the stack.
type Stackbar struct {
	Left   float64
	Top    float64
	Width  float64
	Height float64
	Front  uint32
	Tabs   []StackTab
	// Active is the tab of the window in front, counting from 0.
	Active int
	// Focused is whether the window in front has keyboard focus.
	Focused bool
}

// StackbarMotion is how a tab bar already up moves to a new frame: over
// Duration, 0 to jump, along the timing curve with these control points.
type StackbarMotion struct {
	Duration       time.Duration
	X1, Y1, X2, Y2 float64
}

// StackTabEventKind is what the user asked of a tab.
type StackTabEventKind int

// The values are the ones stackbar.h gives them.
const (
	StackTabChosen StackTabEventKind = iota
	StackTabClosed
	StackTabOthersClosed
	StackTabMinimized
	StackTabMovedOut
	// StackTabHeld is a tab being dragged outside every bar.
	StackTabHeld
	// StackTabReleased is a held tab brought back over a bar, or its drag
	// canceled.
	StackTabReleased
	StackTabDropped
)

// StackTabEvent is one thing the user asked of a tab.
type StackTabEvent struct {
	Kind   StackTabEventKind
	Number uint32
	// Into and Index are where the tab was dropped: a window of the stack,
	// and the place among its other windows. Into is 0 outside every bar.
	Into  uint32
	Index int
	// X and Y are the pointer's, in window coordinates.
	X, Y float64
}

// tabEventBuffer is how many events wait to be read. The main thread never
// waits for room.
const tabEventBuffer = 64

//nolint:gochecknoglobals // one set of tab bars per process
var stackTabEvents = make(chan StackTabEvent, tabEventBuffer)

// StackTabEvents is the channel of what the user asks of the tabs.
func StackTabEvents() <-chan StackTabEvent { return stackTabEvents }

//export goStackTabEvent
func goStackTabEvent(kind C.int, number, into C.uint32_t, index C.int, x, y C.double) {
	event := StackTabEvent{
		Kind: StackTabEventKind(kind), Number: uint32(number),
		Into: uint32(into), Index: int(index), X: float64(x), Y: float64(y),
	}

	// A drag sends one per movement. Keep half the buffer for other events.
	if event.Kind == StackTabHeld && len(stackTabEvents) > tabEventBuffer/2 {
		return
	}

	select {
	case stackTabEvents <- event:
	default:
	}
}

// isStackbar reports whether window number is one of the tab bars.
func isStackbar(number uint32) bool {
	return bool(C.MimiIsStackbar(C.uint32_t(number)))
}

// SyncStackbars shows exactly these tab bars on the spaces in front. Passing
// none takes every one there off screen.
func SyncStackbars(bars []Stackbar, motion StackbarMotion) {
	cMotion := C.MimiStackbarMotion{
		duration: C.double(motion.Duration.Seconds()),
		x1:       C.double(motion.X1),
		y1:       C.double(motion.Y1),
		x2:       C.double(motion.X2),
		y2:       C.double(motion.Y2),
	}

	if len(bars) == 0 {
		C.MimiStackbarsSync(nil, 0, nil, cMotion)

		return
	}

	cBars := make([]C.MimiStackbar, len(bars))

	var cTabs []C.MimiStackTab

	// The native side copies the titles before it returns.
	defer func() {
		for _, tab := range cTabs {
			C.free(unsafe.Pointer(tab.title))
		}
	}()

	for index, bar := range bars {
		cBars[index] = C.MimiStackbar{
			x:        C.double(bar.Left),
			y:        C.double(bar.Top),
			width:    C.double(bar.Width),
			height:   C.double(bar.Height),
			front:    C.uint32_t(bar.Front),
			firstTab: C.int(len(cTabs)),
			tabCount: C.int(len(bar.Tabs)),
			active:   C.int(bar.Active),
			focused:  C.bool(bar.Focused),
		}

		for _, tab := range bar.Tabs {
			cTabs = append(cTabs, C.MimiStackTab{
				number: C.uint32_t(tab.Number),
				pid:    C.int(tab.PID),
				title:  C.CString(tab.Title),
			})
		}
	}

	C.MimiStackbarsSync(&cBars[0], C.int(len(cBars)), unsafe.SliceData(cTabs), cMotion)
}

// ClearStackbars takes every tab bar off screen, on every space.
func ClearStackbars() {
	C.MimiStackbarsClear()
}
