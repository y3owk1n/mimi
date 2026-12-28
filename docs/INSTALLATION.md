# Installation

mimi needs macOS 14 or later and one permission, Accessibility.

| Method | Pick it if |
| --- | --- |
| [Homebrew](#homebrew) | You use Homebrew. This is one command |
| [Nix](#nix) | You manage your Mac with nix-darwin or Home Manager |
| [oku](#oku) | You manage your tools with oku |
| [Release zip](#release-zip) | You want no package manager |
| [From source](#from-source) | You work on mimi, or want to change it |

After any of them, do the [first run](#first-run).

- [First run](#first-run)
- [Agent skills](#agent-skills)
- [Shell completions](#shell-completions)
- [Updating](#updating)
- [Uninstalling](#uninstalling)

---

## Homebrew

```bash
brew install --cask y3owk1n/tap/mimi
```

The cask installs `Mimi.app`, the `mimi` command, the man pages, and completions for bash, zsh, and fish. The cask is in [y3owk1n/homebrew-tap](https://github.com/y3owk1n/homebrew-tap). Report problems with it there.

The `mimi-nightly` cask installs the [nightly build](https://github.com/y3owk1n/mimi/releases/tag/nightly), which follows `main`. Homebrew refuses to install both, so uninstall one first.

```bash
brew install --cask y3owk1n/tap/mimi-nightly
```

---

## Nix

The flake has an overlay, a nix-darwin module, and a Home Manager module. `pkgs.mimi` is the release zip and `pkgs.mimi-source` builds from source. Both install completions for bash, zsh, and fish.

Add the input to your flake:

```nix
inputs.mimi.url = "github:y3owk1n/mimi"; # or "https://flakehub.com/f/y3owk1n/mimi/0.1"
```

Then use one of the two modules.

**nix-darwin:**

```nix
{
  outputs = { nix-darwin, mimi, ... }: {
    darwinConfigurations.your-hostname = nix-darwin.lib.darwinSystem {
      modules = [
        { nixpkgs.overlays = [ mimi.overlays.default ]; }
        mimi.darwinModules.default
        {
          services.mimi.enable = true;
          services.mimi.config = ''
            [systray]
            enabled = true
            show_space_number = true
          '';
        }
      ];
    };
  };
}
```

**Home Manager:**

```nix
{
  outputs = { nixpkgs, home-manager, mimi, ... }: {
    homeConfigurations.your-username = home-manager.lib.homeManagerConfiguration {
      pkgs = nixpkgs.legacyPackages.aarch64-darwin;
      modules = [
        { nixpkgs.overlays = [ mimi.overlays.default ]; }
        mimi.homeManagerModules.default
        {
          services.mimi.enable = true;
          services.mimi.configFile = ./mimi/config.toml;
        }
      ];
    };
  };
}
```

### Module options

Both modules have the same options, under `services.mimi`:

| Option | Default | Meaning |
| --- | --- | --- |
| `enable` | `false` | Install mimi and its launchd agent |
| `package` | `pkgs.mimi` | Set `pkgs.mimi-source` to build from source |
| `config` | The default config | The config, as TOML text |
| `configFile` | `null` | A path to a config file. It wins over `config` |
| `launchd.enable` | `true` | Run the daemon at login |
| `launchd.keepAlive` | `true` | Start the daemon again when it exits |
| `extraEnvironment` | `{}` | Environment variables for the daemon and its hooks |

They differ in where things go:

| | nix-darwin | Home Manager |
| --- | --- | --- |
| Package | `environment.systemPackages` | `home.packages` |
| Config | A file in the Nix store, passed with `--config` | `~/.config/mimi/config.toml` |
| Default `PATH` of the daemon | `/run/current-system/sw/bin`, the default Nix profile, `/opt/homebrew/bin` and the system directories | The same, with `~/.nix-profile/bin` and `/etc/profiles/per-user/<username>/bin` first |

`PATH` in `extraEnvironment` replaces that default. Set it when a hook works from your shell and not from the daemon.

### Without a module

Apply the overlay and install the package. You then write the config and the login service yourself, or run `mimi services install`.

```nix
{
  outputs = { self, nixpkgs, nix-darwin, mimi, ... }: {
     darwinConfigurations.your-hostname = nix-darwin.lib.darwinSystem {
       modules = [
         ({ pkgs, ... }: {
           nixpkgs.overlays = [ mimi.overlays.default ];
           environment.systemPackages = [ pkgs.mimi ];
         })
       ];
     };
  };
}
```

The flake also has the packages `mimi.packages.aarch64-darwin.default` and `.source`. On an Intel Mac use the overlay, which takes the Intel release zip.

### Tiling on Nix

Both packages ship the example layouts at
`${pkgs.mimi}/share/mimi/examples/tiling`. The path is the same in
`pkgs.mimi-source`.
They need a `python3` that the daemon can find. With either module, adding
`pkgs.python3` to your packages is enough. You can run the layouts in two ways.

**From the store.** You copy nothing, and a new mimi brings new examples.
Name the interpreter and the layout by store path so that neither depends on
`PATH`:

```nix
{ pkgs, ... }:
{
  services.mimi = {
    enable = true;
    config = ''
      [tiling]
      enabled = true
      layout = "${pkgs.python3}/bin/python3 ${pkgs.mimi}/share/mimi/examples/tiling/bsp.py"
    '';
  };
}
```

**From your own copy.** Copy `examples/tiling` into your dotfiles, edit it, and let
Home Manager put the directory in place. The layouts import `rules.py` from
their own directory, so ship the whole directory:

```nix
{ config, pkgs, ... }:
{
  home.packages = [ pkgs.python3 ];

  xdg.configFile."mimi/tiling" = {
    source = ./tiling;      # your copy of examples/tiling
    recursive = true;
  };

  services.mimi = {
    enable = true;
    config = ''
      [tiling]
      enabled = true
      layout = "${config.xdg.configHome}/mimi/tiling/bsp.py"
    '';
  };
}
```

With nix-darwin, put the layouts wherever you keep per-user files and name them
in the config the same way. With either module, `mimi tiling preview` prints
what the layout would do before the daemon applies anything. Hotkeys call the
same `mimi tiling cmd ...` commands as on any other install. See the
[Tiling Guide](TILING.md).

### Signing a source build

`pkgs.mimi-source` has only the linker's signature. To give it the entitlements of the release, sign it after each switch, outside the build sandbox. `pkgs.mimi` needs none of this.

**nix-darwin:**

```nix
{
  system.activationScripts.postActivation.text = ''
    app="/Applications/Nix Apps/Mimi.app"
    if [ -e "$app" ]; then
      /usr/bin/codesign --force --sign - --options runtime --timestamp=none \
        --entitlements "$app/Contents/Resources/Mimi.entitlements" "$app"
    fi
  '';
}
```

**Home Manager:**

```nix
{ config, lib, ... }:
{
  home.activation.signMimi = lib.hm.dag.entryAfter [ "copyApps" ] ''
    app="${config.home.homeDirectory}/Applications/Home Manager Apps/Mimi.app"
    if [ -e "$app" ]; then
      /usr/bin/codesign --force --sign - --options runtime --timestamp=none \
        --entitlements "$app/Contents/Resources/Mimi.entitlements" "$app"
    fi
  '';
}
```

---

## oku

[oku](https://github.com/y3owk1n/oku) installs Mimi from the repo's
`oku.pkg.toml`. It takes the release zip for your Mac, checks it against the
release's `.sha256` file, and adds man pages and shell completions. It installs
stable releases only.

```bash
oku add -g github:y3owk1n/mimi --service   # with the login service
oku add -g github:y3owk1n/mimi             # without it
```

`-g` adds it to your global list. Inside a project directory oku installs
only the program and skips `Mimi.app` and the service. To add it by hand, put
it in your global `oku.toml`:

```toml
[packages]
mimi = { ref = "github:y3owk1n/mimi", service = true }
```

- **App bundle.** oku copies `Mimi.app` to `~/Applications`, and `mimi` on your
  `PATH` runs that copy. The CLI and the daemon therefore share its
  Accessibility permission. macOS may ask for it again after an update.
- **Login service.** `--service` registers `mimi start` with launchd under the
  label `dev.oku.mimi`, and `oku service` controls it. Its output goes to
  `~/.local/share/oku/logs/mimi.log`. It replaces
  `mimi services install`, so use one of the two, not both.
- **From source.** `oku add -g github:y3owk1n/mimi --from-source` builds the
  release tag with a Go that oku installs. It writes `from_source = true` to
  your list, so every update builds too. The build needs the Xcode Command
  Line Tools.
- **Latest `main`.** `oku add -g github:y3owk1n/mimi#mimi-main` builds the
  newest commit of `main` instead of a release, and needs the same tools. Its
  version is the date and commit, such as `2026.10.09-a73243f`.
  `oku update mimi` takes the newest commit. It installs the same `mimi`, so
  remove the release package first. Add `--service` to keep Mimi starting at
  login.

---

## Release zip

Download the zip for your Mac from [GitHub Releases](https://github.com/y3owk1n/mimi/releases/latest), `mimi-darwin-arm64.zip` for Apple Silicon or `mimi-darwin-amd64.zip` for Intel. To check that this repository's release workflow built it:

```bash
gh attestation verify mimi-darwin-arm64.zip --repo y3owk1n/mimi
```

Move `Mimi.app` to `/Applications`, and link the command:

```bash
xattr -cr /Applications/Mimi.app    # the app is not notarized, so macOS blocks it otherwise
sudo ln -s /Applications/Mimi.app/Contents/MacOS/mimi /usr/local/bin/mimi
```

---

## From source

You need Go 1.27 or later, the Xcode Command Line Tools and [just](https://github.com/casey/just).

```bash
git clone https://github.com/y3owk1n/mimi.git && cd mimi
just bundle                            # builds build/Mimi.app
mv build/Mimi.app /Applications/
sudo ln -s /Applications/Mimi.app/Contents/MacOS/mimi /usr/local/bin/mimi
```

`just release` builds only the command, `bin/mimi`. The [Development guide](DEVELOPMENT.md) has the other recipes.

---

## First run

### 1. Allow Accessibility

mimi needs Accessibility to read, move, and focus windows. macOS grants it to one program at a time, so what you allow depends on how you run mimi:

| You run | Allow |
| --- | --- |
| The daemon, for tiling, hooks, borders, or the menu bar | Mimi. It asks when it starts |
| `mimi action` with no daemon | The app you run it from, such as your terminal or hotkey tool |

With the daemon running, it carries out the actions, so Mimi's own permission covers them.

The list is in **System Settings > Privacy & Security**. Its name depends on the macOS version:

| macOS | List | What to do |
| --- | --- | --- |
| 14 to 26 | Accessibility | Turn on Mimi |
| 27.0 to 27.2 | Device Control and Data Access | Turn on Mimi |
| 27.3 and later | System & App Protection Override | Click **+**, pick Mimi under **Recently Requested**, then click **Override System Protections**. **Choose Apps**, the default button, limits Mimi to the apps you pick, and Mimi treats that as not allowed |

On macOS 27.3 and later, the alert says what to click:

<img src="images/alert.webp" alt="The alert from Mimi, titled Accessibility Permission Needed, with the buttons Open System Settings and Quit." width="360">

### 2. Write a config

```bash
mimi config init    # writes ~/.config/mimi/config.toml
```

It never replaces a config that is already there. With a Nix module, change the config in your Nix files instead. [Configuration](CONFIGURATION.md) has every setting.

### 3. Start the daemon

```bash
mimi services install    # now and at every login
mimi start               # or only now, in this terminal
```

If you have not allowed Accessibility yet, mimi shows an alert with a button that opens the right place. mimi starts by itself a few seconds after you allow it. Until then, `mimi status` says that it is waiting.

Skip `mimi services install` if a Nix module or `oku add --service` set up the login service. While that service runs mimi, the command refuses and names it.

### 4. Check it

```bash
mimi status     # what runs, and what is on
mimi doctor     # every check, with a fix under each that fails
```

[Troubleshooting](TROUBLESHOOTING.md) starts from what you see. To tile your windows next, see [Tiling](TILING.md).

---

## Agent skills

Six skills help coding agents such as Claude Code, Codex, and Cursor with mimi. They read the help and the docs of the version you installed, so they need no checkout.

| Skill | What it does |
| --- | --- |
| `mimi-ask` | Answers what mimi can do and which command does it |
| `mimi-setup-config` | Writes and applies your config |
| `mimi-setup-layout` | Gets tiling working, with a shipped layout or your own |
| `mimi-arrange` | Puts your open windows where you say, once or as a script |
| `mimi-troubleshoot` | Finds why something does not work, and whether a newer version fixes it |
| `mimi-file-issue` | Drafts a bug report or a feature request, and files it when you agree |

```bash
npx skills add y3owk1n/mimi \
  --skill mimi-ask --skill mimi-setup-config --skill mimi-setup-layout \
  --skill mimi-arrange --skill mimi-troubleshoot --skill mimi-file-issue
```

Add `-g` to install them for every project.

An agent sends what it reads to the company that runs its model. `mimi query` and `mimi hooks tail` print window titles, so `mimi-arrange` leaves them out unless it needs them to tell two windows apart.

---

## Shell completions

Homebrew, Nix, and oku install completions. For the other methods, write the script where your shell looks for it:

```bash
mimi completion bash > /usr/local/etc/bash_completion.d/mimi
mimi completion zsh  > "${fpath[1]}/_mimi"
mimi completion fish > ~/.config/fish/completions/mimi.fish
```

---

## Updating

| Method | Command |
| --- | --- |
| Homebrew | `brew upgrade --cask y3owk1n/tap/mimi` |
| Homebrew nightly | `brew upgrade --cask --greedy y3owk1n/tap/mimi-nightly` |
| Nix | `nix flake update mimi`, then rebuild |
| oku | `oku update mimi` |

Then restart the daemon, so it runs the new build. `mimi status` says when it still runs the old one:

```bash
mimi services restart
```

If that says no service is loaded, run `mimi services install`. If another installer's service runs mimi, it names that service and the command that restarts it.

macOS may ask for Accessibility again after an update, because the program changed.

---

## Uninstalling

Remove the login service first, if `mimi services install` set it up:

```bash
mimi services uninstall
```

| Method | Command |
| --- | --- |
| Homebrew | `brew uninstall --cask y3owk1n/tap/mimi` |
| Homebrew nightly | `brew uninstall --cask y3owk1n/tap/mimi-nightly` |
| Nix | Remove the module, then rebuild |
| oku | `oku remove -g mimi` |
| Zip or source | `rm -rf /Applications/Mimi.app && sudo rm /usr/local/bin/mimi` |

To remove your config, your layouts, and mimi's own files too:

```bash
rm -rf ~/.config/mimi ~/.local/share/mimi
rm -f /tmp/mimi.log /tmp/mimi.err.log
```

If you set `settings.log_file` or `settings.event_log_file`, remove those files too.
