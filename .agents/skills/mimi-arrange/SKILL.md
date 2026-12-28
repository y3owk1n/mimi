---
name: mimi-arrange
description: "Place the user's open windows where they ask, once or as a script to run again. Use when a mimi user says where windows should go, such as editor on the left and terminal on the right, or wants a saved window arrangement. For windows that tile by themselves, use mimi-setup-layout."
---

# Arranging windows with mimi

`mimi query` prints the desktop as JSON and `mimi action apply_frames` places
windows from JSON. You work out the frames in between.

## 1. Read the desktop

```bash
mimi query windows | jq 'del(.windows[].title)'
mimi query displays
mimi query margins
mimi status --json | jq .daemon.features
```

Titles can hold private text, so read them only to tell apart two windows of
one app.

`query windows` has only the windows of the space in front, and those are the
only ones `apply_frames` can place. For one elsewhere, switch to its space
first, or bring it over with `mimi action move_window_to_space` or
`move_window_to_display`. An empty list means an empty space, a locked screen,
or no Accessibility, which `mimi doctor` tells apart.

## 2. Settle who places the windows

When `tiling` is true and there is no `tilingPaused`, a layout puts its windows
back at the next event, so frames you apply do not last. `mimi tiling windows` lists
which ones are `tiled`. The `floating` and `keptOut` ones are free to move.

For a tiled window, let the user choose:

- **Pause tiling.** Run `mimi tiling pause`, then arrange. A pause covers every
  space. `mimi tiling resume` puts the layout back, and so does a restart of the
  daemon.
- **Keep tiling** and get close to the arrangement with the layout's own commands. The comment at
  the top of the layout file explains them.

An older mimi has no `mimi tiling windows` or `mimi tiling pause`. There, set
`enabled = false` under `[tiling]` instead of a pause.

## 3. Work out the frames

- When an app has several windows, take the one with the lowest `order`, which
  is in front, unless the user says otherwise. Name the windows you leave alone.
- Stay inside `visible` of the display, which leaves out the menu bar and the
  Dock. Its origin is not 0,0, and a second display can have negative
  coordinates.
- When margins are enabled, leave `size` at the edges of the display and half
  of it on each side where two windows meet.
- One window at a usual size needs no arithmetic. `mimi action resize_window
  left-two-thirds --number <n>` does the margins too.

## 4. Apply the frames

Save where the windows are, once, before the first change:

```bash
undo=$(mktemp "${TMPDIR:-/tmp}/mimi-undo.XXXXXX")
mimi query windows | jq '[.windows[] | {number, frame}]' > "$undo"
echo "$undo"
```

Then place them:

```bash
mimi action apply_frames <<'JSON'
[{"number":4242,"frame":{"x":8,"y":38,"width":1268,"height":1034}},
 {"number":4243,"frame":{"x":1284,"y":38,"width":628,"height":1034}}]
JSON
```

Then query again and compare. An app can refuse to get smaller than its own
minimum. When one does, give it the size it kept and fit the others around it.

`mimi action apply_frames --file <path>`, with the path it printed, puts the
windows back. Tell the user that command.

The file does not have the space of a window. When you bring one over in step 1,
note its space and frame from `mimi query windows` before you move it. To undo
that, put its old frame in the file, apply the file, then run
`mimi action move_window_to_space <space> --number <n>`.

## 5. Save it, if they want it again

Write a script that does steps 1, 3, and 4 when it runs, and have them bind it
in their hotkey tool. In the script:

- When the user keeps tiling, run the commands of the layout in place of the
  frames.
- Otherwise check tiling as in step 2 each time, and run `mimi tiling pause` when
  it is on. A pause ends when the daemon restarts.
- Find windows by `bundleId`. A window number lasts only as long as the window.
- Leave out an app that is not open, and stop when none is, since
  `apply_frames` refuses an empty list.
- Read the display and the margins each time, so it works on another screen.
- Call `mimi` and `jq` by their absolute paths, from `command -v`. A hotkey tool
  often has a shorter `PATH`.

Keep the script where the user has their others, such as `~/.local/bin`.

## Completion

Done when a new `mimi query windows` shows each window within a few points of
its frame, or you have told the user which app refused and what it got. A saved
script counts once it has run and passed the same check.
