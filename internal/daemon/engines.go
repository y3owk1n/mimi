package daemon

import (
	"path/filepath"

	"go.uber.org/zap"

	"github.com/y3owk1n/mimi/internal/border"
	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/dropzone"
	"github.com/y3owk1n/mimi/internal/mousefocus"
	"github.com/y3owk1n/mimi/internal/native"
	"github.com/y3owk1n/mimi/internal/paths"
	"github.com/y3owk1n/mimi/internal/place"
	"github.com/y3owk1n/mimi/internal/stackbar"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// engines are the parts of the daemon that drive or draw on the desktop. The
// daemon always builds every one, so turning a section on in a reload is
// enough to start it.
type engines struct {
	tiler   *tiling.Engine
	borders *border.Engine
	zone    *dropzone.Tracker
	bars    *stackbar.Tracker
	follow  *mousefocus.Engine
	placer  *place.Engine
}

// newEngines builds the engines, each off until update turns it on. serialize
// is where their desktop work runs, so it never races an action.
func newEngines(
	cfg *config.Config,
	serialize tiling.Serializer,
	logger *zap.SugaredLogger,
) *engines {
	if logger == nil {
		logger = zap.NewNop().Sugar()
	}

	tiler := tiling.New(tiling.LiveDesktop{}, serialize, logger.Named("tiling"))
	tiler.SetStore(
		filepath.Join(filepath.Dir(paths.ExpandHome(cfg.Settings.SocketFile)), "minsizes.json"),
	)
	tiler.SetMouse(native.LeftMouseButtonDown)
	tiler.SetModifiers(native.ModifierKeys)
	tiler.SetMissionControl(native.MissionControlActive)
	tiler.SetReduceMotion(native.ReduceMotion)

	// The tiling engine tells the bars which stacks a pass ended with, so
	// they have no bus subscription.
	bars := stackbar.New(stackbar.NativeDrawer(), logger.Named("stackbar"))
	tiler.SetStacks(bars)

	return &engines{
		tiler:   tiler,
		borders: border.New(border.NativeDrawer()),
		zone: dropzone.New(
			tiler,
			dropzone.NativeDrawer(),
			dropzone.NativeMouse(),
			logger.Named("dropzone"),
		),
		bars:   bars,
		follow: mousefocus.New(mousefocus.NativeDesktop(), serialize, logger.Named("mousefocus")),
		placer: place.New(place.NativeDesktop(serialize), logger.Named("place")),
	}
}

// update hands each engine its section of cfg. Startup and every reload call
// it, so an engine added here gets both.
func (e *engines) update(cfg *config.Config, accessibilityGranted bool) {
	usable := usableConfig(cfg, accessibilityGranted)

	e.tiler.Update(usable.Tiling, usable.Settings.HookShell)
	e.borders.Update(usable.Border)
	e.zone.Update(usable.Tiling.Dropzone)
	e.bars.Update(usable.Tiling.Stackbar)
	e.follow.Update(usable.Mouse)
	e.placer.Update(usable.Tiling.Rules)
}

// usableConfig is cfg with everything that cannot run turned off. Without
// Accessibility no engine can read or move a window, and it would fail on
// every event. Without tiling there is no drop to preview and no stack to
// mark.
func usableConfig(cfg *config.Config, accessibilityGranted bool) *config.Config {
	usable := *cfg

	if !accessibilityGranted {
		usable.Tiling.Enabled = false
		usable.Tiling.Rules = nil
		usable.Border.Enabled = false
		usable.Mouse.FocusFollowsMouse = false
	}

	if !usable.Tiling.Enabled {
		usable.Tiling.Dropzone.Enabled = false
		usable.Tiling.Stackbar.Enabled = false
	}

	return &usable
}
