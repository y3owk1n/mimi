package config

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// Config holds the full mimi configuration.
//
// The reload tags classify each part of the file as reloadable, restart-only
// or reinstall-only; see reloadability.go for what they mean and who reads
// them. A section tagged per-field is classified one field at a time instead.
type Config struct {
	Settings SettingsConfig `json:"settings" reload:"per-field"  toml:"settings"`
	Hooks    HooksConfig    `json:"hooks"    reload:"reloadable" toml:"hooks"`
	Systray  SystrayConfig  `json:"systray"  reload:"per-field"  toml:"systray"`
	Tiling   TilingConfig   `json:"tiling"   reload:"reloadable" toml:"tiling"`
	Border   BorderConfig   `json:"border"   reload:"reloadable" toml:"border"`
	Mouse    MouseConfig    `json:"mouse"    reload:"reloadable" toml:"mouse"`

	Appearance AppearanceConfig `json:"appearance" reload:"reloadable" toml:"appearance"`

	// UnknownHookKeys lists the keys found under [hooks] that name no hook
	// kind, sorted. Loading records them rather than reporting them so each
	// caller can decide: the daemon warns and carries on with the hooks it did
	// understand, while `mimi config validate` names them and fails. It is not
	// part of the config file, so it carries no toml tag, and it is excluded
	// from JSON so `mimi config dump` keeps printing the config as written.
	UnknownHookKeys []string `json:"-" toml:"-"`

	// UnknownKeys lists the keys that set nothing, such as a misspelled
	// `enabeld` under [tiling] or `ap` in a hook entry, as dotted paths,
	// sorted. Like UnknownHookKeys, loading records them for each caller to
	// report.
	UnknownKeys []string `json:"-" toml:"-"`
}

// SettingsConfig holds the [settings] section of the config.
//
// Every field carries a reload tag: the logger, the pid file and the socket
// are opened once at startup, and the hook worker limit sizes a channel the
// executor never resizes, so changing any of them takes a restart. The three
// the reload path re-reads are tagged reloadable.
//
// ServicePath is read by nobody in the daemon at all. It is the PATH `mimi
// services install` bakes into the launchd plist, so the value in effect is
// the one on disk in the plist rather than the one in this struct, and only
// installing the service again changes it — see
// docs/adr/0003-a-setting-the-daemon-never-reads-is-reinstall-only.md. It is a
// PATH rather than a path, so expandPaths leaves it alone: it is a list, and
// launchd expands no "~" in it whatever mimi does.
type SettingsConfig struct {
	LogFile          string `json:"logFile"          reload:"restart-only"   toml:"log_file"`
	LogLevel         string `json:"logLevel"         reload:"restart-only"   toml:"log_level"`
	LogFormat        string `json:"logFormat"        reload:"restart-only"   toml:"log_format"`
	EventLogFile     string `json:"eventLogFile"     reload:"restart-only"   toml:"event_log_file"`
	HookTimeoutSecs  int    `json:"hookTimeoutSecs"  reload:"reloadable"     toml:"hook_timeout_secs"`
	HookShell        string `json:"hookShell"        reload:"reloadable"     toml:"hook_shell"`
	MaxHookWorkers   int    `json:"maxHookWorkers"   reload:"restart-only"   toml:"max_hook_workers"`
	PIDFile          string `json:"pidFile"          reload:"restart-only"   toml:"pid_file"`
	SocketFile       string `json:"socketFile"       reload:"restart-only"   toml:"socket_file"`
	ResizeDebounceMS int    `json:"resizeDebounceMs" reload:"reloadable"     toml:"resize_debounce_ms"`
	ServicePath      string `json:"servicePath"      reload:"reinstall-only" toml:"service_path"`
}

// SystrayConfig holds the [systray] section of the config.
//
// The systray is built before the daemon's reload path exists and is never
// rebuilt, so both fields are restart-only.
type SystrayConfig struct {
	Enabled         bool `json:"enabled"             reload:"restart-only" toml:"enabled"`
	ShowSpaceNumber bool `json:"showWorkspaceNumber" reload:"restart-only" toml:"show_space_number"`
}

// The values tiling.layout_mode takes.
const (
	LayoutModeOneshot  = "oneshot"
	LayoutModeResident = "resident"
)

