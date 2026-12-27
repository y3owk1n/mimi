//nolint:testpackage // pins the last-reload status, an unexported seam of the tray component
package systray

import (
	"context"
	"testing"
	"time"
)

// The clock readings the tests render. Fixed, because the status line is
// absolute local time and a test that waited for a real one would be pinning
// nothing.
const (
	testReloadHour   = 14
	testReloadMinute = 32
)

// fixedClock reads a fixed wall-clock time, standing in for time.Now. The
// zone is pinned rather than local because what these tests assert is the
// rendered reading of whatever clock the component was given; the daemon's own
// clock is the local one, and it is time.Now that supplies it.
func fixedClock(hour, minute int) func() time.Time {
	return func() time.Time {
		return time.Date(2026, time.August, 15, hour, minute, 0, 0, time.UTC)
	}
}

// newStatusTestComponent builds a component with a fixed clock and no menu —
// the state the daemon's callback finds during startup, before Cocoa is ready.
func newStatusTestComponent(t *testing.T) *Component {
	t.Helper()

	requestReload := func(context.Context, string) error { return nil }

	component := NewComponent("v0", "config.toml", requestReload, func() {}, false, nil)
	component.now = fixedClock(testReloadHour, testReloadMinute)

	t.Cleanup(component.Close)

	return component
}

// newStatusTestItem stands in for the item OnReady adds. Its id matches no
// item in Cocoa's menu, so titling and disabling it change only the Go-side
// copy a test reads.
func newStatusTestItem() *MenuItem {
	return &MenuItem{ClickedCh: make(chan struct{}, 1)}
}

// TestFormatReloadStatus_RendersEveryOutcome pins the line the menu shows for
// each reload outcome. The four outcomes must stay distinguishable at a
// glance: a reload that left restart-only settings unapplied worked and still
// did not do what the user asked, so rendering it as a plain success would be
// the same lie the reload menu item stopped telling
// (docs/adr/0002-reload-is-signal-mediated.md). A reinstall-only setting is
// distinct again: restarting the daemon would not pick it up either, so the
// line names the command that does
// (docs/adr/0003-a-setting-the-daemon-never-reads-is-reinstall-only.md).
//
// The time is absolute and local. A relative "2 min ago" would need a timer
// ticking behind a label read only when someone opens the menu.
func TestFormatReloadStatus_RendersEveryOutcome(t *testing.T) {
	t.Parallel()

	reloadedAt := fixedClock(testReloadHour, testReloadMinute)()

	tests := []struct {
		name   string
		status reloadStatus
		want   string
	}{
		{
			name:   "the reload applied cleanly",
			status: reloadStatus{outcome: ReloadOutcomeApplied, at: reloadedAt},
			want:   "Reloaded 14:32",
		},
		{
			name:   "the reload left restart-only settings unapplied",
			status: reloadStatus{outcome: ReloadOutcomeRestartRequired, at: reloadedAt},
			want:   "Reloaded 14:32 — restart required",
		},
		{
			name:   "the reload left reinstall-only settings unapplied",
			status: reloadStatus{outcome: ReloadOutcomeReinstallRequired, at: reloadedAt},
			want:   "Reloaded 14:32 — run mimi services install",
		},
		{
			name:   "the reload failed",
			status: reloadStatus{outcome: ReloadOutcomeFailed, at: reloadedAt},
			want:   "Reload failed 14:32",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := formatReloadStatus(testCase.status)
			if got != testCase.want {
				t.Errorf("formatReloadStatus() = %q, want %q", got, testCase.want)
			}
		})
	}
}

// TestComponent_ReportReload_UpdatesAMenuThatAlreadyExists pins the ordinary
// case: the menu is up, and a reload from any trigger — a file save or a
// signal, not only a click on the menu item — rewrites the status line, with
// the time it happened.
func TestComponent_ReportReload_UpdatesAMenuThatAlreadyExists(t *testing.T) {
	t.Parallel()

	component := newStatusTestComponent(t)
	item := newStatusTestItem()

	component.adoptReloadStatusItem(item)

	if !item.Hidden() {
		t.Error("the menu has a line for a reload that has not happened")
	}

	component.ReportReload(ReloadOutcomeRestartRequired, 0)

	if item.Hidden() {
		t.Error("the menu hides how the reload went")
	}

	got := item.Title()
	if got != "Reloaded 14:32 — restart required" {
		t.Errorf("status item title = %q, want %q", got, "Reloaded 14:32 — restart required")
	}
}

