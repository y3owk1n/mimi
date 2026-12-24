package action_test

import (
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
)

// TestExecutor_WindowChanges_ReportsTheLastChangeSinceATime pins what the
// tiling engine learns of the actions that set a window's frame. It hears only
// of a window that changed, and only when that was after the time it asks
// about.
func TestExecutor_WindowChanges_ReportsTheLastChangeSinceATime(t *testing.T) {
	t.Parallel()

	desktop := desktopWithDisplays()
	desktop.windows[0].number = 4242
	executor := action.NewExecutor(desktop)

	run := func(cmd action.Command) {
		t.Helper()

		err := executor.ExecuteCommand(cmd)
		if err != nil {
			t.Fatalf("ExecuteCommand(%s) error = %v, want nil", cmd.Name, err)
		}
	}

	wantChange := func(since time.Time, toDisplay bool) {
		t.Helper()

		got := executor.WindowChanges(since)
		if len(got) != 1 || got[0].Number != 4242 || got[0].ToDisplay != toDisplay {
			t.Errorf("changes = %+v, want window 4242 with ToDisplay %t", got, toDisplay)
		}
	}

	start := time.Now()

	run(displayCommandFor(t, "1"))

	if got := executor.WindowChanges(start); len(got) != 0 {
		t.Errorf("changes for a window already on the display = %+v, want none", got)
	}

	run(displayCommandFor(t, "2"))
	wantChange(start, true)

	run(resizeCommandFor(t, action.ResizeWindowArgs{Width: 400, WidthSet: true}))
	wantChange(start, false)

	if got := executor.WindowChanges(time.Now()); len(got) != 0 {
		t.Errorf("changes before the time asked about = %+v, want none", got)
	}
}
