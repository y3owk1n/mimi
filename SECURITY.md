# Security policy

## Supported versions

Only the latest release receives security fixes.

| Version        | Supported |
| -------------- | --------- |
| Latest release | Yes       |
| Older releases | No        |

---

## Reporting a vulnerability

Do not open a public GitHub issue for a security vulnerability.

Report it privately through [GitHub Security Advisories](https://github.com/y3owk1n/mimi/security/advisories/new) or contact [@y3owk1n](https://github.com/y3owk1n).

---

## Security model

### Permissions

mimi needs macOS Accessibility for:

- Every `mimi action` command
- `mimi query window`, `windows`, and `minimized`
- Window hooks (`on_window_*`)
- Tiling, window rules, borders, the drop zone, tab bars, and focus follows mouse

Space hooks (`on_space_changed`), system hooks (`on_system_*`) and app hooks (`on_app_*`) do not need it.

With Accessibility, mimi reads the titles, frames, and state of windows, moves and focuses them, and posts input events to switch spaces.

### What mimi writes down

- mimi itself writes no window titles and no hook commands to the log.
- The log can have what your own programs print, and that can include window titles. When a layout fails, the log has the end of its stderr. At `log_level = "debug"`, it also has what your hooks print. Check the log before you share it.
- `settings.event_log_file` is off until you set it. It has every event, window titles too.
- Hooks and layouts get window titles and application names, because they need them.

### No network access

mimi makes no outbound network connections and sends no telemetry.

### CGO and Objective-C

The native code is in `internal/native/`, `internal/systray/`, and `internal/permissions/`. Space switching, window-to-space moves, `focus_app`, `focus_display`, `move_window_to_display`, and borders use undocumented SkyLight private APIs. Report memory-safety issues in this code as vulnerabilities.

### Hooks and layouts

Hooks and layouts are commands from your config, and they run with your user's privileges. Anyone who can write to your config or your layouts can run commands as you.

mimi passes window titles and other values in the environment and on stdin, never in the command text, so a window title cannot run as code.

### Private APIs

`mimi action space`, `move_window_to_space`, `focus_app`, `focus_display`, `move_window_to_display`, `focus_window --number` for a window on another space, and the daemon's borders use reverse-engineered private macOS APIs. They may break on OS updates, and Apple has not reviewed them for security.
