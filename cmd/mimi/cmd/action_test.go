//nolint:testpackage
package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/ipc"
)

const (
	// actionCommandName is the parent every action subcommand hangs off.
	actionCommandName = "action"

	// The two action subcommands whose flags these tests malform, spelled the
	// way the CLI takes them.
	focusWindowCommandName  = string(action.NameFocusWindow)
	resizeWindowCommandName = string(action.NameResizeWindow)

	// unknownPreset is a name that is not one of the fifteen presets, and never
	// becomes one.
	unknownPreset = "left-quarter"

	// whitespaceOnlyArg is a positional argument made of nothing but
	// whitespace, which names neither a preset nor a space.
	whitespaceOnlyArg = "   "

	// leftHalfPreset is the preset the cycle tests bind, spelled once.
	leftHalfPreset = "left-half"

	// widthFlag is the size flag the malformed-argument cases reach for.
	widthFlag = "--width"

	// nextWord goes to the next space, display or window.
	nextWord = "next"
)

// resizeFlags parses args against a fresh resize_window flag set and returns
// the typed payload resizeWindowArgsFromFlags builds from it, without
// running the command (which would reach for the real desktop).
func resizeFlags(t *testing.T, preset string, args ...string) action.ResizeWindowArgs {
	t.Helper()

	cmd := buildResizeWindowCommand(&cliState{})

	err := cmd.Flags().Parse(args)
	if err != nil {
		t.Fatalf("parsing flags %v: %v", args, err)
	}

	return resizeWindowArgsFromFlags(cmd, preset)
}

// TestResizeWindowArgsFromFlags_UsesChangedForEveryDimensionFlag pins the
// consistency fix mimi#95 asks for: --width, --height, --width-percent and
// --height-percent now all use Flags().Changed(...), the same idiom --x and
// --y already followed, so an explicitly-zero flag is forwarded rather than
// silently dropped for being "not > 0".
func TestResizeWindowArgsFromFlags_UsesChangedForEveryDimensionFlag(t *testing.T) {
	t.Parallel()

	t.Run("width 0 is forwarded when given", func(t *testing.T) {
		t.Parallel()

		got := resizeFlags(t, "", widthFlag, "0")

		if !got.WidthSet {
			t.Fatal("WidthSet = false, want true for an explicit --width 0")
		}

		if got.Width != 0 {
			t.Fatalf("Width = %d, want 0", got.Width)
		}
	})

	t.Run("height 0 is forwarded when given", func(t *testing.T) {
		t.Parallel()

		got := resizeFlags(t, "", "--height", "0")

		if !got.HeightSet {
			t.Fatal("HeightSet = false, want true for an explicit --height 0")
		}
	})

	t.Run("width-percent 0 is forwarded when given", func(t *testing.T) {
		t.Parallel()

		got := resizeFlags(t, "", "--width-percent", "0")

		if !got.WidthPercentSet {
			t.Fatal("WidthPercentSet = false, want true for an explicit --width-percent 0")
		}
	})

	t.Run("height-percent 0 is forwarded when given", func(t *testing.T) {
		t.Parallel()

		got := resizeFlags(t, "", "--height-percent", "0")

		if !got.HeightPercentSet {
			t.Fatal("HeightPercentSet = false, want true for an explicit --height-percent 0")
		}
	})

	t.Run("none of the four are set when never given", func(t *testing.T) {
		t.Parallel()

		got := resizeFlags(t, "")

		if got.WidthSet || got.HeightSet || got.WidthPercentSet || got.HeightPercentSet {
			t.Fatalf("expected no Set flags, got %+v", got)
		}
	})

	t.Run("cycle is forwarded when given", func(t *testing.T) {
		t.Parallel()

		got := resizeFlags(t, leftHalfPreset, cycleFlag)

		if !got.Cycle || got.Preset != leftHalfPreset {
			t.Fatalf("got %+v, want Cycle=true Preset=left-half", got)
		}
	})

	t.Run("a positive width is still forwarded, as before", func(t *testing.T) {
		t.Parallel()

		got := resizeFlags(t, "", widthFlag, "800")

		if !got.WidthSet || got.Width != 800 {
			t.Fatalf("got %+v, want WidthSet=true Width=800", got)
		}
	})
}

