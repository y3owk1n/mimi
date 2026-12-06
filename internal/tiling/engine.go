package tiling

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/events"
	"github.com/y3owk1n/mimi/internal/shellexec"
)

// Desktop is what the engine needs from the machine: the three reads and the
// one write a layout is built on. The real one is action's queries and
// apply_frames; the tests use a fake.
type Desktop interface {
	Windows() (action.WindowsInfo, error)
	Displays() ([]action.DisplayEntry, error)
	ActiveSpaces() (map[uint32]int, error)
	ActiveSpaceIDs() (map[uint32]uint64, error)
	FullScreenDisplays() (map[uint32]bool, error)
	Margins() (action.MarginsInfo, error)
	Apply(frames []action.WindowFrame, animation *action.Animation) error
	Focus(number uint32) error
}

// lander is a Desktop that can tell when the windows an animated Apply
// set moving have landed. WaitLanded blocks until they have, or timeout
// passes, and reports when the last one landed and whether every one has.
// On a Desktop without it, the engine assumes the windows land within
// twice the animation's length.
type lander interface {
	WaitLanded(timeout time.Duration) (time.Time, bool)
}

// Serializer runs fn where the desktop is safe to drive. The daemon hands in
// the IPC server's action worker, so a pass never interleaves with an action
// arriving over the socket; nil runs fn where it stands.
type Serializer func(fn func() error) error

// Engine runs the layout on window events. It is safe to use from several
// goroutines: Update replaces the configuration under a lock, and Run and
// Pass take the same lock for each pass.
type Engine struct {
	desktop   Desktop
	serialize Serializer
	logger    *zap.SugaredLogger

	mu sync.Mutex
	// enabled and onDrag are atomic so the bus filter reads them without
	// waiting for a pass to release mu.
	enabled atomic.Bool
	// gap is tiling.gap when set; nil follows the macOS margin.
	gap *int
	// rules is tiling.rules compiled: which windows the layout never sees.
	rules []config.Rule
	// animation is how the frames move, or nil to move them at once.
	animation *action.Animation
	// configured reports whether Update has run at all, which is what tells
	// the startup pass from a reload's.
	configured bool
	// layouts is the part of the [tiling] section that says which program
	// runs where, the default and the per-display and per-space entries.
	layouts config.TilingConfig
	// programs is a Layout per distinct command line the config names,
	// built on Update. In resident mode each is one kept-running process,
	// so a reload or shutdown can stop it.
	programs  map[string]Layout
	residents map[string]*Resident
	// pending is each command a pass is waiting to run for, by name. A
	// command that arrives while one of its name already waits is dropped:
	// a held key sends them faster than passes run, and without this they
	// queue up and keep scrolling after the key is released.
	pendingMu sync.Mutex
	pending   map[string]bool
	settle    time.Duration
	// states is what the layout returned last time, keyed by display and
	// the space in front on it (stateKey), so a space switched on one
	// display never touches what the other remembers.
	states map[string]json.RawMessage
	// writes counts the state writes made, and writtenAt is the count at
	// which each key was last written, so keepState can drop whichever
	// space went longest without one. The window server never names a
	// destroyed space again and never reuses its identifier, so without
	// this the map would only ever grow.
	writes    uint64
	writtenAt map[string]uint64
	// unmanaged is every window the layout said it is leaving alone, by
	// number, as of the last run that was given that window. The engine
	// watches nothing in here. It raises no pass for a drag of one and
	// previews no drop zone over one.
	//
	// An entry for a window that has closed stays until the number is
	// given to a run again, which it never is. That costs a few bytes and
	// nothing else, because the window server counts window numbers up and
	// does not hand one out twice.
	unmanaged map[uint32]bool
	// stacks is the stacks the layout last named, by display, so a run for
	// one display never speaks for another's, each with the frame its
	// windows share. The indicator is drawn from these and they are handed
	// back on the next input.
	stacks map[uint32][]PlacedStack
	// stacker is what draws the stacks a layout named. It is asked how much
	// of a frame the cards behind need before the frames are written, and
	// told what to draw after. nil draws nothing and reserves nothing,
	// which is the CLI's engine and any build with the mark switched off.
	stacker Stacker
	// seen is every window the last pass laid out, by number, nil before the
	// first, so the engine can tell a window that took another's place from a
	// new one.
	seen map[uint32]seenWindow
	// listed is the number of every window the last pass read, windows the
	// rules keep out included, nil before the first. A window_created pass
	// waits until the window it was raised for joins this list.
	listed map[uint32]bool
	// titles is every window's title as the last full read had it, by
	// number, for a preview that would rather not ask the applications.
	titles map[uint32]string

	// onDrag is whether a window the user moved or resized runs a pass.
	onDrag atomic.Bool
	// displays names the displays the last pass read, so the windows macOS
	// moves when one is plugged in or unplugged are not taken for a drag.
	displays string
	// visible is each display's visible frame by index, from the last read,
	// which bounds what a window can be said to have refused.
	visible map[int]action.Frame
	// modifiers reports the modifier keys held, read while the button is
	// down so a drag's settled event can carry them.
	modifiers func() []string
	// dragMods is the modifiers last seen held during the drag in
	// progress, handed to the event the drag settles into.
	dragMods []string
	// mouseDown reports whether the left button is held, which is when a
	// settled drag is still going on; nil never is.
	mouseDown func() bool
	// missionControl reports whether Mission Control or App Expose is up.
	// No pass runs while it is. nil never is.
	missionControl func() bool
	// applied is where every window the engine last wrote actually landed,
	// read back rather than as requested, keyed by window number; and
	// appliedAt is when. Together they tell the engine's own resizes from
	// the user's.
	applied   map[uint32]action.Frame
	appliedAt time.Time
	// requested is the frame every window in applied was last asked to
	// take, and minSizes what each window kept instead of a smaller size
	// it was asked for, on either axis. A layout that reads minSizes can
	// give the window that much and share the rest out, rather than have
	// it overlap a neighbor.
	requested map[uint32]action.Frame
	minSizes  map[uint32]action.MinSize
	// appMinSizes is the largest minimum any window of an application has
	// shown, by bundle identifier, and store is the file it is kept in
	// between daemons, or empty to keep it in memory only. A window with
	// no record of its own is handed its application's, so an app seen
	// once is laid out right the first time its windows are, rather than
	// once more after they refuse.
	appMinSizes map[string]action.MinSize
	store       string
	// resizeGrace is how long after an apply a resize event is taken to be
	// the engine's own, and used to refresh applied rather than compared
	// against it: an application that snaps its frame does so a moment
	// after the write, and the frame it snapped to is the one to remember.
	resizeGrace time.Duration

	// shell is what Before and After command lines run under, as
	// settings.hook_shell, and commandTimeout bounds each line.
	shell          string
	commandTimeout time.Duration
	// background counts what a pass left running past its return, the
	// After command runs and the read-back of where the frames landed, so
	// a one-shot engine can wait for them before its process ends.
	background sync.WaitGroup

	// wake carries the passes the engine asks of itself, on startup and on
	// a reload that switches it on; Run drains it alongside the bus. It
	// holds one, so an Update before Run starts is not lost.
	wake chan Event
}

// New returns an engine that is disabled until Update enables it.
func New(desktop Desktop, serialize Serializer, logger *zap.SugaredLogger) *Engine {
	if logger == nil {
		logger = zap.NewNop().Sugar()
	}

	return &Engine{
		desktop:     desktop,
		serialize:   serialize,
		logger:      logger,
		states:      map[string]json.RawMessage{},
		unmanaged:   map[uint32]bool{},
		residents:   map[string]*Resident{},
		programs:    map[string]Layout{},
		visible:     map[int]action.Frame{},
		stacks:      map[uint32][]PlacedStack{},
		writtenAt:   map[string]uint64{},
		pending:     map[string]bool{},
		applied:     map[uint32]action.Frame{},
		requested:   map[uint32]action.Frame{},
		minSizes:    map[uint32]action.MinSize{},
		appMinSizes: map[string]action.MinSize{},
		titles:      map[uint32]string{},
		resizeGrace: defaultResizeGrace,
		wake:        make(chan Event, 1),
	}
}

// defaultResizeGrace covers the router's resize debounce plus an
// application's own settling after a write.
const defaultResizeGrace = time.Second

// landingLimit is how long the read-back after an animated apply waits for
// the windows to land. If an application answers no step for that long,
// the engine reads its windows where they are.
const landingLimit = 5 * time.Second

// missionControlRecheck is how often the engine checks whether Mission
// Control has closed while a pass waits for it. The borders check at the
// same interval.
const missionControlRecheck = 200 * time.Millisecond

// samePoint is how far two frames may differ and still be the same
// placement: macOS stores frames in whole points, and rounds.
const samePoint = 1.0

