//nolint:testpackage
package cmd

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// TestStop_LeavesAloneAProcessThatTookAStalePID pins that mimi stop signals
// only a running mimi. After a crash the PID file names whatever process took
// the pid since, and SIGTERM would end it.
func TestStop_LeavesAloneAProcessThatTookAStalePID(t *testing.T) {
	xdg := isolateConfigHome(t)
	pidPath := filepath.Join(t.TempDir(), "mimi.pid")
	writeConfigFile(
		t,
		filepath.Join(xdg, "mimi", "config.toml"),
		"[settings]\npid_file = \""+pidPath+"\"\n",
	)

	other := exec.CommandContext(t.Context(), "sleep", "60")

	err := other.Start()
	if err != nil {
		t.Fatalf("starting sleep: %v", err)
	}

	t.Cleanup(func() {
		_ = other.Process.Kill()
		_ = other.Wait()
	})

	writeConfigFile(t, pidPath, strconv.Itoa(other.Process.Pid))

	out, err := runCommand(t, "stop")
	if err != nil {
		t.Fatalf("stop: %v", err)
	}

	if !strings.Contains(out, "stale PID file") {
		t.Errorf("stop output = %q, want it to call the PID file stale", out)
	}

	signalErr := other.Process.Signal(syscall.Signal(0))
	if signalErr != nil {
		t.Fatalf("stop ended the process that took the stale pid: %v", signalErr)
	}
}

// TestStartsAgain_NamesTheCommandThatStopsTheJob pins what mimi stop says of a
// daemon launchd keeps running, for mimi's own service and for another's.
func TestStartsAgain_NamesTheCommandThatStopsTheJob(t *testing.T) {
	t.Parallel()

	for label, want := range map[string]string{
		"com.y3owk1n.mimi":            "To keep it stopped: mimi services stop",
		"org.nix-community.home.mimi": "launchctl bootout gui/$(id -u)/org.nix-community.home.mimi",
	} {
		if got := startsAgain(label); !strings.HasSuffix(got, want) {
			t.Errorf("startsAgain(%s) = %q, want %q at its end", label, got, want)
		}
	}
}
