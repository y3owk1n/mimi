//nolint:testpackage // watchGrant is unexported, and the alert it closes needs a screen
package permissions

import (
	"sync/atomic"
	"testing"
	"time"
)

const watchEvery = time.Millisecond

// TestWatchGrant_ClosesTheAlertOnceTheUserAllowsMimi pins that mimi goes on by
// itself, and once, however many looks that takes.
func TestWatchGrant_ClosesTheAlertOnceTheUserAllowsMimi(t *testing.T) {
	t.Parallel()

	var looks, told atomic.Int32

	watchGrant(
		make(chan struct{}),
		watchEvery,
		func() bool { return looks.Add(1) == 3 },
		func() { told.Add(1) },
	)

	if looks.Load() != 3 || told.Load() != 1 {
		t.Fatalf("told %d times after %d looks, want once after 3", told.Load(), looks.Load())
	}
}

// TestWatchGrant_StaysQuietAfterQuit pins that a look still running as the user
// quits does not start mimi after all.
func TestWatchGrant_StaysQuietAfterQuit(t *testing.T) {
	t.Parallel()

	closed := make(chan struct{})

	watchGrant(
		closed,
		watchEvery,
		func() bool {
			close(closed)

			return true
		},
		func() { t.Error("mimi was told to go on after the user quit") },
	)
}
