package tiling_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// The layouts in layoutDir, by name.
const (
	boxesLayout = "boxes"
	rowsLayout  = "rows"
	wideLayout  = "wide"
)

// layoutDir is a directory of layouts, each placing window 1 with a width of
// its own, beside files that are no layouts.
func layoutDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	for name, width := range map[string]string{boxesLayout + ".sh": "200", rowsLayout + ".sh": "300", wideLayout + ".sh": "400"} {
		script := "#!/bin/sh\n" + strings.ReplaceAll(
			`echo '{"frames":[{"number":1,"frame":{"x":0,"y":0,"width":WIDTH,"height":100}}]}'`,
			"WIDTH", width,
		)

		//nolint:gosec // a layout has to be executable
		err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700)
		if err != nil {
			t.Fatal(err)
		}
	}

	for name, mode := range map[string]os.FileMode{"rules.sh": 0o700, "README.md": 0o600} {
		err := os.WriteFile(filepath.Join(dir, name), nil, mode)
		if err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

// TestEngine_ChooseLayout_SwitchesTheSpaceInFront pins mimi tiling layout: it
// finds the scripts beside the configured one, runs the one asked for at once,
// leaves other spaces alone, and goes back to the config's with default.
func TestEngine_ChooseLayout_SwitchesTheSpaceInFront(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	desktop := newDesktop()
	engine := tiling.New(desktop, nil, nil)
	engine.Update(enabled(filepath.Join(layoutDir(t), rowsLayout+".sh")), shell)

	width := func() float64 {
		desktop.mu.Lock()
		defer desktop.mu.Unlock()

		return desktop.applied[len(desktop.applied)-1][0].Frame.Width
	}

	all := []string{boxesLayout, rowsLayout, wideLayout}

	for _, step := range []struct {
		name    string
		current string
		width   float64
	}{
		{boxesLayout, boxesLayout, 200},
		{"prev", wideLayout, 400},
		{"next", boxesLayout, 200},
		{"default", rowsLayout, 300},
	} {
		got, err := engine.ChooseLayout(ctx, step.name)
		if err != nil {
			t.Fatalf("ChooseLayout(%s) error = %v", step.name, err)
		}

		want := tiling.Choices{Current: step.current, Default: rowsLayout, Layouts: all}
		if !reflect.DeepEqual(got, want) || width() != step.width {
			t.Fatalf("ChooseLayout(%s) = %+v and width %v, want %+v and %v",
				step.name, got, width(), want, step.width)
		}
	}

	_, err := engine.ChooseLayout(ctx, wideLayout)
	if err != nil {
		t.Fatal(err)
	}

	desktop.mu.Lock()
	desktop.space = 3
	desktop.mu.Unlock()

	elsewhere, err := engine.Choices()
	if err != nil || elsewhere.Current != rowsLayout {
		t.Fatalf(
			"Choices() on another space = %+v, %v, want the layout of the config",
			elsewhere,
			err,
		)
	}

	_, err = engine.ChooseLayout(ctx, "rules")
	if err == nil || !strings.Contains(err.Error(), "boxes, rows, wide") {
		t.Fatalf("ChooseLayout(rules) error = %v, want the layouts there are", err)
	}
}

// TestEngine_ChooseLayout_GivesWayToTheConfig pins how long a switch lasts. A
// reload that leaves the layouts alone keeps it, and one that names another
// layout ends it.
func TestEngine_ChooseLayout_GivesWayToTheConfig(t *testing.T) {
	t.Parallel()

	dir := layoutDir(t)
	engine := tiling.New(newDesktop(), nil, nil)
	cfg := enabled(filepath.Join(dir, rowsLayout+".sh"))
	engine.Update(cfg, shell)

	_, err := engine.ChooseLayout(context.Background(), boxesLayout)
	if err != nil {
		t.Fatal(err)
	}

	for _, step := range []struct {
		change func(*config.TilingConfig)
		want   string
	}{
		{func(cfg *config.TilingConfig) { cfg.TimeoutSecs = 9 }, boxesLayout},
		{func(cfg *config.TilingConfig) { cfg.Layout = filepath.Join(dir, wideLayout+".sh") }, wideLayout},
	} {
		step.change(&cfg)
		engine.Update(cfg, shell)

		got, err := engine.Choices()
		if err != nil || got.Current != step.want {
			t.Fatalf("Choices() after a reload = %+v, %v, want %s", got, err, step.want)
		}
	}
}
