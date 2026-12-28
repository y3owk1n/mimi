#!/usr/bin/env python3
"""Monocle: every window fills the display.

Windows sit on top of one another and you move between them with focus
(mimi action focus_window, or an app switcher). The smallest layout there
is, and the one to copy when starting your own. Its only command is
togglefloat, and it remembers only the order of the tabs.

Every window being in the same place is exactly what a stack is, so this
names one, and with [tiling.stackbar] enabled mimi draws a tab bar over
them. Without it, a display with six windows on it looks like a display with
one.

A layout program: reads the tiling input on stdin, prints the output on
stdout. Copy, edit, own. Standard library only.

Usage: monocle.py     (the gap is tiling.gap, else the macOS tiled-window margin)
"""

from rules import area, gap, replaced, serve, set_floating_aside, shown, write_output


def main(inp):
    inp, floats = set_floating_aside(inp)
    state = inp.get("state") or {}
    box = area(inp, gap(inp), state)

    # The order the tabs were last in, then any new window.
    renames = replaced(inp)
    known = [renames.get(n, n) for n in state.get("tabs", [])]
    numbers = [w["number"] for w in inp["windows"]]
    numbers.sort(key=lambda n: known.index(n) if n in known else len(known))
    event = inp["event"]
    # mimi sends the event for every display. Only one of them has the window.
    if event["kind"] == "tab_move" and event["windows"][0] in numbers:
        numbers.remove(event["windows"][0])
        numbers.insert(event["index"], event["windows"][0])
    state["tabs"] = numbers

    # Two or more windows in one place is a stack. mimi drops a stack of
    # one, so there is nothing to check here.
    stacks = [{"windows": numbers, "active": shown(inp, numbers)}] if numbers else []

    write_output(
        [(number, box) for number in numbers],
        state,
        unmanaged=floats,
        stacks=stacks,
    )


if __name__ == "__main__":
    serve(main, commands=["togglefloat"])
