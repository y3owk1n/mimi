package tiling

import (
	"encoding/json"

	"github.com/y3owk1n/mimi/internal/action"
)

// InputVersion is the version of the input a layout reads. It moves when a
// field is renamed, removed, or changes meaning, so a layout can refuse an
// input it was not written for; adding a field does not move it.
const InputVersion = 1

// Event is why the engine ran: the kind of the event that woke it, the
// application the event was about when it was about one, and for a command
// the user sent, its name and arguments.
type Event struct {
	Kind     string   `json:"kind"`
	App      string   `json:"app,omitempty"`
	BundleID string   `json:"bundleId,omitempty"`
	PID      int      `json:"pid,omitempty"`
	Name     string   `json:"name,omitempty"`
	Args     []string `json:"args,omitempty"`
	// Windows are the windows a window_move or window_resize event is
	// about: the ones the user dragged, by number, so a layout knows which
	// window moved or which edge was dragged without diffing frames itself.
	Windows []uint32 `json:"windows,omitempty"`
	// Modifiers are the modifier keys held during a window_move or
	// window_resize, as shift, control, option, and command, so a layout
	// can give an Option-drag or a Shift-drag a meaning of its own. Absent
	// when none was held.
	Modifiers []string `json:"modifiers,omitempty"`
	// Tab is whether the user dragged the window by its tab, out of its
	// stack. The window alone moves then, not the stack.
	Tab bool `json:"tab,omitempty"`
	// Into and Index are where a tab_move put the tab: the stack that holds
	// the window Into, and the place among its windows counting from 0,
	// without the one dragged.
	Into  uint32 `json:"into,omitempty"`
	Index *int   `json:"index,omitempty"`

	// at is where the pointer let go of the tab, or holds it.
	at *Point
	// yields is whether the pass gives way to a drag that begins under it.
	yields bool
}

// Input is everything the layout is told for one display: the event, the
// display to fill and the space in front on it, the windows whose centers
// are on that display as the queries report them, every display for
// reference, and the state the layout returned on its last run for this
// display and space, or null the first time. A stacked window's frame and
// minimum height include the room taken for its tab bar.
//
// The engine runs the layout once per display that has windows, so a layout
// is written for one display and never sees another's windows. A window
// dragged to another display leaves one input and appears in the other on
// the next run.
type Input struct {
	Version int                 `json:"version"`
	Event   Event               `json:"event"`
	Display action.DisplayEntry `json:"display"`
	Space   int                 `json:"space"`
	// Gap is the space to leave between windows and at the display's
	// edges, in points: tiling.gap when the config sets it, else the macOS
	// tiled-window margin resize_window honors too, or 0 when that is
	// off. Resolved here so every layout uses the one number.
	Gap      float64               `json:"gap"`
	Displays []action.DisplayEntry `json:"displays"`
	Focused  int                   `json:"focused"`
	// FocusKeptOut is true when the focused window is one tiling.rules
	// keep from the layout, so Focused is -1 while a window has focus. A
	// layout that hands focus out after a close leaves it alone then, as
	// when Finder takes focus back from a closing Quick Look panel.
	FocusKeptOut bool                 `json:"focusKeptOut,omitempty"`
	Windows      []action.WindowEntry `json:"windows"`
	State        json.RawMessage      `json:"state"`
	// Stacks is the stacks the layout last named on this display, handed
	// back for the same reason Unmanaged is.
	Stacks []Stack `json:"stacks,omitempty"`
	// Unmanaged is the windows on this display the layout last said it is
	// not managing, by number. The engine hands the set back so that a
	// layout restarted mid-session, or one that keeps its floats somewhere
	// other than state, can pick it up again instead of disagreeing with
	// the engine about which windows are its own.
	Unmanaged []uint32 `json:"unmanaged,omitempty"`
	// Replaced is the windows on this display that took the place of one
	// the last pass had here. A native tab is a window of its own, so
	// bringing another tab to the front, opening one, or closing the one in
	// front swaps the window number at the tab group's frame. A layout that
	// renames Was to Window in its state keeps the group where it was. A
	// layout that does not sees a window close and another open.
	Replaced []Replacement `json:"replaced,omitempty"`

	// spaceID is which space Space names, as the window server identifies
	// it, and it is what the engine files this input's state under. It is
	// unexported because a layout has no use for it. Space is the number
	// the user counts, and this is the number that does not change when the
	// user reorders their spaces in Mission Control. It is 0 when the space
	// could not be resolved, and the engine then keeps no state at all.
	spaceID uint64
}

// Replacement is a window that took another's place. Window is now where Was
// was on the last pass, from the same application, on the same space.
type Replacement struct {
	Window uint32 `json:"window"`
	Was    uint32 `json:"was"`
}

