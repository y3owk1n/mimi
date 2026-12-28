package tiling_test

import (
	"context"
	"slices"
	"testing"

	"github.com/y3owk1n/mimi/internal/tiling"
)

// TestEngine_Pause_LeavesTheWindowsAloneUntilResume pins what a pause is: no
// frame is written, whatever asks, the tab bars are gone, a config reload does
// not end it, and resuming lays the windows out again.
func TestEngine_Pause_LeavesTheWindowsAloneUntilResume(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	desktop := twoWindowDesktop()
	told := &heard{}

	engine := tiling.New(desktop, nil, nil)
	engine.SetStacks(told)

	var modes []tiling.Mode

	engine.OnModeChange(func(mode tiling.Mode) { modes = append(modes, mode) })
	engine.Update(enabled(stacking), shell)

	written := func() int {
		desktop.mu.Lock()
		defer desktop.mu.Unlock()

		return len(desktop.applied)
	}

	err := engine.Pass(ctx, tiling.Event{Kind: created})
	if err != nil || written() != 1 || len(told.last()) != 1 {
		t.Fatalf("Pass() = %v, %d writes, %d bars, want 1 and 1", err, written(), len(told.last()))
	}

	err = engine.Pause()
	if err != nil {
		t.Fatalf("Pause() error = %v", err)
	}

	if told.clears != 1 {
		t.Fatalf("Pause() cleared the bars %d times, want once, on every space", told.clears)
	}

	engine.Update(enabled(stacking), shell)

	err = engine.Pass(ctx, tiling.Event{Kind: created})
	if err != nil || written() != 1 || len(told.last()) != 0 {
		t.Fatalf("paused Pass() = %v, %d writes, %d bars, want 1 and 0",
			err, written(), len(told.last()))
	}

	err = engine.Command(ctx, tiling.Event{Kind: tiling.EventCommand, Name: "swap"})
	if err == nil {
		t.Fatal("Command() while paused = nil, want an error")
	}

	_, err = engine.StackOf(1)
	if err == nil {
		t.Fatal("StackOf() while paused = nil, want an error")
	}

	err = engine.Resume(ctx)
	if err != nil || engine.Paused() || written() != 2 || len(told.last()) != 1 {
		t.Fatalf("Resume() = %v, paused %t, %d writes, %d bars, want 2 and 1",
			err, engine.Paused(), written(), len(told.last()))
	}

	want := []tiling.Mode{tiling.ModeOff, tiling.ModeOn, tiling.ModePaused, tiling.ModeOn}
	if !slices.Equal(modes, want) {
		t.Errorf("the menu bar heard %v, want %v", modes, want)
	}
}
