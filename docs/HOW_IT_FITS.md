# How the parts fit together

mimi has actions, tiling, hooks, borders, a tab bar, a drop zone, focus follows
mouse and a menu. You can use any of them alone. This page says what happens
when you use several at once.

## Who places a window

One thing places a window at a time.

| The window is | Who places it | What moves it |
| --- | --- | --- |
| Tiled | Your layout | Layout commands, a drag, a tab |
| Stacked | Your layout. It shares a frame with other tiled windows | The same, and its tab |
| Floating | You. The layout no longer places it | A drag, `resize_window` |
| Kept out by a rule with `manage = false` | You. The layout never sees it | A drag, `resize_window` |
| Minimized, hidden or in full screen | macOS | The Dock, the application |

With tiling off or paused, you place every window.

`mimi tiling windows` prints which windows are tiled, floating, stacked or kept
out right now.

## One command, tiled or not

A hotkey says what you want. mimi picks who does it.

| Command | A window the layout was given | Any other window |
| --- | --- | --- |
| `focus_window left` | The layout's `focus` | The nearest window on that side |
| `move_window left` | The layout's `move` | Fills that half of the display |
| `maximize_window` | The layout's `togglemax` | Fills the display, and goes back the second time |
| `float_window` | The layout's `togglefloat`, which also tiles a floating window again | An error that says why, since nothing tiles it |

A layout is given every window on the space except the ones a rule keeps out.
It lists the commands it answers in `commands`, and mimi asks it only for
those. When it does not list `focus`, mimi focuses the nearest window. When it
does not list one of the others, the command is an error that names it, because
only the layout can place that window.

With no daemon, or with `-v`, mimi does what the last column says.

`mimi tiling cmd` still sends any command to the layout.

`resize_window` is different. It sets the size you give on any window. With
`relayout_on_drag` on, mimi then tells the layout, as it does after a drag, and
the layout decides what to keep. With it off, the next layout run undoes the
size of a tiled window.

## What tiling turns on

Turning tiling on turns on `relayout_on_drag` and the tab bar. Without the first,
a window you drag stays where you drop it and jumps back at the next pass.
Without the second, nothing on screen shows that a stack holds more than one
window. Set either to `false` to leave it off. They do nothing with tiling off.

The drop zone is off until you turn it on, because it runs your layout again and
again through a drag. In a test drag with `bsp.py` that took about 20% of a CPU
core with `layout_mode = "oneshot"` and 1% with `"resident"`, so use it with
`"resident"`.

## Pausing

`mimi tiling pause` stops mimi from placing windows until `mimi tiling resume`.

| | Tiling on | Tiling paused or off |
| --- | --- | --- |
| Drag a window | The layout decides where it lands. The drop zone, when on, shows it | It stays where you drop it |
| `resize_window` | It sets the size, then tells the layout | The window keeps the size |
| Tab bar | One over each stack | None. The windows stay in one place |
| Borders | One around each window, under its tab bar | The same |
| Focus follows mouse | Never focuses through a tab bar or a menu | The same |
| `space` and `display` in a rule | Windows are placed as they open | The same. `manage` does nothing |
| Title in the menu bar | Normal | Dimmed while paused |

A pause keeps everything the layout remembers, and a config reload does not end
it. Resuming puts the windows back. Restarting the daemon ends a pause.
`on_tiling_changed` runs a command at each change.

A layout you switched to with `mimi tiling layout` lasts as long as a pause does,
except that a reload that names other layouts ends it too.

## When a layout breaks

The windows stay where they are. mimi runs the layout again at the next event,
so fixing the script is enough. Until then the title in the menu bar has a
warning sign, the menu has **Fix Layout** with the error, and `mimi status` has a
`layout` line. A layout that breaks on one display stops the others too, since
mimi places the windows of every display at once.

## What needs what

| Part | Needs |
| --- | --- |
| Drop zone | Tiling, `relayout_on_drag` |
| Tab bar | Tiling, and a layout that names stacks |
| `mimi tiling tab` | Tiling, and a layout that names stacks. The tab bar can be off |
| `space recent`, `resize_window restore`, the second `maximize_window` | The daemon, which remembers what was there before |
| `focus_window recent` | Nothing else |
| Everything that focuses or moves a window | Accessibility |

## Space, not workspace

Every command, config key and menu says "space". `on_space_changed` and
`show_space_number` replace `on_workspace_changed` and `show_workspace_number`,
and the old names still work. The event keeps the name `workspace_changed`,
because scripts and layouts read it.

## One look

`[appearance] accent` sets one colour for the border of the focused window and
the drop zone. A colour you write out in either section wins. The tab bar has the
greys of a macOS tab bar.

| In System Settings | Borders | Drop zone | Tab bar |
| --- | --- | --- | --- |
| Accent colour | Follow it, unless `accent` is set | Follows it, unless `accent` is set | Has none |
| Increase Contrast | No transparency | Solid outline, at least 4 points | Solid |
| Reduce Transparency | The same | No blur | The same |
| Reduce Motion | The same | Does not slide | Does not fade or slide |

With Reduce Motion on, tiled windows also move at once, whatever
`[tiling.animation]` says.
