//nolint:testpackage
package cmd

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/ipc"
)

const (
	queryCommandName       = "query"
	querySpaceCommandName  = "space"
	queryWindowCommandName = "window"
)

// answerOn runs answerQuery against a command whose streams are captured, and
// returns what reached stdout and stderr.
func answerOn[T any](t *testing.T, query func() (T, error)) (string, string, error) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	cobraCmd := &cobra.Command{}
	cobraCmd.SetOut(&stdout)
	cobraCmd.SetErr(&stderr)

	err := answerQuery(cobraCmd, query)

	return stdout.String(), stderr.String(), err
}

// TestAnswerQuery_PrintsOneLineOfJSON pins the output format a script reads:
// the answer, as compact JSON, on one line, followed by a newline and nothing
// else.
func TestAnswerQuery_PrintsOneLineOfJSON(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		answer any
		want   string
	}{
		{
			name:   querySpaceCommandName,
			answer: action.SpaceInfo{Index: 2, Count: 5},
			want:   `{"index":2,"count":5}` + "\n",
		},
		{
			name: queryWindowCommandName,
			answer: action.WindowEntry{
				Number: 4242, PID: 501, App: "Safari", BundleID: "com.apple.Safari",
				Title: "Start Page",
				Frame: action.Frame{X: 100, Y: 50, Width: 1024, Height: 768},
				Space: 2, Display: 1,
			},
			want: `{"number":4242,"pid":501,"app":"Safari","bundleId":"com.apple.Safari",` +
				`"title":"Start Page","frame":{"x":100,"y":50,"width":1024,"height":768},` +
				`"order":0,"space":2,"display":1}` + "\n",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr, err := answerOn(t, func() (any, error) { return testCase.answer, nil })
			if err != nil {
				t.Fatalf("answerQuery() error = %v, want nil", err)
			}

			if stdout != testCase.want {
				t.Errorf("stdout = %q, want %q", stdout, testCase.want)
			}

			if stderr != "" {
				t.Errorf("stderr = %q, want nothing", stderr)
			}
		})
	}
}

// TestAnswerQuery_AFailurePrintsNothingOnStdout is the contract a script
// depends on: stdout carries an answer or nothing, never an error dressed as
// one.
func TestAnswerQuery_AFailurePrintsNothingOnStdout(t *testing.T) {
	t.Parallel()

	failure := derrors.New(derrors.CodeActionFailed, "no active window found")

	stdout, _, err := answerOn(t, func() (action.WindowEntry, error) {
		return action.WindowEntry{}, failure
	})
	if err == nil {
		t.Fatal("answerQuery() error = nil, want the query's failure")
	}

	if !derrors.IsCode(err, derrors.CodeActionFailed) {
		t.Errorf("error code = %q, want %q", derrors.GetCode(err), derrors.CodeActionFailed)
	}

	if stdout != "" {
		t.Errorf("stdout = %q, want nothing", stdout)
	}
}

func TestQueryCommand_WithoutASubcommandStillListsItsSubcommands(t *testing.T) {
	isolateConfigHome(t)

	out, err := runCommand(t, queryCommandName)
	if err == nil {
		t.Fatal("expected mimi query to fail without a subcommand")
	}

	if !strings.Contains(out, "Usage:") {
		t.Errorf("mimi query printed no usage, got: %s", out)
	}

	for _, name := range []string{querySpaceCommandName, queryWindowCommandName} {
		if !strings.Contains(out, name) {
			t.Errorf("mimi query never named the %q subcommand, got: %s", name, out)
		}
	}
}

func TestQueryHelp_ListsEverySubcommandByName(t *testing.T) {
	isolateConfigHome(t)

	out, err := runCommand(t, queryCommandName, "--help")
	if err != nil {
		t.Fatalf("mimi query --help: %v", err)
	}

	_, list, found := strings.Cut(out, "Available subcommands:\n")
	if !found {
		t.Fatalf("mimi query --help has no subcommand list, got: %s", out)
	}

	list, _, _ = strings.Cut(list, "\n\n")

	var listed []string
	for line := range strings.Lines(list) {
		listed = append(listed, strings.Fields(line)[0])
	}

	subs := newQueryCmd(&cliState{}).Commands()

	want := make([]string, 0, len(subs))
	for _, sub := range subs {
		want = append(want, sub.Name())
	}

	slices.Sort(listed)
	slices.Sort(want)

	if !slices.Equal(listed, want) {
		t.Errorf("mimi query --help lists %v, want %v", listed, want)
	}
}

