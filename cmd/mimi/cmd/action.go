package cmd

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/geometry"
)

// newActionCmd builds the command tree that performs immediate window and
// space utility actions.
func newActionCmd(state *cliState) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "action",
		Short: "Focus, move and resize windows, and switch spaces",
		Long: `Focus, move and resize windows, and switch spaces and displays, once and now.
A hotkey tool such as skhd runs these.

Examples:
  mimi action focus_window
  mimi action focus_window left
  mimi action focus_window --same-app
  mimi action move_window left
  mimi action maximize_window
  mimi action focus_app Safari
  mimi action toggle_app Ghostty
  mimi action space 1
  mimi action space next
  mimi action space prev
  mimi action move_window_to_space 2
  mimi action move_window_to_space next
  mimi action move_window_to_space prev
  mimi action move_window_to_space next --follow
  mimi action move_window_to_display next
  mimi action resize_window left-half
  mimi action resize_window left-half --cycle
  mimi action resize_window --width 800 --height 600 --anchor cc
  mimi action resize_window --width-percent 50 --height-percent 100 --anchor tl
  mimi action apply_frames < frames.json`,
	}

	answerGroup(
		cmd,
		"action subcommand required (e.g., mimi action focus_window, mimi action space 1)",
	)

	cmd.AddCommand(buildFocusWindowCommand(state))
	cmd.AddCommand(buildFocusAppCommand(state))
	cmd.AddCommand(buildToggleAppCommand(state))
	cmd.AddCommand(buildSpaceCommand(state))
	cmd.AddCommand(buildMoveWindowToSpaceCommand(state))
	cmd.AddCommand(buildMoveWindowToDisplayCommand(state))
	cmd.AddCommand(buildFocusDisplayCommand(state))
	cmd.AddCommand(buildResizeWindowCommand(state))
	cmd.AddCommand(buildMoveWindowCommand(state))
	cmd.AddCommand(buildPlaceCommand(state, action.NameMaximizeWindow,
		"Fill the display with the window in front, or put it back",
		`Fill the display with the window in front. Run again, it puts the window back.

When a tiling layout has the window, mimi sends the layout its "togglemax"
command instead. Without the daemon, nothing remembers the size the window had,
so this only fills the display. "mimi action resize_window fill" always fills.

Examples:
  mimi action maximize_window`))
	cmd.AddCommand(buildPlaceCommand(state, action.NameFloatWindow,
		"Take the window in front out of the tiling layout, or put it back",
		`Take the window in front out of the tiling layout and leave it where it is.
Run again, it goes back into the layout. mimi sends the layout its
"togglefloat" command.

It is an error when no layout has the window, since it already floats, and when
the layout does not list "togglefloat".

Examples:
  mimi action float_window`))
	cmd.AddCommand(buildWindowCommand(state, action.NameCloseWindow,
		"Close the frontmost window, as Command-W does",
		`Press the close button of the frontmost window, or of the window named
with --number. The application decides what follows, as it does for
Command-W. It may ask to save, or keep the window open.

Examples:
  mimi action close_window
  mimi action close_window --number 4242`))
	cmd.AddCommand(buildWindowCommand(state, action.NameMinimizeWindow,
		"Minimize the frontmost window to the Dock",
		`Minimize the frontmost window, or the window named with --number, to the
Dock. A minimized window leaves the active space's window list, so
"mimi action focus_window" and the tiling layouts no longer see it.

Examples:
  mimi action minimize_window
  mimi action minimize_window --number 4242`))
	cmd.AddCommand(buildWindowCommand(state, action.NameUnminimizeWindow,
		"Restore a minimized window from the Dock",
		`Restore the window named with --number from the Dock and bring it to the
front. A minimized window is on no space's window list, so the number is
required. "mimi query minimized" lists the candidates.

Examples:
  mimi action unminimize_window --number 4242
  mimi action unminimize_window --number $(mimi query minimized | jq '.windows[0].number')`))
	cmd.AddCommand(buildWindowCommand(state, action.NameFullscreenWindow,
		"Toggle native full screen on the frontmost window",
		`Put the frontmost window, or the window named with --number, into native
full screen, or take it out when it is there already. macOS animates the
change and gives the window a space of its own, which tiling leaves alone.

Examples:
  mimi action fullscreen_window
  mimi action fullscreen_window --number 4242`))
	cmd.AddCommand(buildApplyFramesCommand(state))

	listUnder(cmd, "Focus", "focus_window", "focus_app", "toggle_app", "focus_display")
	listUnder(cmd, "Place a window",
		"move_window", "resize_window", "maximize_window", "float_window", "apply_frames")
	listUnder(cmd, "Close, minimize and full screen",
		"close_window", "minimize_window", "unminimize_window", "fullscreen_window")
	listUnder(cmd, "Spaces and displays",
		"space", "move_window_to_space", "move_window_to_display")

	return cmd
}

