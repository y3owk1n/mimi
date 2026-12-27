//nolint:testpackage // builds the unexported command tree
package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/ipc"
)

// completionsOf is what the shell is told to offer after the words typed, with
// the number at its end that says whether to offer files too.
func completionsOf(t *testing.T, typed ...string) string {
	t.Helper()

	var stdout bytes.Buffer

	root := newRootCmd()
	root.SetOut(&stdout)
	root.SetErr(io.Discard)
	root.SetArgs(append([]string{"__complete"}, append(typed, "")...))

	err := root.Execute()
	if err != nil {
		t.Fatalf("completing %v: %v", typed, err)
	}

	return strings.Join(strings.Fields(stdout.String()), " ")
}

// TestCompletion_OffersWhatACommandTakes pins that Tab offers the words a
// command takes, and files only where a flag takes one.
func TestCompletion_OffersWhatACommandTakes(t *testing.T) {
	t.Parallel()

	for typed, want := range map[string]string{
		"action space":                  "next prev recent :4",
		"action focus_display":          "next prev :4",
		"action resize_window --anchor": "tl tc tr cl cc cr bl bc br :4",
		"action focus_app":              ":4",
		"tiling pause":                  ":4",
		"tiling init --dir":             ":16",
		"status --config":               "toml :8",
	} {
		if got := completionsOf(t, strings.Fields(typed)...); got != want {
			t.Errorf("mimi %s <Tab> = %q, want %q", typed, got, want)
		}
	}

	for typed, want := range map[string]string{
		"action resize_window": "left-half",
		"hooks fire":           "on_space_changed",
		"hooks tail --kind":    "on_space_changed",
	} {
		if got := completionsOf(t, strings.Fields(typed)...); !strings.Contains(got, want) {
			t.Errorf("mimi %s <Tab> = %q, want %s in it", typed, got, want)
		}
	}
}

// TestCompletion_AsksTheDaemonForLayoutsAndTheirCommands pins that Tab offers
// the layouts there are and the commands the current one has.
func TestCompletion_AsksTheDaemonForLayoutsAndTheirCommands(t *testing.T) {
	t.Parallel()

	socketPath := filepath.Join(shortSocketDir(t), "mimi.sock")
	server := ipc.NewServer(socketPath)
	server.HandleDirect(action.NameTiling, func(action.Command) (json.RawMessage, error) {
		return json.RawMessage(
			`{"current":"bsp","default":"bsp","layouts":["bsp","strip"],"commands":["swap","ratio"]}`,
		), nil
	})

	ctx := t.Context()

	t.Cleanup(server.Shutdown)

	go func() { _ = server.Run(ctx) }()

	waitForSocket(t, socketPath)

	config := tilingConfigWith(t, socketPath, "exit 7")

	for command, want := range map[string]string{
		"layout": "bsp strip next prev default :4",
		"cmd":    "swap ratio :4",
	} {
		if got := completionsOf(t, "--config", config, "tiling", command); got != want {
			t.Errorf("mimi tiling %s <Tab> = %q, want %q", command, got, want)
		}
	}
}
