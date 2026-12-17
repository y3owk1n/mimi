package daemon

import (
	"context"
	"encoding/json"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/sys/unix"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/border"
	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/dropzone"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/events"
	"github.com/y3owk1n/mimi/internal/hooks"
	"github.com/y3owk1n/mimi/internal/ipc"
	"github.com/y3owk1n/mimi/internal/logging"
	"github.com/y3owk1n/mimi/internal/mousefocus"
	"github.com/y3owk1n/mimi/internal/native"
	"github.com/y3owk1n/mimi/internal/observe"
	"github.com/y3owk1n/mimi/internal/paths"
	"github.com/y3owk1n/mimi/internal/permissions"
	"github.com/y3owk1n/mimi/internal/place"
	"github.com/y3owk1n/mimi/internal/stackbar"
	"github.com/y3owk1n/mimi/internal/systray"
	"github.com/y3owk1n/mimi/internal/tiling"
)

const (
	logSubBufSize  = 128
	hookSubBufSize = 256
	tileSubBufSize = 64
	// borderSubBufSize is small on purpose. Every event asks for the same
	// sync, and the drawer folds the ones that pile up into one.
	borderSubBufSize = 16
	// borderSubName names the border subscriber, whose drops are expected
	// for the reason above.
	borderSubName = "borders"
)

// Run starts the mimi daemon: window/space observers, hooks executor, and config watcher.
func Run(cfg *config.Config, logger *zap.SugaredLogger, configPath string, version string) error {
	var (
		quitCh    <-chan struct{}
		component *systray.Component
	)

	// Check before anything takes the socket or the menu bar. A second daemon
	// would take over the first one's socket and run every hook twice.
	if pid, running := RunningPID(cfg.Settings.PIDFile); running && pid != os.Getpid() {
		return derrors.Newf(derrors.CodeActionFailed, "mimi is already running (pid %d)", pid)
	}

	runDone := make(chan error, 1)

	native.SetLogger(logger.Named("native"))
	action.SetLogger(logger.Named("action"))

	// A daemon that died in the middle of a window move can leave the Dock
	// holding the window, and the Dock drops every space switch until it
	// lets go.
	native.EndDockWindowCarry()

	warnUnknownKeys(cfg, logger)

	reload := func(ctx context.Context, path string) error {
		process, err := os.FindProcess(os.Getpid())
		if err != nil {
			return err
		}

		return process.Signal(syscall.SIGHUP)
	}

	if cfg.Systray.Enabled {
		quitChWritable := make(chan struct{})
		quitCh = quitChWritable

		requestQuit := func() {
			select {
			case <-quitChWritable:
			default:
				close(quitChWritable)
			}
		}

		component = systray.NewComponent(
			version,
			configPath,
			reload,
			requestQuit,
			cfg.Systray.ShowWorkspaceNumber,
			logger.Named("systray"),
		)
	}

	// The component, when there is one, is built above and outlives the core,
	// so a reload that lands before Cocoa has drawn the menu still has
	// somewhere to be recorded.
	reportReload := reloadReporter(component)

	go func() {
		err := runCore(cfg, logger, configPath, version, quitCh, reportReload)

		systray.Quit()

		runDone <- err
	}()

	if cfg.Systray.Enabled {
		systray.Run(component.OnReady, component.OnExit)
		component.Close()
	} else {
		systray.RunHeadless(func() {}, func() {})
	}

	return <-runDone
}

