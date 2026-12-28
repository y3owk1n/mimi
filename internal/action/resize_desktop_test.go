package action_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/geometry"
)

// desktopWithOneWindow builds a desktop holding a single 200x200 window,
// frontmost, on a 1000x1000 screen.
func desktopWithOneWindow() *fakeDesktop {
	desktop := desktopWithWindows(1, 0)
	desktop.windows[0].frame = geometry.Rect{X: 10, Y: 10, W: 200, H: 200}
	desktop.screen = geometry.Screen{
		Visible:       geometry.Rect{X: 0, Y: 0, W: 1000, H: 1000},
		PrimaryHeight: 1000,
	}

	return desktop
}

// TestExecutor_ResizeWindow_WritesTheResizedFrame checks that the read, the
// geometry and the write are joined up — that a resize reaches the window at
// all. What the geometry computes is internal/geometry's own business, and is
// covered there.
func TestExecutor_ResizeWindow_WritesTheResizedFrame(t *testing.T) {
	t.Parallel()

	desktop := desktopWithOneWindow()

	err := action.NewExecutor(desktop).ExecuteCommand(
		resizeCommandFor(t, action.ResizeWindowArgs{Width: 400, WidthSet: true}),
	)
	if err != nil {
		t.Fatalf("ExecuteCommand(resize_window) error = %v, want nil", err)
	}

	if got := desktop.windows[0].frame.W; got != 400 {
		t.Fatalf("window width = %v, want 400", got)
	}

	// Resizing never moves a window between spaces, so it must not touch the
	// systray's workspace title the way space and move_window_to_space do.
	wantRefreshCalls(t, desktop, 0)
}

// TestExecutor_MaximizeWindow_GoesBackTheSecondTime pins maximize_window's
// toggle. The size it goes back to is the one the user had, also when another
// action resized the window in between. A window the user moved is filled again.
func TestExecutor_MaximizeWindow_GoesBackTheSecondTime(t *testing.T) {
	t.Parallel()

	desktop := desktopWithOneWindow()
	executor := action.NewExecutor(desktop)
	had := desktop.windows[0].frame

	run := func(cmd action.Command) geometry.Rect {
		t.Helper()

		err := executor.ExecuteCommand(cmd)
		if err != nil {
			t.Fatalf("ExecuteCommand(%s) error = %v", cmd.Name, err)
		}

		return desktop.windows[0].frame
	}

	maximize := action.NewWindowCommand(action.NameMaximizeWindow, 0)

	full := run(maximize)
	if full == had || run(maximize) != had {
		t.Fatalf("maximize_window twice: %+v then %+v, want back at %+v",
			full, desktop.windows[0].frame, had)
	}

	run(action.Command{
		Name:       action.NameMoveWindow,
		MoveWindow: action.MoveWindowArgs{Direction: directionLeft},
	})

	if run(maximize) != full || run(maximize) != had {
		t.Fatalf("maximize_window after move_window: %+v, want back at %+v",
			desktop.windows[0].frame, had)
	}

	run(action.Command{
		Name:       action.NameMoveWindow,
		MoveWindow: action.MoveWindowArgs{Direction: directionLeft},
	})

	restore, err := action.NewResizeWindowCommand(
		action.ResizeWindowArgs{Preset: action.RestoreSize},
	)
	if err != nil {
		t.Fatalf("NewResizeWindowCommand(restore) error = %v", err)
	}

	if got := run(restore); got != had {
		t.Fatalf("resize_window restore = %+v, want %+v", got, had)
	}

	if executor.ExecuteCommand(restore) == nil {
		t.Fatal("resize_window restore a second time = nil, want an error")
	}

	run(maximize)

	desktop.windows[0].frame.X += 50

	if got := run(maximize); got != full {
		t.Fatalf("maximize_window on a window moved since = %+v, want %+v", got, full)
	}
}

// TestExecutor_MaximizeWindow_GoesBackAfterAFailedTry pins that a window that
// refuses to go back can still go back on the next press.
func TestExecutor_MaximizeWindow_GoesBackAfterAFailedTry(t *testing.T) {
	t.Parallel()

	desktop := desktopWithOneWindow()
	executor := action.NewExecutor(desktop)
	had := desktop.windows[0].frame
	maximize := action.NewWindowCommand(action.NameMaximizeWindow, 0)

	err := executor.ExecuteCommand(maximize)
	if err != nil {
		t.Fatalf("maximize_window error = %v", err)
	}

	desktop.windows[0].setFrameErr = derrors.New(derrors.CodeAccessibilityFailed, "refused")

	err = executor.ExecuteCommand(maximize)
	if err == nil {
		t.Fatal("maximize_window reported no error for a window that refused")
	}

	desktop.windows[0].setFrameErr = nil

	err = executor.ExecuteCommand(maximize)
	if err != nil || desktop.windows[0].frame != had {
		t.Fatalf("maximize_window = %+v, %v, want back at %+v", desktop.windows[0].frame, err, had)
	}
}

// slowDesktop reports a window's old frame for a while after a write, as the
// window server does, and rounds widths down, as a terminal does.
type slowDesktop struct {
	*fakeDesktop

	// halfway is how long a window stays at a size between the old one and
	// the new one, as in an application that is busy.
	halfway time.Duration

	old     geometry.Rect
	written time.Time
}

func (d *slowDesktop) WindowFrame(windowID action.WindowID) (geometry.Rect, error) {
	since := time.Since(d.written)
	if since < 15*time.Millisecond {
		return d.old, nil
	}

	frame, err := d.fakeDesktop.WindowFrame(windowID)
	if since < 15*time.Millisecond+d.halfway {
		frame.W -= 24
	}

	return frame, err
}

