# mimi

mimi drives macOS windows and Mission Control spaces, either as a one-shot CLI
invocation or as a long-running daemon that fires shell hooks on desktop
events. This file is the project's glossary — the words we use for the domain,
and the words we have decided not to use.

## Language

**Action**:
One of the user-facing operations mimi can perform on the desktop:
`focus_window`, `space`, `move_window_to_space`, `resize_window`.
_Avoid_: command (that is one instance of an action), subcommand, verb

**Command**:
One fully-specified, validated instance of an action — the action's name
together with the arguments that action takes.
_Avoid_: request, invocation, job

**Request**:
The envelope one command travels in over the daemon's Unix socket. Reserved
for the wire; a command that never leaves the process is never a request.
_Avoid_: message, payload, packet

**Direct path**:
Running a command in the CLI's own process, with no daemon involved. What
`mimi action …` falls back to when no daemon is listening on `socket_file`.
_Avoid_: local execution, inline execution, fallback

**Daemon path**:
Running a command by sending it over the socket to the daemon, which performs
it on its own thread and returns the result.
_Avoid_: IPC path, remote execution, server path

**Space**:
One Mission Control space. It has two numbers and they are not
interchangeable. Its **index** is its 1-based place in Mission Control
ordering across every connected display. That is the number the user counts,
the number every command and query reports, and the number `mimi action space`
takes. Its **identifier** is the window server's own, assigned when the space
is created and kept until it is destroyed. Adding or removing a space changes
the index of every space after it. Nothing changes an identifier. So mimi
reports the index and stores the identifier, and the one thing mimi stores
per space today is the tiling engine's layout state.
_Avoid_: desktop, workspace, virtual desktop. Never "space id" for the index,
or "space number" for either.

**Hook**:
A shell command the daemon runs when a desktop event of a given kind occurs.
_Avoid_: handler, callback, listener, and _trigger_ — which names a reload
route (see **Reload trigger**), never a hook.

**Reload**:
Applying a new config to a running daemon without restarting it. A reload is
all-or-nothing: an invalid config leaves the previous, working one entirely in
place.
_Avoid_: refresh, re-init, restart (a restart is the other thing entirely)

**Reload trigger**:
One of the routes that asks a running daemon to reload: the config file
watcher, `SIGHUP`, the systray's reload menu item, and `mimi config reload`.
Every trigger produces the same outcome for the same config — a trigger
chooses _when_ a reload happens, never _what_ it does.
_Avoid_: reload source, reload event, reload signal

**Restart-only setting**:
A config field the running daemon reads once at startup and never re-reads, so
changing it takes effect only after the daemon is restarted.
_Avoid_: static setting, boot setting, startup setting

**Reinstall-only setting**:
A config field the daemon never reads at all, because it describes how the
installed service is set up rather than how the daemon behaves. Changing it
takes effect only when the service is installed again — a restart does not
pick it up. Distinct from a **restart-only setting**: between them they account
for every field a reload does not apply.
_Avoid_: install setting, service setting, plist setting

**Event kind**:
The category of desktop change a hook subscribes to — window focused, space
changed, app launched, and so on. One table defines the set; every other list
of kinds is derived from that table rather than restated alongside it.
_Avoid_: event type, event name

**Query**:
A read of desktop state that mimi reports without changing anything: the
active space, the frontmost window. The daemon answers it when one is running,
and the CLI reads the desktop itself when none is. Both read the desktop afresh
and give the same answer.
_Avoid_: action (an action changes the desktop), get, info, status (that is the
daemon's health report)

**Stack**:
Windows a layout put in one frame, so that only one of them is seen at a time.
mimi changes no z-order to arrange this and cannot: macOS will not raise one
application's window above another's without also focusing it. So the member
seen is the one with keyboard focus, and the layout names a stack only so that
the tab bar can show which windows are in that place.
_Avoid_: group, tab, pile. And note the older informal use in `strip.py` and
`master-stack.py`, where "stacked" means the rows of a column or the column
beside the master: those are windows with frames of their own, which is the
opposite of this.

**Display**:
One connected screen, identified by its 1-based index counting left to right
and then top to bottom across every display. A display holds spaces; a space
belongs to exactly one display.
_Avoid_: monitor, screen (that is the geometry's word for a display's frames)