func runCore(
	cfg *config.Config,
	logger *zap.SugaredLogger,
	configPath string,
	version string,
	quitCh <-chan struct{},
	reportReload func(systray.ReloadOutcome),
) error {
	started := time.Now()

	err := writePID(cfg.Settings.PIDFile)
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeConfigIOFailed, "writing pid file")
	}
	defer removePID(cfg.Settings.PIDFile)

	obsCfg, accessibilityGranted := setupObservers(cfg, logger)
	if obsCfg == nil {
		return nil
	}

	// The IPC server is built before the pipeline because the tiling engine
	// drives the desktop through its action worker; it starts listening
	// below, once the pipeline runs.
	ipcServer := ipc.NewServer(cfg.Settings.SocketFile)

	ipcServer.SetLogger(logger.Named("ipc"))
	defer ipcServer.Shutdown()

	pipeline, ctx, cancel, err := setupEventPipeline(
		cfg,
		logger,
		accessibilityGranted,
		ipcServer.Serialize,
	)
	if err != nil {
		return err
	}
	defer cancel()

	if !accessibilityGranted {
		warnAccessibilityGated(cfg, logger)
	}

	// A tiling command from the CLI reaches the engine here, off the action
	// worker: the engine puts its own desktop work on that worker.
	ipcServer.HandleDirect(
		action.NameTiling,
		func(cmd action.Command) (json.RawMessage, error) {
			return tilingAnswer(ctx, pipeline.tiler, cmd.Tiling)
		},
	)

	go pipeline.router.Run(ctx)
	go pipeline.executor.Run(ctx, pipeline.hookSub)
	go pipeline.tiler.Run(ctx, pipeline.tileSub)
	go pipeline.borders.Run(ctx, pipeline.borderSub)
	go pipeline.follow.Run(ctx, native.MouseMoves())
	go pipeline.placer.Run(ctx, pipeline.placeSub)
	go logging.WriteEventLog(ctx, pipeline.logSub, cfg.Settings.EventLogFile, logger)

	defer pipeline.zone.Close()

	cfgReloader := newReloader(
		cfg,
		pipeline.reg,
		pipeline.executor,
		pipeline.axTracker,
		pipeline.router,
		pipeline.tiler,
		pipeline.borders,
		pipeline.zone,
		pipeline.bars,
		pipeline.follow,
		pipeline.placer,
		logger,
	)

	// A client asking for events gets them as they happen, from a
	// subscription of its own that ends when it hangs up.
	ipcServer.HandleStream(action.NameEvents, eventStream(pipeline.bus, cfgReloader.Listen))

	// The status request drives nothing, so the connection answers it off
	// the action worker, from the config the last reload applied.
	ipcServer.HandleDirect(
		action.NameStatus,
		func(action.Command) (json.RawMessage, error) {
			return statusAnswer(
				version,
				configPath,
				started,
				accessibilityGranted,
				permissions.Check().Accessibility,
				cfgReloader.Current,
				cfgReloader.LastReload,
			)
		},
	)

	onChange := func() {
		reloadConfig(configPath, cfgReloader, reloadTriggerFsnotify, reportReload, logger)
	}

	watcher := config.NewWatcher(configPath, onChange, logger.Named("config"))
	go func() {
		err := watcher.Run(ctx)
		if err != nil {
			logger.Warnw("config watcher not running, edits will not reload", "err", err)
		}
	}()

	go func() {
		err := ipcServer.Run(ctx)
		if err != nil && ctx.Err() == nil {
			logger.Warnw("IPC server stopped", "err", err)
		}
	}()

	runSignalLoop(cancel, quitCh, cfgReloader, pipeline, logger, configPath, reportReload)

	return nil
}

func setupObservers(cfg *config.Config, logger *zap.SugaredLogger) (*native.ObserverConfig, bool) {
	perm := permissions.Check()

	accessibilityGranted := perm.Accessibility

	var accessibilityPrompt func() bool
	if !accessibilityGranted {
		accessibilityPrompt = func() bool {
			choice := permissions.ShowAccessibilityStartupAlert()

			return choice == permissions.AccessibilityStartupGranted
		}
	}

	obsCfg := getObserverConfig(cfg)
	if !native.StartObservers(obsCfg, accessibilityPrompt) {
		// Only the startup Accessibility prompt stops the observers, and
		// only when the user does not grant access.
		logger.Infow("shutting down", "trigger", "accessibility_prompt")

		return nil, false
	}

	perm = permissions.Check()

	return &obsCfg, perm.Accessibility
}

// eventPipeline bundles the dependencies setupEventPipeline wires together:
// the event bus, the hook registry and its executor, the AX tracker and
// router that react to window state, the tiling engine, the border engine,
// and the four subscribers that drain the bus. Packaging them here means callers — runCore and, in turn, the
// reloader — pass the bundle once instead of threading the same handful of
// pointers by hand through every call site, which is how the fsnotify and
// SIGHUP reload paths drifted from each other in the first place.
type eventPipeline struct {
	bus       *events.Bus
	axTracker *observe.AXTracker
	router    *observe.Router
	reg       *hooks.Registry
	executor  *hooks.Executor
	tiler     *tiling.Engine
	borders   *border.Engine
	zone      *dropzone.Tracker
	bars      *stackbar.Tracker
	follow    *mousefocus.Engine
	placer    *place.Engine
	placeSub  events.Subscriber
	logSub    events.Subscriber
	hookSub   events.Subscriber
	tileSub   events.Subscriber
	borderSub events.Subscriber
}

