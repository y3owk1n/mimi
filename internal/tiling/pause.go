package tiling

import (
	"context"
	"time"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// Paused reports whether the user paused tiling.
func (e *Engine) Paused() bool {
	return e.paused.Load()
}

// Pause stops the engine from placing windows until Resume. It keeps the
// layout's state and leaves every window where it is. A window already on its
// way still lands, since stopping it would leave it between two places.
func (e *Engine) Pause() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.configuredOn {
		return errDisabled()
	}

	e.pauseLocked()

	return nil
}

// Resume ends a pause and lays the windows out again.
func (e *Engine) Resume(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.configuredOn {
		return errDisabled()
	}

	return e.resumeLocked(ctx)
}

// TogglePause pauses tiling, or resumes it when it is paused.
func (e *Engine) TogglePause(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	switch {
	case !e.configuredOn:
		return errDisabled()
	case e.paused.Load():
		return e.resumeLocked(ctx)
	default:
		e.pauseLocked()

		return nil
	}
}

// pauseLocked is Pause under the lock.
func (e *Engine) pauseLocked() {
	if e.paused.Swap(true) {
		return
	}

	e.enabled.Store(false)
	e.tellModeLocked()

	if e.stacker != nil {
		e.stacker.Show(nil, nil)
	}

	e.logger.Info("paused")
}

// resumeLocked is Resume under the lock.
func (e *Engine) resumeLocked(ctx context.Context) error {
	if !e.paused.Swap(false) {
		return nil
	}

	e.enabled.Store(true)
	e.tellModeLocked()
	e.logger.Info("resumed")

	// The layout does not hear of what actions changed during the pause.
	e.readAt = time.Now()

	return e.passLocked(ctx, Event{Kind: EventRelayout})
}

// refusalLocked is why the engine cannot do what the user asked, or nil when
// it can. The caller holds the lock.
func (e *Engine) refusalLocked() error {
	switch {
	case !e.configuredOn:
		return errDisabled()
	case e.paused.Load():
		return derrors.New(
			derrors.CodeActionFailed,
			"tiling is paused (mimi tiling resume turns it back on)",
		)
	default:
		return nil
	}
}

func errDisabled() error {
	return derrors.New(
		derrors.CodeActionFailed,
		"tiling is disabled (set tiling.enabled = true, and grant Accessibility)",
	)
}