// TilingConfig holds the [tiling] section of the config: whether the daemon
// runs a layout at all, and the program that is the layout.
//
// mimi ships no layout. Layout is a command line run through
// settings.hook_shell; it reads the tiling input as JSON on stdin and prints
// the frames to apply as JSON on stdout (see docs/CONFIGURATION.md and
// examples/tiling/). The whole section is reloadable: the engine re-reads it
// on every reload, and enabling it at runtime is how a layout is tried out.
type TilingConfig struct {
	Enabled bool   `json:"enabled" toml:"enabled"`
	Layout  string `json:"layout"  toml:"layout"`
	// LayoutMode is how the layout runs: LayoutModeOneshot, a process per
	// pass given the input on stdin and read to exit, or
	// LayoutModeResident, one process kept running that reads an input
	// line and prints an output line per pass.
	LayoutMode  string `json:"layoutMode"  toml:"layout_mode"`
	DebounceMS  int    `json:"debounceMs"  toml:"debounce_ms"`
	TimeoutSecs int    `json:"timeoutSecs" toml:"timeout_secs"`
	// CommandTimeoutSecs bounds each before and after command line a
	// layout returns. A before line holds the frames until it finishes,
	// so its bound is its own, and tighter than the layout's.
	CommandTimeoutSecs int  `json:"commandTimeoutSecs" toml:"command_timeout_secs"`
	RelayoutOnDrag     bool `json:"relayoutOnDrag"     toml:"relayout_on_drag"`
	// Gap is the space between tiled windows and at the display's edges, in
	// points. Left unset, the macOS tiled-window margin applies, the same
	// setting resize_window honors; set, it replaces that setting for
	// layouts, 0 included.
	Gap *int `json:"gap" toml:"gap"`
	// SingleMaxWidth is the widest a window tiled alone gets, in points. 0 is
	// no limit.
	SingleMaxWidth int `json:"singleMaxWidth" toml:"single_max_width"`
	// Animation is how the frames a layout returns move into place.
	Animation AnimationConfig `json:"animation" toml:"animation"`
	// Dropzone shows, while the user drags a window, where the layout would
	// put it.
	Dropzone DropzoneConfig `json:"dropzone" toml:"dropzone"`
	// Stackbar draws a tab bar over the windows a layout stacked, with a tab
	// for the ones hidden behind the top one too.
	Stackbar StackbarConfig `json:"stackbar" toml:"stackbar"`
	// Rules says which windows the layout never sees. Each names windows by
	// application, bundle identifier, title or size. The last matching rule
	// decides.
	Rules []TilingRule `json:"rules" toml:"rules"`
	// Layouts names a layout for one display, one space, or a space on a
	// display, in place of Layout there. The last matching entry decides,
	// and Layout covers whatever none matches.
	Layouts []LayoutTarget `json:"layouts" toml:"layouts"`
}

// LayoutTarget is one [[tiling.layouts]] entry: the display, the space, or
// both, as the actions count them, that Layout runs for. 0 leaves a side
// unset. An entry with both set matches only that space while it is on that
// display.
type LayoutTarget struct {
	Display int    `json:"display" toml:"display"`
	Space   int    `json:"space"   toml:"space"`
	Layout  string `json:"layout"  toml:"layout"`
}

// Matches reports whether the target names a display and a space.
func (t LayoutTarget) Matches(display, space int) bool {
	return (t.Display == 0 || t.Display == display) && (t.Space == 0 || t.Space == space)
}

// LayoutFor is the layout that runs for a display and a space: the last
// entry in Layouts that matches, else the default, else "".
func (c TilingConfig) LayoutFor(display, space int) string {
	layout := c.Layout

	for _, target := range c.Layouts {
		if target.Matches(display, space) {
			layout = target.Layout
		}
	}

	return layout
}

// StackbarConfig holds the [tiling.stackbar] section: whether mimi draws a tab
// bar over the stacks a layout names. Windows in a stack share one frame, so
// without a bar there is nothing to say the others are there.
type StackbarConfig struct {
	Enabled bool `json:"enabled" toml:"enabled"`
	// Height is the room the bar takes, in points, the space under it
	// included. It comes off the top of every window in the stack.
	Height float64 `json:"height" toml:"height"`
}

