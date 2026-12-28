package examples_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/y3owk1n/mimi/examples"
)

type frame struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type window struct {
	Number  int                `json:"number"`
	Frame   frame              `json:"frame"`
	MinSize map[string]float64 `json:"minSize,omitempty"`
}

// TestLayouts_GiveAWindowItsMinimum pins what docs/TILING.md says of every
// layout but monocle: a window gets the least width it takes, and every window
// stays on the display, also when the minimums do not fit.
func TestLayouts_GiveAWindowItsMinimum(t *testing.T) {
	t.Parallel()

	visible := frame{Y: 30, Width: 1900, Height: 1050}
	dir := t.TempDir()

	err := os.CopyFS(dir, examples.Layouts)
	if err != nil {
		t.Fatalf("copying the layouts: %v", err)
	}

	for _, layout := range []string{"bsp", "columns", "master-stack", "stacked"} {
		for name, mins := range map[string][]float64{
			"one window":   {900},
			"they fit":     {0, 900, 0},
			"they do not":  {900, 900, 900, 0},
			"no minimum":   {0, 0, 0},
			"the last one": {0, 0, 1200},
		} {
			t.Run(layout+"/"+name, func(t *testing.T) {
				t.Parallel()

				frames := run(t, filepath.Join(dir, "tiling", layout+".py"), visible, mins)
				if len(frames) != len(mins) {
					t.Fatalf("placed %d windows, want %d", len(frames), len(mins))
				}

				for _, win := range frames {
					got, least := win.Frame, mins[win.Number-1]
					if got.Width < max(least, 1) || got.Height < 1 {
						t.Errorf("window %d = %+v, want at least %v wide", win.Number, got, least)
					}

					if got.X < visible.X || got.X+got.Width > visible.X+visible.Width ||
						got.Y < visible.Y || got.Y+got.Height > visible.Y+visible.Height {
						t.Errorf("window %d = %+v, want it inside %+v", win.Number, got, visible)
					}
				}
			})
		}
	}
}

// run is the frames that the layout at path prints for one window per minimum
// width.
func run(t *testing.T, path string, visible frame, mins []float64) []window {
	t.Helper()

	windows := make([]window, len(mins))
	for index, least := range mins {
		windows[index] = window{Number: index + 1, Frame: visible}
		if least > 0 {
			windows[index].MinSize = map[string]float64{"width": least, "height": 0}
		}
	}

	display := map[string]any{"index": 1, "id": 1, "frame": visible, "visible": visible}

	input, err := json.Marshal(map[string]any{
		"version": 1, "event": map[string]any{"kind": "relayout", "windows": []int{}},
		"display": display, "displays": []any{display}, "space": 1, "gap": 8,
		"focused": 0, "windows": windows, "state": nil,
	})
	if err != nil {
		t.Fatalf("encoding the input: %v", err)
	}

	cmd := exec.CommandContext(t.Context(), "python3", path)
	cmd.Stdin = strings.NewReader(string(input) + "\n")

	printed, err := cmd.Output()
	if err != nil {
		t.Fatalf("running %s: %v", path, err)
	}

	var output struct {
		Frames []window `json:"frames"`
	}

	err = json.Unmarshal(printed, &output)
	if err != nil {
		t.Fatalf("reading what %s printed: %v", path, err)
	}

	return output.Frames
}