// TestComponent_ReportReload_IsRenderedWhenTheMenuIsBuiltLater pins that a
// reload landing before the menu exists is not lost. The daemon's core starts
// after the component is built but before Cocoa calls OnReady, so the first
// reload can be reported into a component that has no menu items at all; the
// component holds the outcome and renders it when it is handed the item.
func TestComponent_ReportReload_IsRenderedWhenTheMenuIsBuiltLater(t *testing.T) {
	t.Parallel()

	component := newStatusTestComponent(t)

	component.ReportReload(ReloadOutcomeFailed, 0)

	item := newStatusTestItem()
	component.adoptReloadStatusItem(item)

	got := item.Title()
	if got != "Reload failed 14:32" {
		t.Errorf("status item title = %q, want %q", got, "Reload failed 14:32")
	}
}

// TestComponent_AdoptReloadStatusItem_DisablesTheLine pins that the status is a
// label and not a second way to ask for a reload. The systray reaches the
// reload path through exactly one item, and that item signals
// (docs/adr/0002-reload-is-signal-mediated.md).
func TestComponent_AdoptReloadStatusItem_DisablesTheLine(t *testing.T) {
	t.Parallel()

	component := newStatusTestComponent(t)
	item := newStatusTestItem()

	component.adoptReloadStatusItem(item)

	if !item.Disabled() {
		t.Error("status item is enabled, want disabled — it is a label, not a command")
	}
}

// TestComponent_ReportReload_WarnsUntilAConfigLoads pins the sign beside the
// menu bar title. A failed reload adds it, with or without a menu yet, any
// reload that works takes it away, and a broken layout keeps it.
func TestComponent_ReportReload_WarnsUntilAConfigLoads(t *testing.T) {
	t.Parallel()

	const (
		plain     = "Mimi"
		badConfig = "Mimi, the config has an error"
		badLayout = "Mimi, the layout is not working"
	)

	for _, works := range []ReloadOutcome{
		ReloadOutcomeApplied, ReloadOutcomeRestartRequired, ReloadOutcomeReinstallRequired,
	} {
		component := newStatusTestComponent(t)

		check := func(when string, warns bool, tooltip string) {
			t.Helper()

			if component.warns() != warns || component.tooltip() != tooltip {
				t.Errorf("%s: warns %t with %q, want %t with %q",
					when, component.warns(), component.tooltip(), warns, tooltip)
			}
		}

		component.ReportReload(ReloadOutcomeFailed, 0)
		check("failed before the menu", true, badConfig)

		component.adoptReloadStatusItem(newStatusTestItem())
		check("failed, with a menu", true, badConfig)

		component.ReportReload(works, 0)
		check("a reload that worked", false, plain)

		component.setBroken(true)
		component.ReportReload(ReloadOutcomeFailed, 0)
		check("failed, with a broken layout", true, badConfig)

		component.ReportReload(works, 0)
		check("a reload that worked, with a broken layout", true, badLayout)
	}
}

// TestComponent_ReportReload_SaysWhereAFailedOneStopped pins the hint under the
// line: where to look and which command says why, and nothing once a reload
// works.
func TestComponent_ReportReload_SaysWhereAFailedOneStopped(t *testing.T) {
	t.Parallel()

	component := newStatusTestComponent(t)
	item := newStatusTestItem()
	component.adoptReloadStatusItem(item)

	for _, step := range []struct {
		outcome ReloadOutcome
		line    int
		want    string
	}{
		{ReloadOutcomeFailed, 386, "Line 386, run mimi config validate for the reason"},
		{ReloadOutcomeFailed, 0, "Run mimi config validate for the reason"},
		{ReloadOutcomeApplied, 0, ""},
	} {
		component.ReportReload(step.outcome, step.line)

		if got := item.Subtitle(); got != step.want {
			t.Errorf("hint for outcome %d at line %d = %q, want %q",
				step.outcome, step.line, got, step.want)
		}
	}
}