func TestResizeWindowArgsFromFlags_CarriesThePresetAndTheOtherFlags(t *testing.T) {
	t.Parallel()

	got := resizeFlags(t, leftHalfPreset, "--x", "10", "--y", "20", "--anchor", "cc", "--margin")

	want := action.ResizeWindowArgs{
		Preset:    leftHalfPreset,
		X:         10,
		XSet:      true,
		Y:         20,
		YSet:      true,
		Anchor:    "cc",
		AnchorSet: true,
		UseMargin: true,
	}

	if got != want {
		t.Fatalf("resizeWindowArgsFromFlags() = %+v, want %+v", got, want)
	}
}

// TestResizeWindowCommand_RejectsBothMarginFlags covers mimi#138 at the CLI:
// the conflicting pair is refused with the conversion's own wording rather
// than a second copy of the rule living in this layer — which is what makes
// the sentence identical to the one the same pair gets over the socket. No
// cobra flag group stands in front of it, deliberately: that would be the
// second copy.
//
// This fails while the command is being built, not while it runs, so it is safe
// to run through the real command tree.
func TestResizeWindowCommand_RejectsBothMarginFlags(t *testing.T) {
	t.Parallel()

	_, err := runCommand(
		t,
		actionCommandName,
		resizeWindowCommandName,
		"--margin",
		"--no-margin",
	)
	if err == nil {
		t.Fatal("expected an error combining --margin with --no-margin")
	}

	_, wantErr := action.ResizeRequestFromArgs(
		action.ResizeWindowArgs{UseMargin: true, NoMargin: true},
	)
	if wantErr == nil {
		t.Fatal("ResizeRequestFromArgs(--margin --no-margin): expected an error")
	}

	if err.Error() != wantErr.Error() {
		t.Errorf("rejected with its own wording:\n got: %s\nwant: %s", err, wantErr)
	}
}

// TestResizeWindowCommand_ReportsThePositionalArgumentAndTheFlagsInOneOrder is
// the evidence mimi#133 asks for: what a command line with more than one thing
// wrong is rejected for, now that resize_window's preset is validated in the
// Args layer rather than in the command body.
//
// The order does not depend on that layer, which is why moving the check was
// free — every case below reports the same thing as it did when the preset was
// checked in the body. Cobra parses flags before it validates arguments, so a
// flag it cannot parse at all is reported ahead of the preset either way — the
// same order "space 0 --nope" has always had, and the case below runs both
// styles to show it. A flag whose value parses but breaks a rule is reported
// after the preset: the Args layer now rejects the preset before RunE reads a
// flag at all, and action.ResizeRequestFromArgs checks the preset first for the
// daemon path, so both agree. An extra positional argument is reported as
// arity, ahead of both.
func TestResizeWindowCommand_ReportsThePositionalArgumentAndTheFlagsInOneOrder(t *testing.T) {
	t.Parallel()

	_, presetErr := action.ParseResizePresetArg(unknownPreset)
	if presetErr == nil {
		t.Fatalf("ParseResizePresetArg(%q): expected an error", unknownPreset)
	}

	testCases := []struct {
		name    string
		argv    []string
		wantErr string
	}{
		{
			name:    "an unparsable flag value beats the preset",
			argv:    []string{resizeWindowCommandName, unknownPreset, "--height", "abc"},
			wantErr: `invalid argument "abc" for "--height" flag: must be an integer`,
		},
		{
			name:    "an unknown flag beats the preset",
			argv:    []string{resizeWindowCommandName, unknownPreset, "--nope"},
			wantErr: "unknown flag: --nope",
		},
		{
			name:    "an unknown flag beats a space argument too",
			argv:    []string{string(action.NameSpace), "0", "--nope"},
			wantErr: "unknown flag: --nope",
		},
		{
			name:    "the preset beats an unknown anchor",
			argv:    []string{resizeWindowCommandName, unknownPreset, "--anchor", "xx"},
			wantErr: presetErr.Error(),
		},
		{
			name:    "the preset beats a width-percent above 100",
			argv:    []string{resizeWindowCommandName, unknownPreset, "--width-percent", "150"},
			wantErr: presetErr.Error(),
		},
		{
			name:    "arity beats the preset",
			argv:    []string{resizeWindowCommandName, unknownPreset, "extra"},
			wantErr: "accepts at most 1 arg(s), received 2",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			out, err := runCommand(t, append([]string{actionCommandName}, testCase.argv...)...)
			if err == nil {
				t.Fatalf("%v: expected an error", testCase.argv)
			}

			if err.Error() != testCase.wantErr {
				t.Errorf(
					"%v rejected for the wrong thing:\n got: %s\nwant: %s",
					testCase.argv,
					err,
					testCase.wantErr,
				)
			}

			if !strings.Contains(out, "Usage:") {
				t.Errorf("%v printed no usage, got: %s", testCase.argv, out)
			}
		})
	}
}

