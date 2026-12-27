package cmd

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// typoDistance is how many letters a mistyped command may be off by for mimi to
// suggest the right one.
const typoDistance = 2

// answerGroup makes cmd, which only holds other commands, answer a word that
// none of them has with an error that suggests one. missing is the error with
// no word at all, or "" to print the help.
func answerGroup(cmd *cobra.Command, missing string) {
	cmd.Args = cobra.ArbitraryArgs
	cmd.RunE = func(cobraCmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return unknownCommand(cobraCmd, args[0])
		}

		if missing == "" {
			return cobraCmd.Help()
		}

		// Usage is what names the commands to pick from.
		cobraCmd.SilenceUsage = false

		return derrors.New(derrors.CodeInvalidInput, missing)
	}
}

// flagError is err, which cobra found in cmd's flags. After a mistyped command
// name, the flags are meant for that command, so the name is the error.
func flagError(cmd *cobra.Command, err error) error {
	if words := cmd.Flags().Args(); cmd.HasSubCommands() && len(words) > 0 {
		cmd.SilenceUsage = true

		return unknownCommand(cmd, words[0])
	}

	return err
}

// unknownCommand is the error for word, which names no command of group.
func unknownCommand(group *cobra.Command, word string) error {
	hint := fmt.Sprintf("Run %s --help for the commands.", group.CommandPath())
	if likely := likelyCommands(group, word); len(likely) > 0 {
		hint = fmt.Sprintf("Did you mean %s?", strings.Join(likely, " or "))
	}

	return derrors.Newf(
		derrors.CodeInvalidInput,
		"%s has no command %q. %s",
		group.CommandPath(),
		word,
		hint,
	)
}

// likelyCommands is what word may have been meant for: a command of group
// spelled almost the same, or else one of another group with that name.
func likelyCommands(group *cobra.Command, word string) []string {
	var likely []string

	group.SuggestionsMinimumDistance = typoDistance
	for _, name := range group.SuggestionsFor(word) {
		likely = append(likely, group.CommandPath()+" "+name)
	}

	if len(likely) > 0 {
		return likely
	}

	name := strings.ReplaceAll(word, "-", "_")

	for _, other := range group.Root().Commands() {
		if other == group {
			continue
		}

		if slices.ContainsFunc(other.Commands(), func(leaf *cobra.Command) bool {
			return leaf.Name() == name && leaf.IsAvailableCommand()
		}) {
			likely = append(likely, other.CommandPath()+" "+name)
		}
	}

	return likely
}
