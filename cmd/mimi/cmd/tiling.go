package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/ipc"
	"github.com/y3owk1n/mimi/internal/native"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// tilingInputFlag names the flag that prints the layout's input instead of
// its output.
const tilingInputFlag = "input"

func newTilingCmd(state *cliState) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tiling",
		Short: "Work with the layout program named in [tiling]",
		Long: `Work with the layout program named in the [tiling] section of the config.

mimi ships no layout. The daemon runs the program you name on window events,
giving it the windows and displays as JSON on stdin and applying the frames it
prints. mimi tiling init gives you some to start from.

Examples:
  mimi tiling init
  mimi tiling preview
  mimi tiling preview --input
  mimi tiling relayout
  mimi tiling cmd swap
  mimi tiling cmd ratio +0.05
  mimi tiling windows
  mimi tiling state
  mimi tiling reset
  mimi tiling reset --all
  mimi tiling toggle
  mimi tiling tab next`,
	}

	answerGroup(cmd, "tiling subcommand required (e.g., mimi tiling preview)")

	cmd.AddCommand(buildTilingInitCommand(state))
	cmd.AddCommand(buildTilingPreviewCommand(state))
	cmd.AddCommand(buildTilingRelayoutCommand(state))
	cmd.AddCommand(buildTilingCmdCommand(state))
	cmd.AddCommand(buildTilingWindowsCommand(state))
	cmd.AddCommand(buildTilingStateCommand(state))
	cmd.AddCommand(buildTilingResetCommand(state))
	cmd.AddCommand(buildTilingPauseCommand(state, action.TilingPause,
		"Leave every window alone until resume",
		`Stop placing windows until mimi tiling resume. Every window stays where it is,
the tab bars and the drop zone go away, and move_window, maximize_window and
focus_window treat every window as untiled.

mimi keeps what the layout remembers. Reloading the config does not end a
pause, and restarting the daemon does. mimi status shows it.`))
	cmd.AddCommand(buildTilingPauseCommand(state, action.TilingResume,
		"End a pause and lay the windows out again",
		`End a pause and run the layout, which puts the windows back where it had them.
It does nothing when tiling is not paused.`))
	cmd.AddCommand(buildTilingPauseCommand(state, action.TilingToggle,
		"Pause tiling, or resume it when paused",
		`Pause tiling, or resume it when it is paused, so one hotkey does both.`))
	cmd.AddCommand(buildTilingTabCommand(state))
	cmd.AddCommand(buildTilingLayoutCommand(state))

	listUnder(cmd, "Every day", "cmd", "layout", "tab", "toggle", "pause", "resume", "relayout")
	listUnder(cmd, "Set up a layout", "init", "preview")
	listUnder(cmd, "Find out what is wrong", "windows", "state", "reset")

	return cmd
}

func buildTilingWindowsCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "windows",
		Short: "Say which windows are tiled, floating or stacked",
		Long: `Print, as one line of JSON, whether mimi tiles now and who places each window on
the spaces in front.

  {"mode":"on","layout":"bsp","tiled":[4242,4243,4244],"floating":[4245],
   "keptOut":[4246],"stacks":[[4242,4243]]}

mode is "on", "paused" or "off". layout is the one the window in front is in.
tiled is the windows a layout places, stacked ones among them. floating is the
windows a layout leaves alone, and keptOut the ones a rule with manage = false
keeps from it. stacks has the windows of each stack, in the order of its tabs.
The numbers are the ones "mimi query windows" reports. A window in full screen,
or on a display with no layout, is in no list.

You place every window yourself while the mode is "paused" or "off", so the
lists are empty then. They come from the last run of the layout, which the
daemon holds. Without a daemon the mode is "off".

Examples:
  mimi tiling windows | jq -r .mode
  mimi tiling windows | jq '.floating | length'`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			tilingCmd, err := action.NewTilingCommand(action.TilingWindows, "", nil)
			if err != nil {
				return err
			}

			return state.printTiling(cobraCmd, tilingCmd, tiling.NoPlacement())
		},
	}
}

func buildTilingStateCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "state",
		Short: "Print the layout state the running daemon holds",
		Long: `Print, as one line of JSON, what the daemon's tiling engine is remembering:
one entry per display and space it has run the layout for, with the state the
layout last returned there, the windows the layout said it is not managing,
and the minimum sizes it has learned: minSizes by window number, for windows
it asked for less and watched refuse, and appMinSizes by bundle identifier,
the largest any window of the application has shown, which a new window of
that application is handed before it has refused anything. Both are absent
when it has learned none.

  {"spaces":[{"display":1,"displayId":7,"spaceId":5,"space":2,"state":{...}}],"unmanaged":[],
   "minSizes":{"4242":{"width":800,"height":0}},
   "appMinSizes":{"com.example.app":{"width":800,"height":0}}}

The display and the space are each named twice. displayId and spaceId are the
window server's own identifiers, which the engine files the state under.
display is the display as every command counts it, or 0 when it is not
connected. space is where that space sits in Mission Control right now, or 0
when it is not in front on any display.

This is a read of the daemon's memory, not of the desktop, so it needs a
running daemon. Without one it reports nothing, because a layout run from the
CLI is given a null state and keeps none. mimi tiling preview is the one that
works either way.`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			tilingCmd, err := action.NewTilingCommand(action.TilingState, "", nil)
			if err != nil {
				return err
			}

			return state.printTiling(cobraCmd, tilingCmd, tiling.State{
				Spaces:    []tiling.SpaceState{},
				Unmanaged: []uint32{},
			})
		},
	}
}

func buildTilingResetCommand(state *cliState) *cobra.Command {
	var all bool

	cmd := &cobra.Command{
		Use:   "reset",
		Short: "Forget the layout state the running daemon holds",
		Long: `Forget what the layout returned for the space in front on each display, so
the next pass there starts it from a null state. With --all, forget every
space the daemon remembers instead. Either way, forget every minimum size
the engine has learned, the applications' included, and empty the file that
keeps them across restarts.

This is the way out of a layout whose state has gone wrong: a tree that no
longer matches the windows, a master that is not there, or a minimum an
application no longer has. Restarting the daemon does the same thing to every
display at once, which is rarely what is wanted, and keeps the minimums.

It prints how many spaces it forgot. Nothing is laid out by this; the next
event runs the layout, or mimi tiling relayout does it now. It needs a running
daemon, since a CLI holds no state to forget.`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			tilingCmd, err := action.NewTilingResetCommand(all)
			if err != nil {
				return err
			}

			return state.printTiling(cobraCmd, tilingCmd, map[string]int{"dropped": 0})
		},
	}

	cmd.Flags().
		BoolVar(&all, "all", false, "Forget every space, not just the one in front on each display")

	return cmd
}

func buildTilingRelayoutCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "relayout",
		Short: "Run the layout once and apply what it returns",
		Long: `Run the layout once, with a "relayout" event, and apply the frames it returns.

With the daemon running, the daemon's engine runs it, with the state it holds
for the active space, and tiling.enabled has to be set. Without a daemon the
layout runs in this process with a null state, whether or not tiling is
enabled. Accessibility permission is required.`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			tilingCmd, err := action.NewTilingCommand(action.TilingRelayout, "", nil)
			if err != nil {
				return err
			}

			return state.runTiling(cobraCmd, tilingCmd)
		},
	}
}

func buildTilingCmdCommand(state *cliState) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cmd <name> [args...]",
		Short: "Send a named command to the layout",
		Long: `Send a named command to the layout, with any arguments after it. mimi gives
the name no meaning: the layout reads it from the event ("kind": "command",
"name": ..., "args": [...]) and decides what it does, which is how a layout
defines its own hotkeys, such as swapping the focused window with the master
or nudging a split ratio.

With the daemon running, the daemon's engine runs it, with the state it holds
for the active space, and tiling.enabled has to be set. Without a daemon the
layout runs in this process with a null state. Accessibility permission is
required. "mimi tiling layout" lists the commands the layout has.

Examples:
  mimi tiling cmd swap
  mimi tiling cmd ratio +0.05
  mimi tiling cmd focus left`,
		Args: cobra.MinimumNArgs(1),
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}

			return state.layouts().Commands, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cobraCmd *cobra.Command, args []string) error {
			tilingCmd, err := action.NewTilingCommand(action.TilingCommand, args[0], args[1:])
			if err != nil {
				return err
			}

			return state.runTiling(cobraCmd, tilingCmd)
		},
	}

	// Everything after the name belongs to the layout, including something
	// that looks like a flag: "ratio -0.05" is the commonest command there
	// is, and it would otherwise be read as flags of this command's own.
	cmd.Flags().SetInterspersed(false)

	return cmd
}

