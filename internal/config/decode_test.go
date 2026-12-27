package config //nolint:testpackage // exercises unexported decodeHooks directly

// decodeHooks reads the [hooks] table out of a map keyed by whatever the user
// typed, so the shape the TOML decoder hands it is load-bearing in a way the
// compiler cannot check: an inline array arrives as []any, [[hooks.on_x]]
// tables arrive as []map[string]any, and an unrecognized key can hold
// anything at all. Getting that wrong silently drops hooks -- which is the
// failure mode this whole table exists to prevent.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// decodeTOMLHooks runs src through the same decode path Load uses and returns
// the resulting hooks, the keys it did not recognize, and any error.
func decodeTOMLHooks(t *testing.T, src string) (HooksConfig, []string, error) {
	t.Helper()

	var raw rawConfig

	_, err := toml.Decode(src, &raw)
	if err != nil {
		t.Fatalf("toml.Decode rejected the fixture: %v", err)
	}

	return decodeHooks(raw.Hooks)
}

// writeConfig writes src to a temp file and returns its path, for tests that
// need to go through Load rather than decodeHooks directly.
func writeConfig(t *testing.T, src string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, []byte(src), 0o600)
	if err != nil {
		t.Fatalf("writing fixture: %v", err)
	}

	return path
}

func TestDecodeHooks_AcceptsEveryHookSpelling(t *testing.T) {
	t.Parallel()

	hooks, unknown, err := decodeTOMLHooks(t, `
[hooks]
on_app_activate = ["echo inline-string", { run = "echo inline-table", app = "Safari" }]

[[hooks.on_app_quit]]
run = "echo array-of-tables"
async = true
`)
	if err != nil {
		t.Fatalf("decodeHooks: %v", err)
	}

	if len(unknown) != 0 {
		t.Errorf("recognized keys reported as unknown: %v", unknown)
	}

	if len(hooks.AppActivate) != 2 {
		t.Errorf("on_app_activate: got %d entries, want 2", len(hooks.AppActivate))
	}

	if hooks.AppActivate[0].Run != "echo inline-string" {
		t.Errorf("inline string entry: got %q", hooks.AppActivate[0].Run)
	}

	if hooks.AppActivate[1].App != "Safari" {
		t.Errorf("inline table entry lost its app filter: got %q", hooks.AppActivate[1].App)
	}

	// [[hooks.on_x]] decodes to []map[string]any rather than []any. A decoder
	// that only understands []any drops these entirely and reports success.
	if len(hooks.AppQuit) != 1 {
		t.Fatalf(
			"on_app_quit ([[hooks.on_app_quit]] form): got %d entries, want 1",
			len(hooks.AppQuit),
		)
	}

	if hooks.AppQuit[0].Run != "echo array-of-tables" {
		t.Errorf("array-of-tables entry: got %q", hooks.AppQuit[0].Run)
	}

	if !hooks.AppQuit[0].Async {
		t.Error("array-of-tables entry lost async = true")
	}
}

func TestDecodeHooks_ReportsUnrecognizedKeysWhateverTheyHold(t *testing.T) {
	t.Parallel()

	// An unrecognized key is named, not rejected here: decoding records it and
	// leaves the decision to the caller, so the daemon can carry on while
	// validate fails. Its value is irrelevant -- the key is wrong whatever it
	// holds, and decoding must not choke on the shape.
	for _, value := range []string{`"echo x"`, `42`, `{ run = "echo x" }`, `["echo x"]`, `true`} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			hooks, unknown, err := decodeTOMLHooks(
				t,
				"[hooks]\non_app_activate = [\"echo real\"]\non_bogus = "+value+"\n",
			)
			if err != nil {
				t.Fatalf("an unrecognized key should not fail decoding, got: %v", err)
			}

			if len(unknown) != 1 || unknown[0] != "on_bogus" {
				t.Errorf("unknown keys: got %v, want [on_bogus]", unknown)
			}

			if len(hooks.AppActivate) != 1 {
				t.Errorf(
					"recognized hook alongside %s: got %d entries, want 1",
					value,
					len(hooks.AppActivate),
				)
			}
		})
	}
}

func TestDecodeHooks_SortsUnrecognizedKeys(t *testing.T) {
	t.Parallel()

	_, unknown, err := decodeTOMLHooks(t, `
[hooks]
on_zebra = ["echo z"]
on_apple = ["echo a"]
on_mango = ["echo m"]
`)
	if err != nil {
		t.Fatalf("decodeHooks: %v", err)
	}

	want := []string{"on_apple", "on_mango", "on_zebra"}
	if len(unknown) != len(want) {
		t.Fatalf("unknown keys: got %v, want %v", unknown, want)
	}

	for i, key := range want {
		if unknown[i] != key {
			t.Fatalf("unknown keys are not sorted: got %v, want %v", unknown, want)
		}
	}
}

func TestDecodeHooks_RejectsARecognizedKeyThatIsNotAList(t *testing.T) {
	t.Parallel()

	_, _, err := decodeTOMLHooks(t, "[hooks]\non_app_activate = \"echo not-a-list\"\n")
	if err == nil {
		t.Fatal("expected an error for a non-list hook value, got nil")
	}

	if !strings.Contains(err.Error(), "hooks.on_app_activate") {
		t.Errorf("error should name the offending key as the user typed it, got: %v", err)
	}
}

