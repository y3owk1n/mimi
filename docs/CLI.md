# CLI usage

mimi is a macOS window and space utility. Use `mimi action` for immediate commands, or `mimi start` to run the daemon, which does tiling, hooks, borders and the menu bar.

---

## Table of contents

- [Global flags](#global-flags)
- [Interrupting a command](#interrupting-a-command)
- [Window and space actions](#window-and-space-actions)
- [Queries](#queries)
- [Tiling](#tiling)
- [The daemon](#the-daemon)
- [Hooks](#hooks)
- [Service management](#service-management)
- [Configuration management](#configuration-management)
- [Shell completion](#shell-completion)

---

## Global flags

| Flag        | Shorthand | Default | Description                            |
| ----------- | --------- | ------- | -------------------------------------- |
| `--config`  | `-c`      | auto    | Path to config file                    |
| `--verbose` | `-v`      | `false` | Print debug logs on stderr, see below  |
| `--version` |           |         | Print version and exit                 |

With no `--config`, mimi uses the first config that exists out of
`$XDG_CONFIG_HOME/mimi/config.toml`, `~/.config/mimi/config.toml` and
`./mimi.toml`. When none exists, it uses `$XDG_CONFIG_HOME/mimi/config.toml`
if `XDG_CONFIG_HOME` is set, else `~/.config/mimi/config.toml`.

`mimi --version` prints the version, git commit and build date.

`-v` prints mimi's debug logs on stderr and leaves stdout as it was, so a
query's JSON still pipes into `jq`. An action or query run with `-v` runs in
the CLI rather than in a listening daemon, because a daemon would write its
logs to its own log. `mimi start -v` runs the daemon at `log_level = "debug"`
whatever the config says.

---

## Interrupting a command

A second Ctrl-C always ends the process immediately with exit status 130. What
the first one does depends on the command:

| Command                      | First Ctrl-C                                                                    |
| ---------------------------- | ------------------------------------------------------------------------------- |
| `mimi services install`      | Stops the work in progress and says where it stopped.                           |
| `mimi services uninstall`    | Stops, keeping the plist, exactly as a failed unload does.                      |
| `mimi services start`/`stop`/`restart` | Stops before or during the `launchctl` call, and says so.             |
| `mimi services status`       | Stops asking `launchctl` and prints the unknown state. Exits 0.                 |
| `mimi start`                 | Shuts the daemon down gracefully.                                               |
| `mimi action *`              | Does not reach the action, which finishes. Press Ctrl-C again to end the process. |
| `mimi config *`              | Does not reach the command, which finishes. Each is local file work. `reload` also sends one signal, then waits up to five seconds for the daemon's report. |
| `mimi doctor`                | Stops the `launchctl` calls, so the service check prints the unknown state, and ends any layout check still running. The other checks run on. |
| `mimi status`, `mimi stop`   | Does not reach the command, which finishes. Each is a few file reads and quick system calls. |
| `mimi hooks list`            | Does not reach the command, which finishes. It reads one file. |
| `mimi hooks fire`            | Kills the hook that is running and starts no more. It reports what ran. |
| `mimi hooks tail`            | Closes the connection to the daemon and exits. This is how the command ends. |
| `mimi query *`               | Does not reach the command, which finishes. Each is a few desktop reads and one line of output. |
| `mimi tiling preview`        | Kills the layout program if it is still running. Nothing is applied either way. |
| `mimi tiling relayout`/`cmd` | With a daemon, as `mimi action *`. Without one, as `preview`, then the frames are applied. |
| `mimi tiling windows`/`state`/`reset` | Does not reach the command, which finishes. Each is one request to the daemon.  |

A command the first Ctrl-C did not reach still finishes and exits 0.

For `mimi start`, the first Ctrl-C does nothing until the daemon installs its
signal watch, for example while the first-run config alert is up. A second
Ctrl-C during a stalled shutdown skips the daemon's cleanup, so a PID file may
be left behind. `mimi status` reports it as stale and the next `mimi start`
overwrites it.

---

## Window and space actions

Actions run in the CLI process when no daemon is running. With a daemon,
the CLI sends them over its Unix socket (`settings.socket_file`), which is
faster than starting the action from scratch. Accessibility permission is required.

```bash
mimi action focus_window
mimi action focus_window prev
mimi action focus_window left
mimi action focus_window right
mimi action focus_window up
mimi action focus_window down
mimi action focus_window --same-app
mimi action focus_window --number 4242
mimi action focus_app Safari
mimi action space 1
mimi action space next
mimi action space prev
mimi action space recent
mimi action move_window_to_space 2
mimi action move_window_to_space next
mimi action move_window_to_space prev
mimi action move_window_to_space next --follow
mimi action move_window_to_display next
mimi action resize_window left-half
mimi action resize_window center --width-percent 80 --height-percent 90
mimi action resize_window --width 1024 --height 768 --anchor cc
mimi action apply_frames < frames.json
```

### `mimi action focus_window`

Cycle keyboard focus through the focusable windows on the current space, or
move focus spatially.

```bash
mimi action focus_window              # the next window
mimi action focus_window prev
mimi action focus_window left
```

| Word | Description |
| --- | --- |
| `next`, or no word | Cycle to the next window |
| `prev` | Cycle to the previous window |
| `left`, `right`, `up`, `down` | Focus the nearest window on that side |
| `recent` | Go back to the window that was in front before this one. Run again, it returns |

| Flag | Description |
| --- | --- |
| `--same-app` | Stay within the focused window's application, cycling or directional |
| `--number <n>` | Focus the window with that window-server number |

`--left`, `--right`, `--up` and `--down` are the old names of the words, and
`--backward` is the old name of `prev`. They still work, and `--help` no longer
lists them. Give a word or one of these, not both.

`--same-app` works like the keyboard's Cmd-backtick. It combines with any of the
words, and needs a focused window to take the application from.

`--number` names one window instead of saying which way to move from the
focused one, so it combines with no word and no other flag. The number is the
one `mimi query windows` reports. It stays the same for the window's lifetime,
and `mimi action apply_frames` and a layout's `frames` take the same number:

```bash
mimi action focus_window --number 4242
```

This is the only way to focus a window without saying where it is on screen.
A layout's `before` and `after` command lines need that, and so does a hotkey
bound to a window you noted earlier. For a window on another space, mimi
switches to that space first, with the same gesture `mimi action space` uses,
then focuses the window there. A layout's own focus and focus follows mouse
never switch spaces.

When the application is not responding, the daemon stops waiting after 250 ms
and the command succeeds. The window takes focus when the application responds
again, unless you focus another window first. The daemon logs a warning when
the application does not respond in time. Without the daemon, the command waits
and fails instead. `focus_app` does the same.

### `mimi action move_window <left|right|up|down>`

Move the window in front to one side. When a tiling layout has the window, mimi
sends the layout its `move` command. Any other window fills that half of the
display, as `resize_window left-half` does.

### `mimi action maximize_window`

Fill the display with the window in front. Run again, it puts the window back
where it was before mimi resized it. A window you moved in between is filled
again. The daemon remembers the size, so without it the command only fills.
When a tiling layout has the window, mimi sends the layout its `togglemax`
command.

### `mimi action float_window`

Take the window in front out of the tiling layout and leave it where it is. Run
again, it goes back. mimi sends the layout its `togglefloat` command. The
command fails when no layout has the window.

The three commands above, and `focus_window` with a direction, go to a layout
only when the layout lists the command. See
[How the parts fit together](HOW_IT_FITS.md).

### `mimi action focus_app <name|bundle-id>`

Bring a running application's window to the front. When the window is on
another space, mimi first switches space with the same instant gesture
`mimi action space` uses. Name the application by its app name (case does not
matter) or bundle identifier. Pair it with `open` for the case where the
application is not running:

```bash
mimi action focus_app Safari || open -a Safari
```

- When the application is not in front, mimi picks its most recently used
  window, wherever it is.
- When it is in front, each press moves to its next window, ordered by
  space and then by age, wrapping at the end.
- Minimized windows are skipped. A window assigned to every space is raised
  without a space switch. An application with no window is reopened as if
  its Dock icon were clicked.

### `mimi action space <number|next|prev|recent>`

Focus a Mission Control space by 1-based index, or cycle with wrapping. mimi
synthesizes a dock-swipe gesture, since no public macOS API switches spaces,
then reads the space in front back and fails when the destination has not
come in front within a second. When the destination is on another display, mimi first moves the pointer to
that display's center, and the pointer stays there. The same applies to
`move_window_to_space --follow`.

macOS drops the gesture while you hold the left mouse button, as when you
drag a window. mimi then presses the space's Switch to Desktop N shortcut
instead, if the space is on the display the pointer is on. macOS animates that
switch and moves the dragged window to the space. Only the first 16 desktops
have the shortcut. Full-screen spaces have none.

Once the space is in front, mimi gives keyboard focus to its front window
when focus is on another space. This matters when the space was already
showing on another display, because moving the pointer does not move focus.
An empty space has no window to focus, so focus stays where it was. The
daemon then remembers that empty space. Until focus moves, `next` and `prev`
step from it, and `recent` switches between it and the space that kept
focus.

With `--same-display`, `next` and `prev` cycle among the spaces of the
display the active space is on, and wrap on that display. A space number with
`--same-display` is an error.

```bash
mimi action space next --same-display
```

`recent` goes back to the space you were on before the last switch, so
running it again switches back and forth between two spaces. A switch counts
however it happened, including a trackpad swipe. With more than one display,
moving focus to another display counts too, even when no space changed
there. The space you are on is the one in front on the display with the menu
bar. Only the daemon sees every switch, so `recent` needs the daemon running.
Without it, or before the first switch since the daemon started, `recent`
fails.

### `mimi action move_window_to_space <number|next|prev|recent>`

Move the frontmost window to a space by 1-based index, or cycle with
wrapping. `recent` names the space `space recent` would go back to. This
uses private SkyLight and Dock APIs and does not require disabling SIP.

On macOS 27.3 and later the move depends on the window's application. The
window of an application with one window moves at once. A window of an
application with several windows moves the way dragging it by its title bar
does. The display slides to the destination with the normal keyboard
space-switch animation, and without `--follow` it slides back after a
moment. That window must be on the space in front, and the destination must
be on the same display. See [Moving a window on
macOS 27.3 and later](TROUBLESHOOTING.md#moving-a-window-on-macos-273-and-later).

`--whole-app` moves every window of the application at once, minimized ones
and ones on other spaces included, with no slide on any macOS version.

| Flag           | Description                                                      |
| -------------- | ---------------------------------------------------------------- |
| `--follow`     | Switch to the destination space once the window is there         |
| `--same-display` | With `next` or `prev`, cycle among the spaces of the active space's display only |
| `--number <n>` | Move the window with that window-server number instead of the frontmost |
| `--whole-app`  | Move every window of the window's application, instantly         |

With `--follow`, the switch uses the same dock-swipe gesture as `space`, and
mimi raises the moved window again once the switch lands. If the move lands
but the switch or raise fails, the error says so and the window stays on its
new space.

With `--number`, the window has to be on the active space, as for
`resize_window` and `move_window_to_display`. `focus_window --number` is the
exception. It switches to the window's space first.

### `mimi action move_window_to_display <number|next|prev>`

Move the frontmost window to another display by 1-based index, or cycle with
wrapping. Displays are counted left to right, then top to bottom. The window
lands on the destination's active space and keeps the share of the display it
had. A window parked past the edge of a display counts as on the nearest one,
and lands whole on the destination. A window already on the destination does not
move. `--number <n>` moves the window with that window-server number instead of
the frontmost, and focus stays where it was. Accessibility permission is
required.

### `mimi action focus_display <number|next|prev>`

Make a display the active one and focus the window in front on it. Displays
are counted as `move_window_to_display` counts them. `next` and `prev` step
from the display holding the frontmost window and wrap. A display with no
window on its active space becomes the active display for the menu bar and
the next window that opens, and focus stays where it was. Accessibility
permission is required.

### `mimi action resize_window [preset] [flags]`

Resize and reposition the frontmost window, or the window named with
`--number <n>`. mimi follows the macOS tiled
window margins setting, with full margins on screen edges and half margins on
split edges. A window too small to give up its margins gets the requested size
with no margins.

Give a preset or at least one flag besides `--number`. Without either, the
command fails and the window stays as it is. `--anchor cc` centres a window and
keeps its size.

**Presets:**

| Preset         | Effect                               |
| -------------- | ------------------------------------ |
| `left-half`    | Fill the left half of the screen     |
| `right-half`   | Fill the right half of the screen    |
| `top-half`     | Fill the top half of the screen      |
| `bottom-half`  | Fill the bottom half of the screen   |
| `top-left`     | Fill the top-left quadrant           |
| `top-right`    | Fill the top-right quadrant          |
| `bottom-left`  | Fill the bottom-left quadrant        |
| `bottom-right` | Fill the bottom-right quadrant       |
| `left-third`   | Fill the left third of the screen    |
| `center-third` | Fill the middle third of the screen  |
| `right-third`  | Fill the right third of the screen   |
| `left-two-thirds`  | Fill the left two thirds of the screen  |
| `right-two-thirds` | Fill the right two thirds of the screen |
| `center`       | Center window at 60% x 80% of screen |
| `fill`         | Fill entire screen                   |
| `restore`      | Not a size. Puts the window back where it was before mimi resized it, until you move or resize it yourself. Needs the daemon, and takes no flag but `--number` |

**Cycling.** With `--cycle`, repeated presses of `left-half` or `right-half`
step through half, two thirds, a third, then half again. mimi picks the step
from the window's current size, so cycling works with or without the daemon.
A window at none of those sizes starts at the half. `--cycle` takes no size,
position or anchor flag, and only those two presets accept it.

**Custom sizing flags:**

| Flag                     | Description                            |
| ------------------------ | -------------------------------------- |
| `--width, -w <points>`   | Absolute window width in points        |
| `--height <points>`      | Absolute window height in points       |
| `--width-percent <pct>`  | Width as percentage of screen (0-100)  |
| `--height-percent <pct>` | Height as percentage of screen (0-100) |

**Positioning flags:**

| Flag           | Description              |
| -------------- | ------------------------ |
| `--x <points>` | Absolute X position      |
| `--y <points>` | Absolute Y position      |
| `--anchor, -a` | Anchor point (see below) |

An anchor is two letters, vertical then horizontal. It names the point of the
window that mimi places at the computed position:

```
tl  tc  tr       (top-left, top-center, top-right)
cl  cc  cr       (center-left, center-center, center-right)
bl  bc  br       (bottom-left, bottom-center, bottom-right)
```

**Margin control:**

| Flag          | Effect                                          |
| ------------- | ----------------------------------------------- |
| `--margin`    | Enable tiled margins (overrides system setting) |
| `--no-margin` | Disable tiled margins                           |

Give one or neither. Omitting both follows the system setting. mimi rejects
both together.

**Relative flags:**

| Flag   | Effect                                                    |
| ------ | --------------------------------------------------------- |
| `--dx` | Move the window right by that many points, left if negative |
| `--dy` | Move the window down by that many points, up if negative    |
| `--dw` | Make the window wider by that many points, narrower if negative |
| `--dh` | Make the window taller by that many points, shorter if negative |

A relative flag starts from the window's current frame and involves no
preset, anchor or margin. It takes no other flag, and a size never goes under
one point.

**Examples:**

```bash
mimi action resize_window left-half
mimi action resize_window --dx -50
mimi action resize_window --dw 100 --dh -40
mimi action resize_window center
mimi action resize_window --width 800 --height 600 --anchor cc
mimi action resize_window --width-percent 50 --height-percent 75 --anchor tl
mimi action resize_window --width 1024 --height 768 --x 100 --y 50 --anchor tl
mimi action resize_window left-half --no-margin
mimi action resize_window left-half --cycle
mimi action resize_window center --width-percent 80 --height-percent 90
mimi action resize_window left-half --number 4242
```

### `mimi action close_window`

Press the close button of the frontmost window, or of the window named with
`--number`. The application decides what follows, as it does for Command-W.
It may ask to save, or keep the window open.

### `mimi action minimize_window`

Minimize the frontmost window, or the window named with `--number`, to the
Dock. A minimized window leaves the active space's window list, so
`focus_window` and the tiling layouts no longer see it.

### `mimi action unminimize_window --number <n>`

Restore the window with that number from the Dock and bring it to the front.
A minimized window is on no space's window list, so the number is required.
`mimi query minimized` lists the candidates.

### `mimi action fullscreen_window`

Put the frontmost window, or the window named with `--number`, into native
full screen, or take it out when it is there already. macOS animates the
change and gives the window a space of its own, which tiling leaves alone.

| Flag         | Effect                                                              |
| ------------ | ------------------------------------------------------------------- |
| `--number <n>` | Act on the window with that window-server number instead of the frontmost |

```bash
mimi action close_window
mimi action minimize_window --number 4242
mimi action fullscreen_window
```

### `mimi action apply_frames [--file path]`

Move and resize several windows on the active space in one action. The frames
come as a JSON array on stdin or from `--file`. Each entry names a window by
the `number` from `mimi query windows` and gives its frame in window
coordinates. Accessibility permission is required.

```
[{"number":4242,"frame":{"x":0,"y":25,"width":720,"height":875}},
 {"number":4243,"frame":{"x":720,"y":25,"width":720,"height":875}}]
```

The action attempts every frame in order. It fails when any frame did not
land, and names each window it could not place and why. mimi rejects the
payload before anything moves when it is empty, is followed by a second JSON
document, names a window twice, names window 0, or gives a frame without a
positive width and height.

When an application is not responding, the daemon stops waiting for it after
250 ms and the command succeeds. The window takes the latest frame it was given
when the application responds again. The daemon logs a warning when the
application does not respond in time. Without the daemon, the command waits and
fails instead. `resize_window` and `move_window_to_display` do the same.
Without `--number`, they change the window that was in front when you ran them,
even if you focus another window before the application responds. A window that
reaches another display late does not make that display the active one.

A tiling script needs only this action, `mimi query windows` and
`mimi query displays`. It lists the windows, decides where each goes, and
applies the frames. `mimi tiling init` copies some that do.

```bash
mimi action apply_frames < frames.json
mimi action apply_frames --file frames.json
my-layout | jq .frames | mimi action apply_frames
```

---

## Queries

Queries read the desktop and print one line of JSON on stdout. They never
move focus, a window, or a space. A failed query prints nothing on stdout.

A running daemon answers the query, which is faster because the daemon is
already connected to the macOS window server. The CLI reads the desktop itself
when no daemon runs, when the daemon does not answer, and with `-v`.

```bash
mimi query space
mimi query window
mimi query windows
mimi query displays
mimi query margins
```

Pipe through `jq` to pick one field:

```bash
mimi query space | jq .index
```

### `mimi query space`

The active space and the space count, in the 1-based ordering `mimi action space`
takes. `index` is the space in front on the display with keyboard focus,
which is the display holding the active menu bar. The pointer can be on
another display. Needs no Accessibility permission.

```
$ mimi query space
{"index":2,"count":5}
```

### `mimi query spaces`

Every Mission Control space, in the 1-based ordering `mimi action space`
takes. `id` is the window server's identifier for the space and survives
reordering. `display` is the display the space belongs to, numbered as
`move_window_to_display` counts them. `visible` marks the space in front on
its display, and `focused` is the index into `spaces` of the one in front on
the display with keyboard focus, or -1. `windows` lists the real, unminimized
windows on the space by number, front to back. Needs no Accessibility
permission.

```
$ mimi query spaces
{"focused":1,"spaces":[{"index":1,"id":1,"display":1,"visible":false,"fullScreen":false,"windows":[]},{"index":2,"id":5,"display":1,"visible":true,"fullScreen":false,"windows":[4242]}]}
```

### `mimi query window`

The frontmost window, with the fields each window in `mimi query windows`
has. `order` is always 0. The frame is in window coordinates. The origin is
the top-left of the primary display, and y grows downward. While the
application in front is too busy to answer, the daemon reports its first
window in the stacking order. Accessibility permission is required.

```
$ mimi query window
{"number":4242,"pid":501,"app":"Safari","bundleId":"com.apple.Safari","title":"Start Page","frame":{"x":100,"y":50,"width":1024,"height":768},"order":0,"space":2,"display":1}
```

### `mimi query windows`

Every focusable window on the active space, in `focus_window` cycle order.
`focused` is the index of the focused window, or -1. `number` is the window
server's number for the window. It stays the same for the window's lifetime,
and `apply_frames` takes it. `order` is the window's place in the stacking
order, 0 for the frontmost. This differs from the cycle order of the list.
`space` is the space the window is on, as `mimi action space` counts them,
or 0 for a window assigned to every space. `display` is the display holding
the window's center, as `move_window_to_display` counts them. A window whose
frame cannot be read is left out. While an application is too busy to answer,
the daemon reports the last title it knows for that application's windows.
Accessibility permission is required.

```
$ mimi query windows
{"focused":0,"windows":[{"number":4242,"pid":501,"app":"Safari","bundleId":"com.apple.Safari","title":"Start Page","frame":{"x":0,"y":25,"width":1440,"height":875},"order":0,"space":2,"display":1}]}
```

### `mimi query minimized`

Every minimized window of every application, from any space. These are the
windows `mimi query windows` leaves out. `number` is what
`unminimize_window --number` takes. While an application is too busy to answer,
the daemon reports the minimized windows it last listed. Accessibility
permission is required.

```
$ mimi query minimized
{"windows":[{"number":4242,"pid":501,"app":"Safari","bundleId":"com.apple.Safari","title":"Start Page"}]}
```

### `mimi query displays`

Every connected display, numbered as `move_window_to_display` counts them.
`frame` is the whole display and `visible` excludes the menu bar and Dock.
Both are in window coordinates. Needs no Accessibility permission.

```
$ mimi query displays
[{"index":1,"id":1,"frame":{"x":0,"y":0,"width":1440,"height":900},"visible":{"x":0,"y":25,"width":1440,"height":875}}]
```

### `mimi query margins`

The macOS tiled-window margins setting. `size` is in points. Needs no
Accessibility permission.

```
$ mimi query margins
{"enabled":true,"size":8}
```

---

## Tiling

The daemon runs the layout program named in `[tiling]` on window events. See
[TILING.md](TILING.md) for the guide and
[CONFIGURATION.md](CONFIGURATION.md#tiling) for the settings. mimi ships no
layout. `mimi tiling init` copies some to start from.

Tiling needs Accessibility permission. Animating the moves
(`[tiling.animation]`) needs no further permission. See
[CONFIGURATION.md](CONFIGURATION.md#animation).

### `mimi tiling init [--dir <path>] [--force]`

Copy the example layouts of this mimi version to `tiling` beside the config,
which is `~/.config/mimi/tiling` by default, and print the config lines that
turn one on. The copies are yours to change.

mimi refuses when one of the files is already there, and writes nothing.
`--force` replaces those files and leaves any other file in the directory alone.
mimi does not replace a file that is a symlink or is in a symlinked directory,
as a dotfiles manager makes, even with `--force`. `--dir` writes them somewhere else, for example to compare a
newer version with your copy.

```bash
mimi tiling init
mimi tiling init --dir /tmp/mimi-layouts && diff -r ~/.config/mimi/tiling /tmp/mimi-layouts
```

### `mimi tiling preview [--input]`

Run `tiling.layout` once for each display that has a window, with a `preview`
event and a null state, and print what it returned without applying it. This
runs whether or not `tiling.enabled` is set. With `--input`, mimi prints the
JSON each run would receive and does not run the layout. Accessibility
permission is required.

```
$ mimi tiling preview
[{"display":1,"space":2,"frames":[{"number":4242,"frame":{"x":8,"y":33,"width":1904,"height":1034}}],"state":null}]
$ mimi tiling preview --input | jq '.[].windows[].app'
```

### `mimi tiling relayout`

Run the layout once with a `relayout` event and apply the frames. With a
daemon, its engine runs the layout with the state it holds, and
`tiling.enabled` must be set. Without one, the layout runs in the CLI with a
null state. Accessibility permission is required.

### `mimi tiling cmd <name> [args...]`

Send a named command to the layout. mimi gives the name no meaning. The layout
reads `name` and `args` from a `command` event and decides what to do, which
is how a layout defines its own hotkeys. The example master-stack layout
answers `swap` and `ratio +0.05`. Everything after the name goes to the layout,
including arguments that start with `-`. The command is routed the same way
as `relayout`. mimi rejects a blank name. Accessibility permission is required.

```bash
mimi tiling cmd swap
mimi tiling cmd ratio +0.05
```

### `mimi tiling windows`

Print whether mimi tiles now and who places each window on the spaces in front,
as one line of JSON.

```
$ mimi tiling windows
{"mode":"on","layout":"bsp","tiled":[4242,4243,4244],"floating":[4245],"keptOut":[4246],"stacks":[[4242,4243]]}
```

| Field | Description |
| --- | --- |
| `mode` | `on`, `paused` or `off` |
| `layout` | The layout the window in front is in |
| `tiled` | The windows a layout places, stacked ones among them |
| `floating` | The windows a layout leaves alone, as after `float_window` |
| `keptOut` | The windows a rule with `manage = false` keeps from the layout |
| `stacks` | The windows of each stack, in the order of its tabs |

The numbers are the ones `mimi query windows` reports. A window in full screen,
or on a display with no layout, is in no list. You place every window yourself
while the mode is `paused` or `off`, so the lists are empty then. The lists
come from the last run of the layout, which the daemon holds. Without a daemon
the mode is `off`. Needs no Accessibility permission of its own.

### `mimi tiling layout [name|next|prev|default]`

Switch the space in front to another layout, and lay its windows out. Any other
space keeps the one it has.

```bash
mimi tiling layout bsp        # the layout of that name
mimi tiling layout next       # the next one, by name. prev goes the other way
mimi tiling layout default    # back to the one the config names
```

The layouts are the ones the config names and the other scripts beside them that
you can run, less `rules.py`, which the example layouts share. **Layout** in the
menu bar menu lists the same ones. When two have the same name, the second is
`bsp-2`.

mimi does not change the config. The switch stays with the space when you add or
remove others, and lasts until the daemon restarts or the config names other
layouts. To keep it, set `layout`, or a
`[[tiling.layouts]]` entry for the space.

With no name, it prints the layouts as one line of JSON:

```
$ mimi tiling layout
{"current":"bsp","default":"strip","layouts":["bsp","columns","strip"],"commands":["focus","swap","togglemax"]}
```

`commands` is what `mimi tiling cmd` can send to the current layout. It is left
out until the layout has run, and for a layout that lists none.

It needs a running daemon.

### `mimi tiling state`

Print, as one line of JSON, the state the running daemon's engine holds. There
is one entry per display and space it has run the layout for, with the state
the layout last returned there. `unmanaged` lists the windows the layout said
it is not managing. `minSizes`, when present, is the smallest size each window
has been seen to accept, by number, which is what the layout is handed as each
window's `minSize`. `appMinSizes` is the same by bundle identifier, the largest
any window of the application has shown, which a new window of that
application is handed before it has refused anything, and which survives a
restart in `minsizes.json` beside the socket file.

```
$ mimi tiling state | jq -c
{"spaces":[{"display":1,"displayId":7,"spaceId":5,"space":2,"state":{"ratio":0.6}}],"unmanaged":[4243],"minSizes":{"4242":{"width":800,"height":0}}}
```

The display and the space are each named twice. `displayId` and `spaceId` are
the window server's own identifiers. The engine files state under them.
`display` is the display as every command counts it, or `0` when it is not
connected. `space` is the space's current position in Mission Control, or `0`
when it is not in front on any display.

This reads the daemon's memory, not the desktop, so it needs a running daemon.
With none, it prints an empty state and says so on stderr, because a layout
run from the CLI gets a null state and keeps none. Needs no Accessibility
permission of its own.

### `mimi tiling pause`, `resume`, `toggle`

`pause` stops mimi from placing windows until `resume`. Every window stays
where it is, the tab bars and the drop zone go away, and `move_window`,
`maximize_window` and `focus_window` treat every window as untiled. `toggle`
pauses, or resumes when paused, so one hotkey does both.

mimi keeps what the layout remembers, and `resume` puts the windows back where
the layout had them. Reloading the config does not end a pause. Restarting the
daemon does. `mimi status` shows `tiling paused`, and its JSON has
`tilingPaused`. While paused, `mimi tiling cmd` and `mimi tiling relayout` are
errors. Needs a running daemon.

### `mimi tiling tab <next|prev|out|close-others>`

Do with the keyboard what the tab bar does with the mouse, for the stack the
window in front is in.

| Word | Description |
| --- | --- |
| `next` | Show the next tab, and the first after the last |
| `prev` | Show the previous tab |
| `out` | Take the window in front out of the stack |
| `close-others` | Close every other window in the stack. One that asks whether to save comes to the front |

They work with any layout that names its stacks, and with the tab bar off. The
command fails when the window in front is in no stack. Needs a running daemon.

### `mimi tiling reset [--all]`

Forget what the layout returned for the space in front on each display, and
which windows float there, so the next pass starts from a null state and tiles
them all. With `--all`, forget every
space the daemon remembers. Either way, forget every minimum size the engine
has learned, the applications' included, and empty `minsizes.json`. Prints how
many spaces it forgot, as `{"dropped":N}`.

```bash
mimi tiling reset
mimi tiling reset --all
```

Use this when a layout's state has gone wrong, for example a tree that no
longer matches the windows, or when an application's minimum size has shrunk
with an update and the engine still holds the old one. Restarting the daemon
clears the state for every display at once, and keeps the minimums. This
command lays nothing out. The next event runs the
layout, or `mimi tiling relayout` runs it now. Needs a running daemon.

---

## The daemon

### `mimi start`

Start the daemon, which does tiling, hooks, borders and the menu bar.
On first run without a config file, mimi offers to create one.

```bash
mimi start
mimi start -c /path/to/config.toml
```

### `mimi stop`

Stop the running daemon via SIGTERM. With no PID file, or one that names a
process other than a running mimi, it prints that mimi is not running and exits
0. launchd starts a daemon it keeps running again a moment later. `mimi stop` then
says so, with the command that stops the service, `mimi services stop` for
mimi's own. **Quit Mimi** in the menu bar menu quits either way, until the next
login.

### `mimi status`

Show whether the daemon is running, whether this CLI holds Accessibility
permission, and whether the IPC socket is available. When a daemon answers,
more lines say which build it is, how long it has run, which config it runs,
what that config turns on, and whether the daemon itself holds Accessibility:

```
$ mimi status
mimi: running (pid 4774)
accessibility (this CLI): granted
ipc: socket available at /Users/me/.local/share/mimi/mimi.sock
daemon: v0.20.0, up 2h3m0s, config /Users/me/.config/mimi/config.toml
features: 3 hook(s), tiling on, drop zone on, tab bar off, borders on, focus follows mouse off, systray off
accessibility (daemon): granted
last reload: applied 5m0s ago (fsnotify)
```

The last line appears once the daemon has reloaded. It says whether the
config applied, when, and what triggered it, `fsnotify` for a save and
`sighup` for `mimi config reload`, the systray, or a signal sent by hand. A
failed reload adds the reason, and a reload that changed settings it cannot
apply lists them on the lines after it.

A `layout` line appears while a layout does not work. It names the layout, says
since when, and ends with the last line of its error:

```
layout: bsp stopped working at 10:42:07: NameError: name 'gap' is not defined: exit status 1
```

The two Accessibility lines can differ. macOS grants the permission per
binary, and a CLI run from a terminal asks on the terminal's behalf. Hooks,
tiling and borders run in the daemon, so they need the daemon's grant.

A daemon left running across an upgrade is another build than the CLI
asking, and the daemon line says so instead. Restart it so both run the same
build.

`--json` prints the same facts as one line of JSON. `daemon` is what the
daemon reports about itself, absent when none answered, and `daemonError`
says why a daemon on the socket could not be asked.

```
$ mimi status --json | jq -c '{running, socketAvailable, version: .daemon.version}'
{"running":true,"socketAvailable":true,"version":"v0.20.0"}
```

### `mimi doctor`

Run the checks [Troubleshooting](TROUBLESHOOTING.md) walks through, one line
each, and print the fix under any that fails:

```
$ mimi doctor
ok    config               /Users/me/.config/mimi/config.toml
ok    accessibility        granted
FAIL  daemon               stale PID file at /Users/me/.local/share/mimi/mimi.pid (pid 4242 is gone)
      fix: mimi start overwrites it
skip  daemon accessibility no daemon to ask
skip  socket               no daemon to reach
skip  daemon build         no daemon to ask
ok    service              loaded and running (pid 4310)
warn  hook commands        not on the service PATH: sketchybar
      fix: set settings.service_path and run mimi services install, or call the command by absolute path
ok    log file             /Users/me/.local/share/mimi/mimi.log
ok    layout               python3 ~/.config/mimi/layouts/bsp.py: 2 frames for 2 windows
ok    space switch         macOS 27 encoding
```

The checks are the config parsing, the CLI's Accessibility, the daemon, the
daemon's own Accessibility, its socket,
whether the daemon is the same build as the CLI asking, the launchd service, which names the agent running the daemon when it is not
mimi's own (the Nix modules install their own), whether every hook command resolves on the `PATH` the
service runs hooks with, whether mimi can write the log file, whether every
layout the config names answers a sample input with frames, and which dock
swipe encoding a space switch uses on this macOS. On macOS 27 and later the
last check fails while Swipe between full-screen applications is off in
Trackpad settings.

The layout check runs each layout once, as `mimi tiling preview` would, on
a made-up desktop of two windows on one display. It reads no window, so it
needs no Accessibility, and it catches a layout that cannot be run, exits
with an error, times out, prints something other than the output contract,
or prints nothing. A layout named for one display or space in
`[[tiling.layouts]]` gets a line of its own. A `warn` is something
worth knowing that stops nothing. The command exits 1 when any check fails.

`--json` prints the checks as one line of JSON instead, for a script to read.
Each has a `name`, a `status` of `ok`, `warn`, `fail` or `skip`, a `detail`,
and a `fix` when there is one. The exit code is the same.

```
$ mimi doctor --json | jq -c '.[0]'
{"name":"config","status":"ok","detail":"/Users/me/.config/mimi/config.toml"}
```

---

## Hooks

`list` and `fire` read the config from disk and need no daemon. `tail` asks
the running daemon for its events and needs one.

### `mimi hooks list`

Print each hook kind that has at least one hook, with every entry under it:
its position within the kind, its command, and the filters and settings on
it.

```
$ mimi hooks list
on_app_activate
  [0] sketchybar --trigger front_app
      app=!Finder
  [1] echo active: $mimi_APP_NAME
      async
on_space_changed
  [0] sketchybar --trigger space_change
```

The position is the `index` the daemon's debug log names in `hook matched`
and `hook skipped`.

### `mimi hooks fire <kind> [flags]`

Build an event of one kind from the flags and run the kind's hooks against
it in this process, one after another, the way the daemon runs them: through
`settings.hook_shell`, with the `mimi_*` variables set and the event on
stdin, under each hook's timeout. It reports every hook, matched or not,
with a matched hook's output indented under it.

```
$ mimi hooks fire on_app_activate --app Safari --bundle-id com.apple.Safari
[0] matched, ok in 12ms
    active: Safari
[1] skipped: app filter mismatch
```

The kind is a `[hooks]` key such as `on_app_activate`, or the event name the
daemon logs such as `app_activate`. The flags describe the event:

| Flag | Sets |
| --- | --- |
| `--app` | `mimi_APP_NAME` |
| `--bundle-id` | `mimi_BUNDLE_ID` |
| `--pid` | `mimi_PID` |
| `--title` | `mimi_WINDOW_TITLE` |
| `--number` | `mimi_WINDOW_NUMBER` |
| `--display` | `mimi_DISPLAY_INDEX`, which a `display` filter reads |
| `--extra key=value` | `mimi_KEY`, for a variable the kind carries. Repeatable. `--extra space_index=2` is what a `space` filter reads. |

A hook marked `async` runs in turn here like the rest. The command exits 1
when a matched hook fails or times out, and 0 otherwise, including when no
hook matched.

### `mimi hooks tail [--kind <kind>]...`

Stream the events the running daemon publishes, one line of JSON each, until
Ctrl-C. Each line is the document a hook reads on stdin. This is what the
hooks see before any filter, so it answers whether an event fires at all and
what it carries, with no hook bound and no log level change.

```
$ mimi hooks tail --kind app_activate --kind workspace_changed
{"id":"...","kind":"app_activate","appName":"Safari","bundleId":"com.apple.Safari","pid":501,"at":"..."}
{"id":"...","kind":"workspace_changed","at":"...","extra":{"space_index":"2","space_count":"9","windows_count":"4","info":"..."}}
```

`--kind` keeps only those kinds, as a `[hooks]` key or the event name, and
may repeat. Without it every hookable kind streams. While the command runs,
the daemon watches for every kind of event, including kinds no hook or
feature in the config asks for. When it exits, the daemon goes back to
watching only what the config asks for. Window events still need the daemon's Accessibility grant. The
daemon's internal events never appear. A client that falls more than 64 events behind loses
the rest until it catches up. Needs a running daemon, and fails at once
without one.

---

## Service management

### `mimi services install`

Install mimi as a launchd user agent that starts at login.

```bash
mimi services install
```

The plist is a snapshot of the config at install time. Run install again to
bring the service in line with a changed config. Install is idempotent, and
prints which of these happened:

| Output                                       | What happened                                                              |
| -------------------------------------------- | -------------------------------------------------------------------------- |
| `Service installed and loaded successfully`  | The plist was written and the service loaded.                              |
| `Service plist updated and service reloaded` | The plist was replaced and the service reloaded.                           |
| `Service already up to date`                 | Nothing was written or reloaded.                                           |

The plist also sets:

- The daemon's stdout and stderr, captured beside `settings.log_file` and
  emptied at each start. When `log_file` is unset or not an absolute path,
  they go to `/tmp/mimi.log` and `/tmp/mimi.err.log`. See
  [Troubleshooting](TROUBLESHOOTING.md#where-a-service-installed-daemons-console-output-lands).
- The service `PATH`, from
  [`settings.service_path`](CONFIGURATION.md#service_path). Only this command
  applies a change to it.

Before loading a replacement plist, install unloads the running service and
waits up to five seconds for it to be gone. If the wait runs out, or
`launchctl` stops answering, the install fails with the old plist untouched.
Ctrl-C leaves it in the same state. A load that fails after the plist is
written leaves the plist on disk, and running install again retries only the
load.

Install refuses in three cases: the path
`~/Library/LaunchAgents/com.y3owk1n.mimi.plist` holds something other than a
regular file (such as a Nix-managed symlink), `com.y3owk1n.mimi` is loaded
with no plist of mimi's behind it, or `launchctl` cannot be run. The
nix-darwin and home-manager modules register under their own labels. See
[INSTALLATION.md](INSTALLATION.md#post-installation).

### `mimi services uninstall`

Remove the launchd agent. A service that is not loaded is uninstalled without
complaint. When a loaded service cannot be unloaded, or `launchctl` could not
say whether it is loaded, the command keeps the plist and fails. Run it again
once the unload works. `uninstall` waits up to five seconds for the service to
unload.

### `mimi services start` / `stop` / `restart` / `status`

Control the launchd service directly.

`stop` unloads the service and disables it, so it stays stopped across logins
until `start`. A plain `mimi stop` does not last, because the service keeps
mimi alive and launchd starts it again a moment later. `start` enables the
service again and loads it, which starts mimi. A stopped service keeps its
plist, so `restart` on one says to run `start`. `stop` waits up to five seconds
for the service to unload, so `start` can follow it right away.

`restart` checks that a job is loaded, then restarts it with one
`launchctl kickstart -k`:

```
$ mimi services restart
Error: [SERVICE_FAILED] there is no loaded service to restart; run `mimi services install` first
```

These commands manage the service `mimi services install` sets up. When another
installer's launchd job runs mimi instead, such as one from a Nix module,
`status` names that job on its last line. `install` and `start` then change
nothing, exit 1, and say what to do about that job. So do `stop` and `restart`,
unless mimi's own service is installed too.

`status` reports whether the service is loaded and whether it is running as
separate facts, because `KeepAlive` relaunches a crashing daemon and keeps it
loaded:

```
Service loaded and running (pid 1478)
Service loaded but not running (last exit status 1)
Service loaded
Service stopped (run `mimi services start` to start it)
Service not loaded
Service state unknown: launchctl could not be run
```

The bare `Service loaded` means neither a PID nor an exit status was
available. The last line means `launchctl` itself could not be run, so
nothing is known about the service. Below the state line, `status` lists the
captured console streams and their sizes. Each holds one run's output:

```
Captured stdout: /Users/me/.local/state/mimi/mimi.out.log (2.0 KB)
Captured stderr: /Users/me/.local/state/mimi/mimi.err.log (not created yet)
```

See [TROUBLESHOOTING.md](TROUBLESHOOTING.md#reading-mimi-services-status).

---

## Configuration management

### `mimi config init`

Write the default config to the config path (`~/.config/mimi/config.toml`
unless `--config` or `XDG_CONFIG_HOME` says otherwise). It refuses when a
config is already there. `--force` replaces it with the default.

### `mimi config validate`

Parse and validate the config. When the config is valid, it prints the hook
count and exits 0. When it is not, it prints the problems on stderr and exits 1.
A key under `[hooks]` that names no hook kind fails here, and so does any
other key mimi does not recognize, such as a misspelled setting or a field of a
hook entry. The daemon only warns about such a key, by count, and runs the
rest.

```
$ mimi config validate
Config invalid:
  tiling.enabeld: not a recognized setting
  hooks.on_window_focussed: not a recognized hook kind

Recognized hook kinds:
  on_app_activate
  ...
```

### `mimi config dump`

Print the resolved config as JSON.

### `mimi config reload`

Send SIGHUP to the running daemon, found through `settings.pid_file`, so it
reloads the config without a restart, then wait up to five seconds for the
daemon to report how the reload went and print it:

```
$ mimi config reload
Configuration reloaded
Restart the daemon to apply: settings.log_level
```

A config the daemon could not apply is an error, exit code 1, with the
reason. The daemon keeps the config it had. The second line lists settings
the reload changed that need a restart, and another line lists those that
need `mimi services install`.

It also runs your tiling layouts from their files again, so use it after you
edit a layout. **Reload Config** in the menu does the same.

When the CLI cannot reach the daemon over its
socket, the daemon still gets the signal, and the command prints
`Configuration reload requested`. When the daemon reports nothing within
five seconds, the command fails and says to read the daemon's log.

---

## Shell completion

### `mimi completion <bash|zsh|fish|powershell>`

Print a shell completion script. See
[INSTALLATION.md](INSTALLATION.md#shell-completions) for where to put it.

Tab offers the commands and flags, and the words a command takes, such as the
presets of `resize_window`. With the daemon running, `mimi tiling layout` offers
your layouts and `mimi tiling cmd` offers the commands of the current one.