// DropzoneConfig holds the [tiling.dropzone] section: whether, while the
// user drags a tiled window, mimi shows where the layout would put it if
// they let go, and how that zone is drawn. It needs relayout_on_drag, since
// without it a drop changes nothing. Colors are #rrggbb or #aarrggbb.
type DropzoneConfig struct {
	Enabled      bool    `json:"enabled"      toml:"enabled"`
	Color        string  `json:"color"        toml:"color"`
	OutlineColor string  `json:"outlineColor" toml:"outline_color"`
	OutlineWidth float64 `json:"outlineWidth" toml:"outline_width"`
	// Radius is the corner radius of the zone and the mark. With
	// FollowWindowRadius the zone follows the window dragged and the mark
	// follows the window it is over.
	Radius float64 `json:"radius" toml:"radius"`
	// Blur blurs what is behind the zone.
	Blur bool `json:"blur" toml:"blur"`
	// TargetColor and TargetOutlineColor draw the mark over the window a
	// drop would act on, when the layout names one.
	TargetColor        string `json:"targetColor"        toml:"target_color"`
	TargetOutlineColor string `json:"targetOutlineColor" toml:"target_outline_color"`
}

// AnimationConfig holds the [tiling.animation] section: whether windows
// move to the frames a layout returns over time rather than at once, over
// how long, and along which curve. The windows are moved through their
// applications a step at a time, which needs nothing beyond Accessibility.
type AnimationConfig struct {
	Enabled    bool   `json:"enabled"    toml:"enabled"`
	DurationMS int    `json:"durationMs" toml:"duration_ms"`
	Easing     string `json:"easing"     toml:"easing"`
}

// BorderConfig holds the [border] section: whether the daemon draws a
// border around every window on the spaces in front, how wide, whether it
// sits outside the window or inside it, whether a window alone on its space
// gets one, the radius of the window corner it follows, and the colors for
// the focused window and for the rest. Colors are written as #rrggbb or
// #aarrggbb. The whole section is reloadable; it needs Accessibility, like
// the window events it follows.
type BorderConfig struct {
	Enabled bool    `json:"enabled" toml:"enabled"`
	Width   float64 `json:"width"   toml:"width"`
	// Placement is where the ring sits. BorderOutside draws it around the
	// window frame, under the window, so it never covers the window's
	// content. BorderInside draws it over the window's own edge, so a
	// window flush against a neighbor or the screen edge still shows it.
	Placement string `json:"placement" toml:"placement"`
	// HideWhenSingle leaves a window without a border when it is the only
	// window on its space.
	HideWhenSingle bool `json:"hideWhenSingle" toml:"hide_when_single"`
	// Radius is the corner radius of the window the border follows on its
	// inside, in points. Left unset, each border follows its own window's
	// corner as the window server reports it; 0 draws square corners.
	Radius        *float64 `json:"radius"        toml:"radius"`
	ActiveColor   string   `json:"activeColor"   toml:"active_color"`
	InactiveColor string   `json:"inactiveColor" toml:"inactive_color"`
}

// MouseConfig holds the [mouse] section: whether keyboard focus follows the
// pointer. The whole section is reloadable; it needs Accessibility, as
// focusing a window does.
type MouseConfig struct {
	FocusFollowsMouse bool `json:"focusFollowsMouse" toml:"focus_follows_mouse"`
}

// CornerRadius is the radius the border follows: Radius when set, else
// FollowWindowRadius, each window's own.
func (b BorderConfig) CornerRadius() float64 {
	if b.Radius != nil {
		return *b.Radius
	}

	return FollowWindowRadius
}

// FollowWindowRadius is the radius that follows each window's own corner. It
// is the CornerRadius of a [border] section with no radius set.
const FollowWindowRadius = -1

// The border.placement values.
const (
	BorderOutside = "outside"
	BorderInside  = "inside"
)

// Inside reports whether the border is drawn over the window's own edge.
func (b BorderConfig) Inside() bool {
	return b.Placement == BorderInside
}

