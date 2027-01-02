package tiling

import (
	"slices"

	"github.com/y3owk1n/mimi/internal/action"
)

// limitSingle narrows the frame of the only window out tiles to maxWidth
// points, in the middle of the frame the layout gave it. 0 is no limit. A
// window that cannot get that narrow gets its smallest width.
func limitSingle(input Input, out Output, maxWidth float64) {
	if maxWidth <= 0 {
		return
	}

	var (
		single action.WindowEntry
		count  int
	)

	for _, win := range input.Windows {
		if !slices.Contains(out.Unmanaged, win.Number) {
			single = win
			count++
		}
	}

	if count != 1 {
		return
	}

	if single.MinSize != nil {
		maxWidth = max(maxWidth, single.MinSize.Width)
	}

	for index := range out.Frames {
		frame := &out.Frames[index]
		if frame.Number == single.Number && frame.Frame.Width > maxWidth {
			frame.Frame.X += (frame.Frame.Width - maxWidth) / 2 //nolint:mnd // the middle
			frame.Frame.Width = maxWidth
		}
	}
}
