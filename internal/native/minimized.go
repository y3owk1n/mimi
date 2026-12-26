package native

import (
	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// MinimizedWindow is one window in the Dock: its owner, its number and its
// title.
type MinimizedWindow struct {
	PID    int
	Number uint32
	Title  string
}

// ApplicationMinimizedWindows lists the minimized windows of the application
// with pid, through Accessibility, which lists them whatever space they came
// from. It reports false when the application did not answer every question
// in time, and the list may then lack windows.
func ApplicationMinimizedWindows(pid int) ([]MinimizedWindow, bool) {
	windows, answered := ApplicationWindowElements(pid)

	var minimized []MinimizedWindow

	for _, win := range windows {
		if win.IsWindow {
			isMinimized, told := win.Element.minimizedInTime()
			answered = answered && told

			if isMinimized {
				title, _, _ := win.Element.Title()
				minimized = append(minimized, MinimizedWindow{
					PID:    pid,
					Number: win.Number,
					Title:  title,
				})
			}
		}

		win.Element.Release()
	}

	return minimized, answered
}

// UnminimizeWindow restores a minimized window from the Dock and brings it
// to the front.
func UnminimizeWindow(pid int, number uint32) error {
	var restored bool

	windows, _ := ApplicationWindowElements(pid)
	for _, win := range windows {
		if !restored && win.Number == number {
			err := win.Element.SetMinimized(false)
			if err != nil {
				win.Element.Release()

				return err
			}

			restored = true
		}

		win.Element.Release()
	}

	if !restored {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"window %d is not in application %d's window list",
			number,
			pid,
		)
	}

	return RaiseWindowNumber(pid, number)
}
