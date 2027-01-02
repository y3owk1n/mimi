package action

import (
	"strings"

	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/geometry"
)

// Command is one fully-specified, validated instance of an action. Only the
// field matching Name is read; the others sit at their zero value.
//
// Build one through the constructor its action carries —
// NewFocusWindowCommand, NewSpaceCommand, NewMoveWindowToSpaceCommand,
// NewMoveWindowToDisplayCommand or NewResizeWindowCommand. Each validates as it builds, so a command's
// arguments are checked once, in one implementation, at the moment the command
// comes into existence: the direct path and the daemon path then reject the
// same argument in the same words, and neither reaches a socket to do it.
//
// This is also the value the daemon's socket carries, as JSON, which is why it
// carries JSON tags and why they are worth keeping stable: a daemon that has
// not restarted reads the names below, not the Go ones (see
// docs/adr/0001-typed-versioned-daemon-wire.md, and
// TestRequest_EncodesTheGoldenBytes in internal/ipc, which pins them). The
// action's name lives here and nowhere else on the wire.
//
// The fields stay exported, which makes an ill-formed command unconventional
// to build rather than impossible. That is deliberate: an unexported field
// encodes to {} and reports no error, which would silently empty a payload on
// the daemon path while the direct path worked. What stands in for the
// constructor on that path is ExecuteCommand, which re-checks the payload it
// decoded before driving the desktop with it.
type Command struct {
	Name Name `json:"name"`

	FocusWindow         FocusWindowArgs       `json:"focusWindow,omitzero"`
	Space               SpaceArg              `json:"space,omitzero"`
	MoveWindowToSpace   MoveWindowToSpaceArgs `json:"moveWindowToSpace,omitzero"`
	MoveWindowToDisplay DisplayArg            `json:"moveWindowToDisplay,omitzero"`
	FocusDisplay        DisplayArg            `json:"focusDisplay,omitzero"`
	ResizeWindow        ResizeWindowArgs      `json:"resizeWindow,omitzero"`
	FocusApp            FocusAppArgs          `json:"focusApp,omitzero"`
	ToggleApp           ToggleAppArgs         `json:"toggleApp,omitzero"`
	ApplyFrames         ApplyFramesArgs       `json:"applyFrames,omitzero"`
	Tiling              TilingArgs            `json:"tiling,omitzero"`
	// Window is the payload of close_window, minimize_window and
	// fullscreen_window: which window, when not the frontmost.
	Window     WindowArgs     `json:"window,omitzero"`
	MoveWindow MoveWindowArgs `json:"moveWindow,omitzero"`
	Query      QueryArgs      `json:"query,omitzero"`
}

// QueryArgs is query's payload. Kind is the query to answer.
type QueryArgs struct {
	Kind QueryKind `json:"kind"`
}

// NewQueryCommand builds the request for one query's answer.
func NewQueryCommand(kind QueryKind) Command {
	return Command{Name: NameQuery, Query: QueryArgs{Kind: kind}}
}

// NewStatusCommand builds the status request: which build the daemon is
// and what it is running.
func NewStatusCommand() Command { return Command{Name: NameStatus} }

// NewEventsCommand builds the events request: every hookable event as it
// happens, streamed until the client hangs up.
func NewEventsCommand() Command { return Command{Name: NameEvents} }

// WindowArgs names the window an action acts on: the one with that window
// server number on the active space, or the frontmost when Number is 0.
type WindowArgs struct {
	Number uint32 `json:"number"`
}

// NewWindowCommand builds close_window, minimize_window or
// fullscreen_window for the window numbered, or the frontmost for 0.
func NewWindowCommand(name Name, number uint32) Command {
	return Command{Name: name, Window: WindowArgs{Number: number}}
}

// FocusAppArgs is focus_app's typed payload: the application, as a bundle
// identifier or a name.
type FocusAppArgs struct {
	App string `json:"app"`
}