// tabSlack is how far a window may sit from the frame of the window it
// replaces, on any edge, and still count as taking its place. A native tab
// takes about 200 ms to settle into the group's frame after it opens.
// Terminal sizes its windows in whole text lines, and when its tab bar
// appears it gives the new tab a height up to 11 points off.
const tabSlack = 32.0

// Update applies the [tiling] section and the shell it runs under. It is
// what the daemon calls at startup and on every reload.
//
// Enabling the engine, at startup or on a reload, or handing it another
// layout while enabled, asks for a pass, so the windows already open are laid
// out without waiting for one of them to change. Any other change asks for
// none: a reload that touched a hook should not reshuffle the desktop.
func (e *Engine) Update(cfg config.TilingConfig, shell string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	wasEnabled, hadLayouts, hadConfig := e.enabled.Load(), layoutSignature(e.layouts), e.configured

	e.enabled.Store(cfg.Enabled)
	e.layouts = cfg
	e.gap = cfg.Gap

	rules, err := config.CompileRules(cfg.Rules)
	if err != nil {
		// Load validated every rule, so a bad one reached the engine some
		// other way. The layout then sees every window.
		e.logger.Warnw("rules rejected", "err", err)
	}

	e.rules = rules

	e.animation = nil
	if cfg.Animation.Enabled {
		e.animation = &action.Animation{
			DurationMS: cfg.Animation.DurationMS,
			Easing:     cfg.Animation.Easing,
		}
	}

	e.configured = true
	e.shell = shell
	e.commandTimeout = time.Duration(cfg.CommandTimeoutSecs) * time.Second
	e.onDrag.Store(cfg.RelayoutOnDrag)
	e.settle = time.Duration(cfg.DebounceMS) * time.Millisecond

	// A resident layout survives a reload that leaves it as it was: what it
	// runs, and how. Anything else stops it, and the next pass starts what
	// the config names now. Each distinct command line is one program.
	timeout := time.Duration(cfg.TimeoutSecs) * time.Second
	resident := cfg.Enabled && cfg.LayoutMode == config.LayoutModeResident

	e.programs = make(map[string]Layout)

	for _, command := range LayoutCommands(cfg) {
		if !resident {
			e.programs[command] = Program{Shell: shell, Command: command, Timeout: timeout}

			continue
		}

		kept := e.residents[command]
		if kept == nil || kept.Shell != shell || kept.Timeout != timeout {
			if kept != nil {
				kept.Stop()
			}

			kept = NewResident(shell, command, timeout, e.logger)
			e.residents[command] = kept
		}

		e.programs[command] = kept
	}

	for command, held := range e.residents {
		if _, wanted := e.programs[command]; !wanted || !resident {
			held.Stop()
			delete(e.residents, command)
		}
	}

	switch {
	case cfg.Enabled && (!wasEnabled || hadLayouts != layoutSignature(cfg)):
		e.logger.Infow("enabled",
			"mode", cfg.LayoutMode,
			"layouts", len(LayoutCommands(cfg)),
			"on_drag", cfg.RelayoutOnDrag,
			"animated", cfg.Animation.Enabled,
		)
	case !cfg.Enabled && wasEnabled:
		e.logger.Info("disabled")
	}

	if !cfg.Enabled || (wasEnabled && hadLayouts == layoutSignature(cfg)) {
		return
	}

	kind := EventReload
	if !hadConfig {
		kind = EventStartup
	}

	select {
	case e.wake <- Event{Kind: kind}:
	default:
	}
}

// SetMouse names the function that reports whether the left mouse button
// is down. A drag that settles while it is, because the user paused, waits
// for the release rather than laying the desktop out under their hand.
func (e *Engine) SetMouse(down func() bool) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.mouseDown = down
}

// SetMissionControl names the function that reports whether Mission
// Control or App Expose is up. While it is, Accessibility reports each
// window's thumbnail frame instead of its real one, so the engine holds
// every pass until it closes.
func (e *Engine) SetMissionControl(active func() bool) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.missionControl = active
}

// SetModifiers names the function that reports the modifier keys held. The
// engine reads it while a drag is held, and the event the drag settles into
// carries what was held last, so a layout can tell an Option-drag apart.
func (e *Engine) SetModifiers(held func() []string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.modifiers = held
}

// Stacker draws the stacks a layout named, and says how much of their frame
// it needs to do it.
type Stacker interface {
	// Reserve is the height at the top and at the bottom of a stack's frame
	// the cards need. The engine takes both out of the frame every member
	// is given, so the whole stack stays inside the area the layout set
	// aside for it.
	//
	// Two numbers rather than one because the windows before the one in
	// front are drawn above it and the ones after it below, which is what
	// makes the deck say where in the stack the user is looking.
	Reserve(stack PlacedStack) (top, bottom float64)
	// Show draws exactly these stacks and no others, each with the whole
	// frame the layout gave it, cards included.
	Show(stacks []PlacedStack)
}

// SetStore names the file the engine keeps what it has learned of
// applications' minimums in, and reads what an earlier daemon left there.
// A file that cannot be read starts the engine with nothing, as no file
// does.
func (e *Engine) SetStore(path string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.store = path

	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			e.logger.Warnw(
				"learned minimums discarded",
				"reason",
				"unreadable",
				"path",
				path,
				"err",
				err,
			)
		}

		return
	}

	var kept minSizeStore

	err = json.Unmarshal(data, &kept)
	if err != nil {
		e.logger.Warnw("learned minimums discarded", "reason", "unreadable", "path", path)

		return
	}

	if kept.Version != minSizeStoreVersion {
		// A store without this version was written by a build that could
		// learn a minimum from a window that had not finished resizing.
		// The engine drops what it holds and learns again.
		e.logger.Infow("learned minimums discarded", "reason", "older_build", "path", path)

		return
	}

	e.appMinSizes = kept.Apps
	if e.appMinSizes == nil {
		e.appMinSizes = map[string]action.MinSize{}
	}
}

// minSizeStoreVersion is the version of the store on disk. It moved to 2
// when a refusal started to need a second read to be believed, so what an
// earlier build learned is dropped rather than carried on.
const minSizeStoreVersion = 2

// minSizeStore is the file the applications' minimums are kept in.
type minSizeStore struct {
	Version int                       `json:"version"`
	Apps    map[string]action.MinSize `json:"apps"`
}

// SetStacks names what draws the stacks a layout names. The daemon hands in
// the mark. A CLI engine hands in nothing, because nothing it drew would
// outlive the process.
func (e *Engine) SetStacks(stacker Stacker) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.stacker = stacker
}

// Enabled reports whether a pass would run anything.
func (e *Engine) Enabled() bool {
	return e.enabled.Load()
}

// wakingKinds are the events a pass runs for. Resizes are deliberately not
// among them: every frame the engine writes is one, and the loop that would
// make is the failure a layout engine exists to avoid. AXAttached is: the
// application's first windows opened before the daemon could see them, and
// this is the moment it can. DisplayChanged is: the windows of a display
// that went have to be placed again, and the pass reads the displays fresh.
//
//nolint:gochecknoglobals // a fixed set
var wakingKinds = map[events.EventKind]bool{
	events.AppActivate:      true,
	events.WindowCreated:    true,
	events.WindowClosed:     true,
	events.WindowFocus:      true,
	events.WindowMinimize:   true,
	events.WindowUnminimize: true,
	events.WorkspaceChanged: true,
	events.AppHide:          true,
	events.AppUnhide:        true,
	events.AppQuit:          true,
	events.AXAttached:       true,
	events.DisplayChanged:   true,
}

// KindFilter is the bus filter for the engine's subscription: the waking
// kinds, moves and resizes too when relayout_on_drag is set, and only while
// the engine is enabled, so a disabled engine costs the bus no sends.
func (e *Engine) KindFilter() events.KindFilter {
	return func(kind events.EventKind) bool {
		if !e.enabled.Load() {
			return false
		}

		if kind == events.WindowResize || kind == events.WindowMove {
			return e.onDrag.Load()
		}

		return wakingKinds[kind]
	}
}

