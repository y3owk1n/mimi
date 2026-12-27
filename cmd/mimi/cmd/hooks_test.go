//nolint:testpackage
package cmd

import (
	"path/filepath"
	"strings"
	"testing"
)

const hooksConfig = `[hooks]
on_app_activate = [
    { run = "echo active: $mimi_APP_NAME", app = "Safari" },
    { run = "exit 3", app = "!Safari", async = true, timeout_secs = 2 },
]
on_space_changed = ["echo space $mimi_SPACE_INDEX"]
`

func TestHooksList_PrintsEveryEntryWithItsSettings(t *testing.T) {
	xdg := isolateConfigHome(t)
	writeConfigFile(t, filepath.Join(xdg, "mimi", "config.toml"), hooksConfig)

	out, err := runCommand(t, "hooks", "list")
	if err != nil {
		t.Fatalf("hooks list: %v", err)
	}

	want := "on_app_activate\n" +
		"  [0] echo active: $mimi_APP_NAME\n" +
		"      app=Safari\n" +
		"  [1] exit 3\n" +
		"      app=!Safari timeout_secs=2 async\n" +
		"on_space_changed\n" +
		"  [0] echo space $mimi_SPACE_INDEX\n"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestHooksFire_ReportsEachHookMatchedOrSkipped(t *testing.T) {
	xdg := isolateConfigHome(t)
	writeConfigFile(t, filepath.Join(xdg, "mimi", "config.toml"), hooksConfig)

	out, err := runCommand(t, "hooks", "fire", "on_app_activate", "--app", "Safari")
	if err != nil {
		t.Fatalf("hooks fire: %v\n%s", err, out)
	}

	if !strings.Contains(out, "[0] matched, ok in") ||
		!strings.Contains(out, "    active: Safari\n") {
		t.Fatalf("the matched hook was not reported with its output:\n%s", out)
	}

	if !strings.Contains(out, "[1] skipped: app filter mismatch\n") {
		t.Fatalf("the skipped hook was not reported:\n%s", out)
	}
}

func TestHooksFire_ExitsNonZeroWhenAHookFails(t *testing.T) {
	xdg := isolateConfigHome(t)
	writeConfigFile(t, filepath.Join(xdg, "mimi", "config.toml"), hooksConfig)

	out, err := runCommand(t, "hooks", "fire", "app_activate", "--app", "Mail")
	if err == nil {
		t.Fatalf("a failing hook exited 0:\n%s", out)
	}

	if !strings.Contains(out, "[1] matched, failed in") {
		t.Fatalf("the failure was not reported:\n%s", out)
	}
}

func TestHooksFire_ExtraReachesTheHook(t *testing.T) {
	xdg := isolateConfigHome(t)
	writeConfigFile(t, filepath.Join(xdg, "mimi", "config.toml"), hooksConfig)

	out, err := runCommand(t, "hooks", "fire", "on_space_changed", "--extra", "space_index=4")
	if err != nil {
		t.Fatalf("hooks fire: %v\n%s", err, out)
	}

	if !strings.Contains(out, "    space 4\n") {
		t.Fatalf("the extra did not reach the hook:\n%s", out)
	}
}

// TestHooksFire_WindowNumberReachesTheHook pins mimi_WINDOW_NUMBER and the
// windowNumber field of the event on stdin, both left out when the event
// names no window.
func TestHooksFire_WindowNumberReachesTheHook(t *testing.T) {
	xdg := isolateConfigHome(t)
	writeConfigFile(t, filepath.Join(xdg, "mimi", "config.toml"), `[hooks]
on_window_focus = ["echo number=$mimi_WINDOW_NUMBER", "jq -c '{windowNumber}'"]
`)

	cases := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "with a number",
			args: []string{"--number", "4242"},
			want: []string{"    number=4242\n", `    {"windowNumber":4242}` + "\n"},
		},
		{
			name: "without one",
			want: []string{"    number=\n", `    {"windowNumber":null}` + "\n"},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			out, err := runCommand(
				t,
				append([]string{"hooks", "fire", "on_window_focus"}, testCase.args...)...,
			)
			if err != nil {
				t.Fatalf("hooks fire: %v\n%s", err, out)
			}

			for _, want := range testCase.want {
				if !strings.Contains(out, want) {
					t.Fatalf("output lacks %q:\n%s", want, out)
				}
			}
		})
	}
}

func TestHooksFire_RejectsAnUnknownKind(t *testing.T) {
	xdg := isolateConfigHome(t)
	writeConfigFile(t, filepath.Join(xdg, "mimi", "config.toml"), hooksConfig)

	_, err := runCommand(t, "hooks", "fire", "on_coffee")
	if err == nil || !strings.Contains(err.Error(), "unknown hook kind") {
		t.Fatalf("got %v", err)
	}

	_, err = runCommand(t, "hooks", "fire", "")
	if err == nil {
		t.Fatal("hooks fire with an empty kind = nil, want an error")
	}
}

func TestHooksTail_SaysSoWithoutADaemon(t *testing.T) {
	xdg := isolateConfigHome(t)
	writeConfigFile(t, filepath.Join(xdg, "mimi", "config.toml"), hooksConfig)

	_, err := runCommand(t, "hooks", "tail")
	if err == nil || !strings.Contains(err.Error(), "no daemon is running") {
		t.Fatalf("got %v", err)
	}
}

func TestHooksList_ShowsADisplayFilter(t *testing.T) {
	xdg := isolateConfigHome(t)
	writeConfigFile(t, filepath.Join(xdg, "mimi", "config.toml"), `[hooks]
on_window_focus = [{ run = "true", display = 2 }]
`)

	out, err := runCommand(t, "hooks", "list")
	if err != nil {
		t.Fatalf("hooks list: %v", err)
	}

	if !strings.Contains(out, "      display=2\n") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestHooksFire_DisplayReachesTheFilter(t *testing.T) {
	xdg := isolateConfigHome(t)
	writeConfigFile(t, filepath.Join(xdg, "mimi", "config.toml"), `[hooks]
on_window_focus = [{ run = "echo on $mimi_DISPLAY_INDEX", display = 2 }]
`)

	out, err := runCommand(t, "hooks", "fire", "on_window_focus", "--display", "2")
	if err != nil || !strings.Contains(out, "    on 2\n") {
		t.Fatalf("got %v:\n%s", err, out)
	}

	out, _ = runCommand(t, "hooks", "fire", "on_window_focus", "--display", "1")
	if !strings.Contains(out, "[0] skipped: display filter mismatch") {
		t.Fatalf("got:\n%s", out)
	}
}