// ToggleAppArgs is toggle_app's typed payload: the application, as a bundle
// identifier or a name.
type ToggleAppArgs struct {
	App string `json:"app"`
}

// NewFocusAppCommand builds focus_app's command from the one positional
// argument the action takes. The rule is ParseAppArg's, called rather than
// restated.
func NewFocusAppCommand(args []string) (Command, error) {
	app, err := ParseAppArg(NameFocusApp, args)
	if err != nil {
		return Command{}, err
	}

	return Command{Name: NameFocusApp, FocusApp: FocusAppArgs{App: app}}, nil
}

// NewToggleAppCommand is NewFocusAppCommand for toggle_app.
func NewToggleAppCommand(args []string) (Command, error) {
	app, err := ParseAppArg(NameToggleApp, args)
	if err != nil {
		return Command{}, err
	}

	return Command{Name: NameToggleApp, ToggleApp: ToggleAppArgs{App: app}}, nil
}

// ParseAppArg is the only place the argument of focus_app and toggle_app is
// read: exactly one, naming an application by bundle identifier or name, with
// surrounding whitespace not part of the name. It runs validateAppName on what
// it read, the check ExecuteCommand applies to a payload off the socket, so the
// two cannot disagree about what names an application.
func ParseAppArg(name Name, args []string) (string, error) {
	if len(args) != 1 {
		return "", derrors.Newf(
			derrors.CodeInvalidInput,
			"%s requires exactly one argument: an application name or bundle identifier",
			name,
		)
	}

	app := strings.TrimSpace(args[0])

	err := validateAppName(name, app)
	if err != nil {
		return "", err
	}

	return app, nil
}

// validateAppName holds the one payload rule of focus_app and toggle_app: the
// application has to be named.
func validateAppName(name Name, app string) error {
	if strings.TrimSpace(app) == "" {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"%s argument cannot be empty: give an application name or bundle identifier",
			name,
		)
	}

	return nil
}

// MoveWindowToSpaceArgs is move_window_to_space's typed payload: the space the
// window goes to, and whether focus goes with it.
type MoveWindowToSpaceArgs struct {
	Space SpaceArg `json:"space"`
	// Follow switches to the destination space once the window is there, so
	// one hotkey does what "move_window_to_space N" then "space N" would.
	Follow bool `json:"follow"`
	// WholeApp moves every window of the window's application, which macOS
	// does at once with no space switch.
	WholeApp bool `json:"wholeApp,omitempty"`
}

// FocusWindowArgs is focus_window's typed payload.
type FocusWindowArgs struct {
	Backward bool `json:"backward"`
	// Direction is "", "up", "down", "left", or "right".
	Direction string `json:"direction"`
	// SameApp confines the cycle, or the directional move, to the windows of
	// the application that owns the focused window.
	SameApp bool `json:"sameApp"`
	// Number names one window to focus, by the window server's number. It
	// replaces the search rather than narrowing it. The other fields say
	// which way to move from the focused window, and this says which window
	// to land on. 0 names none, which is the cycling action.
	Number uint32 `json:"number"`
	// Recent goes back to the window that was in front before this one.
	Recent bool `json:"recent,omitempty"`
	// Floating switches between the windows a layout tiles and the rest, which
	// float.
	Floating bool `json:"floating,omitempty"`
	// Cycle makes Floating go on to the next floating window from a floating
	// one, instead of back to a tiled one.
	Cycle bool `json:"cycle,omitempty"`
}

// NewFocusWindowCommand builds focus_window's command directly from the CLI's
// already-typed flags. At most one direction flag may be set, which is a rule
// only the flags can break; the payload it builds then goes through
// validateFocusWindowArgs, the same check ExecuteCommand applies to a payload
// that arrived off the socket.
func NewFocusWindowCommand(
	backward, focusUp, focusDown, focusLeft, focusRight, sameApp bool, number uint32,
) (Command, error) {
	direction, err := focusDirectionOf(focusUp, focusDown, focusLeft, focusRight)
	if err != nil {
		return Command{}, err
	}

	args := FocusWindowArgs{
		Backward:  backward,
		Direction: direction,
		SameApp:   sameApp,
		Number:    number,
	}

	err = validateFocusWindowArgs(args)
	if err != nil {
		return Command{}, err
	}

	return Command{Name: NameFocusWindow, FocusWindow: args}, nil
}

