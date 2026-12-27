package stackbar

import (
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/native"
)

// nativeDrawer draws the bars with AppKit.
type nativeDrawer struct{}

// NativeDrawer draws the bars on the desktop mimi runs on.
func NativeDrawer() Drawer {
	return nativeDrawer{}
}

func (nativeDrawer) Sync(bars []Bar, animation *action.Animation) {
	drawn := make([]native.Stackbar, len(bars))
	for index, bar := range bars {
		tabs := make([]native.StackTab, len(bar.Tabs))
		for at, tab := range bar.Tabs {
			tabs[at] = native.StackTab(tab)
		}

		drawn[index] = native.Stackbar{
			Left:    bar.Frame.X,
			Top:     bar.Frame.Y,
			Width:   bar.Frame.Width,
			Height:  bar.Frame.Height,
			Front:   bar.Front,
			Tabs:    tabs,
			Active:  bar.Active,
			Focused: bar.Focused,
		}
	}

	native.SyncStackbars(drawn, motionOf(animation))
}

func (nativeDrawer) Clear() {
	native.ClearStackbars()
}

// The control points that make a cubic curve a quadratic one.
const (
	third     = 1.0 / 3
	twoThirds = 2.0 / 3
)

// motionOf is the windows' animation as a timing curve, so a bar moves with
// its windows. The curves are the ones action steps the windows along.
func motionOf(animation *action.Animation) native.StackbarMotion {
	if animation == nil {
		return native.StackbarMotion{}
	}

	motion := native.StackbarMotion{
		Duration: time.Duration(animation.DurationMS) * time.Millisecond,
	}

	switch animation.Easing {
	case "ease-in":
		motion.X1, motion.Y1, motion.X2, motion.Y2 = third, 0, twoThirds, third
	case "ease-out":
		motion.X1, motion.Y1, motion.X2, motion.Y2 = third, twoThirds, twoThirds, 1
	case "ease-in-out":
		motion.X1, motion.Y1, motion.X2, motion.Y2 = 0.45, 0, 0.55, 1
	default:
		motion.X1, motion.Y1, motion.X2, motion.Y2 = 0, 0, 1, 1
	}

	return motion
}
