package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/y3owk1n/mimi/internal/config"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/service"
)

// Status is how a check came out.
type Status int

const (
	// Pass is a check that found nothing wrong.
	Pass Status = iota
	// Warn is a check that found something the user may want, but nothing
	// that stops mimi working.
	Warn
	// Fail is a check that found why something does not work.
	Fail
	// Skip is a check with nothing to check: no daemon to reach, no service
	// installed.
	Skip
)

// MarshalText is the status as the report prints it, in lower case.
func (s Status) MarshalText() ([]byte, error) {
	return []byte(strings.ToLower(s.String())), nil
}

func (s Status) String() string {
	switch s {
	case Pass:
		return "ok"
	case Warn:
		return "warn"
	case Fail:
		return "FAIL"
	case Skip:
		return "skip"
	default:
		return "?"
	}
}

// Check is one line of the report: what was checked, how it came out, what
// was found, and for anything but a pass, what to do about it.
type Check struct {
	Name   string `json:"name"`
	Status Status `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

// The names of the checks, as the report prints them.
const (
	checkConfig        = "config"
	checkAccessibility = "accessibility"
	checkDaemonAccess  = "daemon accessibility"
	checkDaemon        = "daemon"
	checkSocket        = "socket"
	checkDaemonBuild   = "daemon build"
	checkService       = "service"
	checkHookCommands  = "hook commands"
	checkLogFile       = "log file"
	checkSpaceSwitch   = "space switch"
	checkLayout        = "layout"
)

// minNameWidth is the least width of the column of check names.
const minNameWidth = 14

// noConfig is what a check that needs the config says when it did not load.
const noConfig = "no config"

// Facts is everything Assess judges, gathered by the command.
type Facts struct {
	ConfigPath string
	Config     *config.Config
	// ConfigErr is what config.Load returned.
	ConfigErr error

	Accessibility bool

	// PIDPath and SocketPath are the runtime paths the config names, expanded.
	PIDPath    string
	SocketPath string
	// PID is the pid file's contents. PIDFound reports whether there was one.
	PID      int
	PIDFound bool
	// Alive reports whether the process with PID is a running mimi.
	Alive         bool
	SocketPresent bool

	// CLIVersion is this build, and DaemonVersion the one the daemon
	// reported over the socket. ProbeErr is why it reported none: the
	// daemon refused the request as another build, or did not know it.
	CLIVersion    string
	DaemonVersion string
	// DaemonAccessibility is whether the daemon holds Accessibility, nil when
	// no daemon answered or one too old to say.
	DaemonAccessibility *bool
	ProbeErr            error

	Service service.Status
	// ForeignAgent is the launchd job running the daemon when it is not
	// mimi's own service, "" when there is none.
	ForeignAgent string
	// MissingCommands is what MissingHookCommands found for the PATH the
	// installed service runs hooks with.
	MissingCommands []string

	// LogFile is settings.log_file, "" when unset. LogDirWritable reports
	// whether mimi can write in its directory.
	LogFile        string
	LogDirWritable bool

	// Layouts is every layout command the config names, run on the sample
	// inputs.
	Layouts []LayoutRun

	// SwipeAugmented is which dock swipe encoding a space switch is sent
	// with, and SwipeOverride the MIMI_FORCE_DOCK_SWIPE_AUGMENTATION value
	// forcing it, "" when unset.
	SwipeAugmented bool
	SwipeOverride  string
	// SwipeGestureOff reports whether macOS drops the swipe because Swipe
	// between full-screen applications is off in Trackpad settings.
	SwipeGestureOff bool

	// No check judges the fields below. Report prints them.

	CLICommit string
	// MacOS is the version and build of macOS.
	MacOS string
	// Features is what the daemon has on, "" when no daemon said.
	Features string
	// Home is the home directory, which Report writes as ~.
	Home string
}

// Assess judges the facts, one check per line of docs/TROUBLESHOOTING.md a
// program can walk for the user.
func Assess(facts Facts) []Check {
	checks := []Check{
		configCheck(facts),
		accessibilityCheck(facts),
		daemonCheck(facts),
		daemonAccessibilityCheck(facts),
		socketCheck(facts),
		daemonBuildCheck(facts),
		serviceCheck(facts),
		hookCommandsCheck(facts),
		logCheck(facts),
	}

	checks = append(checks, layoutChecks(facts)...)

	return append(checks, swipeCheck(facts))
}

func configCheck(facts Facts) Check {
	check := Check{Name: checkConfig, Detail: facts.ConfigPath}

	switch {
	case facts.ConfigErr != nil:
		check.Status = Fail
		check.Detail = facts.ConfigErr.Error()
		check.Fix = "fix the config, then run mimi config validate"
	case len(facts.Config.UnknownHookKeys) > 0:
		check.Status = Warn
		check.Detail = "unknown hook kinds: " + strings.Join(facts.Config.UnknownHookKeys, ", ")
		check.Fix = "run mimi config validate for the recognized kinds"
	case len(facts.Config.UnknownKeys) > 0:
		check.Status = Warn
		check.Detail = "unrecognized settings: " + strings.Join(facts.Config.UnknownKeys, ", ")
		check.Fix = "fix or remove them, then run mimi config validate"
	}

	return check
}

func accessibilityCheck(facts Facts) Check {
	if facts.Accessibility {
		return Check{Name: checkAccessibility, Detail: "granted"}
	}

	return Check{
		Name:   checkAccessibility,
		Status: Fail,
		Detail: "not granted",
		Fix:    "System Settings > Privacy & Security > Accessibility, or System & App Protection Override on macOS 27.3. Enable the mimi binary you run, then restart it. On 27.3 pick Override System Protections, not Choose Apps",
	}
}

// daemonAccessibilityCheck judges the daemon's own grant, which is what hooks,
// tiling and borders run under. macOS grants Accessibility per binary, so a
// terminal that has it says nothing about the daemon, and an upgrade that
// replaces the daemon's binary can leave the daemon without the grant.
func daemonAccessibilityCheck(facts Facts) Check {
	switch {
	case facts.DaemonAccessibility == nil && facts.DaemonVersion != "":
		return Check{
			Name:   checkDaemonAccess,
			Status: Skip,
			Detail: "this daemon build does not report it",
		}
	case facts.DaemonAccessibility == nil:
		return Check{Name: checkDaemonAccess, Status: Skip, Detail: "no daemon to ask"}
	case *facts.DaemonAccessibility:
		return Check{Name: checkDaemonAccess, Detail: "granted"}
	default:
		return Check{
			Name:   checkDaemonAccess,
			Status: Fail,
			Detail: "not granted, so hooks, tiling and borders do nothing",
			Fix:    "System Settings > Privacy & Security > Accessibility, or System & App Protection Override on macOS 27.3. Remove the mimi binary the daemon runs and add it again, then restart the daemon. On 27.3 pick Override System Protections, not Choose Apps",
		}
	}
}

func daemonCheck(facts Facts) Check {
	switch {
	case !facts.PIDFound:
		return Check{
			Name:   checkDaemon,
			Status: Warn,
			Detail: "not running",
			Fix:    "mimi start, or mimi services install to run it at login",
		}
	case !facts.Alive:
		return Check{
			Name:   checkDaemon,
			Status: Fail,
			Detail: fmt.Sprintf("stale PID file at %s (pid %d is gone)", facts.PIDPath, facts.PID),
			Fix:    "mimi start overwrites it",
		}
	default:
		return Check{Name: checkDaemon, Detail: fmt.Sprintf("running (pid %d)", facts.PID)}
	}
}

func socketCheck(facts Facts) Check {
	running := facts.PIDFound && facts.Alive

	switch {
	case !running:
		return Check{Name: checkSocket, Status: Skip, Detail: "no daemon to reach"}
	case !facts.SocketPresent:
		return Check{
			Name:   checkSocket,
			Status: Fail,
			Detail: "daemon running but no socket at " + facts.SocketPath,
			Fix:    "allow Accessibility if mimi shows an alert asking for it, since the daemon waits for that. Without an alert, the CLI and the daemon may read different configs, so run both with the same --config",
		}
	default:
		return Check{Name: checkSocket, Detail: facts.SocketPath}
	}
}

func daemonBuildCheck(facts Facts) Check {
	fix := "restart the daemon so it runs this build: mimi stop && mimi start, or mimi services restart"

	switch {
	case !facts.PIDFound || !facts.Alive || !facts.SocketPresent:
		return Check{Name: checkDaemonBuild, Status: Skip, Detail: "no daemon to ask"}
	case derrors.IsCode(facts.ProbeErr, derrors.CodeInvalidInput):
		return Check{
			Name:   checkDaemonBuild,
			Status: Fail,
			Detail: "another build than this CLI, one that predates the status request",
			Fix:    fix,
		}
	case facts.ProbeErr != nil:
		return Check{
			Name:   checkDaemonBuild,
			Status: Fail,
			Detail: "another build than this CLI, " + derrors.Message(facts.ProbeErr),
			Fix:    fix,
		}
	case facts.DaemonVersion != facts.CLIVersion:
		return Check{
			Name:   checkDaemonBuild,
			Status: Fail,
			Detail: fmt.Sprintf(
				"daemon is %s, this CLI is %s",
				facts.DaemonVersion,
				facts.CLIVersion,
			),
			Fix: fix,
		}
	default:
		return Check{Name: checkDaemonBuild, Detail: facts.DaemonVersion + ", same as this CLI"}
	}
}

func serviceCheck(facts Facts) Check {
	status := facts.Service

	if status.State == service.LoadStateNotLoaded {
		detail := "not installed"
		if status.Installed {
			detail = "stopped"
		}

		if facts.ForeignAgent != "" {
			detail += ", the daemon runs under launchd agent " + facts.ForeignAgent
		}

		return Check{Name: checkService, Status: Skip, Detail: detail}
	}

	if status.State == service.LoadStateUnknown {
		return Check{Name: checkService, Status: Skip, Detail: "launchctl could not be asked"}
	}

	if status.PID.Known {
		return Check{
			Name:   checkService,
			Detail: fmt.Sprintf("loaded and running (pid %d)", status.PID.Value),
		}
	}

	check := Check{Name: checkService, Status: Fail, Detail: "loaded but not running"}

	if status.LastExitStatus.Known {
		check.Detail = fmt.Sprintf(
			"loaded but not running, last exit status %d",
			status.LastExitStatus.Value,
		)
	}

	if status.CapturedStderr.Path != "" {
		check.Fix = "read " + status.CapturedStderr.Path
	} else {
		check.Fix = "mimi services status"
	}

	return check
}

func hookCommandsCheck(facts Facts) Check {
	if facts.Config == nil {
		return Check{Name: checkHookCommands, Status: Skip, Detail: noConfig}
	}

	if len(facts.MissingCommands) == 0 {
		return Check{Name: checkHookCommands, Detail: "every command is on the service PATH"}
	}

	return Check{
		Name:   checkHookCommands,
		Status: Warn,
		Detail: "not on the service PATH: " + strings.Join(facts.MissingCommands, ", "),
		Fix:    "set settings.service_path and run mimi services install, or call the command by absolute path",
	}
}

func logCheck(facts Facts) Check {
	switch {
	case facts.Config == nil:
		return Check{Name: checkLogFile, Status: Skip, Detail: noConfig}
	case facts.LogFile == "":
		return Check{
			Name:   checkLogFile,
			Status: Skip,
			Detail: "not set, the daemon logs to its console only",
		}
	case !facts.LogDirWritable:
		return Check{
			Name:   checkLogFile,
			Status: Fail,
			Detail: "cannot write in " + filepath.Dir(facts.LogFile),
			Fix:    "create the directory or point settings.log_file elsewhere",
		}
	default:
		return Check{Name: checkLogFile, Detail: facts.LogFile}
	}
}

// layoutChecks is one check per layout command, or one skip when the config
// names none.
func layoutChecks(facts Facts) []Check {
	if facts.Config == nil {
		return []Check{{Name: checkLayout, Status: Skip, Detail: noConfig}}
	}

	if len(facts.Layouts) == 0 {
		return []Check{{Name: checkLayout, Status: Skip, Detail: "tiling.layout is not set"}}
	}

	checks := make([]Check, 0, len(facts.Layouts))
	for _, run := range facts.Layouts {
		checks = append(checks, layoutCheck(run))
	}

	return checks
}

func layoutCheck(run LayoutRun) Check {
	switch {
	case run.Err != nil:
		return Check{
			Name:   checkLayout,
			Status: Fail,
			Detail: fmt.Sprintf(
				"%s: with %d window(s), %s",
				run.Command,
				run.Windows,
				derrors.Message(run.Err),
			),
			Fix: "run it by hand with mimi tiling preview --input | jq -c '.[0]' | " + run.Command,
		}
	case run.Empty:
		return Check{
			Name:   checkLayout,
			Status: Warn,
			Detail: run.Command + ": printed nothing, which the daemon reads as no frames",
			Fix:    "print {\"frames\": [...], \"state\": null} even when there is nothing to move",
		}
	case run.Frames == 0:
		return Check{
			Name:   checkLayout,
			Status: Warn,
			Detail: fmt.Sprintf("%s: no frames for %d window(s)", run.Command, run.Windows),
			Fix:    "give every window a frame on a preview event",
		}
	default:
		return Check{
			Name: checkLayout,
			Detail: fmt.Sprintf(
				"%s: %d frames for %d windows",
				run.Command,
				run.Frames,
				run.Windows,
			),
		}
	}
}

func swipeCheck(facts Facts) Check {
	detail := "pre-macOS 27 encoding"
	if facts.SwipeAugmented {
		detail = "macOS 27 encoding"
	}

	if facts.SwipeOverride != "" {
		detail += ", forced by MIMI_FORCE_DOCK_SWIPE_AUGMENTATION=" + facts.SwipeOverride
	}

	if facts.SwipeGestureOff {
		return Check{
			Name:   checkSpaceSwitch,
			Status: Fail,
			Detail: detail + ", but macOS drops the swipe while Swipe between full-screen applications is off",
			Fix:    "turn on Swipe between full-screen applications in System Settings > Trackpad > More Gestures",
		}
	}

	return Check{Name: checkSpaceSwitch, Detail: detail}
}

// MissingHookCommands is every command a hook's run line starts with that
// the service PATH does not hold, once each, in config order. A run line
// that starts with a path, a shell keyword, a builtin, or a variable
// assignment names no command to look for.
func MissingHookCommands(cfg *config.Config, pathList string) []string {
	dirs := filepath.SplitList(pathList)

	var missing []string

	seen := map[string]bool{}

	for _, kind := range config.HookKinds {
		for _, entry := range *kind.Entries(&cfg.Hooks) {
			name := leadingCommand(entry.Run)
			if name == "" || seen[name] {
				continue
			}

			seen[name] = true

			if !onPath(name, dirs) {
				missing = append(missing, name)
			}
		}
	}

	return missing
}

// shellWords is what a run line may start with without naming a command.
//
//nolint:gochecknoglobals // a fixed table
var shellWords = map[string]bool{
	"if": true, "then": true, "for": true, "while": true, "case": true, "do": true,
	"cd": true, "export": true, "exec": true, "eval": true, "set": true, "test": true,
	"echo": true, "printf": true, "true": true, "false": true, "exit": true, "[": true,
	"{": true, "(": true, ".": true, "source": true,
}

func leadingCommand(run string) string {
	for word := range strings.FieldsSeq(run) {
		if strings.Contains(word, "=") && !strings.HasPrefix(word, "=") {
			continue
		}

		if strings.Contains(word, "/") || shellWords[word] {
			return ""
		}

		return word
	}

	return ""
}

func onPath(name string, dirs []string) bool {
	for _, dir := range dirs {
		info, err := os.Stat(filepath.Join(dir, name))
		if err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return true
		}
	}

	return false
}

// Format renders the checks as the report mimi doctor prints.
func Format(checks []Check) string {
	var out strings.Builder

	width := minNameWidth
	for _, check := range checks {
		width = max(width, len(check.Name))
	}

	for _, check := range checks {
		fmt.Fprintf(&out, "%-5s %-*s %s\n", check.Status, width, check.Name, check.Detail)

		if check.Fix != "" {
			fmt.Fprintf(&out, "      fix: %s\n", check.Fix)
		}
	}

	return out.String()
}

// Report renders the checks as Markdown for a GitHub issue. The user posts it in
// public, so it leaves out the home directory, which has their name.
func Report(facts Facts, checks []Check) string {
	features := facts.Features
	if features == "" {
		features = "unknown, the daemon did not say"
	}

	report := fmt.Sprintf(
		"- mimi: %s (%s)\n- macOS: %s\n- Features: %s\n\n```text\n%s```\n",
		facts.CLIVersion,
		facts.CLICommit,
		facts.MacOS,
		features,
		Format(checks),
	)

	if facts.Home == "" {
		return report
	}

	return strings.ReplaceAll(report, facts.Home, "~")
}

// Failed reports whether any check failed.
func Failed(checks []Check) bool {
	for _, check := range checks {
		if check.Status == Fail {
			return true
		}
	}

	return false
}