// WithFocusWord applies focus_window's optional word to a command built from
// its flags: a direction, "next", "prev", "recent" or "floating". An empty word is
// none, so a hotkey that passes one still cycles. The word says which way to go,
// so it takes no flag that says the same.
func WithFocusWord(cmd Command, args []string) (Command, error) {
	if len(args) > 1 {
		return Command{}, derrors.New(
			derrors.CodeInvalidInput,
			"focus_window takes one word: left, right, up, down, next, prev, recent or floating",
		)
	}

	if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
		return cmd, validateFocusWindowArgs(cmd.FocusWindow)
	}

	focus := &cmd.FocusWindow
	if focus.Direction != "" || focus.Backward || focus.Number != 0 {
		return Command{}, derrors.Newf(
			derrors.CodeInvalidInput,
			"focus_window takes %q or a flag that says which window, not both",
			args[0],
		)
	}

	switch word := strings.TrimSpace(args[0]); word {
	case "next":
	case "prev", "previous":
		focus.Backward = true
	case "recent":
		focus.Recent = true
	case "floating":
		focus.Floating = true
	default:
		_, err := parseFocusDirection(word)
		if err != nil {
			return Command{}, derrors.Newf(
				derrors.CodeInvalidInput,
				"unknown focus_window word %q "+
					"(supported: left, right, up, down, next, prev, recent, floating)",
				word,
			)
		}

		focus.Direction = word
	}

	return cmd, validateFocusWindowArgs(*focus)
}

// MoveWindowArgs is move_window's typed payload: "left", "right", "up" or
// "down".
type MoveWindowArgs struct {
	Direction string `json:"direction"`
}

// NewMoveWindowCommand builds move_window's command from the one positional
// argument the action takes.
func NewMoveWindowCommand(args []string) (Command, error) {
	payload := MoveWindowArgs{}
	if len(args) == 1 {
		payload.Direction = strings.TrimSpace(args[0])
	}

	_, err := halfOf(payload)
	if err != nil {
		return Command{}, err
	}

	return Command{Name: NameMoveWindow, MoveWindow: payload}, nil
}

// halfOf is the preset for the half of the display on the side args names.
func halfOf(args MoveWindowArgs) (geometry.Preset, error) {
	halves := map[string]string{
		"left": "left-half", "right": "right-half", "up": "top-half", "down": "bottom-half",
	}

	name, ok := halves[args.Direction]
	if !ok {
		return geometry.Preset{}, derrors.New(
			derrors.CodeInvalidInput,
			"move_window requires one direction: left, right, up or down",
		)
	}

	return ParseResizePresetArg(name)
}

// NewSpaceCommand builds space's command from the one positional argument the
// action takes, rejecting an argument that names no space. The rule is
// ParseSpaceArg's, called rather than restated.
func NewSpaceCommand(args []string) (Command, error) {
	spaceArg, err := ParseSpaceArg(NameSpace, args)
	if err != nil {
		return Command{}, err
	}

	return Command{Name: NameSpace, Space: spaceArg}, nil
}

// NewMoveWindowToSpaceCommand builds move_window_to_space's command from the
// one positional argument the action takes and its --follow flag. It is
// NewSpaceCommand's counterpart: the same rule, reported against this action's
// name, landing on the field this action reads.
func NewMoveWindowToSpaceCommand(args []string, follow bool) (Command, error) {
	spaceArg, err := ParseSpaceArg(NameMoveWindowToSpace, args)
	if err != nil {
		return Command{}, err
	}

	return Command{
		Name:              NameMoveWindowToSpace,
		MoveWindowToSpace: MoveWindowToSpaceArgs{Space: spaceArg, Follow: follow},
	}, nil
}