// sides are the words that name a side of the display.
func sides() []string {
	return []string{"left", "right", "up", "down"}
}

// steps is what the actions that go to a space or a display take besides a
// number, for completion.
func steps(more ...string) []string {
	return append([]string{"next", "prev"}, more...)
}

func buildFocusWindowCommand(state *cliState) *cobra.Command {
	var (
		backward   bool
		focusUp    bool
		focusDown  bool
		focusLeft  bool
		focusRight bool
		sameApp    bool
		cycle      bool
		number     uint32
	)

	cmd := &cobra.Command{
		Use:   "focus_window [left|right|up|down|next|prev|recent|floating]",
		Short: "Focus the next window, or the nearest one on a side",
		Long: `Cycle keyboard focus through all focusable windows on the current space,
or move focus to the nearest window on one side.

With no word, or with next, it cycles forward, wrapping at the end. prev
cycles backward. left, right, up and down move focus to the nearest window
that way based on screen position. recent goes back to the window that was in
front before this one, so running it again returns.

floating switches between the windows a tiling layout places and the ones that
float. It goes to the floating window that was in front last, and from a
floating window back to the last tiled one. With --cycle it goes on to the next
floating window instead of back. A window that a rule keeps out of the layout
counts as floating. floating needs the daemon running with tiling on.

Only windows that are focusable (not minimized, not hidden) and on the
current space are included. With --same-app, only the windows of the
application that owns the focused window take part, whether cycling or
moving in a direction.

With --number, focus goes straight to that window instead, named by the
window server's number as mimi query windows reports it. This is the one way
to focus a window without saying where it is on screen. A layout's before and
after command lines need that, and so does a hotkey bound to a window you
noted earlier. For a window on another space, mimi switches to that space
first, as "mimi action space" does, then focuses the window there.

When a tiling layout has the focused window and lists a "focus" command, mimi
sends it left, right, up and down, and the layout picks the window.

Examples:
  mimi action focus_window left
  mimi action focus_window next
  mimi action focus_window recent
  mimi action focus_window floating
  mimi action focus_window floating --cycle
  mimi action focus_window --same-app
  mimi action focus_window --number 4242`,
		ValidArgs: append(sides(), steps("recent", "floating")...),
		RunE: func(cobraCmd *cobra.Command, args []string) error {
			focusCmd, err := action.NewFocusWindowCommand(
				backward,
				focusUp,
				focusDown,
				focusLeft,
				focusRight,
				sameApp,
				number,
			)
			if err != nil {
				return err
			}

			focusCmd.FocusWindow.Cycle = cycle

			focusCmd, err = action.WithFocusWord(focusCmd, args)
			if err != nil {
				return err
			}

			return state.runAction(cobraCmd, focusCmd)
		},
	}

	cmd.Flags().
		BoolVar(&backward, "backward", false, "Cycle to the previous window instead of the next one")
	cmd.Flags().
		BoolVar(&focusUp, "up", false, "Move focus to the nearest window above")
	cmd.Flags().
		BoolVar(&focusDown, "down", false, "Move focus to the nearest window below")
	cmd.Flags().
		BoolVar(&focusLeft, "left", false, "Move focus to the nearest window on the left")
	cmd.Flags().
		BoolVar(&focusRight, "right", false, "Move focus to the nearest window on the right")
	cmd.Flags().
		BoolVar(&sameApp, "same-app", false, "Stay within the focused window's application")
	cmd.Flags().
		Uint32Var(&number, "number", 0, "Focus the window with this window-server number")

	cmd.Flags().
		BoolVar(&cycle, "cycle", false, "With floating, go on to the next floating window instead of back")

	// The words replaced these. They still work, for the hotkeys that use them.
	for _, old := range append(sides(), "backward") {
		_ = cmd.Flags().MarkHidden(old)
	}

	return cmd
}

func buildMoveWindowCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "move_window <left|right|up|down>",
		Short: "Move the window in front to one side",
		Long: `Move the window in front to one side.

When a tiling layout has the window, mimi sends the layout its "move" command
with the direction, and the layout decides where the window goes. Any other
window fills that half of the display, as "mimi action resize_window left-half"
does.

One hotkey then moves a window whether or not it is tiled.

Examples:
  mimi action move_window left
  mimi action move_window up`,
		ValidArgs: sides(),
		RunE: func(cobraCmd *cobra.Command, args []string) error {
			moveCmd, err := action.NewMoveWindowCommand(args)
			if err != nil {
				return err
			}

			return state.runAction(cobraCmd, moveCmd)
		},
	}
}

// buildPlaceCommand builds one of the actions that act on the window in front
// and take nothing else.
func buildPlaceCommand(state *cliState, name action.Name, short, long string) *cobra.Command {
	return &cobra.Command{
		Use:   string(name),
		Short: short,
		Long:  long,
		Args:  cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			return state.runAction(cobraCmd, action.NewWindowCommand(name, 0))
		},
	}
}

func buildFocusAppCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "focus_app <name|bundle-id>",
		Short: "Bring an application's window to the front, switching space first",
		Long: `Bring an application's window to the front, switching to the space it is on
first with the same instant gesture "mimi action space" uses, so macOS has
nothing left to animate. The application is named by its name (case does not
matter) or its bundle identifier.

When the application is not in front, its most recently used window is
chosen. When it is already in front, running the command again moves on to
its next window: windows are visited by space, left to right, and by age
within a space, wrapping at the end, so repeated presses reach every window
the application has. Minimized windows are skipped. An application with no
window is reopened, as if its Dock icon were clicked, so it opens a fresh
window and comes to the front.

The application has to be running; pair with open for the other case:
  mimi action focus_app Safari || open -a Safari

Examples:
  mimi action focus_app Safari
  mimi action focus_app com.apple.Safari`,
		Args: validateAppArg(action.NameFocusApp),
		RunE: func(cobraCmd *cobra.Command, args []string) error {
			focusCmd, err := action.NewFocusAppCommand(args)
			if err != nil {
				return err
			}

			return state.runAction(cobraCmd, focusCmd)
		},
	}
}

func buildToggleAppCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "toggle_app <name|bundle-id>",
		Short: "Show an application on every space, or hide it when it is in front",
		Long: `Show an application on every space and bring it to the front, or hide it when it
is in front. One hotkey then opens a terminal or a notes window wherever you
are, and hides it again. The space in front does not change, except that
macOS leaves a full-screen space to show the application.

Every window of the application is on every space of its display, and so is a
window it opens later. That lasts until the application quits. To end it
sooner, bring the application to the front and move it to one space:
  mimi action move_window_to_space 1 --whole-app

The application is named by its name (case does not matter) or its bundle
identifier, and has to be running. Pair with open for the other case:
  mimi action toggle_app Ghostty || open -a Ghostty

A layout tiles the application on every space, unless a rule in
[[tiling.rules]] leaves it out with manage = false.

Examples:
  mimi action toggle_app Ghostty
  mimi action toggle_app com.apple.Notes`,
		Args: validateAppArg(action.NameToggleApp),
		RunE: func(cobraCmd *cobra.Command, args []string) error {
			toggleCmd, err := action.NewToggleAppCommand(args)
			if err != nil {
				return err
			}

			return state.runAction(cobraCmd, toggleCmd)
		},
	}
}

