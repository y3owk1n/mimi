package tiling //nolint:testpackage // sets the resize grace, as resize_test does

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/events"
)

// TestEngine_Run_WaitsForTheMouseBeforeLayingOutADrag pins that a drag
// which settles while the button is still held runs no pass until the
// release, however long the user pauses.
func TestEngine_Run_WaitsForTheMouseBeforeLayingOutADrag(t *testing.T) {
	t.Parallel()

	desktop := &snappingDesktop{frame: action.Frame{Width: 500, Height: 500}}
	engine := New(desktop, nil, nil)
	engine.resizeGrace = 50 * time.Millisecond
	engine.Update(config.TilingConfig{
		Enabled:        true,
		RelayoutOnDrag: true,
		DebounceMS:     10,
		TimeoutSecs:    5,
		Layout: `jq -c '{frames: [{number: 1, frame: {x: 0, y: 0, width: 800, height: 800}}], ` +
			`state: {last: .event.kind}}'`,
	}, "/bin/sh")

	var held atomic.Bool

	held.Store(true)
	engine.SetMouse(held.Load)

	ctx := t.Context()

	sub := make(chan events.Event, 4)

	go engine.Run(ctx, sub)

	// The startup pass places the window; past the grace, the user drags
	// it and pauses with the button down.
	waitForCount(t, desktop, 1)
	time.Sleep(engine.resizeGrace)
	desktop.move(300)

	sub <- events.Event{Kind: events.WindowMove, PID: 10}

	time.Sleep(100 * time.Millisecond)

	if applies := desktop.count(); applies != 1 {
		t.Fatalf("the drag was laid out %d times while the button was held, want none", applies-1)
	}

	held.Store(false)
	waitForCount(t, desktop, 2)
}

// TestEngine_Run_LeavesAWindowAloneWhileItIsDragged pins that an event raised
// during a drag, such as the activation that grabbing the window causes, does
// not pull the window back, and that the drop still reaches the layout as a
// drag.
func TestEngine_Run_LeavesAWindowAloneWhileItIsDragged(t *testing.T) {
	t.Parallel()

	seen := filepath.Join(t.TempDir(), "kinds")
	desktop := &snappingDesktop{frame: action.Frame{Width: 500, Height: 500}}
	engine := New(desktop, nil, nil)
	engine.resizeGrace = 50 * time.Millisecond
	engine.Update(config.TilingConfig{
		Enabled:        true,
		RelayoutOnDrag: true,
		DebounceMS:     10,
		TimeoutSecs:    5,
		Layout:         `tee -a ` + seen + ` | ` + placeOneWindow,
	}, "/bin/sh")

	var held atomic.Bool

	engine.SetMouse(held.Load)

	sub := make(chan events.Event, 4)

	go engine.Run(t.Context(), sub)

	waitForCount(t, desktop, 1)
	time.Sleep(2 * engine.resizeGrace)
	held.Store(true)
	desktop.move(300)

	sub <- events.Event{Kind: events.AppActivate, PID: 10}

	time.Sleep(200 * time.Millisecond)

	if applies := desktop.count(); applies != 1 {
		t.Fatalf("laid out %d times while the window was dragged, want none", applies-1)
	}

	held.Store(false)
	waitForCount(t, desktop, 2)

	inputs, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(inputs), `"kind":"window_move"`) {
		t.Error("the drop reached the layout as another event, want window_move")
	}
}

