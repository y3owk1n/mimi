//nolint:testpackage
package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/y3owk1n/mimi/internal/service"
)

// TestCLIState_PlistSettings covers what `mimi services install` hands the
// plist renderer: settings.log_file, which decides whether the installed
// service captures stdout beside the log file or in /tmp (issue #99), and
// settings.service_path, which is the PATH that service runs its hooks with
// (issue #156). Either is "" whenever there is none to hand over, and both are
// when the config cannot be read at all.
func TestCLIState_PlistSettings(t *testing.T) {
	tests := []struct {
		name string
		// body is the config to write; an empty body means write no config
		// file at all, so config.Load fails.
		body            string
		wantLogFile     string
		wantServicePath string
	}{
		{
			name: "both set",
			body: fmt.Sprintf(
				"[settings]\nlog_file = %q\nservice_path = %q\n",
				"/Users/test/.local/state/mimi/mimi.log",
				"/Users/test/.local/bin:/usr/bin",
			),
			wantLogFile:     "/Users/test/.local/state/mimi/mimi.log",
			wantServicePath: "/Users/test/.local/bin:/usr/bin",
		},
		{
			name:            "both unset",
			body:            "[settings]\nlog_level = \"debug\"\n",
			wantLogFile:     "",
			wantServicePath: "",
		},
		{
			name:            "config unreadable",
			body:            "",
			wantLogFile:     "",
			wantServicePath: "",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.toml")
			if testCase.body != "" {
				writeConfigFile(t, configPath, testCase.body)
			}

			state := &cliState{configPath: configPath}

			logFile, servicePath := state.plistSettings()
			if logFile != testCase.wantLogFile {
				t.Errorf("plistSettings() log file = %q, want %q", logFile, testCase.wantLogFile)
			}

			if servicePath != testCase.wantServicePath {
				t.Errorf(
					"plistSettings() service path = %q, want %q",
					servicePath,
					testCase.wantServicePath,
				)
			}
		})
	}
}

// TestFormatInstallOutcome pins that each of the three things `mimi services
// install` can do gets its own line. They are distinguishable on purpose: a
// replace and a no-op both exit 0, and only the wording separates a service
// that was just brought in line with the config from one that never needed it.
func TestFormatInstallOutcome(t *testing.T) {
	tests := []struct {
		name    string
		outcome service.InstallOutcome
		want    string
	}{
		{
			name:    "installed",
			outcome: service.InstallOutcomeInstalled,
			want:    "Service installed and loaded successfully",
		},
		{
			name:    "replaced",
			outcome: service.InstallOutcomeReplaced,
			want:    "Service plist updated and service reloaded",
		},
		{
			name:    "unchanged",
			outcome: service.InstallOutcomeUnchanged,
			want:    "Service already up to date",
		},
		{
			name:    "an outcome with no line of its own",
			outcome: service.InstallOutcome(0),
			want:    "Service install completed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatInstallOutcome(tt.outcome)
			if got != tt.want {
				t.Errorf("formatInstallOutcome(%v) = %q, want %q", tt.outcome, got, tt.want)
			}
		})
	}
}

