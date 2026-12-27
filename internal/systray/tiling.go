package systray

import (
	"context"
	"os/exec"
)

// MenuState is what the menu shows of the daemon. The menu asks for it each
// time it opens.
type MenuState struct {
	// Accessible is whether macOS lets mimi control windows now.
	Accessible bool
	// Tiling is whether the config turns tiling on.
	Tiling bool
	// Running is whether tiling places windows now.
	Running bool
	// Paused is whether the user paused tiling.
	Paused bool
	// Layout names the layout the window in front is in, or is "".
	Layout string
	// Layouts is the layouts to switch to, by name.
	Layouts []string
	// Broken is the layout that does not work now, or nil.
	Broken *BrokenLayout
}

// BrokenLayout is a layout that gives mimi no answer.
type BrokenLayout struct {
	Name string
	// File is its script, or "" when the config holds the whole command line.
	File string
	// Reason is the error, on one line.
	Reason string
}

// Source is what the menu asks the daemon.
type Source struct {
	// State runs on the main thread, so it must not wait for a pass.
	State func() MenuState
	// ToggleTiling pauses tiling, or resumes it.
	ToggleTiling func(ctx context.Context) error
	// ChooseLayout switches the space in front to a layout.
	ChooseLayout func(ctx context.Context, name string) error
	// WatchPause runs tell with whether the user paused tiling, now and after
	// each change.
	WatchPause func(tell func(paused bool))
	// WatchLayout runs tell with whether a layout is broken, now and after
	// each change.
	WatchLayout func(tell func(broken bool))
}

// SetSource gives the menu a daemon to ask.
func (c *Component) SetSource(source Source) {
	c.source.Store(&source)
	source.WatchPause(c.setPaused)
	source.WatchLayout(c.setBroken)
}

// setPaused dims the menu bar title while tiling is paused.
func (c *Component) setPaused(paused bool) {
	c.lookMu.Lock()
	defer c.lookMu.Unlock()

	c.paused = paused
	c.showLookLocked()
}

// setBroken puts a warning sign beside the menu bar title while a layout is
// broken.
func (c *Component) setBroken(broken bool) {
	c.lookMu.Lock()
	defer c.lookMu.Unlock()

	c.broken = broken
	c.showLookLocked()
}

// setBadConfig does the same while the config on disk has an error.
func (c *Component) setBadConfig(bad bool) {
	c.lookMu.Lock()
	defer c.lookMu.Unlock()

	c.badConfig = bad
	c.showLookLocked()
}

// showLookLocked queues the title's look for the main thread. The caller holds
// lookMu, so an older state is never queued after a newer one.
func (c *Component) showLookLocked() {
	SetDimmed(c.paused)
	SetWarning(c.warns())
	SetTooltip(c.tooltip())
}

// warns is whether the title has the warning sign.
func (c *Component) warns() bool { return c.broken || c.badConfig }

func (c *Component) tooltip() string {
	switch {
	case c.badConfig:
		return "Mimi, the config has an error"
	case c.broken:
		return "Mimi, the layout is not working"
	case c.paused:
		return "Mimi, tiling paused"
	default:
		return "Mimi"
	}
}

// addTilingItems adds the items that depend on the daemon's state, all hidden
// until the menu opens and refresh reads it.
func (c *Component) addTilingItems() {
	c.mAccessibility = AddMenuItem("Turn On Accessibility for Mimi…")

	c.mTileSeparator = AddSeparatorItem()

	c.mTile = AddMenuItem("Tile Windows")
	c.mTile.SetShortcut("t")

	c.mLayout = AddMenuItem("")
	c.mLayout.Disable()

	c.mFixLayout = AddMenuItem("")

	c.showState(MenuState{Accessible: true})
}

// refresh shows the daemon's state. It runs as the menu opens.
func (c *Component) refresh() {
	source := c.source.Load()
	if source == nil {
		return
	}

	c.showState(source.State())
}

func (c *Component) showState(state MenuState) {
	c.mAccessibility.SetHidden(state.Accessible)

	c.mTileSeparator.SetHidden(!state.Tiling)
	c.mTile.SetHidden(!state.Tiling)
	c.mTile.SetChecked(state.Running)
	// Without the permission, there is nothing to pause or resume.
	c.mTile.SetDisabled(!state.Accessible || (!state.Running && !state.Paused))

	c.showLayouts(state)

	c.mFixLayout.SetHidden(state.Broken == nil)

	if state.Broken != nil {
		c.mFixLayout.SetTitle("Fix Layout “" + state.Broken.Name + "”…")
		c.mFixLayout.SetSubtitle(state.Broken.Reason)
	}
}

// showLayouts names the layout the space in front has, with the ones to switch
// to in a submenu when there are any others. The submenu stays while a layout
// is broken, since another one may work.
func (c *Component) showLayouts(state MenuState) {
	title := "Layout: " + state.Layout
	if state.Layout == "" {
		title = "Layout"
	}

	others := state.Running && len(state.Layouts) > 1

	c.mLayout.SetTitle(title)
	c.mLayout.SetHidden(!state.Tiling || (!others && (state.Layout == "" || state.Broken != nil)))
	c.mLayout.SetDisabled(!others)

	if !others {
		return
	}

	for len(c.mLayouts) < len(state.Layouts) {
		item := c.mLayout.AddSubMenuItem("")
		c.mLayouts = append(c.mLayouts, item)

		go c.chooseLayouts(item)
	}

	for index, item := range c.mLayouts {
		item.SetHidden(index >= len(state.Layouts))

		if index < len(state.Layouts) {
			item.SetTitle(state.Layouts[index])
			item.SetChecked(state.Layouts[index] == state.Layout)
		}
	}
}

// chooseLayouts switches to the layout item names each time the user clicks it.
func (c *Component) chooseLayouts(item *MenuItem) {
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-item.ClickedCh:
			source := c.source.Load()
			if source == nil {
				continue
			}

			err := source.ChooseLayout(c.ctx, item.Title())
			if err != nil {
				c.logger.Warnw("layout not switched", "err", err)
			}
		}
	}
}

// fixLayout opens the script of the broken layout, or the config when the
// command line is all there is.
func (c *Component) fixLayout() {
	source := c.source.Load()
	if source == nil {
		return
	}

	broken := source.State().Broken
	if broken == nil || broken.File == "" {
		c.openConfig()

		return
	}

	go func() {
		// As text, since opening a script may run it.
		err := exec.CommandContext(c.ctx, "/usr/bin/open", "-t", "--", broken.File).Run()
		if err != nil {
			c.logger.Warnw("layout not opened", "err", err)
		}
	}()
}

// toggleTiling pauses or resumes tiling. Resuming runs the layout, so it does
// not hold up the menu's other items.
func (c *Component) toggleTiling() {
	source := c.source.Load()
	if source == nil {
		return
	}

	go func() {
		err := source.ToggleTiling(c.ctx)
		if err != nil {
			c.logger.Warnw("tiling not toggled", "err", err)
		}
	}()
}
