# Tiling

mimi has no layout of its own. When your windows change, it runs a program that you own, gives it the windows as JSON, and applies the frames the program prints. Six layouts ship to start from, and you can change them or write your own.

**Use a layout**

- [Your first tiled desktop](#your-first-tiled-desktop)
- [Pick a layout](#pick-a-layout)
- [Hotkeys](#hotkeys)
- [Dragging windows](#dragging-windows)
- [Stacking windows in one place](#stacking-windows-in-one-place)
- [Keeping a window out](#keeping-a-window-out)
- [Keeping an edge clear](#keeping-an-edge-clear)
- [More than one display](#more-than-one-display)
- [When nothing happens](#when-nothing-happens)

**Write a layout**

- [Writing your own layout](#writing-your-own-layout)
- [Trying it out](#trying-it-out)
- [What rules.py does for you](#what-rulespy-does-for-you)
- [Running commands around the frames](#running-commands-around-the-frames)

[Configuration](CONFIGURATION.md#tiling) has the settings, and [Layout contract](LAYOUT_CONTRACT.md) has every field a layout reads and prints.

---

## Your first tiled desktop

1. Copy the example layouts beside your config. The copies are yours, and mimi never changes them again.

   ```bash
   mimi tiling init      # writes to ~/.config/mimi/tiling
   ```

   The layouts need `python3`, which comes with the Xcode Command Line Tools. On Nix, see [Tiling on Nix](INSTALLATION.md#tiling-on-nix).

2. Name one in your config. The default config has a `[tiling]` section already, so change the lines there. If you have no config, run `mimi config init` first.

   ```toml
   [tiling]
   enabled = false
   layout = "~/.config/mimi/tiling/bsp.py"
   ```

3. Preview the layout. You see a frame for each window, and no window moves.

   ```
   $ mimi tiling preview
   [{"display":1,"space":2,"frames":[{"number":4242,"frame":{"x":8,"y":33,"width":1904,"height":1034}}],"state":null}]
   ```

4. If the daemon does not run yet, start it with `mimi start`.

5. Set `enabled = true` and save. Your windows move into place, and **Tile Windows** in the menu bar menu has a checkmark.

6. Open another window. It takes half of the window that had focus.

To stop for a while, run `mimi tiling pause`. To stop for good, set `enabled = false`. Every window stays where it is.

---

## Pick a layout

| | | |
| :-- | :-- | :-- |
| <img src="images/layout-monocle.webp" alt="Four windows as tabs, with one filling the display"><br>**`monocle`** Every window fills the display | <img src="images/layout-columns.webp" alt="Three windows side by side in equal columns"><br>**`columns`** Equal columns | <img src="images/layout-master-stack.webp" alt="One wide window on the left and three stacked on the right"><br>**`master-stack`** One main window, the rest beside it |
| <img src="images/layout-bsp.webp" alt="A large window on the left, and the right half split into smaller ones, two of them as tabs"><br>**`bsp`** Each new window splits the focused one, as Hyprland tiles | <img src="images/layout-stacked.webp" alt="Three columns, two of them with a tab bar"><br>**`stacked`** Columns that hold several windows as tabs | <img src="images/layout-strip.webp" alt="Two columns of a strip that continues past the edge of the display"><br>**`strip`** Columns that scroll sideways, as niri tiles |

Each layout has these commands:

| Layout | Commands |
| --- | --- |
| `monocle` | None of its own |
| `columns` | `togglemax` |
| `master-stack` | `swap`, `move <left\|right>`, `ratio <delta>`, `togglemax` |
| `bsp` | `focus <dir>`, `move <dir>` or `swap <dir>`, `togglesplit`, `ratio <delta>`, `stack <dir>`, `unstack`, `next`, `prev`, `togglemax` |
| `stacked` | `focus <left\|right>`, `move <left\|right>`, `stack`, `unstack`, `next`, `prev`, `togglemax` |
| `strip` | `focus <dir>`, `move <dir>`, `consume`, `expel`, `width [fraction\|prev\|+d\|-d]`, `center`, `scroll <left\|right> [fraction]`, `togglestack`, `togglemax` |

Every one also answers `togglefloat` and [`padding`](#keeping-an-edge-clear). `<dir>` is `left`, `right`, `up`, or `down`. The comment at the top of each file explains its commands.

`strip` scrolls to the column you focus:

<img src="images/strip.webp" alt="The strip scrolls left column by column. Then one column gets wider, and two columns join into one and become tabs.">

Try another layout on the space in front, without a change to your config:

```bash
mimi tiling layout stacked    # this one
mimi tiling layout next       # the next one
mimi tiling layout default    # back to the one in the config
```

**Layout** in the menu bar menu does the same. Each layout remembers its own state for each space, so going back picks up where you left it. mimi keeps the state and the switch when it restarts, until you log out.

The gap between windows is the macOS tiled-window margin, unless you set `tiling.gap`. Tiled windows then line up with the ones you place with `mimi action resize_window`.

---

## Hotkeys

mimi has no hotkeys of its own, so bind its commands in skhd or another hotkey tool. The first five work on any window, tiled or not. `float_window` needs a window that a layout has:

```
alt - h         : mimi action focus_window left
alt - l         : mimi action focus_window right
alt + shift - h : mimi action move_window left
alt + shift - l : mimi action move_window right
alt - m         : mimi action maximize_window
alt - f         : mimi action float_window
```

In the shipped layouts, `focus_window left` goes from one tiled window to another. These two reach the floating windows:

```
alt + shift - f : mimi action focus_window floating
alt - 0x32      : mimi action focus_window floating --cycle
```

The first goes to the floating window you used last. Press it again to go back to your last tiled window. The second goes to the next floating window each time you press it. A window that a [rule](CONFIGURATION.md#rules) keeps out of the layout counts as floating. `0x32` is the backtick key.

For a tiled window, mimi asks the layout to do it. [How the parts fit together](HOW_IT_FITS.md#one-command-tiled-or-not) says what happens to any other.

Everything else a layout can do goes through `mimi tiling cmd`. For `bsp`:

```
alt - t         : mimi tiling cmd togglesplit
alt - e         : mimi tiling cmd ratio +0.05
alt - s         : mimi tiling cmd stack right
alt + shift - s : mimi tiling cmd unstack
```

For `strip`:

```
alt - r         : mimi tiling cmd width
alt - c         : mimi tiling cmd center
alt - comma     : mimi tiling cmd consume
alt - period    : mimi tiling cmd expel
alt - t         : mimi tiling cmd togglestack
```

And for every layout:

```
alt - n         : mimi tiling tab next
alt - p         : mimi tiling toggle
alt - 0         : mimi tiling relayout
```

`maximize_window` is temporary for a tiled window. It fills the display over the layout, and ends when you run it again, close the window, or focus another tiled one. Every layout has it except `monocle`, where every window fills the display already.

---

## Dragging windows

<img src="images/drag.webp" alt="In bsp, a window dropped on another swaps with it. Then dragging an edge resizes the split.">

| You | `bsp` | `master-stack` | `strip` |
| --- | --- | --- | --- |
| Drop a window on another | They swap | On the left side, it becomes the main window | It joins that column |
| Drag an edge | Resizes that split | Sets the share of the main window | Sets the width of the column |
| Hold Shift and drop on a window | They stack | | They stack |

- Hold **Option** and drag to float a window where you drop it. Do it again to tile it. Every shipped layout does this.
- In `strip`, a window dropped on empty strip, or in the outer quarter of its own column, gets a column of its own. Dropped higher or lower in its column, it takes that row.
- In `monocle`, `columns`, and `stacked`, a window you drag goes back to its place.

mimi waits until you let go of the mouse button. To see where a window would land before you do, turn on the [drop zone](CONFIGURATION.md#drop-zone). To leave a window where you drop it, until something else changes, set `relayout_on_drag = false`.

---

## Stacking windows in one place

A stack is several windows in one place, of which you see one. `bsp`, `stacked`, `strip`, and `monocle` make stacks, and mimi draws a tab bar over each, with the icon and title of every window.

```bash
mimi tiling cmd stack right      # bsp: join the window on the right
mimi tiling cmd stack            # stacked: join the column on the left
mimi tiling cmd togglestack      # strip: turn the rows of a column into tabs
mimi tiling tab next             # show the next tab, in any layout
mimi tiling tab out              # take the window out of the stack
```

With the mouse:

<img src="images/tabs.webp" alt="A click on a tab shows its window. A tab dragged along the bar changes its place, and one dragged onto another column joins that column.">

- Click a tab to show its window.
- Point at a tab to see its full title and its close button. When a window asks to save, mimi brings it to the front.
- Drag a tab along the bar to reorder it, onto another bar to move it there, or off the bar to take it out. Escape cancels. In `monocle` you can only reorder.
- Right-click a tab to close it, close the others, move it out of the stack, or minimize it.
- Drag a file onto a tab and wait a moment to open that tab.

The window you see is always the one with keyboard focus, because macOS cannot raise a window of another app without giving it focus.

To draw no bars, set `enabled = false` in [`[tiling.stackbar]`](CONFIGURATION.md#stacked-windows).

---

## Keeping a window out

For one window now, float it with `mimi action float_window` or an Option-drag. It stays floating when you switch to another layout. `mimi tiling reset` tiles every window again.

For an app, or for small windows, add a rule. The layout then never sees them:

```toml
[[tiling.rules]]
bundle_id = "com.apple.finder"
manage = false
```

A picture in picture video needs no rule. mimi never gives one to a layout.

The default config has rules for the usual ones in its comments. A rule can also open an app on a certain space or display. See [Rules](CONFIGURATION.md#rules).

---

## Keeping an edge clear

The layout fills the display less the menu bar and the Dock. To leave room for a status bar or desktop widgets, set `PADDING` in your copy of `rules.py`:

```python
PADDING = {"top": 32, "bottom": 0, "left": 0, "right": {2: 320}}
```

A number pads that edge on every display. `{2: 320}` pads it on the second display only. To change it while mimi runs:

```bash
mimi tiling cmd padding off          # no padding, but keep the values
mimi tiling cmd padding on
mimi tiling cmd padding right 320    # one edge
mimi tiling cmd padding reset        # back to rules.py
```

A `padding` command applies to the space in front on each display.

---

## One window on a wide display

A window that is alone fills the whole display. To keep it narrower and in the middle, set a limit in points:

```toml
[tiling]
single_max_width = 1600
```

The limit ends when a second window opens beside it. A floating window does not count.

---

## More than one display

mimi tiles each display by itself. A window you move to another display leaves the layout of the first and joins the one there. Each layout keeps its state for each display and space, so a switch of space on one display changes nothing on the other.

A display or a space can have a layout of its own:

```toml
[[tiling.layouts]]
display = 2
layout = "~/.config/mimi/tiling/monocle.py"
```

See [A layout per display or space](CONFIGURATION.md#a-layout-per-display-or-space).

---

## When nothing happens

Run `mimi doctor` first. Its `layout` line runs your layout on up to five made-up windows and says what went wrong.

**No window moves.**

- `mimi status` says whether tiling is on, whether the daemon has Accessibility, and what error the layout gave.
- `mimi tiling preview` shows what the layout prints for your windows, and its error output when it fails. A missing `python3` or a file that is not executable shows up here.
- **Tile Windows** in the menu has no checkmark while tiling is paused.

**One window is not tiled.**

- `mimi tiling windows` says whether it floats or a rule keeps it out.
- `mimi query windows` lists the windows a layout can get. Sheets, popovers, and minimized windows are not in it.
- A window in full screen is never tiled.
- When the app had just started, run `mimi tiling relayout`. A slow one may have refused mimi at first.
- At `log_level = "debug"`, the `windows left out` line has the reason for each window by number: `rule`, `full_screen`, `menu_bar`, `other_space`, or `no_layout`.

**A window overlaps another.** Some apps refuse to get smaller. mimi reads the smallest size each window takes, and every layout but `monocle` makes room for it. When all of them together need more than the display has, float one or use `strip`, which scrolls.

**The windows are in the wrong place.** `mimi tiling relayout` lays them out again. `mimi tiling reset` forgets what the layout remembers for the space in front, floating windows too.

**An edit of the layout does nothing.** Run `mimi config reload`. With `layout_mode = "resident"`, the program keeps running the old file until then.

**The layout is slow or stops.** At `log_level = "debug"`, each `pass applied` line has three times. `read_ms` is for reading the windows, `layout_ms` for running the layout, and `apply_ms` for placing the windows. mimi kills a layout that takes longer than `timeout_secs`.

**The windows never come to rest.** A layout that answers each drag with a new frame can fight an app that refuses that frame. Treat a difference of a few points as the same place.

---

## Writing your own layout

A layout is any program that reads JSON on stdin and prints JSON on stdout. This one makes equal columns:

```python
#!/usr/bin/env python3
import json, sys

inp = json.load(sys.stdin)
GAP = inp["gap"]

# 1. Decide which windows you are laying out.
windows = [w for w in inp["windows"] if w["bundleId"] != "com.apple.finder"]
if not windows:
    print(json.dumps({"frames": [], "state": None}))
    sys.exit(0)

# 2. Decide the area to fill. visible, never frame.
v = inp["display"]["visible"]
area = {"x": v["x"] + GAP, "y": v["y"] + GAP,
        "width": v["width"] - 2 * GAP, "height": v["height"] - 2 * GAP}

# 3. Give every window a frame.
n = len(windows)
col = (area["width"] - GAP * (n - 1)) // n
frames = [
    {"number": w["number"],
     "frame": {"x": area["x"] + i * (col + GAP), "y": area["y"],
               "width": col, "height": area["height"]}}
    for i, w in enumerate(windows)
]

# 4. Print it.
print(json.dumps({"frames": frames, "state": None}))
```

Save it, run `chmod +x` on it, point `layout` at it, and run `mimi tiling preview`.

A layout can do more than place windows:

- **It runs once for each display** that has windows, with the windows of that display. `display.visible` is the area to fill.
- **Print `state` to remember something.** You get it back on the next run for the same display and space. `master-stack.py` keeps its main window and ratio there, and `bsp.py` its whole tree.
- **`event.kind` says why it runs**, such as `window_created`, `window_focus`, or `command`. For `mimi tiling cmd ratio +0.05`, `event.name` is `ratio` and `event.args` is `["+0.05"]`.
- **Print `commands`** with the names you answer. With `focus`, `move`, `togglemax`, and `togglefloat` in the list, `focus_window left`, `move_window left`, `maximize_window`, and `float_window` reach your layout too.
- **Leave a window out of `frames`** to not move it this time. Name it in `unmanaged` to give it up, so that mimi ignores a drag of it.
- **A drag is an event too.** `window_move` and `window_resize` name the windows the user dragged, and `event.modifiers` the keys held.
- **Name your stacks.** Give windows the same frame and list them in `stacks`, and mimi draws the tab bar. You never have to leave room for it.
- **A window has a smallest size.** It is in the input as `minSize`. Give the window at least that.

[Layout contract](LAYOUT_CONTRACT.md) has every field.

### Use another language

`layout` is a command line, so any language works. The program runs for every window event, so its startup time matters. With `layout_mode = "resident"` it starts once and answers one line for each line it reads. Here is a whole layout in shell and `jq`:

```sh
#!/bin/sh
jq -c '(.display.visible) as $v | (.windows | length) as $n
  | {frames: [.windows | to_entries[]
      | {number: .value.number,
         frame: {x: ($v.x + .key * ($v.width / $n)), y: $v.y,
                 width: ($v.width / $n), height: $v.height}}],
     state: null}'
```

---

## Trying it out

```bash
mimi tiling preview --input | jq     # what your layout is given
mimi tiling preview | jq             # what it answers. No window moves
~/.config/mimi/tiling/columns.py     # apply a shipped layout once, with no daemon and tiling off
mimi config reload                   # run the edited file in the daemon
mimi tiling state | jq               # what the daemon holds for it
```

`preview` works with `enabled = false`, so you can work on a layout while your windows stay put. The third line works for every layout that calls `serve()` from `rules.py`.

---

## What rules.py does for you

The shipped layouts import `rules.py` from their own directory. A layout in Python can use it too:

| Function | Does |
| --- | --- |
| `serve(main, commands=[...])` | Runs `main(inp)` for every input, in both layout modes, and lists your commands |
| `write_output(frames, state, focus=None, unmanaged=None, stacks=None, target=None)` | Prints the output. `frames` is a list of `(number, frame)`, and `target` is `(number, action)` |
| `gap(inp)`, `area(inp, gap, state)` | The gap, and the area to fill. `area` also answers `padding` |
| `command(inp, "name")` | The arguments when the event is that command, else `None` |
| `set_floating_aside(inp)` | The input without its floating windows, and their numbers. Answers `togglefloat` and an Option-drag |
| `floating(inp)`, `unmanaged_of(inp, state)` | For a layout that keeps the floating windows in its own state, as `bsp.py` does |
| `maximised(inp, state, frames, area)` | The temporary maximise. Call it last. Answers `togglemax` |
| `replaced(inp)` | The windows that took the place of another, such as a native tab. Rename them in your state |
| `modifiers(inp)` | The keys held during a drag |
| `shown(inp, windows, focus)` | Which window of a stack is in front |
| `min_sizes(inp)`, `fit(sizes, mins)` | Share out room so that each window gets the least it takes |
| `split(start, length, gap, mins)` | The position and size of windows side by side, an equal share each, or the least it takes |

`columns.py` is the shortest layout that uses most of them, so copy that one to start.

---

## Running commands around the frames

A hook runs before the windows have moved. To act on where they end up, let the layout print command lines:

| Field | Runs | mimi waits for it |
| --- | --- | --- |
| `before` | Before the frames are applied, all lines at once | Yes |
| `after` | Once the windows are in place, one line after another | No |

mimi kills a line that runs past `tiling.command_timeout_secs`, and a line that fails is a warning in the log.

For example, a layout can move the pointer to the window that got focus:

```python
import os, sys

def cursor_run(inp, frames):
    if inp["event"]["kind"] not in ("window_focus", "app_activate") or inp["focused"] < 0:
        return []
    focused = inp["windows"][inp["focused"]]["number"]
    for number, f in frames:
        if number == focused:
            x, y = f["x"] + f["width"] / 2, f["y"] + f["height"] / 2
            return [f"{sys.executable} ~/.config/mimi/warp.py {x:.0f} {y:.0f}"]
    return []

out = {"frames": ..., "state": state}
after = cursor_run(inp, frames)
if after:
    out["after"] = after
```

`warp.py` takes the point in the same coordinates:

```python
import ctypes, sys

class CGPoint(ctypes.Structure):
    _fields_ = [("x", ctypes.c_double), ("y", ctypes.c_double)]

cg = ctypes.CDLL("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")
cg.CGWarpMouseCursorPosition.argtypes = [CGPoint]
x, y = (float(v) for v in sys.argv[1:3])
cg.CGWarpMouseCursorPosition(CGPoint(x, y))
```
