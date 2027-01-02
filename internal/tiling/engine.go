package tiling

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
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

// windowChanger is a Desktop that can tell which windows an action resized or
// moved to another display after since.
type windowChanger interface {
	WindowChanges(since time.Time) []action.WindowChange
}

// windowExpecter is a Desktop that stops asking an application about a window
// it did not list. ExpectWindow makes the next read ask that application again.
type windowExpecter interface {
	ExpectWindow(pid int)
}

// minSizer is a Desktop that can read the smallest size of windows. It leaves
// out a window with no known minimum.
type minSizer interface {
	MinSizes(numbers []uint32) map[uint32]action.MinSize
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
	// configuredOn is tiling.enabled. enabled is that, less a pause.
	configuredOn bool
	// paused is whether the user paused tiling. A reload keeps it.
	paused atomic.Bool
	// gap is tiling.gap when set; nil follows the macOS margin.
	gap *int
	// rules is tiling.rules compiled: which windows the layout never sees.
	rules []config.Rule
	// configuredAnimation is [tiling.animation], or nil when it is off.
	configuredAnimation *action.Animation
	// animation is how the last pass moved the frames, or nil when it moved
	// them at once.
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
	// visits is the last pass on each space, by display and space.
	visits map[string]visit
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
	// asks is what Ask reads to answer without waiting for a pass.
	asks asks
	// stacks is the stacks the layout last named, by display, so a run for
	// one display never speaks for another's, each with the frame its
	// windows share. The indicator is drawn from these and they are handed
	// back on the next input.
	stacks map[uint32][]PlacedStack
	// stacker is what draws the stacks a layout named. It is asked how much
	// of a frame the drawing needs before the frames are written, and
	// told what to draw as they are. nil draws nothing and reserves nothing,
	// which is the CLI's engine and any build with the mark switched off.
	stacker Stacker
	// taken is the height taken off the top of each stacked window for the
	// drawing, by number. Like unmanaged, it keeps an entry for a window that
	// has closed.
	taken map[uint32]float64
	// narrowed is each window tiling.single_max_width made narrower.
	narrowed map[uint32]narrowing
	// held is the tab being dragged outside every bar, or nil.
	held atomic.Pointer[heldTab]
	// seen is every window the last pass laid out, by number, nil before the
	// first, so the engine can tell a window that took another's place from a
	// new one.
	seen map[uint32]seenWindow
	// owed is the replacements an abandoned pass found. The next pass that has
	// the window tells the layout.
	owed []Replacement
	// listed is the number of every window the last pass read, windows the
	// rules keep out included, nil before the first. A window_created pass
	// waits until the window it was raised for joins this list.
	listed map[uint32]bool
	// ruledOut is the ones of them the rules keep from the layout.
	ruledOut map[uint32]bool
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
	// sinceMouseUp reports how long ago the left button came up. With nil, a
	// drag that ends while a layout runs goes unnoticed.
	sinceMouseUp func() time.Duration
	// missionControl reports whether Mission Control or App Expose is up.
	// No pass runs while it is. nil never is.
	missionControl func() bool
	// reduceMotion reports whether Reduce Motion is on.
	reduceMotion func() bool
	// applied is where every window the engine last wrote actually landed,
	// read back rather than as requested, keyed by window number; and
	// appliedAt is when. Together they tell the engine's own resizes from
	// the user's.
	applied   map[uint32]action.Frame
	appliedAt time.Time
	// readAt is when the last pass whose layout ran began to read the
	// windows. A change after that may be missing from what it read.
	readAt time.Time
	// requested is the frame every window in applied was last asked to
	// take.
	requested map[uint32]action.Frame
	// reported is the smallest size the last read gave for each window, and
	// minSizes what the engine learned from a window that kept more than that.
	// A layout is handed the larger of the two, so it can give the window that
	// much and share the rest out.
	reported map[uint32]action.MinSize
	minSizes map[uint32]learnedMinSize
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

	// modeListeners hear of each change of the mode, and toldMode is the last
	// one they heard.
	modeListeners []func(Mode)
	toldMode      Mode
	// configLayouts is the config, for the menu to list its layouts from without
	// the lock. chosen is the layouts the user switched spaces to since, by the
	// window server's identifier for the space.
	configLayouts atomic.Pointer[config.TilingConfig]
	chosen        map[uint64]string
	// picked is each space whose layout the user set, also to default.
	picked map[uint64]bool
	// chosenFor is the layoutSignature of the config chosen was made under.
	chosenFor string
	// savePath is the file the engine saves to, or "", session the login it
	// runs in, and lastSaved what the file holds.
	savePath  string
	session   string
	lastSaved []byte
	// failure is the layout that failed on its last run, or nil, and
	// failureListeners hear when that starts and ends.
	failure          atomic.Pointer[Failure]
	failureListeners []func(failing bool)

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
		taken:       map[uint32]float64{},
		narrowed:    map[uint32]narrowing{},
		writtenAt:   map[string]uint64{},
		visits:      map[string]visit{},
		picked:      map[uint64]bool{},
		pending:     map[string]bool{},
		applied:     map[uint32]action.Frame{},
		requested:   map[uint32]action.Frame{},
		minSizes:    map[uint32]learnedMinSize{},
		titles:      map[uint32]string{},
		resizeGrace: defaultResizeGrace,
		wake:        make(chan Event, 1),
		toldMode:    ModeOff,
	}
}