// buildWindowCommand builds one of the actions that take a window and
// nothing else: the frontmost by default, or the one named with --number.
func buildWindowCommand(state *cliState, name action.Name, short, long string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   string(name),
		Short: short,
		Long:  long,
		Args:  cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			number := windowArgsFromFlags(cobraCmd).Number

			return state.runAction(cobraCmd, action.NewWindowCommand(name, number))
		},
	}

	addNumberFlag(cmd)

	return cmd
}

// addNumberFlag gives a window action the --number flag, which names the
// window to act on in place of the frontmost.
func addNumberFlag(cmd *cobra.Command) {
	cmd.Flags().
		Uint32("number", 0, "Act on the window with that window-server number instead of the frontmost")
}

// windowArgsFromFlags is the window --number names, or the frontmost for 0.
func windowArgsFromFlags(cobraCmd *cobra.Command) action.WindowArgs {
	number, _ := cobraCmd.Flags().GetUint32("number")

	return action.WindowArgs{Number: number}
}

func buildSpaceCommand(state *cliState) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "space <number|next|prev|recent>",
		Short: "Switch to a space by number, next, prev or recent",
		Long: `Focus a Mission Control space by its 1-based index, cycle to the next or
previous space, or go back to the most recent one.

Spaces are enumerated in Mission Control ordering across all connected
displays. Index 1 is the first space (typically the leftmost on the
primary display), index 2 the second, and so on.

The "next" and "prev" keywords cycle through spaces with wrapping — "next"
on the last space wraps to space 1, and "prev" on space 1 wraps to the
last space. With --same-display, they cycle among the spaces of the display
the active space is on, and wrap on that display.

The "recent" keyword goes back to the space you were on before the last
switch, so running it again switches back and forth between two spaces. A
trackpad swipe counts, and so does moving focus to another display. Only the
daemon sees every switch, so "recent" needs the daemon running.

macOS does not provide a public API to activate a space, so mimi
synthesizes a high-velocity horizontal dock swipe gesture to fast-forward
to the destination space without the standard swipe animation. When the
destination sits on a different display, the cursor is warped to its
center first so the gesture is attributed to the correct screen. Once the
space is in front, its front window gets keyboard focus when focus is
elsewhere. When the space is empty, focus stays where it was.

Examples:
  mimi action space 1        Focus the first Mission Control space
  mimi action space next     Cycle to the next space (with wrap)
  mimi action space prev     Cycle to the previous space (with wrap)
  mimi action space recent   Go back to the space you were on before
  mimi action space next --same-display
                             Cycle to the next space on this display`,
		Args:      validateSpaceArg(action.NameSpace),
		ValidArgs: steps("recent"),
		RunE: func(cobraCmd *cobra.Command, args []string) error {
			spaceCmd, err := action.NewSpaceCommand(args)
			if err != nil {
				return err
			}

			spaceCmd.Space, err = sameDisplayFromFlags(cobraCmd, action.NameSpace, spaceCmd.Space)
			if err != nil {
				return err
			}

			return state.runAction(cobraCmd, spaceCmd)
		},
	}

	addSameDisplayFlag(cmd)

	return cmd
}

// addSameDisplayFlag gives a space action the --same-display flag.
func addSameDisplayFlag(cmd *cobra.Command) {
	cmd.Flags().
		Bool("same-display", false, "Cycle next or prev among the spaces of this display only")
}

// sameDisplayFromFlags is arg confined to the active space's display when
// --same-display is set.
func sameDisplayFromFlags(
	cobraCmd *cobra.Command,
	name action.Name,
	arg action.SpaceArg,
) (action.SpaceArg, error) {
	sameDisplay, _ := cobraCmd.Flags().GetBool("same-display")
	if !sameDisplay {
		return arg, nil
	}

	return arg.SameDisplayOnly(name)
}

