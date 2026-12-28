package daemon

import (
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/mimi/internal/config"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/native"
	"github.com/y3owk1n/mimi/internal/permissions"
)

// reloader is the single path by which a new config is applied to a running
// daemon. fsnotify, SIGHUP, and the systray's reload menu item all end up
// calling Apply, so a failed reload is reported the same way regardless of
// which trigger fired it — previously the fsnotify path returned the error
// from hooks.Registry.Reload while the SIGHUP path discarded it, leaving an
// invalid config's stale hooks in place with no signal to the user.
//
// reloader itself never logs — Apply reports outcomes purely through its
// return values, and the caller (reloadConfig, in daemon.go) is the single
// place that turns those into a log line, so every trigger logs identically.
type reloader struct {
	// mu serializes Apply. Two goroutines can ask for a reload at the same
	// moment — the config file watcher and the signal loop — and holding the
	// lock for the whole of Apply is what stops a simultaneous file save and
	// SIGHUP from interleaving into hooks from one config and executor
	// settings from another. See docs/adr/0002-reload-is-signal-mediated.md.
	mu sync.Mutex

	// running is the config the daemon started with, and is never replaced.
	// Its restart-only settings are the values actually in effect for this
	// process's lifetime, whatever a later config says, so they are what a
	// reload compares against to decide whether to ask for a restart.
	running *config.Config
	// current is the config the last successful reload applied, and running
	// until one has. It is what the daemon reports itself to be running. The
	// menu reads it on the main thread while a reload waits for a layout, so
	// reading it takes no lock.
	current atomic.Pointer[config.Config]

	pipeline *eventPipeline
	logger   *zap.SugaredLogger

	// listeners is how many event streams are connected. While any is,
	// every observer runs, so a stream sees events no config feature asks
	// for. Guarded by mu.
	listeners int
	// updateObservers switches the native observers, native.UpdateObservers
	// outside tests.
	updateObservers func(native.ObserverConfig)

	// last is how the last reload went, nil until one has run.
	last atomic.Pointer[Reload]
}

// newReloader returns the reloader for what the daemon built at startup.
//
// running is the config the daemon is about to run and must not be nil; with
// no config to compare against, Apply has nothing to say about restart-only
// settings and reports none.
func newReloader(
	running *config.Config,
	pipeline *eventPipeline,
	logger *zap.SugaredLogger,
) *reloader {
	if logger == nil {
		logger = zap.NewNop().Sugar()
	}

	built := &reloader{
		running:         running,
		pipeline:        pipeline,
		logger:          logger,
		updateObservers: native.UpdateObservers,
	}
	built.current.Store(running)

	return built
}

// Apply reloads hooks from cfg and, only once that succeeds, updates
// executor settings, native observers, the router's debounce window, and AX
// tracking to match. hooks.Registry.Reload is transactional — it leaves the
// existing hook map untouched on error — so returning immediately on
// failure means a bad config leaves every dependency exactly as it was
// rather than reloading some values but not others.
//
// Everything Apply does not touch — the logger, the pid file, the socket, the
// systray, the hook worker limit — is restart-only, because nothing else in
// the daemon reads a fresh value for it after startup either. Apply returns
// the settings cfg changes that it did not apply, by TOML key, so the caller
// can say so instead of reporting a reload that quietly did nothing. Those
// keys are derived from the config type (config.RestartOnlyChanges and
// config.ReinstallOnlyChanges); widening what Apply re-reads means retagging
// that field as reloadable in the same change.
//
// Apply is serialized: the whole of it runs under rl.mu, so a file save and a
// SIGHUP arriving together apply one config after the other rather than
// interleaving.
func (rl *reloader) Apply(cfg *config.Config) (reloadChanges, error) {
	if cfg == nil {
		return reloadChanges{}, derrors.New(derrors.CodeInvalidInput, "nil config")
	}

	rl.mu.Lock()
	defer rl.mu.Unlock()

	err := rl.pipeline.reg.Reload(cfg)
	if err != nil {
		return reloadChanges{}, derrors.Wrapf(err, derrors.CodeInvalidConfig, "reloading hooks")
	}

	rl.pipeline.executor.UpdateSettings(&cfg.Settings)
	rl.pipeline.router.SetDebounceWindow(
		time.Duration(cfg.Settings.ResizeDebounceMS) * time.Millisecond,
	)

	perm := permissions.Check()
	if !perm.Accessibility {
		warnAccessibilityGated(cfg, rl.logger)
	}

	rl.observeLocked(cfg, perm.Accessibility)

	if rl.pipeline.engines != nil {
		rl.pipeline.engines.update(cfg, perm.Accessibility)
	}

	rl.current.Store(cfg)

	return reloadChanges{
		restartOnly:   config.RestartOnlyChanges(rl.running, cfg),
		reinstallOnly: config.ReinstallOnlyChanges(rl.running, cfg),
	}, nil
}

