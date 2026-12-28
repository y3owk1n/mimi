# Troubleshooting

Run `mimi doctor` first. It checks the config, the permissions, the daemon, the service, and your layouts, and prints a fix under each check that fails.

If nothing here helps, [report a bug](https://github.com/y3owk1n/mimi/issues/new/choose) and paste what `mimi doctor --report` prints. The [agent skills](INSTALLATION.md#agent-skills) can find the cause or write the report for you.

**Install and start**

- [The command is not found](#the-command-is-not-found)
- [macOS does not open Mimi](#macos-does-not-open-mimi)
- [The daemon does not start](#the-daemon-does-not-start)
- [The Accessibility alert keeps coming back](#the-accessibility-alert-keeps-coming-back)
- [The login service does not run](#the-login-service-does-not-run)

**Spaces and actions**

- [A space does not switch](#a-space-does-not-switch)
- [Moving a window on macOS 27.3 and later](#moving-a-window-on-macos-273-and-later)
- [An action ignores the daemon](#an-action-ignores-the-daemon)

**Hooks**

- [A hook does not run](#a-hook-does-not-run)
- [A hook works in the terminal and not under the service](#a-hook-works-in-the-terminal-and-not-under-the-service)

**Tiling**

- [When nothing happens](TILING.md#when-nothing-happens), in the tiling guide

**Logs**

- [Where the service writes its output](#where-the-service-writes-its-output)

---

## The command is not found

Your shell does not have the directory of `mimi` on its `PATH`.

Add the directory you put the binary in to `~/.zshrc`, then open a new terminal:

```bash
export PATH="/usr/local/bin:$PATH"
```

If the shell says `permission denied` instead, make the binary executable with `chmod +x /usr/local/bin/mimi`.

---

## macOS does not open Mimi

The release app is not notarized, so macOS blocks it after a download. Clear the mark that macOS put on it, then open it again:

```bash
xattr -cr /Applications/Mimi.app
```

---

## The daemon does not start

Run it in the terminal, where it prints the reason:

```bash
mimi config validate
mimi start
```

`mimi is already running (pid N)` means that another daemon runs. Stop it with `mimi stop`. If launchd runs it, use `mimi services stop`, because launchd starts it again after a plain `mimi stop`.

`mimi status` may say `not running (stale PID file)` after a crash. The next `mimi start` overwrites the file, so you do not have to do anything.

---

## The Accessibility alert keeps coming back

macOS grants Accessibility to one exact program. After an update or a rebuild, the entry in the list can belong to the old one.

1. Open System Settings > Privacy & Security > Accessibility. On macOS 27.3 and later, the list is named System & App Protection Override, and you click **Override System Protections** there.
2. Remove Mimi from the list.
3. Add the program you run, which is `Mimi.app`, or `bin/mimi` for a source build.

mimi counts a **Choose Apps** grant as not granted.

The button in mimi's alert removes the old entry of `Mimi.app` for you. It cannot remove the entry of `bin/mimi`, so remove that one yourself after a rebuild.

---

## The login service does not run

```bash
mimi services status
```

### Reading `mimi services status`

When the daemon ends, launchd waits ten seconds and starts it again. A service can therefore be loaded while the daemon crashes each time.

| Line | Meaning |
| --- | --- |
| `Service loaded and running (pid 1478)` | It works |
| `Service loaded but not running (last exit status 1)` | The daemon ended, and launchd will start it again. If the line stays the same, the daemon crashes at startup, and its [stderr file](#where-the-service-writes-its-output) says why |
| `Service loaded` | launchd gave no process ID and no exit status. The daemon has not run yet, or a signal ended it |
| ``Service stopped (run `mimi services start` to start it)`` | You stopped it with `mimi services stop`. It stays stopped across logins |
| `Service not loaded` | There is no service. If another installer's service runs mimi, the last line names it |
| `Service state unknown: launchctl could not be run` | `launchctl` is not on your `PATH`, or could not start. The service may still run |

To see everything launchd knows about the service, run `launchctl print gui/$(id -u)/com.y3owk1n.mimi`.

---

## A space does not switch

`mimi action space` and `move_window_to_space` fail with an error when the space does not come to the front within a second. Check these in order:

1. On macOS 27 and later, turn on **Swipe between full-screen applications** in System Settings > Trackpad > More Gestures. macOS drops the switch while it is off.
2. Close Mission Control and App Expose. mimi does not switch while either is open.
3. Check the number with `mimi query spaces`. Spaces count from 1, across every display.
4. Check that the program you run has Accessibility, with `mimi doctor`.

If switching stops after mimi quit in the middle of a window move, the Dock still holds that window. Start the daemon, or move a window again, to release it.

### Forcing the encoding

mimi switches spaces by sending the Dock a trackpad swipe, and macOS 27 changed the format of that swipe. mimi picks the format from the macOS version. If switching fails right after a macOS update, try the other one. `1` is the format of macOS 27, and `0` the one before it:

```bash
mimi services stop                                              # or mimi stop
MIMI_FORCE_DOCK_SWIPE_AUGMENTATION=0 mimi -v action space next
```

Stop the daemon first, because it makes the switch itself when it runs and does not see your variable. `-v` prints why mimi could not build the swipe.

If the other format works, [open an issue](https://github.com/y3owk1n/mimi/issues) with your macOS version.

---

## Moving a window on macOS 27.3 and later

macOS 27.3 stopped letting one app move the window of another to a space. mimi now does it in one of two ways:

| The window | What you see |
| --- | --- |
| Is the only one of its app, minimized ones included | It moves at once, and your space stays in front |
| Is one of several | The display slides to the other space with the window. Without `--follow`, it slides back |

To move without the slide, add `--whole-app`. It moves every window of the app.

The second way has two limits:

- The window has to be on the space in front.
- The other space has to be on the same display. For a space on another display, run `mimi action move_window_to_display` first.

mimi uses the macOS shortcut Switch to Desktop N for it, and turns the shortcut on for that moment when it is off. Past desktop 16 it uses Move left a space and Move right a space, which act on the display the pointer is on.

---

## An action ignores the daemon

`mimi action` runs in its own process when it does not reach the daemon. Most actions do the same thing either way, so you may only notice that `recent` or `restore` fails, or that an action is slower.

```bash
mimi status
```

- **`ipc: socket not available`** means that no daemon listens where the CLI looks. If a daemon runs, it has another `socket_file`. Give both the same `--config`, or restart the daemon after you change [`socket_file`](CONFIGURATION.md#socket_file).
- **An alert is open.** The daemon has no socket until you allow Accessibility.
- **A line about another build** means that you updated mimi and the old daemon still runs. Restart it with `mimi services restart`, or with `mimi stop && mimi start`.

---

## A hook does not run

1. Run `mimi config validate`. A misspelled hook is in its output.
2. Run `mimi status`. Window hooks need the daemon's Accessibility. Space hooks do not.
3. Run `mimi hooks tail` and do the thing. If no line appears, macOS sent no event, and the hook is not the problem.
4. Run `mimi hooks fire` with the values from that line. It says which filter did not match, and prints what the command printed:

   ```bash
   mimi hooks fire on_app_activate --app Safari
   ```

5. If it works there and not in the daemon, set `log_level = "debug"` and restart the daemon. The log has a line for every hook of each event.

---

## A hook works in the terminal and not under the service

The service does not have the `PATH` of your shell. A command in `~/.local/bin`, a Nix profile, or a version manager is then not found. `mimi doctor` lists those commands.

Set the whole `PATH` you need, and install the service again:

```toml
[settings]
service_path = "/Users/me/.local/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"
```

```bash
mimi services install
```

You can also write the absolute path of the command in the hook. See [service_path](CONFIGURATION.md#service_path).

---

## Where the service writes its output

mimi writes its log to `settings.log_file`. launchd also keeps what the daemon prints, in two files beside it. A crash at startup is only there.

| `settings.log_file` | stdout | stderr |
| --- | --- | --- |
| `~/.local/share/mimi/mimi.log` | `~/.local/share/mimi/mimi.out.log` | `~/.local/share/mimi/mimi.err.log` |
| `/var/log/mimi/daemon.jsonl` | `/var/log/mimi/daemon.out.log` | `/var/log/mimi/daemon.err.log` |
| Not set, or not an absolute path | `/tmp/mimi.log` | `/tmp/mimi.err.log` |

`mimi services status` prints both paths. The Nix modules always use the two files in `/tmp`.

- **The files have the output of one run.** The daemon empties both when launchd starts it. To keep the output of a crash, copy the file before you restart the service.
- **`mimi services install` sets the paths.** After you change `log_file`, run `mimi services install`. A restart keeps the old paths.
