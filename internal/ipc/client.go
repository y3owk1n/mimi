package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"time"

	"github.com/y3owk1n/mimi/internal/action"
	"github.com/y3owk1n/mimi/internal/config"
	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/paths"
)

const dialTimeout = 100 * time.Millisecond

// queryTimeout leaves room for the 1.5 s macOS waits for each frozen
// application.
const queryTimeout = 5 * time.Second

// TryExecute sends a typed command to the daemon over the Unix socket when
// available. The command travels as it was built, so the daemon runs the very
// value the CLI validated. Returns CodeDaemonUnavailable when the daemon is
// not reachable so callers can fall back to direct execution against the same
// typed cmd.
func TryExecute(socketPath string, cmd action.Command) error {
	_, err := TryExecuteData(socketPath, cmd)

	return err
}

// TryExecuteData is TryExecute for the actions that answer with something,
// returning what the daemon read alongside the error. It is the same request
// on the same socket; only the reply is looked at further.
//
// There is no direct-path counterpart, and there cannot be: the actions that
// use this answer with state the daemon holds, so a CLI with no daemon to ask
// has nothing to report.
func TryExecuteData(socketPath string, cmd action.Command) (json.RawMessage, error) {
	conn, err := dial(context.Background(), socketPath)
	if err != nil {
		return nil, err
	}

	defer func() { _ = conn.Close() }()

	resp, err := roundTrip(conn, bufio.NewReader(conn), cmd)
	if err != nil {
		return nil, err
	}

	return resp.Data, nil
}

// Query asks the daemon for one query's answer and gives up after
// queryTimeout, since the CLI can read the desktop itself.
func Query(socketPath string, kind action.QueryKind) (json.RawMessage, error) {
	conn, err := dial(context.Background(), socketPath)
	if err != nil {
		return nil, err
	}

	defer func() { _ = conn.Close() }()

	err = conn.SetDeadline(time.Now().Add(queryTimeout))
	if err != nil {
		return nil, derrors.Wrapf(err, derrors.CodeIPCFailed, "setting the query deadline")
	}

	resp, err := roundTrip(conn, bufio.NewReader(conn), action.NewQueryCommand(kind))
	if err != nil {
		return nil, err
	}

	return resp.Data, nil
}

// dial connects to the daemon's socket. It returns CodeDaemonUnavailable
// when nothing is listening there.
func dial(ctx context.Context, socketPath string) (net.Conn, error) {
	socketPath = paths.ExpandHome(socketPath)

	_, err := os.Stat(socketPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, derrors.New(derrors.CodeDaemonUnavailable, "daemon socket not found")
		}

		return nil, derrors.Wrapf(err, derrors.CodeIPCFailed, "checking daemon socket")
	}

	dialer := net.Dialer{Timeout: dialTimeout}

	conn, err := dialer.DialContext(ctx, "unix", socketPath)
	if err != nil {
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return nil, derrors.New(derrors.CodeDaemonUnavailable, "daemon socket timed out")
		}

		return nil, derrors.New(derrors.CodeDaemonUnavailable, "daemon not reachable")
	}

	return conn, nil
}

// roundTrip sends cmd and reads the daemon's answer to it, turning a refusal
// into the error it carries.
func roundTrip(conn net.Conn, reader *bufio.Reader, cmd action.Command) (Response, error) {
	err := writeRequest(conn, Request{Version: ProtocolVersion, Command: cmd})
	if err != nil {
		return Response{}, err
	}

	resp, err := readResponse(reader)
	if err != nil {
		return Response{}, err
	}

	return resp, errorFromResponse(resp)
}

// Stream sends a command the daemon answers with a stream and hands every
// line it sends to each, until ctx ends, the daemon closes the stream, or
// each returns an error. The errors are TryExecute's when the daemon is not
// there or refuses the request.
func Stream(
	ctx context.Context,
	socketPath string,
	cmd action.Command,
	each func(line []byte) error,
) error {
	conn, err := dial(ctx, socketPath)
	if err != nil {
		return err
	}

	defer func() { _ = conn.Close() }()

	// Closing the connection is what ends a read blocked on the daemon.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	reader := bufio.NewReader(conn)

	_, err = roundTrip(conn, reader, cmd)
	if err != nil {
		return err
	}

	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			err = each(line)
			if err != nil {
				return err
			}
		}

		if readErr != nil {
			if ctx.Err() != nil || errors.Is(readErr, io.EOF) {
				return nil
			}

			return derrors.Wrapf(readErr, derrors.CodeIPCFailed, "reading the daemon's stream")
		}
	}
}

// ResolveSocketPath returns the configured socket path when --config is set,
// otherwise the default socket path without reading config from disk.
func ResolveSocketPath(cliConfigPath string) string {
	if cliConfigPath == "" {
		return config.DefaultSocketPath
	}

	resolved := config.ResolvePath(cliConfigPath)

	cfg, err := config.Load(resolved)
	if err != nil {
		return config.DefaultSocketPath
	}

	return cfg.Settings.SocketFile
}