// setupEventPipeline wires the pipeline. serialize is where the tiling
// engine's desktop work runs, the IPC server's action worker in the daemon;
// nil runs it in the engine's own goroutine, which the tests accept.
func setupEventPipeline(
	cfg *config.Config,
	logger *zap.SugaredLogger,
	accessibilityGranted bool,
	serialize tiling.Serializer,
) (*eventPipeline, context.Context, context.CancelFunc, error) {
	axEnabled := accessibilityGranted && hasWindowEvents(cfg)

	bus := events.NewBus()
	bus.SetDropHandler(dropLogger(logger))

	axTracker := observe.NewAXTracker(axEnabled)
	router := observe.NewRouterWithDebounce(
		bus,
		axTracker,
		logger.Named("observe"),
		time.Duration(cfg.Settings.ResizeDebounceMS)*time.Millisecond,
	)
	// A failed lookup leaves the event without its display fields, which a
	// hook's display filter then reads as a mismatch.
	queryDisplays := func() ([]action.DisplayEntry, error) {
		displays, err := action.QueryDisplays()
		if err != nil {
			logger.Debugw("display lookup failed, event carries no display", "err", err)
		}

		return displays, err
	}

	router.SetEnricher(events.DisplayChanged, displayChangeEvent(queryDisplays))

	for _, kind := range config.HookKinds {
		if kind.Group == config.GroupWindow || kind.Group == config.GroupWorkspace {
			router.SetEnricher(kind.Kind, displayIndexEvent(queryDisplays))
		}
	}

	reg := hooks.NewRegistry()

	err := reg.Reload(cfg)
	if err != nil {
		return nil, nil, nil, derrors.Wrapf(err, derrors.CodeInvalidConfig, "loading hooks")
	}

	executor := hooks.NewExecutor(reg, &cfg.Settings, logger.Named("hooks"))

	// Subscribe the executor with a kind filter so the bus can drop events
	// for which no hooks are registered, avoiding a channel send on the
	// hot path of high-frequency events.
	hookSub := bus.SubscribeNamed("hooks", hookSubBufSize, reg.KindFilter())

	// The tiling engine is always built and subscribed, so that enabling
	// [tiling] on a reload is enough to start it; its filter admits nothing
	// while it is disabled. Without Accessibility it stays disabled whatever
	// the config says: it could read no window, and would log a failure on
	// every event.
	tiler := tiling.New(tiling.LiveDesktop{}, serialize, logger.Named("tiling"))
	tiler.SetStore(
		filepath.Join(filepath.Dir(paths.ExpandHome(cfg.Settings.SocketFile)), "minsizes.json"),
	)
	tiler.Update(tilingConfigFor(cfg, accessibilityGranted), cfg.Settings.HookShell)
	tileSub := bus.SubscribeNamed("tiling", tileSubBufSize, tiler.KindFilter())

	// The border engine is likewise always built and subscribed, and admits
	// nothing while disabled. A drag reaches it ahead of the debounce, so
	// a border follows the window rather than catching up when it settles.
	borders := border.New(border.NativeDrawer())
	borders.Update(borderConfigFor(cfg, accessibilityGranted))
	borderSub := bus.SubscribeNamed(borderSubName, borderSubBufSize, borders.KindFilter())

	// The drop zone hears the same raw drags, and previews the drop with
	// the tiling engine while the button is down.
	tiler.SetMouse(native.LeftMouseButtonDown)
	tiler.SetModifiers(native.ModifierKeys)
	tiler.SetMissionControl(native.MissionControlActive)

	zone := dropzone.New(
		tiler,
		dropzone.NativeDrawer(),
		dropzone.NativeMouse(),
		logger.Named("dropzone"),
	)
	zone.Update(dropzoneConfigFor(cfg, accessibilityGranted))
	router.SetRawListener(func(events.Event) {
		borders.Nudge()
		zone.Nudge()
	})

	// The stack indicator is drawn from the stacks a pass ends with, so the
	// engine tells it rather than the bus.
	bars := stackbar.New(stackbar.NativeDrawer(), logger.Named("stackbar"))
	bars.Update(stackbarConfigFor(cfg, accessibilityGranted))
	tiler.SetStacks(bars)

	// Focus follows the pointer through the same action path a hotkey
	// takes, on the same worker, so it never races an action.
	follow := mousefocus.New(mousefocus.NativeDesktop(), serialize, logger.Named("mousefocus"))
	follow.Update(mouseConfigFor(cfg, accessibilityGranted))

	// Windows a rule sends to a space or a display go there as they are
	// created. The moves go through the action worker like any action.
	placer := place.New(place.NativeDesktop(serialize), logger.Named("place"))
	placer.Update(placementRulesFor(cfg, accessibilityGranted))
	placeSub := bus.SubscribeNamed("placer", borderSubBufSize, placer.KindFilter())

	// The event log is opt-in via [settings].event_log_file. When it is set,
	// the daemon writes every event so the user can replay what happened.
	// When it is unset, the
	// always-false filter prevents the bus from sending into a channel
	// nobody reads, eliminating a source of silent drops.
	logPath := cfg.Settings.EventLogFile

	var logSub events.Subscriber

	if logPath != "" {
		logSub = bus.SubscribeNamed("event log", logSubBufSize, nil)
	} else {
		logSub = bus.SubscribeWithFilter(
			hookSubBufSize,
			func(_ events.EventKind) bool { return false },
		)
	}

	ctx, cancel := context.WithCancel(context.Background())

	pipeline := &eventPipeline{
		bus:       bus,
		axTracker: axTracker,
		router:    router,
		reg:       reg,
		executor:  executor,
		tiler:     tiler,
		borders:   borders,
		zone:      zone,
		bars:      bars,
		follow:    follow,
		placer:    placer,
		placeSub:  placeSub,
		logSub:    logSub,
		hookSub:   hookSub,
		tileSub:   tileSub,
		borderSub: borderSub,
	}

	return pipeline, ctx, cancel, nil
}

