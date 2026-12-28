---
name: mimi-setup-config
description: "Set up or change a mimi config.toml: hooks, borders, the menu bar item, focus follows mouse, or running at login, then apply it and prove it works. Use when a mimi user asks to configure mimi, write a hook, or turn a feature on or off. For tiling, use mimi-setup-layout."
---

# Setting up a mimi config

mimi reads one TOML file, and every key has a default. Most of the work is
applying a change the way its key needs.

The reference is `man mimi-config` and `docs/CONFIGURATION.md`. The file that
`mimi config init` writes has a comment on every key. Without a checkout, fetch
the doc of the installed version:

```bash
tag=$(mimi --version | sed -nE '1s/^Mimi version (v[0-9.]+)$/\1/p')
curl -fsSL "https://raw.githubusercontent.com/y3owk1n/mimi/${tag:-main}/docs/CONFIGURATION.md"
```

## Steps

1. **Check the install.** `mimi doctor` covers the config, the daemon, and both
   Accessibility grants. Window hooks, borders, tiling, and focus follows mouse
   need the daemon's grant. The user gives it in System Settings > Privacy &
   Security > Accessibility, or System & App Protection Override on macOS 27.3.

2. **Find or create the file.** The first that exists wins: `--config`,
   `$XDG_CONFIG_HOME/mimi/config.toml`, `~/.config/mimi/config.toml`, then
   `mimi.toml` in the current directory. With none, run `mimi config init`. It
   refuses when a file is there, and `--force` would replace the user's config
   with the default, so edit the file they have.

3. **Edit only the sections the request needs.** They are `[settings]`,
   `[systray]`, `[appearance]`, `[tiling]`, `[border]`, `[mouse]`, and
   `[hooks]`. The default file has most of them already, and TOML refuses the
   same section twice, so change the lines there.

4. **Validate.** `mimi config validate` must pass. Then find the key in
   `mimi config dump`, which prints the file as mimi reads it, in JSON
   with camelCase keys.

5. **Apply it.** The Reloading section of the reference lists the keys of each
   kind:

   - Most keys apply when the file is saved, or on `mimi config reload`.
   - Logging, the worker count, the pid and socket paths, and `[systray]` need
     `mimi services restart`, or `mimi stop` and `mimi start` without the
     service.
   - `settings.service_path` needs `mimi services install` again.

   `mimi status` then says whether the reload applied and what still waits for
   a restart.

6. **Prove it.** Run a hook with `mimi hooks fire <kind>`, then do the real
   thing and check the effect. For a border, focus another window.

## What the reference does not make obvious

- **Colours are alpha first**, `#rrggbb` or `#aarrggbb`.
- **A reload with an error changes nothing.** The daemon keeps the old config,
  so validate after every edit.
- **Hooks under the login service do not get the shell's `PATH`.**
  `mimi doctor` lists the commands it cannot find. Fix it with an absolute path
  in the hook, or with `settings.service_path`, which replaces the whole `PATH`
  and takes absolute directories only.
- **A working `mimi action` does not prove that the daemon runs**, since the
  CLI does without it. `mimi status` does.

## Running at login

`mimi services install` writes the launchd service and starts it, and
`mimi services status` confirms it. On Nix or oku, mimi may run under a service
of theirs. `mimi doctor` names it, and the change goes in that config.

## Completion

Done when `mimi config validate` passes, the running daemon has the change, and
you have seen the effect the user asked for. `mimi status` shows the last reload
as applied, with nothing left to restart. After a fresh start it shows no reload,
since the daemon read the new file as it started.