// stubbedRun runs argv against a fresh command tree whose leaf at path has had
// its body replaced with a stub, and reports what the tree printed, whether the
// stub ran, and how the run ended. Stubbing the body is what lets a test drive
// the real tree without the action reaching the desktop.
func stubbedRun(t *testing.T, path, argv []string) (string, bool, error) {
	t.Helper()

	var out bytes.Buffer

	ran := false
	root := newRootCmd()

	target, _, err := root.Find(path)
	if err != nil {
		t.Fatalf("finding %v: %v", path, err)
	}

	target.RunE = func(_ *cobra.Command, _ []string) error {
		ran = true

		return nil
	}

	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(argv)

	err = root.Execute()

	return out.String(), ran, err
}

// assertRejectedBeforeRunE checks the tree rejected argv in the Args layer:
// with wantErr's own wording, printing usage, and with the command body never
// running. That layer is what produces the usage output and the exit code, so
// both actions that validate a positional argument there are pinned through
// here.
func assertRejectedBeforeRunE(t *testing.T, path, argv []string, wantErr error) {
	t.Helper()

	out, ran, err := stubbedRun(t, path, argv)
	if err == nil {
		t.Fatalf("%v: expected an error", argv)
	}

	if err.Error() != wantErr.Error() {
		t.Errorf(
			"%v failed with something other than the rule:\n got: %s\nwant: %s",
			argv,
			err,
			wantErr,
		)
	}

	if ran {
		t.Errorf("%v reached RunE", argv)
	}

	if !strings.Contains(out, "Usage:") {
		t.Errorf("%v printed no usage, got: %s", argv, out)
	}
}

// TestResizeWindowArgValidation_RejectsBeforeRunE is resize_window's half of
// mimi#133: its positional argument is now checked in the same layer the space
// actions check theirs in, so an unknown preset never reaches the command body.
// The tree fails with action.ParseResizePresetArg's own wording and prints its
// usage, exactly as it did when the check sat in the body.
func TestResizeWindowArgValidation_RejectsBeforeRunE(t *testing.T) {
	t.Parallel()

	for _, preset := range []string{unknownPreset, " " + unknownPreset + " ", whitespaceOnlyArg} {
		t.Run(preset, func(t *testing.T) {
			t.Parallel()

			_, wantErr := action.ParseResizePresetArg(preset)
			if wantErr == nil {
				t.Fatalf("ParseResizePresetArg(%q): expected an error", preset)
			}

			assertRejectedBeforeRunE(
				t,
				[]string{actionCommandName, resizeWindowCommandName},
				[]string{actionCommandName, resizeWindowCommandName, preset},
				wantErr,
			)
		})
	}
}

