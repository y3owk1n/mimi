# Configuration

Every setting, hook, and environment variable. For what the parts do together, see [How the parts fit together](HOW_IT_FITS.md).

- [Where the config lives](#where-the-config-lives)
- [Settings](#settings). Logs, the shell, the socket.
- [Menu bar](#menu-bar)
- [Appearance](#appearance)
- [Tiling](#tiling)
  - [Rules](#rules), [a layout per display or space](#a-layout-per-display-or-space), [when a pass runs](#when-a-pass-runs), [layout_mode](#layout_mode)
  - [Animation](#animation), [drop zone](#drop-zone), [stacked windows](#stacked-windows)
- [Borders](#borders)
- [Mouse](#mouse)
- [Hooks](#hooks)
  - [Filters](#filters), [environment variables](#environment-variables), [how a hook runs](#how-a-hook-runs)
- [Reloading](#reloading)
- [Example](#example)

---

## Where the config lives

mimi reads one TOML file, the first of these that exists:

1. The path you give with `--config`
2. `$XDG_CONFIG_HOME/mimi/config.toml`
3. `~/.config/mimi/config.toml`
4. `mimi.toml` in the current directory

```bash
mimi config init       # write the default config, with a comment on every setting
mimi config validate   # check it
mimi config dump       # print it with every default filled in
```

Save the file and the running daemon picks up the change. A few settings need a restart, see [Reloading](#reloading).

---

## Settings

```toml
[settings]
log_file = "~/.local/share/mimi/mimi.log"
log_level = "info"
```

| Key | Default | Meaning |
| --- | --- | --- |
| `log_file` | None | Also write the log to this file, as JSON. Without it, mimi logs only to its console |
| `log_level` | `"info"` | `debug`, `info`, `warn`, or `error` |
| `log_format` | `"text"` | `text` or `json`, for the console. The file is always JSON |
| `event_log_file` | None | Write every event to this file as one line of JSON, window titles too |
| `hook_shell` | `"/bin/sh"` | The shell that runs hooks and layouts |
| `hook_timeout_secs` | `10` | Kill a hook that runs longer |
| `max_hook_workers` | `4` | How many hooks may run at once |
| `resize_debounce_ms` | `250` | How long a window has to rest before `on_window_resize` and `on_window_move` fire |
| `socket_file` | `"~/.local/share/mimi/mimi.sock"` | Where the CLI reaches the daemon |
| `pid_file` | `"~/.local/share/mimi/mimi.pid"` | Where the daemon writes its process ID |
| `service_path` | `"/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"` | The `PATH` of the login service |

### socket_file

`mimi action` runs on the daemon when one listens on this socket, and in its own process when none does. If the CLI and the daemon read different configs, they can disagree on the socket, and actions then run without the daemon. See [Troubleshooting](TROUBLESHOOTING.md#an-action-ignores-the-daemon).

### service_path

A login service does not get the `PATH` of your shell. When a hook works in your terminal and not under the service, put the directory of its command here:

```toml
[settings]
service_path = "/Users/me/.local/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"
```

- It replaces the whole `PATH`, so keep the directories you still need.
- Write absolute paths. `~` does not work here.
- Run `mimi services install` after you change it. A restart is not enough.
- It is for `mimi services install` only. With a Nix module, set `services.mimi.extraEnvironment.PATH`. `mimi start` uses the `PATH` you start it with.

### Debug logging

`log_level = "debug"` logs every event, and for each hook of that kind whether it matched or why it was skipped. mimi itself writes no window titles and no hook commands to the log. Your own programs can put a title there:

- At `log_level = "debug"`, the log has what a hook printed, up to 64 KiB.
- At every level that shows warnings, it has the end of what a failed layout printed on stderr.

Check the log before you share it.

---

## Menu bar

```toml
[systray]
enabled = true
show_space_number = true
```

| Key | Default | Meaning |
| --- | --- | --- |
| `enabled` | `true` | Show mimi in the menu bar |
| `show_space_number` | `false` | Show the number of the space in front. The config that `mimi config init` writes turns it on. `show_workspace_number` is the old name and still works |

<img src="images/menu.webp" alt="The menu, with Tile Windows checked, the bsp layout, Open Config, Reload Config, Help, and Quit Mimi." width="374">

With several displays, the title has the space in front on each, such as `1 | 10`, and the number of the focused display is bold.

| The title | Means |
| --- | --- |
| Dimmed | Tiling is paused |
| Has a warning sign | The layout does not work, or the last reload failed. The menu says which one |

| Menu item | Does |
| --- | --- |
| **Tile Windows** | Pauses tiling, and resumes it. It has a checkmark while mimi tiles |
| **Layout** | Names the layout of the space in front, and switches it to another when there are others |
| **Fix Layout** | Shown while the layout does not work, with the error. Opens the script |
| **Turn On Accessibility for Mimi** | Opens the setting. Shown only while macOS does not let mimi control windows |
| **Open Config** | Opens the config in your editor |
| **Reload Config** | Reloads the config and your layouts. The line under it has the last result |
| **Help** | Opens these docs |
| **Quit Mimi** | Quits until the next login |

---

## Appearance

```toml
[appearance]
accent = "#7a9e7e"
```

| Key | Default | Meaning |
| --- | --- | --- |
| `accent` | The accent colour from System Settings | The colour of the focused window's border and of the drop zone |

`accent` takes `#rrggbb`, with no alpha. Border and drop zone colours take `#rrggbb`, or `#aarrggbb` with an alpha. In those colours, you can write `accent` for `rrggbb`. `accent` is the solid colour, and `#30accent` has an alpha of `30`.

mimi follows the accessibility settings of macOS:

| In System Settings | mimi |
| --- | --- |
| Increase Contrast | Draws borders, outlines, and tab bars with no transparency, and outlines at least 4 points wide |
| Reduce Transparency | Does not blur the drop zone |
| Reduce Motion | Moves windows, the drop zone, and tabs at once |

---

## Tiling

mimi runs a layout program when your windows change, and applies the frames it prints. [Tiling](TILING.md) is the guide, and `mimi tiling init` copies six layouts to start from.

```toml
[tiling]
enabled = true
layout = "~/.config/mimi/tiling/bsp.py"
```

| Key | Default | Meaning |
| --- | --- | --- |
| `enabled` | `false` | Tile windows. Needs a layout and Accessibility |
| `layout` | None | The command line that runs the layout, through `settings.hook_shell` |
| `layout_mode` | `"oneshot"` | `oneshot` or `resident`, see [layout_mode](#layout_mode) |
| `gap` | The macOS tiled-window margin | Points between windows and at the edges of the display |
| `single_max_width` | `0` | The widest a window gets when it is tiled alone on a display, in points. mimi centers it in the frame the layout gave it. `0` is no limit |
| `debounce_ms` | `100` | How long windows have to rest before the layout runs |
| `timeout_secs` | `5` | Kill a layout that runs longer |
| `command_timeout_secs` | `1` | Kill a `before` or `after` line of the layout that runs longer |
| `relayout_on_drag` | `true` | Run the layout when you move or resize a window |

### Rules

A rule names windows, and says whether the layout sees them or where they open.

```toml
[[tiling.rules]]
app = "Finder"             # never tile Finder
manage = false

[[tiling.rules]]
narrower_than = 400        # never tile small windows
shorter_than = 300
manage = false

[[tiling.rules]]
bundle_id = "com.tinyspeck.slackmacgap"
space = 3                  # open Slack on space 3, and go there

[[tiling.rules]]
app = "Music"
display = 2                # open Music on the second display
follow = false             # and stay where you are
```

A rule has one or more conditions, and a window has to meet all of them:

| Condition | Matches |
| --- | --- |
| `app` | The app name. `*` stands for any text |
| `bundle_id` | The bundle identifier, in the same way |
| `title` | The window title, as a regular expression |
| `narrower_than`, `shorter_than` | Windows under this many points |

A leading `!` on `app`, `bundle_id`, or `title` matches every other window.

| Setting | Meaning |
| --- | --- |
| `manage` | `false` keeps the window from the layout. `true` takes back a window that an earlier rule left out |
| `space`, `display` | Where the window opens. With both set, mimi uses `display` only when Displays have separate Spaces is off. With it on, a space is on one display, so mimi uses `space` alone |
| `follow` | `false` stays on your space when the window opens on another. The default is `true` |

The last rule that matches decides. mimi moves a window when it opens. When the daemon starts, and when a reload changes the rules, it also moves the windows that are open already, and does not follow them. mimi cannot change the display of a window on a hidden space, so `display` skips those windows. In between, a window stays where you drag it.

### A layout per display or space

```toml
[[tiling.layouts]]
display = 2                # the second display runs bsp
layout = "~/.config/mimi/tiling/bsp.py"

[[tiling.layouts]]
space = 3                  # space 3 runs monocle, on whichever display it is
layout = "~/.config/mimi/tiling/monocle.py"
```

An entry with both `display` and `space` applies when both match. The last entry that matches decides, and `tiling.layout` covers the rest. You can leave `tiling.layout` out. mimi then does not tile a space that no entry matches.

Each layout remembers its own state for each space, so switching back picks up where you left it. mimi saves the states in `tiling.json` beside `settings.pid_file`, and reads them back when it restarts. They last until you log out, because macOS numbers the windows anew for each login. When you connect a display again, its spaces get their states back.

### When a pass runs

A pass is one run of the layout for every display that has windows. One starts after any of these, once `debounce_ms` has gone by with nothing else:

- A window opens, closes, gets focus, is minimized, or comes back.
- An app comes to the front, hides, shows again, or quits.
- The space changes, or a display is connected, disconnected, or rearranged.
- You move or resize a tiled window, with `relayout_on_drag` on, or you drag a tab.
- You run `mimi tiling cmd`, `relayout`, `layout`, or `resume`, or reload the config with `mimi config reload` or the menu.

With `relayout_on_drag = false`, a window stays where you drop it until the next pass.

### layout_mode

- **`oneshot`** starts the program for every pass.
- **`resident`** starts it once and keeps it running, so only the first pass waits for its startup. Use it with the drop zone. After you edit the layout, run `mimi config reload`, since the program keeps running the old file until then.

The shipped layouts work in both. [Layout contract](LAYOUT_CONTRACT.md#framing) says what a resident layout has to do.

### Animation

```toml
[tiling.animation]
enabled = true
duration_ms = 150
```

| Key | Default | Meaning |
| --- | --- | --- |
| `enabled` | `false` | Slide windows into place |
| `duration_ms` | `150` | How long it takes, from 1 to 1000 |
| `easing` | `"ease-out"` | `linear`, `ease-in`, `ease-out`, or `ease-in-out` |

mimi moves the real windows step by step, every 10 ms, so how smooth it looks depends on each app. One that is slow to answer moves in fewer, larger steps, and a resize takes longer than a move. At `log_level = "debug"`, the `animation stepped` line has the slowest step.

A window you just dragged moves at once. So does every window while Reduce Motion is on in System Settings.

### Drop zone

```toml
[tiling]
layout_mode = "resident"

[tiling.dropzone]
enabled = true
```

While you drag a tiled window, the drop zone shows where the layout would put it. It needs `relayout_on_drag`. mimi runs the layout up to 25 times a second during the drag, so use `layout_mode = "resident"`.

<img src="images/dropzone.webp" alt="A window dragged over another one. An amber outline marks the window it would swap with.">

| Key | Default | Meaning |
| --- | --- | --- |
| `enabled` | `false` | Show the drop zone |
| `color` | `"#30accent"` | Its fill |
| `outline_color` | `"accent"` | Its outline |
| `outline_width` | `2` | Points, from 0 to 32. 0 draws no outline |
| `radius` | `-1` | The corner radius. -1 follows the window you drag, 0 is square |
| `blur` | `true` | Blur what is behind it |
| `target_color` | `"#30f5a623"` | The fill over the window that the drop acts on, such as the one `bsp` would swap with |
| `target_outline_color` | `"#f5a623"` | The outline over that window |

### Stacked windows

```toml
[tiling.stackbar]
height = 28
```

A layout can put several windows in one place. The tab bar shows them, and you work with it as with the tabs of a window. [Stacking windows in one place](TILING.md#stacking-windows-in-one-place) has what it can do.

| Key | Default | Meaning |
| --- | --- | --- |
| `enabled` | `true` | Draw a tab bar over each stack |
| `height` | `32` | Points it takes off the top of the windows, from 24 to 60 |

A stack less than four bars tall gets no bar.

---

## Borders

```toml
[border]
enabled = true
width = 4
active_color = "accent"
inactive_color = "#414141"
```

The daemon draws an outline around every window on the spaces in front. It needs Accessibility. A window in full screen gets none.

| Key | Default | Meaning |
| --- | --- | --- |
| `enabled` | `false` | Draw borders |
| `width` | `4` | Points, from 1 to 32 |
| `placement` | `"outside"` | `outside` draws around the window and never covers it. `inside` draws over its edge, so a window at the edge of the display keeps its whole border |
| `hide_when_single` | `false` | Draw no border for a window that is alone on its space |
| `radius` | Each window's own | One corner radius for every border. 0 is square. Before macOS 26 the default is 12 |
| `active_color` | `"accent"` | The focused window |
| `inactive_color` | `"#414141"` | Every other window |

[Appearance](#appearance) says how to write a colour.

---

## Mouse

```toml
[mouse]
focus_follows_mouse = true
```

| Key | Default | Meaning |
| --- | --- | --- |
| `focus_follows_mouse` | `false` | Focus the window that the pointer rests on. Needs Accessibility |

The pointer has to rest for 40 ms, so crossing a window does not focus it. The desktop, menus, popovers, and tab bars change nothing, and nothing changes while a mouse button is down.

A focused window keeps the focus when all of it is inside the window under the pointer, because the larger window would hide it. Click the larger window to focus it.

---

## Hooks

A hook runs a shell command when something happens. It is a command, or a table with a command and filters:

```toml
[hooks]
on_app_activate = ["echo active: $mimi_APP_NAME"]

on_window_focus = [
  { run = "echo focus", app = "Slack", async = true },
]
```

`mimi hooks tail` prints events as they happen, and `mimi hooks fire` runs a hook by hand. See [the hooks commands](CLI.md#hooks).

### Application Lifecycle

| Hook | Fires when |
| ---- | ---------- |
| `on_app_activate` | An app comes to the front |
| `on_app_deactivate` | An app is no longer in front |
| `on_app_launch` | An app starts |
| `on_app_quit` | An app quits |
| `on_app_hide` | An app is hidden, as with Command-H |
| `on_app_unhide` | A hidden app is shown again |

### Window events (requires Accessibility)

| Hook | Fires when |
| ---- | ---------- |
| `on_window_focus` | Another window gets focus |
| `on_window_title_change` | The title of the focused window changes |
| `on_window_created` | A window opens |
| `on_window_closed` | A window closes |
| `on_window_resize` | A window has kept its new size for `resize_debounce_ms` |
| `on_window_move` | A window has kept its new place for `resize_debounce_ms` |
| `on_window_minimize` | A window is minimized to the Dock |
| `on_window_unminimize` | A minimized window comes back |

### Space events

| Hook | Fires when |
| ---- | ---------- |
| `on_space_changed` | The space in front changes |

`on_workspace_changed` is the old name and still works. The event keeps the name
`workspace_changed` in `mimi_EVENT`, in the JSON a hook reads and in
`mimi hooks tail`.

### System events

| Hook | Fires when |
| ---- | ---------- |
| `on_system_sleep` | The Mac is about to sleep |
| `on_system_wake` | The Mac has woken |
| `on_display_changed` | A display is connected, disconnected, or changes resolution or arrangement. `mimi_DISPLAYS_COUNT` is how many are connected now and `mimi_DISPLAYS` the list `mimi query displays` prints, so a hook tells a dock from an undock |
| `on_appearance_changed` | The system switches between light and dark mode. `mimi_APPEARANCE` is `dark` or `light`, the mode now in effect |
| `on_screen_locked` | The lock screen comes up, whether from the menu, a hot corner, or the display sleeping with a password set |
| `on_screen_unlocked` | The user unlocks the screen |

A hook on `on_system_sleep` has a few seconds at most, until the Mac sleeps.

### Tiling events

| Hook | Fires when |
| ---- | ---------- |
| `on_tiling_changed` | You pause or resume tiling, or a config reload turns it on or off. Also once when mimi starts. `mimi_TILING` is `on`, `paused`, or `off`, the mode now in effect |

For example, to show the mode in a status bar:

```toml
[hooks]
on_tiling_changed = ["sketchybar --trigger tiling MODE=$mimi_TILING"]
```

### Fields of a hook

| Field | Meaning |
| --- | --- |
| `run` | The command. The only field you have to set |
| `app` | Only for this app name. `*` stands for any text |
| `bundle_id` | Only for this bundle identifier, in the same way |
| `title` | Only for a window title that matches this regular expression |
| `space` | Only for this space, by number. Space hooks only |
| `display` | Only for this display, by number. Window and space hooks only |
| `timeout_secs` | Kill the command after this long, in place of `settings.hook_timeout_secs` |
| `async` | `true` runs it in the background. The default is `false` |

### Filters

A hook runs when all its filters match. A leading `!` matches everything else:

```toml
[hooks]
on_space_changed = [
  { run = "sketchybar --trigger work_mode", space = 2 },
  { run = "sketchybar --trigger normal_mode", space = "!2" },
]
on_window_focus = [
  { run = "echo focus", app = "!Terminal" },
]
```

When mimi cannot tell the space or the display of an event, a `space` or `display` filter does not match, and one with `!` does.

### Environment variables

| Variable | Description |
| -------- | ----------- |
| `mimi_EVENT` | The kind of event, such as `app_activate`, `window_focus`, or `workspace_changed` |
| `mimi_EVENT_ID` | A UUID for this event |
| `mimi_APP_NAME` | The name of the app |
| `mimi_BUNDLE_ID` | The bundle identifier of the app |
| `mimi_PID` | The process ID of the app |
| `mimi_WINDOW_TITLE` | The title of the window. Window events only |
| `mimi_WINDOW_NUMBER` | The window's number, as `mimi query windows` reports it and `mimi action focus_window --number` takes it. Window events only. `on_window_closed` carries the number the window had while it was open |
| `mimi_TIMESTAMP` | When the event happened, in RFC 3339 format |
| `mimi_WINDOWS_COUNT` | How many windows there are. Space events only |
| `mimi_INFO` | Details of the space as JSON. Space events only |
| `mimi_SPACE_INDEX` | 1-based index of the space now in front on the display the event happened on. Space events only |
| `mimi_SPACE_COUNT` | How many Mission Control spaces there are. Space events only |
| `mimi_DISPLAY_INDEX` | The display the event happened on, as `move_window_to_display` counts them. Window and space events only. With Displays have separate Spaces off, a space event names the display the pointer is on |
| `mimi_APPEARANCE` | `dark` or `light`, the mode now in effect. Only on `on_appearance_changed` |
| `mimi_TILING` | `on`, `paused`, or `off`, whether mimi tiles now. Only on `on_tiling_changed` |
| `mimi_DISPLAYS_COUNT` | How many displays are connected now. Only on `on_display_changed` |
| `mimi_DISPLAYS` | The connected displays as JSON, the list `mimi query displays` prints. Only on `on_display_changed` |

The variables from `mimi_EVENT` to `mimi_TIMESTAMP` are always set, and empty when the event has nothing to put in them. mimi sets the others only on these hooks:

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

One of the extra variables is missing when mimi could not read its value.

mimi never puts a value into the command itself. The shell reads it from the environment as one word, so a window title cannot run as code. You can write a variable bare or in either kind of quotes:

```toml
[hooks]
on_window_title_change = [
  { run = "echo $mimi_WINDOW_TITLE" },
  { run = "echo 'title: $mimi_WINDOW_TITLE'" },
]
```

### The event on stdin

A hook also gets the whole event on stdin, as one line of JSON:

```json
{"id":"...","kind":"workspace_changed","at":"...","extra":{"space_index":"2","space_count":"9","windows_count":"4","info":"..."}}
```

```toml
[hooks]
on_space_changed = [
  { run = "jq -r .extra.space_index > /tmp/space" },
]
```

The fields are `id`, `kind`, and `at`, then `appName`, `bundleId`, `pid`, `windowTitle`, and `windowNumber` when the event has them. `extra` has the extra variables, with lower-case names.

### How a hook runs

- **In order.** A hook without `async` runs to its end before the next one starts, and before mimi reads the next event. Set `async = true` on a slow one.
- **With a limit.** mimi kills a hook that runs past its timeout, with everything it started. At most `settings.max_hook_workers` run at once.
- **In the background, if you ask.** A command you start with `&` keeps running after the hook ends.
- **With the daemon's environment.** A change to your shell's environment reaches a hook after a restart of the daemon. For `PATH` under the login service, see [service_path](#service_path).
- **With its result in the log.** A hook that fails or times out is a warning, and stops no other hook. What it printed is in the log at `log_level = "debug"`.

---

## Reloading

Save the config and the daemon reloads it. `mimi config reload` and **Reload Config** in the menu do the same, and also run your layouts from their files again.

A config with an error changes nothing, and the daemon keeps the one it has. `mimi config reload` prints the error, and `mimi status` shows how the last reload went. The menu bar title has a warning sign until a reload works.

**Reloadable**. A reload applies these at once:

- `settings.hook_timeout_secs`
- `settings.hook_shell`
- `settings.resize_debounce_ms`
- `[hooks]`, every hook kind
- `[tiling]`, every field
- `[border]`, every field
- `[mouse]`, every field
- `[appearance]`, every field

**Restart-only**. These need a restart, with `mimi services restart`, or
`mimi stop && mimi start` when you started mimi by hand:

- `settings.log_file`
- `settings.event_log_file`
- `settings.log_level`
- `settings.log_format`
- `settings.max_hook_workers`
- `settings.pid_file`
- `settings.socket_file`
- `systray.enabled`
- `systray.show_space_number`

**Reinstall-only**. This needs `mimi services install` again:

- `settings.service_path`

When you change one of the last two kinds, mimi still applies the rest. The log, `mimi config reload`, `mimi status`, and the menu then say what is left to do.

---

## Example

A config with tiling, borders, and a status bar:

```toml
[settings]
log_file = "~/.local/share/mimi/mimi.log"

[tiling]
enabled = true
layout = "~/.config/mimi/tiling/bsp.py"
layout_mode = "resident"

[[tiling.rules]]
bundle_id = "com.apple.systempreferences"
manage = false

[tiling.dropzone]
enabled = true

[border]
enabled = true

[hooks]
on_space_changed = ["sketchybar --trigger space_change INDEX=$mimi_SPACE_INDEX"]
on_tiling_changed = ["sketchybar --trigger tiling MODE=$mimi_TILING"]
```