// TestEngine_Run_GivesWayToADragThatBeginsUnderAPass pins that a pass whose
// layout was already running when the user began to drag writes nothing.
func TestEngine_Run_GivesWayToADragThatBeginsUnderAPass(t *testing.T) {
	t.Parallel()

	started := filepath.Join(t.TempDir(), "started")
	desktop := &snappingDesktop{frame: action.Frame{Width: 500, Height: 500}}
	engine := New(desktop, nil, nil)
	engine.resizeGrace = 50 * time.Millisecond
	engine.Update(config.TilingConfig{
		Enabled:        true,
		RelayoutOnDrag: true,
		DebounceMS:     10,
		TimeoutSecs:    5,
		Layout:         `echo >> ` + started + `; sleep 0.2; ` + placeOneWindow,
	}, "/bin/sh")

	var held atomic.Bool

	engine.SetMouse(held.Load)

	sub := make(chan events.Event, 4)

	go engine.Run(t.Context(), sub)

	waitForCount(t, desktop, 1)
	time.Sleep(2 * engine.resizeGrace)

	sub <- events.Event{Kind: events.AppActivate, PID: 10}

	deadline := time.Now().Add(2 * time.Second)

	for runs := 0; runs < 2 && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		lines, _ := os.ReadFile(started)
		runs = strings.Count(string(lines), "\n")
	}

	held.Store(true)
	desktop.move(300)
	time.Sleep(400 * time.Millisecond)

	if applies := desktop.count(); applies != 1 {
		t.Fatalf("laid out %d times over the drag, want none", applies-1)
	}

	held.Store(false)
	waitForCount(t, desktop, 2)
}

// numberedDesktop is snappingDesktop with a window whose number can change, as
// it does when another native tab comes to the front.
type numberedDesktop struct {
	*snappingDesktop

	number atomic.Uint32
	// away is whether another space is in front, without the window.
	away atomic.Bool
}

func (d *numberedDesktop) Windows() (action.WindowsInfo, error) {
	windows, err := d.snappingDesktop.Windows()
	windows.Windows[0].Number = d.number.Load()

	if d.away.Load() {
		return action.WindowsInfo{Focused: -1}, err
	}

	return windows, err
}

// TestEngine_Run_KeepsADropMadeWhileTheLayoutRuns pins that a drag which begins
// and ends during one layout run still reaches the layout, along with the
// window replacement the abandoned run was told of.
func TestEngine_Run_KeepsADropMadeWhileTheLayoutRuns(t *testing.T) {
	t.Parallel()

	seen := filepath.Join(t.TempDir(), "inputs")
	desktop := &numberedDesktop{
		snappingDesktop: &snappingDesktop{frame: action.Frame{Width: 500, Height: 500}},
	}
	desktop.number.Store(1)

	engine := New(desktop, nil, nil)
	engine.resizeGrace = 50 * time.Millisecond
	engine.Update(config.TilingConfig{
		Enabled:        true,
		RelayoutOnDrag: true,
		DebounceMS:     10,
		TimeoutSecs:    5,
		Layout: `(cat; echo) | tee -a ` + seen + ` | (sleep 0.2; jq -c '{frames: [.windows[] | ` +
			`{number, frame: {x: 0, y: 0, width: 800, height: 800}}]}')`,
	}, "/bin/sh")

	var releasedAt atomic.Int64

	engine.SetMouse(func() bool { return false })
	engine.SetMouseUp(func() time.Duration {
		return time.Since(time.UnixMilli(releasedAt.Load()))
	})

	sub := make(chan events.Event, 4)

	go engine.Run(t.Context(), sub)

	waitForCount(t, desktop.snappingDesktop, 1)
	time.Sleep(2 * engine.resizeGrace)
	desktop.number.Store(2)

	sub <- events.Event{Kind: events.WindowFocus, PID: 10}

	waitForInputs(t, seen, 2)
	desktop.move(300)
	releasedAt.Store(time.Now().UnixMilli())
	waitForCount(t, desktop.snappingDesktop, 2)

	last := waitForInputs(t, seen, 3)
	for _, want := range []string{
		`"kind":"window_move"`, `"replaced":[{"window":2,"was":1}]`,
	} {
		if !strings.Contains(last, want) {
			t.Errorf("the input after the drop lacks %s: %s", want, last)
		}
	}
}

