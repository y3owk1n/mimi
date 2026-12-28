package daemon

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// routedActions are the actions a layout may answer. The rest of the actions
// never reach it.
//
//nolint:gochecknoglobals // a fixed list
var routedActions = []action.Name{
	action.NameFocusWindow,
	action.NameMoveWindow,
	action.NameMaximizeWindow,
	action.NameFloatWindow,
}

// layoutCommandOf is the layout command that means the same as cmd, or "" when
// there is none. focus_window means one only when it names a direction and no
// particular window.
func layoutCommandOf(cmd action.Command) (string, []string) {
	switch cmd.Name { //nolint:exhaustive // the rest mean nothing to a layout
	case action.NameFocusWindow:
		if cmd.FocusWindow.Direction != "" && !cmd.FocusWindow.SameApp {
			return "focus", []string{cmd.FocusWindow.Direction}
		}
	case action.NameMoveWindow:
		return "move", []string{cmd.MoveWindow.Direction}
	case action.NameMaximizeWindow:
		return "togglemax", nil
	case action.NameFloatWindow:
		return "togglefloat", nil
	}

	return "", nil
}

// routed runs an action through the layout that has the window in front, and
// as a plain action when no layout has it. It runs off the action worker,
// because the engine queues its own work there. While a layout runs,
// focus_window floating goes to focusFloating with the windows that float, the
// ones a rule keeps out among them, and the windows it tiles.
func routed(
	ctx context.Context,
	ask func(ctx context.Context, name string, args []string) (tiling.Answer, error),
	placement func(ctx context.Context) (tiling.Placement, error),
	focusFloating func(args action.FocusWindowArgs, floating, tiled []uint32) error,
	run func(cmd action.Command) error,
) func(cmd action.Command) (json.RawMessage, error) {
	return func(cmd action.Command) (json.RawMessage, error) {
		if cmd.Name == action.NameFocusWindow && cmd.FocusWindow.Floating {
			placed, err := placement(ctx)
			if err != nil {
				return nil, err
			}

			if placed.Mode == tiling.ModeOn {
				floating := slices.Concat(placed.Floating, placed.KeptOut)

				return nil, focusFloating(cmd.FocusWindow, floating, placed.Tiled)
			}
		}

		name, args := layoutCommandOf(cmd)
		if name == "" {
			return nil, run(cmd)
		}

		answer, err := ask(ctx, name, args)

		switch {
		case err != nil || answer == tiling.Answered:
			return nil, err
		case answer == tiling.NotListed && cmd.Name != action.NameFocusWindow:
			return nil, derrors.Newf(
				derrors.CodeNotSupported,
				"the layout has this window and does not list a %q command, so %s cannot change it",
				name,
				cmd.Name,
			)
		default:
			return nil, run(cmd)
		}
	}
}
