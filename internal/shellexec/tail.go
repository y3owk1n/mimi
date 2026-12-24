package shellexec

// TailBuffer keeps the last bytes written to it, up to a limit. A command that
// logs a lot cannot grow the daemon's memory, and its last lines, which usually
// say why it failed, are still there to report.
//
// Write always reports the full length. A short count makes os/exec stop
// reading the command's output, and the command's next write then fails.
type TailBuffer struct {
	data  []byte
	limit int
}

// NewTailBuffer returns a buffer that keeps the last limit bytes.
func NewTailBuffer(limit int) *TailBuffer {
	return &TailBuffer{limit: limit}
}

// Write keeps the end of what has been written so far.
func (t *TailBuffer) Write(data []byte) (int, error) {
	t.data = append(t.data, data[max(0, len(data)-t.limit):]...)

	// Trim only at twice the limit, so small writes do not each move the tail.
	if len(t.data) > 2*t.limit {
		t.data = t.data[:copy(t.data, t.Bytes())]
	}

	return len(data), nil
}

// Bytes is the last limit bytes written.
func (t *TailBuffer) Bytes() []byte {
	return t.data[max(0, len(t.data)-t.limit):]
}

// String is Bytes as text.
func (t *TailBuffer) String() string {
	return string(t.Bytes())
}