// NewFocusDisplayCommand builds focus_display from its one positional
// argument.
func NewFocusDisplayCommand(args []string) (Command, error) {
	arg, err := ParseDisplayArgFor(NameFocusDisplay, args)
	if err != nil {
		return Command{}, err
	}

	return Command{Name: NameFocusDisplay, FocusDisplay: arg}, nil
}

// NewMoveWindowToDisplayCommand builds move_window_to_display's command from
// the one positional argument the action takes. The rule is ParseDisplayArg's,
// called rather than restated.
func NewMoveWindowToDisplayCommand(args []string) (Command, error) {
	displayArg, err := ParseDisplayArg(args)
	if err != nil {
		return Command{}, err
	}

	return Command{Name: NameMoveWindowToDisplay, MoveWindowToDisplay: displayArg}, nil
}

// NewResizeWindowCommand builds resize_window's command from the CLI's raw
// flags, rejecting arguments the geometry cannot be asked for.
//
// It validates by running ResizeRequestFromArgs and keeping only its
// rejection: the conversion from raw arguments to a geometry request is the
// rule, so a preset name, a size, a percentage or an anchor is checked here in
// exactly the words every other path checks it in. The command keeps the raw
// arguments rather than the request the conversion built, because those are
// what the socket carries and the request is not something that survives the
// trip.
func NewResizeWindowCommand(args ResizeWindowArgs) (Command, error) {
	if args.restores() {
		return Command{Name: NameResizeWindow, ResizeWindow: args}, validateRestore(args)
	}

	_, err := ResizeRequestFromArgs(args)
	if err != nil {
		return Command{}, err
	}

	return Command{Name: NameResizeWindow, ResizeWindow: args}, nil
}

// focusDirectionOf turns the four direction flags into the one direction
// they name, rejecting more than one set at once.
func focusDirectionOf(focusUp, focusDown, focusLeft, focusRight bool) (string, error) {
	direction := ""

	for _, candidate := range []struct {
		set  bool
		name string
	}{{focusUp, "up"}, {focusDown, "down"}, {focusLeft, "left"}, {focusRight, "right"}} {
		if !candidate.set {
			continue
		}

		if direction != "" {
			return "", derrors.New(
				derrors.CodeInvalidInput,
				"only one direction flag allowed (--up, --down, --left, --right)",
			)
		}

		direction = candidate.name
	}

	return direction, nil
}

// validateFocusWindowArgs holds focus_window's two payload rules: a direction
// has to be one, and it can never be combined with --backward.
//
// Both the constructor and ExecuteCommand call it, so the rules are enforced
// once wherever a payload comes from — the CLI's flags, or a socket the daemon
// decoded a command off with nothing having checked it.
func validateFocusWindowArgs(args FocusWindowArgs) error {
	if args.Cycle && !args.Floating {
		return derrors.New(
			derrors.CodeInvalidInput,
			"--cycle only goes with floating: focus_window floating --cycle",
		)
	}

	if args.Floating &&
		(args.Direction != "" || args.Backward || args.Recent || args.Number != 0) {
		return derrors.New(
			derrors.CodeInvalidInput,
			"floating cannot be combined with a direction, --backward, recent, or --number",
		)
	}

	if args.Number != 0 {
		// A named window is a destination, not a place to move from, so
		// nothing that says how to move means anything beside it.
		if args.Direction != "" || args.Backward || args.SameApp || args.Recent {
			return derrors.New(
				derrors.CodeInvalidInput,
				"--number names the window to focus, so it cannot be combined "+
					"with --backward, --same-app, or a direction flag",
			)
		}

		return nil
	}

	if args.Direction == "" {
		return nil
	}

	_, err := parseFocusDirection(args.Direction)
	if err != nil {
		return err
	}

	if args.Backward {
		return derrors.New(
			derrors.CodeInvalidInput,
			"--backward cannot be combined with a direction flag",
		)
	}

	return nil
}