// Output is what the layout prints back: the frames to apply, in the shape
// apply_frames takes, and the state to hand it next time. A layout that
// prints nothing at all is read as an empty Output, which changes nothing.
type Output struct {
	Frames []action.WindowFrame `json:"frames"`
	State  json.RawMessage      `json:"state"`
	// Focus, when set, is the window the layout wants keyboard focus on,
	// given before the frames are applied: how a layout moves focus along
	// its own structure, a strip's next column say, where spatial focus
	// cannot.
	Focus uint32 `json:"focus,omitempty"`
	// Before is command lines the engine runs through settings.hook_shell
	// before the focus and the frames, all at once. It waits for every one,
	// each bounded by tiling.command_timeout_secs, so they have finished
	// when the frames move.
	Before []string `json:"before,omitempty"`
	// After is command lines the engine runs through settings.hook_shell
	// once the frames have been applied, and once the animation has ended
	// when one runs. They run detached from the pass, in order, each
	// bounded by tiling.command_timeout_secs, with their output dropped. A
	// layout uses it to act on the frames it returned, warping the cursor
	// to the focused window say, once they are known to be applied.
	After []string `json:"after,omitempty"`
	// Stacks is the sets of windows this run put in one place, so that only
	// one of each set is seen at a time. mimi draws an indicator over each,
	// and hands them back on the next input.
	//
	// The engine gives every member the frame the layout returned for it and
	// changes no z-order of its own, because macOS gives no way to raise one
	// application's window above another's without also focusing it. So the
	// member on top is the one with keyboard focus, and a layout moves
	// between members with the Focus key.
	Stacks []Stack `json:"stacks,omitempty"`
	// Unmanaged is the windows this run was given that the layout is
	// leaving alone, by number, such as the ones it floats.
	//
	// Leaving a window out of Frames says only that it does not move this
	// pass, which is what a layout maximizing one window over the rest
	// does. Naming it here says the layout has no opinion about where it
	// goes at all, so the engine stops watching it. Dragging an unmanaged
	// window raises no pass and shows no drop zone, unless a modifier key
	// is held, which is what lets the mouse tile a floated window again. A
	// window named on one run stays unmanaged until a later run for the
	// same display leaves it out of this list.
	Unmanaged []uint32 `json:"unmanaged,omitempty"`
	// Target is, for a window_move or window_resize, the window the drag
	// is acting on other than the dragged one: the one it swaps with, the
	// column it joins, or the stack it lands in. The drop zone highlights
	// it while the button is down, so the user sees which window a drop
	// would affect before letting go. A pass ignores it.
	Target *Target `json:"target,omitempty"`
	// Commands is the command names the layout answers. mimi sends focus_window,
	// move_window, maximize_window and float_window to a layout that lists
	// focus, move, togglemax and togglefloat, and refuses a command no layout
	// lists. A layout that leaves it out is sent only what mimi tiling cmd
	// names.
	Commands []string `json:"commands,omitempty"`
}

// Target is the window a drag would act on and how, as the layout names
// it. Action is the layout's own word, swap or insert or stack say. The
// engine passes it through and gives it no meaning.
type Target struct {
	Window uint32 `json:"window"`
	Action string `json:"action,omitempty"`
}

// Stack is windows the layout put in one place, with the one it means to be
// seen. Every member has the same frame, so the one in front hides the rest.
//
// Active is the member the layout wants seen. It is what the indicator marks,
// and it is the layout's own reckoning rather than a reading of the desktop:
// the member actually in front is the one with focus, which the input reports
// as Focused and orders by each window's Order.
type Stack struct {
	Windows []uint32 `json:"windows"`
	Active  uint32   `json:"active"`
}

// PlacedStack is a stack together with the frame its windows share, which is
// what something drawing a mark over it needs and what the layout never has
// to repeat: the engine already has every frame the layout returned.
type PlacedStack struct {
	Stack

	Frame action.Frame `json:"frame"`
	// Members is Windows as the pass read them, in the same order.
	Members []StackMember `json:"members"`
	// Focused is whether one of the windows has keyboard focus.
	Focused bool `json:"focused"`
}

// StackMember is one window of a stack, with what a tab for it shows.
type StackMember struct {
	Number uint32 `json:"number"`
	PID    int    `json:"pid"`
	App    string `json:"app"`
	Title  string `json:"title"`
}

// Event kinds the engine reports beyond the hookable ones it forwards from
// the bus: a preview run by hand, a relayout asked for by name, a named
// command whose meaning is the layout's to decide, and the two passes the
// daemon's own lifecycle runs.
const (
	EventPreview  = "preview"
	EventRelayout = "relayout"
	EventCommand  = "command"
	// EventTabMove is a tab the user dropped among a stack's tabs, its own
	// or another one's.
	EventTabMove = "tab_move"
	// EventStartup is the pass the daemon runs as it starts with tiling
	// enabled, so the windows already open are laid out without waiting for
	// one of them to change.
	EventStartup = "startup"
	// EventReload is the pass a reload runs when it switches tiling on or
	// names another layout. A reload that changes neither runs none.
	EventReload = "reload"
)

// EventFromArgs is the tiling action's payload as the layout hears of it.
func EventFromArgs(args action.TilingArgs) Event {
	if args.Kind == action.TilingCommand {
		return Event{Kind: EventCommand, Name: args.Name, Args: args.Args}
	}

	return Event{Kind: EventRelayout}
}
