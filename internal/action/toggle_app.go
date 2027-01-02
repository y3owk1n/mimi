package action

import derrors "github.com/y3owk1n/mimi/internal/errors"

// ToggleApp hides an application that is in front. Otherwise it puts the
// application on every space and brings it to the front, so the space in front
// stays there.
//
// It asks for every space each time, because that ends when the application quits
// or when mimi moves the application to one space.
func (e *Executor) ToggleApp(query string) error {
	err := e.desktop.EnsureAccessible()
	if err != nil {
		return err
	}

	pid, err := e.desktop.FindApplication(query)
	if err != nil {
		return err
	}

	e.dropWaitingFocus()

	// An error here means no window is in front. An application in front with no
	// window has nothing to hide, so it opens one below.
	front, _, err := e.desktop.FrontWindow()
	if err == nil && front.PID == pid {
		err = e.desktop.HideApplication(pid)
		if err != nil {
			return derrors.Wrapf(err, derrors.CodeActionFailed, "failed to hide application")
		}

		return nil
	}

	err = e.desktop.ShowOnEverySpace(pid)
	if err != nil {
		return derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to put the application on every space",
		)
	}

	// A reopen shows a hidden application, and opens a window when it has none.
	err = e.desktop.ReopenApplication(pid)
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeActionFailed, "failed to show application")
	}

	return nil
}
