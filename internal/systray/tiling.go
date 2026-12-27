package systray

import "context"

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
}

// Source is what the menu asks the daemon.
type Source struct {
	// State runs on the main thread, so it must not wait for a pass.
	State func() MenuState
	// ToggleTiling pauses tiling, or resumes it.
	ToggleTiling func(ctx context.Context) error
	// WatchPause runs tell with whether the user paused tiling, now and after
	// each change.
	WatchPause func(tell func(paused bool))
}

// SetSource gives the menu a daemon to ask.
func (c *Component) SetSource(source Source) {
	c.source.Store(&source)
	source.WatchPause(c.setPaused)
}

// setPaused dims the menu bar title while tiling is paused.
func (c *Component) setPaused(paused bool) {
	c.pausedMu.Lock()
	defer c.pausedMu.Unlock()

	c.paused = paused
	c.showPausedLocked()
}

// showPausedLocked queues the title's look for the main thread. The caller
// holds pausedMu, so an older state is never queued after a newer one.
func (c *Component) showPausedLocked() {
	SetDimmed(c.paused)

	if c.paused {
		SetTooltip("Mimi, tiling paused")
	} else {
		SetTooltip("Mimi")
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

	c.mLayout.SetHidden(!state.Tiling || state.Layout == "")
	c.mLayout.SetTitle("Layout: " + state.Layout)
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