// reloadTrigger names which route into the daemon fired a reload. It closes
// the set of triggers that can call reloadConfig — fsnotify and SIGHUP today
// — over a bare string so a new call site can't drift in an ad hoc label.
type reloadTrigger string

const (
	reloadTriggerFsnotify reloadTrigger = "fsnotify"
	reloadTriggerSighup   reloadTrigger = "sighup"
)

// The four things a reload can report. They are constants so that the tests
// that pin which outcome a given config produces name the outcome rather than
// repeating its wording.
//
// The reinstall line names the command, because that is the whole of what
// distinguishes it: a restart does not apply a reinstall-only setting, so
// saying "restart required" here would be a specific, confident, wrong
// instruction (docs/adr/0003-a-setting-the-daemon-never-reads-is-reinstall-only.md).
const (
	reloadFailedMessage            = "config reload failed"
	reloadedMessage                = "config reloaded"
	reloadRestartRequiredMessage   = "config reloaded, restart required for changed restart-only settings"
	reloadReinstallRequiredMessage = "config reloaded, run `mimi services install` for changed reinstall-only settings"
)

// reloadConfig loads the config at configPath, applies it, and logs the
// outcome. It is the one place all three of those happen: fsnotify's onChange
// and the SIGHUP handler both call it, so a config that will not parse and a
// config that will not apply are reported the same way, by the same line,
// naming the trigger that noticed — previously the watcher logged parse
// failures itself, without a trigger, while apply failures were logged here.
//
// A reload that changes a setting it cannot apply is not a plain success: the
// daemon has applied everything it can and the rest keeps its old value, so it
// says so and names those settings — one line per thing the user would have to
// do, since a restart and a reinstall are different actions and a config can
// ask for both at once. The names are mimi's own; the values the user gave
// them stay out of the log.
// The outcome also goes to reportReload, which is how a surface with no log in front
// of it — the systray menu — can show what the last reload did. It travels one
// way and carries the outcome alone: reporting is the daemon telling, never a
// caller asking, and no config content rides along
// (docs/adr/0002-reload-is-signal-mediated.md).
func reloadConfig(
	configPath string,
	cfgReloader *reloader,
	trigger reloadTrigger,
	reportReload func(systray.ReloadOutcome),
	logger *zap.SugaredLogger,
) {
	newCfg, err := config.Load(configPath)

	var changes reloadChanges

	if err == nil {
		changes, err = cfgReloader.Apply(newCfg)
	}

	outcome := Reload{At: time.Now(), Trigger: string(trigger)}

	if err != nil {
		logger.Warnw(reloadFailedMessage, "trigger", trigger, "err", err)
		reportReload(systray.ReloadOutcomeFailed)

		outcome.Error = derrors.Message(err)
		cfgReloader.record(outcome)

		return
	}

	outcome.OK = true
	outcome.RestartOnly = changes.restartOnly
	outcome.ReinstallOnly = changes.reinstallOnly
	cfgReloader.record(outcome)

	warnUnknownKeys(newCfg, logger)

	if changes.empty() {
		logger.Infow(reloadedMessage, "trigger", trigger)
	}

	if len(changes.restartOnly) > 0 {
		logger.Warnw(
			reloadRestartRequiredMessage,
			"trigger", trigger,
			"restart_only", changes.restartOnly,
		)
	}

	if len(changes.reinstallOnly) > 0 {
		logger.Warnw(
			reloadReinstallRequiredMessage,
			"trigger", trigger,
			"reinstall_only", changes.reinstallOnly,
		)
	}

	reportReload(reloadOutcomeFor(changes))
}

