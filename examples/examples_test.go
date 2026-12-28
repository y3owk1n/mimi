package examples_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

func (f frame) within(other frame) bool {
	return f.X >= other.X && f.X+f.Width <= other.X+other.Width &&
		f.Y >= other.Y && f.Y+f.Height <= other.Y+other.Height
}

func (f frame) overlaps(other frame) bool {
	return f.X < other.X+other.Width && other.X < f.X+f.Width &&
		f.Y < other.Y+other.Height && other.Y < f.Y+f.Height
}

type size struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type window struct {
	Number  int   `json:"number"`
	Frame   frame `json:"frame"`
	MinSize *size `json:"minSize,omitempty"`
}

type event struct {
	Kind    string   `json:"kind"`
	Name    string   `json:"name,omitempty"`
	Args    []string `json:"args,omitempty"`
	Windows []int    `json:"windows"`
}

// visible is the part of the display that the layouts fill in the tests.
var visible = frame{Y: 30, Width: 1900, Height: 1050}

// filling is every layout that shares the display among the windows.
var filling = []string{"bsp", "columns", "master-stack", "stacked"}

// layouts copies the shipped layouts, and returns where one of them is by name.
func layouts(t *testing.T) func(name string) string {
	t.Helper()

	dir := t.TempDir()

	err := os.CopyFS(dir, examples.Layouts)
	if err != nil {
		t.Fatalf("copying the layouts: %v", err)
	}

	return func(name string) string { return filepath.Join(dir, "tiling", name+".py") }
}

// TestLayouts_GiveAWindowItsMinimum pins what docs/TILING.md says of the
// layouts: a window gets the least size it takes. The windows overlap only when
// they need more than the display has, and all stay on it.
func TestLayouts_GiveAWindowItsMinimum(t *testing.T) {
	t.Parallel()

	path := layouts(t)

	for name, test := range map[string]struct {
		mins []size
		fits bool
	}{
		"one window":          {mins: []size{{Width: 900}}, fits: true},
		"no minimum":          {mins: []size{{}, {}, {}}, fits: true},
		"a wide one":          {mins: []size{{}, {Width: 900}, {}}, fits: true},
		"a wide last one":     {mins: []size{{}, {}, {Width: 1200}}, fits: true},
		"a tall one":          {mins: []size{{}, {}, {Height: 700}}, fits: true},
		"more than the width": {mins: []size{{Width: 900}, {Width: 900}, {Width: 900}, {}}},
		"more than there is":  {mins: []size{{1000, 600}, {1000, 600}, {1000, 600}}},
	} {
		for _, layout := range filling {
			t.Run(layout+"/"+name, func(t *testing.T) {
				t.Parallel()

				windows := run(t, path(layout), event{Kind: "relayout"}, test.mins, nil)
				check(t, windows, test.mins)

				for index, win := range windows {
					for _, other := range windows[index+1:] {
						if test.fits && win.Frame.overlaps(other.Frame) {
							t.Errorf("windows %+v and %+v overlap", win, other)
						}
					}
				}
			})
		}
	}
}

// TestLayouts_StripKeepsTheRowsOfAColumnOnTheDisplay pins that rows which need
// more than the display's height overlap, and none ends below it.
func TestLayouts_StripKeepsTheRowsOfAColumnOnTheDisplay(t *testing.T) {
	t.Parallel()

	mins := []size{{Height: 1000}, {}}
	state := map[string]any{
		"columns": []any{map[string]any{"windows": []int{1, 2}, "width": 0.5}},
	}

	check(t, run(t, layouts(t)("strip"), event{Kind: "relayout"}, mins, state), mins)
}

// TestLayouts_GiveAWideWindowThePadding pins that a window which needs more
// than the padding leaves stays on the display.
func TestLayouts_GiveAWideWindowThePadding(t *testing.T) {
	t.Parallel()

	path := layouts(t)
	pad := event{Kind: "command", Name: "padding", Args: []string{"left", "320"}}

	for _, layout := range slices.Concat(filling, []string{"strip"}) {
		t.Run(layout, func(t *testing.T) {
			t.Parallel()

			narrow := run(t, path(layout), pad, []size{{Width: 900}}, nil)
			if got := narrow[0].Frame.X; got != 328 {
				t.Errorf("a window that fits is at x %v, want 328 beside the padding", got)
			}

			wide := []size{{Width: 1800}}
			check(t, run(t, path(layout), pad, wide, nil), wide)
		})
	}
}

// check fails the test unless every window has its minimum and is on the
// display.
func check(t *testing.T, windows []window, mins []size) {
	t.Helper()

	if len(windows) != len(mins) {
		t.Fatalf("placed %d windows, want %d", len(windows), len(mins))
	}

	for _, win := range windows {
		least := mins[win.Number-1]
		if win.Frame.Width < max(least.Width, 1) || win.Frame.Height < max(least.Height, 1) {
			t.Errorf("window %d = %+v, want at least %+v", win.Number, win.Frame, least)
		}

		if !win.Frame.within(visible) {
			t.Errorf("window %d = %+v, want it inside %+v", win.Number, win.Frame, visible)
		}
	}
}

// run is the windows with the frames that the layout at path prints for them,
// one window per minimum.
func run(t *testing.T, path string, evt event, mins []size, state any) []window {
	t.Helper()

	windows := make([]window, len(mins))
	for index, least := range mins {
		windows[index] = window{Number: index + 1, Frame: visible}
		if least != (size{}) {
			windows[index].MinSize = &least
		}
	}

	evt.Windows = []int{}
	display := map[string]any{"index": 1, "id": 1, "frame": visible, "visible": visible}

	input, err := json.Marshal(map[string]any{
		"version": 1, "event": evt, "display": display, "displays": []any{display},
		"space": 1, "gap": 8, "focused": 0, "windows": windows, "state": state,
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