// Run drains sub, and the engine's own wake-ups, until ctx is done, settling
// each burst into one pass that reports the last event of the burst.
func (e *Engine) Run(ctx context.Context, sub events.Subscriber) {
	var (
		timer   *time.Timer
		fire    <-chan time.Time
		pending Event
		// asked is a pass the engine asked of itself, or an event that is
		// not a drag, that a later event displaced before it fired. The
		// loop keeps it and runs it once that event turns out to be
		// nothing. The engine's own writes echo back as drags, and so do
		// the windows a space switch slides.
		asked *Event
		// holding is whether the pending pass is waiting for Mission
		// Control to close.
		holding bool
	)

	arm := func(event Event, delay time.Duration) {
		pending = event

		if timer == nil {
			timer = time.NewTimer(delay)
			fire = timer.C

			return
		}

		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}

		timer.Reset(delay)
	}

	for {
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}

			e.Close()

			return
		case evt, ok := <-sub:
			if !ok {
				return
			}

			event := eventOf(evt)
			if fire != nil && isDrag(event.Kind) && !isDrag(pending.Kind) {
				displaced := pending
				asked = &displaced
			}

			arm(event, e.settleWindow())
		case event := <-e.wake:
			asked = &event

			arm(event, e.settleWindow())
		case <-fire:
			timer = nil
			fire = nil

			// While Mission Control is up, the engine reads no frames, not
			// even to tell a drag. Accessibility reports every window's
			// thumbnail frame then. The engine runs the pending pass once
			// Mission Control closes.
			if e.missionControlUp() {
				if !holding {
					holding = true

					e.logger.Debugw("pass held, Mission Control is up", "kind", pending.Kind)
				}

				arm(pending, missionControlRecheck)

				continue
			}

			holding = false

			// A drag settles into one pass, whatever mix of move and
			// resize events it raised on the way: what it was is decided
			// here, from where the windows ended up. One the user is
			// still holding has not settled, however long they pause,
			// and is looked at again a little later.
			if isDrag(pending.Kind) {
				if e.dragHeld() {
					arm(pending, e.settleWindow())

					continue
				}

				kind, windows := e.userDragged()
				mods := e.takeDragModifiers()

				if kind == "" && asked == nil {
					continue
				}

				if kind == "" {
					pending = *asked
				} else {
					pending.Kind, pending.Windows, pending.Modifiers = kind, windows, mods
				}
			}

			asked = nil

			err := e.Pass(ctx, pending)
			if err != nil {
				e.logger.Warnw("pass failed", "kind", pending.Kind, "err", err)
			}
		}
	}
}

// eventOf is the bus event as the layout hears of it: the kind and the
// application, never the title.
func eventOf(evt events.Event) Event {
	return Event{Kind: string(evt.Kind), App: evt.AppName, BundleID: evt.BundleID, PID: evt.PID}
}

// Pass runs the layout once per display for event and applies what they
// return, in one write. A disabled engine passes without doing anything.
func (e *Engine) Pass(ctx context.Context, event Event) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.passLocked(ctx, event)
}

// Command is a Pass a user asked for, by hotkey or by hand: unlike an event
// from the bus, it is refused rather than dropped while the engine is
// disabled, so the user learns why nothing moved. Commands of one name are
// run one at a time with at most one more waiting; the rest are dropped, so
// a key held down scrolls in step with the screen and stops when released.
func (e *Engine) Command(ctx context.Context, event Event) error {
	key := event.Kind + " " + event.Name

	e.pendingMu.Lock()
	if e.pending[key] {
		e.pendingMu.Unlock()

		return nil
	}

	e.pending[key] = true
	e.pendingMu.Unlock()

	e.mu.Lock()
	defer e.mu.Unlock()

	e.pendingMu.Lock()
	delete(e.pending, key)
	e.pendingMu.Unlock()

	if !e.enabled.Load() {
		return derrors.New(
			derrors.CodeActionFailed,
			"tiling is disabled (set tiling.enabled = true, and grant Accessibility)",
		)
	}

	return e.passLocked(ctx, event)
}

// Wait blocks until everything a pass left running has finished, its After
// lines and the read-back of where its frames landed. The CLI calls it
// before it exits, because the lines would die with the process. The daemon
// never needs to.
func (e *Engine) Wait() {
	e.background.Wait()
}

// Close stops a resident layout. The engine is not used after it.
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.stopResidentLocked()
}

// Preview runs the layout the way Pass would, once per display, and returns
// what each run was given and what it would apply instead of applying it.
// It runs whether or not the engine is enabled, so a layout can be tried
// before it is switched on, and it keeps no state.
func (e *Engine) Preview(ctx context.Context, event Event) ([]Input, []Output, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	inputs, err := e.inputsLocked(event)
	if err != nil {
		return nil, nil, err
	}

	if len(e.programs) == 0 {
		return inputs, nil, derrors.New(
			derrors.CodeInvalidConfig,
			"no tiling layout configured",
		)
	}

	outputs, err := e.reduceAll(ctx, inputs)

	return inputs, outputs, err
}

// missionControlUp reports whether Mission Control or App Expose is up.
func (e *Engine) missionControlUp() bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.missionControl != nil && e.missionControl()
}

// dragHeld reports whether the user is still holding a drag, and while
// they are, notes the modifier keys held with it.
func (e *Engine) dragHeld() bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	held := e.mouseDown != nil && e.mouseDown()
	if held {
		e.sampleModifiersLocked()
	}

	return held
}

// sampleModifiersLocked records the modifier keys held now as the drag's.
// The caller holds the lock.
func (e *Engine) sampleModifiersLocked() {
	if e.modifiers == nil {
		return
	}

	e.dragMods = e.modifiers()
}

// takeDragModifiers is the modifiers the drag in progress was last seen
// with, and forgets them.
func (e *Engine) takeDragModifiers() []string {
	e.mu.Lock()
	defer e.mu.Unlock()

	mods := e.dragMods
	e.dragMods = nil

	return mods
}

// reduceAll runs the layout on every input at once, one goroutine each,
// and returns the outputs in input order. A one-shot layout on two displays
// starts twice in the time of one start. A resident layout answers one
// input at a time either way. The first failure cancels the rest, and
// reduceAll returns it with the outputs that came back before it.
func (e *Engine) reduceAll(ctx context.Context, inputs []Input) ([]Output, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	outputs := make([]Output, len(inputs))
	errs := make([]error, len(inputs))

	var runs sync.WaitGroup

	for index, input := range inputs {
		layout := e.programs[e.layouts.LayoutFor(input.Display.Index, input.Space)]

		runs.Go(func() {
			outputs[index], errs[index] = layout.Reduce(ctx, input)
			if errs[index] != nil {
				cancel()
			}
		})
	}

	runs.Wait()

	for index, err := range errs {
		if err != nil {
			return outputs[:index], err
		}
	}

	return outputs, nil
}

// passLocked is Pass under the lock.
func (e *Engine) passLocked(ctx context.Context, event Event) error {
	if !e.enabled.Load() {
		return nil
	}

	passStart := time.Now()

	inputs, err := e.settledInputsLocked(ctx, event)
	if err != nil {
		return err
	}

	readMS := time.Since(passStart).Milliseconds()

	var (
		frames []action.WindowFrame
		focus  uint32
		before []string
		after  []string
	)

	layoutStart := time.Now()

	outputs, err := e.reduceAll(ctx, inputs)
	if err != nil {
		return err
	}

	layoutMS := time.Since(layoutStart).Milliseconds()

	for index, out := range outputs {
		input := inputs[index]

		if out.State != nil {
			key, named := e.stateKey(input)
			if named {
				e.keepState(key, out.State)
			} else {
				e.logger.Debugw(
					"layout state dropped, its space has no name",
					"display", input.Display.ID,
					"space", input.Space,
				)
			}
		}

		frames = append(frames, out.Frames...)

		if out.Focus != 0 {
			focus = out.Focus
		}

		before = append(before, out.Before...)
		after = append(after, out.After...)

		e.keepUnmanaged(input, out.Unmanaged)
		e.keepStacks(input, out.Frames, out.Stacks)
	}

	e.reserveForStacks(frames)
	e.tellStacks()

	if len(frames) == 0 && focus == 0 && len(before) == 0 && len(after) == 0 {
		e.logger.Debugw(
			"pass applied nothing",
			"kind", event.Kind,
			"displays", len(inputs),
			"read_ms", readMS,
			"layout_ms", layoutMS,
		)

		return nil
	}

	// The layout ran on a snapshot; a space that changed under it would
	// refuse every frame, and the switch itself raises the event that lays
	// the new space out.
	if e.spacesChangedLocked(inputs) {
		e.logger.Debugw("pass skipped, space changed")

		return nil
	}

	// A window the user just dragged is placed where the layout puts it at
	// once rather than animated there.
	if e.animation != nil {
		for index := range frames {
			if slices.Contains(event.Windows, frames[index].Number) {
				frames[index].Animate = new(bool)
			}
		}
	}

	e.runBefore(ctx, before)

	// Focus goes first: it is what the user pressed a key for, and it is
	// one round trip, while the frames wait on a screen capture when they
	// animate. A window focuses as well off screen as on it.
	if focus != 0 {
		focusErr := e.run(func() error { return e.desktop.Focus(focus) })
		if focusErr != nil {
			e.logger.Debugw("pass could not focus", "window", focus, "err", focusErr)
		}
	}

	applyStart := time.Now()

	err = e.run(func() error {
		if len(frames) == 0 {
			return nil
		}

		return e.desktop.Apply(frames, e.animation)
	})

	// Whatever the apply reported, some frames may have landed: remember
	// them all as requested, then read back where they are.
	//
	// A window the layout still manages but did not move this pass keeps
	// the placement it already had, so it is still watched for a drag. A
	// layout maximizing one window over the rest returns one frame, and
	// dragging any of the others used to raise nothing at all.
	e.applied = e.stillPlaced(inputs)
	e.requested = make(map[uint32]action.Frame, len(frames))

	for _, frame := range frames {
		e.applied[frame.Number] = frame.Frame
		e.requested[frame.Number] = frame.Frame
	}

	e.appliedAt = time.Now()
	e.rememberLater(e.appliedAt)

	if err != nil {
		return err
	}

	e.runAfterLocked(after, e.animationDelay(frames))

	e.logger.Debugw(
		"pass applied",
		"kind",
		event.Kind,
		"dragged",
		len(event.Windows),
		"modifiers",
		event.Modifiers,
		"displays",
		len(inputs),
		"frames",
		len(frames),
		"read_ms",
		readMS,
		"layout_ms",
		layoutMS,
		"apply_ms",
		time.Since(applyStart).Milliseconds(),
		"total_ms",
		time.Since(passStart).Milliseconds(),
	)

	return nil
}