// buildTilingPauseCommand builds one of the commands that pause tiling or end
// the pause.
func buildTilingPauseCommand(state *cliState, kind, short, long string) *cobra.Command {
	return &cobra.Command{
		Use:   kind,
		Short: short,
		Long:  long + "\n\nIt needs a running daemon, which is what does the tiling.",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			tilingCmd, err := action.NewTilingCommand(kind, "", nil)
			if err != nil {
				return err
			}

			return state.askDaemon(tilingCmd)
		},
	}
}

func buildTilingLayoutCommand(state *cliState) *cobra.Command {
	words := []string{action.LayoutNext, action.LayoutPrev, action.LayoutDefault}

	return &cobra.Command{
		Use:   "layout [name|next|prev|default]",
		Short: "Switch the space in front to another layout",
		Long: `Switch the space in front to another layout, and lay its windows out. Any other
space keeps the one it has.

  bsp       switch to the layout of that name
  next      switch to the next one, by name
  prev      switch to the previous one
  default   go back to the one the config names

The layouts are the ones the config names and the other scripts beside them that
you can run. "mimi tiling init" puts some there. mimi does not change the config.
The switch lasts until the daemon restarts or the config names other layouts.

With no name, it prints the layouts as one line of JSON:

  {"current":"bsp","default":"strip","layouts":["bsp","columns","strip"],
   "commands":["focus","swap","togglemax"]}

"commands" is what "mimi tiling cmd" can send to the current one, when it says.

It needs a running daemon, which is what does the tiling.

Examples:
  mimi tiling layout bsp
  mimi tiling layout next
  mimi tiling layout | jq -r .current`,
		Args: cobra.MaximumNArgs(1),
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}

			return append(state.layouts().Layouts, words...), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cobraCmd *cobra.Command, args []string) error {
			name := ""
			if len(args) > 0 {
				name = args[0]
			}

			tilingCmd, err := action.NewTilingCommand(action.TilingLayout, name, nil)
			if err != nil {
				return err
			}

			if tilingCmd.Tiling.Name == "" {
				return state.printTiling(cobraCmd, tilingCmd, tiling.NoChoices())
			}

			return state.askDaemon(tilingCmd)
		},
	}
}

// layouts is what a running daemon says about its layouts, for completion, or
// nothing.
func (s *cliState) layouts() tiling.Choices {
	var choices tiling.Choices

	cmd, err := action.NewTilingCommand(action.TilingLayout, "", nil)
	if err != nil {
		return choices
	}

	s.resolveConfigPath()

	data, err := ipc.TryExecuteData(ipc.ResolveSocketPath(s.configPath), cmd)
	if err == nil {
		_ = json.Unmarshal(data, &choices)
	}

	return choices
}

func buildTilingTabCommand(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "tab <next|prev|out|close-others>",
		Short: "Show, move or close tabs of the stack the window in front is in",
		Long: `Do with the keyboard what the tab bar does with the mouse, for the stack the
window in front is in:

  next          show the next tab, and the first after the last
  prev          show the previous tab
  out           take the window in front out of the stack
  close-others  close every other window in the stack

The commands work with any layout that names its stacks, and with the tab bar
off. They need a running daemon. Accessibility permission is required.

Examples:
  mimi tiling tab next
  mimi tiling tab out`,
		Args: cobra.ExactArgs(1),
		ValidArgs: []string{
			action.TabNext, action.TabPrev, action.TabOut, action.TabCloseOthers,
		},
		RunE: func(_ *cobra.Command, args []string) error {
			tilingCmd, err := action.NewTilingCommand(action.TilingTab, args[0], nil)
			if err != nil {
				return err
			}

			return state.askDaemon(tilingCmd)
		},
	}
}

