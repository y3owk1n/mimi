# Command line reference

Every command, flag, and output. `mimi <command> --help` and `man mimi-<command>` say the same for the version you installed. For what a command does to a tiled window and to any other, see [How the parts fit together](HOW_IT_FITS.md).

- [Global flags](#global-flags)
- [Actions](#actions). Change the desktop once, now.
  - [Focus](#focus): `focus_window`, `focus_app`, `toggle_app`, `focus_display`
  - [Place a window](#place-a-window): `resize_window`, `move_window`, `maximize_window`, `float_window`, `apply_frames`
  - [Close, minimize, and full screen](#close-minimize-and-full-screen): `close_window`, `minimize_window`, `unminimize_window`, `fullscreen_window`
  - [Spaces and displays](#spaces-and-displays): `space`, `move_window_to_space`, `move_window_to_display`
- [Queries](#queries). Print the desktop as JSON.
- [Tiling](#tiling). Work with your layout.
- [The daemon](#the-daemon): `start`, `stop`, `status`, `doctor`
- [Hooks](#hooks): `list`, `fire`, `tail`
- [Login service](#login-service): `install`, `uninstall`, `start`, `stop`, `restart`, `status`
- [Config file](#config-file): `init`, `validate`, `dump`, `reload`
- [Shell completion](#shell-completion)
- [Interrupting a command](#interrupting-a-command)

---

## Global flags

| Flag | Short | Description |
| --- | --- | --- |
| `--config <path>` | `-c` | Use this config file. [Configuration](CONFIGURATION.md#where-the-config-lives) has the default |
| `--verbose` | `-v` | Print debug logs on stderr |
| `--version` | | Print the version, git commit, and build date |
| `--help` | `-h` | Print the help of a command |

`-v` leaves stdout alone, so a query still pipes into `jq`. An action or query with `-v` runs in the CLI and not in the daemon, because the daemon writes to its own log. `mimi start -v` runs the daemon at `log_level = "debug"`, whatever the config says.

---

## Actions

`mimi action <name>` changes the desktop once. When the daemon runs, it carries out the action, which is faster. Otherwise the CLI does. Both need [Accessibility](INSTALLATION.md#1-allow-accessibility).

An action works on the window in front, unless it takes `--number` and you give it. `mimi query windows` prints the number of each window, and it stays the same for as long as the window is open. Except for `focus_window` and `unminimize_window`, the window has to be on the space in front.

`next` and `prev` wrap at the end.

### Focus

#### `mimi action focus_window [word]`

```bash
mimi action focus_window left
mimi action focus_window next --same-app    # as Command-` does
mimi action focus_window floating           # to a floating window, and back
mimi action focus_window --number 4242
```

| Word | Focuses |
| --- | --- |
| `next`, or no word | The next window on the space |
| `prev` | The previous one |
| `left`, `right`, `up`, `down` | The nearest window on that side. In a tiling layout, the layout picks |
| `recent` | The window that was in front before this one. Run it again to return |
| `floating` | From a tiled window, the floating window that was in front last. From a floating window, the last tiled one. Needs the daemon running with tiling on |

A browser's picture in picture video counts as a floating window. `next`, `prev`, `floating`, and `--number` go to it. The other words, `focus_display`, and a switch of space pass over it, since it is in front of every other window.

| Flag | Description |
| --- | --- |
| `--same-app` | Stay within the app of the focused window. Works with every word |
| `--cycle` | With `floating`, go on to the next floating window instead of back to a tiled one |
| `--number <n>` | Focus this window. Takes no word and no other flag. For a window on another space, mimi switches to that space first |

`--left`, `--right`, `--up`, `--down`, and `--backward` are the old names of the words. They still work.

#### `mimi action focus_app <name|bundle-id>`

Bring an app to the front, switching to its space first. The case of the name does not matter.

```bash
mimi action focus_app Safari
mimi action focus_app com.apple.Safari
mimi action focus_app Safari || open -a Safari    # start it when it is not running
```

- When the app is not in front, you get the window you used last.
- When it is in front, each run goes to its next window, by space and then by age.
- mimi skips minimized windows.
- An app with no window opens one, as a click on its Dock icon does.

A coding agent can use it to bring your terminal forward when it waits for you. Save this as an executable file, such as `~/.local/bin/agent-waiting`, with the name of your terminal in both places:

```bash
#!/bin/sh
# Do nothing when the terminal is in front already, since focus_app would go to its next window.
mimi query window | grep -q '"app":"Ghostty"' || mimi action focus_app Ghostty
```

Then name the file in the agent's own config. For Claude Code, that is a [notification hook](https://code.claude.com/docs/en/hooks#notification) in `~/.claude/settings.json`:

```json
{
  "hooks": {
    "Notification": [
      {
        "matcher": "permission_prompt|idle_prompt",
        "hooks": [{ "type": "command", "command": "~/.local/bin/agent-waiting" }]
      }
    ]
  }
}
```

For Codex, it is [`notify`](https://learn.chatgpt.com/docs/config-file/config-advanced) in `~/.codex/config.toml`, which runs at the end of each turn:

```toml
notify = ["/Users/me/.local/bin/agent-waiting"]
```

The terminal takes the keyboard when it comes forward, even while you type in another app.

#### `mimi action toggle_app <name|bundle-id>`

Show an app on every space and bring it to the front, or hide it when it is in front. One hotkey then opens a terminal or a notes window wherever you are, and hides it again.

```bash
mimi action toggle_app Ghostty
mimi action toggle_app Ghostty || open -a Ghostty    # start it when it is not running
```

- It applies to every window of the app, and to the ones it opens later.
- An app with no window opens one, also when the app is in front.
- The space in front does not change. The one exception is a full-screen space, which macOS leaves to show the app.
- With more than one display, the app stays on the display it is on.
- The app stays on every space until it quits. To end that sooner, bring the app to the front and run `mimi action move_window_to_space 1 --whole-app`.
- A layout tiles the app on every space. To keep it floating, add a [rule](CONFIGURATION.md#rules) with `manage = false`.

#### `mimi action focus_display <number|next|prev>`

Focus the window in front on another display. Displays count from left to right, then from top to bottom.

```bash
mimi action focus_display 2
mimi action focus_display next
```

A display with no window becomes the active one, for the menu bar and the next window that opens. Focus then stays where it was.

### Place a window

#### `mimi action resize_window [preset] [flags]`

Give the window a size and a place. It takes a preset, or at least one flag besides `--number`.

<img src="images/resize.webp" alt="A window goes to the left half, two thirds, a third, the right half, the center, and the full display, then back to its first size.">

```bash
mimi action resize_window left-half
mimi action resize_window left-half --cycle          # then two thirds, then a third
mimi action resize_window center --width-percent 80 --height-percent 90
mimi action resize_window --width 1024 --height 768 --anchor br
mimi action resize_window --dx -50 --dw 100          # move and grow from where it is
mimi action resize_window fill --no-margin
mimi action resize_window restore
```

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
| `center`       | Centre the window at 60% x 80% of the screen |
| `fill`         | Fill entire screen                   |
| `restore`      | Not a size. Puts the window back where it was before mimi resized it, until you move or resize it yourself. Needs the daemon. Takes no flag but `--number` |

**Size:**

| Flag                     | Description                            |
| ------------------------ | -------------------------------------- |
| `--width, -w <points>`   | Absolute window width in points        |
| `--height <points>`      | Absolute window height in points       |
| `--width-percent <pct>`  | Width as percentage of screen (0-100)  |
| `--height-percent <pct>` | Height as percentage of screen (0-100) |

**Position:**

| Flag | Description |
| --- | --- |
| `--x <points>`, `--y <points>` | Where the anchor of the window goes, from the top-left corner of the main display |
| `--anchor, -a <anchor>` | The point of the window to place. Without `--x` or `--y`, it goes to that edge or the centre of the display, so `--anchor cc` centres a window and keeps its size |

```
tl  tc  tr       top-left, top-center, top-right
cl  cc  cr       center-left, center-center, center-right
bl  bc  br       bottom-left, bottom-center, bottom-right
```

**From where it is:**

| Flag | Description |
| --- | --- |
| `--dx <points>` | Move right. A negative number moves left |
| `--dy <points>` | Move down. A negative number moves up |
| `--dw <points>` | Make wider. A negative number makes it narrower |
| `--dh <points>` | Make taller. A negative number makes it shorter |

These combine with each other and `--number`, and with nothing else.

**Other flags:**

| Flag | Description |
| --- | --- |
| `--cycle` | With `left-half` or `right-half`, step through half, two thirds, and a third. The step follows from the size the window has. Takes no size, position, or anchor |
| `--margin`, `--no-margin` | Leave the macOS tiled-window margins, or none. Without either, mimi follows the setting in System Settings |
| `--number <n>` | Resize this window |

Margins are full at the edges of the display and half where two windows meet. A window too small to give up its margins gets the size you asked for.

#### `mimi action move_window <left|right|up|down>`

Move the window to one side. A tiled window moves in its layout. Any other window fills that half of the display.

```bash
mimi action move_window left
```

#### `mimi action maximize_window`

Fill the display. Run it again to put the window back.

```bash
mimi action maximize_window
```

Only the daemon remembers the old size, so without it the command only fills. If you move the window in between, the next run fills again.

#### `mimi action float_window`

Take the window out of the tiling layout, and leave it where it is. Run it again to put the window back in the layout. It fails when no layout has the window.

```bash
mimi action float_window
```

#### `mimi action apply_frames [--file <path>]`

Move and resize several windows at once. A script that arranges windows needs only this action, `mimi query windows`, and `mimi query displays`.

```bash
mimi action apply_frames < frames.json
mimi action apply_frames --file frames.json
my-layout | jq .frames | mimi action apply_frames
```

The input is a JSON array. Coordinates start at the top-left corner of the main display, and `y` grows downward:

```json
[{"number":4242,"frame":{"x":0,"y":25,"width":720,"height":875}},
 {"number":4243,"frame":{"x":720,"y":25,"width":720,"height":875}}]
```

mimi rejects the whole input when it is empty, names a window twice, or has a frame with no width or height. No window moves then. Otherwise it tries every frame, and fails with the name of each window it could not place.

### Close, minimize, and full screen

```bash
mimi action close_window
mimi action minimize_window --number 4242
mimi action unminimize_window --number $(mimi query minimized | jq '.windows[0].number')
mimi action fullscreen_window
```

All four take `--number <n>`.

#### `mimi action close_window`

Press the close button. The app may ask to save, or keep the window open, as with Command-W.

#### `mimi action minimize_window`

Minimize the window to the Dock.

#### `mimi action unminimize_window --number <n>`

Bring a minimized window back to the front. `mimi query minimized` has the numbers.

#### `mimi action fullscreen_window`

Put the window in native full screen, or take it out. A window in full screen has a space of its own, and tiling leaves it alone.

### Spaces and displays

Spaces have the numbers of Mission Control, counted across every display.

mimi works with **Displays have separate Spaces** on or off in System Settings > Desktop & Dock. With it off, every display shows the same space, and a switch changes every display.

#### `mimi action space <number|next|prev|recent>`

Switch to a space, with no animation.

<img src="images/spaces.webp" alt="The display switches to the next space and back, then a window moves to the next space.">

```bash
mimi action space 2
mimi action space next --same-display
mimi action space recent
```

| Word | Goes to |
| --- | --- |
| A number | That space |
| `next`, `prev` | The space beside this one |
| `recent` | The space you were on before the last switch, however you switched. Moving focus to another display counts too. Needs the daemon |

| Flag | Description |
| --- | --- |
| `--same-display` | With `next` or `prev`, stay on this display |

- The front window of the space gets focus. On an empty space, focus stays where it was.
- For a space on another display, mimi moves the pointer to the centre of that display and leaves it there. With Displays have separate Spaces off, the pointer stays where it is.
- While you drag a window, mimi switches with the macOS keyboard shortcut instead, with its animation, and the window comes along. This works for the first 16 desktops of the display the pointer is on, and not for full-screen spaces.
- The command fails when the space does not come to the front within a second. See [Troubleshooting](TROUBLESHOOTING.md#a-space-does-not-switch).

#### `mimi action move_window_to_space <number|next|prev|recent>`

Move the window to another space. It takes the same words as `space`.

```bash
mimi action move_window_to_space 3
mimi action move_window_to_space next --follow
mimi action move_window_to_space 3 --whole-app
```

| Flag | Description |
| --- | --- |
| `--follow` | Go to the space with the window |
| `--same-display` | With `next` or `prev`, stay on this display |
| `--whole-app` | Move every window of the app, also minimized ones and ones on other spaces |
| `--number <n>` | Move this window |

On macOS 27.3 and later, a window whose app has others moves with the space-switch animation. `--whole-app` never does. See [Moving a window on macOS 27.3](TROUBLESHOOTING.md#moving-a-window-on-macos-273-and-later).

#### `mimi action move_window_to_display <number|next|prev>`

Move the window to the space in front on another display. It keeps the share of the display it had.

```bash
mimi action move_window_to_display next
mimi action move_window_to_display 2 --number 4242    # focus stays where it was
```

### When an app does not respond

When you focus, resize, or move a window, the daemon waits 250 ms for its app and then goes on. The command succeeds, and the window takes its new place or focus when the app responds again. The daemon logs a warning. Without the daemon, the command waits and then fails.

---

## Queries

`mimi query <name>` prints one line of JSON and changes nothing. When a query fails, it prints nothing on stdout.

```bash
mimi query space | jq .index
mimi query windows | jq -r '.windows[].app'
```

| Query | Prints | Needs Accessibility |
| --- | --- | :---: |
| [`space`](#mimi-query-space) | The space in front | No |
| [`spaces`](#mimi-query-spaces) | Every space, with its windows | No |
| [`window`](#mimi-query-window) | The window in front | Yes |
| [`windows`](#mimi-query-windows) | Every window on the space in front | Yes |
| [`minimized`](#mimi-query-minimized) | Every minimized window | Yes |
| [`displays`](#mimi-query-displays) | Every display | No |
| [`margins`](#mimi-query-margins) | The macOS tiled-window margins | No |

Frames are in points. They start at the top-left corner of the main display, and `y` grows downward. While an app does not respond, the daemon answers with the last titles and minimized windows it knows.

### `mimi query space`

```
$ mimi query space
{"index":2,"count":5}
```

`index` is the number that `mimi action space` takes. With several displays, it is the space on the display with keyboard focus, which can be another one than the pointer is on.

### `mimi query spaces`

```
$ mimi query spaces
{"focused":1,"spaces":[{"index":1,"id":1,"display":1,"visible":false,"fullScreen":false,"windows":[]},{"index":2,"id":5,"display":1,"visible":true,"fullScreen":false,"windows":[4242]}]}
```

| Field | Meaning |
| --- | --- |
| `focused` | The place in `spaces` of the space with keyboard focus, counted from 0, or -1 |
| `index` | The number of the space |
| `id` | The number macOS gives the space. It stays the same when you reorder spaces |
| `display` | The display the space is on. It is 0 with Displays have separate Spaces off, because every display shows the space |
| `visible` | Whether the space is in front on its display |
| `fullScreen` | Whether it is the space of a full-screen window |
| `windows` | The windows on it by number, front to back, less the minimized ones |

### `mimi query window`

```
$ mimi query window
{"number":4242,"pid":501,"app":"Safari","bundleId":"com.apple.Safari","title":"Start Page","frame":{"x":100,"y":50,"width":1024,"height":768},"order":0,"space":2,"display":1}
```

The fields are those of one window in `mimi query windows`, without `onTop`.

### `mimi query windows`

```
$ mimi query windows
{"focused":0,"windows":[{"number":4242,"pid":501,"app":"Safari","bundleId":"com.apple.Safari","title":"Start Page","frame":{"x":0,"y":25,"width":1440,"height":875},"order":0,"space":2,"display":1}]}
```

| Field | Meaning |
| --- | --- |
| `focused` | The place in `windows` of the focused window, counted from 0, or -1 |
| `number` | The number of the window, which `--number` takes |
| `pid`, `app`, `bundleId` | The app |
| `title`, `frame` | The title, and where the window is |
| `order` | Its place from front to back, 0 for the one in front |
| `onTop` | `true` for a window that stays over the others, such as a picture in picture video. Left out for the rest |
| `space` | The space it is on, or 0 for a window on every space |
| `display` | The display that holds its centre |

The list is in the order `focus_window next` follows, which is not `order`.

### `mimi query minimized`

```
$ mimi query minimized
{"windows":[{"number":4242,"pid":501,"app":"Safari","bundleId":"com.apple.Safari","title":"Start Page"}]}
```

These are from every space. `unminimize_window --number` takes the number.

### `mimi query displays`

```
$ mimi query displays
[{"index":1,"id":1,"frame":{"x":0,"y":0,"width":1440,"height":900},"visible":{"x":0,"y":25,"width":1440,"height":875}}]
```

`index` is the number that `move_window_to_display` takes. `visible` is the display less the menu bar and the Dock.

### `mimi query margins`

```
$ mimi query margins
{"enabled":true,"size":8}
```

---

## Tiling

The daemon runs the layout that `[tiling]` names. [Tiling](TILING.md) is the guide, and [Configuration](CONFIGURATION.md#tiling) has the settings.

| Command | Does | Without the daemon |
| --- | --- | --- |
| [`init`](#mimi-tiling-init) | Copy the example layouts | Works |
| [`preview`](#mimi-tiling-preview) | Print what the layout would do | Works |
| [`cmd`](#mimi-tiling-cmd-name-args) | Send the layout a command | Runs the layout once, with no state |
| [`relayout`](#mimi-tiling-relayout) | Lay the windows out again | Runs the layout once, with no state |
| [`layout`](#mimi-tiling-layout-namenextprevdefault) | Switch this space to another layout | Fails, or lists no layouts |
| [`pause`, `resume`, `toggle`](#mimi-tiling-pause-resume-toggle) | Stop and start tiling | Fails |
| [`tab`](#mimi-tiling-tab-nextprevoutclose-others) | Work with the tabs of a stack | Fails |
| [`windows`](#mimi-tiling-windows) | Print who places each window | Says `off` |
| [`state`](#mimi-tiling-state) | Print what the layout remembers | Prints nothing held |
| [`reset`](#mimi-tiling-reset) | Forget what the layout remembers | Forgets nothing |

### `mimi tiling init`

Copy the layouts of this mimi version beside your config, to `~/.config/mimi/tiling` by default. It prints the config lines that turn one on.

```bash
mimi tiling init
mimi tiling init --dir /tmp/mimi-layouts && diff -r ~/.config/mimi/tiling /tmp/mimi-layouts
```

| Flag | Description |
| --- | --- |
| `--dir <path>` | Write them to another directory, for example to compare a newer version with your copy |
| `--force` | Replace the files that are already there. Without it, mimi writes nothing when one of them is |

mimi never replaces a symlink, or a file in a symlinked directory, as a dotfiles manager makes.

### `mimi tiling preview`

Run the layout once and print its output. No window moves, and it works with `enabled = false`.

```
$ mimi tiling preview
[{"display":1,"space":2,"frames":[{"number":4242,"frame":{"x":8,"y":33,"width":1904,"height":1034}}],"state":null}]
$ mimi tiling preview --input | jq '.[].windows[].app'
"Safari"
```

There is one entry for each display that has a window. `--input` prints what mimi would give the layout, and does not run it.

### `mimi tiling cmd <name> [args...]`

Send the layout a command. The layout decides what the name means, and the [table of layouts](TILING.md#pick-a-layout) lists what the shipped ones answer.

```bash
mimi tiling cmd swap left
mimi tiling cmd ratio -0.05
```

Everything after the name goes to the layout. A name that the layout does not list is an error.

### `mimi tiling relayout`

Run the layout again and put every window in its frame.

```bash
mimi tiling relayout
```

### `mimi tiling layout [name|next|prev|default]`

Switch the space in front to another layout. Other spaces keep theirs.

```bash
mimi tiling layout bsp        # the layout of that name
mimi tiling layout next       # the next one, by name
mimi tiling layout default    # back to the one in the config
```

You can switch to every layout in the config, and to the other scripts beside them that you can run. The switch lasts until you log out or the config names other layouts. To keep it, change `layout` or add a [`[[tiling.layouts]]`](CONFIGURATION.md#a-layout-per-display-or-space) entry.

With no name, it prints the layouts. `commands` is what `mimi tiling cmd` can send to the current one:

```
$ mimi tiling layout
{"current":"bsp","default":"strip","layouts":["bsp","columns","strip"],"commands":["focus","swap","togglemax"]}
```

When two layouts have the same name, the second is `bsp-2`.

### `mimi tiling pause`, `resume`, `toggle`

Stop mimi from placing windows, and start again.

```bash
mimi tiling toggle    # one hotkey for both
```

Every window stays where it is. mimi draws no tab bars and no drop zone, and `mimi tiling cmd` and `relayout` fail. `resume` puts the windows back where the layout had them. A config reload does not end a pause, and a restart of the daemon does.

### `mimi tiling tab <next|prev|out|close-others>`

Do with the keyboard what the tab bar does with the mouse, for the stack that the window in front is in.

```bash
mimi tiling tab next
```

| Word | Does |
| --- | --- |
| `next`, `prev` | Show the tab beside this one, and wrap at the end |
| `out` | Take the window out of the stack |
| `close-others` | Close every other window of the stack. One that asks to save comes to the front |

It works with the tab bar off too, and fails when the window is in no stack.

### `mimi tiling windows`

Print who places each window on the spaces in front.

```
$ mimi tiling windows
{"mode":"on","layout":"bsp","tiled":[4242,4243,4244],"floating":[4245],"keptOut":[4246],"stacks":[[4242,4243]]}
```

| Field | Meaning |
| --- | --- |
| `mode` | `on`, `paused`, or `off` |
| `layout` | The layout of the window in front |
| `tiled` | The windows a layout places, stacked ones too |
| `floating` | The windows a layout leaves alone, as after `float_window` |
| `keptOut` | The windows that a rule with `manage = false` keeps from the layout, and the ones that stay on top, such as a picture in picture video |
| `stacks` | The windows of each stack, in the order of its tabs |

A window in full screen, or on a display with no layout, is in no list. The lists are empty while the mode is `paused` or `off`.

### `mimi tiling state`

Print what the daemon holds for your layout. Use it when you write one.

```
$ mimi tiling state | jq -c
{"spaces":[{"display":1,"displayId":7,"spaceId":5,"space":2,"state":{"ratio":0.6}}],"unmanaged":[4243],"minSizes":{"4242":{"width":800,"height":0}}}
```

| Field | Meaning |
| --- | --- |
| `spaces` | What the layout returned last as `state`, for each display and space it ran for |
| `display`, `space` | Their numbers now, or 0 for a display that is gone or a space that is not in front |
| `displayId`, `spaceId` | The numbers macOS gives them |
| `unmanaged` | The windows the layout leaves alone |
| `minSizes` | The size that a window kept when mimi asked it for less, by window number. It has only windows whose app does not report a smallest size. `mimi tiling preview --input` has the reported sizes too |

### `mimi tiling reset`

Forget what the layout returned for the space in front on each display, which windows float there, and every minimum size that mimi learned. It prints how many spaces it forgot.

```bash
mimi tiling reset          # the spaces in front
mimi tiling reset --all    # every space
```

Use it when the layout no longer matches the windows, or when an update let an app's windows get smaller. A restart of the daemon forgets only the minimum sizes. No window moves until the next event, or until you run `mimi tiling relayout`.

---

## The daemon

### `mimi start`

Run the daemon in this terminal. When there is no config, it offers to write one. To run it at login, use [`mimi services install`](#login-service).

```bash
mimi start
mimi start -c /path/to/config.toml
```

### `mimi stop`

Stop the daemon. When it is not running, the command says so and exits 0.

```bash
mimi stop
```

A login service starts the daemon again a moment later. `mimi stop` then says so, and names the command that stops the service. **Quit Mimi** in the menu quits until the next login.

### `mimi status`

Print whether the daemon runs, what it may do, and what is on.

```
$ mimi status
mimi: running (pid 4774)
accessibility (this CLI): granted
ipc: socket available at /Users/me/.local/share/mimi/mimi.sock
daemon: v0.23.1, up 2h3m0s, config /Users/me/.config/mimi/config.toml
features: 3 hook(s), tiling on, drop zone on, tab bar off, borders on, focus follows mouse off, systray off
accessibility (daemon): granted
last reload: applied 5m0s ago (fsnotify)
```

- **The two Accessibility lines** can differ, since macOS grants it to each program. Tiling, hooks, and borders need the daemon's.
- **The daemon line** says so when the daemon is another build than this CLI. Restart the daemon after an update.
- **The last reload** says whether the config applied and what asked for the reload. `fsnotify` is a saved file, and `sighup` is the command or the menu. After a failure it has the reason.
- **A layout line** appears while a layout does not work, with the time and the error:

  ```
  layout: bsp stopped working at 10:42:07: NameError: name 'gap' is not defined: exit status 1
  ```

`--json` prints the same facts as one line of JSON. `daemon` is missing when no daemon answered, and `daemonError` then has the reason.

```
$ mimi status --json | jq -c '{running, socketAvailable, version: .daemon.version}'
{"running":true,"socketAvailable":true,"version":"v0.23.1"}
```

### `mimi doctor`

Run every check, and print a fix under each that fails. It exits 1 when one fails. A `warn` stops nothing.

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
ok    layout               /Users/me/.config/mimi/tiling/bsp.py: 5 frames for 5 windows
ok    space switch         macOS 27 encoding
```

| Check | Looks at |
| --- | --- |
| `config` | Whether the config parses, and has only settings mimi knows |
| `accessibility`, `daemon accessibility` | Whether the CLI and the daemon have it |
| `daemon`, `socket`, `daemon build` | Whether the daemon runs, answers, and is the same build as the CLI |
| `service` | The login service, and the name of another installer's service when that one runs mimi |
| `hook commands` | Whether the `PATH` of the service has the command of every hook |
| `log file` | Whether mimi can write it |
| `layout` | Whether each layout answers for one, two, and five made-up windows. No real window moves |
| `space switch` | How mimi switches spaces on this macOS. On macOS 27 and later it fails while **Swipe between full-screen applications** is off in Trackpad settings |

`--json` prints the checks as one line of JSON, each with `name`, `status`, `detail`, and `fix` when there is one:

```
$ mimi doctor --json | jq -c '.[0]'
{"name":"config","status":"ok","detail":"/Users/me/.config/mimi/config.toml"}
```

`--report` prints the checks as Markdown for a GitHub issue. It adds the versions and what the daemon has on, and writes your home directory as `~`. Read it before you post it, since a check can name a hook command or a layout.

```bash
mimi doctor --report | pbcopy
```

---

## Hooks

[Configuration](CONFIGURATION.md#hooks) says how to write a hook. These commands show what your hooks do. Only `tail` needs the daemon.

### `mimi hooks list`

Print every hook in the config, with its filters.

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

The number is the `index` that the daemon's log gives the hook.

### `mimi hooks fire <kind> [flags]`

Run the hooks of one kind now, with an event you make up. mimi runs them as the daemon does and prints what each one did.

```
$ mimi hooks fire on_app_activate --app Safari --bundle-id com.apple.Safari
[0] matched, ok in 12ms
    active: Safari
[1] skipped: app filter mismatch
```

| Flag | Sets |
| --- | --- |
| `--app` | `mimi_APP_NAME` |
| `--bundle-id` | `mimi_BUNDLE_ID` |
| `--pid` | `mimi_PID` |
| `--title` | `mimi_WINDOW_TITLE` |
| `--number` | `mimi_WINDOW_NUMBER` |
| `--display` | `mimi_DISPLAY_INDEX`, which a `display` filter reads |
| `--extra key=value` | `mimi_KEY`. Give it again for more. `--extra space_index=2` is what a `space` filter reads |

It waits for `async` hooks too. It exits 1 when a hook that matched fails or times out.

### `mimi hooks tail [--kind <kind>]...`

Print each event as it happens, before any filter, until you press Ctrl-C. Use it to see whether an event fires at all and what it carries. You need no hook for it.

```
$ mimi hooks tail --kind app_activate --kind workspace_changed
{"id":"...","kind":"app_activate","appName":"Safari","bundleId":"com.apple.Safari","pid":501,"at":"..."}
{"id":"...","kind":"workspace_changed","at":"...","extra":{"space_index":"2","space_count":"9","windows_count":"4","info":"..."}}
```

`--kind` takes a `[hooks]` key or an event name, more than once if you like. Without it you get every kind. mimi queues up to 64 events for the command. When the queue is full, mimi drops new events.

---

## Login service

`mimi services` runs the daemon at login, as a launchd agent. If a Nix module or oku set up the service that runs mimi, `status` names it. `install`, `start`, `stop`, and `restart` then change nothing and say what to do instead.

```bash
mimi services install    # now and at every login
mimi services status
mimi services restart    # after an update
mimi services stop       # stays stopped across logins, until start
```

### `mimi services install`

Set up the service and start it. Run it again after you change `settings.service_path` or `settings.log_file`, because the service keeps the values it had when you installed it.

| It prints | What happened |
| --- | --- |
| `Service installed and loaded successfully` | The service is new |
| `Service plist updated and service reloaded` | Something had changed, and the service restarted |
| `Service already up to date` | Nothing had changed |

It refuses in three cases:

- `~/Library/LaunchAgents/com.y3owk1n.mimi.plist` is not a regular file, such as a symlink that Nix made.
- launchd has a service named `com.y3owk1n.mimi`, and that file does not exist.
- `launchctl` cannot run.

When the old service does not stop within five seconds, the install fails and changes nothing. When the new one does not load, run the command again.

### `mimi services uninstall`

Stop the service and remove it. When there is none, the command changes nothing. When the service does not stop, the command fails and removes nothing, so run it again.

### `mimi services start`, `stop`, `restart`

`stop` keeps the service installed but stopped, across logins too, until `start`. A plain `mimi stop` does not last, because launchd starts the daemon again. `restart` needs a loaded service:

```
$ mimi services restart
Error: [SERVICE_FAILED] there is no loaded service to restart; run `mimi services install` first
```

### `mimi services status`

Print whether the service is loaded and whether it runs, then where its console output goes:

```
$ mimi services status
Service loaded and running (pid 1478)
Captured stdout: /Users/me/.local/state/mimi/mimi.out.log (2.0 KB)
Captured stderr: /Users/me/.local/state/mimi/mimi.err.log (not created yet)
```

[Troubleshooting](TROUBLESHOOTING.md#reading-mimi-services-status) explains each line it can print, and [where the output goes](TROUBLESHOOTING.md#where-the-service-writes-its-output).

---

## Config file

[Configuration](CONFIGURATION.md) has the settings.

### `mimi config init`

Write the default config. It refuses when there is one already. `--force` replaces it with the default.

```bash
mimi config init
```

### `mimi config validate`

Check the config. It exits 1 and prints the problems when there are any, misspelled settings among them:

```
$ mimi config validate
Config invalid:
  tiling.enabeld: not a recognized setting
  hooks.on_window_focussed: not a recognized hook kind

Recognized hook kinds:
  on_app_activate
  ...
```

The daemon only warns about a setting it does not know, and runs the rest.

### `mimi config dump`

Print the config with every default filled in, as JSON. The keys are in camelCase, such as `hookTimeoutSecs`.

```bash
mimi config dump | jq .tiling
```

### `mimi config reload`

Reload the config in the running daemon, and run your layouts from their files again. Use it after you edit a layout. **Reload Config** in the menu does the same.

```
$ mimi config reload
Configuration reloaded
Restart the daemon to apply: settings.log_level
```

The second line appears when you changed a setting that needs a restart, and a third for one that needs `mimi services install`. When the config has an error, the command prints it and exits 1, and the daemon keeps the config it had.

It prints `Configuration reload requested` when it can signal the daemon but not reach its socket. It fails when the daemon does not answer within five seconds.

---

## Shell completion

### `mimi completion <bash|zsh|fish|powershell>`

Print a completion script. [Installation](INSTALLATION.md#shell-completions) says where to put it.

Tab completes commands, flags, and the words a command takes, such as the presets of `resize_window`. With the daemon running, it also completes your layouts and the commands of the current one.

---

## Interrupting a command

A second Ctrl-C always ends a command at once, with exit status 130. The first one does this:

| Command | First Ctrl-C |
| --- | --- |
| `mimi start` | Shuts the daemon down |
| `mimi services install`, `uninstall`, `start`, `stop`, `restart` | Stops, and says where it stopped |
| `mimi services status`, `mimi doctor` | Stops asking launchd, and prints that the state is unknown |
| `mimi hooks fire` | Kills the hook that is running, starts no more, and prints what ran |
| `mimi hooks tail` | Ends it |
| `mimi tiling preview`, and `cmd` and `relayout` without the daemon | Kills the layout if it is still running |
| Every other command | Nothing. The command finishes and exits 0 |

If a second Ctrl-C ends `mimi start` before it has shut down, its PID file stays behind. The next `mimi start` overwrites it.
