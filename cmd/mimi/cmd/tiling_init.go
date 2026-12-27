package cmd

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/mimi/examples"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/paths"
)

// layoutsDir is the directory inside examples.Layouts, and the name of the
// copy beside the config.
const layoutsDir = "tiling"

func buildTilingInitCommand(state *cliState) *cobra.Command {
	var (
		dir   string
		force bool
	)

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Copy the example layouts, for you to use and change",
		Long: `Copy the example layouts of this mimi version to a tiling directory beside the
config (default: ~/.config/mimi/tiling), and print the config lines that turn
one on. The copies are yours to change. mimi never writes to them again.

It refuses when one of the files is already there. --force replaces those files
and leaves any other file alone. To compare a newer version with your copy,
write it somewhere else with --dir and use diff -r.

The layouts need python3, which the Xcode Command Line Tools have.

Examples:
  mimi tiling init
  mimi tiling init --dir /tmp/mimi-layouts`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			if dir == "" {
				dir = filepath.Join(filepath.Dir(state.configPath), layoutsDir)
			}

			dir = paths.ExpandHome(dir)

			names, err := copyLayouts(dir, force)
			if err != nil {
				return err
			}

			cobraCmd.Printf("Wrote %d files to %s\n\n", len(names), dir)
			cobraCmd.Printf("To tile, put this in %s:\n\n", state.configPath)
			cobraCmd.Printf("  [tiling]\n  enabled = true\n  layout = %q\n\n",
				filepath.Join(dir, "bsp.py"))
			cobraCmd.Printf("Layouts to choose from: %s\n", strings.Join(layoutsIn(names), ", "))
			cobraCmd.Printf("%s says what each does.\n", filepath.Join(dir, "README.md"))
			cobraCmd.Println(
				"mimi tiling preview shows what a layout would do, before you enable it.",
			)

			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", "", "Write the layouts to this directory")
	cmd.Flags().BoolVar(&force, "force", false, "Replace the layouts that are already there")

	return cmd
}

// copyLayouts writes the example layouts to dir and returns their names.
func copyLayouts(dir string, force bool) ([]string, error) {
	entries, err := fs.ReadDir(examples.Layouts, layoutsDir)
	if err != nil {
		return nil, derrors.Wrapf(err, derrors.CodeInternal, "reading the example layouts")
	}

	names := make([]string, 0, len(entries))

	for _, entry := range entries {
		names = append(names, entry.Name())

		if force {
			continue
		}

		// Looked at before anything is written, so a refusal changes nothing.
		_, err = os.Lstat(filepath.Join(dir, entry.Name()))
		if err == nil {
			return nil, derrors.Newf(
				derrors.CodeInvalidInput,
				"%s already exists in %s, pass --force to replace the example files there or --dir to write them somewhere else",
				entry.Name(),
				dir,
			)
		}

		if !errors.Is(err, fs.ErrNotExist) {
			return nil, derrors.Wrapf(
				err,
				derrors.CodeConfigIOFailed,
				"looking for %s",
				entry.Name(),
			)
		}
	}

	err = os.MkdirAll(dir, 0o755) //nolint:mnd
	if err != nil {
		return nil, derrors.Wrapf(err, derrors.CodeConfigIOFailed, "creating %s", dir)
	}

	for _, name := range names {
		data, err := examples.Layouts.ReadFile(layoutsDir + "/" + name)
		if err != nil {
			return nil, derrors.Wrapf(err, derrors.CodeInternal, "reading %s", name)
		}

		mode := fs.FileMode(0o644) //nolint:mnd
		if strings.HasSuffix(name, ".py") {
			mode = 0o755
		}

		err = os.WriteFile(filepath.Join(dir, name), data, mode)
		if err != nil {
			return nil, derrors.Wrapf(err, derrors.CodeConfigIOFailed, "writing %s", name)
		}
	}

	return names, nil
}

// layoutsIn is the names of the layouts among the example files.
func layoutsIn(names []string) []string {
	var layouts []string

	for _, name := range names {
		if strings.HasSuffix(name, ".py") && name != "rules.py" {
			layouts = append(layouts, name)
		}
	}

	return layouts
}