func TestDecodeHooks_LeavesTheEmptyCommandCheckToValidate(t *testing.T) {
	t.Parallel()

	// Decoding used to reject a table with no run field while a bare empty
	// string fell through to validate, so one mistake had two messages and two
	// error codes depending on how it was written. Decoding now says nothing
	// about it.
	_, _, err := decodeTOMLHooks(t, "[hooks]\non_app_activate = [{ app = \"Safari\" }]\n")
	if err != nil {
		t.Fatalf("decoding should not judge a missing run command, got: %v", err)
	}
}

func TestDecodeHooks_AbsentKeysDecodeToNothing(t *testing.T) {
	t.Parallel()

	hooks, unknown, err := decodeTOMLHooks(t, "[hooks]\n")
	if err != nil {
		t.Fatalf("an empty [hooks] table is valid: %v", err)
	}

	if len(unknown) != 0 {
		t.Errorf("empty table reported unknown keys: %v", unknown)
	}

	for _, kind := range HookKinds {
		if entries := *kind.Entries(&hooks); len(entries) != 0 {
			t.Errorf("%s: got %d entries from an empty table, want 0", kind.TOMLKey, len(entries))
		}
	}
}

func TestLoad_RecordsUnknownHookKeysWithoutFailing(t *testing.T) {
	t.Parallel()

	path := writeConfig(
		t,
		"[hooks]\non_app_activate = [\"echo real\"]\non_window_focussed = [\"echo typo\"]\n",
	)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("a typo'd hook key must not stop the config loading: %v", err)
	}

	if len(cfg.UnknownHookKeys) != 1 || cfg.UnknownHookKeys[0] != "on_window_focussed" {
		t.Errorf("UnknownHookKeys: got %v, want [on_window_focussed]", cfg.UnknownHookKeys)
	}

	if len(cfg.Hooks.AppActivate) != 1 {
		t.Errorf(
			"the recognized hook should still load, got %d entries",
			len(cfg.Hooks.AppActivate),
		)
	}

	cfg, err = Load(writeConfig(t, "[hooks]\n\"\" = [\"true\"]\n"))
	if err != nil {
		t.Fatalf("Load() with an empty hook key error = %v, want nil", err)
	}

	if len(cfg.UnknownHookKeys) != 1 || cfg.Hooks.Count() != 0 {
		t.Errorf("an empty hook key: %d unknown and %d hooks, want 1 and 0",
			len(cfg.UnknownHookKeys), cfg.Hooks.Count())
	}
}

func TestLoad_RecordsUnknownKeysWithoutFailing(t *testing.T) {
	t.Parallel()

	path := writeConfig(t, `
[settings]
log_level = "info"
log_lvl = "debug"

[tiling]
enabeld = true

[hooks]
on_window_focus = [{ run = "echo focus", app = "Code", async = true, ap = "Code" }]
on_window_focussed = [{ run = "echo typo", ap = "Code" }]
`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("an unrecognized key must not stop the config loading: %v", err)
	}

	// The entry under an unknown hook kind is reported as that kind, not
	// field by field.
	want := []string{"hooks.on_window_focus[0].ap", "settings.log_lvl", "tiling.enabeld"}
	if !slices.Equal(cfg.UnknownKeys, want) {
		t.Errorf("UnknownKeys: got %v, want %v", cfg.UnknownKeys, want)
	}

	if cfg.Settings.LogLevel != "info" || len(cfg.Hooks.WindowFocus) != 1 {
		t.Errorf("the recognized keys should still load, got %+v", cfg)
	}
}

func TestLoad_RecordsUnknownKeysInAHookTable(t *testing.T) {
	t.Parallel()

	path := writeConfig(t, `
[[hooks.on_app_launch]]
run = "echo launch"
asyncc = true
`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("an unrecognized key must not stop the config loading: %v", err)
	}

	want := []string{"hooks.on_app_launch[0].asyncc"}
	if !slices.Equal(cfg.UnknownKeys, want) {
		t.Errorf("UnknownKeys: got %v, want %v", cfg.UnknownKeys, want)
	}
}

func TestLoad_KeepsAZeroSizeAndDefaultsAnUnsetOne(t *testing.T) {
	t.Parallel()

	cfg, err := Load(writeConfig(t, `
[tiling.dropzone]
outline_width = 0
radius = 0
`))
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	zone := cfg.Tiling.Dropzone
	if zone.OutlineWidth != 0 || zone.Radius != 0 {
		t.Errorf("a size set to 0 should stay 0, got dropzone %+v", zone)
	}

	cfg, err = Load(writeConfig(t, ""))
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	zone = cfg.Tiling.Dropzone
	if zone.OutlineWidth != defaultDropzoneOutlineWidth || zone.Radius != defaultDropzoneRadius {
		t.Errorf("an unset size should take its default, got dropzone %+v", zone)
	}
}