// TestResizeWindowArgValidation_AcceptsWhatItAlwaysAccepted is the other half
// of mimi#133's promise: checking the preset in the Args layer rejects nothing
// the command body used to let through.
//
// The empty argument is the case that needs saying. resize_window's positional
// argument is optional, so "" is the argument nobody gave rather than a preset
// named "" — a distinction only action.ParseResizePresetArg's empty-string
// branch keeps, and one the Args layer would otherwise turn into a rejection
// for an input that has always been accepted. The command body is stubbed out,
// so nothing here reaches the desktop.
func TestResizeWindowArgValidation_AcceptsWhatItAlwaysAccepted(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		args []string
	}{
		{name: "no argument", args: nil},
		{name: "the empty argument", args: []string{""}},
		{name: "a preset", args: []string{leftHalfPreset}},
		{name: "a padded preset", args: []string{" left-half "}},
		{name: "a preset beside its flags", args: []string{"center", "--x", "10"}},
		{name: "flags with no preset", args: []string{"--margin"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			path := []string{actionCommandName, resizeWindowCommandName}

			_, ran, err := stubbedRun(t, path, append(path, testCase.args...))
			if err != nil {
				t.Fatalf("%v rejected: %v", testCase.args, err)
			}

			if !ran {
				t.Errorf("%v never reached RunE", testCase.args)
			}
		})
	}
}

// TestResizeWindowArgValidation_HelpStillWinsOverABadPreset pins the one thing
// asking for help must keep doing: cobra answers --help before it validates
// arguments, so a command line that also carries an unknown preset prints the
// help text and succeeds rather than being rejected for the preset.
func TestResizeWindowArgValidation_HelpStillWinsOverABadPreset(t *testing.T) {
	t.Parallel()

	path := []string{actionCommandName, resizeWindowCommandName}

	out, ran, err := stubbedRun(t, path, append(path, unknownPreset, "--help"))
	if err != nil {
		t.Fatalf("--help beside %q failed: %v", unknownPreset, err)
	}

	if ran {
		t.Error("--help reached RunE")
	}

	if !strings.Contains(out, "Usage:") {
		t.Errorf("--help printed no usage, got: %s", out)
	}
}

// malformedAction is one command line that names an action and gives it
// arguments the action must reject.
type malformedAction struct {
	name string
	argv []string
}

// malformedActionArgv lists one command line per way an action's arguments can
// be malformed — every case mimi#126 names, plus the two space arguments,
// which the subcommand's own argument check rejects on the same rule the
// constructor calls. None of them can reach the desktop.
func malformedActionArgv() []malformedAction {
	return []malformedAction{
		{name: "negative width", argv: []string{resizeWindowCommandName, widthFlag, "-5"}},
		{name: "negative height", argv: []string{resizeWindowCommandName, "--height", "-5"}},
		{
			name: "width-percent above 100",
			argv: []string{resizeWindowCommandName, "--width-percent", "150"},
		},
		{
			name: "negative height-percent",
			argv: []string{resizeWindowCommandName, "--height-percent", "-1"},
		},
		{name: "unknown anchor", argv: []string{resizeWindowCommandName, "--anchor", "xx"}},
		{name: "unknown preset", argv: []string{resizeWindowCommandName, unknownPreset}},
		{
			// mimi#132: a padded name is trimmed by action.ParseResizePresetArg, so
			// this is rejected for the name it carries and not for its padding.
			name: "padded unknown preset",
			argv: []string{resizeWindowCommandName, " " + unknownPreset + " "},
		},
		{
			// mimi#132: whitespace is not part of a preset name, so an argument
			// made of nothing else names no preset — and says so here rather
			// than quietly resizing nothing.
			name: "whitespace-only preset",
			argv: []string{resizeWindowCommandName, whitespaceOnlyArg},
		},
		{
			// mimi#138: the conflicting margin pair, refused by the rule the
			// constructor runs rather than by anything in this layer.
			name: "both margin flags at once",
			argv: []string{resizeWindowCommandName, "--margin", "--no-margin"},
		},
		{
			name: "cycle on a preset that does not cycle",
			argv: []string{resizeWindowCommandName, "fill", cycleFlag},
		},
		{
			name: "cycle combined with a size flag",
			argv: []string{resizeWindowCommandName, leftHalfPreset, cycleFlag, widthFlag, "800"},
		},
		{
			name: "a direction combined with --backward",
			argv: []string{focusWindowCommandName, "--backward", "--up"},
		},
		{name: "space zero", argv: []string{string(action.NameSpace), "0"}},
		{name: "display zero", argv: []string{string(action.NameMoveWindowToDisplay), "0"}},
		{name: "focus_app blank", argv: []string{string(action.NameFocusApp), whitespaceOnlyArg}},
		{
			name: "move_window_to_space nonsense",
			argv: []string{string(action.NameMoveWindowToSpace), "nxt"},
		},
		{
			name: "space number on the same display",
			argv: []string{string(action.NameSpace), "2", "--same-display"},
		},
		{
			name: "move_window_to_space number on the same display",
			argv: []string{string(action.NameMoveWindowToSpace), "2", "--same-display"},
		},
	}
}

