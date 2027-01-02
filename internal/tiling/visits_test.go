package tiling_test

import (
	"context"
	"testing"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// TestEngine_Pass_KeepsTheStateOfAReconnectedDisplay pins that a display macOS
// names anew when it connects again keeps the state of its spaces, and that a
// space the user made starts from null.
func TestEngine_Pass_KeepsTheStateOfAReconnectedDisplay(t *testing.T) {
	t.Parallel()

	const kept = `{"kept":true}`

	windows := func(numbers ...uint32) action.WindowsInfo {
		info := action.WindowsInfo{}
		for _, number := range numbers {
			info.Windows = append(info.Windows, action.WindowEntry{
				Number: number, PID: 10, App: "A", Frame: action.Frame{Width: 500, Height: 500},
			})
		}

		return info
	}

	for _, test := range []struct {
		name    string
		display uint32
		space   uint64
		spaces  []uint64
		windows []uint32
		want    string
	}{
		{"same space, new display", 8, 5000, []uint64{1, 5000}, []uint32{9}, kept},
		{"new space with the windows", 8, 6000, []uint64{1, 6000}, []uint32{1, 2, 4}, kept},
		{"same display, new space with the windows", 7, 6000, []uint64{1, 6000}, []uint32{1, 2, 3}, kept},
		{"new space with few of the windows", 8, 6000, []uint64{1, 6000}, []uint32{1}, noState},
		{"new space beside the old one", 7, 6000, []uint64{1, 5000, 6000}, []uint32{1, 2, 3}, noState},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			desktop := newDesktop()
			desktop.windows = windows(1, 2, 3)
			desktop.spaceIDs = map[uint32]uint64{7: 5000}

			engine := tiling.New(desktop, nil, nil)
			engine.Update(enabled(`jq -c '{frames: [], state: {kept: true}}'`), shell)

			err := engine.Pass(ctx, tiling.Event{Kind: created})
			if err != nil {
				t.Fatalf("Pass() error = %v", err)
			}

			desktop.displays[0].ID = test.display
			desktop.spaceIDs = map[uint32]uint64{test.display: test.space}
			desktop.allSpaces = test.spaces
			desktop.windows = windows(test.windows...)

			inputs, _, err := engine.Preview(ctx, tiling.Event{Kind: tiling.EventPreview})
			if err != nil {
				t.Fatalf("Preview() error = %v", err)
			}

			if got := string(inputs[0].State); got != test.want {
				t.Fatalf("state = %s, want %s", got, test.want)
			}
		})
	}
}
