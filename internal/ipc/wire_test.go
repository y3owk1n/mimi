package ipc //nolint:testpackage // pins the unexported request and response encoding

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// payloadCase is one command the wire has to carry unchanged, under the name
// its failure should be reported by.
type payloadCase struct {
	name string
	cmd  action.Command
}

// everyPayloadSet is one command per action carrying a non-zero value in
// every field of that action's payload, next to the same action carrying
// nothing but its name.
//
// The pairs need not be commands the CLI would build: --backward alongside a
// direction, or a space index alongside next/prev, are exactly the payloads a
// malformed sender can put on the socket. Carrying them faithfully is what
// this file is about; rejecting them is action.ExecuteCommand's job, and
// TestExecuteCommand_RejectsAPayloadNoConstructorWouldBuild is where that
// lives.
func everyPayloadSet() []payloadCase {
	return []payloadCase{
		{
			name: "focus_window with nothing set",
			cmd:  action.Command{Name: action.NameFocusWindow},
		},
		{
			name: "focus_window with every field set",
			cmd: action.Command{
				Name: action.NameFocusWindow,
				FocusWindow: action.FocusWindowArgs{
					Backward:  true,
					Direction: "right",
					SameApp:   true,
					Number:    4242,
					Recent:    true,
					Floating:  true,
					Cycle:     true,
				},
			},
		},
		{
			name: "space with nothing set",
			cmd:  action.Command{Name: action.NameSpace},
		},
		{
			name: "space with every field set",
			cmd: action.Command{
				Name:  action.NameSpace,
				Space: action.SpaceArg{Index: 4, Direction: -1},
			},
		},
		{
			name: "tiling with every field set",
			cmd: action.Command{
				Name:   action.NameTiling,
				Tiling: action.TilingArgs{Kind: "command", Name: "swap", Args: []string{"left"}},
			},
		},
		{
			name: "move_window_to_space with nothing set",
			cmd:  action.Command{Name: action.NameMoveWindowToSpace},
		},
		{
			name: "move_window_to_space with every field set",
			cmd: action.Command{
				Name: action.NameMoveWindowToSpace,
				MoveWindowToSpace: action.MoveWindowToSpaceArgs{
					Space:  action.SpaceArg{Index: 7, Direction: 1},
					Follow: true,
				},
			},
		},
		{
			name: "move_window_to_display with nothing set",
			cmd:  action.Command{Name: action.NameMoveWindowToDisplay},
		},
		{
			name: "move_window_to_display with every field set",
			cmd: action.Command{
				Name:                action.NameMoveWindowToDisplay,
				MoveWindowToDisplay: action.DisplayArg{Index: 2, Direction: -1},
			},
		},
		{
			name: "focus_app with nothing set",
			cmd:  action.Command{Name: action.NameFocusApp},
		},
		{
			name: "focus_app with every field set",
			cmd: action.Command{
				Name:     action.NameFocusApp,
				FocusApp: action.FocusAppArgs{App: "com.apple.Safari"},
			},
		},
		{
			name: "toggle_app with every field set",
			cmd: action.Command{
				Name:      action.NameToggleApp,
				ToggleApp: action.ToggleAppArgs{App: "com.apple.Safari"},
			},
		},
		{
			name: "resize_window with nothing set",
			cmd:  action.Command{Name: action.NameResizeWindow},
		},
		{
			name: "resize_window with every field set",
			cmd: action.Command{
				Name: action.NameResizeWindow,
				ResizeWindow: action.ResizeWindowArgs{
					Preset:           "left-half",
					Width:            800,
					WidthSet:         true,
					Height:           600,
					HeightSet:        true,
					WidthPercent:     45,
					WidthPercentSet:  true,
					HeightPercent:    55,
					HeightPercentSet: true,
					X:                100,
					XSet:             true,
					Y:                230,
					YSet:             true,
					Anchor:           "cc",
					AnchorSet:        true,
					UseMargin:        true,
					NoMargin:         true,
					Cycle:            true,
				},
			},
		},
	}
}