// listeningDaemon starts a Unix listener that answers every request the way a
// daemon would, and returns the number of connections it has accepted. A
// command that validates its arguments before routing them never makes that
// count move.
func listeningDaemon(t *testing.T, socketPath string) *atomic.Int64 {
	t.Helper()

	lc := net.ListenConfig{}

	listener, err := lc.Listen(context.Background(), "unix", socketPath)
	if err != nil {
		t.Fatalf("listening on fake daemon socket: %v", err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	accepted := &atomic.Int64{}

	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}

			accepted.Add(1)

			_, _ = bufio.NewReader(conn).ReadBytes('\n')
			_, _ = conn.Write([]byte("{\"ok\":true}\n"))
			_ = conn.Close()
		}
	}()

	return accepted
}

// actionArgv builds the command line that runs argv as an action subcommand
// against the config at configPath.
func actionArgv(configPath string, argv []string) []string {
	return append([]string{"--config", configPath, actionCommandName}, argv...)
}

// TestActionCommands_RejectMalformedArgumentsWithoutOpeningASocket covers
// mimi#126: every action builds its command through a constructor that
// validates, so a malformed argument fails in the CLI's own process — with a
// daemon listening on the configured socket and never contacted.
//
// Each case then routes a command over the same socket, so an accepted count
// that stayed at zero is read as "nothing was sent" rather than as "nothing
// could have been": the empty command name below is one no action carries, so
// it never reaches the desktop whichever path takes it.
func TestActionCommands_RejectMalformedArgumentsWithoutOpeningASocket(t *testing.T) {
	t.Parallel()

	for _, testCase := range malformedActionArgv() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			socketPath := filepath.Join(shortSocketDir(t), "mimi.sock")
			accepted := listeningDaemon(t, socketPath)
			configPath := configWithSocket(t, socketPath)

			_, err := runCommand(t, actionArgv(configPath, testCase.argv)...)
			if err == nil {
				t.Fatalf("%v: expected an error", testCase.argv)
			}

			if accepted.Load() != 0 {
				t.Fatalf(
					"%v reached the daemon: %d connection(s) accepted",
					testCase.argv,
					accepted.Load(),
				)
			}

			err = (&cliState{configPath: configPath}).
				runAction(discardErrCommand(), action.Command{})
			if err != nil {
				t.Fatalf("routing a command over the same socket = %v, want nil", err)
			}

			if accepted.Load() != 1 {
				t.Fatalf(
					"the socket registers nothing at all: %d connection(s) accepted after routing one command",
					accepted.Load(),
				)
			}
		})
	}
}

// TestActionCommands_RejectMalformedArgumentsIdenticallyWithAndWithoutADaemon
// is the user-visible half of mimi#126: the same malformed argument used to
// read one way when a daemon was listening and another way when it was not,
// because only one of the two paths checked it. Validating as the command is
// built leaves one sentence for both.
func TestActionCommands_RejectMalformedArgumentsIdenticallyWithAndWithoutADaemon(t *testing.T) {
	t.Parallel()

	for _, testCase := range malformedActionArgv() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			liveSocket := filepath.Join(shortSocketDir(t), "mimi.sock")
			listeningDaemon(t, liveSocket)

			// Nothing ever listens here, so this run falls back to the direct
			// path — the other side of the behavior difference.
			deadSocket := filepath.Join(shortSocketDir(t), "mimi.sock")

			_, withDaemon := runCommand(
				t,
				actionArgv(configWithSocket(t, liveSocket), testCase.argv)...)
			if withDaemon == nil {
				t.Fatalf("%v with a daemon listening: expected an error", testCase.argv)
			}

			_, withoutDaemon := runCommand(
				t,
				actionArgv(configWithSocket(t, deadSocket), testCase.argv)...)
			if withoutDaemon == nil {
				t.Fatalf("%v with no daemon: expected an error", testCase.argv)
			}

			if withDaemon.Error() != withoutDaemon.Error() {
				t.Errorf(
					"%v reads differently depending on the daemon:\n with: %s\n without: %s",
					testCase.argv,
					withDaemon,
					withoutDaemon,
				)
			}
		})
	}
}

