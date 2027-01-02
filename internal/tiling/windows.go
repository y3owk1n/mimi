package tiling

import (
	"maps"
	"slices"

	"github.com/y3owk1n/mimi/internal/action"
)

// Mode is whether the engine places windows.
type Mode string

const (
	// ModeOn is an engine that places windows.
	ModeOn Mode = "on"
	// ModePaused is an engine the user paused.
	ModePaused Mode = "paused"
	// ModeOff is an engine the config, or a missing permission, turns off.
	ModeOff Mode = "off"
)

// Mode is whether the engine places windows now.
func (e *Engine) Mode() Mode {
	switch {
	case e.enabled.Load():
		return ModeOn
	case e.paused.Load():
		return ModePaused
	default:
		return ModeOff
	}
}

// OnModeChange runs tell with the mode now and after each change. tell runs
// while the engine is locked, so it must not wait or call the engine.
func (e *Engine) OnModeChange(tell func(Mode)) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.modeListeners = append(e.modeListeners, tell)

	tell(e.toldMode)
}

// tellModeLocked tells the listeners of a mode they have not heard of. The
// caller holds the lock.
func (e *Engine) tellModeLocked() {
	mode := e.Mode()
	if mode == e.toldMode {
		return
	}

	e.toldMode = mode

	if mode != ModeOn {
		e.setFailureLocked(nil)
	}

	for _, tell := range e.modeListeners {
		tell(mode)
	}
}

// Placement is who places each window on the spaces in front, by window
// number. A window in full screen, or on a display with no layout, is in no
// list. The lists are empty unless Mode is ModeOn.
type Placement struct {
	Mode Mode `json:"mode"`
	// Layout names the layout the window in front is in, or is "".
	Layout string `json:"layout"`
	// Tiled is the windows a layout places, the stacked ones among them.
	Tiled []uint32 `json:"tiled"`
	// Floating is the windows a layout was given and leaves alone.
	Floating []uint32 `json:"floating"`
	// KeptOut is the windows a rule keeps from the layout, and the ones on top.
	KeptOut []uint32 `json:"keptOut"`
	// Stacks is the windows of each stack, in the order of its tabs.
	Stacks [][]uint32 `json:"stacks"`
}

// NoPlacement is what there is to say with no engine running.
func NoPlacement() Placement {
	return Placement{
		Mode: ModeOff, Tiled: []uint32{}, Floating: []uint32{}, KeptOut: []uint32{},
		Stacks: [][]uint32{},
	}
}

// PlacementNow is Placement for the windows on screen now, without Layout and
// Stacks. Placement is out of date between a change and the layout run for it.
// PlacementNow reads the windows again and runs no layout, so it moves nothing
// and is safe during a drag. A window that no layout has seen yet is tiled.
func (e *Engine) PlacementNow() (Placement, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	placed := NoPlacement()
	placed.Mode = e.Mode()

	if placed.Mode != ModeOn {
		return placed, nil
	}

	var read desktopRead

	err := e.run(func() error {
		var err error

		read.displays, err = e.desktop.Displays()
		if err != nil {
			return err
		}

		read.spaces, err = e.desktop.ActiveSpaces()
		if err != nil {
			return err
		}

		read.spaceIDs, err = e.desktop.ActiveSpaceIDs()
		if err != nil {
			return err
		}

		read.fullScreen, err = e.desktop.FullScreenDisplays()
		if err != nil {
			return err
		}

		read.windows, err = e.desktop.Windows()

		return err
	})
	if err != nil {
		return NoPlacement(), err
	}

	managed, _ := e.managedLocked(read.windows)

	for _, win := range read.windows.Windows {
		display, _ := action.DisplayOf(win.Frame, read.displays)
		spot := place{display.Index, read.spaces[display.ID], read.spaceIDs[display.ID], display.ID}

		switch {
		case !slices.ContainsFunc(managed.Windows, func(kept action.WindowEntry) bool {
			return kept.Number == win.Number
		}):
			placed.KeptOut = append(placed.KeptOut, win.Number)
		case read.notHere(win, display) != "" || e.layoutAtLocked(spot) == "":
		case e.unmanaged[win.Number]:
			placed.Floating = append(placed.Floating, win.Number)
		default:
			placed.Tiled = append(placed.Tiled, win.Number)
		}
	}

	return placed, nil
}

// Placement is who places each window, as of the last run of the layout.
func (e *Engine) Placement() Placement {
	e.mu.Lock()
	defer e.mu.Unlock()

	placed := NoPlacement()
	placed.Mode = e.Mode()

	if placed.Mode != ModeOn {
		return placed
	}

	placed.Layout = e.LayoutInFront()

	for _, number := range slices.Sorted(maps.Keys(e.listed)) {
		_, _, given := e.asks.layoutOf(number)

		switch {
		case e.ruledOut[number]:
			placed.KeptOut = append(placed.KeptOut, number)
		case !given:
			// In full screen, or on a display with no layout.
		case e.unmanaged[number]:
			placed.Floating = append(placed.Floating, number)
		default:
			placed.Tiled = append(placed.Tiled, number)
		}
	}

	for _, display := range slices.Sorted(maps.Keys(e.stacks)) {
		for _, stack := range e.stacks[display] {
			// The stacks of a space that is no longer in front stay until a
			// layout runs for that display again.
			here := slices.DeleteFunc(slices.Clone(stack.Windows), func(number uint32) bool {
				return !slices.Contains(placed.Tiled, number)
			})
			if len(here) >= stackNeeds {
				placed.Stacks = append(placed.Stacks, here)
			}
		}
	}

	return placed
}
