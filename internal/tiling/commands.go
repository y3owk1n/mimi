package tiling

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/shellexec"
)

// animationDelay is how long after the write the frames reach where the
// layout put them. It is the animation's length when one moved them, and
// zero otherwise.
func (e *Engine) animationDelay(frames []action.WindowFrame) time.Duration {
	if e.animation == nil || len(frames) == 0 {
		return 0
	}

	return time.Duration(e.animation.DurationMS) * time.Millisecond
}

// runBefore starts every Before line at once and waits for all of them, so
// the pass waits as long as the slowest line. It kills a line past the
// command timeout and logs a failure without reporting it, so the frames
// still apply.
func (e *Engine) runBefore(ctx context.Context, lines []string) {
	var runs sync.WaitGroup

	for index, line := range lines {
		runs.Go(func() {
			err := runLine(ctx, e.shell, line, e.commandTimeout)
			if err != nil {
				e.logger.Warnw(
					"before command failed",
					"index",
					index,
					"timed_out",
					derrors.IsCode(err, derrors.CodeTimeout),
					"err",
					err,
				)
			}
		})
	}

	runs.Wait()
}

// runLine runs one command line through the shell and kills it past
// timeout, when there is one.
func runLine(ctx context.Context, shell, line string, timeout time.Duration) error {
	parent := ctx

	if timeout > 0 {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	// Only the line's own deadline counts as a timeout. A pass that ends
	// while the line runs did not make the line slow.
	err := shellexec.Run(shellexec.Command(ctx, shell, line))
	if err != nil && parent.Err() == nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return derrors.Wrapf(err, derrors.CodeTimeout, "killed after %s", timeout)
	}

	return err
}

// runAfterLocked starts every After line once delay has passed, in order
// and detached, so the pass does not wait. It kills a line past the command
// timeout and logs a failure without reporting it. The caller holds the
// lock.
func (e *Engine) runAfterLocked(lines []string, delay time.Duration) {
	if len(lines) == 0 {
		return
	}

	shell, timeout, logger := e.shell, e.commandTimeout, e.logger

	e.background.Go(func() {
		time.Sleep(delay)

		for index, line := range lines {
			// The command outlives the pass, so the pass's context
			// must not bound it.
			err := runLine(context.Background(), shell, line, timeout)
			if err != nil {
				logger.Warnw(
					"after command failed",
					"index",
					index,
					"timed_out",
					derrors.IsCode(err, derrors.CodeTimeout),
					"err",
					err,
				)
			}
		}
	})
}
