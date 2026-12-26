package cmd

import (
	"encoding/json"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/ipc"
)

// newQueryCmd builds the command tree that reports desktop state.
//
// A running daemon answers a query, because it is already connected to the
// window server and connecting is most of what a query costs in a new process.
func newQueryCmd(state *cliState) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "query",
		Short: "Report desktop state as JSON",
		Long: `Report what the desktop looks like right now, as one line of JSON on stdout.

Queries only read. They never move focus, a window, or a space. A running
daemon answers them, which is faster. Without a daemon, this process reads the
desktop itself.

Available subcommands:
  space     the active Mission Control space and how many there are
  spaces    every Mission Control space, with its display and windows
  window    the frontmost window, in the same JSON shape as a windows entry
  windows   every focusable window on the active space, with its frame
  minimized every window in the Dock, with its owner and title
  displays  every connected display, with its frames
  margins   the system tiled-window margins setting resize_window honors

Examples:
  mimi query space
  mimi query spaces | jq '.spaces[] | select(.visible) | .index'
  mimi query window
  mimi query windows | jq '.windows[].number'
  mimi query displays | jq '.[0].visible'
  mimi query space | jq .index`,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			// As for "mimi action": nothing ran, the user is missing a
			// subcommand, and usage is the only place the subcommands are
			// named.
			cobraCmd.SilenceUsage = false

			return derrors.New(
				derrors.CodeInvalidInput,
				"query subcommand required (e.g., mimi query space, mimi query windows)",
			)
		},
	}

	cmd.AddCommand(buildQuerySpaceCommand(state))
	cmd.AddCommand(buildQuerySpacesCommand(state))
	cmd.AddCommand(buildQueryWindowCommand(state))
	cmd.AddCommand(buildQueryWindowsCommand(state))
	cmd.AddCommand(buildQueryMinimizedCommand(state))
	cmd.AddCommand(buildQueryDisplaysCommand(state))
	cmd.AddCommand(buildQueryMarginsCommand(state))

	return cmd
}

func buildQueryMarginsCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "margins",
		Short: "Report the system tiled-window margins setting",
		Long: `Report the macOS tiled-window margins setting as JSON:

  {"enabled":true,"size":8}

This is the setting "mimi action resize_window" honors, and what a tiling
layout defaults its gap to. "size" is in points. Accessibility permission is
not needed.`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			return runQuery(state, cobraCmd, action.QueryKindMargins, action.QueryMargins)
		},
	}
}

func buildQueryWindowsCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "windows",
		Short: "List every focusable window on the active space with its frame",
		Long: `List the focusable windows on the active space as JSON:

  {"focused":0,"windows":[{"number":4242,"pid":501,"app":"Safari",
   "bundleId":"com.apple.Safari","title":"Start Page",
   "frame":{"x":0,"y":25,"width":1440,"height":875},"order":0,
   "space":2,"display":1}]}

The windows are the ones "mimi action focus_window" cycles, in that order,
and "focused" is the index of the focused one among them, or -1 when none
holds focus. "number" is what "mimi action apply_frames" takes to name a
window. Frames are in window coordinates, the same as "mimi query window"
reports. "space" is the space the window is on, as "mimi action space"
counts them, or 0 for a window on every space. "display" is the display
holding the window's center, as "mimi action move_window_to_display" counts
them. A window whose frame cannot be read is left out. Accessibility
permission is required.`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			return runQuery(state, cobraCmd, action.QueryKindWindows, action.QueryWindows)
		},
	}
}

func buildQueryMinimizedCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "minimized",
		Short: "List every window in the Dock",
		Long: `List the minimized windows of every application as JSON:

  {"windows":[{"number":4242,"pid":501,"app":"Safari",
   "bundleId":"com.apple.Safari","title":"Start Page"}]}

These are the windows "mimi query windows" leaves out. "number" is what
"mimi action unminimize_window --number" takes. The list covers every space,
since a minimized window belongs to none. Accessibility permission is
required.`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			return runQuery(state, cobraCmd, action.QueryKindMinimized, action.QueryMinimized)
		},
	}
}

func buildQueryDisplaysCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "displays",
		Short: "List every connected display with its frames",
		Long: `List the connected displays as JSON:

  [{"index":1,"id":1,"frame":{"x":0,"y":0,"width":1440,"height":900},
    "visible":{"x":0,"y":25,"width":1440,"height":875}}]

"index" is the 1-based number "mimi action move_window_to_display" takes,
counting left to right and then top to bottom. "frame" is the whole display
and "visible" is the part a window may occupy, less the menu bar and the
Dock, both in window coordinates so a frame computed from them can be handed
to "mimi action apply_frames" as it is. Accessibility permission is not
needed.`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			return runQuery(state, cobraCmd, action.QueryKindDisplays, action.QueryDisplays)
		},
	}
}

func buildQuerySpaceCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "space",
		Short: "Report the active Mission Control space and the space count",
		Long: `Report the active Mission Control space as JSON:

  {"index":2,"count":5}

"index" is the 1-based index of the space in front on the display with
keyboard focus, in the same ordering "mimi action space" takes, and "count"
is how many spaces there are across every connected display. Accessibility
permission is not needed.`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			return runQuery(state, cobraCmd, action.QueryKindSpace, action.QuerySpace)
		},
	}
}

func buildQuerySpacesCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "spaces",
		Short: "List every Mission Control space with its display and windows",
		Long: `List the Mission Control spaces as JSON:

  {"focused":1,"spaces":[{"index":1,"id":1,"display":1,"visible":true,
   "fullScreen":false,"windows":[4242]},{"index":2,"id":5,"display":1,
   "visible":false,"fullScreen":false,"windows":[]}]}

"index" is the 1-based number "mimi action space" takes, counting display
by display. "id" is the window server's identifier for the space, which
stays the same when spaces are reordered. "display" is the display the space
belongs to, as "mimi action move_window_to_display" counts them. "visible"
marks the space in front on its display, and "focused" is the index into
"spaces" of the one in front on the display with keyboard focus, or -1.
"windows" is every real, unminimized window on the space by number, front
to back. Accessibility permission is not needed.`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			return runQuery(state, cobraCmd, action.QueryKindSpaces, action.QuerySpaces)
		},
	}
}

func buildQueryWindowCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "window",
		Short: "Report the frontmost window with its owner, frame, space, and display",
		Long: `Report the frontmost window as JSON:

  {"number":4242,"pid":501,"app":"Safari","bundleId":"com.apple.Safari",
   "title":"Start Page","frame":{"x":100,"y":50,"width":1024,"height":768},
   "order":0,"space":2,"display":1}

The fields are the ones each window in "mimi query windows" has, and "order"
is always 0. "number" is what "mimi action focus_window --number" and
"mimi action apply_frames" take. "pid" is the process ID of the application
that owns the window. The frame is in window coordinates: the origin is the
top-left corner of the primary display and y grows downward, which is what
"mimi action resize_window" takes for --x and --y. Accessibility permission
is required.`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			return runQuery(state, cobraCmd, action.QueryKindWindow, action.QueryWindow)
		},
	}
}

// runQuery prints the daemon's answer to a query. When the daemon gives none,
// it drops the daemon's error and reads the desktop in this process, which may
// still be able to answer. With -v it does not ask the daemon, which would
// write the debug logs to its own log.
func runQuery[T any](
	state *cliState,
	cobraCmd *cobra.Command,
	kind action.QueryKind,
	query func() (T, error),
) error {
	if !state.verbose {
		data, err := ipc.Query(ipc.ResolveSocketPath(state.configPath), kind)
		if err == nil {
			return answerQuery(cobraCmd, func() (json.RawMessage, error) { return data, nil })
		}
	}

	return answerQuery(cobraCmd, query)
}

// answerQuery runs one query and prints its answer as a single line of JSON
// on the command's stdout. A query that fails prints nothing there: the error
// goes out the way every other command's does, so a script reading stdout
// never has to tell an answer from a complaint.
func answerQuery[T any](cobraCmd *cobra.Command, query func() (T, error)) error {
	answer, err := query()
	if err != nil {
		return err
	}

	err = json.NewEncoder(cobraCmd.OutOrStdout()).Encode(answer)
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeSerializationFailed, "encoding query result")
	}

	return nil
}