// HooksConfig holds all hook entries grouped by event kind.
type HooksConfig struct {
	AppActivate       []HookEntry `json:"onAppActivate"       toml:"on_app_activate"`
	AppDeactivate     []HookEntry `json:"onAppDeactivate"     toml:"on_app_deactivate"`
	AppLaunch         []HookEntry `json:"onAppLaunch"         toml:"on_app_launch"`
	AppQuit           []HookEntry `json:"onAppQuit"           toml:"on_app_quit"`
	AppHide           []HookEntry `json:"onAppHide"           toml:"on_app_hide"`
	AppUnhide         []HookEntry `json:"onAppUnhide"         toml:"on_app_unhide"`
	WindowFocus       []HookEntry `json:"onWindowFocus"       toml:"on_window_focus"`
	WindowTitleChange []HookEntry `json:"onWindowTitleChange" toml:"on_window_title_change"`
	WindowCreated     []HookEntry `json:"onWindowCreated"     toml:"on_window_created"`
	WindowClosed      []HookEntry `json:"onWindowClosed"      toml:"on_window_closed"`
	WindowResize      []HookEntry `json:"onWindowResize"      toml:"on_window_resize"`
	WindowMove        []HookEntry `json:"onWindowMove"        toml:"on_window_move"`
	WindowMinimize    []HookEntry `json:"onWindowMinimize"    toml:"on_window_minimize"`
	WindowUnminimize  []HookEntry `json:"onWindowUnminimize"  toml:"on_window_unminimize"`
	WorkspaceChanged  []HookEntry `json:"onWorkspaceChanged"  toml:"on_space_changed"`
	SystemSleep       []HookEntry `json:"onSystemSleep"       toml:"on_system_sleep"`
	SystemWake        []HookEntry `json:"onSystemWake"        toml:"on_system_wake"`
	DisplayChanged    []HookEntry `json:"onDisplayChanged"    toml:"on_display_changed"`
	AppearanceChanged []HookEntry `json:"onAppearanceChanged" toml:"on_appearance_changed"`
	ScreenLocked      []HookEntry `json:"onScreenLocked"      toml:"on_screen_locked"`
	ScreenUnlocked    []HookEntry `json:"onScreenUnlocked"    toml:"on_screen_unlocked"`
	TilingChanged     []HookEntry `json:"onTilingChanged"     toml:"on_tiling_changed"`
}

// HookEntry defines a single hook command and its optional filters.
//
// App, BundleID, Title, Space and Display may each begin with "!" to match
// everything the pattern does not; see SplitNegation. Space and Display are
// 1-based numbers kept as strings so that the negated form has somewhere to
// live, and are accepted as bare numbers in TOML as well.
type HookEntry struct {
	Run         string `json:"run"         toml:"run"`
	App         string `json:"app"         toml:"app"`
	BundleID    string `json:"bundleId"    toml:"bundle_id"`
	Title       string `json:"title"       toml:"title"`
	Space       string `json:"space"       toml:"space"`
	Display     string `json:"display"     toml:"display"`
	TimeoutSecs int    `json:"timeoutSecs" toml:"timeout_secs"`
	Async       bool   `json:"async"       toml:"async"`
}

// rawHooksConfig holds the [hooks] table exactly as written, keyed by the TOML
// key the user typed, so decodeHooks can fold over HookKinds to pull the keys
// it recognizes instead of restating the twelve field names.
//
// The value type is any, not []any: a []any map would make the TOML decoder
// itself reject every unrecognized key whose value is not an array, which is
// both a behavior change and the decoder's error rather than one of ours.
// Unrecognized keys are decoded, ignored here, and left for a later change to
// report.
type rawHooksConfig map[string]any

type rawConfig struct {
	Settings SettingsConfig   `json:"settings" toml:"settings"`
	Hooks    rawHooksConfig   `json:"hooks"    toml:"hooks"`
	Systray  rawSystrayConfig `json:"systray"  toml:"systray"`
	Tiling   TilingConfig     `json:"tiling"   toml:"tiling"`
	Border   BorderConfig     `json:"border"   toml:"border"`
	Mouse    MouseConfig      `json:"mouse"    toml:"mouse"`

	Appearance AppearanceConfig `json:"appearance" toml:"appearance"`
}

// AppearanceConfig holds the [appearance] section: what everything mimi draws
// has in common.
type AppearanceConfig struct {
	// Accent is the color the word accent stands for in every other color, or
	// "" for the accent color in System Settings.
	Accent string `json:"accent" toml:"accent"`
}

type rawSystrayConfig struct {
	Enabled         *bool `json:"enabled"         toml:"enabled"`
	ShowSpaceNumber *bool `json:"showSpaceNumber" toml:"show_space_number"`
	// ShowWorkspaceNumber is what show_space_number was called before.
	ShowWorkspaceNumber *bool `json:"showWorkspaceNumber" toml:"show_workspace_number"`
}

