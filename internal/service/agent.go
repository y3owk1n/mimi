package service

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// UnloadOwn unloads the launchd job that runs this process, whoever installed
// it, and reports whether there is one. launchd then ends the process, and
// loads the job again at the next login. A job that keeps mimi alive starts it
// again after a plain exit.
func UnloadOwn(ctx context.Context) (bool, error) {
	label := AgentForPID(ctx, os.Getpid())
	if label == "" {
		return false, nil
	}

	domain, err := guiDomain()
	if err != nil {
		return true, err
	}

	err = execLauncher{}.bootout(ctx, domain+"/"+label)
	if err != nil {
		return true, derrors.Wrapf(err, derrors.CodeServiceFailed, "unloading %s", label)
	}

	return true, nil
}

// AgentForPID is the label of the launchd job running pid in the user's
// domain, "" when no job holds it or launchctl could not be asked. It is
// how mimi doctor names a daemon another installer's agent runs, the
// home-manager module say, when mimi's own service is not loaded. An
// application opened from the Finder has a job too, which starts it no second
// time, so it counts as none.
func AgentForPID(ctx context.Context, pid int) string {
	out, err := exec.CommandContext(ctx, "launchctl", "list").Output()
	if err != nil {
		return ""
	}

	return agentForPID(string(out), pid)
}

// agentForPID reads `launchctl list` output, one job per line as pid, last
// exit status, and label, for the label whose pid is pid.
func agentForPID(listing string, pid int) string {
	want := strconv.Itoa(pid)

	for line := range strings.Lines(listing) {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[0] != want {
			continue
		}

		if strings.HasPrefix(fields[2], "application.") {
			return ""
		}

		return fields[2]
	}

	return ""
}
