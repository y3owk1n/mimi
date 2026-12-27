package config //nolint:testpackage // reads the validated config directly

import (
	"strings"
	"testing"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

const (
	borderedConfig     = "[border]\nenabled = true\n"
	widthMessage       = "border.width must be between 1 and 32"
	activeColorMessage = "border.active_color must be #rrggbb, #aarrggbb or accent"
)

func TestLoad_BorderDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := Load(writeConfig(t, borderedConfig))
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	if !cfg.Border.Enabled {
		t.Fatal("border.enabled = false, want true")
	}

	if got, want := cfg.Border.Width, defaultBorderWidth; got != want {
		t.Errorf("border.width = %v, want %v", got, want)
	}

	if got, want := cfg.Border.CornerRadius(), float64(FollowWindowRadius); got != want {
		t.Errorf("border.radius = %v, want %v (follow the window)", got, want)
	}

	active, err := ParseColor(cfg.Border.ActiveColor)
	if err != nil || !active.Accent {
		t.Errorf("border.active_color = %q, want the accent color", cfg.Border.ActiveColor)
	}

	if got, want := cfg.Border.Placement, BorderOutside; got != want {
		t.Errorf("border.placement = %q, want %q", got, want)
	}

	if cfg.Border.Inside() {
		t.Error("Inside() = true for the default placement, want false")
	}

	if cfg.Border.HideWhenSingle {
		t.Error("border.hide_when_single = true by default, want false")
	}

	if got, want := cfg.Border.ActiveColor, defaultBorderActiveColor; got != want {
		t.Errorf("border.active_color = %q, want %q", got, want)
	}

	if got, want := cfg.Border.InactiveColor, defaultBorderInactiveColor; got != want {
		t.Errorf("border.inactive_color = %q, want %q", got, want)
	}

	// Off is the default.
	cfg, err = Load(writeConfig(t, ""))
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	if cfg.Border.Enabled {
		t.Fatal("border.enabled defaults to true, want false")
	}

	cfg, err = Load(writeConfig(t, borderedConfig+"placement = \"inside\"\n"))
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	if !cfg.Border.Inside() {
		t.Error("Inside() = false with placement = inside, want true")
	}

	// A radius of 0 is square corners, not following the window.
	cfg, err = Load(writeConfig(t, borderedConfig+"radius = 0\n"))
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	if got := cfg.Border.CornerRadius(); got != 0 {
		t.Errorf("border.radius = %v, want 0", got)
	}
}

func TestLoad_RejectsABorderItCannotDraw(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		extra    string
		fragment string
	}{
		"thin":     {"width = 0.5\n", widthMessage},
		"wide":     {"width = 33\n", widthMessage},
		"radius":   {"radius = -1\n", "border.radius must be >= 0"},
		"placed":   {"placement = \"around\"\n", "border.placement must be outside or inside"},
		"active":   {"active_color = \"red\"\n", activeColorMessage},
		"inactive": {"inactive_color = \"#12345\"\n", "border.inactive_color must be #rrggbb, #aarrggbb or accent"},
		"accents":  {"active_color = \"accents\"\n", activeColorMessage},
		"not hex":  {"active_color = \"#gggggg\"\n", activeColorMessage},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := Load(writeConfig(t, borderedConfig+testCase.extra))
			if !derrors.IsCode(err, derrors.CodeInvalidConfig) {
				t.Fatalf("Load() error = %v, want CodeInvalidConfig", err)
			}

			if !strings.Contains(err.Error(), testCase.fragment) {
				t.Errorf("error %q does not mention %q", err.Error(), testCase.fragment)
			}
		})
	}
}

func TestLoad_ChecksADisabledBorderToo(t *testing.T) {
	t.Parallel()

	_, err := Load(writeConfig(t, "[border]\nenabled = false\nwidth = 99\n"))
	if !derrors.IsCode(err, derrors.CodeInvalidConfig) ||
		!strings.Contains(err.Error(), widthMessage) {
		t.Fatalf("Load() error = %v, want the width message", err)
	}
}

// TestConfig_WithAccent_ReplacesTheWordAndKeepsTheAlpha pins what
// appearance.accent changes: every color that says accent, at that color's own
// alpha, and no color the user wrote out.
func TestConfig_WithAccent_ReplacesTheWordAndKeepsTheAlpha(t *testing.T) {
	t.Parallel()

	cfg, err := Load(writeConfig(t,
		"[appearance]\naccent = \"#112233\"\n[border]\ninactive_color = \"#445566\"\n"))
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	got := cfg.WithAccent()

	for _, test := range []struct{ color, want string }{
		{got.Border.ActiveColor, "#112233"},
		{got.Border.InactiveColor, "#445566"},
		{got.Tiling.Dropzone.Color, "#30112233"},
	} {
		color, _ := ParseColor(test.color)
		if want, _ := ParseColor(test.want); color != want {
			t.Errorf("color = %q, want %q", test.color, test.want)
		}
	}

	if cfg.Border.ActiveColor != accentWord {
		t.Errorf("the loaded config says %q, want it as written", cfg.Border.ActiveColor)
	}

	_, err = Load(writeConfig(t, "[appearance]\naccent = \"#30112233\"\n"))
	if err == nil {
		t.Error("Load() with an accent that has an alpha = nil, want an error")
	}
}

func TestParseColor(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]Color{
		"#ff0000":   {Red: 1, Alpha: 1},
		"00ff00":    {Green: 1, Alpha: 1},
		"#800000ff": {Blue: 1, Alpha: 128.0 / 255},
		"#FFFFFF":   {Red: 1, Green: 1, Blue: 1, Alpha: 1},
		"accent":    {Alpha: 1, Accent: true},
		"#80accent": {Alpha: 128.0 / 255, Accent: true},
	} {
		got, err := ParseColor(text)
		if err != nil {
			t.Errorf("ParseColor(%q) error = %v", text, err)

			continue
		}

		if got != want {
			t.Errorf("ParseColor(%q) = %+v, want %+v", text, got, want)
		}
	}
}
