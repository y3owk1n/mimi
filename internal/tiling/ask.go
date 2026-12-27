package tiling

import (
	"context"
	"slices"
	"strings"
	"sync"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// Answer is what came of asking a layout for something.
type Answer int

const (
	// NotGiven is a window no layout was given: tiling is off, or a rule
	// keeps the window out.
	NotGiven Answer = iota
	// NotListed is a window whose layout does not list the command.
	NotListed
	// Answered is a command the layout ran.
	Answered
)

// asks is which layout each window was last given to, and the commands each
// layout lists. It has a lock of its own, so a hotkey does not wait for a
// running pass to learn who answers it.
type asks struct {
	mu       sync.Mutex
	given    map[uint32]string
	commands map[string][]string
	// front is the window in front. SetFrontmost sets it before the engine
	// runs.
	front func() uint32
}

// keep records the windows one run was given and the commands it listed.
func (a *asks) keep(input Input, layout string, commands []string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.given == nil {
		a.given, a.commands = map[uint32]string{}, map[string][]string{}
	}

	for _, win := range input.Windows {
		a.given[win.Number] = layout
	}

	a.commands[layout] = commands
}

// forget drops which layout has which window.
func (a *asks) forget() {
	a.mu.Lock()
	defer a.mu.Unlock()

	clear(a.given)
}

// layoutOf is the layout a window was given to and the commands it lists.
func (a *asks) layoutOf(number uint32) (string, []string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	layout, ok := a.given[number]

	return layout, a.commands[layout], ok
}

// SetFrontmost names the function that reports the window in front, by number.
func (e *Engine) SetFrontmost(front func() uint32) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.asks.front = front
}

// Ask sends a command to the layout that has the window in front, when that
// layout lists it.
func (e *Engine) Ask(ctx context.Context, name string, args []string) (Answer, error) {
	if !e.enabled.Load() || e.asks.front == nil {
		return NotGiven, nil
	}

	_, commands, given := e.asks.layoutOf(e.asks.front())
	if !given {
		return NotGiven, nil
	}

	if !slices.Contains(commands, name) {
		return NotListed, nil
	}

	return Answered, e.Command(ctx, Event{Kind: EventCommand, Name: name, Args: args})
}

// unknownCommand is the error for a command that no layout lists, so a
// mistyped hotkey says so. It is nil while any layout lists nothing at all,
// since that one may answer it. The caller holds the lock.
func (e *Engine) unknownCommand(event Event) error {
	if event.Kind != EventCommand {
		return nil
	}

	e.asks.mu.Lock()
	defer e.asks.mu.Unlock()

	var known []string

	for layout := range e.programs {
		commands, ran := e.asks.commands[layout]
		if !ran || len(commands) == 0 || slices.Contains(commands, event.Name) {
			return nil
		}

		known = append(known, commands...)
	}

	slices.Sort(known)

	return derrors.Newf(
		derrors.CodeInvalidInput,
		"the layout has no command %q (it answers: %s)",
		event.Name,
		strings.Join(slices.Compact(known), ", "),
	)
}
