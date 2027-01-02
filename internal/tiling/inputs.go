package tiling

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/events"
)

// tabSlack is how far a window may sit from the frame of the window it
// replaces, on any edge, and still count as taking its place. A native tab
// takes about 200 ms to settle into the group's frame after it opens.
// Terminal sizes its windows in whole text lines, and when its tab bar
// appears it gives the new tab a height up to 11 points off.
const tabSlack = 32.0

// keepUnmanaged records which of the windows this run was given the layout is
// leaving alone. Only those windows are reclassified, so a run for one display
// never speaks for another's, and a window the run was not given keeps
// whatever it was.
//
// A layout can repeat the list it was handed and still place every window. When
// the list comes from another layout, the windows it places are its own, as
// leftAloneLocked says. The caller holds the lock.
func (e *Engine) keepUnmanaged(input Input, out Output) {
	for _, win := range input.Windows {
		delete(e.unmanaged, win.Number)
	}

	for _, number := range e.leftAloneLocked(input, out) {
		e.unmanaged[number] = true
	}
}

// leftAloneLocked is the windows out leaves alone, less the ones it only repeats
// from another layout's list and places. The caller holds the lock.
func (e *Engine) leftAloneLocked(input Input, out Output) []uint32 {
	layout := e.layoutOfLocked(input)

	return slices.DeleteFunc(slices.Clone(out.Unmanaged), func(number uint32) bool {
		before, _, _ := e.asks.layoutOf(number)

		return before != layout && slices.Contains(input.Unmanaged, number) &&
			slices.ContainsFunc(out.Frames, func(frame action.WindowFrame) bool {
				return frame.Number == number
			})
	})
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
	created := event.Kind == string(events.WindowCreated) && event.PID != 0

	if created {
		e.expectWindow(event.PID)
	}

	read, err := e.readInputsLocked(false)
	if err != nil {
		return nil, err
	}

	if created && e.listed != nil {
		deadline := time.Now().Add(newWindowWait)

		for !e.newWindowOf(read.listed, event.PID) && time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(newWindowPoll):
			}

			e.expectWindow(event.PID)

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

	e.ruledOut = maps.Clone(e.listed)
	for _, win := range read.windows.Windows {
		delete(e.ruledOut, win.Number)
	}

	if created || event.Kind == string(events.WindowClosed) {
		e.expireMinSizesLocked()
	}

	inputs := e.buildInputsLocked(event, read)
	e.logLeftOut(read, inputs)

	e.carryReplacedLocked(inputs)
	e.payOwedLocked(inputs)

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

	e.giveBackTaken(inputs)

	return inputs, nil
}

// focusedIn is the window with keyboard focus in the inputs, or 0 when the
// layout was not given it.
func focusedIn(inputs []Input) uint32 {
	for _, input := range inputs {
		if input.Focused >= 0 {
			return input.Windows[input.Focused].Number
		}
	}

	return 0
}

// expectWindow makes the next read ask the application with pid for its
// windows, on a desktop that would otherwise not ask again.
func (e *Engine) expectWindow(pid int) {
	if expecter, ok := e.desktop.(windowExpecter); ok {
		expecter.ExpectWindow(pid)
	}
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

// payOwedLocked adds the replacements an abandoned pass found to the inputs. A
// window that has been replaced again since stands for the first one. One whose
// window is in no input, after a space switch, stays owed. The caller holds the
// lock.
func (e *Engine) payOwedLocked(inputs []Input) {
	e.owed = slices.DeleteFunc(e.owed, func(owed Replacement) bool {
		for index := range inputs {
			input := &inputs[index]

			again := slices.IndexFunc(input.Replaced, func(replaced Replacement) bool {
				return replaced.Was == owed.Window
			})
			if again >= 0 {
				input.Replaced[again].Was = owed.Was

				return true
			}

			if slices.ContainsFunc(input.Windows, func(win action.WindowEntry) bool {
				return win.Number == owed.Window
			}) {
				input.Replaced = append(input.Replaced, owed)

				return true
			}
		}

		return false
	})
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

	if height, ok := e.taken[was]; ok {
		delete(e.taken, was)
		e.taken[now] = height
	}

	if narrowed, ok := e.narrowed[was]; ok {
		delete(e.narrowed, was)
		e.narrowed[now] = narrowed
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

	if !quick {
		front := placeOf(read.displays, read.spaces, read.spaceIDs, read.windows)
		e.asks.setHere(e.layoutAtLocked(front))
	}

	e.readMinSizesLocked(read.windows)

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

// managedLocked is windows less the ones on top, which no layout can place
// beside the others, and the ones tiling.rules keep from the layout, with the
// focused index following the window it named. The second result is whether
// the focused window was kept out. The engine never places a window that is
// kept out, so a drag of it raises no pass and it gets no drop zone. The
// caller holds the lock.
func (e *Engine) managedLocked(windows action.WindowsInfo) (action.WindowsInfo, bool) {
	onTop := func(win action.WindowEntry) bool { return win.OnTop }
	if len(e.rules) == 0 && !slices.ContainsFunc(windows.Windows, onTop) {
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
		if win.OnTop || !config.Managed(e.rules, target) {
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

	inputs := e.buildInputsLocked(event, read)
	e.giveBackTaken(inputs)

	return inputs, nil
}

// buildInputsLocked is one input per display with windows, from read. The
// caller holds the lock.
func (e *Engine) buildInputsLocked(event Event, read desktopRead) []Input {
	displays, spaces, fullScreen, margins, windows := read.displays, read.spaces, read.fullScreen, read.margins, read.windows
	windows.Windows = e.carriedLocked(event, read)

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

			if minSize := e.minSizeLocked(win.Number); minSize != (action.MinSize{}) {
				win.MinSize = &minSize
			}

			input.Windows = append(input.Windows, win)
		}

		if len(input.Windows) > 0 {
			e.adoptLocked(input, read.spaceIDs)
		}

		if len(input.Windows) == 0 || e.layoutOfLocked(input) == "" {
			// No layout runs here, so no tab bar belongs here.
			delete(e.stacks, display.ID)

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

// notHere is why no layout can have a window on display, or "" when one can.
func (r desktopRead) notHere(win action.WindowEntry, display action.DisplayEntry) string {
	switch {
	case r.fullScreen[display.ID]:
		return "full_screen"
	case coversMenuBar(win.Frame, display):
		return "menu_bar"
	case win.Space != 0 && win.Space != r.spaces[display.ID]:
		return "other_space"
	default:
		return ""
	}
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

	reasons := []string{"on_top", "rule", "full_screen", "menu_bar", "other_space", "no_layout"}
	left := make(map[string][]uint32)

	for _, win := range read.listed {
		if given[win.Number] {
			continue
		}

		display, _ := action.DisplayOf(win.Frame, read.displays)

		reason := cmp.Or(read.notHere(win, display), "no_layout")
		switch {
		case win.OnTop:
			reason = "on_top"
		case !managed[win.Number]:
			reason = "rule"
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