// TestEngine_Run_DoesNotRepeatAFailedPass pins that a layout that fails runs
// once per event, and that the log says it failed.
func TestEngine_Run_DoesNotRepeatAFailedPass(t *testing.T) {
	t.Parallel()

	runs := filepath.Join(t.TempDir(), "runs")
	core, logs := observer.New(zap.WarnLevel)
	desktop := &snappingDesktop{frame: action.Frame{Width: 500, Height: 500}}
	engine := New(desktop, nil, zap.New(core).Sugar())
	engine.Update(config.TilingConfig{
		Enabled:     true,
		DebounceMS:  10,
		TimeoutSecs: 5,
		Layout:      `echo run >> ` + runs + `; exit 1`,
	}, "/bin/sh")

	go engine.Run(t.Context(), make(chan events.Event))

	failed := func() int { return logs.FilterMessage("pass failed").Len() }

	for deadline := time.Now().Add(10 * time.Second); failed() == 0; {
		if time.Now().After(deadline) {
			t.Fatal("the log says nothing of the failed pass")
		}

		time.Sleep(5 * time.Millisecond)
	}

	// Long enough for many more passes, were the first one repeated.
	time.Sleep(300 * time.Millisecond)

	seen, err := os.ReadFile(runs)
	if err != nil {
		t.Fatal(err)
	}

	if got := strings.Count(string(seen), "run"); got != 1 || failed() != 1 {
		t.Errorf("ran %d times and logged %d failures for one event, want 1 each", got, failed())
	}
}

// TestEngine_Run_TellsOfAReplacementAfterASpaceSwitch pins that a replacement
// an abandoned run found waits for the window, when the next run is on a space
// without it.
func TestEngine_Run_TellsOfAReplacementAfterASpaceSwitch(t *testing.T) {
	t.Parallel()

	seen := filepath.Join(t.TempDir(), "inputs")
	// The layout answers once this file is gone, so its second run lasts until
	// the drag has begun.
	hold := filepath.Join(t.TempDir(), "hold")
	desktop := &numberedDesktop{
		snappingDesktop: &snappingDesktop{frame: action.Frame{Width: 500, Height: 500}},
	}
	desktop.number.Store(1)

	engine := New(desktop, nil, nil)
	engine.resizeGrace = 50 * time.Millisecond
	engine.Update(config.TilingConfig{
		Enabled:        true,
		RelayoutOnDrag: true,
		DebounceMS:     10,
		TimeoutSecs:    5,
		Layout: `(cat; echo) | tee -a ` + seen + ` | (while [ -e ` + hold + ` ]; do sleep 0.01; done; ` +
			`jq -c '{frames: [.windows[] | ` +
			`{number, frame: {x: 0, y: 0, width: 800, height: 800}}]}')`,
	}, "/bin/sh")

	var held atomic.Bool

	engine.SetMouse(held.Load)

	sub := make(chan events.Event, 4)

	go engine.Run(t.Context(), sub)

	waitForCount(t, desktop.snappingDesktop, 1)
	time.Sleep(2 * engine.resizeGrace)
	desktop.number.Store(2)

	err := os.WriteFile(hold, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	sub <- events.Event{Kind: events.WindowFocus, PID: 10}

	waitForInputs(t, seen, 2)
	held.Store(true)
	desktop.move(300)

	err = os.Remove(hold)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(300 * time.Millisecond)
	desktop.away.Store(true)
	held.Store(false)
	time.Sleep(400 * time.Millisecond)
	desktop.away.Store(false)

	sub <- events.Event{Kind: events.WorkspaceChanged}

	waitForCount(t, desktop.snappingDesktop, 2)

	inputs, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(inputs), `"replaced":[{"window":2,"was":1}]`) ||
		strings.Count(string(inputs), `"replaced"`) != 2 {
		t.Errorf("want the replacement in the abandoned run and in the one after it: %s", inputs)
	}
}

