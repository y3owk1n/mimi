package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/native"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// tilingAnswer runs one tiling command against the engine and returns what it
// answered with, which is nothing for the kinds that only do something.
//
// The reads live here rather than in internal/action because the state they
// report is the daemon's own. An engine in a CLI process holds none, so there
// is nothing for a direct path to answer with (see
// docs/adr/0005-engine-state-is-read-over-the-socket.md).
func tilingAnswer(
	ctx context.Context,
	tiler *tiling.Engine,
	tabs tabDesktop,
	args action.TilingArgs,
) (json.RawMessage, error) {
	switch args.Kind {
	case action.TilingState:
		return json.Marshal(tiler.State())
	case action.TilingWindows:
		return json.Marshal(tiler.Placement())
	case action.TilingLayout:
		if args.Name == "" {
			choices, err := tiler.Choices()
			if err != nil {
				return nil, err
			}

			return json.Marshal(choices)
		}

		choices, err := tiler.ChooseLayout(ctx, args.Name)
		if err != nil {
			return nil, err
		}

		return json.Marshal(choices)
	case action.TilingReset:
		dropped, err := tiler.Reset(args.All)
		if err != nil {
			return nil, err
		}

		return json.Marshal(map[string]int{"dropped": dropped})
	case action.TilingPause:
		return nil, tiler.Pause()
	case action.TilingResume:
		return nil, tiler.Resume(ctx)
	case action.TilingToggle:
		return nil, tiler.TogglePause(ctx)
	case action.TilingTab:
		return nil, tabs.command(ctx, args.Name, native.FrontWindowNumber())
	default:
		return nil, tiler.Command(ctx, tiling.EventFromArgs(args))
	}
}

// command does what mimi tiling tab asks of the stack the window front is in.
// It reads the stacks the layout named, so it works with the tab bar off.
func (d tabDesktop) command(ctx context.Context, name string, front uint32) error {
	stack, err := d.tiler.StackOf(front)
	if err != nil {
		return err
	}

	switch name {
	case action.TabOut:
		return d.MoveOut(ctx, front)
	case action.TabCloseOthers:
		others := slices.DeleteFunc(stack, func(number uint32) bool { return number == front })

		return d.closeAll(front, others)
	default:
		step := 1
		if name == action.TabPrev {
			step = len(stack) - 1
		}

		return d.Focus(stack[(slices.Index(stack, front)+step)%len(stack)])
	}
}

// askingWait is how long a window may take to close before it counts as asking
// the user something, such as whether to save.
const askingWait = 700 * time.Millisecond

// closeAll closes windows stacked with front. One that stays open to ask the
// user something gets focus, since front covers it.
func (d tabDesktop) closeAll(front uint32, numbers []uint32) error {
	failed := make([]error, 0, len(numbers))
	for _, number := range numbers {
		failed = append(failed, d.Close(number))
	}

	time.AfterFunc(askingWait, func() {
		stack, err := d.tiler.StackOf(front)
		if err != nil {
			return
		}

		for _, number := range numbers {
			if slices.Contains(stack, number) {
				_ = d.Focus(number)

				return
			}
		}
	})

	return errors.Join(failed...)
}
