package tiling

import (
	"errors"
	"os"
	"strings"
	"time"

	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/paths"
)

// Failure is a layout that gave no answer the last time it ran, so mimi leaves
// the windows where they are.
type Failure struct {
	// Layout names the layout.
	Layout string `json:"layout"`
	// File is the layout's script, or "" for a command line without one.
	File string `json:"file,omitempty"`
	// Reason is the last line of the error.
	Reason string `json:"reason"`
	// At is when the layout began to fail.
	At time.Time `json:"at"`
}

// Failure is the layout that does not work now, or nil. It does not wait for a
// running pass.
func (e *Engine) Failure() *Failure {
	return e.failure.Load()
}

// OnFailure runs tell with whether a layout fails, now and after each change.
// tell runs while the engine is locked, so it must not wait or call the engine.
func (e *Engine) OnFailure(tell func(failing bool)) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.failureListeners = append(e.failureListeners, tell)

	tell(e.failure.Load() != nil)
}

// failedLocked notes that a layout gave err for an answer. The caller holds the
// lock.
func (e *Engine) failedLocked(command string, err error) {
	failure := &Failure{
		Layout: layoutName(command),
		File:   layoutFile(command),
		Reason: failureReason(err),
		At:     time.Now(),
	}

	if last := e.failure.Load(); last != nil && last.Layout == failure.Layout {
		failure.At = last.At
	}

	e.setFailureLocked(failure)
}

// setFailureLocked keeps failure, or nil once every layout works, and tells the
// listeners when that is a change. The caller holds the lock.
func (e *Engine) setFailureLocked(failure *Failure) {
	last := e.failure.Swap(failure)
	if (last != nil) == (failure != nil) {
		return
	}

	for _, tell := range e.failureListeners {
		tell(failure != nil)
	}
}

// failureReason is the last line of what went wrong, without the codes.
func failureReason(err error) string {
	if waiting, ok := errors.AsType[*restartWaitError](err); ok {
		err = waiting.last
	}

	reason := err.Error()

	var coded *derrors.Error
	for cause := err; errors.As(cause, &coded); cause = coded.Unwrap() {
		reason = strings.ReplaceAll(reason, "["+string(coded.Code())+"] ", "")
	}

	lines := strings.Split(reason, stderrLineSep)

	return strings.TrimSpace(lines[len(lines)-1])
}

// layoutFile is the script a layout's command line runs, or "" when there is
// none to be found.
func layoutFile(command string) string {
	for _, word := range shellWords(command) {
		if !isScript(word) {
			continue
		}

		file := os.ExpandEnv(paths.ExpandHome(word))

		_, err := os.Stat(file)
		if err == nil {
			return file
		}
	}

	return ""
}