func (d *slowDesktop) SetWindowFrame(windowID action.WindowID, frame geometry.Rect) error {
	d.old, _ = d.fakeDesktop.WindowFrame(windowID)
	d.written = time.Now()
	frame.W = float64(int(frame.W) / 7 * 7)

	return d.fakeDesktop.SetWindowFrame(windowID, frame)
}

// TestExecutor_MaximizeWindow_GoesBackWhenTheWindowLandsLate pins the toggle on
// a real window, which lands after the action returns and at a size of its own.
func TestExecutor_MaximizeWindow_GoesBackWhenTheWindowLandsLate(t *testing.T) {
	t.Parallel()

	for name, halfway := range map[string]time.Duration{
		"at once":                 0,
		"after a size in between": 80 * time.Millisecond,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				desktop := &slowDesktop{fakeDesktop: desktopWithOneWindow(), halfway: halfway}
				desktop.windows[0].frame.W = 210
				had := desktop.windows[0].frame
				executor := action.NewExecutor(desktop)

				for press := range 2 {
					err := executor.ExecuteCommand(
						action.NewWindowCommand(action.NameMaximizeWindow, 0),
					)
					if err != nil {
						t.Fatalf("maximize_window, press %d: error = %v", press+1, err)
					}

					time.Sleep(time.Second)
				}

				if got := desktop.windows[0].frame; got != had {
					t.Fatalf("maximize_window twice = %+v, want back at %+v", got, had)
				}
			})
		})
	}
}

// TestExecutor_RestoreWindow_GoesBackAfterASmallShrink pins that a shrink of
// fewer points than the size in between undershoots by is still followed.
func TestExecutor_RestoreWindow_GoesBackAfterASmallShrink(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		desktop := &slowDesktop{fakeDesktop: desktopWithOneWindow(), halfway: 80 * time.Millisecond}
		desktop.windows[0].frame.W = 210
		had := desktop.windows[0].frame
		executor := action.NewExecutor(desktop)

		for _, args := range []action.ResizeWindowArgs{
			{DW: -10, DWSet: true},
			{Preset: action.RestoreSize},
		} {
			err := executor.ExecuteCommand(resizeCommandFor(t, args))
			if err != nil {
				t.Fatalf("resize_window %+v: error = %v", args, err)
			}

			time.Sleep(time.Second)
		}

		if got := desktop.windows[0].frame; got != had {
			t.Fatalf("restore after a small shrink = %+v, want %+v", got, had)
		}
	})
}

// TestExecutor_MaximizeWindow_FillsAgainAfterAMoveRightAfterIt pins that a
// window the user moves while it still settles counts as moved, so the next
// maximize fills the display.
func TestExecutor_MaximizeWindow_FillsAgainAfterAMoveRightAfterIt(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		desktop := &slowDesktop{fakeDesktop: desktopWithOneWindow()}
		maximize := action.NewWindowCommand(action.NameMaximizeWindow, 0)
		executor := action.NewExecutor(desktop)

		err := executor.ExecuteCommand(maximize)
		if err != nil {
			t.Fatalf("maximize_window: error = %v", err)
		}

		time.Sleep(60 * time.Millisecond)

		filled, _ := desktop.WindowFrame(desktop.windows[0].id)
		moved := filled
		moved.X += 40

		err = desktop.fakeDesktop.SetWindowFrame(desktop.windows[0].id, moved)
		if err != nil {
			t.Fatalf("SetWindowFrame() error = %v", err)
		}

		time.Sleep(time.Second)

		err = executor.ExecuteCommand(maximize)
		if err != nil {
			t.Fatalf("maximize_window after the move: error = %v", err)
		}

		time.Sleep(time.Second)

		if got := desktop.windows[0].frame; got != filled {
			t.Fatalf("maximize_window after a move = %+v, want %+v", got, filled)
		}
	})
}

func TestExecutor_ResizeWindow_ErrorPaths(t *testing.T) {
	t.Parallel()

	failure := derrors.New(derrors.CodeAccessibilityFailed, "macOS said no")

	cases := []struct {
		name     string
		breakIt  func(*fakeDesktop)
		wantCode derrors.Code
	}{
		{
			name:     "the window frame cannot be read",
			breakIt:  func(d *fakeDesktop) { d.windows[0].frameErr = failure },
			wantCode: derrors.CodeActionFailed,
		},
		{
			// The desktop is the one that knows which of the screen reads
			// behind ScreenAt failed, so its error reaches the user as it is.
			name:     "the screen cannot be read",
			breakIt:  func(d *fakeDesktop) { d.screenErr = failure },
			wantCode: derrors.CodeAccessibilityFailed,
		},
		{
			// A refused write is the desktop's own failure too, and likewise
			// reaches the user with the code the desktop gave it.
			name:     "the frame cannot be written",
			breakIt:  func(d *fakeDesktop) { d.windows[0].setFrameErr = failure },
			wantCode: derrors.CodeAccessibilityFailed,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			desktop := desktopWithOneWindow()
			before := desktop.windows[0].frame

			testCase.breakIt(desktop)

			err := action.NewExecutor(desktop).
				ResizeWindow(geometry.Request{Preset: presetFor(t, presetFill)}, action.WindowArgs{})
			if err == nil {
				t.Fatal("ResizeWindow() error = nil, want an error")
			}

			if !derrors.IsCode(err, testCase.wantCode) {
				t.Fatalf("ResizeWindow() error = %v, want code %s", err, testCase.wantCode)
			}

			if desktop.windows[0].frame != before {
				t.Fatalf(
					"window frame = %+v, want it left at %+v",
					desktop.windows[0].frame,
					before,
				)
			}
		})
	}
}
