//nolint:testpackage // tests reloadConfig, the daemon's unexported reload reporting
package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/paths"
	"github.com/y3owk1n/mimi/internal/shellexec"
	"github.com/y3owk1n/mimi/internal/systray"
)

// reloadReportMarker is a value only a user's config file would contain. It
// stands in for every user payload AGENTS.md keeps out of the log: the log
// may name settings.log_file, never what the user put in it.
const reloadReportMarker = "/tmp/mimi-user-payload-marker.log"

// The TOML keys the reload tests expect to be named back to them, spelled the
// way config.RestartOnlyChanges reports them.
const (
	keyLogFile        = "settings.log_file"
	keyLogLevel       = "settings.log_level"
	keyMaxHookWorkers = "settings.max_hook_workers"
	keyServicePath    = "settings.service_path"
)

const reloadReportBaseConfig = `[settings]
log_level = "info"
hook_shell = "/bin/sh"

[hooks]
on_window_focus = ["echo old"]
`

// newTestReloadConfig writes contents to a config file and builds a reloader
// running that config, returning the path, the reloader, the logger a reload
// reports through, and the entries it produces.
func newTestReloadConfig(
	t *testing.T,
	contents string,
) (string, *reloader, *zap.SugaredLogger, *observer.ObservedLogs) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.toml")

	writeReloadTestConfig(t, path, contents)

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("failed to load the starting config: %v", err)
	}

	cfgReloader, _ := newTestReloader(t, cfg)

	core, logs := observer.New(zapcore.DebugLevel)

	return path, cfgReloader, zap.New(core).Sugar(), logs
}

func writeReloadTestConfig(t *testing.T, path, contents string) {
	t.Helper()

	err := os.WriteFile(path, []byte(contents), 0o600)
	if err != nil {
		t.Fatalf("failed to write test config: %v", err)
	}
}

// entryText renders a log entry the way a reader sees it — message and
// fields together — so an assertion about what does or does not reach the log
// covers both.
func entryText(entry observer.LoggedEntry) string {
	var text strings.Builder

	text.WriteString(entry.Message)

	for _, field := range entry.Context {
		// A zap field carries its value in String or in Interface depending
		// on its type; both go in, so no value can hide from an assertion.
		fmt.Fprintf(&text, " %s=%v=%v", field.Key, field.String, field.Interface)
	}

	return text.String()
}

// discardReloadOutcome stands in for the tray's callback in tests that assert
// about the log rather than the outcome.
func discardReloadOutcome(systray.ReloadOutcome, string) {}