// spaceArgValidators pairs each action that takes a space argument with the
// Args validator its subcommand carries, so a case can be run against both
// without executing either — the validators reject before RunE, which is what
// keeps these tests off the real desktop.
func spaceArgValidators() map[action.Name]cobra.PositionalArgs {
	return map[action.Name]cobra.PositionalArgs{
		action.NameSpace:             buildSpaceCommand(&cliState{}).Args,
		action.NameMoveWindowToSpace: buildMoveWindowToSpaceCommand(&cliState{}).Args,
	}
}

// malformedSpaceArgs lists every way a space argument can be malformed: it is
// neither a positive integer nor one of the accepted keywords.
func malformedSpaceArgs() []struct {
	name string
	args []string
} {
	return []struct {
		name string
		args []string
	}{
		{name: "empty", args: []string{""}},
		{name: "whitespace only", args: []string{whitespaceOnlyArg}},
		{name: "non-numeric", args: []string{"foo"}},
		{name: "zero", args: []string{"0"}},
		{name: "negative", args: []string{"-1"}},
		{name: "no argument", args: nil},
		{name: "two arguments", args: []string{"1", "2"}},
	}
}

// TestSpaceArgValidation_SameWordingForBothActions pins mimi#124: one rule
// decides what a space argument is, so a malformed one reads the same for
// space and for move_window_to_space, differing only where the action's own
// name appears.
func TestSpaceArgValidation_SameWordingForBothActions(t *testing.T) {
	t.Parallel()

	validators := spaceArgValidators()

	for _, testCase := range malformedSpaceArgs() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			spaceErr := validators[action.NameSpace](nil, testCase.args)
			if spaceErr == nil {
				t.Fatalf("%s %v: expected an error", action.NameSpace, testCase.args)
			}

			moveErr := validators[action.NameMoveWindowToSpace](nil, testCase.args)
			if moveErr == nil {
				t.Fatalf("%s %v: expected an error", action.NameMoveWindowToSpace, testCase.args)
			}

			normalized := strings.ReplaceAll(
				moveErr.Error(),
				string(action.NameMoveWindowToSpace),
				string(action.NameSpace),
			)
			if normalized != spaceErr.Error() {
				t.Fatalf(
					"wording differs beyond the action name:\n space: %s\n  move: %s",
					spaceErr,
					moveErr,
				)
			}
		})
	}
}

// spaceArgv builds the command line that reaches a space action's Args layer
// with args as its positional arguments. A "--" goes in front of them so a
// negative number is read as the space argument it is, rather than as the
// flags cobra would otherwise take "-1" for.
func spaceArgv(name action.Name, args []string) []string {
	argv := make([]string, 0, len(args)+3)
	argv = append(argv, actionCommandName, string(name))

	if len(args) > 0 {
		argv = append(argv, "--")
		argv = append(argv, args...)
	}

	return argv
}

// TestSpaceArgValidation_RejectsBeforeRunE checks the Args layer still stops a
// malformed space argument before the action runs: the tree fails with the one
// rule's own wording and prints its usage, and RunE is never reached. That is
// what produces the usage output and the exit code, and delegating the rule
// must not change it.
func TestSpaceArgValidation_RejectsBeforeRunE(t *testing.T) {
	t.Parallel()

	for _, name := range []action.Name{action.NameSpace, action.NameMoveWindowToSpace} {
		t.Run(string(name), func(t *testing.T) {
			t.Parallel()

			for _, testCase := range malformedSpaceArgs() {
				t.Run(testCase.name, func(t *testing.T) {
					t.Parallel()

					_, wantErr := action.ParseSpaceArg(name, testCase.args)
					if wantErr == nil {
						t.Fatalf("ParseSpaceArg(%s, %v): expected an error", name, testCase.args)
					}

					assertRejectedBeforeRunE(
						t,
						[]string{actionCommandName, string(name)},
						spaceArgv(name, testCase.args),
						wantErr,
					)
				})
			}
		})
	}
}