// animationDelay is how long after the write the frames reach where the
// layout put them. It is the animation's length when one moved them, and
// zero otherwise.
func (e *Engine) animationDelay(frames []action.WindowFrame) time.Duration {
	if e.animation == nil || len(frames) == 0 {
		return 0
	}

	return time.Duration(e.animation.DurationMS) * time.Millisecond
}

// runBefore starts every Before line at once and waits for all of them, so
// the pass waits as long as the slowest line. It kills a line past the
// command timeout and logs a failure without reporting it, so the frames
// still apply.
func (e *Engine) runBefore(ctx context.Context, lines []string) {
	var runs sync.WaitGroup

	for index, line := range lines {
		runs.Go(func() {
			err := runLine(ctx, e.shell, line, e.commandTimeout)
			if err != nil {
				e.logger.Warnw(
					"before command failed",
					"index",
					index,
					"timed_out",
					derrors.IsCode(err, derrors.CodeTimeout),
					"err",
					err,
				)
			}
		})
	}

	runs.Wait()
}

// runLine runs one command line through the shell and kills it past
// timeout, when there is one.
func runLine(ctx context.Context, shell, line string, timeout time.Duration) error {
	parent := ctx

	if timeout > 0 {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	// Only the line's own deadline counts as a timeout. A pass that ends
	// while the line runs did not make the line slow.
	err := shellexec.Run(shellexec.Command(ctx, shell, line))
	if err != nil && parent.Err() == nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return derrors.Wrapf(err, derrors.CodeTimeout, "killed after %s", timeout)
	}

	return err
}

// runAfterLocked starts every After line once delay has passed, in order
// and detached, so the pass does not wait. It kills a line past the command
// timeout and logs a failure without reporting it. The caller holds the
// lock.
func (e *Engine) runAfterLocked(lines []string, delay time.Duration) {
	if len(lines) == 0 {
		return
	}

	shell, timeout, logger := e.shell, e.commandTimeout, e.logger

	e.background.Go(func() {
		time.Sleep(delay)

		for index, line := range lines {
			// The command outlives the pass, so the pass's context
			// must not bound it.
			err := runLine(context.Background(), shell, line, timeout)
			if err != nil {
				logger.Warnw(
					"after command failed",
					"index",
					index,
					"timed_out",
					derrors.IsCode(err, derrors.CodeTimeout),
					"err",
					err,
				)
			}
		}
	})
}

// stopResidentLocked ends every resident layout. The caller holds the lock.
func (e *Engine) stopResidentLocked() {
	for command, held := range e.residents {
		held.Stop()
		delete(e.residents, command)
	}

	clear(e.programs)
}

// LayoutCommands is every distinct layout command the config names, the
// default first and then the per-display and per-space ones.
func LayoutCommands(cfg config.TilingConfig) []string {
	var commands []string

	seen := map[string]bool{}

	add := func(command string) {
		if command == "" || seen[command] {
			return
		}

		seen[command] = true
		commands = append(commands, command)
	}

	add(cfg.Layout)

	for _, target := range cfg.Layouts {
		add(target.Layout)
	}

	return commands
}

// layoutSignature is what a reload compares to tell whether which program
// runs where has changed.
func layoutSignature(cfg config.TilingConfig) string {
	var signature strings.Builder

	signature.WriteString(cfg.Layout)

	for _, target := range cfg.Layouts {
		fmt.Fprintf(&signature, "|%d/%d=%s", target.Display, target.Space, target.Layout)
	}

	return signature.String()
}

// stateKey names the state for one display, the space in front on it and
// the program that runs there, and reports whether that space could be
// named at all. Keying by program means a space switched to another layout
// starts that layout from null, and finds the old one's state again when
// switched back.
//
// The key names the space by the window server's identifier rather than by
// its place in Mission Control. Adding or removing a space changes the place
// of every space after it, so a key built on the place would hand a layout
// the state it built for another space. A space the window server will not
// identify is named by nothing, and its state is neither kept nor read, so
// two such spaces on one display cannot be given each other's state.
func (e *Engine) stateKey(input Input) (string, bool) {
	if input.spaceID == 0 {
		return "", false
	}

	return stateKeyOf(
		input.Display.ID,
		input.spaceID,
		e.layouts.LayoutFor(input.Display.Index, input.Space),
	), true
}

// stateKeyOf is the key naming one display, one space and one program,
// which is the one place the shape of a state key is decided. splitStateKey
// reads it back, and spaceKeyPrefix is the part naming the space alone.
func stateKeyOf(display uint32, spaceID uint64, command string) string {
	return spaceKeyPrefix(display, spaceID) + command
}

// spaceKeyPrefix is the start every state key for one display and space
// shares, whatever program the state belongs to.
func spaceKeyPrefix(display uint32, spaceID uint64) string {
	return fmt.Sprintf("%d/%d/", display, spaceID)
}

// keepUnmanaged records which of the windows this run was given the layout is
// leaving alone. Only those windows are reclassified, so a run for one display
// never speaks for another's, and a window the run was not given keeps
// whatever it was. The caller holds the lock.
func (e *Engine) keepUnmanaged(input Input, unmanaged []uint32) {
	for _, win := range input.Windows {
		delete(e.unmanaged, win.Number)
	}

	for _, number := range unmanaged {
		e.unmanaged[number] = true
	}
}

// stackNeeds is how many windows make a stack. One window in a place of its
// own is what every layout does with every window, and marking that would
// mark the whole desktop.
const stackNeeds = 2

// keepStacks records the stacks this run named, for the display it was for.
//
// A stack is dropped rather than kept when it names fewer than two windows, or
// names one this run returned no frame for, because an indicator drawn over a
// window that is not where the layout said would point at nothing. A dropped
// stack costs the pass nothing else: the frames still apply. The caller holds
// the lock.
func (e *Engine) keepStacks(input Input, frames []action.WindowFrame, stacks []Stack) {
	placed := make(map[uint32]action.Frame, len(frames))
	for _, frame := range frames {
		placed[frame.Number] = frame.Frame
	}

	kept := make([]PlacedStack, 0, len(stacks))

	for _, stack := range stacks {
		if len(stack.Windows) < stackNeeds {
			e.logger.Debugw("stack ignored, fewer than two windows", "windows", len(stack.Windows))

			continue
		}

		unplaced := uint32(0)

		for _, number := range stack.Windows {
			if _, ok := placed[number]; !ok {
				unplaced = number

				break
			}
		}

		if unplaced != 0 {
			e.logger.Debugw("stack ignored, a member has no frame", "window", unplaced)

			continue
		}

		kept = append(kept, PlacedStack{Stack: stack, Frame: placed[stack.Windows[0]]})
	}

	if len(kept) == 0 {
		delete(e.stacks, input.Display.ID)

		return
	}

	e.stacks[input.Display.ID] = kept
}

