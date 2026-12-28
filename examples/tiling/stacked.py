#!/usr/bin/env python3
"""Columns that hold more than one window, as yabai stacks and niri tabs.

Windows are laid out in equal columns left to right. A column holds one
window or several, and windows in the same column share one frame, so only
the one with keyboard focus is seen. mimi draws a tab bar over
them, so a column of four does not look like a column of one.

  mimi tiling cmd stack          put the focused window into the column to
                                 its left, or the one to its right when it
                                 is already leftmost
  mimi tiling cmd unstack        give the focused window a column of its own
  mimi tiling cmd move <left|right>
                                 move the column one place that way
  mimi tiling cmd next           focus the next window in this column
  mimi tiling cmd prev           focus the previous one
  mimi tiling cmd focus <left|right>
                                 focus the column that way, landing on the
                                 window it was last on
  mimi tiling cmd togglefloat    take the focused window out, or put it back
  mimi tiling cmd togglemax      the temporary maximise every layout answers

Dragging a tab moves its window along its column, to another column, or out
into a column of its own.

There is no z-order here on purpose. macOS gives no way to raise one
application's window above another's without also focusing it, so the window
seen in a column is the one with focus, and `next` moves focus rather than
raising anything. `mimi query windows` reports each window's `order`, which
is how this layout knows which member is really on top.
"""

from rules import (
    area,
    command,
    gap,
    maximised,
    min_sizes,
    replaced,
    serve,
    set_floating_aside,
    shown,
    split,
    write_output,
)


def columns_of(state, numbers):
    """The remembered columns, with windows that went dropped and windows
    that appeared added as columns of their own, in the order they arrive."""
    columns = [[n for n in column if n in numbers] for column in state.get("columns", [])]
    columns = [column for column in columns if column]

    known = {n for column in columns for n in column}
    for number in numbers:
        if number not in known:
            columns.append([number])

    return columns


def spans(columns, box, gap, least):
    """The (x, width) of every column: an equal share each, or the most that a
    window in it needs."""
    widths = [max(least.get(n, (0, 0))[0] for n in column) for column in columns]
    return split(box["x"], box["width"], gap, widths)


def seen_of(column, remembered):
    """The window of a column that was last looked at, which is the one shown
    when the column has no focus and the one focus comes back to. A column
    never looked at shows its first window."""
    for number in column:
        if number in remembered:
            return number
    return column[0]


def remember(remembered, column, number):
    """Record that this window is the one its column was last on, forgetting
    whichever of its column-mates held that before."""
    kept = [n for n in remembered if n not in column]
    kept.append(number)
    return kept


def find(columns, number):
    """Where a window sits, as (column index, row index), or (None, None)."""
    for index, column in enumerate(columns):
        if number in column:
            return index, column.index(number)
    return None, None


def main(inp):
    inp, floats = set_floating_aside(inp)
    GAP = gap(inp)
    state = inp.get("state") or {}
    # A window that took another's place, such as a native tab brought to the
    # front, goes where that one was.
    renames = replaced(inp)
    state["columns"] = [[renames.get(n, n) for n in column] for column in state.get("columns", [])]
    state["seen"] = [renames.get(n, n) for n in state.get("seen", [])]
    box = area(inp, GAP, state)
    least = min_sizes(inp)
    numbers = [w["number"] for w in inp["windows"]]
    focused = inp["windows"][inp["focused"]]["number"] if inp["focused"] >= 0 else None

    columns = columns_of(state, numbers)
    if not columns:
        state["columns"] = []
        write_output([], state, unmanaged=floats)
        return

    at, _ = find(columns, focused)
    remembered = [n for n in state.get("seen", []) if n in numbers]
    if at is not None:
        remembered = remember(remembered, columns[at], focused)

    focus = None

    event = inp["event"]
    dragged = event["kind"] == "tab_move" or event.get("tab")
    # mimi sends the event for every display. Only one of them has the window.
    if dragged and event["windows"][0] in numbers:
        # The user dragged a tab. Dropped among tabs, it takes that place.
        # Dropped on another column, it joins that one. Dropped on its own, it
        # gets a new column on that side.
        number = event["windows"][0]
        mine, _ = find(columns, number)
        if event["kind"] == "tab_move":
            into, _ = find(columns, event["into"])
            columns[mine].remove(number)
            columns[into].insert(event["index"], number)
        else:
            frame = next(w["frame"] for w in inp["windows"] if w["number"] == number)
            middle = frame["x"] + frame["width"] / 2
            places = spans(columns, box, GAP, least)
            into = max([i for i, (x, _) in enumerate(places) if x <= middle], default=0)
            columns[mine].remove(number)
            if into != mine:
                columns[into].append(number)
            else:
                x, width = places[into]
                columns.insert(mine + (middle >= x + width / 2), [number])
        columns = [column for column in columns if column]
    elif command(inp, "move") and at is not None:
        # The whole column trades places with the one that way.
        to = at + {"left": -1, "right": 1}.get(command(inp, "move")[0], 0)
        if 0 <= to < len(columns):
            columns[at], columns[to] = columns[to], columns[at]
    elif command(inp, "stack") is not None and at is not None and len(columns) > 1:
        into = at - 1 if at > 0 else 1
        columns[into].append(focused)
        columns[at].remove(focused)
        columns = [column for column in columns if column]
    elif command(inp, "unstack") is not None and at is not None and len(columns[at]) > 1:
        columns[at].remove(focused)
        columns.insert(at + 1, [focused])
    else:
        # `command` answers with an empty list for a command that takes no
        # arguments, so each one is asked about on its own: `a or b` would
        # read that empty list as "no".
        step = 0
        if command(inp, "next") is not None:
            step = 1
        elif command(inp, "prev") is not None:
            step = -1

        if step and at is not None and len(columns[at]) > 1:
            column = columns[at]
            focus = column[(column.index(focused) + step) % len(column)]

        # Between columns, landing on the window that one was last on rather
        # than on its first. Leaving a stack and coming back should not
        # change which of its windows is shown.
        side = command(inp, "focus")
        if side and side[0] in ("left", "right") and at is not None and len(columns) > 1:
            to = at + {"left": -1, "right": 1}.get(side[0], 0)
            to = max(0, min(to, len(columns) - 1))
            focus = seen_of(columns[to], remembered)

    # Every window in a column gets the column's frame. The one with focus
    # is the one seen; the rest are behind it, which is what the stack key
    # tells mimi to mark.
    frames = []
    stacks = []

    for column, (x, width) in zip(columns, spans(columns, box, GAP, least)):
        frame = {
            "x": x,
            "y": box["y"],
            "width": width,
            "height": box["height"],
        }
        for number in column:
            frames.append((number, dict(frame)))

        if len(column) > 1:
            stacks.append({"windows": list(column), "active": shown(inp, column, focus)})

    landed = focus or focused
    where, _ = find(columns, landed)
    if where is not None:
        remembered = remember(remembered, columns[where], landed)

    state["columns"] = columns
    state["seen"] = remembered
    out = maximised(inp, state, frames, box)

    write_output(out, state, focus, unmanaged=floats, stacks=stacks)


if __name__ == "__main__":
    serve(main, commands=["focus", "move", "next", "prev", "stack", "unstack", "togglefloat", "togglemax"])
