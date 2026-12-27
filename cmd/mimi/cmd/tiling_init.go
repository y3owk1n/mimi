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
	"github.com/y3owk1n/mimi/internal/shellexec"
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
and leaves any other file alone. It refuses to replace a file that is a symlink
or is in a symlinked directory. To compare a newer version with your copy, write
it somewhere else with --dir and use diff -r.

The layouts need python3, which the Xcode Command Line Tools have.

Examples:
  mimi tiling init
  mimi tiling init --dir /tmp/mimi-layouts`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			if dir == "" {
				dir = filepath.Join(filepath.Dir(state.configPath), layoutsDir)
			}

			// The printed config has to work from any directory.
			target, err := filepath.Abs(paths.ExpandHome(dir))
			if err != nil {
				return derrors.Wrapf(err, derrors.CodeConfigIOFailed, "resolving %s", dir)
			}

			names, err := copyLayouts(target, force)
			if err != nil {
				return err
			}

			cobraCmd.Printf("Wrote %d files to %s\n\n", len(names), target)

			// TOML refuses a second [tiling], and the default config has one.
			if hasTilingSection(state.configPath) {
				cobraCmd.Printf("To tile, set these under [tiling] in %s:\n\n", state.configPath)
			} else {
				cobraCmd.Printf("To tile, put this in %s:\n\n  [tiling]\n", state.configPath)
			}

			cobraCmd.Printf("  enabled = true\n  layout = %q\n\n",
				shellexec.Quote(filepath.Join(target, "bsp.py")))
			cobraCmd.Printf("Layouts to choose from: %s\n", strings.Join(layoutsIn(names), ", "))
			cobraCmd.Printf("%s says what each does.\n", filepath.Join(target, "README.md"))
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

// hasTilingSection reports whether the config at path has a [tiling] section.
func hasTilingSection(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}

	for line := range strings.Lines(string(data)) {
		if strings.HasPrefix(strings.ReplaceAll(line, " ", ""), "[tiling]") {
			return true
		}
	}

	return false
}

// copyLayouts writes the example layouts to dir and returns their names.
func copyLayouts(dir string, force bool) ([]string, error) {
	entries, err := fs.ReadDir(examples.Layouts, layoutsDir)
	if err != nil {
		return nil, derrors.Wrapf(err, derrors.CodeInternal, "reading the example layouts")
	}

	// A dotfiles manager may link the directory, the files, or both.
	linkedDir := isSymlink(dir)
	names := make([]string, 0, len(entries))

	for _, entry := range entries {
		names = append(names, entry.Name())

		// Looked at before anything is written, so a refusal changes nothing.
		path := filepath.Join(dir, entry.Name())
		_, err = os.Lstat(path)

		switch {
		case err == nil && (linkedDir || isSymlink(path)):
			return nil, derrors.Newf(
				derrors.CodeInvalidInput,
				"%s is there through a symlink, and mimi does not replace what a symlink points to, pass --dir to write the layouts somewhere else",
				path,
			)
		case err == nil && !force:
			return nil, derrors.Newf(
				derrors.CodeInvalidInput,
				"%s already exists in %s, pass --force to replace the example files there or --dir to write them somewhere else",
				entry.Name(),
				dir,
			)
		case err != nil && !errors.Is(err, fs.ErrNotExist):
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

		path := filepath.Join(dir, name)

		err = os.WriteFile(path, data, mode)
		if err == nil {
			// WriteFile keeps the mode of a file that is there.
			err = os.Chmod(path, mode)
		}

		if err != nil {
			return nil, derrors.Wrapf(err, derrors.CodeConfigIOFailed, "writing %s", name)
		}
	}

	return names, nil
}

func isSymlink(path string) bool {
	info, err := os.Lstat(path)

	return err == nil && info.Mode()&fs.ModeSymlink != 0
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