// parseFocusDirection maps focus_window's direction argument onto the
// direction it names, and is the one place a name that is not one of them is
// rejected.
//
// It runs twice on the way to a directional focus — once here as the payload's
// check, once inside FocusWindow, which takes the name as a string because ""
// has to mean "cycle instead" and geometry.Direction has no room for that.
// Both calls are the same rule rather than two copies of it, which is what
// makes an unknown name read the same wherever it is caught.
func parseFocusDirection(name string) (geometry.Direction, error) {
	direction, ok := geometry.ParseDirection(name)
	if !ok {
		return 0, derrors.Newf(
			derrors.CodeInvalidInput,
			"unknown direction %q (use up, down, left, or right)",
			name,
		)
	}

	return direction, nil
}

// ResizeWindowArgs is resize_window's typed payload: the CLI's raw flags,
// each paired with a Set bit so a flag the user never gave can be told apart
// from one given as its zero value — the same distinction
// cobraCmd.Flags().Changed(...) makes at the CLI layer.
type ResizeWindowArgs struct {
	// Preset is a named tiling shortcut, or "" for none. It stays a raw name
	// rather than a geometry.Preset because this is the payload the socket
	// carries, and a value whose fields are unexported does not survive the
	// trip; ResizeRequestFromArgs is what turns it into one, and rejects a
	// name that is not a preset.
	Preset string `json:"preset"`

	Width    int  `json:"width"`
	WidthSet bool `json:"widthSet"`

	Height    int  `json:"height"`
	HeightSet bool `json:"heightSet"`

	WidthPercent    float64 `json:"widthPercent"`
	WidthPercentSet bool    `json:"widthPercentSet"`

	HeightPercent    float64 `json:"heightPercent"`
	HeightPercentSet bool    `json:"heightPercentSet"`

	X    int  `json:"x"`
	XSet bool `json:"xSet"`

	Y    int  `json:"y"`
	YSet bool `json:"ySet"`

	// Anchor is a two-letter anchor name (tl, cc, br, ...).
	Anchor    string `json:"anchor"`
	AnchorSet bool   `json:"anchorSet"`

	UseMargin bool `json:"useMargin"`
	NoMargin  bool `json:"noMargin"`

	// Cycle steps the preset through its cycle: left-half to left-two-thirds
	// to left-third and back, and the same on the right.
	Cycle bool `json:"cycle"`

	// DX, DY, DW and DH move the window and change its size by that many
	// points from where it is, with no preset, anchor or margin involved.
	DX    int  `json:"dx"`
	DXSet bool `json:"dxSet"`
	DY    int  `json:"dy"`
	DYSet bool `json:"dySet"`
	DW    int  `json:"dw"`
	DWSet bool `json:"dwSet"`
	DH    int  `json:"dh"`
	DHSet bool `json:"dhSet"`
}

// RestoreSize is the word resize_window takes in place of a preset to go back
// to the size a window had.
const RestoreSize = "restore"

// restores reports whether the size asked for is the one the window had.
func (args ResizeWindowArgs) restores() bool {
	return strings.TrimSpace(args.Preset) == RestoreSize
}

// validateRestore rejects a restore that also says what size to take.
func validateRestore(args ResizeWindowArgs) error {
	if args != (ResizeWindowArgs{Preset: args.Preset}) {
		return derrors.New(
			derrors.CodeInvalidInput,
			"resize_window restore takes no flag but --number",
		)
	}

	return nil
}

// nudges reports whether any relative flag was given.
func (args ResizeWindowArgs) nudges() bool {
	return args.DXSet || args.DYSet || args.DWSet || args.DHSet
}

