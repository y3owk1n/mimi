package action_test

import (
	"testing"

	"github.com/y3owk1n/mimi/internal/action"
)

// TestExecutor_ToggleApp pins toggle_app: it hides the application in front, and
// brings any other one to every space and to the front with no space switch.
func TestExecutor_ToggleApp(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name       string
		focused    int
		wantHidden int
		wantShown  int
	}{
		{name: "another application is in front", focused: 0, wantShown: appPID},
		{name: "no window is in front", focused: -1, wantShown: appPID},
		{name: "it is in front", focused: 1, wantHidden: appPID},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			desktop := desktopWithApp(test.focused)

			err := action.NewExecutor(desktop).ToggleApp(appQuery)
			if err != nil {
				t.Fatalf("ToggleApp() error = %v", err)
			}

			if desktop.hiddenApp != test.wantHidden {
				t.Errorf("hidden = %d, want %d", desktop.hiddenApp, test.wantHidden)
			}

			if desktop.everySpaceApp != test.wantShown || desktop.reopenedApp != test.wantShown {
				t.Errorf("on every space = %d and shown = %d, want %d",
					desktop.everySpaceApp, desktop.reopenedApp, test.wantShown)
			}

			if desktop.activeSpace != 1 {
				t.Errorf("space = %d, want 1", desktop.activeSpace)
			}
		})
	}
}
