package service

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// launchctl is named in full, since the service's PATH is the user's to set.
const launchctl = "/bin/launchctl"

// UnloadOwn unloads the launchd job that runs this process, whoever installed
// it. launchd then ends the process, and loads the job again at the next login.
// A job that keeps mimi alive starts it again after a plain exit.
func UnloadOwn(ctx context.Context) error {
	target, err := ownTarget(ctx)
	if err != nil || target == "" {
		return err
	}

	err = exec.CommandContext(ctx, launchctl, "bootout", target).Run()
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeServiceFailed, "unloading %s", target)
	}

	return nil
}

// RestartOwn has launchd end this process and start its job again, whoever
// installed the job. It reports false when no job runs this process.
func RestartOwn(ctx context.Context) (bool, error) {
	target, err := ownTarget(ctx)
	if err != nil || target == "" {
		return false, err
	}

	err = exec.CommandContext(ctx, launchctl, "kickstart", "-k", target).Run()
	if err != nil {
		return false, derrors.Wrapf(err, derrors.CodeServiceFailed, "restarting %s", target)
	}

	return true, nil
}

// ownTarget is the launchd job that runs this process, as launchctl takes it,
// or "" when there is none.
func ownTarget(ctx context.Context) (string, error) {
	label, err := jobOf(ctx, os.Getpid())
	if err != nil || label == "" {
		return "", err
	}

	domain, err := guiDomain()
	if err != nil {
		return "", err
	}

	return domain + "/" + label, nil
}

// AgentForPID is the label of the launchd job running pid in the user's
// domain, "" when no job holds it or launchctl could not be asked. It is
// how mimi doctor names a daemon another installer's agent runs, the
// home-manager module say, when mimi's own service is not loaded. An
// application opened from the Finder has a job too, which starts it no second
// time, so it counts as none.
func AgentForPID(ctx context.Context, pid int) string {
	label, _ := jobOf(ctx, pid)

	return label
}

// jobOf is AgentForPID, with the reason launchctl could not be asked.
func jobOf(ctx context.Context, pid int) (string, error) {
	out, err := exec.CommandContext(ctx, launchctl, "list").Output()
	if err != nil {
		return "", derrors.Wrapf(err, derrors.CodeServiceFailed, "listing launchd jobs")
	}

	return agentForPID(string(out), pid), nil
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