// reserveForStacks takes the room the cards behind need out of the frame
// every window in a stack is given, in place.
//
// The frame a layout returns is the whole of the space it set aside, so the
// cards cannot be drawn outside it without landing on a neighbor or off the
// screen. They are drawn inside it instead, and the window in front is made
// shorter by exactly what they take and sits between them. A stack
// therefore takes no more room than one window, which is what the layout
// asked for. The caller holds the lock.
func (e *Engine) reserveForStacks(frames []action.WindowFrame) {
	if e.stacker == nil {
		return
	}

	// Every window in a stack, and the room its own stack needs above and
	// below it.
	type room struct{ top, bottom float64 }

	reserved := map[uint32]room{}

	for _, stacks := range e.stacks {
		for _, stack := range stacks {
			top, bottom := e.stacker.Reserve(stack)
			if top <= 0 && bottom <= 0 {
				continue
			}

			for _, number := range stack.Windows {
				reserved[number] = room{top: top, bottom: bottom}
			}
		}
	}

	if len(reserved) == 0 {
		return
	}

	for index, frame := range frames {
		took, stacked := reserved[frame.Number]
		if !stacked || took.top+took.bottom >= frame.Frame.Height {
			continue
		}

		frames[index].Frame.Y += took.top
		frames[index].Frame.Height -= took.top + took.bottom
	}
}

// tellStacks hands every display's stacks to whatever draws them, in one
// call, so the mark is a picture of the whole desktop rather than of
// whichever display ran last. The caller holds the lock.
func (e *Engine) tellStacks() {
	if e.stacker == nil {
		return
	}

	var all []PlacedStack

	displays := make([]uint32, 0, len(e.stacks))
	for display := range e.stacks {
		displays = append(displays, display)
	}

	slices.Sort(displays)

	for _, display := range displays {
		all = append(all, e.stacks[display]...)
	}

	e.stacker.Show(all)
}

// stillPlaced is where the engine last put every window it is still watching,
// which is the placements it carries into the next pass.
//
// A window this pass did not see at all is dropped: one that closed, or one
// on a display macOS took over for a full-screen space. Neither is worth
// comparing against a frame that no longer means anything. A window the
// layout has stopped managing is kept, so that a drag of it with a modifier
// held, which does raise a pass, can be told from where it was. The caller
// holds the lock.
func (e *Engine) stillPlaced(inputs []Input) map[uint32]action.Frame {
	seen := make(map[uint32]bool, len(e.applied))

	for _, input := range inputs {
		for _, win := range input.Windows {
			seen[win.Number] = true
		}
	}

	placed := make(map[uint32]action.Frame, len(e.applied))

	for number, frame := range e.applied {
		if !seen[number] {
			continue
		}

		placed[number] = frame
	}

	return placed
}

// maxKeptStates is how many display-and-space states the engine remembers at
// once. A desktop has a handful of spaces and a few displays at most, so
// ordinary use never reaches the bound. It is here because a user creates and
// destroys spaces over a daemon's lifetime, and nothing else drops the state
// of a space that is gone.
const maxKeptStates = 64

// keepState files what the layout returned for one display and space, making
// room by dropping the state written longest ago when the map is full. The
// caller holds the lock.
func (e *Engine) keepState(key string, state json.RawMessage) {
	e.writes++
	e.states[key] = state
	e.writtenAt[key] = e.writes

	for len(e.states) > maxKeptStates {
		oldest, oldestAt := "", uint64(0)

		for candidate, at := range e.writtenAt {
			if oldest == "" || at < oldestAt {
				oldest, oldestAt = candidate, at
			}
		}

		delete(e.states, oldest)
		delete(e.writtenAt, oldest)
	}
}

// newWindowWait is how long a window_created pass waits for the window
// server to list the window it was raised for, and newWindowPoll how often
// it looks. Accessibility reports a window created before the window server
// shows it on screen, by a couple of hundred milliseconds when the Dock
// reopens an application, and a pass that read the desktop in between
// would lay out everything but the new window, with nothing to run again.
const (
	newWindowWait = 500 * time.Millisecond
	newWindowPoll = 50 * time.Millisecond
)

// settledInputsLocked is inputsLocked, re-read for a window_created event
// until the window server lists a new window of the application the event
// names, or newWindowWait is up. A new window is one the last pass did not
// list. The caller holds the lock.
func (e *Engine) settledInputsLocked(ctx context.Context, event Event) ([]Input, error) {
	read, err := e.readInputsLocked(false)
	if err != nil {
		return nil, err
	}

	if event.Kind == string(events.WindowCreated) && event.PID != 0 && e.listed != nil {
		deadline := time.Now().Add(newWindowWait)

		for !e.newWindowOf(read.listed, event.PID) && time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(newWindowPoll):
			}

			read, err = e.readInputsLocked(false)
			if err != nil {
				return nil, err
			}
		}
	}

	e.listed = make(map[uint32]bool, len(read.listed))
	for _, win := range read.listed {
		e.listed[win.Number] = true
	}

	inputs := e.buildInputsLocked(event, read)
	e.logLeftOut(read, inputs)

	e.carryReplacedLocked(inputs)

	e.seen = map[uint32]seenWindow{}

	for _, input := range inputs {
		for _, win := range input.Windows {
			e.seen[win.Number] = seenWindow{
				pid:     win.PID,
				display: input.Display.ID,
				spaceID: input.spaceID,
				frame:   win.Frame,
			}
		}
	}

	return inputs, nil
}

// seenWindow is a window as the last pass read it: whose it was, the display
// and space it was on, and its frame.
type seenWindow struct {
	pid     int
	display uint32
	spaceID uint64
	frame   action.Frame
}

// carryReplacedLocked names, in each input's Replaced, the windows that took
// the place of one the last pass had on that display and space. Such a window
// is new to this pass, belongs to the same application as the window that
// went, and sits at its frame, within tabSlack. A native tab coming to the
// front looks like this, since each tab is a window of its own and the group
// shows one at a time in one frame. It also moves what the engine holds for
// the window that went to the one that came, so its stack and whether the
// layout manages it carry over. The caller holds the lock.
func (e *Engine) carryReplacedLocked(inputs []Input) {
	if e.seen == nil {
		return
	}

	present := map[uint32]bool{}

	for _, input := range inputs {
		for _, win := range input.Windows {
			present[win.Number] = true
		}
	}

	for index := range inputs {
		input := &inputs[index]

		if input.spaceID == 0 {
			continue
		}

		// A space switch shows other windows in the same places, so a
		// window is only ever replaced on the space it was read on.
		var gone []uint32

		for number, was := range e.seen {
			if !present[number] && was.display == input.Display.ID && was.spaceID == input.spaceID {
				gone = append(gone, number)
			}
		}

		if len(gone) == 0 {
			continue
		}

		slices.Sort(gone)

		for _, win := range input.Windows {
			if _, old := e.seen[win.Number]; old {
				continue
			}

			match := slices.IndexFunc(gone, func(was uint32) bool {
				return e.seen[was].pid == win.PID &&
					nearFrame(e.lastFrame(was), win.Frame, tabSlack)
			})
			if match < 0 {
				continue
			}

			was := gone[match]
			gone = slices.Delete(gone, match, match+1)

			input.Replaced = append(input.Replaced, Replacement{Window: win.Number, Was: was})
			e.renameLocked(was, win.Number)
			e.logger.Debugw("window replaced", "window", win.Number, "was", was)
		}

		if len(input.Replaced) > 0 {
			e.handBackLocked(input)
		}
	}
}

// lastFrame is where a window the last pass read was last known to be. That is
// where the engine put it, read back, or else where the pass found it.
func (e *Engine) lastFrame(number uint32) action.Frame {
	if frame, ok := e.applied[number]; ok {
		return frame
	}

	return e.seen[number].frame
}

// renameLocked moves what the engine holds for window was to window now. The
// caller holds the lock.
func (e *Engine) renameLocked(was, now uint32) {
	if e.unmanaged[was] {
		delete(e.unmanaged, was)
		e.unmanaged[now] = true
	}

	if frame, ok := e.applied[was]; ok {
		delete(e.applied, was)
		e.applied[now] = frame
	}

	for _, stacks := range e.stacks {
		for index := range stacks {
			stack := &stacks[index].Stack
			if stack.Active == was {
				stack.Active = now
			}

			// Clone first, because whatever draws the stacks may still
			// hold the old slice.
			if member := slices.Index(stack.Windows, was); member >= 0 {
				stack.Windows = slices.Clone(stack.Windows)
				stack.Windows[member] = now
			}
		}
	}
}

// newWindowOf reports whether windows hold a window of pid the last pass did
// not list.
func (e *Engine) newWindowOf(windows []action.WindowEntry, pid int) bool {
	for _, win := range windows {
		if win.PID == pid && !e.listed[win.Number] {
			return true
		}
	}

	return false
}

// inputsLocked reads the desktop into one Input per display that has a
// window on it and is not showing a full-screen space, in display order. The caller holds the lock.
// titledWindower is a desktop that can list windows with titles it is
// handed rather than read, which the live one can.
type titledWindower interface {
	WindowsWithTitles(known map[uint32]string) (action.WindowsInfo, error)
}