// waitForInputs waits until the layout has been given count inputs, and returns
// the last one.
func waitForInputs(t *testing.T, path string, count int) string {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		data, _ := os.ReadFile(path)

		lines := strings.SplitAfter(string(data), "\n")
		if len(lines) > count {
			return lines[count-1]
		}

		time.Sleep(5 * time.Millisecond)
	}

	t.Fatalf("the layout was not given %d inputs", count)

	return ""
}

// TestEngine_Run_HoldsAPassWhileMissionControlIsUp pins that an event
// raised while Mission Control is up runs no pass until it closes, and
// then runs one.
func TestEngine_Run_HoldsAPassWhileMissionControlIsUp(t *testing.T) {
	t.Parallel()

	desktop := &snappingDesktop{frame: action.Frame{Width: 500, Height: 500}}
	engine := New(desktop, nil, nil)
	engine.Update(config.TilingConfig{
		Enabled:     true,
		DebounceMS:  10,
		TimeoutSecs: 5,
		Layout:      placeOneWindow,
	}, "/bin/sh")

	var mcUp atomic.Bool

	engine.SetMissionControl(mcUp.Load)

	sub := make(chan events.Event, 4)

	go engine.Run(t.Context(), sub)

	waitForCount(t, desktop, 1)
	mcUp.Store(true)

	sub <- events.Event{Kind: events.AppActivate, PID: 10}

	time.Sleep(300 * time.Millisecond)

	if applies := desktop.count(); applies != 1 {
		t.Fatalf("laid out %d times while Mission Control was up, want none", applies-1)
	}

	mcUp.Store(false)
	waitForCount(t, desktop, 2)
}

// TestEngine_Run_RemembersNoThumbnailFrame pins that the engine does not
// store a thumbnail frame as the window's placed frame. A resize event
// arrives while Mission Control is up, within the resize grace after a
// pass. If the engine stored the thumbnail frame, the next event after
// Mission Control closes would take the window's real frame for a user's
// resize and run a pass.
func TestEngine_Run_RemembersNoThumbnailFrame(t *testing.T) {
	t.Parallel()

	desktop := &snappingDesktop{frame: action.Frame{Width: 500, Height: 500}}
	engine := New(desktop, nil, nil)
	engine.resizeGrace = 300 * time.Millisecond
	engine.Update(config.TilingConfig{
		Enabled:        true,
		RelayoutOnDrag: true,
		DebounceMS:     10,
		TimeoutSecs:    5,
		Layout:         placeOneWindow,
	}, "/bin/sh")

	var mcUp atomic.Bool

	engine.SetMissionControl(mcUp.Load)

	sub := make(chan events.Event, 4)

	go engine.Run(t.Context(), sub)

	// The engine reads back the startup pass's frames first. Mission
	// Control then opens within the resize grace.
	waitForCount(t, desktop, 1)
	time.Sleep(50 * time.Millisecond)

	mcUp.Store(true)
	desktop.drag(-300)

	sub <- events.Event{Kind: events.WindowResize, PID: 10}

	time.Sleep(engine.resizeGrace)
	desktop.drag(300)
	mcUp.Store(false)
	time.Sleep(300 * time.Millisecond)

	sub <- events.Event{Kind: events.WindowResize, PID: 10}

	time.Sleep(300 * time.Millisecond)

	if applies := desktop.count(); applies != 1 {
		t.Fatalf("laid out %d times after Mission Control closed, want none", applies-1)
	}
}

// placeOneWindow is a layout that places window 1 at 800 by 800 in the
// display's corner, whatever it is given.
const placeOneWindow = `jq -c '{frames: [{number: 1, frame: {x: 0, y: 0, width: 800, height: 800}}]}'`

// waitForCount waits for the desktop to have been written count times.
func waitForCount(t *testing.T, desktop *snappingDesktop, count int) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if desktop.count() >= count {
			return
		}

		time.Sleep(5 * time.Millisecond)
	}

	t.Fatalf("waited for %d applies, have %d", count, desktop.count())
}
