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

With tiling off, you place every window.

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