// desktopRead is everything one pass reads of the desktop.
type desktopRead struct {
	displays []action.DisplayEntry
	spaces   map[uint32]int
	// spaceIDs is which space is in front on each display, as the window
	// server identifies it, where spaces is only where that space sits in
	// Mission Control. The state a pass keeps is filed under this.
	spaceIDs   map[uint32]uint64
	fullScreen map[uint32]bool
	margins    action.MarginsInfo
	windows    action.WindowsInfo
	// listed is every window the window server listed, windows the rules
	// keep out included.
	listed       []action.WindowEntry
	focusKeptOut bool
}

// readInputsLocked reads what the inputs are built from. With quick set,
// and a desktop that can, the windows keep the titles of the last full
// read rather than asking the applications; every full read refreshes
// them. The caller holds the lock.
func (e *Engine) readInputsLocked(quick bool) (desktopRead, error) {
	var read desktopRead

	titled, canReuse := e.desktop.(titledWindower)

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

		read.margins, err = e.desktop.Margins()
		if err != nil {
			return err
		}

		if quick && canReuse {
			read.windows, err = titled.WindowsWithTitles(e.titles)

			return err
		}

		read.windows, err = e.desktop.Windows()

		return err
	})
	if err != nil {
		return desktopRead{}, err
	}

	read.listed = read.windows.Windows
	read.windows, read.focusKeptOut = e.managedLocked(read.windows)

	if !quick || !canReuse {
		e.titles = make(map[uint32]string, len(read.windows.Windows))
		for _, win := range read.windows.Windows {
			e.titles[win.Number] = win.Title
		}
	}

	if !quick {
		e.displays = displaySignature(read.displays)
	}

	for _, display := range read.displays {
		e.visible[display.Index] = display.Visible
	}

	return read, nil
}

// managedLocked is windows less the ones tiling.rules keep from the layout,
// with the focused index following the window it named. The second result
// is whether the focused window was kept out. The engine never places a
// window a rule keeps out, so a drag of it raises no pass and it gets no
// drop zone. The caller holds the lock.
func (e *Engine) managedLocked(windows action.WindowsInfo) (action.WindowsInfo, bool) {
	if len(e.rules) == 0 {
		return windows, false
	}

	managed := action.WindowsInfo{
		Focused: -1,
		Windows: make([]action.WindowEntry, 0, len(windows.Windows)),
	}

	for index, win := range windows.Windows {
		target := config.RuleWindow{
			App:      win.App,
			BundleID: win.BundleID,
			Title:    win.Title,
			Width:    win.Frame.Width,
			Height:   win.Frame.Height,
		}
		if !config.Managed(e.rules, target) {
			continue
		}

		if index == windows.Focused {
			managed.Focused = len(managed.Windows)
		}

		managed.Windows = append(managed.Windows, win)
	}

	keptOut := windows.Focused >= 0 && windows.Focused < len(windows.Windows) && managed.Focused < 0

	return managed, keptOut
}

// inputsLocked is one input per display with windows, built from a full
// read of the desktop. The caller holds the lock.
func (e *Engine) inputsLocked(event Event) ([]Input, error) {
	read, err := e.readInputsLocked(false)
	if err != nil {
		return nil, err
	}

	return e.buildInputsLocked(event, read), nil
}

// buildInputsLocked is one input per display with windows, from read. The
// caller holds the lock.
func (e *Engine) buildInputsLocked(event Event, read desktopRead) []Input {
	displays, spaces, fullScreen, margins, windows := read.displays, read.spaces, read.fullScreen, read.margins, read.windows

	focused := uint32(0)
	if windows.Focused >= 0 && windows.Focused < len(windows.Windows) {
		focused = windows.Windows[windows.Focused].Number
	}

	gap := 0.0
	if e.gap != nil {
		gap = float64(*e.gap)
	} else if margins.Enabled {
		gap = margins.Size
	}

	inputs := make([]Input, 0, len(displays))

	for _, display := range displays {
		// macOS lays out a full-screen space itself, one window or a
		// split-view pair, and rejects frames written to it.
		if fullScreen[display.ID] {
			continue
		}

		input := Input{
			Version:      InputVersion,
			Event:        event,
			Display:      display,
			Space:        spaces[display.ID],
			Gap:          gap,
			Displays:     displays,
			Focused:      -1,
			FocusKeptOut: read.focusKeptOut,
			Windows:      []action.WindowEntry{},
			spaceID:      read.spaceIDs[display.ID],
		}

		for _, win := range windows.Windows {
			if displayOf(win.Frame, displays) != display.ID || coversMenuBar(win.Frame, display) {
				continue
			}

			// A space switch slides the windows of both spaces across the
			// display, and the window server lists them all until it ends.
			if win.Space != 0 && win.Space != input.Space {
				continue
			}

			if win.Number == focused {
				input.Focused = len(input.Windows)
			}

			if minSize, ok := e.minSizes[win.Number]; ok {
				win.MinSize = &minSize
			} else if minSize, ok := e.appMinSizes[win.BundleID]; ok {
				win.MinSize = &minSize
			}

			input.Windows = append(input.Windows, win)
		}

		if len(input.Windows) == 0 || e.layouts.LayoutFor(display.Index, input.Space) == "" {
			continue
		}

		e.handBackLocked(&input)

		if key, named := e.stateKey(input); named {
			input.State = e.states[key]
		}

		if input.State == nil {
			input.State = json.RawMessage("null")
		}

		inputs = append(inputs, input)
	}

	return inputs
}

// logLeftOut logs at debug each window the window server listed that no
// layout sees this pass. It lists them by number under their reason, checking
// the reasons in the order buildInputsLocked does.
func (e *Engine) logLeftOut(read desktopRead, inputs []Input) {
	given := make(map[uint32]bool)

	for _, input := range inputs {
		for _, win := range input.Windows {
			given[win.Number] = true
		}
	}

	managed := make(map[uint32]bool, len(read.windows.Windows))
	for _, win := range read.windows.Windows {
		managed[win.Number] = true
	}

	reasons := []string{"rule", "full_screen", "menu_bar", "other_space", "no_layout"}
	left := make(map[string][]uint32)

	for _, win := range read.listed {
		if given[win.Number] {
			continue
		}

		display, _ := action.DisplayOf(win.Frame, read.displays)

		reason := "no_layout"

		switch {
		case !managed[win.Number]:
			reason = "rule"
		case read.fullScreen[display.ID]:
			reason = "full_screen"
		case coversMenuBar(win.Frame, display):
			reason = "menu_bar"
		case win.Space != 0 && win.Space != read.spaces[display.ID]:
			reason = "other_space"
		}

		left[reason] = append(left[reason], win.Number)
	}

	if len(left) == 0 {
		return
	}

	var fields []any

	for _, reason := range reasons {
		if numbers, ok := left[reason]; ok {
			fields = append(fields, reason, numbers)
		}
	}

	e.logger.Debugw("windows left out", fields...)
}

// handBackLocked fills the input's Unmanaged and Stacks from what the layout
// last said for its display. The caller holds the lock.
func (e *Engine) handBackLocked(input *Input) {
	input.Unmanaged = nil

	for _, win := range input.Windows {
		if e.unmanaged[win.Number] {
			input.Unmanaged = append(input.Unmanaged, win.Number)
		}
	}

	input.Stacks = nil

	for _, stack := range e.stacks[input.Display.ID] {
		input.Stacks = append(input.Stacks, stack.Stack)
	}
}

// displayOf is the id of the display a window's frame belongs to, as the
// windows query places it.
func displayOf(frame action.Frame, displays []action.DisplayEntry) uint32 {
	display, _ := action.DisplayOf(frame, displays)

	return display.ID
}

// coversMenuBar reports whether a window fills its whole display, menu bar
// included. No ordinary window can. A window entering or leaving full screen
// does, such as the window Safari opens for a full-screen video, which sits
// on the space it left for a moment each way.
func coversMenuBar(frame action.Frame, display action.DisplayEntry) bool {
	return display.Visible.Y > display.Frame.Y && sameFrame(frame, display.Frame)
}

// spacesChangedLocked reports whether any display the inputs were read on
// shows another space now. The caller holds the lock.
func (e *Engine) spacesChangedLocked(inputs []Input) bool {
	var spaces map[uint32]int

	err := e.run(func() error {
		var err error

		spaces, err = e.desktop.ActiveSpaces()

		return err
	})
	if err != nil {
		return false
	}

	for _, input := range inputs {
		if now, ok := spaces[input.Display.ID]; ok && now != input.Space {
			return true
		}
	}

	return false
}

// animationSettle is how long after an animated apply the windows have
// landed, with a margin for a slow application; 0 without an animation.
func (e *Engine) animationSettle() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.animation == nil {
		return 0
	}

	const margin = 2

	return time.Duration(e.animation.DurationMS) * time.Millisecond * margin
}

func (e *Engine) settleWindow() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.settle
}

