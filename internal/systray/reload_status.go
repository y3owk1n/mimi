package systray

import (
	"fmt"
	"strings"
	"time"
)

// reloadStatusTimeFormat renders the local wall-clock time a reload happened.
// It is absolute on purpose: a relative "2 min ago" would need a timer ticking
// behind a label that is read only when someone opens the menu.
const reloadStatusTimeFormat = "15:04"

// ReloadOutcome is what a reload did, as the daemon that ran it saw it. The
// systray is told the outcome after the fact and holds it; it never learns of
// one by asking, and gains no route into the reload path from having it
// (docs/adr/0002-reload-is-signal-mediated.md).
type ReloadOutcome int

// The outcomes count from one so that the zero value is none of them: an
// outcome nobody set renders as unknown rather than as the success that
// happens to sort first.
const (
	// ReloadOutcomeApplied is a reload the daemon applied in full.
	ReloadOutcomeApplied ReloadOutcome = iota + 1
	// ReloadOutcomeRestartRequired is a reload the daemon applied as far as it
	// can: restart-only settings changed too, and those keep their old values
	// until the daemon is restarted. It is its own outcome rather than a
	// success because it is the case where the reload worked and the user's
	// change still did nothing.
	ReloadOutcomeRestartRequired
	// ReloadOutcomeReinstallRequired is a reload the daemon applied as far as
	// it can, where what it could not apply is a reinstall-only setting: one
	// baked into the launchd plist, which the daemon never reads and a restart
	// would not change either. It is separate from RestartRequired because the
	// two ask the user for different things, and telling someone to restart
	// when only `mimi services install` will do is exactly the confident wrong
	// instruction this reporting exists to avoid
	// (docs/adr/0003-a-setting-the-daemon-never-reads-is-reinstall-only.md).
	ReloadOutcomeReinstallRequired
	// ReloadOutcomeFailed is a reload the daemon did not apply at all; the
	// previous config is still running, entirely.
	ReloadOutcomeFailed
)

// reloadStatus is the last reload the daemon reported, if there was one.
type reloadStatus struct {
	outcome ReloadOutcome
	at      time.Time
	// line is where the config stops making sense, or 0.
	line int
}

// ReportReload records the outcome of the daemon's most recent reload and
// updates the menu to match. It is the systray's whole share of reloading:
// one call, one way, after the fact — every reload trigger reaches it, because
// the daemon reports from the single place all of them funnel through, so a
// reload from a file save or a signal shows up here just as a click does.
//
// It is safe to call before Cocoa has built the menu, which is the normal case
// for a reload that lands during startup: the outcome is held as state and
// OnReady renders it.
//
// line is the line of the config a failed reload stopped at, or 0.
func (c *Component) ReportReload(outcome ReloadOutcome, line int) {
	c.reloadMu.Lock()
	defer c.reloadMu.Unlock()

	// Under the lock, so the sign and the line tell of the same reload.
	c.setBadConfig(outcome == ReloadOutcomeFailed)

	c.lastReload = &reloadStatus{outcome: outcome, at: c.now(), line: line}
	c.showReloadLocked()
}

// showReloadLocked puts the last reload in its menu line, which is hidden until
// there is one. The caller holds reloadMu, from any goroutine.
func (c *Component) showReloadLocked() {
	if c.mReloadStatus == nil {
		return
	}

	c.mReloadStatus.SetHidden(c.lastReload == nil)

	if c.lastReload != nil {
		c.mReloadStatus.SetTitle(formatReloadStatus(*c.lastReload))
		c.mReloadStatus.SetSubtitle(formatReloadHint(*c.lastReload))
	}
}

// adoptReloadStatusItem takes ownership of the menu item that shows the reload
// status, giving it the outcome the component is already holding. Taking the
// item and rendering into it happen under one lock so that a reload landing
// while Cocoa builds the menu cannot slip between the two and leave the line
// showing an outcome older than the one recorded.
//
// The item is disabled because it is a label: it reports what a reload did and
// offers no way to ask for another one.
func (c *Component) adoptReloadStatusItem(item *MenuItem) {
	c.reloadMu.Lock()
	defer c.reloadMu.Unlock()

	c.mReloadStatus = item

	item.Disable()
	c.showReloadLocked()
}

// formatReloadStatus renders a reload status for the menu.
//
// Nothing from the user's config file can reach these lines: the outcome is
// four values, a clock reading and a line number, so no setting name, no
// setting value and no error text has a way in.
func formatReloadStatus(status reloadStatus) string {
	when := status.at.Format(reloadStatusTimeFormat)

	switch status.outcome {
	case ReloadOutcomeApplied:
		return "Reloaded " + when
	case ReloadOutcomeRestartRequired:
		return "Reloaded " + when + " — restart required"
	case ReloadOutcomeReinstallRequired:
		// Named as the command to run, not as "reinstall required": a
		// reinstall of what is the question a user would be left with, and
		// this is a label they cannot click for more.
		return "Reloaded " + when + " — run mimi services install"
	case ReloadOutcomeFailed:
		return "Reload failed " + when
	default:
		// An outcome nobody set, or one added without a line of its own.
		// Honest rather than claiming a success it knows nothing about.
		return "Reload reported " + when + " — unknown outcome"
	}
}

// formatReloadHint says where a failed reload stopped and what gives the reason,
// under its line in the menu.
func formatReloadHint(status reloadStatus) string {
	const reason = "run mimi config validate for the reason"

	switch {
	case status.outcome != ReloadOutcomeFailed:
		return ""
	case status.line == 0:
		return strings.ToUpper(reason[:1]) + reason[1:]
	default:
		return fmt.Sprintf("Line %d, %s", status.line, reason)
	}
}