// ResizeRequestFromArgs turns resize_window's arguments into the geometry
// request they describe, and is the only conversion between the two.
//
// It is also resize_window's validation: the range checks below are the rules,
// so the constructor runs it for its rejection and ExecuteCommand runs it
// again after a decode, rather than either restating what it enforces. That is
// deliberate — a second implementation of the rules is the defect
// docs/adr/0001-typed-versioned-daemon-wire.md exists to remove.
//
// The optional fields of the request it builds are pointers because their
// absence is a real input to the geometry: an anchor nobody gave is what lets
// a preset supply one, and a margin preference nobody expressed is what defers
// to the system setting. A zero --width or --width-percent keeps the window's
// current size rather than collapsing it, which is the convention the CLI has
// always followed.
func ResizeRequestFromArgs(args ResizeWindowArgs) (geometry.Request, error) {
	// The preset is checked first, as the positional argument it is, so a
	// command carrying both a mistyped preset and a bad flag is rejected for
	// the preset on this path too. That is what makes the daemon path agree
	// with the CLI's, where the preset is rejected in the Args layer before a
	// flag is ever read.
	//
	// ParseResizePresetArg is that layer's rule as well as this one's, called
	// rather than restated, so the empty argument means the same thing here as
	// it does there.
	preset, err := ParseResizePresetArg(args.Preset)
	if err != nil {
		return geometry.Request{}, err
	}

	if args.WidthSet && args.Width < 0 {
		return geometry.Request{}, derrors.Newf(
			derrors.CodeInvalidInput,
			"invalid width: %d",
			args.Width,
		)
	}

	if args.HeightSet && args.Height < 0 {
		return geometry.Request{}, derrors.Newf(
			derrors.CodeInvalidInput,
			"invalid height: %d",
			args.Height,
		)
	}

	if args.WidthPercentSet && (args.WidthPercent < 0 || args.WidthPercent > percentageWhole) {
		return geometry.Request{}, derrors.Newf(
			derrors.CodeInvalidInput,
			"invalid width-percent: %v (0-100)",
			args.WidthPercent,
		)
	}

	if args.HeightPercentSet && (args.HeightPercent < 0 || args.HeightPercent > percentageWhole) {
		return geometry.Request{}, derrors.Newf(
			derrors.CodeInvalidInput,
			"invalid height-percent: %v (0-100)",
			args.HeightPercent,
		)
	}

	if args.Cycle {
		err = validateCycle(args, preset)
		if err != nil {
			return geometry.Request{}, err
		}
	}

	if args.nudges() {
		if args.Preset != "" || args.Cycle || args.AnchorSet || args.UseMargin || args.NoMargin ||
			args.WidthSet || args.HeightSet || args.WidthPercentSet || args.HeightPercentSet ||
			args.XSet || args.YSet {
			return geometry.Request{}, derrors.New(
				derrors.CodeInvalidInput,
				"--dx, --dy, --dw and --dh cannot be combined with a preset or any other flag",
			)
		}

		return geometry.Request{Nudge: &geometry.Nudge{
			DX: float64(args.DX),
			DY: float64(args.DY),
			DW: float64(args.DW),
			DH: float64(args.DH),
		}}, nil
	}

	req := geometry.Request{Preset: preset, Cycle: args.Cycle}

	width, widthPercent := 0.0, 0.0
	if args.WidthSet {
		width = float64(args.Width)
	}

	if args.WidthPercentSet {
		widthPercent = args.WidthPercent
	}

	req.Width = dimensionOf(width, widthPercent)

	height, heightPercent := 0.0, 0.0
	if args.HeightSet {
		height = float64(args.Height)
	}

	if args.HeightPercentSet {
		heightPercent = args.HeightPercent
	}

	req.Height = dimensionOf(height, heightPercent)

	if args.XSet {
		x := float64(args.X)
		req.X = &x
	}

	if args.YSet {
		y := float64(args.Y)
		req.Y = &y
	}

	if args.AnchorSet {
		anchor, ok := geometry.ParseAnchor(args.Anchor)
		if !ok {
			return geometry.Request{}, derrors.Newf(
				derrors.CodeInvalidInput,
				"invalid anchor: %q (use tl, tc, tr, cl, cc, cr, bl, bc, br)",
				args.Anchor,
			)
		}

		req.Anchor = &anchor
	}

	useMargins, err := marginPreferenceOf(args.UseMargin, args.NoMargin)
	if err != nil {
		return geometry.Request{}, err
	}

	req.UseMargins = useMargins

	return req, nil
}

