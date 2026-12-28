<div align="center">

<img src="resources/icon.svg" alt="mimi icon" width="128">

# mimi

A macOS command line tool that switches native Spaces and moves, resizes, and focuses windows, with SIP left on.

[![Latest Release](https://img.shields.io/github/v/release/y3owk1n/mimi?style=flat-square)](https://github.com/y3owk1n/mimi/releases)
[![License](https://img.shields.io/github/license/y3owk1n/mimi?style=flat-square)](LICENSE)
[![Sponsor](https://img.shields.io/badge/sponsor-%E2%9D%A4-30363D?style=flat-square)](https://github.com/sponsors/y3owk1n)

|  macOS 14+   | SIP                | Status                    |
| :----------: | :----------------: | :-----------------------: |
| Supported    | Leave it enabled   | Beta                      |

<sub>Config keys, CLI flags, and behaviour are settled. If a release breaks an existing config or script, its [CHANGELOG](CHANGELOG.md) entry links to a pull request that says what breaks and how to migrate.</sub>

[Install](#install) · [First run](#first-run) · [What it does](#what-mimi-does) · [Configure](#configure) · [Compare](#how-mimi-compares) · [Docs](#documentation)

</div>

---

<img src="docs/images/tour.webp" alt="Windows tile as they open. Then the commands move focus, swap two windows, stack two as tabs, maximize one, and switch to the next space.">

Every window and space move in mimi is a shell command, so you can bind it to a hotkey or call it from a script.

```bash
mimi action space 2                              # jump to space 2
mimi action move_window_to_space next --follow   # move the window and follow it
mimi action resize_window left-half --cycle      # half, two thirds, a third
mimi action focus_window left                    # focus by direction
```

## Why mimi

- **Native Spaces.** mimi switches the Mission Control spaces you already have, with the same dock swipe the trackpad sends and no animation.
- **No SIP changes.** mimi needs one permission, Accessibility, and loads nothing into the Dock.
- **The daemon is optional.** Focus, move, resize, and switch spaces from the CLI alone. Start the daemon for tiling, hooks, borders, and the menu bar, and for commands that go back, such as `space recent`.
- **Tiling is a program you own.** mimi runs your layout when windows change, and passes it the windows as JSON. It then applies the frames that your layout prints. Six layouts ship to start from.

---

## Install

```bash
brew install --cask y3owk1n/tap/mimi
```

<details>
<summary>Nix (nix-darwin, home-manager)</summary>

Add `github:y3owk1n/mimi` as a flake input, apply `mimi.overlays.default`, import `mimi.darwinModules.default` or `mimi.homeManagerModules.default`, then:

```nix
services.mimi.enable = true;
services.mimi.config = ''
  [systray]
  enabled = true
'';
```

`pkgs.mimi` uses the release zip and `pkgs.mimi-source` builds from source. Both modules add a launchd agent. Full examples are in the [Installation Guide](docs/INSTALLATION.md#nix).

</details>

<details>
<summary>oku</summary>

```bash
oku add -g github:y3owk1n/mimi --service
```

`--service` starts the daemon at login. `--from-source` builds the release tag, and `github:y3owk1n/mimi#mimi-main` builds the newest commit of `main`. Details are in the [Installation Guide](docs/INSTALLATION.md#oku).

</details>

<details>
<summary>Prebuilt binaries</summary>

Download from [GitHub Releases](https://github.com/y3owk1n/mimi/releases/latest):

| Architecture  | File                    |
| :------------ | :---------------------- |
| Apple Silicon | `mimi-darwin-arm64.zip` |
| Intel         | `mimi-darwin-amd64.zip` |

Each archive has a `.sha256` checksum file and a build provenance attestation,
which shows that this repository's release workflow built it:

```bash
gh attestation verify mimi-darwin-arm64.zip --repo y3owk1n/mimi
```

</details>

<details>
<summary>From source</summary>

Needs Go, the Xcode Command Line Tools and [just](https://github.com/casey/just).

```bash
git clone https://github.com/y3owk1n/mimi.git && cd mimi
just bundle   # builds build/Mimi.app
```

</details>

### First run

1. Write a config, then start the daemon now and at every login. If oku or Nix set up the login service, skip the second command.

   ```bash
   mimi config init          # writes ~/.config/mimi/config.toml
   mimi services install
   ```

2. When mimi asks for Accessibility, allow it in System Settings. [The name of the list depends on your macOS version](docs/INSTALLATION.md#1-allow-accessibility). A few seconds later, the number of your space appears in the menu bar.

3. Try a command. Your Mac switches to the next space with no animation:

   ```bash
   mimi action space next
   ```

4. If something does not work, run every check. mimi prints a fix for each one that fails:

   ```bash
   mimi doctor
   ```

To use the commands without the daemon, allow the app you run them from, such as your terminal, instead of Mimi.

---

## What mimi does

| Part         | What you get                                                                | Needs the daemon | Set up in    |
| :----------- | :-------------------------------------------------------------------------- | :--------------: | :----------- |
| **Actions**  | Switch spaces, and focus, move, resize, and close windows                    | For a few        | CLI flags    |
| **Queries**  | The spaces, windows, and displays as JSON                                    | No               | CLI flags    |
| **Tiling**   | Your layout program, run when windows change, with tabs for stacked windows | Yes              | `[tiling]`   |
| **Hooks**    | Your shell command on 22 app, window, space, system, and tiling events       | Yes              | `[hooks]`    |
| **Borders**  | An outline around each window, coloured by focus                            | Yes              | `[border]`   |
| **Menu bar** | The active space number, a switch for tiling, and a list of layouts         | Yes              | `[systray]`  |
| **Mouse**    | Focus that follows the pointer                                              | Yes              | `[mouse]`    |

[How the parts fit together](docs/HOW_IT_FITS.md) says what each command does to a tiled window and to any other.

Space switches and moves between spaces use private macOS calls, so a macOS update can break them. [Architecture](docs/ARCHITECTURE.md) lists which action uses what.

---

## Configure

The config is one TOML file, `~/.config/mimi/config.toml`. Save it and the running daemon picks up the change. If the config has an error, mimi rejects it and keeps the old one.

### Hotkeys

mimi has no hotkeys of its own. Bind its commands in skhd, Raycast, Alfred, Karabiner, Hammerspoon, or BetterTouchTool.

```bash
# ~/.skhdrc
alt - n         : mimi action space next
alt - p         : mimi action space prev
shift + alt - n : mimi action move_window_to_space next --follow
alt - h         : mimi action focus_window left
alt - l         : mimi action focus_window right
shift + alt - h : mimi action move_window left
shift + alt - l : mimi action move_window right
alt - m         : mimi action maximize_window
```

| Resize with presets | Switch spaces and move a window between them |
| :-- | :-- |
| <img src="docs/images/resize.webp" alt="A window goes to the left half, two thirds, a third, the right half, the center, and the full display, then back to its first size."> | <img src="docs/images/spaces.webp" alt="The display switches to the next space and back, then a window moves to the next space."> |

`focus_window`, `move_window`, and `maximize_window` work whether or not the window is tiled, so one set of hotkeys is enough. [Command line reference](docs/CLI.md)

### Tiling

```bash
mimi tiling init     # copies the layouts to ~/.config/mimi/tiling
```

```toml
[tiling]
enabled = true
layout = "~/.config/mimi/tiling/bsp.py"
```

The default config has a `[tiling]` section already, so change the lines there.

| | | |
| :-- | :-- | :-- |
| <img src="docs/images/layout-monocle.webp" alt="Four windows as tabs, with one filling the display"><br>**`monocle`** Every window fills the display | <img src="docs/images/layout-columns.webp" alt="Three windows side by side in equal columns"><br>**`columns`** Equal columns | <img src="docs/images/layout-master-stack.webp" alt="One wide window on the left and three stacked on the right"><br>**`master-stack`** One main window, the rest beside it |
| <img src="docs/images/layout-bsp.webp" alt="A large window on the left, and the right half split into smaller ones, two of them as tabs"><br>**`bsp`** Each new window splits the focused one, as Hyprland tiles | <img src="docs/images/layout-stacked.webp" alt="Three columns, two of them with a tab bar"><br>**`stacked`** Columns that hold several windows as tabs | <img src="docs/images/layout-strip.webp" alt="Two columns of a strip that continues past the edge of the display"><br>**`strip`** Columns that scroll sideways, as niri tiles |

The layouts are Python with the standard library only. A layout of your own can be in any language. [Tiling Guide](docs/TILING.md)

### Hooks

```toml
[hooks]
on_space_changed = [
  { run = "sketchybar --trigger space_change INDEX=$mimi_SPACE_INDEX" },
]
on_app_launch = [
  { run = "echo launched $mimi_APP_NAME >> ~/apps.log", app = "!Finder", async = true },
]
```

Filter a hook by app, bundle ID, window title, space, or display. A leading `!` negates the filter. [Hook reference](docs/CONFIGURATION.md#hooks)

### Borders

```toml
[border]
enabled = true
width = 4
active_color = "accent"      # the accent colour from System Settings
inactive_color = "#414141"
```

[Border reference](docs/CONFIGURATION.md#borders)

### Set up with an agent

Six skills teach coding agents such as Claude Code, Codex, and Cursor to answer questions about mimi, write your config, set up tiling, arrange your windows, and find out why something does not work:

```bash
npx skills add y3owk1n/mimi \
  --skill mimi-ask --skill mimi-setup-config --skill mimi-setup-layout \
  --skill mimi-arrange --skill mimi-troubleshoot --skill mimi-file-issue
```

---

## How mimi compares

| Tool                                                  | Approach                                          | Spaces                 | Needs SIP changes | Open source |
| :---------------------------------------------------- | :------------------------------------------------ | :--------------------- | :---------------: | :---------: |
| **mimi**                                              | Commands, hooks, borders, and a layout you write  | Native                 | No                | Yes         |
| [yabai](https://github.com/koekeishiya/yabai)         | BSP, stack, and float tiling with a query CLI      | Native                 | For space control | Yes         |
| [AeroSpace](https://github.com/nikitabobko/AeroSpace) | i3-style tree tiling                              | Its own workspaces     | No                | Yes         |
| [Amethyst](https://github.com/ianyh/Amethyst)         | xmonad-style automatic layouts                    | Native                 | No                | Yes         |
| [Rectangle](https://rectangleapp.com/)                | Snap to presets with shortcuts                    | Not managed            | No                | Yes         |
| [Hammerspoon](https://www.hammerspoon.org/)           | General macOS automation in Lua                   | Native, `hs.spaces`    | No                | Yes         |

Choose mimi to keep native Spaces and control them from the keyboard, or to write your tiling layout as a program.

---

## Documentation

| Guides                                               |                                                                  |
| :--------------------------------------------------- | :--------------------------------------------------------------- |
| [Installation](docs/INSTALLATION.md)                 | Homebrew, Nix, oku, source, the first run, updating, and removing |
| [Tiling](docs/TILING.md)                             | Your first tiled desktop, hotkeys, stacks, and your own layout   |
| [How the parts fit together](docs/HOW_IT_FITS.md)    | What each command and feature does when several are on           |
| [Troubleshooting](docs/TROUBLESHOOTING.md)           | Find a problem by what you see                                   |

| Reference                                  |                                                    |
| :----------------------------------------- | :------------------------------------------------- |
| [Command line](docs/CLI.md)                | Every command, flag, and output                     |
| [Configuration](docs/CONFIGURATION.md)     | Every setting, hook, and environment variable       |
| [Layout contract](docs/LAYOUT_CONTRACT.md) | Every field that a layout reads and prints         |

| Working on mimi                          |                                                   |
| :--------------------------------------- | :------------------------------------------------ |
| [Contributing](CONTRIBUTING.md)          | How to propose and land a change                  |
| [Development](docs/DEVELOPMENT.md)       | Build, test, and add a command                     |
| [Architecture](docs/ARCHITECTURE.md)     | How a command, the daemon, and the engine work     |

---

## Contributing

Report bugs through the [issue form](https://github.com/y3owk1n/mimi/issues/new/choose). To change the code, start with the [Contributing Guide](CONTRIBUTING.md).

One person builds mimi in their spare time. If you use it, you can [sponsor it](https://github.com/sponsors/y3owk1n).

[neru](https://github.com/y3owk1n/neru) adds keyboard hints, grids, and vim-style scrolling for clicking and scrolling inside apps. mimi's window and space code started in neru.

## License

MIT. See [LICENSE](LICENSE).
