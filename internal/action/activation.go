package action

import (
	"sync"
	"time"
)

// activationWait is how long a focus action waits for an application to take
// focus, when the rest may finish in the background. With 30 busy processes
// an application that still answers took 120 ms at most.
const activationWait = 250 * time.Millisecond

// activations runs the calls that focus a window. An application that is not
// responding can block a call for several seconds.
type activations struct {
	mu sync.Mutex
	// background is whether a call may outlive the action that made it.
	background bool
	// latest counts the calls. An older call compares its turn with it to see
	// whether a newer one has started.
	latest uint64
	// last is closed when the last call into each application, by pid,
	// returns. An application takes one call at a time.
	last map[int]chan struct{}
}

// FinishInBackground lets a focus action return before an application that is
// not responding has taken focus. The call finishes in the background, so
// this is for a process that keeps running.
func (e *Executor) FinishInBackground() {
	e.activations.mu.Lock()
	defer e.activations.mu.Unlock()

	e.activations.background = true
}

// FinishInBackground is Executor.FinishInBackground on the desktop mimi is
// running on.
func FinishInBackground() {
	defaultExecutor.FinishInBackground()
}

// activateWindow focuses win, a window on the active space.
func (e *Executor) activateWindow(win Window) error {
	return e.activations.run(win.PID, func() error {
		return e.desktop.ActivateWindow(win.ID)
	})
}

// raiseWindow focuses the window with this number of the application with pid.
func (e *Executor) raiseWindow(pid int, number uint32) error {
	return e.activations.run(pid, func() error {
		return e.desktop.RaiseWindow(pid, number)
	})
}

// dropWaitingFocus stops every focus that still waits for its application. An
// action calls it before it moves focus without focusing a window itself.
func (e *Executor) dropWaitingFocus() {
	e.activations.mu.Lock()
	e.activations.latest++
	e.activations.mu.Unlock()

	e.desktop.DropWaitingFocus()
}

// run calls activate, which focuses a window of the application with pid, and
// returns its error. In the background mode it returns nil after
// activationWait, and logs a later error. A call that is still waiting for an
// earlier one into the same application is dropped when a newer call into any
// application replaces it.
func (a *activations) run(pid int, activate func() error) error {
	a.mu.Lock()

	if !a.background {
		a.mu.Unlock()

		return activate()
	}

	a.latest++
	turn := a.latest
	earlier := a.last[pid]
	returned := make(chan struct{})

	if a.last == nil {
		a.last = make(map[int]chan struct{})
	}

	a.last[pid] = returned
	a.mu.Unlock()

	started := time.Now()
	result := make(chan error, 1)

	go func() {
		defer a.finish(pid, returned)

		if earlier != nil {
			<-earlier

			if a.replaced(turn) {
				result <- nil

				return
			}
		}

		result <- activate()
	}()

	timer := time.NewTimer(activationWait)
	defer timer.Stop()

	select {
	case err := <-result:
		return err
	case <-timer.C:
	}

	go func() {
		err := <-result
		if err != nil {
			logger().Warnw("application did not take focus",
				"pid", pid, "waited_ms", time.Since(started).Milliseconds(), "err", err)
		}
	}()

	return nil
}

// replaced is whether a newer call has started since the one with turn.
func (a *activations) replaced(turn uint64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.latest != turn
}

// finish lets the next call into the application with pid start.
func (a *activations) finish(pid int, returned chan struct{}) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.last[pid] == returned {
		delete(a.last, pid)
	}

	close(returned)
}
