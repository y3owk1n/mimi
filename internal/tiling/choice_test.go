package tiling_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// The layouts in layoutDir, by name.
const (
	boxesLayout = "boxes"
	rowsLayout  = "rows"
	wideLayout  = "wide"
)

// layoutDir is a directory of layouts, each placing window 1 with another width,
// beside files that are no layouts.
func layoutDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	for name, width := range map[string]string{boxesLayout + ".sh": "200", rowsLayout + ".sh": "300", wideLayout + ".sh": "400"} {
		script := "#!/bin/sh\n" + strings.ReplaceAll(
			`echo '{"frames":[{"number":1,"frame":{"x":0,"y":0,"width":WIDTH,"height":100}}]}'`,
			"WIDTH", width,
		)

		//nolint:gosec // a layout has to be executable
		err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700)
		if err != nil {
			t.Fatal(err)
		}
	}

	for name, mode := range map[string]os.FileMode{"rules.sh": 0o700, "README.md": 0o600} {
		err := os.WriteFile(filepath.Join(dir, name), nil, mode)
		if err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

// TestEngine_ChooseLayout_SwitchesTheSpaceInFront pins mimi tiling layout: it
// finds the scripts beside the configured one, runs the one asked for at once,
// leaves other spaces alone, and goes back to the config's with default.
func TestEngine_ChooseLayout_SwitchesTheSpaceInFront(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	desktop := newDesktop()
	engine := tiling.New(desktop, nil, nil)
	engine.Update(enabled(filepath.Join(layoutDir(t), rowsLayout+".sh")), shell)

	width := func() float64 {
		desktop.mu.Lock()
		defer desktop.mu.Unlock()

		return desktop.applied[len(desktop.applied)-1][0].Frame.Width
	}

	all := []string{boxesLayout, rowsLayout, wideLayout}

	for _, step := range []struct {
		name    string
		current string
		width   float64
	}{
		{boxesLayout, boxesLayout, 200},
		{"prev", wideLayout, 400},
		{"next", boxesLayout, 200},
		{"default", rowsLayout, 300},
	} {
		got, err := engine.ChooseLayout(ctx, step.name)
		if err != nil {
			t.Fatalf("ChooseLayout(%s) error = %v", step.name, err)
		}

		want := tiling.Choices{Current: step.current, Default: rowsLayout, Layouts: all}
		if !reflect.DeepEqual(got, want) || width() != step.width {
			t.Fatalf("ChooseLayout(%s) = %+v and width %v, want %+v and %v",
				step.name, got, width(), want, step.width)
		}
	}

	_, err := engine.ChooseLayout(ctx, wideLayout)
	if err != nil {
		t.Fatal(err)
	}

	desktop.mu.Lock()
	desktop.space = 3
	desktop.mu.Unlock()

	elsewhere, err := engine.Choices()
	if err != nil || elsewhere.Current != rowsLayout {
		t.Fatalf(
			"Choices() on another space = %+v, %v, want the layout of the config",
			elsewhere,
			err,
		)
	}

	_, err = engine.ChooseLayout(ctx, "rules")
	if err == nil || !strings.Contains(err.Error(), "boxes, rows, wide") {
		t.Fatalf("ChooseLayout(rules) error = %v, want the layouts there are", err)
	}
}

// TestEngine_ChooseLayout_GivesWayToTheConfig pins how long a switch lasts. A
// reload that leaves the layouts alone keeps it, and one that names another
// layout ends it.
func TestEngine_ChooseLayout_GivesWayToTheConfig(t *testing.T) {
	t.Parallel()

	dir := layoutDir(t)
	engine := tiling.New(newDesktop(), nil, nil)
	cfg := enabled(filepath.Join(dir, rowsLayout+".sh"))
	engine.Update(cfg, shell)

	_, err := engine.ChooseLayout(context.Background(), boxesLayout)
	if err != nil {
		t.Fatal(err)
	}

	for _, step := range []struct {
		change func(*config.TilingConfig)
		want   string
	}{
		{func(cfg *config.TilingConfig) { cfg.TimeoutSecs = 9 }, boxesLayout},
		{func(cfg *config.TilingConfig) { cfg.Layout = filepath.Join(dir, wideLayout+".sh") }, wideLayout},
	} {
		step.change(&cfg)
		engine.Update(cfg, shell)

		got, err := engine.Choices()
		if err != nil || got.Current != step.want {
			t.Fatalf("Choices() after a reload = %+v, %v, want %s", got, err, step.want)
		}
	}
}

// TestEngine_ChooseLayout_StaysWithItsSpace pins that a switch belongs to the
// space it was made on. Removing a space before it changes its number, and the
// space that has that number now keeps its own layout.
func TestEngine_ChooseLayout_StaysWithItsSpace(t *testing.T) {
	t.Parallel()

	desktop := newDesktop()
	engine := tiling.New(desktop, nil, nil)
	engine.Update(enabled(filepath.Join(layoutDir(t), rowsLayout+".sh")), shell)

	inFront := func(number int, id uint64) {
		desktop.mu.Lock()
		defer desktop.mu.Unlock()

		desktop.space = number
		desktop.spaceIDs = map[uint32]uint64{7: id}
	}

	inFront(2, 102)

	_, err := engine.ChooseLayout(context.Background(), wideLayout)
	if err != nil {
		t.Fatal(err)
	}

	for _, step := range []struct {
		number int
		id     uint64
		want   string
	}{{1, 102, wideLayout}, {2, 103, rowsLayout}} {
		inFront(step.number, step.id)

		got, err := engine.Choices()
		if err != nil || got.Current != step.want {
			t.Errorf("space %d, now number %d: Choices() = %+v, %v, want %s",
				step.id, step.number, got, err, step.want)
		}
	}
}

// TestEngine_ChooseLayout_DefaultLeavesAnUntiledSpaceAlone pins default on a
// space the config names no layout for, which is to run none there again.
func TestEngine_ChooseLayout_DefaultLeavesAnUntiledSpaceAlone(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	desktop := newDesktop()
	cfg := enabled("")
	cfg.Layouts = []config.LayoutTarget{
		{Space: 1, Layout: filepath.Join(layoutDir(t), rowsLayout+".sh")},
	}

	engine := tiling.New(desktop, nil, nil)
	engine.SetFrontmost(func() uint32 { return 1 })
	engine.Update(cfg, shell)

	got, err := engine.ChooseLayout(ctx, rowsLayout)
	if err != nil || got.Current != rowsLayout || engine.LayoutInFront() != rowsLayout {
		t.Fatalf("ChooseLayout(rows) = %+v, %v, with %q in front", got, err, engine.LayoutInFront())
	}

	ran := desktop.appliedCount()

	got, err = engine.ChooseLayout(ctx, "default")
	if err != nil || got.Current != "" || engine.LayoutInFront() != "" {
		t.Fatalf("ChooseLayout(default) = %+v, %v, with %q in front, want no layout",
			got, err, engine.LayoutInFront())
	}

	err = engine.Pass(ctx, tiling.Event{Kind: tiling.EventReload})
	if err != nil {
		t.Fatal(err)
	}

	if desktop.appliedCount() != ran {
		t.Fatal("the layout still places windows on a space that went back to none")
	}
}

// TestEngine_Choices_TellLayoutsOfOneNameApart pins that two scripts of the same
// name can both be chosen.
func TestEngine_Choices_TellLayoutsOfOneNameApart(t *testing.T) {
	t.Parallel()

	first := filepath.Join(layoutDir(t), rowsLayout+".sh")
	second := filepath.Join(layoutDir(t), rowsLayout+".sh")

	cfg := enabled(first)
	cfg.Layouts = []config.LayoutTarget{{Space: 2, Layout: second}}

	engine := tiling.New(newDesktop(), nil, nil)
	engine.Update(cfg, shell)

	got, err := engine.Choices()
	if err != nil || got.Current != "rows-2" || got.Default != "rows-2" {
		t.Fatalf("Choices() = %+v, %v, want rows-2 on the space with the second one", got, err)
	}

	got, err = engine.ChooseLayout(context.Background(), rowsLayout)
	if err != nil || got.Current != rowsLayout {
		t.Fatalf("ChooseLayout(rows) = %+v, %v, want the first one", got, err)
	}
}

// TestEngine_Choices_ListTheCommandsOfTheCurrentLayout pins the commands the
// answer carries, which are the ones the layout listed when it ran.
func TestEngine_Choices_ListTheCommandsOfTheCurrentLayout(t *testing.T) {
	t.Parallel()

	engine := tiling.New(newDesktop(), nil, nil)
	engine.Update(enabled(`echo '{"frames":[],"commands":["grow","ratio"]}'`), shell)

	err := engine.Pass(context.Background(), tiling.Event{Kind: tiling.EventReload})
	if err != nil {
		t.Fatal(err)
	}

	got, err := engine.Choices()
	if err != nil || !reflect.DeepEqual(got.Commands, []string{"grow", "ratio"}) {
		t.Fatalf("Choices() = %+v, %v, want the commands grow and ratio", got, err)
	}
}

// TestEngine_ChooseLayout_EndsTheTabsOfASpaceThatGoesBackToNone pins that going
// back to no layout takes the tab bar with it.
func TestEngine_ChooseLayout_EndsTheTabsOfASpaceThatGoesBackToNone(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	told := &heard{}
	cfg := enabled("")
	cfg.Layouts = []config.LayoutTarget{{Space: 1, Layout: stacking}}

	engine := tiling.New(twoWindowDesktop(), nil, nil)
	engine.SetStacks(told)
	engine.Update(cfg, shell)

	choices, err := engine.Choices()
	if err != nil || len(choices.Layouts) != 1 {
		t.Fatalf("Choices() = %+v, %v, want one layout", choices, err)
	}

	_, err = engine.ChooseLayout(ctx, choices.Layouts[0])
	if err != nil || len(told.last()) != 1 {
		t.Fatalf("a layout with a stack: %v, with %d tab bars, want 1", err, len(told.last()))
	}

	_, err = engine.ChooseLayout(ctx, "default")
	if err != nil || len(told.last()) != 0 {
		t.Fatalf("back to no layout: %v, with %d tab bars, want none", err, len(told.last()))
	}
}

// TestEngine_Choices_KeepTheCommandWordsFree pins that a script named as a word
// ChooseLayout takes is listed under a name that chooses it.
func TestEngine_Choices_KeepTheCommandWordsFree(t *testing.T) {
	t.Parallel()

	dir := layoutDir(t)

	err := os.Rename(filepath.Join(dir, wideLayout+".sh"), filepath.Join(dir, "next.sh"))
	if err != nil {
		t.Fatal(err)
	}

	engine := tiling.New(newDesktop(), nil, nil)
	engine.Update(enabled(filepath.Join(dir, rowsLayout+".sh")), shell)

	got, err := engine.ChooseLayout(context.Background(), "next-2")
	if err != nil || got.Current != "next-2" {
		t.Fatalf("ChooseLayout(next-2) = %+v, %v, want the script named next", got, err)
	}
}

// TestEngine_LayoutInFront_NamesTheLayoutOfTheSpace pins the name the menu shows
// after a switch when no tiled window is in front, as on an empty space.
func TestEngine_LayoutInFront_NamesTheLayoutOfTheSpace(t *testing.T) {
	t.Parallel()

	desktop := newDesktop()
	desktop.windows = action.WindowsInfo{Focused: -1}

	cfg := enabled(filepath.Join(layoutDir(t), rowsLayout+".sh"))
	engine := tiling.New(desktop, nil, nil)
	engine.SetFrontmost(func() uint32 { return 0 })
	engine.Update(cfg, shell)

	_, err := engine.ChooseLayout(context.Background(), wideLayout)
	if err != nil || engine.LayoutInFront() != wideLayout {
		t.Fatalf("after a switch: %v, with %q in front, want wide", err, engine.LayoutInFront())
	}

	cfg.TimeoutSecs = 9
	engine.Update(cfg, shell)

	if got := engine.LayoutInFront(); got != wideLayout {
		t.Fatalf("after a reload that keeps the switch: %q in front, want wide", got)
	}
}

// TestEngine_ChooseLayout_HandsFloatingWindowsOver pins that a window one layout
// floats reaches the next one in unmanaged. A layout that leaves it alone keeps
// it floating. One that repeats the list and places the window anyway has it.
func TestEngine_ChooseLayout_HandsFloatingWindowsOver(t *testing.T) {
	t.Parallel()

	const place = `{number: 1, frame: {x: 0, y: 0, width: 100, height: 100}}`

	dir := t.TempDir()
	for name, output := range map[string]string{
		"floats": `{frames: [], unmanaged: [1], state: {}}`,
		"keeps":  `{frames: [], unmanaged: .unmanaged, state: {}}`,
		"places": `{frames: [` + place + `], unmanaged: .unmanaged, state: {}}`,
	} {
		//nolint:gosec // a layout has to be executable
		err := os.WriteFile(
			filepath.Join(dir, name+".sh"), []byte("#!/bin/sh\njq -c '"+output+"'\n"), 0o700)
		if err != nil {
			t.Fatal(err)
		}
	}

	for next, want := range map[string]int{"keeps": 1, "places": 0} {
		ctx := context.Background()
		desktop := newDesktop()
		desktop.spaceIDs = map[uint32]uint64{7: 5000}

		engine := tiling.New(desktop, nil, nil)
		engine.Update(enabled(filepath.Join(dir, "floats.sh")), shell)

		err := engine.Pass(ctx, tiling.Event{Kind: created})
		if err != nil {
			t.Fatalf("Pass() error = %v", err)
		}

		_, err = engine.ChooseLayout(ctx, next)
		if err != nil {
			t.Fatalf("ChooseLayout(%s) error = %v", next, err)
		}

		if got := engine.State().Unmanaged; len(got) != want {
			t.Errorf("unmanaged after a switch to %s = %v, want %d", next, got, want)
		}
	}
}

// TestEngine_Reset_TilesTheFloatingWindowsInFront pins that a reset forgets the
// floating windows of the space in front now, which no pass may have seen yet,
// and leaves those of another space alone.
func TestEngine_Reset_TilesTheFloatingWindowsInFront(t *testing.T) {
	t.Parallel()

	desktop := newDesktop()
	engine := tiling.New(desktop, nil, nil)
	engine.Update(enabled(`jq -c '{frames: [], unmanaged: [.windows[].number], state: {}}'`), shell)

	show := func(number uint32) {
		desktop.mu.Lock()
		defer desktop.mu.Unlock()

		desktop.windows.Windows = []action.WindowEntry{
			{Number: number, PID: 10, Frame: action.Frame{Width: 100, Height: 100}},
		}
	}

	for _, number := range []uint32{1, 2} {
		show(number)

		err := engine.Pass(context.Background(), tiling.Event{Kind: created})
		if err != nil {
			t.Fatalf("Pass() error = %v", err)
		}
	}

	show(1)

	_, err := engine.Reset(false)
	if err != nil {
		t.Fatalf("Reset() error = %v", err)
	}

	if got := engine.State().Unmanaged; !reflect.DeepEqual(got, []uint32{2}) {
		t.Fatalf("unmanaged after a reset = %v, want [2]", got)
	}

	_, err = engine.Reset(true)
	if err != nil {
		t.Fatalf("Reset(all) error = %v", err)
	}

	if got := engine.State().Unmanaged; len(got) != 0 {
		t.Fatalf("unmanaged after a reset of every space = %v, want none", got)
	}
}