// TestSpaceArgValidation_AcceptsEveryFormOfASpaceArgument covers the other
// half of the rule: a 1-based number and each accepted keyword pass the Args
// layer for both actions, so nothing here reaches the desktop.
func TestSpaceArgValidation_AcceptsEveryFormOfASpaceArgument(t *testing.T) {
	t.Parallel()

	accepted := []string{"1", "42", nextWord, "prev", "previous", "recent", " 2 "}
	validators := spaceArgValidators()

	for _, arg := range accepted {
		t.Run(arg, func(t *testing.T) {
			t.Parallel()

			for actionName, validate := range validators {
				err := validate(nil, []string{arg})
				if err != nil {
					t.Errorf("%s %q rejected: %v", actionName, arg, err)
				}
			}
		})
	}
}

// recordingDaemon answers every request on socketPath as a daemon would and
// hands each request it read to the channel it returns.
func recordingDaemon(t *testing.T, socketPath string) <-chan ipc.Request {
	t.Helper()

	lc := net.ListenConfig{}

	listener, err := lc.Listen(context.Background(), "unix", socketPath)
	if err != nil {
		t.Fatalf("listening on fake daemon socket: %v", err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	requests := make(chan ipc.Request, 1)

	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}

			var req ipc.Request

			line, _ := bufio.NewReader(conn).ReadBytes('\n')
			if json.Unmarshal(line, &req) == nil {
				requests <- req
			}

			_, _ = conn.Write([]byte("{\"ok\":true}\n"))
			_ = conn.Close()
		}
	}()

	return requests
}

// TestWindowActions_NumberReachesTheCommand pins that --number names the
// window each of these actions sends, in place of the frontmost.
func TestWindowActions_NumberReachesTheCommand(t *testing.T) {
	t.Parallel()

	cases := [][]string{
		{string(action.NameResizeWindow), "--width", "400"},
		{string(action.NameMoveWindowToSpace), "2"},
		{string(action.NameMoveWindowToDisplay), nextWord},
	}

	for _, argv := range cases {
		t.Run(argv[0], func(t *testing.T) {
			t.Parallel()

			socket := filepath.Join(shortSocketDir(t), "mimi.sock")
			requests := recordingDaemon(t, socket)

			argv := append(argv, "--number", "4242")

			_, err := runCommand(t, actionArgv(configWithSocket(t, socket), argv)...)
			if err != nil {
				t.Fatalf("%v: %v", argv, err)
			}

			req := <-requests
			if req.Command.Name != action.Name(argv[0]) || req.Command.Window.Number != 4242 {
				t.Fatalf("sent %s for window %d, want %s for window 4242",
					req.Command.Name, req.Command.Window.Number, argv[0])
			}
		})
	}
}

const (
	floatingWord = "floating"
	cycleFlag    = "--cycle"
)

// TestFocusWindow_WordReachesTheCommand pins what focus_window's word sends. An
// empty word cycles, because a hotkey may pass one.
func TestFocusWindow_WordReachesTheCommand(t *testing.T) {
	t.Parallel()

	cases := []struct {
		word  string
		flags []string
		want  action.FocusWindowArgs
	}{
		{"", nil, action.FocusWindowArgs{}},
		{nextWord, nil, action.FocusWindowArgs{}},
		{"prev", nil, action.FocusWindowArgs{Backward: true}},
		{"up", nil, action.FocusWindowArgs{Direction: "up"}},
		{floatingWord, nil, action.FocusWindowArgs{Floating: true}},
		{floatingWord, []string{cycleFlag}, action.FocusWindowArgs{Floating: true, Cycle: true}},
	}

	for _, test := range cases {
		t.Run(strings.Join(append(test.flags, "word", test.word), " "), func(t *testing.T) {
			t.Parallel()

			socket := filepath.Join(shortSocketDir(t), "mimi.sock")
			requests := recordingDaemon(t, socket)

			argv := append([]string{focusWindowCommandName, test.word}, test.flags...)

			_, err := runCommand(t, actionArgv(configWithSocket(t, socket), argv)...)
			if err != nil {
				t.Fatalf("focus_window %q error = %v", test.word, err)
			}

			got := (<-requests).Command.FocusWindow
			if got != test.want {
				t.Fatalf("focus_window %q sent %+v, want %+v", test.word, got, test.want)
			}
		})
	}
}

