package stackbar

import (
	"context"
	"slices"
	"strings"
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/events"
	"github.com/y3owk1n/mimi/internal/native"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// Tab is one window in a stack, as the bar shows it.
type Tab struct {
	Number uint32
	PID    int
	Title  string
}

// Bar is one stack's tab bar: its own frame, the window seen, and a tab for
// every window in the stack.
type Bar struct {
	Frame action.Frame
	// Front is the window seen, which the bar is ordered beside.
	Front uint32
	Tabs  []Tab
	// Active is the tab of the window seen, counting from 0.
	Active int
	// Focused is whether the window seen has keyboard focus. The bar is
	// dimmed when it does not, as a window's own is.
	Focused bool
}

// Drawer puts the bars on screen. The real one is the native overlay;
// the tests use a fake.
type Drawer interface {
	// Sync shows exactly these bars. One already up moves to its new frame
	// with animation, or at once when it is nil.
	Sync(bars []Bar, animation *action.Animation)
	Clear()
}

const (
	// gap is the space between a bar and the window under it, in points.
	gap = 4.0
	// leastFrames is how many times the bar's height a stack must be tall
	// to get one. A shorter stack keeps the room for its windows.
	leastFrames = 4
)

// Tracker draws the stacks the engine reports. It is safe to use from several
// goroutines: the engine reports from a pass, a reload replaces the config
// from the signal loop, and titles change from Run.
type Tracker struct {
	draw   Drawer
	desk   Desktop
	logger *zap.SugaredLogger

	mu      sync.Mutex
	enabled bool
	height  float64
	// shown is the bars of the last report, so a title that changes has a tab
	// to go in.
	shown []Bar
	// drawn is whether any bar was drawn since the last Clear. The bars of a
	// space that is not in front stay up after a report of none, so the next
	// one must draw again.
	drawn bool
	// passes counts the reports from the engine, so a click that failed does
	// not undo what a later one drew.
	passes uint64
}

// New returns a tracker that draws nothing until Update enables it.
func New(draw Drawer, desk Desktop, logger *zap.SugaredLogger) *Tracker {
	if logger == nil {
		logger = zap.NewNop().Sugar()
	}

	return &Tracker{draw: draw, desk: desk, logger: logger}
}

// Update applies the [tiling.stackbar] section. Switching it off takes every
// bar off screen at once rather than waiting for the next pass, since there
// may not be one.
func (t *Tracker) Update(cfg config.StackbarConfig) {
	t.mu.Lock()
	defer t.mu.Unlock()

	switchedOff := t.enabled && !cfg.Enabled
	t.enabled, t.height = cfg.Enabled, cfg.Height

	if switchedOff {
		t.clearLocked()
	}
}

// Clear takes every bar off screen, on every space.
func (t *Tracker) Clear() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.clearLocked()
}

// Reserve is the height a stack's bar needs at the top of its frame, which the
// engine takes out of every window in the stack. It is 0 while bars are off
// and for a stack too short to spare the room.
func (t *Tracker) Reserve(stack tiling.PlacedStack) float64 {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.reserveLocked(stack)
}

// Show draws exactly these stacks and no others. The engine calls it in every
// pass, with every display's stacks at once.
func (t *Tracker) Show(stacks []tiling.PlacedStack, animation *action.Animation) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if !t.enabled {
		return
	}

	bars := make([]Bar, 0, len(stacks))

	for _, stack := range stacks {
		height := t.reserveLocked(stack)
		if height == 0 {
			continue
		}

		bars = append(bars, barOf(stack, height))
	}

	if len(bars) == 0 && !t.drawn {
		return
	}

	t.passes++
	t.shown, t.drawn = bars, true
	t.draw.Sync(bars, animation)
}

// barOf is the bar for a stack with height reserved for it.
func barOf(stack tiling.PlacedStack, height float64) Bar {
	frame := stack.Frame
	frame.Height = height - gap

	active := activeIndex(stack.Stack)

	tabs := make([]Tab, len(stack.Members))
	for index, member := range stack.Members {
		tabs[index] = Tab{
			Number: member.Number,
			PID:    member.PID,
			Title:  titleOr(member.Title, member.App),
		}
	}

	return Bar{
		Frame:   frame,
		Front:   stack.Windows[active],
		Tabs:    tabs,
		Active:  active,
		Focused: stack.Focused,
	}
}

// titleOr is the window's title on one line, or its application's name when it
// has none.
func titleOr(title, app string) string {
	title = strings.TrimSpace(lineBreaks.Replace(title))
	if title == "" {
		return app
	}

	return title
}

//nolint:gochecknoglobals // a fixed set
var lineBreaks = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

// activeIndex is where the window the layout means to be seen sits among the
// stack's windows, or 0 when it names one that is not in the stack.
func activeIndex(stack tiling.Stack) int {
	return max(slices.Index(stack.Windows, stack.Active), 0)
}

// KindFilter is the bus filter for Run's subscription: title changes, and only
// while a bar is up.
func (t *Tracker) KindFilter() events.KindFilter {
	return func(kind events.EventKind) bool {
		if kind != events.WindowTitleChange {
			return false
		}

		t.mu.Lock()
		defer t.mu.Unlock()

		return len(t.shown) > 0
	}
}

// Run keeps the tabs' titles current and does what the user asks of a tab,
// until ctx is done. A title that changes runs no pass.
func (t *Tracker) Run(
	ctx context.Context,
	sub events.Subscriber,
	asked <-chan native.StackTabEvent,
) {
	for {
		select {
		case <-ctx.Done():
			return
		case evt, ok := <-sub:
			if !ok {
				return
			}

			t.retitle(evt)
		case evt := <-asked:
			t.answer(ctx, evt)
		}
	}
}

// reserveLocked is Reserve under the lock.
func (t *Tracker) reserveLocked(stack tiling.PlacedStack) float64 {
	if !t.enabled || stack.Frame.Height < t.height*leastFrames {
		return 0
	}

	return t.height
}

// retitle puts the event's title in its window's tab and draws the bars again.
func (t *Tracker) retitle(evt events.Event) {
	title := titleOr(evt.WindowTitle, evt.AppName)

	t.mu.Lock()
	defer t.mu.Unlock()

	bar, tab := t.findLocked(evt.WindowNumber)
	if tab < 0 || t.shown[bar].Tabs[tab].Title == title {
		return
	}

	// The drawer may still hold the old slices.
	t.shown = slices.Clone(t.shown)
	t.shown[bar].Tabs = slices.Clone(t.shown[bar].Tabs)
	t.shown[bar].Tabs[tab].Title = title
	t.draw.Sync(t.shown, nil)
}

// clearLocked is Clear under the lock.
func (t *Tracker) clearLocked() {
	t.passes++
	t.shown, t.drawn = nil, false
	t.draw.Clear()
}
