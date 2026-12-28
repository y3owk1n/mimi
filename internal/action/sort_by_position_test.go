//nolint:testpackage // tests sortByPosition, an unexported function
package action

import (
	"testing"

	"github.com/y3owk1n/mimi/internal/geometry"
)

// TestSortByPosition_KeepsItsOrderInOnePlace pins that windows of one
// application with the same frame sort the same whichever is in front. A cycle
// brings each window it visits to the front, and would never reach the third
// of them if that changed the order.
func TestSortByPosition_KeepsItsOrderInOnePlace(t *testing.T) {
	t.Parallel()

	for _, listed := range [][]uint32{{11, 12, 13}, {12, 11, 13}, {13, 12, 11}} {
		windows := make([]Window, 0, len(listed))
		for order, number := range listed {
			windows = append(windows, Window{PID: 1, Number: number, Order: order})
		}

		sortByPosition(windows, map[uint32]geometry.Rect{})

		for index, want := range []uint32{11, 12, 13} {
			if windows[index].Number != want {
				t.Errorf("listed as %v: window %d is %d, want %d",
					listed, index, windows[index].Number, want)
			}
		}
	}
}