// TestFormatStatus pins the line each shape of a status prints. The wording is
// the whole feature: the installed plist relaunches a crashing daemon forever,
// so "loaded" said on its own is the answer that hides the failure this
// command is run to find.
func TestFormatStatus(t *testing.T) {
	tests := []struct {
		name   string
		status service.Status
		want   string
	}{
		{
			name: "loaded and running",
			status: service.Status{
				State: service.LoadStateLoaded,
				PID:   service.OptionalInt{Value: 1478, Known: true},
			},
			want: "Service loaded and running (pid 1478)",
		},
		{
			name: "loaded but respawning after a crash",
			status: service.Status{
				State:          service.LoadStateLoaded,
				LastExitStatus: service.OptionalInt{Value: 1, Known: true},
			},
			want: "Service loaded but not running (last exit status 1)",
		},
		{
			// A clean exit is still not running, and launchd will bring it
			// back: the number is what separates it from a crash.
			name: "loaded, exited cleanly",
			status: service.Status{
				State:          service.LoadStateLoaded,
				LastExitStatus: service.OptionalInt{Value: 0, Known: true},
			},
			want: "Service loaded but not running (last exit status 0)",
		},
		{
			// A job that is running now has a last exit status from before it
			// was restarted. The pid is the fact worth printing.
			name: "loaded and running, having exited before",
			status: service.Status{
				State:          service.LoadStateLoaded,
				PID:            service.OptionalInt{Value: 1478, Known: true},
				LastExitStatus: service.OptionalInt{Value: 1, Known: true},
			},
			want: "Service loaded and running (pid 1478)",
		},
		{
			// launchd's description could not be read, so the command falls
			// back to everything it has ever said.
			name:   "loaded, with nothing else known",
			status: service.Status{State: service.LoadStateLoaded},
			want:   "Service loaded",
		},
		{
			name:   "not loaded",
			status: service.Status{State: service.LoadStateNotLoaded},
			want:   "Service not loaded",
		},
		{
			// The state that used to print as "Service not loaded": launchctl
			// could not be run, so nothing here knows whether the service is
			// up. Saying so names the thing to fix, where the old line sent a
			// user to reinstall a service that may be running fine.
			name:   "launchctl could not be asked",
			status: service.Status{State: service.LoadStateUnknown},
			want:   "Service state unknown: launchctl could not be run",
		},
		{
			// The captured streams are files on disk, so they are still worth
			// printing under a load state nobody could read.
			name: "launchctl could not be asked, with a captured stream",
			status: service.Status{
				State: service.LoadStateUnknown,
				CapturedStderr: service.CapturedLog{
					Path:    "/tmp/mimi.err.log",
					Size:    12,
					Present: true,
				},
			},
			want: "Service state unknown: launchctl could not be run\n" +
				"Captured stderr: /tmp/mimi.err.log (12 B)",
		},
		{
			// Nothing rotates the captured streams, so the daemon empties them
			// once per start and a size is one run's console output. Printing
			// it next to the path is what turns "the stderr says why" into
			// something a user can act on without going looking first.
			name: "loaded and running, with both captured streams",
			status: service.Status{
				State: service.LoadStateLoaded,
				PID:   service.OptionalInt{Value: 1478, Known: true},
				CapturedStdout: service.CapturedLog{
					Path:    "/Users/test/.local/state/mimi/mimi.out.log",
					Size:    2048,
					Present: true,
				},
				CapturedStderr: service.CapturedLog{
					Path:    "/Users/test/.local/state/mimi/mimi.err.log",
					Size:    0,
					Present: true,
				},
			},
			want: "Service loaded and running (pid 1478)\n" +
				"Captured stdout: /Users/test/.local/state/mimi/mimi.out.log (2.0 KB)\n" +
				"Captured stderr: /Users/test/.local/state/mimi/mimi.err.log (0 B)",
		},
		{
			// launchd creates both files when it first spawns the daemon, so a
			// missing one is a service that has never run — a different thing
			// from an empty one, and said differently.
			name: "loaded, with a captured stream that does not exist yet",
			status: service.Status{
				State: service.LoadStateLoaded,
				CapturedStdout: service.CapturedLog{
					Path: "/Users/test/.local/state/mimi/mimi.out.log",
				},
			},
			want: "Service loaded\n" +
				"Captured stdout: /Users/test/.local/state/mimi/mimi.out.log (not created yet)",
		},
		{
			// The files outlive the service that wrote them, and an unloaded
			// service is one of the states in which their contents matter most.
			name: "not loaded, with the plist still naming its captured streams",
			status: service.Status{
				State: service.LoadStateNotLoaded,
				CapturedStderr: service.CapturedLog{
					Path:    "/tmp/mimi.err.log",
					Size:    1288490189,
					Present: true,
				},
			},
			want: "Service not loaded\nCaptured stderr: /tmp/mimi.err.log (1.2 GB)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatStatus(tt.status)
			if got != tt.want {
				t.Errorf("formatStatus(%+v) = %q, want %q", tt.status, got, tt.want)
			}
		})
	}
}

