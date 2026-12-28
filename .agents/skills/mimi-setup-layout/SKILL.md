---
name: mimi-setup-layout
description: "Get a mimi user tiling, or change how they tile: put the example layouts on their machine even without a repo checkout, pick one that matches how they work, wire [tiling] in config.toml, and prove it with a preview before enabling. Also covers switching layouts, changing tiling options or which apps float, refreshing the examples after an upgrade without losing edits, and writing or editing a custom layout. Use when a mimi user asks to set up or change tiling, choose or switch a layout, or write their own."
---

# Setting up a mimi tiling layout

mimi does not tile. It runs the program named in `[tiling].layout` on every
window event, hands it the windows as JSON on stdin, and applies the frames
the program prints. The guide is `docs/TILING.md`, which does not ship with a
Homebrew install.

## Get the examples onto the machine

```bash
mimi tiling init
```

It copies the layouts of the installed version to `~/.config/mimi/tiling` and
prints the config lines. When files are already there it refuses, since the
user may have edited them. Do not pass `--force` without asking. See Refreshing
the examples below.

On an older mimi without the command, fetch the files at the installed version:

```bash
tag=$(mimi --version | sed -n '1s/^Mimi version //p')
case $tag in v*-*) tag=main ;; v*) ;; *) tag=main ;; esac
dest=~/.config/mimi/tiling
mkdir -p "$dest"
for f in rules.py monocle.py columns.py master-stack.py bsp.py stacked.py strip.py README.md; do
  curl -fsSL -o "$dest/$f" "https://raw.githubusercontent.com/y3owk1n/mimi/$tag/examples/tiling/$f"
done
chmod +x "$dest"/*.py
```

On Nix the user can also run the layouts from the store, see the Tiling on Nix
section of `docs/INSTALLATION.md`.

Every layout imports `rules.py`
from its own directory. The shipped layouts need only `python3`, which the
Xcode Command Line Tools provide. Check `python3 --version` runs. A layout
of the user's own can be in any language, see Writing a custom layout.

Fetch `docs/TILING.md` at the installed tag for anything `man mimi-tiling` does
not answer. The man page covers the commands but not the contract.

## Pick a layout

Ask how they work, then map it. The README in the examples directory and
the table in the guide describe each in full. In short:

| They want | Layout |
| --- | --- |
| One window at a time, full screen, switch by focus | `monocle.py` |
| Equal columns, nothing to learn | `columns.py` |
| One big window plus a side stack, as dwm or yabai's default | `master-stack.py` |
| Splits that follow where focus is, as Hyprland | `bsp.py` |
| Columns where several windows can share one slot, as yabai stacks | `stacked.py` |
| A strip wider than the screen that scrolls with focus, as niri | `strip.py` |

`stacked.py` shows a tab for each window unless `[tiling.stackbar]` is off.
`columns.py` is the one to copy when they want to write their own.

Ask which apps they never want tiled and write one `[[tiling.rules]]`
entry per app in config.toml with `manage = false`, matching on
`bundle_id`. A rule can also match on size with `narrower_than` and
`shorter_than`. The default config carries commented entries to start
from.

## Wire it

1. Set these in `config.toml`, or create it with `mimi config init` first. The
   default config has a `[tiling]` section already, so change the lines there.
   mimi refuses a config with two.

   ```toml
   [tiling]
   enabled = false
   layout = "~/.config/mimi/tiling/bsp.py"
   ```

   Leave `enabled` off until the preview looks right. `layout` is a
   command line run through `settings.hook_shell`, so arguments work:
   `master-stack.py 0.6`. Do not pass a gap, mimi supplies it from
   `tiling.gap` or the macOS tiled-window margin.

2. `mimi config validate`.

