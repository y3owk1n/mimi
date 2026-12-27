package config

import (
	"errors"

	"github.com/BurntSushi/toml"
)

// ErrorLine is the line of the config file that err, from Load, is about, or 0
// when it names none.
func ErrorLine(err error) int {
	if parse, ok := errors.AsType[toml.ParseError](err); ok {
		return parse.Position.Line
	}

	return 0
}
