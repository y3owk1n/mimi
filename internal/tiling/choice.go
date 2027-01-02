package tiling

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/shellexec"
)

// sharedScript is the file the example layouts import. It is no layout.
const sharedScript = "rules"

// Choices is the layouts the user can switch the space in front to, by name.
type Choices struct {
	// Current is the one that runs there, or "" when none does.
	Current string `json:"current"`
	// Default is the one the config names for it, or "".
	Default string `json:"default"`
	// Layouts is all of them, in order.
	Layouts []string `json:"layouts"`
	// Commands is the ones the current layout answers. It is empty until the
	// layout has run, and for one that lists none.
	Commands []string `json:"commands,omitempty"`
}

// NoChoices is what there is to say with no engine running.
func NoChoices() Choices { return Choices{Layouts: []string{}} }

// choice is one layout to switch to.
type choice struct {
	name    string
	command string
}

// LayoutNames is the layouts the user can switch to, in order. It does not wait
// for a running pass.
func (e *Engine) LayoutNames() []string {
	cfg := e.configLayouts.Load()
	if cfg == nil {
		return nil
	}

	choices := choicesOf(*cfg)
	names := make([]string, 0, len(choices))

	for _, choice := range choices {
		names = append(names, choice.name)
	}

	return names
}

// Choices is the layouts to switch the space in front to, and the one it has.
func (e *Engine) Choices() (Choices, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.configured {
		return NoChoices(), nil
	}

	front, err := e.placeInFrontLocked()
	if err != nil {
		return Choices{}, err
	}

	return e.choicesLocked(front), nil
}

// ChooseLayout switches the space in front to the layout name, or to the next,
// the previous or the configured one, and lays its windows out. The choice
// lasts until the user logs out or the config names other layouts.
func (e *Engine) ChooseLayout(ctx context.Context, name string) (Choices, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	err := e.refusalLocked()
	if err != nil {
		return Choices{}, err
	}

	front, err := e.placeInFrontLocked()
	if err != nil {
		return Choices{}, err
	}

	if front.spaceID == 0 {
		return Choices{}, derrors.New(
			derrors.CodeActionFailed,
			"cannot tell which space is in front",
		)
	}

	// A space with no visit may still adopt the layout it had before, which must
	// not replace the one chosen now.
	_, seen := e.visits[spaceKeyPrefix(front.displayID, front.spaceID)]
	if !seen && len(e.visits) > 0 {
		_, err = e.inputsLocked(Event{Kind: EventReload})
		if err != nil {
			return Choices{}, err
		}
	}

	now, before := e.choicesLocked(front), e.layoutAtLocked(front)

	err = e.keepChoiceLocked(front.spaceID, now.resolve(name))
	if err != nil {
		return Choices{}, err
	}

	e.picked[front.spaceID] = true
	e.saveLocked()

	if e.layoutAtLocked(front) == before {
		return now, nil
	}

	// The pass leaves out a space with no layout, so its tabs end here.
	if e.layoutAtLocked(front) == "" {
		delete(e.stacks, front.displayID)
	}

	e.setProgramsLocked()
	e.setFailureLocked(nil)

	err = e.passLocked(ctx, Event{Kind: EventReload})

	return e.choicesLocked(front), err
}

// keepChoiceLocked files the layout name under a space, or drops the one there
// for the default. The caller holds the lock.
func (e *Engine) keepChoiceLocked(spaceID uint64, name string) error {
	if name == action.LayoutDefault {
		delete(e.chosen, spaceID)

		return nil
	}

	choices := choicesOf(e.layouts)

	wanted := slices.IndexFunc(choices, func(c choice) bool { return c.name == name })
	if wanted < 0 {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"there is no layout %q (there is: %s)",
			name,
			strings.Join(e.LayoutNames(), ", "),
		)
	}

	if e.chosen == nil {
		e.chosen = map[uint64]string{}
	}

	e.chosen[spaceID] = choices[wanted].command

	return nil
}

// setProgramsLocked makes the programs the config and the user's choices name,
// and stops any other. The caller holds the lock.
func (e *Engine) setProgramsLocked() {
	cfg, shell := e.layouts, e.shell

	commands := LayoutCommands(cfg)
	for _, command := range e.chosen {
		if !slices.Contains(commands, command) {
			commands = append(commands, command)
		}
	}

	only := ""
	if len(cfg.Layouts) == 0 && len(e.chosen) == 0 {
		only = cfg.Layout
	}

	e.asks.named(commands, only)

	// A resident layout survives a reload that leaves it as it was: what it
	// runs, and how. Anything else stops it, and the next pass starts what
	// the config names now. Each distinct command line is one program.
	timeout := time.Duration(cfg.TimeoutSecs) * time.Second
	resident := cfg.Enabled && cfg.LayoutMode == config.LayoutModeResident

	e.programs = make(map[string]Layout)

	for _, command := range commands {
		if !resident {
			e.programs[command] = Program{Shell: shell, Command: command, Timeout: timeout}

			continue
		}

		kept := e.residents[command]
		if kept == nil || kept.Shell != shell || kept.Timeout != timeout {
			if kept != nil {
				kept.Stop()
			}

			kept = NewResident(shell, command, timeout, e.logger)
			e.residents[command] = kept
		}

		e.programs[command] = kept
	}

	for command, held := range e.residents {
		if _, wanted := e.programs[command]; !wanted || !resident {
			held.Stop()
			delete(e.residents, command)
		}
	}
}

