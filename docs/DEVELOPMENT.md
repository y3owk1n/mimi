# Development guide

Set up a checkout, then build, run, and test mimi. [Contributing](../CONTRIBUTING.md) has the steps for a pull request, and [Architecture](ARCHITECTURE.md) says how the code is laid out.

- [Set up](#set-up)
- [Commands](#commands)
- [Run your build](#run-your-build)
- [Add a CLI command](#add-a-cli-command)
- [Native code](#native-code)
- [Testing](#testing)

---

## Set up

You need macOS and the Xcode Command Line Tools:

```bash
xcode-select --install
```

[oku](https://github.com/y3owk1n/oku) installs every other tool at the version that CI uses:

```bash
git clone https://github.com/y3owk1n/mimi.git
cd mimi
oku sync && oku allow
just build
```

Without oku, install Go 1.27 or later, then the rest with Homebrew:

```bash
brew install just golangci-lint clang-format
```

---

## Commands

```bash
just build          # build bin/mimi
just fmt            # format Go and Objective-C
just fmt-check      # check the Objective-C format
just lint           # golangci-lint
just vet            # go vet, untagged and -tags=integration
just test           # unit and integration tiers, each test once
just test-unit      # unit tier only
just test-race      # both tiers under the race detector
just bundle         # build build/Mimi.app
just genman         # generate the man pages
```

`just --list` prints them all.

---

## Run your build

1. Stop the mimi you have installed, so that two do not place the same windows. Use `mimi services stop` for a login service, or `mimi stop`.
2. Start yours with debug logs on the terminal:

   ```bash
   just build
   ./bin/mimi start -v
   ```

3. In another terminal, run your build's commands, such as `./bin/mimi status`. The `mimi` on your `PATH` is another build. Your daemon may reject its actions, and they then run without the daemon.

macOS grants Accessibility to each build. When a rebuild loses it, remove `bin/mimi` from the list in System Settings and add it again.

To leave your own config alone, give both commands another one with `--config`. Set its `socket_file` and `pid_file` to other paths.

---

## Add a CLI command

1. Create `cmd/mimi/cmd/<name>.go` with a constructor that returns a Cobra command using `RunE`.
2. Register it with `AddCommand` in its parent. The parent is `newRootCmd` in `root.go` for a top-level command, and `newActionCmd` in `action.go` for an action.
3. Put the logic in `internal/`.
4. Document it in [CLI.md](CLI.md).

---

## Native code

Objective-C and CGO live in three packages only:

- `internal/native/` has the window and space actions, the observers, and the drawing of borders, the drop zone, and tab bars.
- `internal/systray/` has the menu bar menu.
- `internal/permissions/` has the Accessibility check and alert.

`just fmt` formats it. [Objective-C guidelines](go/OBJECTIVE_C.md) has the rules.

---

## Testing

```bash
just test-unit          # needs no Accessibility
just test-integration   # every test, the ones that drive the desktop too
```

Stop your own daemon before the integration tier. A test that drives the desktop skips on a machine that cannot run it. [Testing patterns](testing/TESTING_PATTERNS.md) says what goes in which tier and how to write a test.

### On a clean Mac

The checks in `test/desktop` use mimi on a macOS desktop in a virtual machine. They leave your own windows, spaces, and daemon alone. [niwa](https://github.com/y3owk1n/niwa) resets the machine before each check. It needs a Mac with Apple silicon and macOS 27, and CI does not run it.

```bash
cd test/desktop && niwa check
```

The first run downloads macOS and builds the machine, which takes a while.

| Check | What it does |
| --- | --- |
| `windows` | Puts a window in each half of the display, maximizes it, and runs `maximize_window` again |
| `spaces` | Switches to a second space and back with `recent`, and moves a window there |
| `hooks` | Brings an app to the front and switches the space. A hook must run for each |
| `tiling` | Tiles three windows with `examples/tiling/columns.py`, then closes one |