// askDaemon sends a tiling command that only a daemon can do.
func (s *cliState) askDaemon(cmd action.Command) error {
	err := ipc.TryExecute(ipc.ResolveSocketPath(s.configPath), cmd)
	if derrors.IsCode(err, derrors.CodeDaemonUnavailable) {
		return derrors.New(
			derrors.CodeDaemonUnavailable,
			"no daemon is running, and this command needs one (mimi start)",
		)
	}

	return err
}

// printTiling sends a tiling command that answers with something, and prints
// what came back as one line of JSON.
//
// There is no falling back to an engine of this process's own, as runTiling
// does. These commands read and clear state the daemon holds, and an engine
// built here holds none, so falling back would print an empty answer as
// though it were the truth. With no daemon it prints empty instead, which is
// what empty means, and says on stderr that there was nothing to ask.
func (s *cliState) printTiling(cobraCmd *cobra.Command, cmd action.Command, empty any) error {
	socketPath := ipc.ResolveSocketPath(s.configPath)

	data, err := ipc.TryExecuteData(socketPath, cmd)
	if err != nil {
		if !derrors.IsCode(err, derrors.CodeDaemonUnavailable) &&
			!derrors.IsCode(err, derrors.CodeProtocolMismatch) {
			return err
		}

		_, _ = fmt.Fprintln(
			cobraCmd.ErrOrStderr(),
			"mimi: no daemon is holding any tiling state, so there is none to report.",
		)

		return printJSON(cobraCmd, empty)
	}

	return printRawJSON(cobraCmd, data)
}

// printJSON writes one line of JSON for a value built here.
func printJSON(cobraCmd *cobra.Command, value any) error {
	err := json.NewEncoder(cobraCmd.OutOrStdout()).Encode(value)
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeSerializationFailed, "encoding the answer")
	}

	return nil
}

// printRawJSON writes the JSON the daemon answered with, as it sent it.
func printRawJSON(cobraCmd *cobra.Command, data json.RawMessage) error {
	_, err := fmt.Fprintf(cobraCmd.OutOrStdout(), "%s\n", data)
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeSerializationFailed, "writing the answer")
	}

	return nil
}

// runTiling sends a tiling command to the daemon, whose engine holds the
// layout's state, and falls back to an engine of this process's own when no
// daemon answers, on the same terms runAction falls back: silently when there
// is no daemon, with a warning when the daemon speaks another protocol.
func (s *cliState) runTiling(cobraCmd *cobra.Command, cmd action.Command) error {
	socketPath := ipc.ResolveSocketPath(s.configPath)

	err := ipc.TryExecute(socketPath, cmd)
	if err == nil {
		return nil
	}

	if derrors.IsCode(err, derrors.CodeProtocolMismatch) {
		_, _ = fmt.Fprintf(
			cobraCmd.ErrOrStderr(),
			"mimi: the daemon speaks a different request protocol than this CLI (%s) — restart the daemon so it runs this build. This command ran in the CLI's own engine, with no state.\n",
			derrors.Message(err),
		)
	} else if !derrors.IsCode(err, derrors.CodeDaemonUnavailable) {
		return err
	}

	cfg, err := config.Load(s.configPath)
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeInvalidConfig, "loading config")
	}

	if len(tiling.LayoutCommands(cfg.Tiling)) == 0 {
		return derrors.New(derrors.CodeInvalidConfig, "no layout is set in [tiling]")
	}

	// Without a daemon there is no engine to be disabled: the user asked for
	// this run by name, so it runs.
	local := cfg.Tiling
	local.Enabled = true

	engine := tiling.New(s.desktop(), nil, nil)
	engine.SetReduceMotion(native.ReduceMotion)
	engine.Update(local, cfg.Settings.HookShell)

	err = engine.Command(cobraCmd.Context(), tiling.EventFromArgs(cmd.Tiling))

	// The after lines would die with this process. Wait for them.
	engine.Wait()

	return err
}