func TestReloadConfig_ReportsTheOutcome(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		contents    string
		wantLevel   zapcore.Level
		wantMessage string
		wantInEntry []string
		wantOutcome systray.ReloadOutcome
		wantHint    string
	}{
		{
			name:        "a config that does not parse",
			contents:    "[settings]\nnot valid toml [[[",
			wantLevel:   zapcore.WarnLevel,
			wantMessage: reloadFailedMessage,
			wantOutcome: systray.ReloadOutcomeFailed,
			wantHint:    "Line 2, run mimi config validate --config ",
		},
		{
			name:        "a config that parses but cannot be applied",
			contents:    "[[hooks.on_window_focus]]\nrun = \"echo new\"\ntitle = \"[\"\n",
			wantLevel:   zapcore.WarnLevel,
			wantMessage: reloadFailedMessage,
			wantOutcome: systray.ReloadOutcomeFailed,
			wantHint:    "Run mimi config validate --config ",
		},
		{
			name:        "only reloadable settings changed",
			contents:    "[settings]\nlog_level = \"info\"\nhook_shell = \"/bin/bash\"\n",
			wantLevel:   zapcore.InfoLevel,
			wantMessage: reloadedMessage,
			wantOutcome: systray.ReloadOutcomeApplied,
		},
		{
			name:        "a restart-only setting changed",
			contents:    "[settings]\nlog_level = \"debug\"\n",
			wantLevel:   zapcore.WarnLevel,
			wantMessage: reloadRestartRequiredMessage,
			wantInEntry: []string{keyLogLevel},
			wantOutcome: systray.ReloadOutcomeRestartRequired,
		},
		{
			name:        "several restart-only settings changed",
			contents:    "[settings]\nlog_level = \"debug\"\nmax_hook_workers = 8\n",
			wantLevel:   zapcore.WarnLevel,
			wantMessage: reloadRestartRequiredMessage,
			wantInEntry: []string{keyLogLevel, keyMaxHookWorkers},
			wantOutcome: systray.ReloadOutcomeRestartRequired,
		},
		{
			// A restart would not pick this up either, so the report names the
			// one thing that would
			// (docs/adr/0003-a-setting-the-daemon-never-reads-is-reinstall-only.md).
			name:        "a reinstall-only setting changed",
			contents:    "[settings]\nlog_level = \"info\"\nservice_path = \"/usr/bin:/bin\"\n",
			wantLevel:   zapcore.WarnLevel,
			wantMessage: reloadReinstallRequiredMessage,
			wantInEntry: []string{keyServicePath},
			wantOutcome: systray.ReloadOutcomeReinstallRequired,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			path, cfgReloader, logger, logs := newTestReloadConfig(t, reloadReportBaseConfig)

			writeReloadTestConfig(t, path, testCase.contents)

			var (
				reported []systray.ReloadOutcome
				hint     string
			)

			report := func(outcome systray.ReloadOutcome, text string) {
				reported, hint = append(reported, outcome), text
			}

			reloadConfig(path, cfgReloader, reloadTriggerSighup, report, logger)

			if len(reported) != 1 {
				t.Fatalf("reported %d outcomes, want 1: %v", len(reported), reported)
			}

			if reported[0] != testCase.wantOutcome {
				t.Errorf("reported outcome = %v, want %v", reported[0], testCase.wantOutcome)
			}

			if testCase.wantHint == "" && hint != "" ||
				!strings.HasPrefix(hint, testCase.wantHint) {
				t.Errorf("hint = %q, want %q", hint, testCase.wantHint)
			}

			entries := logs.All()
			if len(entries) != 1 {
				t.Fatalf("got %d log entries, want 1: %+v", len(entries), entries)
			}

			entry := entries[0]

			if entry.Message != testCase.wantMessage {
				t.Errorf("log message = %q, want %q", entry.Message, testCase.wantMessage)
			}

			if entry.Level != testCase.wantLevel {
				t.Errorf("log level = %v, want %v", entry.Level, testCase.wantLevel)
			}

			text := entryText(entry)

			if !strings.Contains(text, string(reloadTriggerSighup)) {
				t.Errorf("log entry %q does not name the trigger that fired the reload", text)
			}

			for _, want := range testCase.wantInEntry {
				if !strings.Contains(text, want) {
					t.Errorf("log entry %q does not name %q", text, want)
				}
			}
		})
	}
}

