package cmd

import (
	"fmt"
	"os"
	"os/signal"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/logging"
	"github.com/y3owk1n/mimi/internal/native"
)

var (
	// Version is set via ldflags at build time.
	Version = "dev"
	// GitCommit is set via ldflags at build time.
	GitCommit = "unknown"
	// BuildDate is set via ldflags at build time.
	BuildDate = "unknown"
)

// RootCmd is the root cobra command for the mimi CLI.
var RootCmd = newRootCmd()

// newRootCmd builds a complete mimi command tree.
//
// Every tree owns its flag state, so two trees never share a config path and a
// test can drive one without leaking into the next.
func newRootCmd() *cobra.Command {
	return newRootCmdWith(&cliState{})
}

// newRootCmdWith builds the command tree around state, which lets a test give
// the commands a desktop of its own.
func newRootCmdWith(state *cliState) *cobra.Command {
	root := &cobra.Command{
		Use:   "mimi",
		Short: "macOS window and space utility",
		Long: `mimi moves windows, switches spaces and tiles your desktop, without disabling
SIP.

"mimi action" and "mimi query" work on their own. Tiling as windows open and
close, hooks, borders and the menu bar need the daemon, which "mimi start" runs
and "mimi services install" starts at login.

New here? Run "mimi config init", then "mimi doctor" to see what is missing.`,
		Version: Version,
		// Cobra runs the nearest persistent pre-run it finds walking up from the
		// command that executes, so resolving here covers every command in the
		// tree — including leaves under a parent that has no RunE of its own.
		PersistentPreRun: func(cobraCmd *cobra.Command, _ []string) {
			state.resolveConfigPath()

			// The daemon installs its own loggers over these when mimi start
			// runs it.
			if state.verbose {
				logger := logging.NewVerbose()
				native.SetLogger(logger.Named("native"))
				action.SetLogger(logger.Named("action"))
			}

			// Silencing usage here rather than on the root command is what
			// keeps usage for the errors it answers. Cobra parses flags and
			// validates arguments before it reaches any persistent pre-run, so
			// a bad flag or a rejected argument still prints usage; by the time
			// this runs the command line was understood, and anything that
			// fails from here on is a runtime failure whose message should not
			// be buried under a list of flags.
			cobraCmd.SilenceUsage = true

			// Cobra's Print methods write to stderr unless a command has an
			// output of its own, and every command prints its result with
			// them. Setting stdout here rather than on the root keeps the
			// usage for a bad command line on stderr, next to its error.
			cobraCmd.SetOut(cobraCmd.OutOrStdout())
		},
	}

	root.SetVersionTemplate(
		fmt.Sprintf(
			"Mimi version %s\nGit commit: %s\nBuild date: %s\n",
			Version,
			GitCommit,
			BuildDate,
		),
	)

	root.PersistentFlags().StringVarP(&state.configPath, "config", "c", "",
		"path to config file")
	_ = root.MarkPersistentFlagFilename("config", "toml")
	root.PersistentFlags().BoolVarP(&state.verbose, "verbose", "v", false,
		"print debug logs on stderr, and run actions here rather than in the daemon so theirs show")

	// No command takes a file but in a flag, and those say so.
	root.CompletionOptions.SetDefaultShellCompDirective(cobra.ShellCompDirectiveNoFileComp)

	answerGroup(root, "")
	root.SetFlagErrorFunc(flagError)

	root.AddCommand(newStartCmd(state))
	root.AddCommand(newStopCmd(state))
	root.AddCommand(newStatusCmd(state))
	root.AddCommand(newDoctorCmd(state))
	root.AddCommand(newHooksCmd(state))
	root.AddCommand(newConfigCmd(state))
	root.AddCommand(newServicesCmd(state))
	root.AddCommand(newActionCmd(state))
	root.AddCommand(newQueryCmd(state))
	root.AddCommand(newTilingCmd(state))

	listUnder(root, "Windows and spaces", "action", "query", "tiling")
	listUnder(root, "The daemon", "start", "stop", "status", "services")
	listUnder(root, "Set up and fix", "config", "hooks", "doctor")

	return root
}

// Execute runs the root command under a context the user's interrupt cancels,
// and returns any error.
//
// Watching SIGINT here is what takes Go's default response to it away —
// terminating the process — from every command at once, which is why the
// second interrupt ends the process instead. What each command does with the
// first one is recorded, command by command, in the audit in
// interrupt_audit_test.go.
//
// Only SIGINT is watched. SIGTERM keeps Go's default, which is what it has
// always had here: nothing in the CLI is written to be shut down politely by a
// supervisor, and taking a killing signal away from one would be the change
// this makes to Ctrl-C without the second stage that pays for it.
func Execute() error {
	signals := make(chan os.Signal, interruptBufferSize)

	signal.Notify(signals, os.Interrupt)
	defer signal.Stop(signals)

	return runUnderInterrupts(RootCmd, signals, exitProcess)
}
