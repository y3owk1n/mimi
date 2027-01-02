# Layout contract reference

Every field of the JSON that a layout reads and prints. [Writing your own layout](TILING.md#writing-your-own-layout) is the guide. When this page and `internal/tiling/contract.go` disagree, the code is right.

- [Framing](#framing). How mimi runs the program, and what happens when it fails.
- [Input](#input): [event](#event), [display](#display), [frame](#frame), [window](#window), [stack](#stack), [replacement](#replacement)
- [Output](#output): [commands](#commands), [placement](#placement), [target](#target)
- [Versioning](#versioning)

An input:

```json
{
  "version": 1,
  "event": {"kind": "window_created", "app": "Safari",
            "bundleId": "com.apple.Safari", "pid": 501},
  "display": {"index": 1, "id": 1,
              "frame":   {"x": 0, "y": 0,  "width": 1440, "height": 900},
              "visible": {"x": 0, "y": 25, "width": 1440, "height": 875}},
  "space": 2,
  "gap": 8,
  "displays": [
    {"index": 1, "id": 1,
     "frame":   {"x": 0, "y": 0,  "width": 1440, "height": 900},
     "visible": {"x": 0, "y": 25, "width": 1440, "height": 875}}
  ],
  "focused": 0,
  "windows": [
    {"number": 4242, "pid": 501, "app": "Safari", "bundleId": "com.apple.Safari",
     "title": "Start Page", "order": 0, "space": 2, "display": 1,
     "frame": {"x": 0, "y": 25, "width": 1440, "height": 875}}
  ],
  "state": null
}
```

An output:

```json
{
  "frames": [{"number": 4242, "frame": {"x": 8, "y": 33, "width": 1424, "height": 859}}],
  "state": {"anything": "you like"},
  "commands": ["focus", "move", "togglefloat"]
}
```

---

## Framing

A layout is a command line run through `settings.hook_shell` with `-c`. The
program inherits the environment and the working directory of the daemon.

| Mode | Input | Output | Process |
| --- | --- | --- | --- |
| `layout_mode = "oneshot"` (default) | One JSON document on stdin, then stdin closes | One JSON document on stdout, read once the process exits | One process per pass |
| `layout_mode = "resident"` | One JSON document per line on stdin, for as long as stdin stays open | One JSON document per line on stdout, flushed after each | One process, started on the first pass and kept |

Rules that hold in both modes:

- mimi reads a blank stdout, or in resident mode a blank line, as an empty
  output. It changes nothing and keeps the previous state.
- mimi ignores unknown fields in the output. A field of the wrong type is a
  decoding failure.
- mimi keeps the last 4096 bytes of stderr and quotes it in the error when the
  program fails.
- `tiling.timeout_secs`, default 5, bounds one pass. In resident mode it
  bounds one exchange, not the process.
- mimi reads at most 8 MiB of one resident output line.

What a failure does:

| The program | mimi |
| --- | --- |
| Exits non-zero (oneshot) | Logs `pass failed` at warn with the stderr tail. Applies nothing. |
| Prints something that is not the output shape | Same. The error names the decoding problem. |
| Runs past the timeout | Kills it and logs the same. |
| Exits, in resident mode | The same, and the next pass starts it again. After a failure in a row the restart waits 100 ms, doubling up to 5 s. |

The next event tries again. mimi keeps nothing that a failed pass
printed, and applies none of its frames.

## Input

One input per display that has a window on it, is not showing a
full-screen space, and has a layout for its space. Every input in one pass
carries the same `event` and `displays`.

| Field | Type | Present | Meaning |
| --- | --- | --- | --- |
| `version` | integer | always | `1`. Moves only when a field is renamed, removed, or changes meaning. A field added does not move it. |
| `event` | object | always | Why this pass runs. See [Event](#event). |
| `display` | display | always | The display this input is for. Place windows inside its `visible`. |
| `space` | integer | always | The 1-based Mission Control index of the space in front on that display. |
| `gap` | number | always | Points to leave between windows and at the display's edges. It is `tiling.gap` when set, else the macOS tiled-window margin when that is on, else `0`. |
| `displays` | array of display | always | Every connected display, in `move_window_to_display` order. |
| `focused` | integer | always | Index into `windows` of the window with keyboard focus, or `-1` when no window on this display has it. |
| `focusKeptOut` | boolean | when true | `true` when a `[[tiling.rules]]` entry with `manage = false` keeps the window with keyboard focus from every layout. `focused` is then `-1` although a window has focus. Set on every input of the pass. A layout that sets `focus` after a window closes should not set it then. |
| `windows` | array of window | always | The windows on this display, in `focus_window` order. Never empty, since a display with no window gets no input. |
| `state` | any JSON | always | What you printed as `state` on the last pass for this display, space, and layout, or `null` when there is none. |
| `unmanaged` | array of integer | when non-empty | Window numbers on this display you named in `unmanaged` on an earlier pass and have not claimed back since. After a switch of layout, the ones the layout before you named. When you place one of those on your first pass, mimi takes it as yours, even if you name it in `unmanaged` too. |
| `stacks` | array of stack | when non-empty | The stacks you named on the last pass for this display that mimi kept. See [Stack](#stack). |
| `replaced` | array of replacement | when non-empty | Windows that took the place of one the last pass had here. See [Replacement](#replacement). |

### Event

| Field | Type | Present | Meaning |
| --- | --- | --- | --- |
| `kind` | string | always | One of the kinds below. |
| `app` | string | some kinds | The localized name of the app the event is about. |
| `bundleId` | string | some kinds | Its bundle identifier. |
| `pid` | integer | some kinds | Its process id. |
| `name` | string | `command` | The word after `mimi tiling cmd`. |
| `args` | array of string | `command`, when any | The words after that. |
| `windows` | array of integer | `window_move`, `window_resize`, `tab_move` | The numbers of the windows the user dragged. |
| `modifiers` | array of string | `window_move`, `window_resize`, when any | The modifier keys held during the drag, from `shift`, `control`, `option`, `command`, in that order. mimi reads the keys while the button is down and reports what was held last. |
| `tab` | boolean | `window_move`, when true | The user dragged the window by its tab, out of its stack. That one window moves, not the stack. |
| `into` | integer | `tab_move` | A window of the stack the tab was dropped on, which may be the stack it came from. Never the dragged window. |
| `index` | integer | `tab_move` | The tab's place among that stack's other windows, counting from 0. |

`app`, `bundleId`, and `pid` come from the hook event that started the
pass. They are present when that event named an app. mimi never puts a window
title in the input event.

| `kind` | Sent when | Carries |
| --- | --- | --- |
| `app_activate`, `app_hide`, `app_unhide`, `app_quit` | The hook event of that name | `app`, `bundleId`, `pid` |
| `window_created`, `window_closed`, `window_focus`, `window_minimize`, `window_unminimize` | The hook event of that name | `app`, `bundleId`, `pid` |
| `workspace_changed` | The space in front changed on any display. Entering or leaving full screen also fires it | none |
| `display_changed` | A display was connected, disconnected, or rearranged | none |
| `_ax_attached` | The daemon's Accessibility observer reached an app it could not observe when it launched | `app`, `bundleId`, `pid` |
| `startup` | The daemon started with tiling on | none |
| `reload` | A reload switched tiling on, or changed the layouts, a rule, or the tab bar. Also after `mimi config reload` or **Reload Config**, and when the user switches the layout of a space | none |
| `preview` | `mimi tiling preview` | none |
| `relayout` | `mimi tiling relayout` or `resume`. Also when a window kept more than the size it was asked for, and after a drag that a change of displays caused | none |
| `command` | `mimi tiling cmd <name> [args...]` | `name`, `args` |
| `window_move` | Unless `relayout_on_drag` is off, the user released a drag that moved a window more than it resized it | `windows`, `modifiers`, `tab` |
| `window_resize` | Unless `relayout_on_drag` is off, the user released a drag that resized a window at least as much as it moved it | `windows`, `modifiers` |
| `tab_move` | The user dropped a tab among the tabs of a stack, its own or another | `windows`, `into`, `index` |

A tab dropped anywhere else is a `window_move` with `tab` set, sent whether or
not `relayout_on_drag` is on. The window itself never moved, so mimi gives it a
`frame` centred on the point where the user dropped the tab. A
layout that handles a dragged window needs no change for this. When the
layout puts the window in `unmanaged` instead, mimi leaves it at that frame.

A layout that does not know `tab_move` returns the order it had, and the tab
goes back to its place.

During a drag, the drop zone runs the layout with the `window_move` or
`window_resize` event that the release would send. It draws the frame the layout
gave the dragged window. It applies nothing, keeps no state, and runs no
`before` or `after` line.

A `window_created` pass waits up to half a second for the window server to
list the new window. The window is then in `windows` when the layout runs.

### Display

The same object `mimi query displays` prints.

| Field | Type | Meaning |
| --- | --- | --- |
| `index` | integer | 1-based, in `move_window_to_display` order, left to right. |
| `id` | integer | The display identifier macOS uses. Stable while the display stays connected. |
| `frame` | frame | The whole display. |
| `visible` | frame | The display less the menu bar and the Dock. This is the area to fill. |

### Frame

| Field | Type | Meaning |
| --- | --- | --- |
| `x`, `y` | number | The top-left corner, in window coordinates. |
| `width`, `height` | number | The size, in points. |

Window coordinates put the origin at the top-left corner of the primary
display with y growing downward. A display above the primary has a negative
`y`. `mimi action resize_window --x --y` takes the same system.

### Window

The same object `mimi query windows` prints, plus `minSize`.

| Field | Type | Present | Meaning |
| --- | --- | --- | --- |
| `number` | integer | always | The window server's number. Stable for the window's lifetime, and how the output names a window. |
| `pid` | integer | always | The owning process. |
| `app` | string | always | The owner's localized name, `""` when macOS does not report one. |
| `bundleId` | string | always | The owner's bundle identifier, `""` when none. |
| `title` | string | always | The window's title, `""` when none. While the app is too busy to answer, this is its last known title. |
| `frame` | frame | always | Where the window is now. For a window in a stack, this includes the room mimi took for the tab bar, and so does the height in `minSize`. |
| `order` | integer | always | Its place in the stacking order among the desktop's windows, `0` for the one in front. Numbers compare but need not start at 0 or run without gaps. |
| `space` | integer | always | The 1-based index of the space it is on, `0` for a window assigned to every space. |
| `display` | integer | always | The `index` of the display holding its centre, which in an input is always `display.index`. |
| `minSize` | object | when known | The smallest size the window takes. `width` and `height` in points, `0` on an axis where mimi does not know it. Give the window at least this. |

`windows` is ordered by position, the order `focus_window` cycles. `order`
says which window is in front.

mimi reads `minSize` from the window server before each run of the layout, so
the layout gets the new value after an app changes it. Some apps refuse a size
and never report their smallest one. When such a window stays more than 24 points
larger than the frame that mimi gave it, mimi learns the size it kept and runs
the layout again. mimi ignores a smaller difference, because a terminal rounds
its size to whole cells.

mimi forgets a learned size after 5 minutes, the next time a window opens or
closes, and the layout can then ask for less. `mimi tiling state` shows the learned sizes, as `minSizes`.

### Stack

| Field | Type | Meaning |
| --- | --- | --- |
| `windows` | array of integer | The members, by number. |
| `active` | integer | The member the layout means to be seen. |

### Replacement

| Field | Type | Meaning |
| --- | --- | --- |
| `window` | integer | The window now in `windows`. |
| `was` | integer | The window the last pass had in its place, gone from `windows` now. |

A replacement is a window that is new in this pass and sits at the frame of a
window that is gone since the last one. Both belong to the same app and space. Native tabs produce this. Each tab is a window of its own, and
the group shows one tab at a time in one frame. Bringing another tab to the
front, opening one, or closing the one in front puts another window number in
that frame. Rename `was` to `window` wherever your state keeps it, and the
group keeps its place. A layout that ignores the field sees one window close
and another open. mimi renames `was` to `window` in `unmanaged` and `stacks`
itself.

## Output

Every field is optional. An empty object, or nothing at all, changes nothing.

| Field | Type | mimi does |
| --- | --- | --- |
| `frames` | array of placement | Applies every one in a single write, after `before` and `focus`. A window not named keeps its place this pass and stays managed. |
| `state` | any JSON | Keeps it for the next pass on this display, space, and layout, also after a restart of the daemon in the same login. Omit the key to keep the previous state. Print `null` to clear it. mimi keeps at most 64 states and drops the one written longest ago past that. |
| `focus` | integer | Gives that window keyboard focus before the frames move. A window that cannot be focused logs at debug and the frames still apply. |
| `unmanaged` | array of integer | Stops watching those windows. A drag of one raises no pass and shows no drop zone, unless the user holds a modifier key. mimi hands them back in the input's `unmanaged`. mimi reclassifies only the windows this input listed, so a run for one display changes nothing on another. A window stays unmanaged until a later run for the same display leaves it out. |
| `stacks` | array of stack | Keeps them for the tab bar and hands them back in the input. mimi drops a stack that names fewer than two windows, or whose windows do not all have the same frame in this output, and the frames still apply. |
| `before` | array of string | Runs every line through `settings.hook_shell -c` at once, before `focus` and the frames, and waits for all of them. mimi kills each past `tiling.command_timeout_secs`, default 1. A failure logs a warning and the frames still apply. |
| `after` | array of string | Runs the lines in order, detached from the pass. They start once the windows are in place, after the animation when one runs. mimi kills each past `tiling.command_timeout_secs`, drops their output, and logs a failure as a warning. |
| `target` | target | While a drag is held, marks that window in the drop zone. A pass ignores it. See [Target](#target). |
| `commands` | array of string | Keeps it as the commands this layout answers. See [Commands](#commands). |

### Commands

`commands` lists every name your layout answers.

mimi sends its own window commands to the layout that has the window in front,
when that layout lists the name:

| The user runs | mimi sends |
| --- | --- |
| `focus_window left`, `right`, `up`, `down` | `focus` with that word |
| `move_window left`, `right`, `up`, `down` | `move` with that word |
| `maximize_window` | `togglemax` |
| `float_window` | `togglefloat` |

When the layout does not list `focus`, mimi focuses the nearest window. When it
does not list one of the others, the command is an error.

mimi also refuses `mimi tiling cmd <name>` when every layout in the config lists
its commands and none lists that one. The layout has run by then, with a command
it does not know.

An empty list means the layout answers none.
A layout that leaves `commands` out gets every `mimi tiling cmd` and none of the
window commands. Print the list on every run.

### Placement

| Field | Type | Present | Meaning |
| --- | --- | --- | --- |
| `number` | integer | required | The window to place. |
| `frame` | frame | required | Where to put it, in window coordinates. |
| `animate` | boolean | optional | With `[tiling.animation]` on, `false` places this window at once while the rest animate. Ignored when animation is off. |

mimi never animates a window the user has just dragged, whatever `animate` is,
so the window does not slide away from the pointer.

When a layout tiles one window and its frame is wider than `tiling.single_max_width`, mimi narrows that frame. The next input has the frame the layout returned, unless the user changed the width of the window.

### Target

| Field | Type | Present | Meaning |
| --- | --- | --- | --- |
| `window` | integer | required | The window the drop acts on, other than the dragged one. A target naming the dragged window, or a window not in the input, marks nothing. |
| `action` | string | optional | The layout's word for what the drop does to it, such as `swap` or `insert`. mimi passes it through and gives it no meaning. |

Only a `window_move` or `window_resize` output is read for it, and only by
the drop zone while the button is down. The drop zone draws the target
window's frame as it is on screen now, in `tiling.dropzone.target_color`
and `target_outline_color`, next to the zone for the dragged window.

### What a pass does with several outputs

One pass runs the layout once per display and reads every output before it
touches the desktop. mimi applies the frames from every display in one write.
`focus` from the last display in order that set one wins. `before` lines from
every display run together, and `after` lines run in display order.

If the space in front changed on any display while the layout ran, the pass
applies nothing. The change raises an event of its own, and that event lays the
new space out.

## Versioning

`version` is `1`. mimi moves it when a field is renamed, removed, or changes
meaning, so a layout can refuse an input it was not written for. A field
added, in the input or in the output, does not move it. A layout that reads
only the fields it needs keeps working across additions.
