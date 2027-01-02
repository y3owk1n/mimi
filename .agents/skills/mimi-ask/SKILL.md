---
name: mimi-ask
description: "Answer what mimi can do, which command or config key does it, or which mimi skill to use, from the help and docs of the installed version. Use when a mimi user asks how to do something or what a command, key, or hook means."
---

# Answering questions about mimi

mimi is a macOS window and space tool. It has a CLI for actions and queries, and
a daemon for hooks, borders, tiling, and the menu bar item. Commands and keys
change between releases, so read the answer from the installed version and name
the page it came from.

## Where the answer is

Look in this order:

1. `mimi --help`, then `mimi <command> --help`, for flags and accepted values.
2. `man mimi-<command>`, such as `man mimi-action-resize_window`. `apropos mimi`
   lists the pages. A source build has them only after `just genman`.
3. The user's own state: `mimi status`, `mimi config dump` for the config with
   its defaults, and `mimi query space`, `windows`, or `displays`.
4. The docs of the installed version, for what the help leaves out:

   ```bash
   tag=$(mimi --version | sed -nE '1s/^Mimi version (v[0-9.]+)$/\1/p')
   curl -fsSL "https://raw.githubusercontent.com/y3owk1n/mimi/${tag:-main}/docs/CLI.md"
   ```

   | Doc | Has |
   | --- | --- |
   | `CLI.md` | Every command and flag |
   | `CONFIGURATION.md` | Every key and hook |
   | `TILING.md` | Layouts and their commands |
   | `LAYOUT_CONTRACT.md` | Every field a layout reads and prints |
   | `HOW_IT_FITS.md` | What happens when several parts are on. Older releases lack it |
   | `INSTALLATION.md` | Install methods, updates, and the login service |

## Which command or skill

| Ask | Answer with |
| --- | --- |
| Switch space, move a window to a space or display | `mimi action space`, `move_window_to_space`, `move_window_to_display` |
| Focus a window by direction, app, or cycle | `mimi action focus_window`, `focus_app` |
| Show or hide an app on every space with one key | `mimi action toggle_app` |
| Resize or place one window | `mimi action resize_window` |
| Place several windows, once or from a script | `mimi-arrange` |
| Read the desktop as JSON | `mimi query` |
| Hooks, borders, the menu bar item, running at login | `mimi-setup-config` |
| Tiling, layouts, and their hotkeys | `mimi-setup-layout` |
| Something fails or does nothing | `mimi-troubleshoot` |
| Report a bug or request a feature | `mimi-file-issue` |

## What users often do not know

- **The daemon is optional.** `mimi action` and `mimi query` work without it.
  Hooks, borders, tiling, and the menu bar item need it.
- **mimi has no hotkeys.** They bind its commands in skhd, Hammerspoon, or
  another hotkey tool.
- **mimi tiles only with a layout program** that the config names. It comes
  with examples to copy.
- **Accessibility is the only permission it asks for**, and macOS grants it to
  the CLI and the daemon separately.

## Completion

Done when the answer names a command, key, or skill that you saw in the help or
docs of the installed version, and says which page has the rest.