// TestLoad_TakesTheOldSpaceNames pins that the names from before the space hook
// and the menu bar key were renamed still work, alone and beside the new ones.
func TestLoad_TakesTheOldSpaceNames(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, config string
		runs         []string
		shown        bool
	}{
		{
			"only the old names", "[systray]\nshow_workspace_number = true\n" +
				"[hooks]\non_workspace_changed = [\"old\"]\n", []string{"old"}, true,
		},
		{
			"both names", "[systray]\nshow_workspace_number = true\nshow_space_number = false\n" +
				"[hooks]\non_workspace_changed = [\"old\"]\non_space_changed = [\"new\"]\n",
			[]string{"new", "old"},
			false,
		},
	} {
		cfg, err := Load(writeConfig(t, test.config))
		if err != nil {
			t.Fatalf("%s: Load() error = %v, want nil", test.name, err)
		}

		var runs []string
		for _, hook := range cfg.Hooks.WorkspaceChanged {
			runs = append(runs, hook.Run)
		}

		if !slices.Equal(runs, test.runs) || cfg.Systray.ShowSpaceNumber != test.shown {
			t.Errorf("%s: hooks %v, shown %t, want %v, %t",
				test.name, runs, cfg.Systray.ShowSpaceNumber, test.runs, test.shown)
		}

		if len(cfg.UnknownHookKeys)+len(cfg.UnknownKeys) != 0 {
			t.Errorf("%s: reported as unknown: %v %v",
				test.name, cfg.UnknownHookKeys, cfg.UnknownKeys)
		}
	}
}

// TestLoad_TilingBringsDragsAndTheTabBar pins what turning tiling on brings
// with it, that a written false wins, and that the drop zone is not included.
func TestLoad_TilingBringsDragsAndTheTabBar(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, config    string
		drag, zone, bar bool
	}{
		{"nothing set", "", true, false, true},
		{"drags off", "relayout_on_drag = false\n", false, false, true},
		{
			"zone on, bar off",
			"[tiling.dropzone]\nenabled = true\n[tiling.stackbar]\nenabled = false\n",
			true, true, false,
		},
	} {
		cfg, err := Load(writeConfig(t, "[tiling]\nenabled = true\nlayout = \"x\"\n"+test.config))
		if err != nil {
			t.Fatalf("%s: Load() error = %v, want nil", test.name, err)
		}

		tiling := cfg.Tiling
		if tiling.RelayoutOnDrag != test.drag || tiling.Dropzone.Enabled != test.zone ||
			tiling.Stackbar.Enabled != test.bar {
			t.Errorf("%s: drag %t, zone %t, bar %t, want %t, %t, %t", test.name,
				tiling.RelayoutOnDrag, tiling.Dropzone.Enabled, tiling.Stackbar.Enabled,
				test.drag, test.zone, test.bar)
		}
	}
}

func TestLoad_BlursTheDropzoneUnlessTurnedOff(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]bool{"": true, "[tiling.dropzone]\nblur = false\n": false} {
		cfg, err := Load(writeConfig(t, text))
		if err != nil {
			t.Fatalf("Load(%q) error = %v, want nil", text, err)
		}

		if got := cfg.Tiling.Dropzone.Blur; got != want {
			t.Errorf("tiling.dropzone.blur = %v for %q, want %v", got, text, want)
		}
	}
}

func TestLoad_RejectsANegativeDropzoneRadiusOtherThanFollow(t *testing.T) {
	t.Parallel()

	_, err := Load(writeConfig(t, "[tiling.dropzone]\nradius = -2\n"))
	if err == nil || !strings.Contains(err.Error(), "tiling.dropzone.radius") {
		t.Errorf("Load() error = %v, want one about tiling.dropzone.radius", err)
	}
}

func TestLoad_TheDefaultConfigHasNoUnknownKeys(t *testing.T) {
	t.Parallel()

	cfg, err := Load(filepath.Join("..", "..", "configs", "default-config.toml"))
	if err != nil {
		t.Fatalf("load the default config: %v", err)
	}

	if len(cfg.UnknownKeys) != 0 {
		t.Errorf("the default config sets keys mimi does not recognize: %v", cfg.UnknownKeys)
	}
}

func TestLoad_NamesEmptyCommandsByTheKeyTheUserTyped(t *testing.T) {
	t.Parallel()

	// Both spellings of "a hook with no command" must report identically: the
	// key as written, not the event kind it publishes as.
	for name, src := range map[string]string{
		"bare string": "[hooks]\non_app_activate = [\"\"]\n",
		"table":       "[hooks]\non_app_activate = [{ app = \"Safari\" }]\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := Load(writeConfig(t, src))
			if err == nil {
				t.Fatal("expected a hook with no command to be rejected")
			}

			if !strings.Contains(err.Error(), "hooks.on_app_activate[0]: run command is empty") {
				t.Errorf("got: %v", err)
			}

			// Same message and same code, whichever way it was written. The
			// table spelling used to fail during decoding under
			// CodeSerializationFailed instead.
			if !derrors.IsCode(err, derrors.CodeInvalidConfig) {
				t.Errorf("code: got %v, want %v", derrors.GetCode(err), derrors.CodeInvalidConfig)
			}
		})
	}
}
