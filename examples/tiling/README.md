# Example layouts

`mimi tiling init` copies this directory to `~/.config/mimi/tiling`. The copies are yours to change. mimi runs the one that your config names:

```toml
[tiling]
enabled = true
layout = "~/.config/mimi/tiling/bsp.py"
```

Run `mimi tiling preview` to see what a layout would do before you turn it on. The [tiling guide](https://github.com/y3owk1n/mimi/blob/main/docs/TILING.md) covers hotkeys, dragging, stacks, and how to write your own.

| File | Shape |
| --- | --- |
| `monocle.py` | Every window fills the display, one behind the other. The smallest one |
| `columns.py` | Equal columns. The one to copy when you write your own |
| `master-stack.py [ratio]` | One main window on the left, the rest on the right |
| `bsp.py` | A new window splits the focused one, as Hyprland tiles |
| `stacked.py` | Equal columns that hold one window or several as tabs, as yabai stacks |
| `strip.py` | Columns on a strip that scrolls sideways, as niri tiles |
| `rules.py` | Not a layout. The code that the others share |

The comment at the top of each file lists its commands, which you send with `mimi tiling cmd`.

- **Keep `rules.py` beside the layout.** Every layout imports it from its own directory.
- **`python3` is enough.** The layouts use only its standard library. It comes with the Xcode Command Line Tools.
- **Run a file in a terminal** to lay your windows out once, with tiling off and no daemon.
- **Keep an app out of the layout** with a [rule](https://github.com/y3owk1n/mimi/blob/main/docs/CONFIGURATION.md#rules) in your config, not in `rules.py`.

After an update, `mimi tiling init --dir /tmp/mimi-layouts` writes the new versions elsewhere, so you can compare them with yours.