func buildMoveWindowToSpaceCommand(state *cliState) *cobra.Command {
	var follow, wholeApp bool

	cmd := &cobra.Command{
		Use:   "move_window_to_space <number|next|prev|recent>",
		Short: "Move the window in front to a space by number, next, prev or recent",
		Long: `Move the currently focused window to a Mission Control space by its 1-based
index, cycle to the next or previous space, or send it to the most recent one.

Spaces are enumerated in Mission Control ordering across all connected
displays. Index 1 is the first space, index 2 the second, and so on.

The "next" and "prev" keywords cycle through spaces with wrapping — "next"
on the last space wraps to space 1, and "prev" on space 1 wraps to the
last space. With --same-display, they cycle among the spaces of the display
the active space is on, and wrap on that display.

The "recent" keyword names the space you were on before the last switch, as
"mimi action space recent" does, and needs the daemon running.

This command uses private SkyLight and Dock APIs and needs no scripting
addition or disabled SIP. On macOS 27.3 and later, a window whose
application has other windows moves with the keyboard space-switch slide,
and the display comes back after it without --follow.

--whole-app moves every window of the window's application instead,
minimized ones and ones on other spaces included. That move is instant and
switches no space.

With --follow, focus switches to the destination space once the window is
there, the same way "mimi action space" switches, and the moved window is
brought back to the front on that space. Without it the window leaves and
the current space stays in front.

--number moves the window with that number, as "mimi query windows" reports
it, in place of the frontmost. The window has to be on the active space.

Examples:
  mimi action move_window_to_space 2             Move current window to space 2
  mimi action move_window_to_space next          Move window to next space (with wrap)
  mimi action move_window_to_space prev          Move window to previous space (with wrap)
  mimi action move_window_to_space recent --follow
                                                 Move window to the recent space and go with it
  mimi action move_window_to_space next --follow Move window to next space and go with it
  mimi action move_window_to_space 3 --whole-app Move every window of the app to space 3`,
		Args:      validateSpaceArg(action.NameMoveWindowToSpace),
		ValidArgs: steps("recent"),
		RunE: func(cobraCmd *cobra.Command, args []string) error {
			moveCmd, err := action.NewMoveWindowToSpaceCommand(args, follow)
			if err != nil {
				return err
			}

			moveCmd.Window = windowArgsFromFlags(cobraCmd)
			moveCmd.MoveWindowToSpace.WholeApp = wholeApp

			moveCmd.MoveWindowToSpace.Space, err = sameDisplayFromFlags(
				cobraCmd,
				action.NameMoveWindowToSpace,
				moveCmd.MoveWindowToSpace.Space,
			)
			if err != nil {
				return err
			}

			return state.runAction(cobraCmd, moveCmd)
		},
	}

	cmd.Flags().
		BoolVar(&follow, "follow", false, "Switch to the destination space after moving the window")
	cmd.Flags().
		BoolVar(&wholeApp, "whole-app", false, "Move every window of the window's application, instantly")
	addNumberFlag(cmd)
	addSameDisplayFlag(cmd)

	return cmd
}

func buildMoveWindowToDisplayCommand(state *cliState) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "move_window_to_display <number|next|prev>",
		Short: "Move the window in front to a display by number, next or prev",
		Long: `Move the frontmost window to a display by its 1-based index, or cycle to the
next or previous display.

Displays are counted left to right, then top to bottom, across every
connected display. Index 1 is the leftmost.

The "next" and "prev" keywords cycle through displays with wrapping. A window
already on the destination stays where it is, which is also what "next" does
with a single display.

The window keeps the share of the display it had: a window filling the left
half of one display fills the left half of the other, whatever their sizes.
The move goes through Accessibility, so it lands on the destination's active
space with the same animation a drag would.

--number moves the window with that number, as "mimi query windows" reports
it, in place of the frontmost. The window has to be on the active space, and
focus stays where it was.

Examples:
  mimi action move_window_to_display 2        Move current window to the second display
  mimi action move_window_to_display next     Move window to the next display (with wrap)
  mimi action move_window_to_display prev     Move window to the previous display (with wrap)`,
		Args:      validateDisplayArg,
		ValidArgs: steps(),
		RunE: func(cobraCmd *cobra.Command, args []string) error {
			moveCmd, err := action.NewMoveWindowToDisplayCommand(args)
			if err != nil {
				return err
			}

			moveCmd.Window = windowArgsFromFlags(cobraCmd)

			return state.runAction(cobraCmd, moveCmd)
		},
	}

	addNumberFlag(cmd)

	return cmd
}

func buildFocusDisplayCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "focus_display <number|next|prev>",
		Short: "Focus a display by number, next or prev",
		Long: `Make a display the active one, and focus the window in front on it.

Displays are counted left to right, then top to bottom, as
"mimi action move_window_to_display" counts them. "next" and "prev" step
from the display holding the frontmost window and wrap at either end.

The window in front on the destination gets keyboard focus. A display with
no window on its active space becomes the active display for the menu bar
and for the next window that opens, and focus stays where it was.

Examples:
  mimi action focus_display 2        Focus the second display
  mimi action focus_display next     Focus the next display (with wrap)`,
		Args:      validateFocusDisplayArg,
		ValidArgs: steps(),
		RunE: func(cobraCmd *cobra.Command, args []string) error {
			focusCmd, err := action.NewFocusDisplayCommand(args)
			if err != nil {
				return err
			}

			return state.runAction(cobraCmd, focusCmd)
		},
	}
}

func buildResizeWindowCommand(state *cliState) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "resize_window [preset]",
		Short: "Resize the window in front, or move it to a half or a quarter",
		Long: `Resize and reposition the frontmost window using presets or custom flags.

Presets provide quick tiling:
  left-half      Fill the left half of the screen
  right-half     Fill the right half of the screen
  top-half       Fill the top half of the screen
  bottom-half    Fill the bottom half of the screen
  top-left       Fill the top-left quadrant
  top-right      Fill the top-right quadrant
  bottom-left    Fill the bottom-left quadrant
  bottom-right   Fill the bottom-right quadrant
  left-third     Fill the left third of the screen
  center-third   Fill the middle third of the screen
  right-third    Fill the right third of the screen
  left-two-thirds   Fill the left two thirds of the screen
  right-two-thirds  Fill the right two thirds of the screen
  center         Center the window at 60% x 80% of screen
  fill           Fill the entire screen (respecting margins)

restore puts the window back where it was before mimi resized it. The daemon
remembers that until you move or resize the window yourself. It combines with
--number only.

With --cycle, left-half and right-half step through their sizes on
repeated presses: half, then two thirds, then a third, then back to
half. A window at none of those sizes starts at the half. --cycle takes
no size, position or anchor flag; margins still apply.

Custom flags allow precise control using an anchor system:
  Anchors: tl (top-left), tc (top-center), tr (top-right),
           cl (center-left), cc (center-center), cr (center-right),
           bl (bottom-left), bc (bottom-center), br (bottom-right)

  When --x or --y are specified, the window's anchor point is
  placed at those absolute screen coordinates. When omitted, the
  anchor point defaults to the corresponding screen edge or center.

  The tiled window margins setting (com.apple.WindowManager
  EnableTiledWindowMargins) is respected by default. Margins are
  applied intelligently: full margin on screen-facing edges, half
  margin on internal (split) edges so adjacent windows share a
  single gap. A window too small to give up its margins is sized
  exactly as asked for instead, with no margins on either axis.
  Use --margin or --no-margin to override — one or the other,
  never both.

Relative flags move or resize the window from where it is, in points, with
no preset, anchor or margin involved. They take no other flag:
  --dx / --dy    move right and down (negative moves left and up)
  --dw / --dh    grow wider and taller (negative shrinks)

--number resizes the window with that number, as "mimi query windows"
reports it, in place of the frontmost. It combines with any of the above, and
the window has to be on the active space.

Examples:
  mimi action resize_window left-half
  mimi action resize_window restore
  mimi action resize_window --dx -50
  mimi action resize_window --dw 100 --dh -40
  mimi action resize_window --width 800 --height 600 --anchor cc
  mimi action resize_window --width-percent 50 --height-percent 100 --anchor tl
  mimi action resize_window --width 1024 --height 768 --x 0 --y 0 --anchor tl
  mimi action resize_window fill --no-margin
  mimi action resize_window center --width-percent 80 --height-percent 90`,
		Args:      validateResizePresetArg,
		ValidArgs: append(geometry.PresetNames(), "restore"),
		RunE: func(cobraCmd *cobra.Command, args []string) error {
			// The preset name is forwarded exactly as it was given. This used
			// to trim it, which is why a padded name named a preset here and
			// was rejected on every other path (mimi#132); the trim now lives
			// in action.ParseResizePresetArg, which every path runs.
			if presetArg(args) == "" && !saysHowToResize(cobraCmd) {
				return derrors.New(
					derrors.CodeInvalidInput,
					"resize_window needs a preset, such as left-half, or a flag, such as --width 800",
				)
			}

			resizeCmd, err := action.NewResizeWindowCommand(
				resizeWindowArgsFromFlags(cobraCmd, presetArg(args)),
			)
			if err != nil {
				return err
			}

			resizeCmd.Window = windowArgsFromFlags(cobraCmd)

			return state.runAction(cobraCmd, resizeCmd)
		},
	}

	addNumberFlag(cmd)

	cmd.Flags().IntP("width", "w", 0, "Absolute window width in points")
	cmd.Flags().Int("height", 0, "Absolute window height in points")
	cmd.Flags().Float64("width-percent", 0, "Width as percentage of screen (0-100)")
	cmd.Flags().Float64("height-percent", 0, "Height as percentage of screen (0-100)")
	cmd.Flags().Int("x", 0, "Absolute x position in screen coordinates")
	cmd.Flags().Int("y", 0, "Absolute y position in screen coordinates")
	cmd.Flags().
		StringP("anchor", "a", "", "Anchor point for positioning (tl, tc, tr, cl, cc, cr, bl, bc, br)")
	_ = cmd.RegisterFlagCompletionFunc("anchor", cobra.FixedCompletions(
		[]string{"tl", "tc", "tr", "cl", "cc", "cr", "bl", "bc", "br"},
		cobra.ShellCompDirectiveNoFileComp,
	))
	cmd.Flags().Bool("margin", false, "Enable tiled window margins (overrides system setting)")
	cmd.Flags().Bool("no-margin", false, "Disable tiled window margins (overrides system setting)")
	cmd.Flags().
		Bool("cycle", false, "Step left-half or right-half through half, two thirds and a third")
	cmd.Flags().Int("dx", 0, "Move the window right by this many points (negative moves left)")
	cmd.Flags().Int("dy", 0, "Move the window down by this many points (negative moves up)")
	cmd.Flags().Int("dw", 0, "Grow the window wider by this many points (negative shrinks)")
	cmd.Flags().Int("dh", 0, "Grow the window taller by this many points (negative shrinks)")

	return cmd
}

