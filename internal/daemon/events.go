package daemon

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/events"
	"github.com/y3owk1n/mimi/internal/ipc"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// tilingEvent is the event for a change of whether mimi tiles, carrying the
// mode now in effect as mimi_TILING.
func tilingEvent(mode tiling.Mode) events.Event {
	return events.Event{
		ID:    uuid.NewString(),
		Kind:  events.TilingChanged,
		At:    time.Now(),
		Extra: map[string]string{"tiling": string(mode)},
	}
}

// eventStreamBufSize is how many events a slow client may fall behind by
// before the bus drops the rest for it.
const eventStreamBufSize = 64

// hookableKinds is the events a client may subscribe to: every kind a hook
// can bind, and none of the daemon's internal ones.
//
//nolint:gochecknoglobals // a fixed set
var hookableKinds = func() map[events.EventKind]bool {
	kinds := make(map[events.EventKind]bool, len(events.AllKinds))
	for _, kind := range events.AllKinds {
		kinds[kind] = true
	}

	return kinds
}()

// eventStream answers the events request: every hookable event the bus
// publishes, as it happens, until the client hangs up. listen turns on the
// observers behind every kind for as long as the client is connected.
func eventStream(bus *events.Bus, listen func() func()) ipc.StreamHandler {
	return func(ctx context.Context, _ action.Command, send func(v any) error) error {
		defer listen()()

		sub := bus.SubscribeNamed(
			"event stream",
			eventStreamBufSize,
			func(kind events.EventKind) bool {
				return hookableKinds[kind]
			},
		)
		defer bus.Unsubscribe(sub)

		for {
			select {
			case <-ctx.Done():
				return nil
			case evt, ok := <-sub:
				if !ok {
					return nil
				}

				err := send(evt)
				if err != nil {
					return err
				}
			}
		}
	}
}
