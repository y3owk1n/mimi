#!/usr/bin/env python3
"""Master and stack: one window fills the left share of the display, every
other window stacks top to bottom on the right.

The master and the ratio live in the state, so focusing another window does
not reshuffle the layout, and the layout answers these commands:

  mimi tiling cmd swap           make the focused window the master
  mimi tiling cmd move <left|right>
                                 left makes the focused window the master, and
                                 right sends the master to the stack
  mimi tiling cmd ratio +0.05    widen the master (or -0.05 to narrow it)
  mimi tiling cmd togglefloat    take the focused window out, or put it back
  mimi tiling cmd togglemax      fill the area with the focused window, for now

mimi gives those names no meaning; this file does. Add your own. With
tiling.relayout_on_drag set, dragging the edge between the master and the
stack sets the ratio too, from whichever side was dragged, and dropping a
stack window onto the master makes it the master. Dragging a stack window
taller has nowhere to go in this layout and snaps back; see bsp.py for a
layout where every edge is a split.

A layout program: reads the tiling input on stdin, prints the output on
stdout. Copy, edit, own. Standard library only.

Usage: master-stack.py [ratio]     (the gap is tiling.gap, else the macOS tiled-window margin)
"""

import sys

from rules import (
    area,
    clamp,
    command,
    fit,
    gap,
    maximised,
    min_sizes,
    replaced,
    serve,
    set_floating_aside,
    split,
    write_output,
)

RATIO = float(sys.argv[1]) if len(sys.argv) > 1 else 0.6


def main(inp):
    inp, floats = set_floating_aside(inp)
    GAP = gap(inp)
    state = inp.get("state") or {}
    box = area(inp, GAP, state)
    windows = inp["windows"]
    if not windows:
        write_output([], state, unmanaged=floats)
        return

    numbers = [w["number"] for w in windows]
    by_number = {w["number"]: w for w in windows}
    focused = numbers[inp["focused"]] if inp["focused"] >= 0 else None
    n = len(windows)

    # The master: "swap" makes the focused window the master; otherwise the
    # remembered one while it is still here, else the focused, else the first.
    master = state.get("master")
    master = replaced(inp).get(master, master)
    move = command(inp, "move") if master in numbers else None
    if command(inp, "swap") is not None and focused is not None:
        master = focused
    elif move and focused is not None and n > 1:
        # Left makes the focused window the master, and right gives the place to
        # the first window in the stack.
        if move[0] == "left":
            master = focused
        elif move[0] == "right" and focused == master:
            master = next(number for number in numbers if number != master)
    elif master not in numbers:
        master = focused if focused is not None else numbers[0]

    least = min_sizes(inp)
    inner = box["width"] - GAP  # the width shared between master and stack

    def widths(ratio):
        """The master's width and the stack's: the ratio's share, or the least
        a side takes, with the extra taken from the other."""
        master_w = int(inner * ratio)
        stack_least = max((least.get(m, (0, 0))[0] for m in numbers if m != master), default=0)
        master_w, stack_w = fit([master_w, inner - master_w], [least.get(master, (0, 0))[0], stack_least])
        return int(master_w), max(inner - int(master_w), stack_w)

    # A stack window dropped on the master's side becomes the master.
    if inp["event"]["kind"] == "window_move" and n > 1:
        boundary = box["x"] + widths(state.get("ratio", RATIO))[0]
        for number in inp["event"].get("windows", []):
            if number != master and number in by_number:
                f = by_number[number]["frame"]
                if f["x"] + f["width"] / 2 < boundary:
                    master = number

    # The ratio: remembered, read off a dragged edge from either side of the
    # split, nudged by "ratio +0.05", clamped.
    ratio = state.get("ratio", RATIO)
    if inp["event"]["kind"] == "window_resize" and n > 1:
        dragged = inp["event"].get("windows", [])
        stack_dragged = [d for d in dragged if d != master and d in by_number]
        if stack_dragged:
            ratio = 1 - by_number[stack_dragged[0]]["frame"]["width"] / inner
        elif master in dragged:
            ratio = by_number[master]["frame"]["width"] / inner
    args = command(inp, "ratio")
    if args:
        ratio += float(args[0])
    ratio = clamp(ratio, 0.2, 0.8)

    master_w, stack_w = (box["width"], 0) if n == 1 else widths(ratio)

    frames = [
        (master, {"x": box["x"], "y": box["y"], "width": master_w, "height": box["height"]})
    ]
    stack = [number for number in numbers if number != master]
    heights = [least.get(number, (0, 0))[1] for number in stack]
    # The stack keeps the right edge, so it covers part of the master when both
    # need more than there is.
    x = box["x"] + box["width"] - stack_w
    for number, (y, height) in zip(stack, split(box["y"], box["height"], GAP, heights)):
        frames.append((number, {"x": x, "y": y, "width": stack_w, "height": height}))

    state.update(master=master, ratio=ratio)
    write_output(maximised(inp, state, frames, box), state, unmanaged=floats)


if __name__ == "__main__":
    serve(main, commands=["swap", "move", "ratio", "togglefloat", "togglemax"])
