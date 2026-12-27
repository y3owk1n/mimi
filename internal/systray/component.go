package systray

import (
	"context"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
)

// Component owns Mimi's system tray menu.
type Component struct {
	version             string
	configPath          string
	requestReload       func(context.Context, string) error
	quit                func()
	logger              *zap.SugaredLogger
	showWorkspaceNumber bool

	ctx    context.Context //nolint:containedctx // Ties menu event goroutine to tray lifecycle.
	cancel context.CancelFunc

	// now reads the wall clock a reload is stamped with. A field so a test can
	// pin the rendered time without waiting for one.
	now func() time.Time

	// reloadMu guards the last reload and the item that shows it. The daemon
	// reports from its reload goroutine while Cocoa builds the menu on the
	// main thread, so both are written from either side.
	reloadMu   sync.Mutex
	lastReload *reloadStatus

	// source is nil until the daemon has built what the menu asks about.
	source atomic.Pointer[Source]
	// paused is whether the title is dimmed. The daemon may say so before Cocoa
	// has made the title.
	lookMu sync.Mutex
	paused bool
	// broken is whether the title has a warning sign.
	broken bool
	// badConfig is whether the last reload failed, which adds the sign too.
	badConfig bool

	mAccessibility *MenuItem
	mTileSeparator *MenuItem
	mTile          *MenuItem
	mLayout        *MenuItem
	mFixLayout     *MenuItem
	// mLayouts is the items of the layout submenu. Only the main thread uses it.
	mLayouts []*MenuItem

	mAbout        *MenuItem
	mOpenConfig   *MenuItem
	mHelp         *MenuItem
	mSourceCode   *MenuItem
	mTilingGuide  *MenuItem
	mConfigDocs   *MenuItem
	mCLI          *MenuItem
	mReloadConfig *MenuItem
	mReloadStatus *MenuItem
	mQuit         *MenuItem
}

// NewComponent creates a system tray menu component.
func NewComponent(
	version string,
	configPath string,
	requestReload func(context.Context, string) error,
	quit func(),
	showWorkspaceNumber bool,
	logger *zap.SugaredLogger,
) *Component {
	if logger == nil {
		logger = zap.NewNop().Sugar()
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &Component{
		version:             version,
		configPath:          configPath,
		requestReload:       requestReload,
		quit:                quit,
		showWorkspaceNumber: showWorkspaceNumber,
		logger:              logger,
		ctx:                 ctx,
		cancel:              cancel,
		now:                 time.Now,
	}
}

// OnReady builds the tray menu when Cocoa is ready.
func (c *Component) OnReady() {
	c.mAbout = AddMenuItem("About Mimi")

	c.addTilingItems()

	AddSeparator()

	c.mOpenConfig = AddMenuItem("Open Config")
	c.mOpenConfig.SetShortcut(",")

	c.mReloadConfig = AddMenuItem("Reload Config")
	c.mReloadConfig.SetShortcut("r")

	// The outcome of the daemon's last reload, whichever trigger fired it.
	// The core starts before Cocoa is ready, so there may be one already.
	c.adoptReloadStatusItem(AddMenuItem(""))

	AddSeparator()

	c.mHelp = AddMenuItem("Help")
	c.mTilingGuide = c.mHelp.AddSubMenuItem("Tiling Guide")
	c.mConfigDocs = c.mHelp.AddSubMenuItem("Config Reference")
	c.mCLI = c.mHelp.AddSubMenuItem("Command Reference")
	c.mHelp.AddSeparator()
	c.mSourceCode = c.mHelp.AddSubMenuItem("Source Code")

	AddSeparator()

	c.mQuit = AddMenuItem("Quit Mimi")
	c.mQuit.SetShortcut("q")

	c.setTrayTitle()
	c.lookMu.Lock()
	c.showLookLocked()
	c.lookMu.Unlock()

	onMenuOpen.Store(c.refresh)

	go c.handleEvents()

	if c.showWorkspaceNumber {
		StartWorkspaceTitleObserver()
	}
}

// OnExit stops menu event handling.
func (c *Component) OnExit() {
	if c.showWorkspaceNumber {
		StopWorkspaceTitleObserver()
	}

	c.cancel()
}

// Close stops menu event handling.
func (c *Component) Close() {
	if c.showWorkspaceNumber {
		StopWorkspaceTitleObserver()
	}

	c.cancel()
}

func (c *Component) handleEvents() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.mAbout.ClickedCh:
			ShowAboutPanel(c.version)
		case <-c.mOpenConfig.ClickedCh:
			c.openConfig()
		case <-c.mSourceCode.ClickedCh:
			c.openURL("https://github.com/y3owk1n/mimi", "source code")
		case <-c.mTilingGuide.ClickedCh:
			c.openURL("https://github.com/y3owk1n/mimi/blob/main/docs/TILING.md", "tiling guide")
		case <-c.mConfigDocs.ClickedCh:
			c.openURL(
				"https://github.com/y3owk1n/mimi/blob/main/docs/CONFIGURATION.md",
				"configuration docs",
			)
		case <-c.mCLI.ClickedCh:
			c.openURL("https://github.com/y3owk1n/mimi/blob/main/docs/CLI.md", "CLI docs")
		case <-c.mAccessibility.ClickedCh:
			c.openURL(
				"x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility",
				"accessibility settings",
			)
		case <-c.mTile.ClickedCh:
			c.toggleTiling()
		case <-c.mFixLayout.ClickedCh:
			c.fixLayout()
		case <-c.mReloadConfig.ClickedCh:
			c.handleReloadConfig()
		case <-c.mQuit.ClickedCh:
			c.quit()

			return
		}
	}
}

// setTrayTitle writes the title when it is a fixed one. With the space number
// on, the workspace title observer writes it as it starts, and a title
// written here as well would land after it and replace it.
func (c *Component) setTrayTitle() {
	if !c.showWorkspaceNumber {
		SetTitle("M")
	}
}

func (c *Component) openURL(url string, label string) {
	go func() {
		err := exec.CommandContext(c.ctx, "/usr/bin/open", url).Run()
		if err != nil {
			c.logger.Warnw("link not opened", "label", label, "err", err)
		}
	}()
}

// openConfig opens the config in the application macOS uses for TOML files, or
// in the default text editor when there is none.
func (c *Component) openConfig() {
	go func() {
		err := exec.CommandContext(c.ctx, "/usr/bin/open", "--", c.configPath).Run()
		if err != nil {
			err = exec.CommandContext(c.ctx, "/usr/bin/open", "-t", "--", c.configPath).Run()
		}

		if err != nil {
			c.logger.Warnw("config not opened", "err", err)
		}
	}()
}

// handleReloadConfig asks the daemon to reload its config. The menu item is a
// reload trigger and nothing more: it signals and returns, so it learns whether
// the ask was delivered but never whether the config was applied. It therefore
// reports a requested reload, the same thing `mimi config reload` prints. See
// docs/adr/0002-reload-is-signal-mediated.md.
func (c *Component) handleReloadConfig() {
	err := c.requestReload(c.ctx, c.configPath)
	if err != nil {
		c.logger.Warnw("config reload request failed", "err", err)

		return
	}

	c.logger.Info("config reload requested")
}