// saysHowToResize reports whether resize_window got a flag besides --number,
// which only says which window, and the ones every command takes.
func saysHowToResize(cmd *cobra.Command) bool {
	given := cmd.Flags().NFlag()

	for _, other := range []string{"number", "config", "verbose"} {
		if cmd.Flags().Changed(other) {
			given--
		}
	}

	return given > 0
}

// resizeWindowArgsFromFlags reads resize_window's typed payload directly off
// cobraCmd's flags — the one place these values are read, since nothing
// keeps a bound variable of its own. It uses Flags().Changed(...) — not a
// flag's value — to tell whether the caller gave it, the rule --x and --y
// already followed and --width, --height and their -percent counterparts
// now match, so an explicit zero is forwarded rather than silently dropped.
func resizeWindowArgsFromFlags(cobraCmd *cobra.Command, preset string) action.ResizeWindowArgs {
	flags := cobraCmd.Flags()

	width, _ := flags.GetInt("width")
	height, _ := flags.GetInt("height")
	widthPct, _ := flags.GetFloat64("width-percent")
	heightPct, _ := flags.GetFloat64("height-percent")
	xCoord, _ := flags.GetInt("x")
	yCoord, _ := flags.GetInt("y")
	anchor, _ := flags.GetString("anchor")
	useMargin, _ := flags.GetBool("margin")
	noMargin, _ := flags.GetBool("no-margin")
	cycle, _ := flags.GetBool("cycle")
	deltaX, _ := flags.GetInt("dx")
	deltaY, _ := flags.GetInt("dy")
	deltaW, _ := flags.GetInt("dw")
	deltaH, _ := flags.GetInt("dh")

	return action.ResizeWindowArgs{
		Preset:           preset,
		Width:            width,
		WidthSet:         flags.Changed("width"),
		Height:           height,
		HeightSet:        flags.Changed("height"),
		WidthPercent:     widthPct,
		WidthPercentSet:  flags.Changed("width-percent"),
		HeightPercent:    heightPct,
		HeightPercentSet: flags.Changed("height-percent"),
		X:                xCoord,
		XSet:             flags.Changed("x"),
		Y:                yCoord,
		YSet:             flags.Changed("y"),
		Anchor:           anchor,
		AnchorSet:        flags.Changed("anchor"),
		UseMargin:        useMargin,
		NoMargin:         noMargin,
		Cycle:            cycle,
		DX:               deltaX,
		DXSet:            flags.Changed("dx"),
		DY:               deltaY,
		DYSet:            flags.Changed("dy"),
		DW:               deltaW,
		DWSet:            flags.Changed("dw"),
		DH:               deltaH,
		DHSet:            flags.Changed("dh"),
	}
}