func buildTilingPreviewCommand(state *cliState) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "preview",
		Short: "Run the layout once per display and print the frames it would apply",
		Long: `Run the layout named by tiling.layout once for each display that has a window,
against the desktop as it is now, and print what it returned as one line of
JSON without applying any of it, one entry per display:

  [{"display":1,"space":2,"frames":[{"number":4242,"frame":{...}}],"state":...}]

The layout is given a "preview" event and a null state, so this is what the
daemon's first pass on a space would do. It runs whether or not tiling.enabled
is set, which is how a layout is tried before it is switched on. With --input
the JSON each run would receive is printed instead, as an array in the same
order, and the layout is not run. Accessibility permission is required.`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			cfg, err := config.Load(state.configPath)
			if err != nil {
				return derrors.Wrapf(err, derrors.CodeInvalidConfig, "loading config")
			}

			inputOnly, _ := cobraCmd.Flags().GetBool(tilingInputFlag)

			return answerQuery(cobraCmd, func() (any, error) {
				return previewLayout(cobraCmd, cfg, inputOnly)
			})
		},
	}

	cmd.Flags().Bool(tilingInputFlag, false, "Print the layout's input instead of running it")

	return cmd
}

// previewLayout runs the engine's preview on the live desktop and returns
// whichever side of it was asked for: one entry per display that has a
// window. With inputOnly the layout is not run at all, so a config with no
// layout still shows the inputs one would get.
func previewLayout(cobraCmd *cobra.Command, cfg *config.Config, inputOnly bool) (any, error) {
	engine := tiling.New(tiling.LiveDesktop{}, nil, nil)

	if inputOnly {
		engine.Update(inputOnlyLayout(cfg.Tiling), cfg.Settings.HookShell)
	} else {
		if len(tiling.LayoutCommands(cfg.Tiling)) == 0 {
			return nil, derrors.New(derrors.CodeInvalidConfig, "no layout is set in [tiling]")
		}

		engine.Update(cfg.Tiling, cfg.Settings.HookShell)
	}

	inputs, outs, err := engine.Preview(cobraCmd.Context(), tiling.Event{Kind: tiling.EventPreview})
	if err != nil {
		return nil, err
	}

	if inputOnly {
		return inputs, nil
	}

	previews := make([]previewOutput, len(outs))

	for index, out := range outs {
		frames := out.Frames
		if frames == nil {
			frames = []action.WindowFrame{}
		}

		state := out.State
		if state == nil {
			state = json.RawMessage("null")
		}

		previews[index] = previewOutput{
			Display:   inputs[index].Display.Index,
			Space:     inputs[index].Space,
			Frames:    frames,
			State:     state,
			Unmanaged: out.Unmanaged,
		}
	}

	return previews, nil
}

// inputOnlyLayout is the [tiling] section with the layout swapped for one
// that reads its input and answers nothing, which is what --input runs: the
// inputs are what is wanted and the layout is not to be run at all.
// The per-display and per-space layouts are dropped, so none of them runs.
//
// The mode is forced to oneshot along with it. A layout that answers nothing
// is read as an empty output when it is a process per pass and simply exits,
// but a resident one is read a line at a time and is expected to print one
// per input. Left resident, the substitute never answers, the pass fails, and
// --input reports that the layout exited without answering rather than
// printing the inputs.
func inputOnlyLayout(cfg config.TilingConfig) config.TilingConfig {
	cfg.Layout = "cat >/dev/null"
	cfg.Layouts = nil
	cfg.LayoutMode = config.LayoutModeOneshot

	return cfg
}

// previewOutput is one display's Output printed the way the layout printed
// it, with the display and space it was for, and an absent state shown as
// null rather than left out.
type previewOutput struct {
	Display int                  `json:"display"`
	Space   int                  `json:"space"`
	Frames  []action.WindowFrame `json:"frames"`
	State   json.RawMessage      `json:"state"`
	// Unmanaged is the windows the layout said it is leaving alone, absent
	// when it named none, so a preview reads as the layout printed it.
	Unmanaged []uint32 `json:"unmanaged,omitempty"`
}