// TestFocusWindow_OldFlagsWorkUnlisted pins that the flags the words replaced
// still work in a hotkey, print no warning, and are not in the help.
func TestFocusWindow_OldFlagsWorkUnlisted(t *testing.T) {
	t.Parallel()

	help, err := runCommand(t, "action", focusWindowCommandName, "--help")
	if err != nil {
		t.Fatal(err)
	}

	olds := map[string]action.FocusWindowArgs{"--backward": {Backward: true}}
	for _, side := range sides() {
		olds["--"+side] = action.FocusWindowArgs{Direction: side}
	}

	for flag, want := range olds {
		if strings.Contains(help, flag) {
			t.Errorf("the help lists %s beside the word that replaced it", flag)
		}

		socket := filepath.Join(shortSocketDir(t), "mimi.sock")
		requests := recordingDaemon(t, socket)
		argv := []string{focusWindowCommandName, flag}

		out, err := runCommand(t, actionArgv(configWithSocket(t, socket), argv)...)
		if err != nil || out != "" {
			t.Fatalf("focus_window %s = %v, printed %q", flag, err, out)
		}

		if got := (<-requests).Command.FocusWindow; got != want {
			t.Errorf("focus_window %s sent %+v, want %+v", flag, got, want)
		}
	}
}

// TestFocusWindow_RefusesAWordItCannotFollow pins that an unknown word, or one
// that disagrees with a flag, is an error and is not ignored.
func TestFocusWindow_RefusesAWordItCannotFollow(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"lfet"},
		{"down", "--up"},
		{cycleFlag},
		{nextWord, cycleFlag},
		{floatingWord, "--down"},
	} {
		socket := filepath.Join(shortSocketDir(t), "mimi.sock")
		requests := recordingDaemon(t, socket)

		argv := append([]string{focusWindowCommandName}, args...)

		_, err := runCommand(t, actionArgv(configWithSocket(t, socket), argv)...)
		if err == nil {
			t.Errorf("focus_window %v was accepted", args)
		}

		if len(requests) != 0 {
			t.Errorf("focus_window %v still sent a command", args)
		}
	}
}

// TestResizeWindow_NeedsToKnowHow pins that the command with no preset and no
// flag fails before it reaches a window, also when --number names one.
func TestResizeWindow_NeedsToKnowHow(t *testing.T) {
	for _, flags := range [][]string{nil, {"--number", "4294967295"}, {"--verbose"}} {
		_, err := runCommand(t, append([]string{actionCommandName, "resize_window"}, flags...)...)
		if err == nil || !strings.Contains(err.Error(), "needs a preset") {
			t.Errorf("with %v = %v, want it to ask for a preset or a flag", flags, err)
		}
	}
}

// TestSaysHowToResize_CountsAnyFlagButTheWindow pins which flags are enough on
// their own. One set to false was given too.
func TestSaysHowToResize_CountsAnyFlagButTheWindow(t *testing.T) {
	t.Parallel()

	for arg, want := range map[string]bool{
		"--number=7":        false,
		"--width=800":       true,
		"--anchor=cc":       true,
		"--margin=false":    true,
		"--no-margin=false": true,
		"--cycle=false":     true,
	} {
		cmd := buildResizeWindowCommand(&cliState{})

		err := cmd.ParseFlags([]string{arg})
		if err != nil {
			t.Fatal(err)
		}

		if got := saysHowToResize(cmd); got != want {
			t.Errorf("%s says how to resize = %v, want %v", arg, got, want)
		}
	}
}