// isDrag reports whether kind is one a user's drag raises.
func isDrag(kind string) bool {
	return kind == string(events.WindowMove) || kind == string(events.WindowResize)
}

// userDragged decides what a settled drag was, reporting the windows the
// user dragged, none when the drag was not the user's, and whether it was a
// move or a resize. Within the grace after an apply it is the engine's own
// write landing, possibly snapped by the application, so the frames are
// read back again and remembered. After it, the user's windows are the
// placed ones that are no longer where they were placed.
//
// The kind comes from where the windows ended up, not from which
// notifications macOS sent: an application that snaps its size to a grid
// resizes itself a little on every move, and raises both. A drag that
// changed position more than it changed size is a move; anything else,
// which includes a dragged edge, is a resize.
//
// A window entering or leaving full screen raises the same events, and
// nothing is a drag then. macOS animates the space switch and reports every
// window on the display at a frame along the way, so those frames are
// neither compared nor remembered. The switch raises the event that lays
// the space out.
func (e *Engine) userDragged() (string, []uint32) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.onDrag.Load() || len(e.applied) == 0 {
		return "", nil
	}

	windows, displays, fullScreen, err := e.readDesktop()
	if err != nil {
		e.logger.Debugw("drag not classified, desktop unreadable", "err", err)

		return "", nil
	}

	if inFullScreenTransition(windows.Windows, displays, fullScreen) {
		return "", nil
	}

	// A display plugged in or unplugged moves every window macOS has to
	// find a new home for, all at once and none of it the user's doing.
	// The desktop is laid out afresh instead, which places those windows
	// by the layout's own reckoning rather than by where they landed.
	if e.displays != "" && displaySignature(displays) != e.displays {
		return EventRelayout, nil
	}

	if e.ownWriteLocked() {
		e.rememberFrames(windows, false)

		return "", nil
	}

	kind, dragged := e.draggedLocked(windows)
	if kind == "" {
		// No managed window moved, so what moved was a plain drag of a
		// window the layout has given up. Where that landed is where the
		// next drag of it is measured from.
		e.rememberFrames(windows, false)
	}

	return kind, dragged
}

// displaySignature names a set of displays by their ids and frames, so a
// display added, removed, or moved in the arrangement reads as a change.
func displaySignature(displays []action.DisplayEntry) string {
	ids := make([]string, 0, len(displays))
	for _, display := range displays {
		ids = append(ids, fmt.Sprintf("%d:%v", display.ID, display.Frame))
	}

	slices.Sort(ids)

	return strings.Join(ids, " ")
}

// draggedLocked is the windows in windows that are no longer where the
// engine placed them, and whether, taken together, they were moved or
// resized.
//
// A window the layout has stopped managing counts only while a modifier key
// is held. A plain drag of a floated window is the user putting it where
// they like. A drag with a key held asks the layout to tile it again. The
// caller holds the lock.
func (e *Engine) draggedLocked(windows action.WindowsInfo) (string, []uint32) {
	var (
		dragged []uint32
		resized bool
	)

	for _, win := range windows.Windows {
		if e.unmanaged[win.Number] && len(e.dragMods) == 0 {
			continue
		}

		placed, ok := e.applied[win.Number]
		if !ok || sameFrame(placed, win.Frame) {
			continue
		}

		dragged = append(dragged, win.Number)

		moved := math.Abs(win.Frame.X-placed.X) + math.Abs(win.Frame.Y-placed.Y)
		sized := math.Abs(win.Frame.Width-placed.Width) + math.Abs(win.Frame.Height-placed.Height)

		if sized >= moved {
			resized = true
		}
	}

	if len(dragged) == 0 {
		return "", nil
	}

	if resized {
		return string(events.WindowResize), dragged
	}

	return string(events.WindowMove), dragged
}

// confirmRefusal is how long after a window is first seen larger than it
// was asked to be that it is read again before that counts as a refusal.
// Safari, Firefox and a terminal apply a size on their own main thread,
// and a read taken as they are still at it sees the old size, which is
// not a minimum. A window that has refused is still larger on the second
// read.
const confirmRefusal = 500 * time.Millisecond

// ownWriteLocked reports whether the windows' frames are still the
// engine's own write landing. They are within the grace after an apply.
// An animation outlasts that grace when an application is slow to answer
// a step. So they also are while any window is still on its way, and
// within the grace after the last one landed. The caller holds the lock.
func (e *Engine) ownWriteLocked() bool {
	if time.Since(e.appliedAt) < e.resizeGrace {
		return true
	}

	lander, ok := e.desktop.(lander)
	if !ok {
		return false
	}

	landedAt, landed := lander.WaitLanded(0)

	return !landed || time.Since(landedAt) < e.resizeGrace
}

// rememberLater reads back where the windows the engine placed actually
// are, and keeps that. Nothing in the pass needs the answer, so the read
// runs after the pass has returned rather than holding it, and it keeps
// what it read only while the apply it was started for is the latest.
//
// The engine reads a window seen larger than asked once more after
// confirmRefusal before it learns a minimum from it. It does the same for a
// window seen smaller than its minimum before it forgets that minimum, since
// an application still resizing on its own reports sizes on the way. It
// learns and forgets nothing while the user holds a mouse button, since the
// size then is the user's. After an animated apply, an application can drop the last steps
// of the animation, so a window still larger after the second read gets its
// frame written once more without animation, and is read a third time.
func (e *Engine) rememberLater(appliedAt time.Time) {
	// The pass replaces the titles map rather than writing to it, so the map
	// taken here does not change while the reads below use it.
	titles := e.titles

	e.background.Go(func() {
		// An animated apply returns as the windows set off, so the read
		// waits for them to land. An application slow to answer a step
		// lands its windows late, and the read waits for that too.
		if settle := e.animationSettle(); settle > 0 {
			time.Sleep(settle)

			if lander, ok := e.desktop.(lander); ok {
				lander.WaitLanded(landingLimit)
			}
		}

		windows, err := e.readWindows(titles)
		if err != nil {
			e.logger.Debugw("frames not read back, windows unreadable", "err", err)

			return
		}

		e.mu.Lock()

		if !e.appliedAt.Equal(appliedAt) {
			e.mu.Unlock()

			return
		}

		e.rememberFrames(windows, false)
		suspect := e.refusedLocked(windows)
		shrunk := e.shrunkLocked(windows)
		animated := e.animation != nil
		e.mu.Unlock()

		if len(suspect) == 0 && !shrunk {
			return
		}

		time.Sleep(confirmRefusal)

		windows, err = e.readWindows(titles)
		if err != nil {
			e.logger.Debugw("frames not read back, windows unreadable", "err", err)

			return
		}

		if animated {
			e.mu.Lock()
			current := e.appliedAt.Equal(appliedAt)
			suspect = e.refusedLocked(windows)
			e.mu.Unlock()

			if !current {
				return
			}
		}

		if animated && len(suspect) > 0 {
			err := e.run(func() error { return e.desktop.Apply(suspect, nil) })
			if err != nil {
				e.logger.Debugw(
					"rewriting suspect frames failed",
					"count",
					len(suspect),
					"err",
					err,
				)
			}

			time.Sleep(confirmRefusal)

			windows, err = e.readWindows(titles)
			if err != nil {
				return
			}
		}

		e.mu.Lock()
		defer e.mu.Unlock()

		held := e.mouseDown != nil && e.mouseDown()
		if e.appliedAt.Equal(appliedAt) && !held {
			e.rememberFrames(windows, true)
		}
	})
}

// refusedLocked is the asked frame of every window that is larger than it
// on an axis. The caller holds the lock.
func (e *Engine) refusedLocked(windows action.WindowsInfo) []action.WindowFrame {
	var suspect []action.WindowFrame

	for _, win := range windows.Windows {
		asked, ok := e.requested[win.Number]
		if !ok {
			continue
		}

		if win.Frame.Width > asked.Width+samePoint || win.Frame.Height > asked.Height+samePoint {
			suspect = append(suspect, action.WindowFrame{Number: win.Number, Frame: asked})
		}
	}

	return suspect
}

// shrunkLocked reports whether a window the engine placed is smaller on an
// axis than the minimum the engine learned for it. That window may no longer
// have the minimum. The caller holds the lock.
func (e *Engine) shrunkLocked(windows action.WindowsInfo) bool {
	for _, win := range windows.Windows {
		minSize, ok := e.minSizes[win.Number]
		if !ok {
			continue
		}

		if _, asked := e.requested[win.Number]; !asked {
			continue
		}

		if win.Frame.Width < minSize.Width-samePoint ||
			win.Frame.Height < minSize.Height-samePoint {
			return true
		}
	}

	return false
}