// reloadOutcomeFor is the single outcome the tray's one status line gets for a
// reload that succeeded.
//
// A config that changes both a restart-only and a reinstall-only setting has
// two answers and one line to say them in, and this picks the restart: it is
// the instruction that holds however the daemon was started, where `mimi
// services install` means nothing to someone running `mimi start` by hand. The
// log names both either way, and it is the surface with room to.
func reloadOutcomeFor(changes reloadChanges) systray.ReloadOutcome {
	switch {
	case len(changes.restartOnly) > 0:
		return systray.ReloadOutcomeRestartRequired
	case len(changes.reinstallOnly) > 0:
		return systray.ReloadOutcomeReinstallRequired
	default:
		return systray.ReloadOutcomeApplied
	}
}

// reloadReporter is where a reload's outcome goes. With a tray, that is the
// component, which holds the outcome and shows it in the menu; with
// [systray] enabled = false there is no component and the outcome is dropped.
// Every reload reports through one of these two, so the reload path never has
// to know which of them it has.
func reloadReporter(component *systray.Component) func(systray.ReloadOutcome) {
	if component == nil {
		return func(systray.ReloadOutcome) {}
	}

	return component.ReportReload
}

// warnUnknownKeys notes that the config sets keys mimi does not recognize, and
// asks for hook kinds mimi does not have. The daemon runs anyway on what it
// did understand, so this is a warning rather than a refusal to start. `mimi
// config validate` is the one that fails.
//
// The keys themselves stay out of the log -- they are the user's config text.
// The count says something is wrong, and for hook kinds the recognized set
// says what is allowed, which is enough to send someone to validate.
func warnUnknownKeys(cfg *config.Config, logger *zap.SugaredLogger) {
	if len(cfg.UnknownKeys) > 0 {
		logger.Warnw(
			"config sets keys mimi does not recognize, they are ignored",
			"count", len(cfg.UnknownKeys),
		)
	}

	if len(cfg.UnknownHookKeys) == 0 {
		return
	}

	logger.Warnw(
		"config names hook kinds that do not exist, those hooks will never fire",
		"count", len(cfg.UnknownHookKeys),
		"recognized", strings.Join(config.HookKindNames(), "|"),
	)
}

func runSignalLoop(
	cancel context.CancelFunc,
	quitCh <-chan struct{},
	cfgReloader *reloader,
	pipeline *eventPipeline,
	logger *zap.SugaredLogger,
	configPath string,
	reportReload func(systray.ReloadOutcome),
) {
	sigCh := make(chan os.Signal, 1)

	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(sigCh)

	for {
		select {
		case <-quitCh:
			logger.Infow("shutting down", "trigger", "systray")
			shutdown(cancel, pipeline, logger)

			return
		case sig := <-sigCh:
			if sig == syscall.SIGHUP {
				reloadConfig(configPath, cfgReloader, reloadTriggerSighup, reportReload, logger)

				continue
			}

			logger.Infow("shutting down", "signal", sig)
			shutdown(cancel, pipeline, logger)

			return
		}
	}
}

