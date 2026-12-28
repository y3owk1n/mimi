# mimi coding standards

The rules for code in this repo. More specific rules have pages of their own:

- [Go conventions](go/CONVENTIONS.md): style, imports, naming, error handling
- [Objective-C guidelines](go/OBJECTIVE_C.md): files, naming, memory management
- [Testing patterns](testing/TESTING_PATTERNS.md): the two tiers, file names, table-driven tests

[Contributing](../CONTRIBUTING.md) has the commit format and the checks to run before a pull request.

---

## Table of contents

- [General standards](#general-standards)
- [Logging standards](#logging-standards)
- [Error handling](#error-handling)
- [Documentation standards](#documentation-standards)
- [References](#references)

---

## General standards

### File formatting

`.editorconfig` sets these rules for all files:

- Character encoding: UTF-8
- Line endings: LF
- Indentation: tabs, displayed 4 wide
- Trailing whitespace: trimmed
- Final newline: required

### Naming conventions

- Directories: lowercase, underscore-separated
- Files: lowercase, underscore-separated
- Test files: `*_test.go`, `*_integration_test.go`

---

## Logging standards

### Logger

mimi uses `*zap.SugaredLogger` from `go.uber.org/zap`. A constructor that accepts a logger must tolerate `nil` by falling back to `zap.NewNop()`.

The daemon names each subsystem's logger where it wires it (`logger.Named("tiling")`), and every console line starts with that name. A message does not repeat it, so write `logger.Debugw("showing", ...)` and not `"dropzone: showing"`. Objective-C code logs through the same logger, as [go/OBJECTIVE_C.md](go/OBJECTIVE_C.md#logging) describes.

### Log levels

- `debug`: anything per event, per pass, or per drag, such as event routing, hook matching, and AX observer installs
- `info`: daemon lifecycle and config, such as startup, shutdown, and a config reload
- `warn`: mimi degraded or fell back and kept running, such as a missing Accessibility permission, a failed config reload, or a user hook or command that failed
- `error`: an operation failed with no fallback and nothing upstream reports it. Every error prints a stack trace, so a failure the user caused, such as a hook exiting non-zero, is a warning

Log an error once, where it is handled. A function that returns an error does not also log it.

Messages are lowercase, with no trailing period, emoji, or prefix. A reason that follows the message goes after a comma (`"pass skipped, space changed"`), not a colon or semicolon.

### Fields

Use structured fields instead of interpolated messages:

```go
logger.Warnw("config reload failed", "trigger", trigger, "err", err)
logger.Warnw("hook failed", "kind", evt.Kind, "index", hookIndex, "exit", err)
```

Never log window titles, hook command contents, or other user payloads. Log counts, lengths, IDs, booleans, and durations instead.

---

## Error handling

Use the `derrors` package for structured errors. Never return a bare `errors.New` across a package boundary.

```go
import derrors "github.com/y3owk1n/mimi/internal/errors"

// Create new error
return derrors.New(derrors.CodeInternal, "something went wrong")

// Wrap existing error
return derrors.Wrapf(err, derrors.CodeConfigIOFailed, "reading config")
```

The available error codes are the `Code*` constants in `internal/errors/errors.go`.

---

## Documentation standards

### Code comments

Comment:

- Complex algorithms or logic
- Non-obvious performance optimizations
- Workarounds for bugs or limitations
- Public APIs and exported symbols

Do not comment:

- Obvious code
- What the code already states
- Outdated information (update or remove it)

### Package documentation

Every package has a `doc.go` file that says what the package is for.

---

## References

- [Effective Go](https://golang.org/doc/effective_go)
- [Go Code Review Comments](https://github.com/golang/go/wiki/CodeReviewComments)
- [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md)
- [Apple Coding Guidelines for Cocoa](https://developer.apple.com/library/archive/documentation/Cocoa/Conceptual/CodingGuidelines/CodingGuidelines.html)