// rememberFrames keeps where the windows the engine placed are in windows,
// and with learn set, what each refused: a window that landed larger than
// it was asked to be has a minimum, which the next input tells the layout.
// Learning one asks for another pass, so the layout can make room for it
// now rather than on the next event. A window that later takes a smaller
// size forgets the axis, since an application's minimum moves with its
// content.
//
// Only a read taken once the frames have landed may learn: one taken while
// an animation is still stepping them sees a size on the way, and would
// learn it, then forget it a moment later. The caller holds the lock.
func (e *Engine) rememberFrames(windows action.WindowsInfo, learn bool) {
	learned := false

	for _, win := range windows.Windows {
		if _, ok := e.applied[win.Number]; !ok && !e.unmanaged[win.Number] {
			continue
		}

		e.applied[win.Number] = win.Frame

		if !learn {
			continue
		}

		if asked, ok := e.requested[win.Number]; ok &&
			e.learnMinSize(win.Number, win.BundleID, win.Display, asked, win.Frame) {
			learned = true
		}
	}

	if learned {
		e.saveMinSizes()

		select {
		case e.wake <- Event{Kind: EventRelayout}:
		default:
		}
	}
}

// learnMinSize updates the minimum kept for number from what was asked and
// what landed, and reports whether the minimum grew on either axis. Only
// growth asks for a pass: a layout that honors the minimum lands the
// window where it asked, and one that ignores it lands it where it did
// last time, so neither learns again and the passes stop.
func (e *Engine) learnMinSize(
	number uint32,
	bundleID string,
	display int,
	asked, landed action.Frame,
) bool {
	// A window with no record of its own starts from its application's,
	// which is what the layout was handed for it. Landing at that is
	// expected, and asks for no pass.
	minSize, known := e.minSizes[number]
	if !known {
		minSize = e.appMinSizes[bundleID]
	}

	// The window server clamps a frame asked for past the edge of the
	// display, and what lands is the clamp's size, not a minimum.
	visible := e.visible[display]
	if visible.Width > 0 && (asked.X < visible.X-samePoint ||
		asked.X+asked.Width > visible.X+visible.Width+samePoint) {
		return false
	}

	if visible.Height > 0 && (asked.Y < visible.Y-samePoint ||
		asked.Y+asked.Height > visible.Y+visible.Height+samePoint) {
		return false
	}

	// No window has a minimum as large as its display. A window landed at
	// that size took a frame that never applied, and is not a refusal.
	wholeWidth := visible.Width > 0 && landed.Width >= visible.Width-samePoint
	wholeHeight := visible.Height > 0 && landed.Height >= visible.Height-samePoint

	grew := false

	switch {
	case wholeWidth:
	case landed.Width > asked.Width+samePoint:
		grew = grew || landed.Width > minSize.Width+samePoint
		minSize.Width = landed.Width
	case landed.Width < minSize.Width-samePoint:
		minSize.Width = 0
	}

	switch {
	case wholeHeight:
	case landed.Height > asked.Height+samePoint:
		grew = grew || landed.Height > minSize.Height+samePoint
		minSize.Height = landed.Height
	case landed.Height < minSize.Height-samePoint:
		minSize.Height = 0
	}

	if was := e.minSizes[number]; was != minSize {
		e.logger.Debugw(
			"window minimum changed",
			"window", number,
			"asked_w", asked.Width, "asked_h", asked.Height,
			"landed_w", landed.Width, "landed_h", landed.Height,
			"was_w", was.Width, "was_h", was.Height,
			"now_w", minSize.Width, "now_h", minSize.Height,
		)
	}

	if minSize == (action.MinSize{}) {
		delete(e.minSizes, number)
	} else {
		if _, held := e.minSizes[number]; !held && len(e.minSizes) >= maxKeptMinSizes {
			for other := range e.minSizes {
				delete(e.minSizes, other)

				break
			}
		}

		e.minSizes[number] = minSize
	}

	if grew && bundleID != "" {
		app := e.appMinSizes[bundleID]
		app.Width = math.Max(app.Width, minSize.Width)
		app.Height = math.Max(app.Height, minSize.Height)
		e.appMinSizes[bundleID] = app
	}

	return grew
}

// saveMinSizes writes the applications' minimums to the store, when there
// is one. A write that fails is logged, and loses only the memory across a
// restart. The caller holds the lock.
func (e *Engine) saveMinSizes() {
	if e.store == "" {
		return
	}

	data, err := json.Marshal(minSizeStore{Version: minSizeStoreVersion, Apps: e.appMinSizes})
	if err != nil {
		return
	}

	err = os.MkdirAll(filepath.Dir(e.store), storeDirMode)
	if err != nil {
		e.logger.Warnw("learned minimums not saved", "path", e.store, "err", err)

		return
	}

	err = writeStore(e.store, data)
	if err != nil {
		e.logger.Warnw("learned minimums not saved", "path", e.store, "err", err)
	}
}

// writeStore writes data to a temporary file and renames it over path. A
// daemon stopped mid-write then leaves the previous store, not a truncated
// one that the next start discards.
func writeStore(path string, data []byte) error {
	tmpFile, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}

	tmpPath := tmpFile.Name()

	_, err = tmpFile.Write(data)
	if err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)

		return err
	}

	// CreateTemp makes the file 0600, and the store has always been 0644.
	err = tmpFile.Chmod(storeFileMode)
	if err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)

		return err
	}

	err = tmpFile.Close()
	if err != nil {
		_ = os.Remove(tmpPath)

		return err
	}

	err = os.Rename(tmpPath, path)
	if err != nil {
		_ = os.Remove(tmpPath)
	}

	return err
}

// storeDirMode and storeFileMode are the permissions of the store and the
// directory made for it: the user's own, readable by all, as the socket's
// directory is.
const (
	storeDirMode  = 0o755
	storeFileMode = 0o644
)

// maxKeptMinSizes bounds the minimums the engine remembers. A window on
// another space is not listed by any read, so a minimum cannot be dropped
// when its window closes without being dropped when its space is merely
// left, and then it would be relearned, an overlap at a time, on every
// return. The bound is instead: a desktop has far fewer windows than this,
// and a stale entry costs one wrong frame on a number the window server
// happens to reuse.
const maxKeptMinSizes = 512

// inFullScreenTransition reports whether the desktop is switching to or from
// a full-screen space. Either a display shows one, or a window covers a
// display's whole frame, menu bar included. Only a full-screen window can do
// that, and it does while its space is not yet, or no longer, in front.
func inFullScreenTransition(
	windows []action.WindowEntry,
	displays []action.DisplayEntry,
	fullScreen map[uint32]bool,
) bool {
	for _, display := range displays {
		if fullScreen[display.ID] {
			return true
		}

		for _, win := range windows {
			if sameFrame(win.Frame, display.Frame) {
				return true
			}
		}
	}

	return false
}

func (e *Engine) readWindows(titles map[uint32]string) (action.WindowsInfo, error) {
	var windows action.WindowsInfo

	err := e.run(func() error {
		var err error

		windows, err = e.windowsWithTitles(titles)

		return err
	})

	return windows, err
}

// windowsWithTitles reads the windows, taking the titles in known as they
// are when the desktop can. A read that only compares frames would otherwise
// ask every application for its window titles again, which costs one round
// trip per window without Screen Recording.
func (e *Engine) windowsWithTitles(known map[uint32]string) (action.WindowsInfo, error) {
	if titled, ok := e.desktop.(titledWindower); ok {
		return titled.WindowsWithTitles(known)
	}

	return e.desktop.Windows()
}

// readDesktop reads the windows, the displays, and which displays show a
// full-screen space, in one turn of the serializer.
func (e *Engine) readDesktop() (action.WindowsInfo, []action.DisplayEntry, map[uint32]bool, error) {
	var (
		windows    action.WindowsInfo
		displays   []action.DisplayEntry
		fullScreen map[uint32]bool
	)

	err := e.run(func() error {
		var err error

		windows, err = e.windowsWithTitles(e.titles)
		if err != nil {
			return err
		}

		displays, err = e.desktop.Displays()
		if err != nil {
			return err
		}

		fullScreen, err = e.desktop.FullScreenDisplays()

		return err
	})

	return windows, displays, fullScreen, err
}

func sameFrame(first, second action.Frame) bool {
	return nearFrame(first, second, samePoint)
}

// nearFrame reports whether two frames differ by at most slack on every edge.
func nearFrame(first, second action.Frame, slack float64) bool {
	return math.Abs(first.X-second.X) <= slack &&
		math.Abs(first.Y-second.Y) <= slack &&
		math.Abs(first.Width-second.Width) <= slack &&
		math.Abs(first.Height-second.Height) <= slack
}

// run puts fn through the serializer when there is one.
func (e *Engine) run(fn func() error) error {
	if e.serialize == nil {
		return fn()
	}

	return e.serialize(fn)
}
