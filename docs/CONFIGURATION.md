# Configuration

mimi reads one TOML config file. The first of these that exists wins:

1. The path given with `--config` (or `-c`)
2. `$XDG_CONFIG_HOME/mimi/config.toml`
3. `~/.config/mimi/config.toml`
4. `mimi.toml` in the current directory

When none exists, commands use `$XDG_CONFIG_HOME/mimi/config.toml` if that
variable is set, and `~/.config/mimi/config.toml` otherwise.

```bash
mimi config init       # write the default config if none exists, --force replaces one
mimi config validate   # check for errors
mimi config dump       # print the loaded config, defaults filled in, as JSON
mimi config reload     # reload the running daemon and report how it went
```

`mimi config dump` prints camelCase JSON keys, such as `hookTimeoutSecs`.

---

## Reloading

`mimi config reload`, the systray's reload item, and an edit to the config
file on disk all trigger the same reload. A bad config (for example an invalid
`title` regex) is rejected whole. The previous config stays in place and the
failure is logged. `mimi config reload` prints how the reload went, and
`mimi status` shows the last one, whatever triggered it.

`mimi config reload` and the systray's item also run your layouts from their
files again, for when you edited one. Saving the config does not.

**Reloadable**. Every reload picks these up:

- `settings.hook_timeout_secs`
- `settings.hook_shell`
- `settings.resize_debounce_ms`
- `[hooks]` (every hook kind)
- `[tiling]` (every field)
- `[border]` (every field)
- `[mouse]` (every field)
- `[appearance]` (every field)

**Restart-only**. The daemon reads these once at startup. Restart it to apply
them, with `mimi stop && mimi start`, or `mimi services restart` for the
installed service:

- `settings.log_file`
- `settings.event_log_file`
- `settings.log_level`
- `settings.log_format`
- `settings.max_hook_workers`
- `settings.pid_file`
- `settings.socket_file`
- `systray.enabled`
- `systray.show_space_number`

**Reinstall-only**. `mimi services install` writes this into the launchd
plist. Run it again to apply a change. A restart does not apply it:

- `settings.service_path`

A reload still applies everything reloadable. It then logs a warning that
names the settings it could not apply and what each needs. This example
leaves out the time and source location that start each line:

```text
WARN config reloaded, restart required for changed restart-only settings trigger=sighup restart_only=["settings.log_level","settings.max_hook_workers"]
WARN config reloaded, run `mimi services install` for changed reinstall-only settings trigger=sighup reinstall_only=["settings.service_path"]
```

The daemon compares against the config it started with, so the warning
repeats on every reload until the file and the running daemon agree. With
`systray.enabled = true`, a line under **Reload Config** shows the last
outcome (`Reloaded 14:32`, `Reloaded 14:32 — restart required`,
`Reloaded 14:32 — run mimi services install`, `Reload failed 14:32`). There is no
line before the first reload. Under a failed one is the line of the file that is
wrong, when mimi knows it, and the command that gives the reason,
`mimi config validate`, with `--config` when the daemon runs with another file. The
title in the menu bar then has a warning sign until a reload succeeds.

---

## Settings

```toml
[settings]
log_file = "~/.local/share/mimi/mimi.log"   # optional; omit for console-only. restart-only
event_log_file = "~/.local/share/mimi/mimi.events.jsonl" # optional; off unless set. restart-only
log_level = "info"                           # debug | info | warn | error. restart-only
log_format = "text"                          # text | json, console output only. restart-only
hook_timeout_secs = 10
hook_shell = "/bin/sh"
max_hook_workers = 4                         # restart-only
pid_file = "~/.local/share/mimi/mimi.pid"    # restart-only
socket_file = "~/.local/share/mimi/mimi.sock" # restart-only
resize_debounce_ms = 250                     # on_window_resize and on_window_move debounce window
service_path = "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin" # PATH for the installed service. reinstall-only
```

`log_format` selects the console output only. `text` writes one line per
entry, with the time, the level, the subsystem, the message, and each field as
`key=value`. The subsystem is a name such as `tiling`, `hooks`, or `observe`.
For the daemon itself it is the source file and line instead. mimi colors the
level when the console is a terminal. `json` writes one JSON object per entry.
The `log_file` log is always JSON, so you can pipe it through `jq`. An
unrecognized `log_format` logs a warning and falls back to `text`. An
unrecognized `log_level` logs a warning and falls back to `info`.