func shutdown(cancel context.CancelFunc, pipeline *eventPipeline, logger *zap.SugaredLogger) {
	cancel()
	native.StopObservers()
	logEventDropCounts(native.EventDropCount(), pipeline.bus.DropCount(), logger)
	pipeline.bus.Unsubscribe(pipeline.logSub)
	pipeline.bus.Unsubscribe(pipeline.hookSub)
	pipeline.bus.Unsubscribe(pipeline.tileSub)
	pipeline.bus.Unsubscribe(pipeline.borderSub)
}

// logEventDropCounts logs the native observer's and the event bus's drop
// counters as distinct fields. Shutdown is the first — and, per #94, the
// only — place either count becomes observable: the native counter lives in
// the daemon process's own address space (mimi status runs in the CLI
// process and can never see it), and the bus has no other reader.
// dropLogger logs the first event each subscriber drops as a warning, since a
// hook or an engine then missed something. It logs every later drop at debug,
// since a subscriber that is behind drops many in a row. The borders drop by
// design, so it logs all of theirs at debug.
func dropLogger(logger *zap.SugaredLogger) func(string, events.EventKind, int) {
	var (
		warnedMu sync.Mutex
		warned   = map[string]bool{}
	)

	return func(name string, kind events.EventKind, buffer int) {
		warnedMu.Lock()
		first := !warned[name] && name != borderSubName
		warned[name] = true
		warnedMu.Unlock()

		log := logger.Debugw
		if first {
			log = logger.Warnw
		}

		log(
			"event dropped, a subscriber is behind",
			"subscriber",
			name,
			"kind",
			kind,
			"buffer",
			buffer,
		)
	}
}

func logEventDropCounts(nativeDropped, busDropped int64, logger *zap.SugaredLogger) {
	level := zapcore.InfoLevel
	if nativeDropped > 0 || busDropped > 0 {
		level = zapcore.WarnLevel
	}

	logger.Logw(
		level,
		"event drop counts",
		"native_dropped", nativeDropped,
		"bus_dropped", busDropped,
	)
}

func writePID(path string) error {
	path = paths.ExpandHome(path)

	err := os.MkdirAll(filepath.Dir(path), 0o755) //nolint:mnd
	if err != nil {
		return err
	}

	return os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644) //nolint:mnd
}

func removePID(path string) {
	_ = os.Remove(paths.ExpandHome(path))
}

// RunningPID reads the pid from the PID file at path and reports whether that
// process is a running mimi. After a crash the file names a process that has
// exited, or another program that has taken the pid since, and neither
// counts. The pid is 0 when there is no file to read.
func RunningPID(path string) (int, bool) {
	data, err := os.ReadFile(paths.ExpandHome(path))
	if err != nil {
		return 0, false
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0, false
	}

	name, alive := processName(pid)
	if !alive {
		return pid, false
	}

	own, found := processName(os.Getpid())

	return pid, found && name == own
}

// processName is the short command name the kernel keeps for pid, false
// when no process has that pid.
func processName(pid int) (string, bool) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || int(info.Proc.P_pid) != pid {
		return "", false
	}

	return unix.ByteSliceToString(info.Proc.P_comm[:]), true
}

// hasWindowEvents reports whether anything in cfg needs the AX window
// observers: a window hook, the tiling engine, or the borders, which wake on
// the same events.
func hasWindowEvents(cfg *config.Config) bool {
	return cfg.Hooks.HasGroup(config.GroupWindow) || cfg.Tiling.Enabled || cfg.Border.Enabled ||
		cfg.Mouse.FocusFollowsMouse ||
		config.AnyPlaces(cfg.Tiling.Rules)
}

// warnAccessibilityGated warns about each feature cfg turns on that cannot
// run without Accessibility, at startup and on every reload while the
// permission is missing.
func warnAccessibilityGated(cfg *config.Config, logger *zap.SugaredLogger) {
	gated := []struct {
		feature string
		on      bool
	}{
		{"tiling", cfg.Tiling.Enabled},
		{"borders", cfg.Border.Enabled},
		{"window hooks", cfg.Hooks.HasGroup(config.GroupWindow)},
		{"focus follows mouse", cfg.Mouse.FocusFollowsMouse},
	}

	for _, each := range gated {
		if each.on {
			logger.Warnw(
				"accessibility permission not granted, feature disabled",
				"feature",
				each.feature,
			)
		}
	}
}

