package tiling_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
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
