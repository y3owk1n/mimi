---
name: mimi-ask
description: "Answer a mimi user's question about what mimi does, which command or config key does a thing, or what to do next, from the man pages and help on their install rather than from memory. Routes setup work to mimi-setup-config and mimi-setup-layout. Use when a mimi user asks what mimi can do, how to do something with it, which command to run, or which skill to use."
---

# Answering questions about mimi

mimi is a macOS window and space tool. It has a CLI for immediate actions,
a daemon that runs shell hooks on app, window, and space events, and a
tiling engine that runs a layout program the user chooses. Every answer
about it should come from the installed version, since commands and keys
change between releases.

## What every install has

Check these before anything remote. Homebrew, Nix, and oku also ship the
man pages. A source build has them only after `just genman`, in `build/man`.

- `mimi --help`, then `mimi <command> --help`. The help text lists the
  flags and accepted values of the installed version.
- `man mimi`, and one page per subcommand such as `man mimi-action-resize_window`
  and `man mimi-tiling-cmd`. `apropos mimi` lists them.
- `mimi status` for whether the daemon runs and whether it holds Accessibility.
- `mimi config dump` for the config in force, defaults filled in.
- `mimi query space`, `window`, `windows`, `displays`, and `margins` for
  the current spaces, windows, and displays as JSON.

For anything the help does not cover, fetch the doc at the installed
version:

```bash
tag=$(mimi --version | sed -n '1s/^Mimi version //p')
case $tag in v*-*) tag=main ;; v*) ;; *) tag=main ;; esac
curl -fsSL "https://raw.githubusercontent.com/y3owk1n/mimi/$tag/docs/CLI.md"
```

A release build prints its tag, such as `v0.21.0`. Any other build maps to
`main`. A build from a checkout prints `v0.20.3-47-g1a2b3c4`, maybe with
`-dirty`, and the Nix source package and oku's main channel print a name
with a commit hash.

The docs are `CLI.md` for every command and flag, `CONFIGURATION.md` for
every key and hook, `TILING.md` for layouts, `LAYOUT_CONTRACT.md` for every
field a layout reads and prints, `HOW_IT_FITS.md` for what happens when
several parts are on, `TROUBLESHOOTING.md` when
something does not work, and `INSTALLATION.md` for install methods and the
launchd service.

## What mimi does

| Ask | Answer with |
| --- | --- |
| Switch space, move a window to a space or display | `mimi action space`, `move_window_to_space`, `move_window_to_display` |
| Focus a window by direction, app, or cycle | `mimi action focus_window`, `focus_app` |
| Resize or place a window by preset or size | `mimi action resize_window` |
| Apply frames from any program | `mimi action apply_frames` |
| Read the desktop as JSON | `mimi query ...` |
| Run a command when an app, window, or space changes | `[hooks]` in config, see `mimi-setup-config` |
| Draw a border around the focused window | `[border]` in config, see `mimi-setup-config` |
| Tile windows | `[tiling]` plus a layout program, see `mimi-setup-layout` |
| Try another layout on this space | `mimi tiling layout` |
| Show the active space number in the menu bar | `[systray]` in config, see `mimi-setup-config` |
| Run mimi at login | `mimi services install`, see `mimi-setup-config` |

Three things a user often does not know:

- **The daemon is optional.** Every `mimi action` works from the CLI
  alone. The daemon adds hooks, borders, tiling, and the menu bar item
  with the active space number. While it runs, the CLI sends actions over
  its socket, which is faster than starting each one from scratch.
- **mimi ships no layout.** Tiling means naming a program in config. The
  repo has six to copy, and `mimi-setup-layout` fetches them without a checkout.
- **Accessibility is the only permission mimi asks for.** Actions,
  window hooks, borders, and tiling all need it. `mimi status` says
  whether it is granted.

## Routing

- Config, hooks, borders, systray, or service work goes to `mimi-setup-config`.
- Tiling, layouts, and hotkeys for layout commands go to `mimi-setup-layout`.
- A question with a one-command answer gets the command and the help page
  that documents it.
- When something does not work, run `mimi status`, then fetch the
  Troubleshooting doc as above, before guessing at a cause.
- A bug or a missing feature goes to a GitHub issue on `y3owk1n/mimi`.
  Blank issues are disabled, so use the issue forms.

Do not answer flags or key names from memory. Run `--help` or read the man
page first.
