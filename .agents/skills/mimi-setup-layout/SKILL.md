---
name: mimi-setup-layout
description: "Set up or change mimi tiling: install the example layouts, pick one, wire [tiling], preview it, and bind its hotkeys, or write a custom layout. Use when a mimi user asks to tile windows, switch layouts, choose which apps float, or write or update a layout."
---

# Setting up a mimi tiling layout

mimi runs the program that `[tiling].layout` names on window events, gives it
the windows as JSON on stdin, and applies the frames it prints. The user needs a
layout program, a config that names it, and a preview before it is on.

`man mimi-tiling` covers the commands. For the rest, fetch the guide of the
installed version:

```bash
tag=$(mimi --version | sed -nE '1s/^Mimi version (v[0-9.]+)$/\1/p')
curl -fsSL "https://raw.githubusercontent.com/y3owk1n/mimi/${tag:-main}/docs/TILING.md"
```

## Set up tiling

1. **Install the examples.**

   ```bash
   mimi tiling init
   ```

   It copies the layouts to `~/.config/mimi/tiling` and prints the config lines.
   It refuses when files are there, since the user may have edited them. Go to
   Refresh the examples then.

   When the install has no such command, fetch the files with `$tag` from above:

   ```bash
   dest=~/.config/mimi/tiling
   mkdir -p "$dest"
   for f in rules.py monocle.py columns.py master-stack.py bsp.py stacked.py strip.py README.md; do
     curl -fsSL -o "$dest/$f" "https://raw.githubusercontent.com/y3owk1n/mimi/${tag:-main}/examples/tiling/$f"
   done
   chmod +x "$dest"/*.py
   ```

   Every layout imports `rules.py` from its own directory. They need `python3`,
   which the Xcode Command Line Tools have, so check that `python3 --version`
   runs.

2. **Pick a layout.** Ask how the user works:

   | They want | Layout |
   | --- | --- |
   | One window at a time, filling the display | `monocle.py` |
   | Equal columns, nothing to learn | `columns.py` |
   | One big window and a side stack, as in dwm | `master-stack.py` |
   | Splits that follow the focus, as in Hyprland | `bsp.py` |
   | Columns where several windows share a slot as tabs | `stacked.py` |
   | A strip wider than the screen that scrolls, as in niri | `strip.py` |

3. **Name it in the config**, with tiling still off. The default config has a
   `[tiling]` section already, and mimi refuses a second one.

   ```toml
   [tiling]
   enabled = false
   layout = "~/.config/mimi/tiling/bsp.py"
   ```

   `layout` is a command line, so arguments work, as in `master-stack.py 0.6`.
   The gap comes from `tiling.gap`, or from the macOS margin without it.
   On a wide display, `tiling.single_max_width` limits a window tiled alone,
   when `mimi config validate` accepts the key.

4. **Choose what floats.** Ask which apps to leave alone, and write one
   `[[tiling.rules]]` entry for each, with `bundle_id` and `manage = false`.
   `narrower_than` and `shorter_than` match by size.

5. **Preview.** Run `mimi config validate`, then:

   ```bash
   mimi tiling preview | jq
   ```

   No window moves. Read the output as:

   - `layout failed`: the layout's own error follows.
   - `[]` with windows open: no display got an input. A rule kept every window
     out, the space is full screen, or no layout covers it.
   - Empty `frames`: the layout ran and placed nothing.

   `mimi tiling preview --input` prints what the layout gets, one entry for each
   display. Pipe one into the layout to see its whole output:

   ```bash
   mimi tiling preview --input | jq -c '.[0]' | ~/.config/mimi/tiling/bsp.py
   ```

6. **Turn it on.** Tell the user that their windows will move, set
   `enabled = true`, and save. The daemon reloads it. Run `mimi start` when none
   runs. `enabled = false` backs out and leaves the windows where they are.

7. **Offer hotkeys.** mimi has none, so bind its commands in skhd, Hammerspoon,
   or another tool. `mimi action focus_window left` and `move_window left` work
   on tiled windows and others. Check `mimi action focus_window --help` first. An
   older mimi takes `--left` instead of `left` and has no `move_window`, so bind
   `mimi tiling cmd focus left` and `mimi tiling cmd move left` there, when the
   layout has them. Everything else of a layout is `mimi tiling cmd <name>`, and
   the comment at the top of its file lists the names.

## Change an existing setup

**Try another layout.** `mimi tiling layout stacked` switches the space in
front until the user logs out, and `mimi tiling layout default` goes back. In
v0.24.0 and earlier, the switch ends when the daemon restarts. An older mimi has
no such command.

**Switch for good.** Change `layout` and save. mimi keeps the state of each
layout apart, so there is nothing to reset.

**Change an option or a rule.** Every key under `[tiling]` applies on save. The
Tiling section of `docs/CONFIGURATION.md` lists them.

**Refresh the examples.** An update of mimi leaves the user's copies as they
are. Write the new set beside them and compare:

```bash
mimi tiling init --dir /path/to/fresh/tiling
diff -r ~/.config/mimi/tiling /path/to/fresh/tiling
```

An older mimi has no `init`. There, fetch the files as in step 1, with `dest` set
to the fresh directory.

Replace the files the user never changed. For one they changed, show the diff
and apply what they choose. Preview before you turn anything on.

**Edit a layout.** Keep the keys it writes to `state`, so what the daemon holds
stays valid. If their shape has to change, run `mimi tiling reset --all`. Test by
hand with `--input` as in step 5, then run `mimi config reload`, since a
resident layout runs the old file until then.

## Write a custom layout

Ask for the language first. Fetch Writing your own layout in `docs/TILING.md`
and every field in `docs/LAYOUT_CONTRACT.md`.

- In Python, start from `columns.py` and keep `rules.py` beside it. Run with no
  stdin, a layout built on `serve()` lays the desktop out once, which moves the
  user's windows.
- In any other language, write to the contract. The helpers are Python only.

Test with one entry of `--input` until the frames look right, and only then
turn tiling on.

## Completion

Done when `mimi tiling preview` prints a frame for every window that should
tile, and with tiling on, a newly opened window lands in the layout. For a
hotkey, the user has pressed it and seen it work.