// TestRequest_EncodesTheGoldenBytes pins what a round trip cannot. A renamed
// field round-trips perfectly against itself and still breaks every daemon
// that has not restarted. TestServer_RunsTheCommandTheClientBuiltUnchanged
// owns the round trip. The bytes below are what a running daemon of this
// protocol version reads, so changing them is a protocol change. Bump
// ProtocolVersion with it, and a daemon still running the old build will
// reject this build's requests rather than misread them.
//
// One command per action, each built the way the CLI builds it. Within a
// payload that is encoded at all, every field is, whether or not it carries a
// value — so one command per action pins every field name the wire has. A
// payload still at its zero value is left out entirely, which is a wire shape
// of its own and gets the case below it: `mimi action focus_window` with no
// flags, the commonest invocation there is.
func TestRequest_EncodesTheGoldenBytes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func() (action.Command, error)
		want  string
	}{
		{
			name: "mimi action focus_window --backward",
			build: func() (action.Command, error) {
				return action.NewFocusWindowCommand(true, false, false, false, false, false, 0)
			},
			want: `{"version":13,"command":{"name":"focus_window",` +
				`"focusWindow":{"backward":true,"direction":"","sameApp":false,"number":0}}}`,
		},
		{
			name: "mimi action focus_window",
			build: func() (action.Command, error) {
				return action.NewFocusWindowCommand(false, false, false, false, false, false, 0)
			},
			want: `{"version":13,"command":{"name":"focus_window"}}`,
		},
		{
			name: "mimi action focus_window --number 4242",
			build: func() (action.Command, error) {
				return action.NewFocusWindowCommand(false, false, false, false, false, false, 4242)
			},
			want: `{"version":13,"command":{"name":"focus_window",` +
				`"focusWindow":{"backward":false,"direction":"","sameApp":false,"number":4242}}}`,
		},
		{
			name: "mimi action space 3",
			build: func() (action.Command, error) {
				return action.NewSpaceCommand([]string{"3"})
			},
			want: `{"version":13,"command":{"name":"space",` +
				`"space":{"index":3,"direction":0}}}`,
		},
		{
			name: "mimi action space recent",
			build: func() (action.Command, error) {
				return action.NewSpaceCommand([]string{"recent"})
			},
			want: `{"version":13,"command":{"name":"space",` +
				`"space":{"index":0,"direction":0,"recent":true}}}`,
		},
		{
			name: "mimi action move_window_to_space next --follow",
			build: func() (action.Command, error) {
				return action.NewMoveWindowToSpaceCommand([]string{"next"}, true)
			},
			want: `{"version":13,"command":{"name":"move_window_to_space",` +
				`"moveWindowToSpace":{"space":{"index":0,"direction":1},"follow":true}}}`,
		},
		{
			name: "mimi action move_window_to_space 3 --whole-app",
			build: func() (action.Command, error) {
				cmd, err := action.NewMoveWindowToSpaceCommand([]string{"3"}, false)
				cmd.MoveWindowToSpace.WholeApp = true

				return cmd, err
			},
			want: `{"version":13,"command":{"name":"move_window_to_space",` +
				`"moveWindowToSpace":{"space":{"index":3,"direction":0},"follow":false,"wholeApp":true}}}`,
		},
		{
			name: "mimi action move_window_to_display prev",
			build: func() (action.Command, error) {
				return action.NewMoveWindowToDisplayCommand([]string{"prev"})
			},
			want: `{"version":13,"command":{"name":"move_window_to_display",` +
				`"moveWindowToDisplay":{"index":0,"direction":-1}}}`,
		},
		{
			name: "mimi action focus_app Safari",
			build: func() (action.Command, error) {
				return action.NewFocusAppCommand([]string{"Safari"})
			},
			want: `{"version":13,"command":{"name":"focus_app",` +
				`"focusApp":{"app":"Safari"}}}`,
		},
		{
			name: "mimi action toggle_app Ghostty",
			build: func() (action.Command, error) {
				return action.NewToggleAppCommand([]string{"Ghostty"})
			},
			want: `{"version":13,"command":{"name":"toggle_app",` +
				`"toggleApp":{"app":"Ghostty"}}}`,
		},
		{
			name: "mimi action apply_frames < frames.json",
			build: func() (action.Command, error) {
				return action.NewApplyFramesCommand([]action.WindowFrame{
					{Number: 42, Frame: action.Frame{X: 0, Y: 25, Width: 960, Height: 1055}},
				})
			},
			want: `{"version":13,"command":{"name":"apply_frames",` +
				`"applyFrames":{"frames":[{"number":42,` +
				`"frame":{"x":0,"y":25,"width":960,"height":1055}}]}}}`,
		},
		{
			name: "mimi query spaces",
			build: func() (action.Command, error) {
				return action.NewQueryCommand(action.QueryKindSpaces), nil
			},
			want: `{"version":13,"command":{"name":"query","query":{"kind":"spaces"}}}`,
		},
		{
			name: "mimi tiling cmd swap left",
			build: func() (action.Command, error) {
				return action.NewTilingCommand(action.TilingCommand, "swap", []string{"left"})
			},
			want: `{"version":13,"command":{"name":"tiling",` +
				`"tiling":{"kind":"command","name":"swap","args":["left"],"all":false}}}`,
		},
		{
			name: "mimi action resize_window left-half --width 800 --anchor cc --no-margin",
			build: func() (action.Command, error) {
				return action.NewResizeWindowCommand(action.ResizeWindowArgs{
					Preset:    "left-half",
					Width:     800,
					WidthSet:  true,
					Anchor:    "cc",
					AnchorSet: true,
					NoMargin:  true,
				})
			},
			want: `{"version":13,"command":{"name":"resize_window",` +
				`"resizeWindow":{"preset":"left-half",` +
				`"width":800,"widthSet":true,` +
				`"height":0,"heightSet":false,` +
				`"widthPercent":0,"widthPercentSet":false,` +
				`"heightPercent":0,"heightPercentSet":false,` +
				`"x":0,"xSet":false,` +
				`"y":0,"ySet":false,` +
				`"anchor":"cc","anchorSet":true,` +
				`"useMargin":false,"noMargin":true,"cycle":false,` +
				`"dx":0,"dxSet":false,"dy":0,"dySet":false,` +
				`"dw":0,"dwSet":false,"dh":0,"dhSet":false}}}`,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cmd, err := testCase.build()
			if err != nil {
				t.Fatalf("building %s: %v", testCase.name, err)
			}

			var buf bytes.Buffer

			err = writeRequest(&buf, Request{Version: ProtocolVersion, Command: cmd})
			if err != nil {
				t.Fatalf("writeRequest() error = %v", err)
			}

			got := strings.TrimSuffix(buf.String(), "\n")
			if got != testCase.want {
				t.Errorf("wire bytes changed — this is a protocol change:\n got: %s\nwant: %s",
					got, testCase.want)
			}
		})
	}
}

