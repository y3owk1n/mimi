package action

import (
	"strings"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// The kinds of tiling command a user sends: a plain relayout, a named command
// the layout program gives meaning to, a read of the state the engine holds, a
// read of who places each window,
// a clearing of it, a pause and its end, a command for the stack the window
// in front is in, and a switch to another layout.
const (
	TilingRelayout = "relayout"
	TilingCommand  = "command"
	TilingState    = "state"
	TilingWindows  = "windows"
	TilingReset    = "reset"
	TilingPause    = "pause"
	TilingResume   = "resume"
	TilingToggle   = "toggle"
	TilingTab      = "tab"
	TilingLayout   = "layout"
)

// What a TilingLayout command takes for its Name besides a layout's. With no
// name, it only reads.
const (
	LayoutNext    = "next"
	LayoutPrev    = "prev"
	LayoutDefault = "default"
)

// What a TilingTab command does, as its Name.
const (
	TabNext        = "next"
	TabPrev        = "prev"
	TabOut         = "out"
	TabCloseOthers = "close-others"
)

// TilingArgs is the tiling action's typed payload: what kind of command it
// is, and for a named one, its name and arguments. The action itself lives
// in the daemon, which holds the layout's state; internal/action only
// carries it over the wire and checks it.
type TilingArgs struct {
	Kind string   `json:"kind"`
	Name string   `json:"name"`
	Args []string `json:"args"`
	// All widens a reset from the space in front on each display to every
	// space the engine remembers. It means nothing to the other kinds.
	All bool `json:"all"`
}

// NewTilingCommand builds the tiling action's command, rejecting a payload
// the daemon would refuse: a kind that is neither relayout nor command, or a
// command with no name.
func NewTilingCommand(kind, name string, args []string) (Command, error) {
	return newTilingCommand(TilingArgs{Kind: kind, Name: strings.TrimSpace(name), Args: args})
}

// NewTilingResetCommand builds the tiling action's command for a reset, which
// is the one kind with a flag of its own.
func NewTilingResetCommand(all bool) (Command, error) {
	return newTilingCommand(TilingArgs{Kind: TilingReset, All: all})
}

func newTilingCommand(payload TilingArgs) (Command, error) {
	err := validateTilingArgs(payload)
	if err != nil {
		return Command{}, err
	}

	return Command{Name: NameTiling, Tiling: payload}, nil
}

// validateTilingArgs is the one rule a tiling payload is held to, on both
// paths.
func validateTilingArgs(args TilingArgs) error {
	switch args.Kind {
	case TilingRelayout,
		TilingState,
		TilingWindows,
		TilingReset,
		TilingPause,
		TilingResume,
		TilingToggle:
		if args.Name != "" || len(args.Args) > 0 {
			return derrors.Newf(
				derrors.CodeInvalidInput,
				"a %s takes no command name or arguments",
				args.Kind,
			)
		}

		if args.All && args.Kind != TilingReset {
			return derrors.Newf(derrors.CodeInvalidInput, "a %s is never for all spaces", args.Kind)
		}
	case TilingCommand:
		if args.Name == "" {
			return derrors.New(derrors.CodeInvalidInput, "tiling command name is required")
		}

		if args.All {
			return derrors.New(derrors.CodeInvalidInput, "a command is never for all spaces")
		}
	case TilingTab:
		switch args.Name {
		case TabNext, TabPrev, TabOut, TabCloseOthers:
		default:
			return derrors.Newf(
				derrors.CodeInvalidInput,
				"unknown tab command %q (supported: next, prev, out, close-others)",
				args.Name,
			)
		}

		if len(args.Args) > 0 || args.All {
			return derrors.New(
				derrors.CodeInvalidInput,
				"a tab command takes nothing after its name",
			)
		}
	case TilingLayout:
		if len(args.Args) > 0 || args.All {
			return derrors.New(
				derrors.CodeInvalidInput,
				"a switch to another layout takes nothing after its name",
			)
		}
	default:
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"unknown tiling command kind %q (supported: relayout, command, state, windows, reset, pause, resume, toggle, tab, layout)",
			args.Kind,
		)
	}

	return nil
}
