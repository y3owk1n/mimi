//nolint:testpackage // builds the unexported command tree
package cmd

import (
	"strings"
	"testing"
)

// TestGroups_NameTheCommandAWrongWordMeant pins what a mistyped command
// answers: an error, so a script or a hotkey can tell, that names the word and
// the command it was close to.
func TestGroups_NameTheCommandAWrongWordMeant(t *testing.T) {
	t.Parallel()

	for typed, want := range map[string]string{
		"tiling pasue":                      `mimi tiling has no command "pasue". Did you mean mimi tiling pause?`,
		"action focus-window --same-app":    "Did you mean mimi action focus_window?",
		"action focus_window_left -c x":     "Run mimi action --help for the commands.",
		"config reloda":                     "Did you mean mimi config reload?",
		"services restrat":                  "Did you mean mimi services restart?",
		"query window_":                     "Did you mean mimi query window or mimi query windows?",
		"hooks tial":                        "Did you mean mimi hooks tail?",
		"tilng pause":                       "Did you mean mimi tiling?",
		"focus-window left":                 "Did you mean mimi action focus_window?",
		"tiling maximize_window":            "Did you mean mimi action maximize_window?",
		"pause":                             "Did you mean mimi tiling pause?",
		"nothing-like-it --width-percent 5": "Run mimi --help for the commands.",
	} {
		out, err := runCommand(t, strings.Fields(typed)...)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("mimi %s = %v, want %q", typed, err, want)
		}

		if strings.Contains(out, "Usage:") {
			t.Errorf("mimi %s buries the answer under the usage", typed)
		}
	}
}

// TestGroups_StillRefuseAnUnknownFlag pins that a wrong flag with no command
// before it stays an error of its own.
func TestGroups_StillRefuseAnUnknownFlag(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"--bogus"}, {"tiling", "--bogus"}} {
		_, err := runCommand(t, args...)
		if err == nil || !strings.Contains(err.Error(), "unknown flag: --bogus") {
			t.Errorf("mimi %v = %v, want the flag refused", args, err)
		}
	}
}