// TestResponse_EncodesTheGoldenBytes pins the bytes of the daemon's answer,
// which a round trip cannot check either. The CLI reads a daemon's failure by
// its code. It tells the user to restart a daemon on another protocol version
// only when the answer carries PROTOCOL_MISMATCH. The daemon sends that answer
// only when it and the CLI are different builds, so a code whose string
// changed would go unrecognized exactly when it is needed. The CLI also prints
// these strings in every error it reports. Changing any of them is a protocol
// change.
func TestResponse_EncodesTheGoldenBytes(t *testing.T) {
	t.Parallel()

	type responseCase struct {
		name string
		resp Response
		want string
	}

	codes := map[derrors.Code]string{
		derrors.CodeAccessibilityDenied: "ACCESSIBILITY_DENIED",
		derrors.CodeAccessibilityFailed: "ACCESSIBILITY_FAILED",
		derrors.CodeInvalidConfig:       "INVALID_CONFIG",
		derrors.CodeInvalidInput:        "INVALID_INPUT",
		derrors.CodeActionFailed:        "ACTION_FAILED",
		derrors.CodeContextCanceled:     "CONTEXT_CANCELED",
		derrors.CodeTimeout:             "TIMEOUT",
		derrors.CodeInternal:            "INTERNAL",
		derrors.CodeLoggingFailed:       "LOGGING_FAILED",
		derrors.CodeConfigIOFailed:      "CONFIG_IO_FAILED",
		derrors.CodeSerializationFailed: "SERIALIZATION_FAILED",
		derrors.CodeBridgeFailed:        "BRIDGE_FAILED",
		derrors.CodeDaemonUnavailable:   "DAEMON_UNAVAILABLE",
		derrors.CodeIPCFailed:           "IPC_FAILED",
		derrors.CodeProtocolMismatch:    "PROTOCOL_MISMATCH",
		derrors.CodeServiceFailed:       "SERVICE_FAILED",
		derrors.CodeNotSupported:        "NOT_SUPPORTED",
	}

	tests := make([]responseCase, 0, 2+len(codes))
	tests = append(tests,
		responseCase{name: "success", resp: responseFromError(nil), want: `{"ok":true}`},
		responseCase{
			name: "success with data",
			resp: Response{OK: true, Data: json.RawMessage(`{"focused":1}`)},
			want: `{"ok":true,"data":{"focused":1}}`,
		},
	)

	for code, wire := range codes {
		tests = append(tests, responseCase{
			name: wire,
			resp: responseFromError(derrors.New(code, "no")),
			want: `{"ok":false,"code":"` + wire + `","message":"no"}`,
		})
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer

			err := writeResponse(&buf, testCase.resp)
			if err != nil {
				t.Fatalf("writeResponse() error = %v", err)
			}

			got := strings.TrimSuffix(buf.String(), "\n")
			if got != testCase.want {
				t.Errorf("wire bytes changed, which is a protocol change:\n got: %s\nwant: %s",
					got, testCase.want)
			}
		})
	}
}