// decodeHooks turns the raw [hooks] table into a HooksConfig, and also returns
// the keys it did not recognize so the caller can decide what to do about them.
//
// It reports only structural problems -- a key that is not a list, an entry
// that is neither a string nor a table. Whether a decoded entry actually says
// what to run is validate's business, so that a hook with no command reads the
// same however it was written.
func decodeHooks(raw rawHooksConfig) (HooksConfig, []string, error) {
	var (
		hooksCfg HooksConfig
		errs     []string
	)

	decodeField := func(field string, rawItems []any) []HookEntry {
		var entries []HookEntry
		for idx, item := range rawItems {
			switch val := item.(type) {
			case string:
				entries = append(entries, HookEntry{Run: val})
			case map[string]any:
				entry := HookEntry{
					Run:      getString(val, "run"),
					App:      getString(val, "app"),
					BundleID: getString(val, "bundle_id"),
					Title:    getString(val, "title"),
				}

				for _, index := range []struct {
					key  string
					into *string
				}{{"space", &entry.Space}, {"display", &entry.Display}} {
					number, ok := getIndex(val, index.key)
					if !ok {
						errs = append(
							errs,
							fmt.Sprintf(
								"hooks.%s[%d]: %s must be a number or a string, got %T",
								field,
								idx,
								index.key,
								val[index.key],
							),
						)
					}

					*index.into = number
				}

				if timeout, ok := getInt(val, "timeout_secs"); ok {
					entry.TimeoutSecs = timeout
				}

				if async, ok := getBool(val, "async"); ok {
					entry.Async = async
				}

				entries = append(entries, entry)
			default:
				errs = append(
					errs,
					fmt.Sprintf("hooks.%s[%d]: expected string or table, got %T", field, idx, item),
				)
			}
		}

		return entries
	}

	recognized := make(map[string]struct{}, len(HookKinds))
	for _, kind := range HookKinds {
		for _, key := range kind.Keys() {
			recognized[key] = struct{}{}
		}
	}

	for _, kind := range HookKinds {
		entries := kind.Entries(&hooksCfg)

		for _, key := range kind.Keys() {
			items, isList := rawHookItems(raw[key])
			if !isList {
				errs = append(
					errs,
					fmt.Sprintf("hooks.%s: expected an array of hooks, got %T", key, raw[key]),
				)

				continue
			}

			*entries = append(*entries, decodeField(key, items)...)
		}
	}

	var unknown []string

	for key := range raw {
		if _, ok := recognized[key]; !ok {
			unknown = append(unknown, key)
		}
	}

	// Map iteration order is random; sort so a config with several typos
	// reports them the same way on every run.
	slices.Sort(unknown)

	if len(errs) > 0 {
		return hooksCfg, unknown, derrors.Newf(
			derrors.CodeInvalidConfig,
			"hook decode errors:\n  - %s",
			strings.Join(errs, "\n  - "),
		)
	}

	return hooksCfg, unknown, nil
}

// rawHookItems normalizes the two shapes the TOML decoder produces for a hook
// list into the one decodeField walks: an inline array (on_x = [...]) arrives
// as []any, while a sequence of [[hooks.on_x]] tables arrives as
// []map[string]any.
//
// A missing key is an absent list, not a malformed one. The second result is
// false only when the key is present and holds something that is not a list.
func rawHookItems(value any) ([]any, bool) {
	switch list := value.(type) {
	case nil:
		return nil, true
	case []any:
		return list, true
	case []map[string]any:
		items := make([]any, 0, len(list))
		for _, table := range list {
			items = append(items, table)
		}

		return items, true
	default:
		return nil, false
	}
}

func getString(m map[string]any, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}

	return ""
}

// getIndex reads a hook's space or display filter, which TOML delivers as a
// number when written bare (space = 2) and as a string when negated
// (space = "!2"). Both spell the same filter. An absent key is the empty
// filter, and a value of any other type is reported as false.
func getIndex(m map[string]any, key string) (string, bool) {
	value, ok := m[key]
	if !ok {
		return "", true
	}

	switch index := value.(type) {
	case string:
		return index, true
	case int64:
		return strconv.FormatInt(index, 10), true
	case float64:
		return strconv.Itoa(int(index)), true
	default:
		return "", false
	}
}

func getInt(m map[string]any, key string) (int, bool) {
	if v, ok := m[key]; ok {
		switch n := v.(type) {
		case int64:
			return int(n), true
		case float64:
			return int(n), true
		}
	}

	return 0, false
}

func getBool(m map[string]any, key string) (bool, bool) {
	if v, ok := m[key]; ok {
		if b, ok := v.(bool); ok {
			return b, true
		}
	}

	return false, false
}
