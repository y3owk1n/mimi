package tiling_test

import (
	"context"
	"testing"

	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// focusCommand is a command the test layouts answer.
const focusCommand = "focus"

// listing answers focus and nothing else, and says so.
const listing = `jq -c '{frames: [], state: {}, commands: ["focus"]}'`

// TestEngine_Ask_AnswersForWindowsTheLayoutWasGiven pins which window commands
// reach a layout.
func TestEngine_Ask_AnswersForWindowsTheLayoutWasGiven(t *testing.T) {
	t.Parallel()

	engine := tiling.New(twoWindowDesktop(), nil, nil)
	front := uint32(1)
	engine.SetFrontmost(func() uint32 { return front })
	engine.Update(enabled(listing), shell)

	err := engine.Pass(context.Background(), tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	for _, test := range []struct {
		front uint32
		name  string
		want  tiling.Answer
	}{
		{1, focusCommand, tiling.Answered},
		{1, "move", tiling.NotListed},
		{99, focusCommand, tiling.NotGiven},
	} {
		front = test.front

		got, err := engine.Ask(context.Background(), test.name, nil)
		if err != nil || got != test.want {
			t.Errorf(
				"Ask(%s) on window %d = %d, %v, want %d",
				test.name,
				test.front,
				got,
				err,
				test.want,
			)
		}
	}
}

// TestEngine_Ask_FollowsReloadsAndRules pins that a reload keeps which windows
// the layout has, and that a window a rule takes out of tiling is dropped by
// the next run.
func TestEngine_Ask_FollowsReloadsAndRules(t *testing.T) {
	t.Parallel()

	engine := tiling.New(twoWindowDesktop(), nil, nil)
	engine.SetFrontmost(func() uint32 { return 1 })

	cfg := enabled(listing)
	engine.Update(cfg, shell)

	err := engine.Pass(context.Background(), tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	cfg.DebounceMS++
	engine.Update(cfg, shell)

	got, err := engine.Ask(context.Background(), focusCommand, nil)
	if err != nil || got != tiling.Answered {
		t.Fatalf("Ask() after a reload = %d, %v, want %d", got, err, tiling.Answered)
	}

	cfg.Rules = []config.TilingRule{{App: "A", Manage: new(bool)}}
	engine.Update(cfg, shell)

	err = engine.Pass(context.Background(), tiling.Event{Kind: created})
	if err != nil {
		t.Fatalf("Pass() error = %v", err)
	}

	got, err = engine.Ask(context.Background(), focusCommand, nil)
	if err != nil || got != tiling.NotGiven {
		t.Fatalf("Ask() on a window a rule keeps out = %d, %v, want %d", got, err, tiling.NotGiven)
	}
}

// TestEngine_Command_RefusesANameNoLayoutLists pins that a mistyped command is
// an error once the layout lists its commands, and not before.
func TestEngine_Command_RefusesANameNoLayoutLists(t *testing.T) {
	t.Parallel()

	for layout, refused := range map[string]bool{
		listing:                              true,
		`jq -c '{frames: [], commands: []}'`: true,
		`jq -c '{frames: [], state: {}}'`:    false,
	} {
		engine := tiling.New(twoWindowDesktop(), nil, nil)
		engine.Update(enabled(layout), shell)

		err := engine.Command(
			context.Background(),
			tiling.Event{Kind: tiling.EventCommand, Name: "fcous"},
		)
		if (err != nil) != refused {
			t.Errorf("Command(fcous) with %s: error = %v, want refused %t", layout, err, refused)
		}
	}
}

// TestEngine_LayoutInFront_NamesTheLayout pins the name the menu shows for a
// layout's command line.
func TestEngine_LayoutInFront_NamesTheLayout(t *testing.T) {
	t.Parallel()

	for command, want := range map[string]string{
		"~/.config/mimi/tiling/bsp.py":             "bsp",
		"~/tiling/master-stack.py 0.6":             "master-stack",
		"/usr/bin/python3 '/opt/my tiling/own.py'": "own",
		"my-layout --gap 0.5":                      "my-layout",
		"python3.13 ~/.config/mimi/tiling/bsp.py":  "bsp",
		`'/Users/me/it'\''s my layouts/strip.py'`:  "strip",
	} {
		engine := tiling.New(twoWindowDesktop(), nil, nil)
		engine.SetFrontmost(func() uint32 { return 1 })
		engine.Update(enabled(command), shell)

		if got := engine.LayoutInFront(); got != want {
			t.Errorf("LayoutInFront() with %q = %q, want %q", command, got, want)
		}
	}
}

// TestEngine_LayoutInFront_IsEmptyForAWindowNoLayoutHas pins that a layout for
// one display is not named for a window it does not have.
func TestEngine_LayoutInFront_IsEmptyForAWindowNoLayoutHas(t *testing.T) {
	t.Parallel()

	engine := tiling.New(twoWindowDesktop(), nil, nil)
	engine.SetFrontmost(func() uint32 { return 1 })
	engine.Update(config.TilingConfig{
		Enabled: true,
		Layouts: []config.LayoutTarget{{Display: 2, Layout: "bsp.py"}},
	}, shell)

	if got := engine.LayoutInFront(); got != "" {
		t.Fatalf("LayoutInFront() on another display = %q, want none", got)
	}
}