// presetArg is resize_window's optional positional argument, or "" for the
// argument nobody gave — the spelling action.ParseResizePresetArg reads it in.
func presetArg(args []string) string {
	if len(args) == 0 {
		return ""
	}

	return args[0]
}

// validateResizePresetArg is resize_window's Args validator, which puts its
// positional argument in the same layer the space actions validate theirs in
// (mimi#133). Cobra rejects the argument before RunE runs — that is what
// produces the usage output and the exit code — and the rule it rejects with is
// action.ParseResizePresetArg, the one place that rule lives, and the same rule
// ResizeRequestFromArgs calls for a command that reached the daemon path
// without passing here.
//
// Arity stays cobra's, checked before the preset, so an extra positional
// argument still reads as the arity mistake it is rather than as a mistyped
// preset. That is where this differs in shape from validateSpaceArg, whose
// rule counts the arguments itself.
//
// Nothing a user sees moves by validating here: the usage output, the exit
// code and which of several mistakes gets reported are the same as when the
// preset was checked in the command body. Cobra parses flags before it
// validates arguments, so a flag it cannot parse at all was already reported
// ahead of the preset; a flag whose value parses but breaks a rule is still
// reported after it, since the preset is rejected here before RunE reads a
// flag at all, and action.ResizeRequestFromArgs checks the preset first for the
// daemon path. What does move is invisible: the persistent pre-run that
// resolves the config path no longer runs for a bad preset, and it only assigns
// a field.
// TestResizeWindowCommand_ReportsThePositionalArgumentAndTheFlagsInOneOrder
// pins the orderings.
func validateResizePresetArg(cobraCmd *cobra.Command, args []string) error {
	err := cobra.MaximumNArgs(1)(cobraCmd, args)
	if err != nil {
		return err
	}

	if strings.TrimSpace(presetArg(args)) == action.RestoreSize {
		return nil
	}

	_, err = action.ParseResizePresetArg(presetArg(args))

	return err
}

// validateSpaceArg builds the Args validator for an action that takes one
// space argument. Cobra keeps rejecting the argument before RunE runs — that
// is what produces the usage output and the exit code — but the rule it
// rejects with is action.ParseSpaceArg, the one place that rule lives, and the
// same rule the constructor in RunE calls. A malformed argument therefore
// never gets as far as being built into a command, and reads the same either
// way if it ever does.
func validateSpaceArg(name action.Name) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		_, err := action.ParseSpaceArg(name, args)

		return err
	}
}

// validateAppArg is validateSpaceArg for focus_app and toggle_app: cobra rejects
// the argument before RunE runs, with action.ParseAppArg as the rule, which is
// the rule the constructors in RunE call.
func validateAppArg(name action.Name) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		_, err := action.ParseAppArg(name, args)

		return err
	}
}

// validateDisplayArg is validateSpaceArg for move_window_to_display: cobra
// rejects the argument before RunE runs, with action.ParseDisplayArg as the
// rule, which is the rule the constructor in RunE calls.
func validateDisplayArg(_ *cobra.Command, args []string) error {
	_, err := action.ParseDisplayArg(args)

	return err
}

func validateFocusDisplayArg(_ *cobra.Command, args []string) error {
	_, err := action.ParseDisplayArgFor(action.NameFocusDisplay, args)

	return err
}
