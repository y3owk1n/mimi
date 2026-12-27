package tiling_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/tiling"
)

// TestEngine_Failure_NamesALayoutUntilItWorks pins what mimi status and the
// menu say of a layout that crashes: which one, its script, and the last line it
// wrote, until it answers again or the user pauses tiling.
func TestEngine_Failure_NamesALayoutUntilItWorks(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{config.LayoutModeOneshot, config.LayoutModeResident} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			script := filepath.Join(t.TempDir(), "grid.sh")
			write := func(body string) {
				t.Helper()

				err := os.WriteFile(script, []byte(body), 0o600)
				if err != nil {
					t.Fatal(err)
				}
			}

			var told []bool

			engine := tiling.New(newDesktop(), nil, nil)
			engine.OnFailure(func(failing bool) { told = append(told, failing) })

			cfg := enabled("sh " + script)
			cfg.LayoutMode = mode
			engine.Update(cfg, shell)

			write("echo Traceback >&2; echo 'NameError: gap' >&2; exit 1")

			for range 2 {
				err := engine.Pass(context.Background(), tiling.Event{Kind: created})
				if err == nil {
					t.Fatal("Pass() with a broken layout did not fail")
				}

				got := engine.Failure()
				if got == nil || got.Layout != "grid" || got.File != script ||
					got.Reason != "NameError: gap: exit status 1" &&
						got.Reason != "NameError: gap" {
					t.Fatalf("Failure() = %+v, want grid and its last line", got)
				}
			}

			err := engine.Pause()
			if err != nil {
				t.Fatal(err)
			}

			if engine.Failure() != nil {
				t.Fatal("Failure() names a layout that does not run")
			}

			if want := []bool{false, true, false}; !reflect.DeepEqual(told, want) {
				t.Fatalf("told %v, want %v", told, want)
			}
		})
	}
}

// TestEngine_Failure_EndsOnceTheLayoutAnswers pins that fixing the script is
// enough. The next pass clears the failure.
func TestEngine_Failure_EndsOnceTheLayoutAnswers(t *testing.T) {
	t.Parallel()

	broken := filepath.Join(t.TempDir(), "broken")

	err := os.WriteFile(broken, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	engine := tiling.New(newDesktop(), nil, nil)
	engine.Update(enabled("test ! -e "+broken+" && "+echoLayout), shell)

	err = engine.Pass(context.Background(), tiling.Event{Kind: created})
	if err == nil || engine.Failure() == nil {
		t.Fatalf("Pass() = %v, Failure() = %v, want both to report it", err, engine.Failure())
	}

	err = os.Remove(broken)
	if err != nil {
		t.Fatal(err)
	}

	err = engine.Pass(context.Background(), tiling.Event{Kind: created})
	if err != nil || engine.Failure() != nil {
		t.Fatalf("Pass() = %v, Failure() = %v, want neither", err, engine.Failure())
	}
}

// TestEngine_Failure_KeepsWhatTheScriptSaid pins that the script's own words
// survive a timeout and an answer mimi cannot read, on the first run and while
// a resident layout waits to be started again.
func TestEngine_Failure_KeepsWhatTheScriptSaid(t *testing.T) {
	t.Parallel()

	for name, script := range map[string]string{
		"timeout":  "echo 'waiting for the lock' >&2; exec sleep 30",
		"bad JSON": "echo 'waiting for the lock' >&2; read input; echo nonsense; exec sleep 30",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			engine := tiling.New(newDesktop(), nil, nil)
			cfg := enabled(script)
			cfg.LayoutMode = config.LayoutModeResident
			cfg.TimeoutSecs = 1
			engine.Update(cfg, shell)

			for range 2 {
				_ = engine.Pass(context.Background(), tiling.Event{Kind: created})

				got := engine.Failure()
				if got == nil || !strings.Contains(got.Reason, "waiting for the lock") ||
					strings.Contains(got.Reason, "_FAILED]") {
					t.Fatalf("Failure() = %+v, want what the script said, with no code", got)
				}
			}
		})
	}
}

// TestEngine_Failure_FindsAScriptNamedWithAVariable pins that the menu can open
// a script the config names through $HOME, and names no file that is not there.
func TestEngine_Failure_FindsAScriptNamedWithAVariable(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	script := filepath.Join(home, "grid.sh")

	err := os.WriteFile(script, []byte("exit 1"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for command, want := range map[string]string{
		`sh "$HOME/grid.sh"`:   script,
		`sh "$HOME/absent.sh"`: "",
	} {
		engine := tiling.New(newDesktop(), nil, nil)
		engine.Update(enabled(command), shell)

		_ = engine.Pass(context.Background(), tiling.Event{Kind: created})

		if got := engine.Failure(); got == nil || got.File != want {
			t.Errorf("Failure() of %s = %+v, want the file %q", command, got, want)
		}
	}
}