// TestQueryCommands_TakeNoArguments: a query has nothing to be told, so a
// stray argument is a mistake worth rejecting before any desktop read runs.
func TestQueryCommands_TakeNoArguments(t *testing.T) {
	isolateConfigHome(t)

	for _, name := range []string{querySpaceCommandName, queryWindowCommandName} {
		t.Run(name, func(t *testing.T) {
			_, err := runCommand(t, queryCommandName, name, "extra")
			if err == nil {
				t.Fatalf("mimi query %s extra reported success, want an argument error", name)
			}
		})
	}
}

// queryWith runs a space query that reads index 1 in this process, against a
// daemon that answers with handle, or against none when handle is nil.
func queryWith(
	t *testing.T,
	handle func(cmd action.Command) (json.RawMessage, error),
) string {
	t.Helper()

	socketPath := filepath.Join(shortSocketDir(t), "mimi.sock")

	if handle != nil {
		server := ipc.NewServer(socketPath)
		server.HandleDirect(action.NameQuery, handle)

		ctx := t.Context()

		t.Cleanup(server.Shutdown)

		go func() { _ = server.Run(ctx) }()

		waitForSocket(t, socketPath)
	}

	var stdout bytes.Buffer

	cobraCmd := &cobra.Command{}
	cobraCmd.SetOut(&stdout)

	state := &cliState{configPath: tilingConfigWith(t, socketPath, "exit 7")}

	err := runQuery(state, cobraCmd, action.QueryKindSpace, func() (action.SpaceInfo, error) {
		return action.SpaceInfo{Index: 1, Count: 5}, nil
	})
	if err != nil {
		t.Fatalf("runQuery() error = %v, want nil", err)
	}

	return stdout.String()
}

func TestRunQuery_PrintsTheDaemonsAnswer(t *testing.T) {
	t.Parallel()

	got := queryWith(t, func(cmd action.Command) (json.RawMessage, error) {
		if cmd.Query.Kind != action.QueryKindSpace {
			t.Errorf("daemon was asked for %q, want %q", cmd.Query.Kind, action.QueryKindSpace)
		}

		return json.RawMessage(`{"index":2,"count":5}`), nil
	})

	if want := `{"index":2,"count":5}` + "\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

// TestRunQuery_ReadsTheDesktopItselfWithoutAnAnswer covers no daemon and one
// that refuses, as a daemon from before queries went to it does. A script gets
// its answer either way.
func TestRunQuery_ReadsTheDesktopItselfWithoutAnAnswer(t *testing.T) {
	t.Parallel()

	refuse := func(action.Command) (json.RawMessage, error) {
		return nil, derrors.New(derrors.CodeInvalidInput, "unknown action")
	}

	want := `{"index":1,"count":5}` + "\n"

	if got := queryWith(t, nil); got != want {
		t.Errorf("without a daemon, stdout = %q, want %q", got, want)
	}

	if got := queryWith(t, refuse); got != want {
		t.Errorf("with a daemon that refuses, stdout = %q, want %q", got, want)
	}
}

// TestRunQuery_ReadsTheDesktopItselfWhenTheDaemonNeverReplies waits out the
// query's time limit, so it takes about five seconds.
func TestRunQuery_ReadsTheDesktopItselfWhenTheDaemonNeverReplies(t *testing.T) {
	t.Parallel()

	got := queryWith(t, func(action.Command) (json.RawMessage, error) {
		<-t.Context().Done()

		return nil, derrors.New(derrors.CodeActionFailed, "test over")
	})

	if want := `{"index":1,"count":5}` + "\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}
