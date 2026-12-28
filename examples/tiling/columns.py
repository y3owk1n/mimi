#!/usr/bin/env python3
"""Equal-width columns across the display holding the focused window.

The simplest layout there is, and the one to copy when starting your own:
every window gets the same share. Its only state is the shared temporary
maximise (mimi tiling cmd togglemax), and mimi tiling cmd togglefloat takes a
window out of the columns.

A layout program: reads the tiling input on stdin, prints the output on
stdout. Copy, edit, own. Standard library only.

Usage: columns.py     (the gap is tiling.gap, else the macOS tiled-window margin)
"""

from rules import area, gap, maximised, serve, set_floating_aside, write_output


def main(inp):
    inp, floats = set_floating_aside(inp)
    GAP = gap(inp)
    state = inp.get("state") or {}
    box = area(inp, GAP, state)
    windows = inp["windows"]
    if not windows:
        write_output([], state, unmanaged=floats)
        return

    n = len(windows)
    col = (box["width"] - GAP * (n - 1)) // n
    frames = [
        (
            w["number"],
            {
                "x": box["x"] + i * (col + GAP),
                "y": box["y"],
                "width": col,
                "height": box["height"],
            },
        )
        for i, w in enumerate(windows)
    ]
    write_output(maximised(inp, state, frames, box), state, unmanaged=floats)


if __name__ == "__main__":
    serve(main, commands=["togglefloat", "togglemax"])
