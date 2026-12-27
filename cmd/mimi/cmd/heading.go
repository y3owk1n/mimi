package cmd

import (
	"slices"

	"github.com/spf13/cobra"
)

// listUnder puts the commands of cmd that names has under a heading of their
// own in its help.
func listUnder(cmd *cobra.Command, heading string, names ...string) {
	cmd.AddGroup(&cobra.Group{ID: heading, Title: heading + ":"})

	for _, child := range cmd.Commands() {
		if slices.Contains(names, child.Name()) {
			child.GroupID = heading
		}
	}
}