### socket_file

The Unix socket the daemon listens on. Every `mimi action` reads `socket_file`
from its config and checks it:

- When a daemon is listening, the action runs on the daemon.
- When nothing is listening, the CLI runs the action in its own process.

If the daemon's socket and the CLI's config disagree, actions run directly
without any message. See
[Troubleshooting](TROUBLESHOOTING.md#mimi-action-runs-but-seems-to-ignore-the-running-daemon).

The daemon also writes `minsizes.json` to the socket's directory. It holds the
minimum sizes tiling has learned per application, so a restart lays those
windows out right the first time. See [Tiling](TILING.md#when-nothing-happens), item 7.

### service_path

`mimi services install` writes this `PATH` into the launchd plist. The
installed daemon and every hook it runs inherit it. Set it when a hook works
from your shell but not under the service, because a login shell's `PATH`
never reaches a launchd agent.

```toml
[settings]
service_path = "/Users/me/.local/bin:/run/current-system/sw/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"
```

- It replaces the whole `PATH`. Keep the directories you still need.
- Write absolute directories. `~` is not expanded here.
- Run `mimi services install` after changing it. A restart keeps the old `PATH`.
- `mimi start` run by hand ignores it and inherits the caller's `PATH`.
- The nix-darwin and home-manager modules render their own agent. Set
  `services.mimi.extraEnvironment.PATH` there instead.

### Debug logging

`log_level = "debug"` logs one `"event"` line per routed event and one
`"hook matched"` or `"hook skipped"` line per hook on that kind. These lines
carry only counts, IDs, kinds, PIDs, booleans, and the hook's `index` within
its kind. mimi never logs window titles or `run` commands.

`event_log_file` is off unless you set it. When set, mimi writes every event
to that file as one line of JSON, the same document a hook gets on stdin,
window titles included. It rotates the file with the same limits as
`log_file`.

One exception: at `debug`, the `"hook ok"` line includes the hook's captured
stdout and stderr as `output` (trimmed, capped at 64 KiB). A hook that fails or
times out logs its output the same way, on a `"hook output"` line after the
warning. At `info` and above no hook output reaches the log.

---

## Systray

```toml
[systray]
enabled = true                 # restart-only
show_space_number = false  # show active space number in menu bar. restart-only
```

With `[tiling]` enabled, **Tile Windows** has a checkmark while mimi tiles.
Choosing it pauses tiling, and choosing it again resumes, as `mimi tiling toggle`
does. The title in the menu bar is dimmed while tiling is paused. **Layout** names
the layout the window in front is in. Its submenu switches the space in front to
another one, as `mimi tiling layout` does, and shows when there are others beside
it. **Turn On
Accessibility for Mimi** shows only when macOS does not let mimi control windows,
and opens the setting. **Tile Windows** is gray then.

When a layout crashes, times out or prints something mimi cannot read, the title
gets a warning sign. **Fix Layout** then takes the place of the layout's name,
with the last line of the error. Choosing it opens the layout's script in your
text editor, or the config when the command line there is all there is. The
warning goes away the next time the layout answers.

**Open Config** in the menu opens the config file in the application macOS uses
for `.toml` files, or in your default text editor when there is none. **About
Mimi** shows the version.

`show_workspace_number` is the old name of `show_space_number` and still works.
With `show_space_number` on and more than one display, the title shows the space
in front on every display, such as `1 | 10`, ordered the way
`move_window_to_display` counts displays. The focused display's number is bold.
macOS draws the same title on every display's menu bar, which is why it carries
all of them. The numbers are the ones `mimi action space` takes. With one
display, or with displays sharing one set of spaces, the title is a single
number.

---

## Appearance

```toml
[appearance]
accent = "#7a9e7e"   # unset for the accent colour from System Settings
```

Write `accent` in place of `rrggbb` in any border or drop zone colour. `accent`
is the solid colour, and `#30accent` has an alpha of `30`. The defaults use it,
so `appearance.accent` alone recolours the border of the focused window and the
drop zone. It takes `#rrggbb` with no alpha, since each colour sets its own.
Unset, `accent` is the accent colour from System Settings, and the borders
change when you change it there.

`accent` does not change the inactive border or the mark over the window a drop
would act on, unless you write `accent` in those colours too. The tab bar has the
greys of a macOS tab bar and no accent colour.

With Increase Contrast on in System Settings, mimi draws borders, drop zone
outlines and tab bars with no transparency, and the outlines at least 4 points
wide. A colour that is fully transparent stays so. With Reduce Transparency on,
the drop zone does not blur.

---

## Tiling

```toml
[tiling]
enabled = true
layout = "~/.config/mimi/tiling/columns.py"
layout_mode = "oneshot"   # or "resident", one process kept running between passes
debounce_ms = 100     # settle a burst of window events into one pass
timeout_secs = 5      # kill the layout past this
command_timeout_secs = 1     # kill a before or after line the layout returned past this
relayout_on_drag = true      # a window you move or resize runs a pass too
# gap = 12                   # points between windows; unset follows the macOS tiled-window margin

[[tiling.layouts]]
display = 2                # this display runs bsp instead of the layout above
layout = "~/.config/mimi/tiling/bsp.py"

[[tiling.layouts]]
space = 3                  # this space runs monocle, on whichever display it is on
layout = "~/.config/mimi/tiling/monocle.py"

[[tiling.rules]]
app = "Finder"             # glob on the application name; ! in front negates
manage = false             # the layout never sees a window this rule names

[[tiling.rules]]
bundle_id = "com.apple.*"  # glob on the bundle identifier
title = "^Settings$"       # regular expression on the window title
manage = false

[[tiling.rules]]
narrower_than = 400        # points; both have to hold when both are set
shorter_than = 300
manage = false

[[tiling.rules]]
bundle_id = "com.tinyspeck.slackmacgap"
space = 3                  # a new Slack window opens on space 3, and focus follows

[tiling.animation]
enabled = false       # move the frames into place over time instead of at once
duration_ms = 150     # how long the move takes, 1 to 1000
easing = "ease-out"   # linear, ease-in, ease-out or ease-in-out

[tiling.dropzone]
enabled = false            # while you drag a window, show where the layout would put it
color = "#30accent"        # the zone's fill, #rrggbb, #aarrggbb or the accent colour
outline_color = "accent"   # its outline
outline_width = 2          # points, up to 32. 0 draws no outline
radius = -1                # corner radius in points. -1 follows the window, 0 is square
blur = true                # blur what is behind the zone
target_color = "#30f5a623"         # the mark over the window a drop acts on
target_outline_color = "#f5a623"   # its outline
```

mimi ships no layout. `layout` is a command line that mimi runs through
`settings.hook_shell`. The layout reads the tiling input as JSON on stdin and
prints the frames to apply as JSON on stdout. `examples/tiling/` holds layouts
that `mimi tiling init` copies, and [TILING.md](TILING.md) explains how to write
one.

`enabled = true` requires `layout` and Accessibility permission. Without the
permission, tiling stays off and the daemon logs a warning. `mimi tiling
preview` runs the layout once and prints what it would apply, whether or not
tiling is enabled.

### When a pass runs

The daemon runs the layout after `debounce_ms` of quiet following any of these
events: a window is created, closed, focused, minimized or unminimized, an
application activates, hides, unhides or quits, the space changes, or a
display is plugged in, unplugged or rearranged. It runs the layout once per
display that has a window on it.

A window you move or resize runs a pass too. The engine's own writes are moves
as well, so the engine remembers where it placed each window. It treats a move
or resize as the user's only when a placed window is somewhere else, so a layout
can read a dragged edge as a new split ratio or a drop as a swap. A move within
a second of the engine's write counts as that write settling. With
`relayout_on_drag = false`, moves and resizes run nothing, and a dragged window
stays where you drop it until the next pass.

`mimi tiling cmd` runs one pass. While that pass runs, one more command of the
same name may wait, and the daemon drops any further copies. A held key
therefore does not queue up passes.

### layout_mode

- `oneshot` (default): every pass starts a new process.
- `resident`: one process, started once. Each pass writes one line of input
  to stdin and reads one line from stdout, so an interpreted layout pays its
  startup cost once. The layout must flush after every line and exit when
  stdin closes. The daemon restarts it if it exits, backing off up to five
  seconds after repeated failures. The daemon stops it when tiling is
  disabled, when a reload changes `layout`, `timeout_secs` or
  `settings.hook_shell`, and when mimi quits. After you edit the layout, run
  `mimi config reload` to start it again.

The layouts in `examples/tiling/` work in both modes.

### A layout per display or space

`[[tiling.layouts]]` names a layout for one display, one space, or a space
while it is on a display, in place of `layout` there. `display` and `space`
are counted as `move_window_to_display` and `mimi action space` count them,
and both have to hold when both are set. Entries apply in order and the last
one that matches decides. `layout` covers whatever no entry matches, and can
be left out when every display or space is covered. A display that ends up
with no layout is not tiled.

The engine keeps state per display, space and layout, so a space switched
to another layout on a reload starts that layout from `null`, and finds the
first layout's state again when switched back. In resident mode each distinct
layout is one process, started on first use and stopped when a reload no
longer names it. Every layout runs under the same `layout_mode`,
`timeout_secs` and `gap`.

### Input and output

The input holds the JSON that `mimi query windows` and `mimi query displays`
print, narrowed to one display. It adds the display itself, the event that
woke the daemon, the space in front, the `gap` to leave, and the `state` the
layout returned last time for that display and space (`null` the first time).

`event.kind` is a hook event name, or one of `startup`, `reload`, `preview`,
`relayout` and `command`. A `command` event carries `name` and `args`, and the
layout decides what they mean. A `window_resize` or `window_move` event
carries `windows`, the numbers of the windows the user dragged.

```json
{"version":1,
 "event":{"kind":"window_created","app":"Safari","bundleId":"com.apple.Safari","pid":501},
 "display":{"index":1,"id":1,"frame":{...},"visible":{...}},
 "space":2,
 "gap":8,
 "displays":[{"index":1,"id":1,"frame":{...},"visible":{...}}],
 "focused":0,
 "windows":[{"number":4242,"pid":501,"app":"Safari","bundleId":"com.apple.Safari","title":"...","frame":{...}}],
 "state":null}
```

The output holds the frames in the shape `mimi action apply_frames` takes and
the `state` to hand back next time. It can also carry `focus`, a window number
to focus, plus `before`, `after`, `stacks` and `unmanaged`, which
[TILING.md](TILING.md#output) describes. Printing nothing changes nothing:

```json
{"frames":[{"number":4242,"frame":{"x":0,"y":25,"width":720,"height":875}}],
 "state":{"master":4242}}
```

`version` changes when a field is renamed, removed or changes meaning. When a
layout exits non-zero, times out, or prints the wrong shape, the daemon logs
it and applies nothing. [LAYOUT_CONTRACT.md](LAYOUT_CONTRACT.md) is the
field-by-field reference for both documents.

### Animation

With `[tiling.animation]` enabled, windows move to their frames over
`duration_ms` along the `easing` curve. When a pass lands mid-animation, the
windows continue from where they are. A pass that asks for the frames already
in flight lets the animation finish. A window arriving from off screen slides
in. A window the user just dragged moves at once, and a layout can opt a
window out with `animate: false` on its frame. The focus a layout asks for
lands before its frames move.

When Reduce Motion is on in System Settings, windows move to their frames at
once even with this section enabled. The drop zone also moves at once instead
of sliding. A change to the setting applies from the next pass.

**How the windows move.** The daemon sets each window's frame through its
application every ten milliseconds along the curve, with one thread per
application. It turns off each application's enhanced accessibility interface
for the duration, so that applications do not animate each step themselves.
It needs only the Accessibility permission tiling already has, and captures
nothing on screen. A pass returns as soon as the windows start moving. The
layout's `after` lines still wait for the animation to end, so a command that
reads a window's frame reads the final one.

How smooth the motion looks depends on each application. A window whose
application is slow to answer moves in fewer, larger steps, and a resize costs
an application several times what a move does. At `log_level = "debug"`,
each animation logs an `animation stepped` line with how many windows and
frames it stepped, how long it took, and its slowest write. Check that line
when an animation looks rough.

### Drop zone

With `[tiling.dropzone]` enabled and `relayout_on_drag` on, dragging a tiled
window shows where the layout would put it if you let go. The zone is a
translucent rounded frame, right behind the window you drag, that moves ahead
of the drag as the answer changes. It fades in and out, and blurs what is
behind it. `blur = false` turns the blur off, and so does Reduce Transparency
in System Settings.

While the button is down, mimi runs the layout the same way the drop will, with
a `window_move` or `window_resize` event naming the window, at most once every
40 ms. Use `layout_mode = "resident"` with the zone, since `"oneshot"` starts
the program again for each of those runs. mimi draws the frame the layout returns
for that window. Nothing is applied and no state is kept until the drop. The
zone disappears when you release the button, and the settled drag then runs the
layout for real.

A layout that ignores drags shows the window's own frame. A layout whose
answer depends on where the window is dropped, like the shipped `strip.py`,
shows the column the window would join. A layout that names a `target` in its
output, the window the drop acts on, gets that window marked as well, in
`target_color` and `target_outline_color` with the zone's outline width and
radius. With `radius` at -1, the zone has the corners of the window you drag
and the mark has those of the window it is over. Before macOS 26 both use 12
points. The shipped `bsp.py` marks the window it would swap with and
`strip.py` the column it would join. The zone needs Accessibility and tiling
enabled, and every key is reloadable.

### Stacked windows

```toml
[tiling.stackbar]
enabled = true
height = 32
```

| Key | Default | Meaning |
| --- | --- | --- |
| `enabled` | `true` | Draw a tab bar over the stacks a layout names |
| `height` | `32` | The room the bar takes, in points, from 24 to 60. It includes the space between the bar and the window |

A layout can put several windows in one frame, so that only the one with
keyboard focus is visible. Nothing on screen shows that the others are there,
so this setting draws a tab bar over them. Each window in the stack has a tab
with its icon and title, and the one in front is marked. Click a tab to focus
its window, drag it to reorder it or take it out, and right-click it for a menu.
A tab too narrow for its title shows the icon alone. Point at it to see the
title.

The bar stays inside the frame the layout set aside. mimi takes its height off
the top of every window in the stack, so switching between them moves none of
them. A stack less than four bars tall gets no bar.

mimi draws only the stacks a layout names in its output's `stacks` key. A
layout that names none draws nothing. `examples/tiling/stacked.py`,
`strip.py`, `bsp.py` and `monocle.py` all name stacks, and
[TILING.md](TILING.md) has the contract. The bar needs Accessibility and
tiling enabled, like the drop zone, and both keys are reloadable.

---

### Rules

`[[tiling.rules]]` names windows the layout never sees. Each entry sets
`manage` and one or more conditions. `app` is a glob on the application
name and `bundle_id` a glob on the bundle identifier. `title` is a regular
expression on the window title. `narrower_than` and `shorter_than` are
sizes in points the window has to be under. Every condition set has to
hold. `*` is the only glob wildcard, and a pattern that starts with `!`
matches everything the rest does not, as a hook filter does. An entry that
sets no condition is rejected.

A window matching a rule with `manage = false` is left out of the layout's
input, so the layout cannot frame it, a drag of it runs no pass, and it gets
no drop zone. Rules are read in order and the last one that matches decides,
so a rule with `manage = true` after a broader one takes those windows back.
The shipped layouts carry no float rules of their own.

A rule can also say where a window goes. `space` and `display` are counted
as `mimi action space` and `move_window_to_display` count them. A window is
moved when it is created, and every open window is checked when the daemon
starts and when a reload changes these rules, so a rule takes effect on the
windows already open too. Between those moments a window you drag elsewhere
stays there. When a window is created, the space comes
to the front and the window is focused there, unless the rule sets
`follow = false`, which is the setting for an application that opens windows
you did not ask for. A sweep at startup or reload never follows. A rule
that sets a destination may leave `manage` out. These moves need
Accessibility, since the daemon learns of a new window through it.

```toml
[[tiling.rules]]
bundle_id = "com.tinyspeck.slackmacgap"
space = 3

[[tiling.rules]]
app = "Music"
display = 2
follow = false
```

## Borders

```toml
[border]
enabled = true
width = 4                   # points, 1 to 32
placement = "outside"       # around the window, or "inside" over its edge
hide_when_single = false    # no border for a window alone on its space
# radius = 12               # force one corner radius; unset follows each window's own, 0 is square
active_color = "accent"     # the focused window, #rrggbb, #aarrggbb or the accent colour
inactive_color = "#414141"  # every other window
```

With `[border]` enabled, the daemon draws a ring around every window on the
spaces in front, as JankyBorders does. The focused window gets `active_color`
and every other window gets `inactive_color`. A border follows its window as
it moves or resizes, and changes colour when focus moves. It disappears when
the window closes, leaves the space, or its application hides. A full-screen
window gets no border.

Each border is a separate mimi window. With `placement = "outside"`, the
default, it is ordered directly under the window it belongs to and the ring
runs around the window's frame. The border never covers another application's
content, and a window that overlaps a bordered window covers its border too.
With `placement = "inside"`, the border is ordered directly over its window
and the ring runs along the inside of the window's edge, `width` points deep.
It draws on nothing outside the window, so a window flush against a
neighbour or the screen edge keeps its whole border. The ring covers that
much of the window's own edge, and clicks pass through it. A colour with an
alpha channel draws a translucent border.

Every colour in the config can be the accent colour. See
[Appearance](#appearance).

With `hide_when_single = true`, a window that is the only one on its space
gets no border. The border appears when a second window opens on the space
and goes when the space is back to one window. Windows on other spaces,
hidden applications, minimized windows, and full-screen windows do not
count. Each display has its own space in front, so one window on each of two
displays is alone on both.

Windows have different corner radii. With `radius` unset, each border uses the
radius the window server reports for its window, which macOS 26 added. Earlier
releases report none, and every border uses 12 points there. Set `radius` to
draw every border with one radius.

Borders need Accessibility, as window hooks do, because focus changes and
moves come from the same observers. Without it, borders stay off and the
daemon logs a warning. When the tiling animation moves a window, its border
moves with it. A border also follows a window you drag at every step, since
the window server reports each move.

---

## Mouse

```toml
[mouse]
focus_follows_mouse = false   # focus the window the pointer rests on
```

With `focus_follows_mouse = true`, the daemon watches the pointer and gives
keyboard focus to the window it rests on for 40 milliseconds, through the
same path `mimi action focus_window --number` takes. A pass across a window
on the way somewhere else focuses nothing. The pointer resting over the
desktop, a menu, a popover, or a border or tab bar mimi draws changes nothing,
and nothing changes while a mouse button is down. The window under the pointer
is read from the window server, so it is the one you see, whatever
application owns it.

It needs Accessibility, as focusing a window does. Without it, the setting
stays off and the daemon logs a warning. The pointer is watched only while
the setting is on.

---

## Hooks

The hook kinds below are the complete set. `mimi config validate` rejects any
other key under `[hooks]`. It also rejects a hook entry field that is not one of
the fields listed here. The daemon logs a warning about either on startup and
reload.

### Application Lifecycle

| Hook | Fires when |
| ---- | ---------- |
| `on_app_activate` | App comes to foreground |
| `on_app_deactivate` | App loses foreground |
| `on_app_launch` | App process starts |
| `on_app_quit` | App process terminates |
| `on_app_hide` | App hidden (Cmd+H) |
| `on_app_unhide` | Hidden app shown again |

### Window events (requires Accessibility)

| Hook | Fires when |
| ---- | ---------- |
| `on_window_focus` | Focused window changes |
| `on_window_title_change` | Active window title changes |
| `on_window_created` | New window opens |
| `on_window_closed` | Window closes |
| `on_window_resize` | Window resize completes (debounced by `resize_debounce_ms`) |
| `on_window_move` | Window move completes (debounced the same way as resize) |
| `on_window_minimize` | Window minimized to the Dock |
| `on_window_unminimize` | Minimized window restored |

### Space events

| Hook | Fires when |
| ---- | ---------- |
| `on_space_changed` | Active Mission Control space changes |

`on_workspace_changed` is the old name and still works. With both set, the hooks
under `on_space_changed` run first, then the others. The event itself is still
called `workspace_changed` in `mimi_EVENT`, in the JSON a hook reads and in
`mimi hooks tail`, so scripts keep working.

### System events

| Hook | Fires when |
| ---- | ---------- |
| `on_system_sleep` | The Mac is about to sleep |
| `on_system_wake` | The Mac has woken |
| `on_display_changed` | A display is connected, disconnected, or changes resolution or arrangement. `mimi_DISPLAYS_COUNT` is how many are connected now and `mimi_DISPLAYS` the list `mimi query displays` prints, so a hook tells a dock from an undock |
| `on_appearance_changed` | The system switches between light and dark mode. `mimi_APPEARANCE` is `dark` or `light`, the mode now in effect |
| `on_screen_locked` | The lock screen comes up, whether from the menu, a hot corner, or the display sleeping with a password set |
| `on_screen_unlocked` | The user unlocks the screen |

System hooks carry no application, so their `mimi_APP_NAME`, `mimi_BUNDLE_ID`
and `mimi_PID` are empty. A hook on `on_system_sleep` has until the Mac
sleeps to finish, which is a few seconds at most.

### Tiling events

| Hook | Fires when |
| ---- | ---------- |
| `on_tiling_changed` | You pause or resume tiling, or a config reload turns it on or off. Also once when mimi starts. `mimi_TILING` is `on`, `paused` or `off`, the mode now in effect |

A status bar can follow a pause with it, whether it came from a hotkey or the
menu:

```toml
[hooks]
on_tiling_changed = ["sketchybar --trigger tiling MODE=$mimi_TILING"]
```

### Hook entry format

An entry is either a plain command string or an inline table with filters:

```toml
[hooks]
on_app_activate = ["echo active: $mimi_APP_NAME"]

on_window_focus = [
  { run = "echo focus", app = "Slack", async = true }
]
```

| Field | Description |
| ----- | ----------- |
| `run` | Shell command (required) |
| `app` | Filter by app name (glob, `*` is the only wildcard) |
| `bundle_id` | Filter by bundle ID (glob, `*` is the only wildcard) |
| `title` | Filter by window title (regex) |
| `space` | Filter by the space now in front, as a 1-based number. Space hooks only |
| `display` | Filter by the display the event happened on, as `move_window_to_display` counts them. Window and space hooks only |
| `timeout_secs` | Override `settings.hook_timeout_secs` |
| `async` | Run in background (default: false) |

**Negating a filter.** A filter that begins with `!` matches everything the
pattern does not. `app = "!Safari"` fires for every app except Safari. A
filter that is only `!` is rejected. Write `space` and `display` as a bare
number, or as a string when negated:

```toml
[hooks]
on_space_changed = [
  { run = "sketchybar --trigger work_mode", space = 2 },
  { run = "sketchybar --trigger normal_mode", space = "!2" },
]
on_window_focus = [
  { run = "echo focus", app = "!Terminal" }
]
```

If mimi could not resolve the space for a space event, that event fails
every `space` filter and passes every negated one. The same holds for
`display`: a window event carries the display holding the window's centre,
or the nearest one when the centre is off every display, as `mimi query
windows` reports it. A space event carries the display whose space
changed. An event carrying neither fails every `display` filter and passes
every negated one.

---

## Environment variables

Every hook receives:

| Variable | Description |
| -------- | ----------- |
| `mimi_EVENT` | Event kind (e.g. `app_activate`, `window_focus`, `workspace_changed`) |
| `mimi_EVENT_ID` | Unique event UUID |
| `mimi_APP_NAME` | App display name |
| `mimi_BUNDLE_ID` | Bundle identifier |
| `mimi_PID` | Process ID |
| `mimi_WINDOW_TITLE` | Window title (window events only) |
| `mimi_WINDOW_NUMBER` | The window's number, as `mimi query windows` reports it and `mimi action focus_window --number` takes it (window events only). `on_window_closed` carries the number the window had while it was open |
| `mimi_TIMESTAMP` | RFC3339 timestamp |
| `mimi_WINDOWS_COUNT` | Window count (space events only) |
| `mimi_INFO` | JSON space info (space events only) |
| `mimi_SPACE_INDEX` | 1-based index of the space now in front on the display the event happened on (space events only) |
| `mimi_SPACE_COUNT` | How many Mission Control spaces there are (space events only) |
| `mimi_DISPLAY_INDEX` | The display the event happened on, as `move_window_to_display` counts them (window and space events) |
| `mimi_APPEARANCE` | `dark` or `light`, the mode now in effect (`on_appearance_changed` only) |
| `mimi_TILING` | `on`, `paused` or `off`, whether mimi tiles now (`on_tiling_changed` only) |
| `mimi_DISPLAYS_COUNT` | How many displays are connected now (`on_display_changed` only) |
| `mimi_DISPLAYS` | The connected displays as JSON, the list `mimi query displays` prints (`on_display_changed` only) |

### Which variables each hook carries

The eight variables from `mimi_EVENT` to `mimi_TIMESTAMP` are always set.
`mimi_EVENT`, `mimi_EVENT_ID` and `mimi_TIMESTAMP` are never empty. The rest
are empty strings on a hook whose event has nothing to put in them, and the
extra variables below are set only on the hooks named.

| Hook | `mimi_APP_NAME`, `mimi_BUNDLE_ID`, `mimi_PID` | `mimi_WINDOW_TITLE`, `mimi_WINDOW_NUMBER` | Extra |
| --- | --- | --- | --- |
| `on_app_*` | set | empty | none |
| `on_window_*` | set | set. A title the window lacks, or a number macOS does not report, is `""` | `mimi_DISPLAY_INDEX` |
| `on_space_changed` | empty | empty | `mimi_WINDOWS_COUNT`, `mimi_INFO`, `mimi_SPACE_INDEX`, `mimi_SPACE_COUNT`, `mimi_DISPLAY_INDEX` |
| `on_system_sleep`, `on_system_wake` | empty | empty | none |
| `on_display_changed` | empty | empty | `mimi_DISPLAYS_COUNT`, `mimi_DISPLAYS` |
| `on_appearance_changed` | empty | empty | `mimi_APPEARANCE` |
| `on_screen_locked`, `on_screen_unlocked` | empty | empty | none |
| `on_tiling_changed` | empty | empty | `mimi_TILING` |

`mimi_INFO`, `mimi_SPACE_INDEX` and `mimi_SPACE_COUNT` are absent, not
empty, when mimi could not read them. `mimi_DISPLAY_INDEX` is absent when the
window's frame could not be read. `mimi_DISPLAYS_COUNT` and
`mimi_DISPLAYS` are absent when the displays could not be read.

### How a hook runs

- mimi runs `run` through `settings.hook_shell -c`, as one string, with the
  variables above added to the environment the daemon started with. A
  change to your shell environment after the daemon started does not reach
  a hook until the daemon restarts.
- stdin is the event as one line of JSON, then end of file. It is the same
  document `settings.event_log_file` records, when you set it. A hook
  that wants the whole event reads it with `jq` instead of assembling it
  from the variables:

  ```toml
  on_space_changed = [
      { run = "jq -r .extra.space_index > /tmp/space" },
  ]
  ```

  The fields are `id`, `kind`, `at`, and when set `appName`, `bundleId`,
  `pid`, `windowTitle`, `windowNumber`, and `extra`, an object of the extra variables by
  their lower-case names, `space_index` say.
- mimi captures stdout and stderr together, up to 64 KiB, and logs them at
  debug level. Nothing reaches the daemon's own output.
- A hook that exits non-zero logs at warn level with its exit status. mimi
  kills one that runs past `settings.hook_timeout_secs`, or its own
  `timeout_secs`, along with everything it started, and logs it at warn
  level. Neither stops the other hooks for the event.
- A hook that starts something in the background with `&` finishes when
  its shell exits. mimi does not wait for what it started, and leaves it
  running.
- Hooks for one event run in config order. A hook without `async` runs
  before the next hook of the same kind starts, and before the daemon reads
  the next event, so a slow one delays everything behind it. An `async`
  hook runs in the background. At most `settings.max_hook_workers` hooks
  run at once, `async` or not, and the rest wait.
- A hook runs only when every filter on its entry matches. `mimi config
  validate` checks the filters parse. At `log_level = "debug"` the log
  says `hook matched` or `hook skipped` with the reason for every hook the
  event reached.

A reference works inside single quotes, inside double quotes, or bare. mimi
never puts a value into the command text. It rewrites each reference so the
shell reads the value from the environment as one word. A crafted window
title therefore cannot run as code.

```toml
[hooks]
# All three print the title as is:
on_window_title_change = [
  { run = "notify-send $mimi_WINDOW_TITLE" },
  { run = "echo 'title: $mimi_WINDOW_TITLE'" },
  { run = "echo \"title: $mimi_WINDOW_TITLE\"" },
]
```

---

## Example

```toml
[hooks]
on_app_activate = [
  { run = "echo active: $mimi_APP_NAME", async = true }
]

on_window_focus = [
  { run = "echo focus >> ~/window.log", app = "Code", async = true }
]

on_space_changed = [
  "echo switched to space $mimi_SPACE_INDEX >> ~/space.log"
]
```