// place is a space, and where it is now.
type place struct {
	display   int
	space     int
	spaceID   uint64
	displayID uint32
}

// layoutAtLocked is the layout that runs at a place, or "". The caller holds the
// lock.
func (e *Engine) layoutAtLocked(at place) string {
	if chosen, ok := e.chosen[at.spaceID]; ok && at.spaceID != 0 {
		return chosen
	}

	return e.layouts.LayoutFor(at.display, at.space)
}

// layoutOfLocked is the layout that runs for input. The caller holds the lock.
func (e *Engine) layoutOfLocked(input Input) string {
	return e.layoutAtLocked(
		place{input.Display.Index, input.Space, input.spaceID, input.Display.ID},
	)
}

// resolve is the layout that name stands for.
func (c Choices) resolve(name string) string {
	count := len(c.Layouts)
	current := slices.Index(c.Layouts, c.Current)

	switch {
	case count == 0:
		return name
	case name == action.LayoutNext:
		return c.Layouts[(current+1)%count]
	case name == action.LayoutPrev:
		return c.Layouts[(max(current, 0)+count-1)%count]
	default:
		return name
	}
}

// placeInFrontLocked is the space in front on the display with the window in
// front, or on the main display when no window is. The caller holds the lock.
func (e *Engine) placeInFrontLocked() (place, error) {
	var front place

	err := e.run(func() error {
		displays, err := e.desktop.Displays()
		if err != nil || len(displays) == 0 {
			return err
		}

		spaces, err := e.desktop.ActiveSpaces()
		if err != nil {
			return err
		}

		ids, err := e.desktop.ActiveSpaceIDs()
		if err != nil {
			return err
		}

		windows, err := e.desktop.Windows()
		if err != nil {
			return err
		}

		front = placeOf(displays, spaces, ids, windows)

		return nil
	})

	return front, err
}

// placeOf is the space in front on the display with the focused window, or on
// the main display.
func placeOf(
	displays []action.DisplayEntry,
	spaces map[uint32]int,
	ids map[uint32]uint64,
	windows action.WindowsInfo,
) place {
	if len(displays) == 0 {
		return place{}
	}

	display := displays[0]

	if windows.Focused >= 0 && windows.Focused < len(windows.Windows) {
		if found, ok := action.DisplayOf(windows.Windows[windows.Focused].Frame, displays); ok {
			display = found
		}
	}

	return place{display.Index, spaces[display.ID], ids[display.ID], display.ID}
}

func (e *Engine) choicesLocked(at place) Choices {
	return Choices{
		Current:  e.nameOf(e.layoutAtLocked(at)),
		Default:  e.nameOf(e.layouts.LayoutFor(at.display, at.space)),
		Layouts:  e.LayoutNames(),
		Commands: e.asks.commandsOf(e.layoutAtLocked(at)),
	}
}

// nameOf is the name the user has for the layout command runs, or "".
func (e *Engine) nameOf(command string) string {
	cfg := e.configLayouts.Load()
	if cfg == nil || command == "" {
		return ""
	}

	for _, choice := range choicesOf(*cfg) {
		if choice.command == command {
			return choice.name
		}
	}

	return layoutName(command)
}

// choicesOf is the layouts cfg names, and the other scripts beside them that
// can be run, by name. A second layout of the same name gets a number, and so
// does one named as a word that ChooseLayout takes.
func choicesOf(cfg config.TilingConfig) []choice {
	var (
		choices []choice
		files   []string
	)

	add := func(command string) {
		name := layoutName(command)
		words := []string{action.LayoutNext, action.LayoutPrev, action.LayoutDefault}

		taken := func() bool {
			return slices.Contains(words, name) ||
				slices.ContainsFunc(choices, func(c choice) bool { return c.name == name })
		}

		for number := 2; taken(); number++ {
			name = fmt.Sprintf("%s-%d", layoutName(command), number)
		}

		choices = append(choices, choice{name: name, command: command})
	}

	for _, command := range LayoutCommands(cfg) {
		add(command)

		if file := layoutFile(command); file != "" {
			files = append(files, file)
		}
	}

	for _, file := range slices.Clone(files) {
		entries, err := os.ReadDir(filepath.Dir(file))
		if err != nil {
			continue
		}

		for _, entry := range entries {
			beside := filepath.Join(filepath.Dir(file), entry.Name())
			if slices.Contains(files, beside) || !isLayoutScript(beside) {
				continue
			}

			files = append(files, beside)
			add(shellexec.Quote(beside))
		}
	}

	slices.SortFunc(choices, func(a, b choice) int { return strings.Compare(a.name, b.name) })

	return choices
}

// isLayoutScript reports whether the user can run file as a layout.
func isLayoutScript(file string) bool {
	name := filepath.Base(file)
	if !isScript(name) || strings.TrimSuffix(name, filepath.Ext(name)) == sharedScript {
		return false
	}

	info, err := os.Stat(file)

	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}