// TestServices_AnotherInstallersJob runs the commands while launchd runs mimi
// for another installer. The ones that would add a second job, or miss the one
// there, change nothing and name it.
func TestServices_AnotherInstallersJob(t *testing.T) {
	const other = "org.nix-community.home.mimi"

	for _, test := range []struct {
		verb  string
		job   string
		own   bool
		wants string
	}{
		{"install", other, false, "Turn that one off first"},
		{"start", other, false, "It is running already"},
		{"start", other, true, "It is running already"},
		{"stop", other, false, "launchctl bootout gui/$(id -u)/" + other},
		{"restart", other, false, "launchctl kickstart -k gui/$(id -u)/" + other},
		{"stop", other, true, ""},
		{"install", "", false, ""},
	} {
		t.Run(
			fmt.Sprintf("%s, job %q, own service %v", test.verb, test.job, test.own),
			func(t *testing.T) {
				state, plist, asked := servicesUnderTest(t, test.job)
				if test.own {
					writeConfigFile(t, plist, "a plist")
				}

				_, err := runCommandWith(t, state, "services", test.verb)

				if test.wants == "" {
					if err != nil {
						t.Fatalf("services %s = %v, want it to go ahead", test.verb, err)
					}

					if len(asked()) == 0 {
						t.Errorf("services %s asked launchd to change nothing", test.verb)
					}

					return
				}

				if err == nil || !strings.Contains(err.Error(), test.wants) ||
					!strings.Contains(err.Error(), "launchd runs mimi as "+other) {
					t.Errorf("services %s = %v, want the job and %q", test.verb, err, test.wants)
				}

				if changes := asked(); len(changes) > 0 {
					t.Errorf("services %s asked launchd for %q, want no change", test.verb, changes)
				}

				_, statErr := os.Stat(plist)
				if installed := statErr == nil; installed != test.own {
					t.Errorf("plist installed = %v, want %v", installed, test.own)
				}
			},
		)
	}
}

// TestServicesStatus_NamesAnotherInstallersJob pins the last line of the
// status, which is there only when another installer's job runs mimi.
func TestServicesStatus_NamesAnotherInstallersJob(t *testing.T) {
	const line = "launchd runs mimi as org.nix-community.home.mimi"

	for job, want := range map[string]bool{
		"org.nix-community.home.mimi": true,
		service.Label:                 false,
		"":                            false,
	} {
		state, _, _ := servicesUnderTest(t, job)

		out, err := runCommandWith(t, state, "services", "status")
		if err != nil {
			t.Fatalf("services status = %v", err)
		}

		if got := strings.Contains(out, line); got != want {
			t.Errorf("status with job %q = %q, names it = %v, want %v", job, out, got, want)
		}
	}
}

// servicesUnderTest is a home of its own with a running daemon that job runs,
// and a launchctl that knows no service and does what it is told. It returns
// the path of the service's plist and what launchctl was asked to change.
func servicesUnderTest(t *testing.T, job string) (*cliState, string, func() []string) {
	t.Helper()

	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	record := filepath.Join(home, "asked")
	stub := filepath.Join(bin, "launchctl")

	writeConfigFile(t, stub, "#!/bin/sh\n"+
		"case $1 in list|print) exit 113 ;; esac\n"+
		"echo \"$@\" >> "+record+"\n")

	err := os.Chmod(stub, 0o755) //nolint:gosec // it has to run
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("PATH", bin)

	pidFile := filepath.Join(home, "mimi.pid")
	writeConfigFile(t, pidFile, strconv.Itoa(os.Getpid()))

	writeConfigFile(t, filepath.Join(home, ".config/mimi/config.toml"), fmt.Sprintf(
		"[settings]\npid_file = %q\nlog_file = %q\n", pidFile, filepath.Join(home, "mimi.log")))

	state := &cliState{
		agentForPID: func(context.Context, int) string { return job },
	}

	asked := func() []string {
		data, _ := os.ReadFile(record)

		return strings.Fields(string(data))
	}

	return state, filepath.Join(home, "Library/LaunchAgents", service.Label+".plist"), asked
}
