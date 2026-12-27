package events

import "time"

// EventKind classifies an event.
type EventKind string

// Hookable event kinds — exposed to users via config and hooks.
const (
	// AppActivate fires when an app becomes the frontmost.
	AppActivate EventKind = "app_activate"
	// AppDeactivate fires when an app loses focus.
	AppDeactivate EventKind = "app_deactivate"
	// AppLaunch fires when a new app process starts.
	AppLaunch EventKind = "app_launch"
	// AppQuit fires when an app process terminates.
	AppQuit EventKind = "app_quit"
	// AppHide fires when an app is hidden (⌘H).
	AppHide EventKind = "app_hide"
	// AppUnhide fires when a hidden app is shown again.
	AppUnhide EventKind = "app_unhide"

	// WindowFocus fires when the focused window changes.
	WindowFocus EventKind = "window_focus"
	// WindowTitleChange fires when the active window title changes.
	WindowTitleChange EventKind = "window_title_change"
	// WindowCreated fires when a new window opens.
	WindowCreated EventKind = "window_created"
	// WindowClosed fires when a window closes.
	WindowClosed EventKind = "window_closed"
	// WindowResizing fires when a window is being resized (raw, internal).
	WindowResizing EventKind = "_window_resizing"
	// WindowResize fires when a window resize is completed (debounced).
	WindowResize EventKind = "window_resize"
	// WindowMoving fires while a window is being moved (raw, internal).
	WindowMoving EventKind = "_window_moving"
	// WindowMove fires when a window move is completed (debounced).
	WindowMove EventKind = "window_move"
	// WindowMinimize fires when a window is minimized to the Dock.
	WindowMinimize EventKind = "window_minimize"
	// WindowUnminimize fires when a minimized window is restored.
	WindowUnminimize EventKind = "window_unminimize"
	// Startup is the one event the native bridge sends as the observers come
	// up (raw, internal). The router attaches to the applications already
	// running when it arrives.
	Startup EventKind = "_startup_"
	// AXAttached fires when the daemon's Accessibility observer reaches an
	// application it could not observe when the application launched (raw,
	// internal). Window events from that application flow from this point;
	// anything the application did before it is unseen.
	AXAttached EventKind = "_ax_attached"

	// WorkspaceChanged fires when the active macOS Space/Desktop changes.
	WorkspaceChanged EventKind = "workspace_changed"

	// SystemSleep fires as the Mac is about to sleep.
	SystemSleep EventKind = "system_sleep"
	// SystemWake fires once the Mac has woken.
	SystemWake EventKind = "system_wake"
	// DisplayChanged fires when a display is connected, disconnected, or
	// changes resolution or arrangement.
	DisplayChanged EventKind = "display_changed"
	// AppearanceChanged fires when the system switches between light and
	// dark mode.
	AppearanceChanged EventKind = "appearance_changed"
	// ScreenLocked fires when the lock screen comes up.
	ScreenLocked EventKind = "screen_locked"
	// ScreenUnlocked fires when the user unlocks the screen.
	ScreenUnlocked EventKind = "screen_unlocked"
	// TilingChanged fires when tiling is paused, resumed, turned on or off.
	TilingChanged EventKind = "tiling_changed"
)

// AllKinds lists every hookable event kind.
var AllKinds = []EventKind{
	AppActivate,
	AppDeactivate,
	AppLaunch,
	AppQuit,
	AppHide,
	AppUnhide,
	WindowFocus,
	WindowTitleChange,
	WindowCreated,
	WindowClosed,
	WindowResize,
	WindowMove,
	WindowMinimize,
	WindowUnminimize,
	WorkspaceChanged,
	SystemSleep,
	SystemWake,
	DisplayChanged,
	AppearanceChanged,
	ScreenLocked,
	ScreenUnlocked,
	TilingChanged,
}

// Event carries information about a system event through the bus.
type Event struct {
	ID          string    `json:"id"`
	Kind        EventKind `json:"kind"`
	AppName     string    `json:"appName,omitempty"`
	BundleID    string    `json:"bundleId,omitempty"`
	PID         int       `json:"pid,omitempty"`
	WindowTitle string    `json:"windowTitle,omitempty"`
	// WindowID identifies the window an AX event came from, stable across
	// that window's lifetime. It is the accessibility element's pointer
	// identity — meaningful only within this process run, so it is not
	// serialized — and is used to key the resize debounce per window rather
	// than per title. Zero for events that do not originate from a specific
	// window (app lifecycle, workspace).
	WindowID uint64 `json:"-"`
	// WindowNumber is the window server's number for the window a window
	// event came from, the number mimi query windows reports and
	// focus_window --number takes. Zero when the event has no window or
	// macOS did not report the number.
	WindowNumber uint32            `json:"windowNumber,omitempty"`
	At           time.Time         `json:"at"`
	Extra        map[string]string `json:"extra,omitempty"`
}
