package action

import (
	"encoding/json"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// QueryKind names one of the queries.
type QueryKind string

// The queries, by the name mimi query takes.
const (
	QueryKindSpace     QueryKind = "space"
	QueryKindSpaces    QueryKind = "spaces"
	QueryKindWindow    QueryKind = "window"
	QueryKindWindows   QueryKind = "windows"
	QueryKindMinimized QueryKind = "minimized"
	QueryKindDisplays  QueryKind = "displays"
	QueryKindMargins   QueryKind = "margins"
)

// AnswerQuery runs one query for the daemon and returns the JSON that mimi
// query prints for it. The queries about windows read the desktop that the
// actions and the tiling engine use. An application too busy to answer can
// take 1.5 seconds, and these queries then report what that desktop already
// knows. Every other query reads a new desktop and releases its windows
// afterwards.
func AnswerQuery(kind QueryKind) (json.RawMessage, error) {
	desktop := newNativeDesktop()
	defer desktop.releaseAll()

	executor := NewExecutor(desktop)
	windows := NewExecutor(queryDesktop{defaultDesktop})

	switch kind {
	case QueryKindSpace:
		return encodeAnswer(executor.QuerySpace())
	case QueryKindSpaces:
		return encodeAnswer(executor.QuerySpaces())
	case QueryKindWindow:
		return encodeAnswer(windows.QueryWindow())
	case QueryKindWindows:
		return encodeAnswer(windows.QueryWindows())
	case QueryKindMinimized:
		return encodeAnswer(windows.QueryMinimized())
	case QueryKindDisplays:
		return encodeAnswer(executor.QueryDisplays())
	case QueryKindMargins:
		return encodeAnswer(executor.QueryMargins())
	default:
		return nil, derrors.Newf(derrors.CodeInvalidInput, "unknown query %q", kind)
	}
}

func encodeAnswer(answer any, err error) (json.RawMessage, error) {
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(answer)
	if err != nil {
		return nil, derrors.Wrapf(err, derrors.CodeSerializationFailed, "encoding query result")
	}

	return data, nil
}
