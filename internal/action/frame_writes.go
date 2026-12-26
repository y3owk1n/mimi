package action

import "github.com/y3owk1n/mimi/internal/geometry"

// changeFrame runs change, which moves or resizes the window with the number
// it is given, or the frontmost window for 0. A change that waited for an
// earlier call gets the number of the window that was in front when the action
// started. The user may have focused another window by then.
func (e *Executor) changeFrame(
	number uint32,
	change func(call *appCall, number uint32) error,
) error {
	pid := e.desktop.WindowOwnerPID(number)
	inFront := number

	if number == 0 {
		front, _, err := e.desktop.FrontWindow()
		if err == nil {
			pid = front.PID
		}

		inFront = front.Number
	}

	_, err := e.callForFrames(pid, func(call *appCall) error {
		if call.queued {
			return change(call, inFront)
		}

		return change(call, number)
	})

	return err
}

// callForFrames runs write, which moves windows of the application with pid.
// It reports false when the action stops waiting for it. The windows then
// count as on their way until write returns.
func (e *Executor) callForFrames(pid int, write func(call *appCall) error) (bool, error) {
	unfinished, err := e.writes.run(pid, "application did not move its windows", write)
	if unfinished == nil {
		return true, err
	}

	animator := e.animator()
	animator.takeOff()

	go func() {
		<-unfinished
		animator.land()
	}()

	return false, nil
}

// frameUnanswered is whether win can still move to a frame written earlier,
// because its application has not answered that write.
func (e *Executor) frameUnanswered(win Window) bool {
	return e.writes.busy(win.PID) || e.desktop.FrameUnanswered(win.ID)
}

// writeToApp writes frames to windows of the application with pid, in order,
// and returns the error of each. It skips a window that is already at its
// frame, and a window that a later apply has sent somewhere else.
func (e *Executor) writeToApp(pid int, windowIDs []WindowID, frames []geometry.Rect) []error {
	animator := e.animator()
	turn := animator.claimWrite(windowIDs)
	errs := make([]error, len(windowIDs))

	finished, _ := e.callForFrames(pid, func(call *appCall) error {
		defer animator.releaseWrite(windowIDs, turn)
		defer animator.hold(pid)()

		animator.halt(pid, windowIDs, turn)

		// A frame the application has not answered yet can still land, so a
		// window at its frame now may not stay there.
		var away []int

		for index, windowID := range windowIDs {
			if call.queued || e.desktop.FrameUnanswered(windowID) ||
				!e.inPlace(windowID, frames[index]) {
				away = append(away, index)
			}
		}

		if len(away) == 0 {
			return nil
		}

		defer enhancedUIOff(e.desktop, pid)()

		var failed error

		for _, index := range away {
			if animator.writeReplaced(windowIDs[index], turn) {
				continue
			}

			errs[index] = e.desktop.SetWindowFrame(windowIDs[index], frames[index])
			if errs[index] != nil {
				failed = errs[index]
			}
		}

		return failed
	})

	if !finished {
		return make([]error, len(windowIDs))
	}

	return errs
}
