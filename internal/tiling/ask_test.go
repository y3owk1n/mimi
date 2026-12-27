package tiling_test

import (
	"context"
	"testing"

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

// TestEngine_Command_RefusesANameNoLayoutLists pins that a mistyped command is
// an error once the layout lists its commands, and not before.
func TestEngine_Command_RefusesANameNoLayoutLists(t *testing.T) {
	t.Parallel()

	for layout, refused := range map[string]bool{
		listing:                           true,
		`jq -c '{frames: [], state: {}}'`: false,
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
