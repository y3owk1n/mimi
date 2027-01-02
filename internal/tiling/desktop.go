package tiling

import (
	"time"

	"github.com/y3owk1n/mimi/internal/action"
)

// LiveDesktop is the Desktop macOS itself, through action's queries and
// apply_frames, so the engine reads and writes exactly what the CLI does.
type LiveDesktop struct{}

// Windows lists the focusable windows on the active space.
func (LiveDesktop) Windows() (action.WindowsInfo, error) { return action.QueryWindows() }

// WindowsWithTitles is Windows taking the titles in known as they are, so a
// preview run at every step of a drag asks no application for one.
func (LiveDesktop) WindowsWithTitles(known map[uint32]string) (action.WindowsInfo, error) {
	return action.QueryWindowsWithTitles(known)
}

// ExpectWindow makes the next listing ask the application for its windows, as
// action.ExpectWindow does.
func (LiveDesktop) ExpectWindow(pid int) { action.ExpectWindow(pid) }

// MinSizes is the smallest size of each window, as action.QueryMinSizes
// reads it.
func (LiveDesktop) MinSizes(numbers []uint32) map[uint32]action.MinSize {
	return action.QueryMinSizes(numbers)
}

// Displays lists the connected displays.
func (LiveDesktop) Displays() ([]action.DisplayEntry, error) { return action.QueryDisplays() }

// ActiveSpaces is the space in front on every display.
func (LiveDesktop) ActiveSpaces() (map[uint32]int, error) { return action.QueryActiveSpaces() }

// ActiveSpaceIDs is which space is in front on every display.
func (LiveDesktop) ActiveSpaceIDs() (map[uint32]uint64, error) {
	return action.QueryActiveSpaceIDs()
}

// SpaceIDs is every space.
func (LiveDesktop) SpaceIDs() ([]uint64, error) { return action.QuerySpaceIDs() }

// SpacesSpanDisplays is whether every display shows the same space.
func (LiveDesktop) SpacesSpanDisplays() bool { return action.QuerySpacesSpanDisplays() }

// FullScreenDisplays is the set of displays showing a full-screen space.
func (LiveDesktop) FullScreenDisplays() (map[uint32]bool, error) {
	return action.QueryFullScreenDisplays()
}

// Margins is the system tiled-window margins setting.
func (LiveDesktop) Margins() (action.MarginsInfo, error) { return action.QueryMargins() }

// Focus gives keyboard focus to a window by number.
func (LiveDesktop) Focus(number uint32) error { return action.FocusWindowNumber(number) }

// Apply writes the frames the way apply_frames does, animated when
// animation is set.
func (LiveDesktop) Apply(frames []action.WindowFrame, animation *action.Animation) error {
	cmd, err := action.NewApplyFramesCommand(frames)
	if err != nil {
		return err
	}

	cmd.ApplyFrames.Animation = animation

	return action.ExecuteCommand(cmd)
}

// WaitLanded waits for the windows an animated Apply set moving to land,
// as action.WaitForFrames does.
func (LiveDesktop) WaitLanded(timeout time.Duration) (time.Time, bool) {
	return action.WaitForFrames(timeout)
}

// WindowChanges returns the windows actions resized or moved to another
// display, as action.WindowChanges does.
func (LiveDesktop) WindowChanges(since time.Time) []action.WindowChange {
	return action.WindowChanges(since)
}
