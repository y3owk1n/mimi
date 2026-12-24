package shellexec_test

import (
	"testing"

	"github.com/y3owk1n/mimi/internal/shellexec"
)

func TestTailBuffer_KeepsTheEndAndReportsEveryByteWritten(t *testing.T) {
	t.Parallel()

	buf := shellexec.NewTailBuffer(4)

	for _, write := range []struct{ data, kept string }{
		{"ab", "ab"},
		{"cde", "bcde"},
		{"fgh", "efgh"},
		{"ijk", "hijk"},
		{"0123456789", "6789"},
		{"", "6789"},
	} {
		written, err := buf.Write([]byte(write.data))
		if err != nil {
			t.Fatalf("Write(%q) error = %v, want nil", write.data, err)
		}

		if written != len(write.data) {
			t.Fatalf("Write(%q) = %d, want %d", write.data, written, len(write.data))
		}

		if got := buf.String(); got != write.kept {
			t.Fatalf("after Write(%q) kept %q, want %q", write.data, got, write.kept)
		}
	}
}
