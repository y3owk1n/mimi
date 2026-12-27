package cmd

import (
	"os"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/mimi/internal/daemon"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/service"
)

func newStopCmd(state *cliState) *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the daemon",
		Long: `Stop the daemon.

launchd starts a daemon it keeps running again a moment later. To stop that one,
use "mimi services stop", or Quit Mimi in the menu bar menu, which lasts until
the next login.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			pidPath, _ := state.runtimePaths()

			pid, running := daemon.RunningPID(pidPath)
			if !running {
				cmd.Println(notRunning(pid))

				return nil
			}

			// Asked before the signal, since launchd forgets the pid after it.
			label := service.AgentForPID(cmd.Context(), pid)

			proc, err := os.FindProcess(pid)
			if err != nil {
				return derrors.Wrapf(err, derrors.CodeInternal, "process %d not found", pid)
			}

			err = proc.Signal(syscall.SIGTERM)
			if err != nil {
				return derrors.Wrapf(err, derrors.CodeInternal, "signaling process %d", pid)
			}

			cmd.Printf("Sent SIGTERM to mimi (pid %d)\n", pid)

			if label != "" {
				cmd.Println(startsAgain(label))
			}

			return nil
		},
	}
}

// startsAgain says that the launchd job label may bring the daemon back, and
// what stops the job.
func startsAgain(label string) string {
	command := "launchctl bootout gui/$(id -u)/" + label
	if label == service.Label {
		command = "mimi services stop"
	}

	return "launchd runs it, and may start it again in a moment. To keep it stopped: " + command
}

// notRunning says why no daemon is running, from the pid daemon.RunningPID
// read. A pid of 0 means there was no PID file, and any other pid is stale.
func notRunning(pid int) string {
	if pid == 0 {
		return "mimi: not running (no PID file)"
	}

	return "mimi: not running (stale PID file)"
}