3. **Preview before enabling.** This runs the layout once against the
   real desktop and prints what it would apply, touching nothing:

   ```bash
   mimi tiling preview | jq
   ```

   When the layout exits non-zero, preview prints `layout failed` and the
   layout's stderr. `[]` with windows open means no display got an input.
   Either `[[tiling.rules]]` kept every window out, the space is full screen,
   or no layout covers it. An entry with empty `frames` means the layout ran and
   placed nothing. `mimi tiling preview --input` prints what the layout would
   receive, as an array with one entry per display. Feed one entry to the
   layout by hand to see its full output:

   ```bash
   mimi tiling preview --input | jq -c '.[0]' | ~/.config/mimi/tiling/bsp.py
   ```

4. Set `enabled = true` and save. The whole `[tiling]` section reloads on
   save when the daemon runs, so nothing to restart. Without a daemon,
   `mimi start`. Tiling needs Accessibility, check `mimi status`.

5. Confirm windows moved. Open one more and confirm it was placed. To back
   out, `enabled = false` and save. Windows stay where they are.

## Hotkeys

Layouts answer named commands, and a hotkey tool such as skhd or Hammerspoon
binds a key to `mimi tiling cmd <name> [args]`. A name the layout does not
handle runs a pass that changes nothing, so check it against the layout
file. Without a daemon, `mimi tiling cmd` runs the layout with a null state,
enough to try a command but it forgets the result. `mimi tiling state` shows
what the daemon holds per space, and `mimi tiling reset` starts the layout
over when its state is wrong. A reset also forgets every minimum window size
the daemon has learned, which it learns again as windows refuse smaller
frames.

## Changing an existing setup

**Trying another layout.** `mimi tiling layout stacked` switches the space in
front, and so does **Layout** in the menu bar menu. The config stays as it is,
and `mimi tiling layout default` goes back. An older mimi has no such command.

**Switching layouts for good.** Change `layout` in `[tiling]` and save. The daemon
runs the new layout on the next pass without a restart. mimi keeps state
per layout, so the new layout starts each space from a null state, and
switching back finds the old layout's state again. Nothing needs resetting
between layouts. Run `mimi tiling relayout` to lay the desktop out now.

**Changing options.** Gap, animation, drop zone, stackbar, drag behaviour,
and layout mode are keys under `[tiling]`, all reloadable on save. Edit
the key, run `mimi config validate`, and save. The `[tiling]` section of
`docs/CONFIGURATION.md` lists every key with its default.

**Changing which windows float.** Add or remove `[[tiling.rules]]` entries
in config.toml and save. The daemon reloads them, and every layout sees
the change on its next run.

**Refreshing the examples.** After a mimi upgrade, the examples at the new
tag may read input fields the old ones did not. Never overwrite the user's copy,
since they may have edited `rules.py` or a layout. Write the new set to
a fresh directory, then diff:

```bash
mimi tiling init --dir /path/to/fresh/tiling
diff -r ~/.config/mimi/tiling /path/to/fresh/tiling
```

Replace the files the user never changed. For a file they changed, show
them the diff and apply only what they choose. Run `mimi tiling preview`
before enabling anything.

**Editing a custom layout.** Keep the state keys the layout already
writes, so the state a running daemon holds stays valid, and run the
layout by hand against `mimi tiling preview --input` after every change.
Then run `mimi config reload`, since a resident layout keeps running the old
file until then.
If the state shape had to change, run `mimi tiling reset --all`.

## Writing a custom layout

Ask which language they want first. Any language works, and the guide's
Use another language section says what to weigh. In Python, start from
`columns.py` and keep `rules.py` beside it. In any other language,
implement the contract directly, since the helpers are Python. The guide's
Writing your own layout section has a complete layout and the helpers, and
`docs/LAYOUT_CONTRACT.md` has every field. Fetch both, do not work from memory.
Two things the guide leaves to the reader:

- `mimi tiling preview --input` prints a real input per display, so a
  layout can be run by hand against the actual desktop, as in step 3 above.
- A Python layout built on `serve()` lays the desktop out once when run
  with no stdin, which is the fastest test loop while writing one. In any
  other language, pipe one entry of `--input` into it as in step 3 above.

Keep `enabled` off until the preview frames look right.