// defaultResizeGrace covers the router's resize debounce plus an
// application's own settling after a write.
const defaultResizeGrace = time.Second

// missionControlRecheck is how often the engine checks whether Mission
// Control has closed while a pass waits for it. The borders check at the
// same interval.
const missionControlRecheck = 200 * time.Millisecond

// samePoint is how far two frames may differ and still be the same
// placement: macOS stores frames in whole points, and rounds.
const samePoint = 1.0

// Update applies the [tiling] section and the shell it runs under. It is
// what the daemon calls at startup and on every reload.
//
// Enabling the engine, at startup or on a reload, or handing it another
// layout or other rules while enabled, asks for a pass, so the windows already
// open are laid out without waiting for one of them to change. Any other change asks for
// none: a reload that touched a hook should not reshuffle the desktop.
func (e *Engine) Update(cfg config.TilingConfig, shell string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	// A layout the user switched to gives way to a change of the layouts in the
	// config, which would otherwise seem to do nothing.
	hadChosen := len(e.chosen)

	// A layout restored from before a restart is kept while tiling has not been on
	// yet. Tiling stays off until the user allows Accessibility.
	if e.configuredOn && !cfg.Enabled {
		e.chosen = nil
	}

	if cfg.Enabled && e.chosenFor != layoutSignature(cfg) {
		e.chosen, e.chosenFor = nil, layoutSignature(cfg)
	}

	if len(e.chosen) != hadChosen {
		e.saveLocked()
	}

	e.configLayouts.Store(&cfg)

	wasEnabled, hadLayouts, hadConfig := e.configuredOn, layoutSignature(e.layouts), e.configured
	hadBar, hadRules, hadMaxWidth := e.layouts.Stackbar, e.layouts.Rules, e.layouts.SingleMaxWidth

	e.configuredOn = cfg.Enabled
	if !cfg.Enabled {
		e.paused.Store(false)
	}

	e.enabled.Store(cfg.Enabled && !e.paused.Load())
	e.tellModeLocked()
	e.layouts = cfg
	e.gap = cfg.Gap

	rules, err := config.CompileRules(cfg.Rules)
	if err != nil {
		// Load validated every rule, so a bad one reached the engine some
		// other way. The layout then sees every window.
		e.logger.Warnw("rules rejected", "err", err)
	}

	e.rules = rules

	e.configuredAnimation = nil
	if cfg.Animation.Enabled {
		e.configuredAnimation = &action.Animation{
			DurationMS: cfg.Animation.DurationMS,
			Easing:     cfg.Animation.Easing,
		}
	}

	e.configured = true
	e.shell = shell
	e.commandTimeout = time.Duration(cfg.CommandTimeoutSecs) * time.Second
	e.onDrag.Store(cfg.RelayoutOnDrag)
	e.settle = time.Duration(cfg.DebounceMS) * time.Millisecond

	e.setProgramsLocked()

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

	if hadLayouts != layoutSignature(cfg) {
		e.setFailureLocked(nil)
	}

	// The tab bar's height comes off the windows, a rule may take one in or out,
	// and the width limit resizes one, so a change to any lays them out again. A
	// pause ends with a pass of its own.
	if !cfg.Enabled || e.paused.Load() ||
		(wasEnabled && hadLayouts == layoutSignature(cfg) && hadBar == cfg.Stackbar &&
			hadMaxWidth == cfg.SingleMaxWidth &&
			reflect.DeepEqual(hadRules, cfg.Rules)) {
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

// ReloadLayouts starts every resident layout again from its file and lays the
// windows out, so an edited layout takes effect. Update keeps a resident layout
// running, since most config changes are not about it.
func (e *Engine) ReloadLayouts() {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.configuredOn {
		return
	}

	e.stopResidentLocked()
	e.setProgramsLocked()

	if e.paused.Load() {
		return
	}

	select {
	case e.wake <- Event{Kind: EventReload}:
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

// SetMouseUp names the function that reports how long ago the left mouse
// button came up.
func (e *Engine) SetMouseUp(since func() time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.sinceMouseUp = since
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

// SetReduceMotion names the function that reports whether Reduce Motion is
// on. The engine calls it before each pass. While the setting is on, the
// pass moves the frames at once.
func (e *Engine) SetReduceMotion(on func() bool) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.reduceMotion = on
}

// SetModifiers names the function that reports the modifier keys held. The
// engine reads it while a drag is held, and the event the drag settles into
// carries what was held last, so a layout can tell an Option-drag apart.
func (e *Engine) SetModifiers(held func() []string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.modifiers = held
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
		// creators holds the pid of each application that created a window
		// in this burst. The pass reports only the burst's last event.
		creators []int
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

	// holdForDrop puts the pending event off until the user lets go of the
	// window they are dragging. What the drop turns out to be runs instead, or
	// the event itself when it was no drag.
	holdForDrop := func() {
		displaced := pending
		asked = &displaced

		arm(Event{Kind: string(events.WindowMove)}, e.settleWindow())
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
			if evt.Kind == events.WindowCreated {
				creators = append(creators, evt.PID)
			}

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

			// Grabbing a window of another application activates that
			// application. A pass now would pull the window back from
			// under the pointer, so it waits for the drop.
			if !isDrag(pending.Kind) && e.dragging() {
				holdForDrop()

				continue
			}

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

			for _, pid := range creators {
				e.expectWindow(pid)
			}

			creators = nil

			pending.yields = !isDrag(pending.Kind)

			err := e.Pass(ctx, pending)
			if errors.Is(err, errDragBegan) {
				holdForDrop()

				continue
			}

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

	err := e.refusalLocked()
	if err != nil {
		return err
	}

	err = e.passLocked(ctx, event)
	if err != nil {
		return err
	}

	return e.unknownCommand(event)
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

// reduceAll runs the layout on every input at once, one goroutine each,
// and returns the outputs in input order. A one-shot layout on two displays
// starts twice in the time of one start. A resident layout answers one
// input at a time either way. The first failure cancels the rest, and
// reduceAll returns it with the outputs that came back before it.
func (e *Engine) reduceAll(ctx context.Context, inputs []Input) ([]Output, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	outputs := make([]Output, len(inputs))

	var (
		runs   sync.WaitGroup
		once   sync.Once
		failed int
		cause  error
	)

	for index, input := range inputs {
		layout := e.programs[e.layoutOfLocked(input)]

		runs.Go(func() {
			var err error

			outputs[index], err = layout.Reduce(ctx, input)
			if err != nil {
				// This stops the other layouts, whose errors then say nothing.
				once.Do(func() {
					failed, cause = index, err

					cancel()
				})
			}
		})
	}

	runs.Wait()

	if cause != nil {
		return outputs[:failed], cause
	}

	for index, input := range inputs {
		outputs[index].narrowed = e.limitSingleLocked(input, outputs[index])
	}

	return outputs, nil
}

// passLocked is Pass under the lock.
func (e *Engine) passLocked(ctx context.Context, event Event) error {
	if !e.enabled.Load() {
		return nil
	}

	if !isDrag(event.Kind) {
		err := e.passActionsLocked(ctx)
		if err != nil {
			return err
		}
	}

	e.animation = e.configuredAnimation
	if e.reduceMotion != nil && e.reduceMotion() {
		e.animation = nil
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
		// A pass the daemon or the CLI gave up on says nothing of the layout.
		if ctx.Err() == nil {
			input := inputs[len(outputs)]
			e.failedLocked(e.layoutOfLocked(input), err)
		}

		return err
	}

	if len(inputs) > 0 {
		e.setFailureLocked(nil)
	}

	layoutMS := time.Since(layoutStart).Milliseconds()

	if event.yields && e.dragBeganLocked(passStart) {
		for _, input := range inputs {
			e.owed = append(e.owed, input.Replaced...)
		}

		return errDragBegan
	}

	e.readAt = passStart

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

		for _, win := range input.Windows {
			delete(e.narrowed, win.Number)
		}

		if out.narrowed.number != 0 {
			e.narrowed[out.narrowed.number] = out.narrowed
		}

		e.keepVisitLocked(input)
		e.keepUnmanaged(input, out)
		e.keepStacks(input, out.Frames, out.Stacks)
	}

	e.keepAsksLocked(inputs, outputs)
	e.saveLocked()

	frames = append(frames, droppedLoose(event, inputs, outputs)...)
	e.reserveForStacks(inputs, frames)

	focused := focus
	if focused == 0 {
		focused = focusedIn(inputs)
	}

	if len(frames) == 0 && focus == 0 && len(before) == 0 && len(after) == 0 {
		e.tellStacks(focused)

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
	// once rather than animated there. One dragged by its tab is still where
	// it was.
	if e.animation != nil && event.at == nil {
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

	// The bars start moving with the windows, and are ordered beside the window
	// just focused.
	e.tellStacks(focused)

	applyStart := time.Now()

	written := frames

	err = e.run(func() error {
		written = e.withoutChanged(frames, passStart)
		if len(written) == 0 {
			return nil
		}

		return e.desktop.Apply(written, e.animation)
	})

	// Whatever the apply reported, some frames may have landed: remember
	// them all as requested, then read back where they are.
	//
	// A window the layout still manages but did not move this pass keeps
	// the placement it already had, so it is still watched for a drag. A
	// layout maximizing one window over the rest returns one frame, and
	// dragging any of the others used to raise nothing at all.
	e.applied = e.stillPlaced(inputs)
	e.requested = make(map[uint32]action.Frame, len(written))

	// A window left out above counts as placed, so its change is noticed even
	// when this was its first pass.
	for _, frame := range frames {
		e.applied[frame.Number] = frame.Frame
	}

	for _, frame := range written {
		e.requested[frame.Number] = frame.Frame
	}

	e.appliedAt = time.Now()
	e.rememberLater(e.appliedAt)

	if err != nil {
		return err
	}

	e.runAfterLocked(after, e.animationDelay(written))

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
		len(written),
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

func (e *Engine) settleWindow() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.settle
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