// Listen turns every observer on for an event stream until the caller runs
// the release it returns, so the stream sees each kind of event, not only
// those the config asks for. Window events still need Accessibility.
func (rl *reloader) Listen() func() {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	rl.listeners++
	rl.observeLocked(rl.current.Load(), permissions.Check().Accessibility)

	return func() {
		rl.mu.Lock()
		defer rl.mu.Unlock()

		rl.listeners--
		rl.observeLocked(rl.current.Load(), permissions.Check().Accessibility)
	}
}

// Current is the config in effect: the last one a reload applied, or the one
// the daemon started with.
func (rl *reloader) Current() *config.Config {
	return rl.current.Load()
}

// LastReload is how the last reload went, nil until one has run.
func (rl *reloader) LastReload() *Reload {
	return rl.last.Load()
}

// reloadLayouts has the tiling engine run its layouts from their files again.
func (rl *reloader) reloadLayouts() {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	if rl.pipeline.engines != nil {
		rl.pipeline.engines.tiler.ReloadLayouts()
	}
}

// record keeps outcome as how the last reload went.
func (rl *reloader) record(outcome Reload) {
	rl.last.Store(&outcome)
}

// observeLocked switches the native and window observers to what cfg needs,
// or to every observer while an event stream listens. The caller holds mu.
func (rl *reloader) observeLocked(cfg *config.Config, accessibility bool) {
	observers := getObserverConfig(cfg)
	if rl.listeners > 0 {
		observers = native.ObserverConfig{
			AppLifecycle: true,
			Workspace:    true,
			SystemState:  true,
			Appearance:   true,
		}
	}

	rl.updateObservers(observers)

	observeWindows := accessibility && (hasWindowEvents(cfg) || rl.listeners > 0)

	rl.pipeline.axTracker.Update(observeWindows)

	if observeWindows {
		rl.pipeline.router.AttachRunning()
	}
}

// reloadChanges are the settings a reload did not apply, grouped by what the
// user has to do for each of them to take effect. They are separate lists
// rather than one because the two answers are different instructions, and
// giving the wrong one confidently is the failure this reporting exists to
// prevent (docs/adr/0003-a-setting-the-daemon-never-reads-is-reinstall-only.md).
//
// Both are empty for a reload that applied everything, and for one that
// applied nothing at all: a failed reload changed no value, so no value is
// waiting on anything.
type reloadChanges struct {
	// restartOnly names the restart-only settings the new config changes,
	// which the daemon will keep running the old values for until it restarts.
	restartOnly []string
	// reinstallOnly names the reinstall-only settings the new config changes.
	// The daemon never read them; `mimi services install` bakes them into the
	// launchd plist, so only installing the service again applies them.
	reinstallOnly []string
}

// empty reports whether the reload applied the whole config, leaving nothing
// waiting on the user.
func (c reloadChanges) empty() bool {
	return len(c.restartOnly) == 0 && len(c.reinstallOnly) == 0
}
