---
name: mimi-troubleshoot
description: "Find why mimi does not work, fix it, or hand a real bug to mimi-file-issue. Use when a mimi action, hook, layout, border, or the daemon fails, does nothing, or stopped working after an update."
---

# Troubleshooting mimi

Most failures are a missing permission, an old daemon, or a config that did
not load. `mimi doctor` names those, so run it first. Look further only when it
does not explain the symptom.

Before you edit the config, restart the daemon, or repeat a command that moves
or closes a window, tell the user and get a yes. Only the user can change
System Settings, so give them the path and wait.

## 1. Get the symptom

You need the exact command or event, what happened, and what changed last: a
mimi update, a macOS update, or a config edit. Ask for what the user left out.

## 2. Run doctor

```bash
mimi doctor --json
```

It exits 1 when a check fails and still prints every check. Take the `fail`
entries first, in order, since a later check can fail because of an earlier
one. Then check whether a `warn` explains the symptom. Hooks, borders, and tiling
do nothing while the daemon is not running, and doctor gives only a warning for
that. Both kinds have a `fix`. After each fix, run doctor again, then try what
failed.

`accessibility` is the CLI's grant and `daemon accessibility` is the daemon's.
macOS grants them separately, and an update of mimi can remove the daemon's.

## 3. Narrow it down

When no check explains the symptom, fetch the guide of the installed
version and follow the section for the symptom:

```bash
tag=$(mimi --version | sed -nE '1s/^Mimi version (v[0-9.]+)$/\1/p')
curl -fsSL "https://raw.githubusercontent.com/y3owk1n/mimi/${tag:-main}/docs/TROUBLESHOOTING.md"
```

For tiling, fetch `docs/TILING.md` the same way and read When nothing happens.

| What fails | Run | Read it as |
| --- | --- | --- |
| An action | The same command with `-v`, as in `mimi -v action space next` | `-v` runs it in the CLI, not the daemon, and prints debug logs. If it works only with `-v`, the fault is in the daemon. `recent`, `restore`, and layout commands need the daemon, so they fail with `-v` anyway |
| A hook | `mimi config validate`, then `mimi hooks tail` in the background while the user does the thing, then `mimi hooks fire <kind>` with the values it printed | Validate names a misspelled hook. No line from `tail`, which needs the daemon, means macOS sent no event. `fire` runs the real command, and says which filter skipped it |
| A hook, only under the login service | `env PATH=<service_path> "$(command -v mimi)" hooks fire <kind>` | Plain `fire` has the `PATH` of your terminal, so it works where the service fails. The `hook commands` check of doctor names the commands to fix |
| Tiling | `mimi tiling preview`, then `mimi status` | Preview moves nothing and prints the error of the layout. Run it with as many windows open as when it failed, since doctor tries a layout with only a few made-up ones. With a daemon running, status has a `layout` line while the layout is broken |
| One window is not tiled | `mimi tiling windows`, if the install has it | `floating` is the layout's choice, `keptOut` is a rule in the config, or a window that stays on top. Without the command, compare `mimi query windows` with the preview |
| A config edit | `mimi status`, then `mimi config dump` | `last reload` says whether it applied and what needs a restart. The dump is the file as mimi reads it |
| The daemon does not start | `mimi services status` | It prints the paths of the output files. A crash at startup is only in the stderr one |

`mimi-setup-config` has how to edit the config and apply each kind of key. After
an edit of a layout file, run `mimi config reload`, then `mimi tiling relayout`.

If that is not enough, the daemon's log has the reason for each event at
`log_level = "debug"` under `[settings]`, after a restart. Put the level back
when you are done.

## 4. Check whether it is already fixed

Do this before you call it a bug, and before step 3 when mimi clearly does the
wrong thing on a clean doctor. Search by the command and the error text, or by
what the user sees:

```bash
gh release list -R y3owk1n/mimi -L 3
gh search issues --repo y3owk1n/mimi "<words>"
gh search prs --repo y3owk1n/mimi "<words>"
gh pr list -R y3owk1n/mimi --search "release in:title" --json number,title,body
```

Many fixes have a pull request and no issue. The body of the open
`chore(main): release` pull request lists every fix that is on `main` and not
released yet, so read it for the symptom.

Without `gh`, or when it is not logged in, the same facts are under
`https://api.github.com`, at `/repos/y3owk1n/mimi/releases/latest`,
`/search/issues?q=repo:y3owk1n/mimi+<words>` for issues and pull requests, and
`/repos/y3owk1n/mimi/pulls?state=open`. GitHub limits these
requests, so start with the most specific words.

- **Fixed in a newer release.** Have the user update, then run
  `mimi services restart`, or `mimi stop` and `mimi start` without the service.
- **Fixed but not released.** Give the link and a workaround for their version
  first. Then offer the nightly build, which follows `main` and can break. The
  Homebrew section of `docs/INSTALLATION.md` has the cask. Homebrew refuses to
  install both, so the user uninstalls the stable one first.
- **Open issue.** Offer to add the user's details there.

## 5. Report it

When nothing above fixes it, use `mimi-file-issue`. Put the symptom, the steps,
and what you ruled out in the draft.

## Completion

Done when one of these is true. A clean doctor alone does not count.

- What failed in step 1 works on a new try. When only the user can try it, they
  have the exact command and what they should see.
- The user has the link of the fix, and knows how to get it or work around it.
- The user has a draft issue, or the link of an open one.
