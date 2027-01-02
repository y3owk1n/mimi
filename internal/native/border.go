package native

/*
#include "border.h"
*/
import "C"

// Color is a color with each channel from 0 to 1. With Accent set it is the
// accent color at Alpha, read each time it is drawn.
type Color struct {
	Red, Green, Blue, Alpha float64

	Accent bool
}

// BorderStyle is how window borders are drawn: how wide, whether the ring
// sits inside the window's edge rather than around it, whether a window
// alone on its space goes without, the radius of the window corner the
// border follows, or FollowWindowRadius to follow each window's own corner,
// and the colors for the focused window and for every other.
type BorderStyle struct {
	Width          float64
	Inside         bool
	HideWhenSingle bool
	Radius         float64
	Active         Color
	Inactive       Color
}

// FollowWindowRadius is the Radius that follows each window's own corner
// as the window server reports it, which macOS 26 added; on earlier
// releases every window is drawn with the radius of a document window.
const FollowWindowRadius = -1

// SetBorderStyle draws borders under every real window on the spaces in
// front, in the given style, from now on. It restyles the borders already
// shown.
func SetBorderStyle(style BorderStyle) {
	cStyle := C.MimiBorderStyle{
		width:          C.double(style.Width),
		inside:         boolToInt(style.Inside),
		hideWhenSingle: boolToInt(style.HideWhenSingle),
		radius:         C.double(style.Radius),
		active:         cColor(style.Active),
		inactive:       cColor(style.Inactive),
	}
	C.MimiBordersSetStyle(&cStyle)
}

// SyncBorders brings the borders up to date with the windows. refocus finds
// the focused window again. A drag leaves focus alone, so a caller reporting
// one passes false. Calls made before the last has drawn fold into it. With
// refocus it can wait for an application, so call it off the main thread.
func SyncBorders(refocus bool) {
	if refocus {
		C.MimiBordersSetFocusedOnTop(C.uint32_t(FocusedOnTop(WindowList(true))))
	}

	C.MimiBordersSync(boolToInt(refocus))
}

// ClearBorders takes every border off the screen and draws none until the
// next SetBorderStyle.
func ClearBorders() {
	C.MimiBordersClear()
}

func cColor(color Color) C.MimiColor {
	return C.MimiColor{
		red:    C.double(color.Red),
		green:  C.double(color.Green),
		blue:   C.double(color.Blue),
		alpha:  C.double(color.Alpha),
		accent: boolToInt(color.Accent),
	}
}
