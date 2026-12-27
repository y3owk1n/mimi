//nolint:testpackage // tests routed, an unexported function
package daemon

import (
	"context"
	"strings"
	"testing"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// TestRouted_AsksTheLayoutThatHasTheWindow pins who carries out a window
// command: the layout when it was given the window and lists the command, mimi
// when no layout has the window, and nobody when only the layout could.
func TestRouted_AsksTheLayoutThatHasTheWindow(t *testing.T) {
	t.Parallel()

	left := action.Command{
		Name:        action.NameFocusWindow,
		FocusWindow: action.FocusWindowArgs{Direction: "left"},
	}
	next := action.Command{Name: action.NameFocusWindow}
	move := action.Command{
		Name:       action.NameMoveWindow,
		MoveWindow: action.MoveWindowArgs{Direction: "left"},
	}

	cases := []struct {
		name   string
		cmd    action.Command
		answer tiling.Answer
		want   string
	}{
		{"focus, the layout answers", left, tiling.Answered, "ask focus left"},
		{"focus, not listed", left, tiling.NotListed, "ask focus left, run"},
		{"focus, no layout", left, tiling.NotGiven, "ask focus left, run"},
		{"cycling never asks", next, tiling.Answered, "run"},
		{"move, the layout answers", move, tiling.Answered, "ask move left"},
		{"move, not listed", move, tiling.NotListed, "ask move left, error"},
		{"move, no layout", move, tiling.NotGiven, "ask move left, run"},
	}

	for _, test := range cases {
		var did []string

		handle := routed(
			context.Background(),
			func(_ context.Context, name string, args []string) (tiling.Answer, error) {
				did = append(did, "ask "+name+" "+strings.Join(args, " "))

				return test.answer, nil
			},
			func(action.Command) error {
				did = append(did, "run")

				return nil
			},
		)

		_, err := handle(test.cmd)
		if err != nil {
			did = append(did, "error")
		}

		if got := strings.Join(did, ", "); got != test.want {
			t.Errorf("%s: %s, want %s", test.name, got, test.want)
		}
	}
}
