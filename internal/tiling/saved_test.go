package tiling_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// restarted is the engine of a new daemon that reads the file at path, given
// each config in turn.
func restarted(
	desktop *fakeDesktop,
	path, session string,
	configs ...config.TilingConfig,
) *tiling.Engine {
	engine := tiling.New(desktop, nil, nil)
	engine.Remember(path, session)

	for _, cfg := range configs {
		engine.Update(cfg, shell)
	}

	return engine
}

// TestEngine_Remember_KeepsLayoutStateOverARestart pins that the next daemon
// hands a layout the state and the floating windows it had, in the same login
// only.
func TestEngine_Remember_KeepsLayoutStateOverARestart(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "mimi", "tiling.json")
	cfg := enabled(`jq -c '{frames: [], state: {kept: true}, unmanaged: [1]}'`)

	err := restarted(newDesktop(), path, "login", cfg).Pass(ctx, tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	for _, test := range []struct {
		session  string
		state    string
		floating int
	}{
		{session: "login", state: `{"kept":true}`, floating: 1},
		{session: "the next login", state: noState, floating: 0},
	} {
		engine := restarted(newDesktop(), path, test.session, cfg)

		inputs, _, err := engine.Preview(ctx, tiling.Event{Kind: tiling.EventPreview})
		if err != nil {
			t.Fatalf("Preview() error = %v", err)
		}

		if got := string(inputs[0].State); got != test.state {
			t.Errorf("state in %s = %s, want %s", test.session, got, test.state)
		}

		if got := len(inputs[0].Unmanaged); got != test.floating {
			t.Errorf("floating windows in %s = %d, want %d", test.session, got, test.floating)
		}
	}
}

// TestEngine_Remember_ForgetsWhatResetDropped pins that a restart does not bring
// back a state the user reset.
func TestEngine_Remember_ForgetsWhatResetDropped(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "tiling.json")
	cfg := enabled(echoLayout)
	engine := restarted(newDesktop(), path, "login", cfg)

	err := engine.Pass(context.Background(), tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	_, err = engine.Reset(false)
	if err != nil {
		t.Fatalf("Reset() error = %v", err)
	}

	if held := restarted(newDesktop(), path, "login", cfg).State(); len(held.Spaces) != 0 {
		t.Fatalf("State() after a reset and a restart = %+v, want nothing held", held)
	}
}

// TestEngine_Remember_KeepsTheLayoutSwitchedTo pins that mimi tiling layout
// outlasts a restart, also one where tiling starts off because macOS has not
// allowed Accessibility yet. A config that names other layouts ends it for good.
func TestEngine_Remember_KeepsTheLayoutSwitchedTo(t *testing.T) {
	t.Parallel()

	dir := layoutDir(t)
	path := filepath.Join(t.TempDir(), "tiling.json")
	rows := enabled(filepath.Join(dir, rowsLayout+".sh"))
	wide := enabled(filepath.Join(dir, wideLayout+".sh"))

	_, err := restarted(
		newDesktop(),
		path,
		"login",
		rows,
	).ChooseLayout(context.Background(), boxesLayout)
	if err != nil {
		t.Fatalf("ChooseLayout() error = %v", err)
	}

	off := rows
	off.Enabled = false

	for _, test := range []struct {
		name    string
		configs []config.TilingConfig
		want    string
	}{
		{name: "same config", configs: []config.TilingConfig{rows}, want: boxesLayout},
		{name: "off at first", configs: []config.TilingConfig{off, rows}, want: boxesLayout},
		{name: "another layout", configs: []config.TilingConfig{wide}, want: wideLayout},
		// The last one ended the choice, so it does not come back.
		{name: "same config after another", configs: []config.TilingConfig{rows}, want: rowsLayout},
	} {
		choices, err := restarted(newDesktop(), path, "login", test.configs...).Choices()
		if err != nil {
			t.Fatalf("Choices() error = %v", err)
		}

		if choices.Current != test.want {
			t.Errorf("%s: layout = %q, want %q", test.name, choices.Current, test.want)
		}
	}
}
