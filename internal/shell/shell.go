// Package shell runs a command line through the shell, feeding it text.
package shell

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"time"
)

// Timeout ends a command that doesn't finish: a hung one must not hang
// the editor.
const Timeout = 30 * time.Second

// Run runs line with `sh -c`, input on its stdin. It returns what the
// command wrote to stdout; err is non-nil if it couldn't start or exited
// with failure, and then Stderr is the first line it complained with.
func Run(line string, input []byte) (out []byte, err *Error) {
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", line)
	cmd.Stdin = bytes.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if e := cmd.Run(); e != nil {
		first, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		if ctx.Err() != nil {
			first = "timed out"
		}
		return stdout.Bytes(), &Error{Cause: e, Stderr: first}
	}
	return stdout.Bytes(), nil
}

// Error is a command that failed: what ran, and what it said.
type Error struct {
	Cause  error
	Stderr string
}

func (e *Error) Error() string {
	if e.Stderr != "" {
		return e.Stderr
	}
	return e.Cause.Error()
}