// borderConfigFor is the [border] section as the engine gets it: as
// written, except that without Accessibility it is disabled, since the
// focused window and every move come from the window observers.
func borderConfigFor(cfg *config.Config, accessibilityGranted bool) config.BorderConfig {
	borderCfg := cfg.Border
	if !accessibilityGranted {
		borderCfg.Enabled = false
	}

	return borderCfg
}

// dropzoneConfigFor is the [tiling.dropzone] section as the tracker gets
// it: as written, except that without Accessibility, or with tiling off, it
// is disabled.
func dropzoneConfigFor(cfg *config.Config, accessibilityGranted bool) config.DropzoneConfig {
	zoneCfg := cfg.Tiling.Dropzone
	if !accessibilityGranted || !cfg.Tiling.Enabled {
		zoneCfg.Enabled = false
	}

	return zoneCfg
}

// stackbarConfigFor is the [tiling.stackbar] section as the indicator gets
// it: as written, except that without Accessibility, or with tiling off,
// there are no stacks to mark and it is disabled.
func stackbarConfigFor(cfg *config.Config, accessibilityGranted bool) config.StackbarConfig {
	barCfg := cfg.Tiling.Stackbar
	if !accessibilityGranted || !cfg.Tiling.Enabled {
		barCfg.Enabled = false
	}

	return barCfg
}

// placementRulesFor is the [[tiling.rules]] entries as the placer gets
// them: as written, or none without Accessibility, since the creations it
// acts on come through the window observers.
func placementRulesFor(cfg *config.Config, accessibilityGranted bool) []config.TilingRule {
	if !accessibilityGranted {
		return nil
	}

	return cfg.Tiling.Rules
}

// mouseConfigFor is the [mouse] section as the engine gets it: as written,
// except that without Accessibility it is off, since focusing needs it.
func mouseConfigFor(cfg *config.Config, accessibilityGranted bool) config.MouseConfig {
	mouseCfg := cfg.Mouse
	if !accessibilityGranted {
		mouseCfg.FocusFollowsMouse = false
	}

	return mouseCfg
}

// tilingConfigFor is the [tiling] section as the engine gets it: as written,
// except that without Accessibility it is disabled.
func tilingConfigFor(cfg *config.Config, accessibilityGranted bool) config.TilingConfig {
	tilingCfg := cfg.Tiling
	if !accessibilityGranted {
		tilingCfg.Enabled = false
	}

	return tilingCfg
}

func hasAppEvents(cfg *config.Config) bool {
	return cfg.Hooks.HasGroup(config.GroupApp)
}

func getObserverConfig(cfg *config.Config) native.ObserverConfig {
	return native.ObserverConfig{
		// Window hooks need the app-lifecycle observer too, not just the AX
		// observers: AX observers attach per process, so the daemon relies on
		// launch and terminate notifications to attach and detach them. This
		// union is policy, which is why it lives here rather than as a column
		// on config.HookKinds.
		AppLifecycle: hasWindowEvents(cfg) || hasAppEvents(cfg),
		// Always on, because space recent needs to hear every switch, not
		// only when a workspace hook or the tiling engine asks.
		Workspace: true,
		// The tiling engine lays the desktop out again when a display
		// comes or goes, so it needs the system observer as a system hook
		// does.
		SystemState: cfg.Hooks.HasGroup(config.GroupSystem) || cfg.Tiling.Enabled,
		Appearance:  len(cfg.Hooks.AppearanceChanged) > 0,
	}
}

// tilingAnswer runs one tiling command against the engine and returns what it
// answered with, which is nothing for the kinds that only do something.
//
// The reads live here rather than in internal/action because the state they
// report is the daemon's own. An engine in a CLI process holds none, so there
// is nothing for a direct path to answer with (see
// docs/adr/0005-engine-state-is-read-over-the-socket.md).
func tilingAnswer(
	ctx context.Context,
	tiler *tiling.Engine,
	args action.TilingArgs,
) (json.RawMessage, error) {
	switch args.Kind {
	case action.TilingState:
		return json.Marshal(tiler.State())
	case action.TilingReset:
		dropped, err := tiler.Reset(args.All)
		if err != nil {
			return nil, err
		}

		return json.Marshal(map[string]int{"dropped": dropped})
	default:
		return nil, tiler.Command(ctx, tiling.EventFromArgs(args))
	}
}
