package tiling

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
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
	cfg := e.base.Load()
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

	if e.base.Load() == nil {
		return NoChoices(), nil
	}

	place, err := e.placeInFrontLocked()
	if err != nil {
		return Choices{}, err
	}

	return e.choicesLocked(place), nil
}

// ChooseLayout switches the space in front to the layout name, or to the next,
// the previous or the configured one, and lays its windows out. The choice
// lasts until the daemon restarts or the config names other layouts.
func (e *Engine) ChooseLayout(ctx context.Context, name string) (Choices, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	err := e.refusalLocked()
	if err != nil {
		return Choices{}, err
	}

	place, err := e.placeInFrontLocked()
	if err != nil {
		return Choices{}, err
	}

	now := e.choicesLocked(place)
	name = now.resolve(name)

	base := *e.base.Load()
	choices := choicesOf(base)

	wanted := slices.IndexFunc(choices, func(c choice) bool { return c.name == name })
	if wanted < 0 {
		return Choices{}, derrors.Newf(
			derrors.CodeInvalidInput,
			"there is no layout %q (there is: %s)",
			name,
			strings.Join(now.Layouts, ", "),
		)
	}

	if name == now.Current {
		return now, nil
	}

	e.chosen = slices.DeleteFunc(e.chosen, func(target config.LayoutTarget) bool {
		return target.Matches(place.Display, place.Space)
	})

	if choices[wanted].command != base.LayoutFor(place.Display, place.Space) {
		place.Layout = choices[wanted].command
		e.chosen = append(e.chosen, place)
	}

	e.applyConfigLocked(base, e.shell)

	return e.choicesLocked(place), e.passLocked(ctx, Event{Kind: EventReload})
}

// applyConfigLocked makes the engine run base, with the layouts the user chose
// over it. It returns the kind of the pass this calls for, or "" for none. The
// caller holds the lock.
func (e *Engine) applyConfigLocked(base config.TilingConfig, shell string) string {
	e.base.Store(&base)

	cfg := base
	cfg.Layouts = slices.Concat(base.Layouts, e.chosen)

	wasEnabled, hadLayouts, hadConfig := e.configuredOn, layoutSignature(e.layouts), e.configured
	hadBar, hadRules := e.layouts.Stackbar, e.layouts.Rules

	e.configuredOn = cfg.Enabled
	if !cfg.Enabled {
		e.paused.Store(false)
	}

	e.enabled.Store(cfg.Enabled && !e.paused.Load())
	e.tellModeLocked()
	e.layouts = cfg
	e.gap = cfg.Gap

	rules, err := config.CompileRules(cfg.Rules)
	if err != nil {
		// Load validated every rule, so a bad one reached the engine some
		// other way. The layout then sees every window.
		e.logger.Warnw("rules rejected", "err", err)
	}

	e.rules = rules

	e.asks.named(cfg)

	e.configuredAnimation = nil
	if cfg.Animation.Enabled {
		e.configuredAnimation = &action.Animation{
			DurationMS: cfg.Animation.DurationMS,
			Easing:     cfg.Animation.Easing,
		}
	}

	e.configured = true
	e.shell = shell
	e.commandTimeout = time.Duration(cfg.CommandTimeoutSecs) * time.Second
	e.onDrag.Store(cfg.RelayoutOnDrag)
	e.settle = time.Duration(cfg.DebounceMS) * time.Millisecond

	// A resident layout survives a reload that leaves it as it was: what it
	// runs, and how. Anything else stops it, and the next pass starts what
	// the config names now. Each distinct command line is one program.
	timeout := time.Duration(cfg.TimeoutSecs) * time.Second
	resident := cfg.Enabled && cfg.LayoutMode == config.LayoutModeResident

	e.programs = make(map[string]Layout)

	for _, command := range LayoutCommands(cfg) {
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

	switch {
	case cfg.Enabled && (!wasEnabled || hadLayouts != layoutSignature(cfg)):
		e.logger.Infow("enabled",
			"mode", cfg.LayoutMode,
			"layouts", len(LayoutCommands(cfg)),
			"on_drag", cfg.RelayoutOnDrag,
			"animated", cfg.Animation.Enabled,
		)
	case !cfg.Enabled && wasEnabled:
		e.logger.Info("disabled")
	}

	if hadLayouts != layoutSignature(cfg) {
		e.setFailureLocked(nil)
	}

	// The tab bar's height comes off the windows, and a rule may take one in or
	// out, so a change to either lays them out again. A pause ends with a pass of
	// its own.
	if !cfg.Enabled || e.paused.Load() ||
		(wasEnabled && hadLayouts == layoutSignature(cfg) && hadBar == cfg.Stackbar &&
			reflect.DeepEqual(hadRules, cfg.Rules)) {
		return ""
	}

	if !hadConfig {
		return EventStartup
	}

	return EventReload
}

// resolve is the layout that name stands for.
func (c Choices) resolve(name string) string {
	var step int

	switch name {
	case action.LayoutDefault:
		return c.Default
	case action.LayoutNext:
		step = 1
	case action.LayoutPrev:
		step = len(c.Layouts) - 1
	default:
		return name
	}

	if len(c.Layouts) == 0 {
		return ""
	}

	return c.Layouts[(max(slices.Index(c.Layouts, c.Current), 0)+step)%len(c.Layouts)]
}

// placeInFrontLocked is the space in front on the display with the window in
// front, or on the main display when no window is. The caller holds the lock.
func (e *Engine) placeInFrontLocked() (config.LayoutTarget, error) {
	var place config.LayoutTarget

	err := e.run(func() error {
		displays, err := e.desktop.Displays()
		if err != nil || len(displays) == 0 {
			return err
		}

		spaces, err := e.desktop.ActiveSpaces()
		if err != nil {
			return err
		}

		windows, err := e.desktop.Windows()
		if err != nil {
			return err
		}

		display := displays[0]

		if windows.Focused >= 0 && windows.Focused < len(windows.Windows) {
			if found, ok := action.DisplayOf(windows.Windows[windows.Focused].Frame, displays); ok {
				display = found
			}
		}

		place = config.LayoutTarget{Display: display.Index, Space: spaces[display.ID]}

		return nil
	})

	return place, err
}

func (e *Engine) choicesLocked(place config.LayoutTarget) Choices {
	base := *e.base.Load()
	choices := choicesOf(base)

	nameOf := func(command string) string {
		for _, choice := range choices {
			if choice.command == command {
				return choice.name
			}
		}

		return ""
	}

	found := Choices{
		Current: nameOf(e.layouts.LayoutFor(place.Display, place.Space)),
		Default: nameOf(base.LayoutFor(place.Display, place.Space)),
		Layouts: make([]string, 0, len(choices)),
	}
	for _, choice := range choices {
		found.Layouts = append(found.Layouts, choice.name)
	}

	return found
}

// choicesOf is the layouts cfg names, and the other scripts beside them that
// can be run, by name.
func choicesOf(cfg config.TilingConfig) []choice {
	var (
		choices []choice
		files   []string
	)

	add := func(name, command string) {
		if !slices.ContainsFunc(choices, func(c choice) bool { return c.name == name }) {
			choices = append(choices, choice{name: name, command: command})
		}
	}

	for _, command := range LayoutCommands(cfg) {
		add(layoutName(command), command)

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
			add(layoutName(shellexec.Quote(beside)), shellexec.Quote(beside))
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
