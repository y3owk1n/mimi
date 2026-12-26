package action

import "sync/atomic"

// activations runs the calls that focus a window.
type activations struct {
	calls appCalls
	// latest counts the calls. An older call compares its turn with it to see
	// whether a newer one has started.
	latest atomic.Uint64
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
	e.activations.latest.Add(1)
	e.desktop.DropWaitingFocus()
}

// run calls activate, which focuses a window of the application with pid. A
// call that waited for an earlier one into the same application is dropped
// when a newer call into any application has replaced it.
func (a *activations) run(pid int, activate func() error) error {
	turn := a.latest.Add(1)

	_, err := a.calls.run(pid, "application did not take focus", func(call *appCall) error {
		if call.queued && a.latest.Load() != turn {
			return nil
		}

		return activate()
	})

	return err
}