// TestServer_RunsTheCommandTheClientBuiltUnchanged is the success-path half of
// the two paths behaving identically: whatever the CLI hands TryExecute is
// what the daemon's action runner receives, field for field, for every action.
// The rejection half — the same command failing in the same words on both
// paths — is TestServerClientRoundTrip.
//
// The runner is injected rather than left at action.ExecuteCommand, because a
// command that got this far on a machine with Accessibility granted would move
// a real window.
func TestServer_RunsTheCommandTheClientBuiltUnchanged(t *testing.T) {
	socketPath := filepath.Join(shortSocketDir(t), "mimi.sock")
	server := NewServer(socketPath)

	received := make(chan action.Command, 1)
	server.execute = func(cmd action.Command) error {
		received <- cmd

		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runDone := make(chan error, 1)
	go func() { runDone <- server.Run(ctx) }()

	waitForSocket(t, socketPath)

	for _, testCase := range everyPayloadSet() {
		err := TryExecute(socketPath, testCase.cmd)
		if err != nil {
			t.Fatalf("TryExecute(%s) error = %v, want nil", testCase.name, err)
		}

		select {
		case got := <-received:
			if !reflect.DeepEqual(got, testCase.cmd) {
				t.Errorf(
					"the daemon ran a different command than the client sent:\n got: %+v\nsent: %+v",
					got,
					testCase.cmd,
				)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s never reached the action runner", testCase.name)
		}
	}

	cancel()

	err := <-runDone
	if err != nil {
		t.Errorf("Run returned %v, want nil once the context ends", err)
	}

	server.Shutdown()
}

// shortSocketDir returns a short-lived directory for a Unix socket file.
// t.TempDir() embeds the full test name in the path, which for the long,
// descriptive name above blows past sockaddr_un's ~104-byte limit and makes
// bind(2) fail with EINVAL — os.MkdirTemp keeps the prefix short instead.
//
//nolint:usetesting // t.TempDir() is too long for a Unix socket path here; see comment above
func shortSocketDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("", "mimi-ipc")
	if err != nil {
		t.Fatalf("creating short socket dir: %v", err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	return dir
}

// waitForSocket blocks until the server is accepting connections on path, or
// the test's patience runs out.
func waitForSocket(t *testing.T, path string) {
	t.Helper()

	dialer := net.Dialer{}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := dialer.DialContext(t.Context(), "unix", path)
		if err == nil {
			_ = conn.Close()

			return
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Fatalf("no daemon accepted a connection on %s within 2s", path)
}
