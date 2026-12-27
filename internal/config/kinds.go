package config

import "github.com/y3owk1n/mimi/internal/events"

// HookGroup classifies a hook kind by the macOS observer machinery it needs,
// mirroring the sections users already see in docs/CONFIGURATION.md:
// "Application Lifecycle", "Window events (requires Accessibility)",
// "Space events", "System events" and "Tiling events".
//
// The group says which kinds belong together, not which observers the daemon
// switches on for them — that mapping is a policy decision (window hooks also
// need the app-lifecycle observer, because AX observers attach per process and
// rely on launch/terminate notifications to attach and detach) and lives in
// internal/daemon, where it can be read alongside its reason.
type HookGroup int

// The hook groups. Every HookKind belongs to exactly one.
const (
	// GroupApp covers the app lifecycle kinds, which need no extra permission.
	GroupApp HookGroup = iota
	// GroupWindow covers the window kinds, which require Accessibility.
	GroupWindow
	// GroupWorkspace covers the Space/Desktop kinds.
	GroupWorkspace
	// GroupSystem covers sleep, wake, display and appearance changes, and
	// the screen locking, which need no extra permission.
	GroupSystem
	// GroupMimi covers what mimi itself changes, which needs no observer.
	GroupMimi
)

// HookKind describes one hookable event kind as it appears in config: the
// events.EventKind it publishes as, the TOML key users write under [hooks],
// its group, and an accessor to its slice inside a HooksConfig.
type HookKind struct {
	// Kind is the event kind published on the bus and matched by the registry.
	Kind events.EventKind
	// TOMLKey is the key users write under [hooks] in their config file.
	TOMLKey string
	// OldKey is a key the kind went by before, which still works, or "".
	OldKey string
	// Group classifies the kind; see HookGroup.
	Group HookGroup
	// Entries returns a pointer to this kind's entries inside a HooksConfig,
	// so both decoding (write) and every enumeration (read) can fold over the
	// same table rather than restating the field names.
	Entries func(*HooksConfig) *[]HookEntry
}

// Keys is every key the kind takes under [hooks], the current one first.
func (k HookKind) Keys() []string {
	if k.OldKey == "" {
		return []string{k.TOMLKey}
	}

	return []string{k.TOMLKey, k.OldKey}
}

// HookKinds is the single source of truth for the hookable event kinds on the
// config side. Decoding, validation, the hook registry's kind map and the
// daemon's observer wiring are all folds over this slice, so adding a kind is
// one row plus one HooksConfig field rather than an edit in six places.
//
// The order matches HooksConfig's field order, which is also the order used by
// configs/default-config.toml and docs/CONFIGURATION.md. It is user-visible:
// hook errors are reported in this order.
//
// The cross-language boundary is a separate concern. eventkinds.h, kindFromInt
// and internal/native/eventkinds_test.go own the C enum's agreement with
// events.EventKind, including the kinds deliberately not routed to Go.
var HookKinds = []HookKind{
	{
		Kind:    events.AppActivate,
		TOMLKey: "on_app_activate",
		Group:   GroupApp,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.AppActivate },
	},
	{
		Kind:    events.AppDeactivate,
		TOMLKey: "on_app_deactivate",
		Group:   GroupApp,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.AppDeactivate },
	},
	{
		Kind:    events.AppLaunch,
		TOMLKey: "on_app_launch",
		Group:   GroupApp,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.AppLaunch },
	},
	{
		Kind:    events.AppQuit,
		TOMLKey: "on_app_quit",
		Group:   GroupApp,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.AppQuit },
	},
	{
		Kind:    events.AppHide,
		TOMLKey: "on_app_hide",
		Group:   GroupApp,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.AppHide },
	},
	{
		Kind:    events.AppUnhide,
		TOMLKey: "on_app_unhide",
		Group:   GroupApp,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.AppUnhide },
	},
	{
		Kind:    events.WindowFocus,
		TOMLKey: "on_window_focus",
		Group:   GroupWindow,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.WindowFocus },
	},
	{
		Kind:    events.WindowTitleChange,
		TOMLKey: "on_window_title_change",
		Group:   GroupWindow,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.WindowTitleChange },
	},
	{
		Kind:    events.WindowCreated,
		TOMLKey: "on_window_created",
		Group:   GroupWindow,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.WindowCreated },
	},
	{
		Kind:    events.WindowClosed,
		TOMLKey: "on_window_closed",
		Group:   GroupWindow,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.WindowClosed },
	},
	{
		Kind:    events.WindowResize,
		TOMLKey: "on_window_resize",
		Group:   GroupWindow,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.WindowResize },
	},
	{
		Kind:    events.WindowMove,
		TOMLKey: "on_window_move",
		Group:   GroupWindow,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.WindowMove },
	},
	{
		Kind:    events.WindowMinimize,
		TOMLKey: "on_window_minimize",
		Group:   GroupWindow,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.WindowMinimize },
	},
	{
		Kind:    events.WindowUnminimize,
		TOMLKey: "on_window_unminimize",
		Group:   GroupWindow,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.WindowUnminimize },
	},
	{
		Kind:    events.WorkspaceChanged,
		TOMLKey: "on_space_changed",
		OldKey:  "on_workspace_changed",
		Group:   GroupWorkspace,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.WorkspaceChanged },
	},
	{
		Kind:    events.SystemSleep,
		TOMLKey: "on_system_sleep",
		Group:   GroupSystem,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.SystemSleep },
	},
	{
		Kind:    events.SystemWake,
		TOMLKey: "on_system_wake",
		Group:   GroupSystem,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.SystemWake },
	},
	{
		Kind:    events.DisplayChanged,
		TOMLKey: "on_display_changed",
		Group:   GroupSystem,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.DisplayChanged },
	},
	{
		Kind:    events.AppearanceChanged,
		TOMLKey: "on_appearance_changed",
		Group:   GroupSystem,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.AppearanceChanged },
	},
	{
		Kind:    events.ScreenLocked,
		TOMLKey: "on_screen_locked",
		Group:   GroupSystem,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.ScreenLocked },
	},
	{
		Kind:    events.ScreenUnlocked,
		TOMLKey: "on_screen_unlocked",
		Group:   GroupSystem,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.ScreenUnlocked },
	},
	{
		Kind:    events.TilingChanged,
		TOMLKey: "on_tiling_changed",
		Group:   GroupMimi,
		Entries: func(h *HooksConfig) *[]HookEntry { return &h.TilingChanged },
	},
}

// HookKindNames lists every recognized hook key, in the order HookKinds
// declares them, which is the order docs/CONFIGURATION.md and the default
// config use. It is what mimi shows a user who typed a key it does not know.
func HookKindNames() []string {
	names := make([]string, 0, len(HookKinds))
	for _, kind := range HookKinds {
		names = append(names, kind.TOMLKey)
	}

	return names
}

// Count is how many hooks are defined across every kind.
func (h *HooksConfig) Count() int {
	count := 0

	for _, kind := range HookKinds {
		count += len(*kind.Entries(h))
	}

	return count
}

// HasGroup reports whether at least one hook is defined in group.
func (h *HooksConfig) HasGroup(group HookGroup) bool {
	for _, kind := range HookKinds {
		if kind.Group == group && len(*kind.Entries(h)) > 0 {
			return true
		}
	}

	return false
}
