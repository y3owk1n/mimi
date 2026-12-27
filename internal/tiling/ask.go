package tiling

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"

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
	// here is the layout of the space in front, as the last pass found it, for
	// a window that no layout was given.
	here string
	// front is the window in front. SetFrontmost sets it before the engine
	// runs.
	front func() uint32
}

// maxGiven is how many windows given may hold. Windows on other spaces stay in
// it, and so do closed ones.
const maxGiven = 2000

// keep records the layout each window was given to and the commands each layout
// listed. listed is every window the run read. One of them that no layout was
// given is dropped.
func (a *asks) keep(listed map[uint32]bool, given map[uint32]string, commands map[string][]string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.given == nil || len(a.given) > maxGiven {
		a.given = map[uint32]string{}
	}

	if a.commands == nil {
		a.commands = map[string][]string{}
	}

	for number := range listed {
		delete(a.given, number)
	}

	maps.Copy(a.given, given)
	maps.Copy(a.commands, commands)
}

// keepAsksLocked records what a finished run says about who answers commands.
// The caller holds the lock.
func (e *Engine) keepAsksLocked(inputs []Input, outputs []Output) {
	given, commands := map[uint32]string{}, map[string][]string{}

	for index, input := range inputs {
		layout := e.layoutOfLocked(input)
		commands[layout] = outputs[index].Commands

		for _, win := range input.Windows {
			given[win.Number] = layout
		}
	}

	e.asks.keep(e.listed, given, commands)
}

// named takes the layouts that run now, and the one every window gets, if any. A
// window that another layout had is dropped, since that one no longer runs.
func (a *asks) named(layouts []string, only string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	maps.DeleteFunc(a.given, func(_ uint32, layout string) bool {
		return !slices.Contains(layouts, layout)
	})

	if only != "" || !slices.Contains(layouts, a.here) {
		a.here = only
	}
}

// layoutOf is the layout a window was given to and the commands it lists.
func (a *asks) layoutOf(number uint32) (string, []string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	layout, ok := a.given[number]

	return layout, a.commands[layout], ok
}

// setHere takes the layout of the space in front, or "" when it has none.
func (a *asks) setHere(layout string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.here = layout
}

// commandsOf is the commands layout listed when it last ran.
func (a *asks) commandsOf(layout string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()

	return slices.Clone(a.commands[layout])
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

// LayoutInFront is the name of the layout that has the window in front, or ""
// when that is not known. It does not wait for a running pass.
func (e *Engine) LayoutInFront() string {
	if e.asks.front == nil {
		return ""
	}

	layout, _, given := e.asks.layoutOf(e.asks.front())
	if !given {
		e.asks.mu.Lock()
		layout = e.asks.here
		e.asks.mu.Unlock()
	}

	return e.nameOf(layout)
}

// layoutName is what to call a layout's command line: the program's file name,
// or the script's when an interpreter runs one.
func layoutName(command string) string {
	words := shellWords(command)
	if len(words) == 0 {
		return ""
	}

	program := words[0]
	if at := slices.IndexFunc(words, isScript); at >= 0 {
		program = words[at]
	}

	name := filepath.Base(program)
	if isScript(name) {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}

	return name
}

// isScript reports whether a word ends in an extension. A number after a dot is
// a version or an argument, as in python3.13 and 0.6.
func isScript(word string) bool {
	ext := filepath.Ext(word)

	return len(ext) > 1 && unicode.IsLetter(rune(ext[1]))
}

// shellWords splits a command line at spaces, with quotes and backslashes read
// as the shell does.
func shellWords(command string) []string {
	var (
		words   []string
		word    strings.Builder
		quote   rune
		escaped bool
	)

	flush := func() {
		if word.Len() > 0 {
			words = append(words, word.String())
			word.Reset()
		}
	}

	for _, char := range command {
		switch {
		case escaped:
			word.WriteRune(char)

			escaped = false
		case char == '\\' && quote != '\'':
			escaped = true
		case char == quote:
			quote = 0
		case quote == 0 && (char == '\'' || char == '"'):
			quote = char
		case quote == 0 && unicode.IsSpace(char):
			flush()
		default:
			word.WriteRune(char)
		}
	}

	flush()

	return words
}

// unknownCommand is the error for a command that no layout lists, so a
// mistyped hotkey says so. It is nil while any layout sends no list, since that
// one may answer it. An empty list is a list. The caller holds the lock.
func (e *Engine) unknownCommand(event Event) error {
	if event.Kind != EventCommand {
		return nil
	}

	e.asks.mu.Lock()
	defer e.asks.mu.Unlock()

	var known []string

	for layout := range e.programs {
		commands, ran := e.asks.commands[layout]
		if !ran || commands == nil || slices.Contains(commands, event.Name) {
			return nil
		}

		known = append(known, commands...)
	}

	if len(known) == 0 {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"the layout has no command %q (it answers none)",
			event.Name,
		)
	}

	slices.Sort(known)

	return derrors.Newf(
		derrors.CodeInvalidInput,
		"the layout has no command %q (it answers: %s)",
		event.Name,
		strings.Join(slices.Compact(known), ", "),
	)
}
