package shellexec

import (
	"strings"
	"unicode"
)

// Quote is path as one word of a shell command.
func Quote(path string) string {
	special := func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char) &&
			!strings.ContainsRune("/._-+@%", char)
	}

	if !strings.ContainsFunc(path, special) {
		return path
	}

	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}