// TestReloadConfig_ReportsARestartAndAReinstallTogether covers the config that
// changes one of each. The two needs are different actions, so each gets its
// own line naming its own settings; the tray gets one outcome and it is the
// restart, the instruction that holds however the daemon was started, with the
// reinstall a line away in the log.
func TestReloadConfig_ReportsARestartAndAReinstallTogether(t *testing.T) {
	t.Parallel()

	path, cfgReloader, logger, logs := newTestReloadConfig(t, reloadReportBaseConfig)

	writeReloadTestConfig(
		t,
		path,
		"[settings]\nlog_level = \"debug\"\nservice_path = \"/usr/bin:/bin\"\n",
	)

	var reported []systray.ReloadOutcome

	report := func(outcome systray.ReloadOutcome, _ string) {
		reported = append(reported, outcome)
	}

	reloadConfig(path, cfgReloader, reloadTriggerSighup, report, logger)

	if len(reported) != 1 || reported[0] != systray.ReloadOutcomeRestartRequired {
		t.Errorf(
			"reported outcomes = %v, want [%v]",
			reported,
			systray.ReloadOutcomeRestartRequired,
		)
	}

	entries := logs.All()
	if len(entries) != 2 {
		t.Fatalf("got %d log entries, want 2: %+v", len(entries), entries)
	}

	restart, reinstall := entryText(entries[0]), entryText(entries[1])

	if entries[0].Message != reloadRestartRequiredMessage ||
		!strings.Contains(restart, keyLogLevel) {
		t.Errorf("first entry %q does not report the restart-only setting that changed", restart)
	}

	if entries[1].Message != reloadReinstallRequiredMessage ||
		!strings.Contains(reinstall, keyServicePath) {
		t.Errorf(
			"second entry %q does not report the reinstall-only setting that changed",
			reinstall,
		)
	}

	// The point of the fourth outcome: the user is told the command that
	// applies the change, not to restart something a restart will not fix.
	if !strings.Contains(reinstall, "mimi services install") {
		t.Errorf(
			"entry %q does not name the command that applies a reinstall-only change",
			reinstall,
		)
	}
}

// TestReloadConfig_KeepsUserConfigValuesOutOfTheLog pins AGENTS.md's rule on
// the one line this change adds: naming a restart-only setting means naming
// the setting, never the value the user gave it.
func TestReloadConfig_KeepsUserConfigValuesOutOfTheLog(t *testing.T) {
	t.Parallel()

	path, cfgReloader, logger, logs := newTestReloadConfig(t, reloadReportBaseConfig)

	writeReloadTestConfig(t, path, "[settings]\nlog_file = \""+reloadReportMarker+"\"\n")

	reloadConfig(path, cfgReloader, reloadTriggerFsnotify, discardReloadOutcome, logger)

	entries := logs.All()
	if len(entries) != 1 {
		t.Fatalf("got %d log entries, want 1: %+v", len(entries), entries)
	}

	text := entryText(entries[0])

	if !strings.Contains(text, keyLogFile) {
		t.Errorf("log entry %q does not name the restart-only setting that changed", text)
	}

	if strings.Contains(text, reloadReportMarker) {
		t.Errorf("log entry %q carries the user's config value", text)
	}
}

// TestReloadReporter_WithoutATrayReportsNowhere pins that the reload path does
// not depend on the tray existing. With [systray] enabled = false there is no
// component to hold an outcome, and a reload still has to report through
// something — so the reporter is a no-op rather than a nil the reload path
// would have to remember to check.
func TestReloadReporter_WithoutATrayReportsNowhere(t *testing.T) {
	t.Parallel()

	report := reloadReporter(nil)
	if report == nil {
		t.Fatal("reloadReporter(nil) = nil, want a callback the reload path can call")
	}

	report(systray.ReloadOutcomeApplied, "")
}

// TestReloadHint_NamesTheFileUnlessItIsTheDefault pins the command a failed
// reload points at, which has to check the file the daemon runs with.
func TestReloadHint_NamesTheFileUnlessItIsTheDefault(t *testing.T) {
	t.Parallel()

	relative, err := filepath.Abs("mimi.toml")
	if err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]string{
		paths.ExpandHome(config.DefaultConfigPath): "Line 386, run mimi config validate for the reason",
		"/etc/mimi.toml":    "Line 386, run mimi config validate --config /etc/mimi.toml for the reason",
		"/etc/my mimi.toml": "Line 386, run mimi config validate --config '/etc/my mimi.toml' for the reason",
		"mimi.toml":         "Line 386, run mimi config validate --config " + shellexec.Quote(relative) + " for the reason",
	} {
		if got := reloadHint(path, 386); got != want {
			t.Errorf("hint for %s = %q, want %q", path, got, want)
		}
	}
}
