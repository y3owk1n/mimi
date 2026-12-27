//nolint:testpackage // reads the items the component built, which are unexported
package systray

import (
	"context"
	"testing"
)

// TestComponent_Refresh_ShowsTheDaemonsState pins what the menu says each time
// it opens: a checkmark while tiling runs, none while it is paused, a gray item
// while it cannot run, nothing about tiling when the config has it off, and the
// item that opens the Accessibility setting when mimi lacks the permission.
func TestComponent_Refresh_ShowsTheDaemonsState(t *testing.T) {
	t.Parallel()

	state := MenuState{Accessible: true, Tiling: true, Running: true, Layout: "bsp"}

	component := NewComponent("v0", "", nil, func() {}, false, nil)
	defer component.Close()

	component.addTilingItems()

	if !component.mTile.Hidden() || !component.mAccessibility.Hidden() {
		t.Fatal("the menu shows a state before the daemon has one")
	}

	component.SetSource(Source{
		State:        func() MenuState { return state },
		ToggleTiling: func(context.Context) error { return nil },
		WatchPause:   func(func(bool)) {},
		WatchLayout:  func(func(bool)) {},
	})
	component.refresh()

	if component.mTile.Hidden() || !component.mTile.Checked() ||
		component.mLayout.Hidden() || component.mLayout.Title() != "Layout: bsp" {
		t.Fatalf("tiling: hidden %t, checked %t, layout %q", component.mTile.Hidden(),
			component.mTile.Checked(), component.mLayout.Title())
	}

	state.Running, state.Paused, state.Layout = false, true, ""

	component.refresh()

	if component.mTile.Hidden() || component.mTile.Checked() || component.mTile.Disabled() ||
		!component.mLayout.Hidden() {
		t.Fatalf(
			"paused: hidden %t, checked %t",
			component.mTile.Hidden(),
			component.mTile.Checked(),
		)
	}

	state = MenuState{Tiling: true, Paused: true}

	component.refresh()

	if !component.mTile.Disabled() {
		t.Fatal("paused without Accessibility: want the item grayed out, so the pause stays")
	}

	state = MenuState{Tiling: true}

	component.refresh()

	if component.mTile.Hidden() || component.mTile.Checked() || !component.mTile.Disabled() {
		t.Fatal("tiling without Accessibility: want the item grayed out, with no checkmark")
	}

	state = MenuState{}

	component.refresh()

	if !component.mTile.Hidden() || !component.mTileSeparator.Hidden() ||
		component.mAccessibility.Hidden() {
		t.Fatal("no tiling, no Accessibility: want only the way to the permission")
	}
}

// TestComponent_Refresh_OffersToFixABrokenLayout pins that the menu names a
// layout that does not work, and why, in place of the one that runs.
func TestComponent_Refresh_OffersToFixABrokenLayout(t *testing.T) {
	t.Parallel()

	state := MenuState{Accessible: true, Tiling: true, Running: true, Layout: "grid"}

	component := NewComponent("v0", "", nil, func() {}, false, nil)
	defer component.Close()

	component.addTilingItems()
	component.SetSource(Source{
		State:       func() MenuState { return state },
		WatchPause:  func(func(bool)) {},
		WatchLayout: func(func(bool)) {},
	})
	component.refresh()

	if !component.mFixLayout.Hidden() {
		t.Fatal("the menu offers to fix a layout that works")
	}

	state.Broken = &BrokenLayout{Name: "grid", Reason: "NameError: gap"}

	component.refresh()

	if component.mFixLayout.Hidden() || !component.mLayout.Hidden() ||
		component.mFixLayout.Title() != "Fix Layout “grid”…" ||
		component.mFixLayout.Subtitle() != "NameError: gap" {
		t.Fatalf("broken: hidden %t, title %q, subtitle %q", component.mFixLayout.Hidden(),
			component.mFixLayout.Title(), component.mFixLayout.Subtitle())
	}
}

// TestComponent_Refresh_ListsTheLayoutsToSwitchTo pins the layout submenu: every
// layout by name, a checkmark at the one that runs, and a click that switches.
func TestComponent_Refresh_ListsTheLayoutsToSwitchTo(t *testing.T) {
	t.Parallel()

	state := MenuState{
		Accessible: true, Tiling: true, Running: true,
		Layout: "strip", Layouts: []string{"columns", "strip"},
	}
	chosen := make(chan string, 1)

	component := NewComponent("v0", "", nil, func() {}, false, nil)
	defer component.Close()

	component.addTilingItems()
	component.SetSource(Source{
		State:       func() MenuState { return state },
		WatchPause:  func(func(bool)) {},
		WatchLayout: func(func(bool)) {},
		ChooseLayout: func(_ context.Context, name string) error {
			chosen <- name

			return nil
		},
	})
	component.refresh()

	if component.mLayout.Disabled() || len(component.mLayouts) != 2 ||
		component.mLayouts[0].Checked() || !component.mLayouts[1].Checked() {
		t.Fatal("want both layouts to choose from, with a checkmark at strip")
	}

	component.mLayouts[0].ClickedCh <- struct{}{}

	if got := <-chosen; got != "columns" {
		t.Fatalf("a click switched to %q, want columns", got)
	}

	state.Running, state.Paused = false, true

	component.refresh()

	if !component.mLayout.Disabled() {
		t.Fatal("the menu offers another layout while tiling is paused")
	}
}