// validateCycle holds --cycle's two rules: it needs a preset that has a cycle,
// and the cycle decides the size and the place, so no flag may set either.
// Margins are the one thing left to ask for, since every step honors them.
func validateCycle(args ResizeWindowArgs, preset geometry.Preset) error {
	if !preset.Cycles() {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"--cycle needs a preset that cycles (%s)",
			strings.Join(geometry.CyclingPresetNames(), ", "),
		)
	}

	if args.WidthSet || args.HeightSet || args.WidthPercentSet || args.HeightPercentSet ||
		args.XSet || args.YSet || args.AnchorSet {
		return derrors.New(
			derrors.CodeInvalidInput,
			"--cycle cannot be combined with a size, position or anchor flag",
		)
	}

	return nil
}

// marginPreferenceOf turns resize_window's two margin flags into the margin
// preference they express: forced on, forced off, or — for the pair nobody
// gave — none at all, the nil that defers to the system tiled-window-margins
// setting.
//
// Asking for both at once expresses no preference either, but it is a
// contradiction rather than a silence, so it is refused (mimi#138). The
// conversion used to apply one flag and then the other, which made the
// assignment written second in the code the answer regardless of what was
// asked for.
func marginPreferenceOf(useMargin, noMargin bool) (*bool, error) {
	if useMargin && noMargin {
		return nil, derrors.New(
			derrors.CodeInvalidInput,
			"--margin cannot be combined with --no-margin",
		)
	}

	if !useMargin && !noMargin {
		return nil, nil //nolint:nilnil // intentional: signals "no preference"
	}

	useMargins := useMargin

	return &useMargins, nil
}

// ExecuteCommand runs cmd against the desktop mimi is running on.
func ExecuteCommand(cmd Command) error {
	return defaultExecutor.ExecuteCommand(cmd)
}

// FocusFloating runs focus_window floating against the desktop mimi is running
// on. ExecuteCommand cannot, since only the daemon knows which windows float.
func FocusFloating(args FocusWindowArgs, floating, tiled []uint32) error {
	return defaultExecutor.FocusFloating(args, floating, tiled)
}

// ExecuteCommand runs a fully-typed command.
//
// Every branch checks the payload it is handed before driving the desktop with
// it. On the direct path that check has already passed at the constructor and
// costs nothing; on the daemon path the command was decoded off a socket, so
// this is the first thing that has looked at it. The checks are the rules
// themselves — validateFocusWindowArgs, validateSpaceArg and the conversion
// ResizeRequestFromArgs — rather than second copies of them, so both paths
// reject the same payload in the same words.
func (e *Executor) ExecuteCommand(cmd Command) error {
	switch cmd.Name {
	case NameFocusWindow:
		err := validateFocusWindowArgs(cmd.FocusWindow)
		if err != nil {
			return err
		}

		if cmd.FocusWindow.Number != 0 {
			return e.focusWindowNumberAnywhere(cmd.FocusWindow.Number)
		}

		if cmd.FocusWindow.Floating {
			return derrors.New(
				derrors.CodeActionFailed,
				"focus_window floating needs the daemon running with tiling on",
			)
		}

		return e.FocusWindow(cmd.FocusWindow)
	case NameSpace:
		index, err := e.resolveSpaceArg(NameSpace, cmd.Space)
		if err != nil {
			return err
		}

		return e.FocusSpace(index)
	case NameMoveWindowToSpace:
		index, err := e.resolveSpaceArg(NameMoveWindowToSpace, cmd.MoveWindowToSpace.Space)
		if err != nil {
			return err
		}

		if cmd.MoveWindowToSpace.WholeApp {
			win, err := e.windowFor(cmd.Window)
			if err != nil {
				return err
			}

			return e.MoveApplicationToSpace(
				win.PID,
				win.Number,
				index,
				cmd.MoveWindowToSpace.Follow,
			)
		}

		if cmd.Window.Number != 0 {
			win, err := e.windowFor(cmd.Window)
			if err != nil {
				return err
			}

			return e.MoveWindowNumberToSpace(
				win.PID,
				win.Number,
				index,
				cmd.MoveWindowToSpace.Follow,
			)
		}

		return e.MoveWindowToSpace(index, cmd.MoveWindowToSpace.Follow)
	case NameMoveWindowToDisplay:
		if cmd.Window.Number != 0 {
			return e.MoveWindowNumberToDisplay(cmd.Window.Number, cmd.MoveWindowToDisplay, false)
		}

		return e.MoveWindowToDisplay(cmd.MoveWindowToDisplay)
	case NameFocusDisplay:
		return e.FocusDisplay(cmd.FocusDisplay)
	case NameFocusApp:
		err := validateAppName(NameFocusApp, cmd.FocusApp.App)
		if err != nil {
			return err
		}

		return e.FocusApp(cmd.FocusApp.App)
	case NameToggleApp:
		err := validateAppName(NameToggleApp, cmd.ToggleApp.App)
		if err != nil {
			return err
		}

		return e.ToggleApp(cmd.ToggleApp.App)
	case NameResizeWindow:
		if cmd.ResizeWindow.restores() {
			err := validateRestore(cmd.ResizeWindow)
			if err != nil {
				return err
			}

			return e.RestoreWindow(cmd.Window)
		}

		req, err := ResizeRequestFromArgs(cmd.ResizeWindow)
		if err != nil {
			return err
		}

		return e.ResizeWindow(req, cmd.Window)
	case NameMoveWindow:
		half, err := halfOf(cmd.MoveWindow)
		if err != nil {
			return err
		}

		return e.ResizeWindow(geometry.Request{Preset: half}, cmd.Window)
	case NameMaximizeWindow:
		return e.MaximizeWindow(cmd.Window)
	case NameFloatWindow:
		return derrors.New(
			derrors.CodeActionFailed,
			"nothing tiles this window, so it already floats",
		)
	case NameCloseWindow:
		return e.CloseWindow(cmd.Window)
	case NameMinimizeWindow:
		return e.MinimizeWindow(cmd.Window)
	case NameFullscreenWindow:
		return e.ToggleFullscreenWindow(cmd.Window)
	case NameUnminimizeWindow:
		return e.UnminimizeWindow(cmd.Window)
	case NameApplyFrames:
		err := validateApplyFramesArgs(cmd.ApplyFrames)
		if err != nil {
			return err
		}

		return e.ApplyFrames(cmd.ApplyFrames)
	case NameQuery:
		return derrors.New(
			derrors.CodeNotSupported,
			"a query answers with data, which an action does not return",
		)
	case NameStatus:
		return derrors.New(
			derrors.CodeNotSupported,
			"status is answered by the daemon, and no daemon is listening",
		)
	case NameEvents:
		return derrors.New(
			derrors.CodeNotSupported,
			"events are streamed by the daemon, and no daemon is listening",
		)
	case NameTiling:
		err := validateTilingArgs(cmd.Tiling)
		if err != nil {
			return err
		}

		// The tiling engine, and the layout state it holds, live in the
		// daemon; the CLI runs a fresh engine of its own when no daemon
		// answers. A daemon that routed the command here has no engine
		// registered for it, which is a wiring fault, not a user error.
		return derrors.New(
			derrors.CodeNotSupported,
			"tiling commands run in the daemon's tiling engine, which is not registered",
		)
	default:
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"unknown action %q (supported: focus_window, focus_app, toggle_app, space, move_window_to_space, move_window_to_display, focus_display, resize_window, move_window, maximize_window, float_window, close_window, minimize_window, unminimize_window, fullscreen_window, apply_frames, tiling, status, events)",
			cmd.Name,
		)
	}
}
