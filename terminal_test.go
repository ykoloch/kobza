package main

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// sink is a terminal that remembers what was written and whether it was
// closed.
type sink struct {
	strings.Builder
	closed bool
}

func (s *sink) Close() error { s.closed = true; return nil }

func opening(s *sink) func() (io.WriteCloser, error) {
	return func() (io.WriteCloser, error) { return s, nil }
}

// Konsole answers win32-input-mode and its keys come out wrong, so the
// mode is reset right after tcell turns it on: exactly DECRST 9001, and
// the terminal is let go.
func TestWin32InputIsReset(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "freebsd"} {
		s := &sink{}
		resetWin32Input(goos, opening(s))
		require.Equal(t, "\x1b[?9001l", s.String(), goos)
		require.True(t, s.closed, goos)
	}
}

// On Windows the mode is how the console sends keys: nothing is written
// and the terminal is not even opened.
func TestWin32InputStaysOnWindows(t *testing.T) {
	opened := false
	resetWin32Input("windows", func() (io.WriteCloser, error) {
		opened = true
		return &sink{}, nil
	})
	require.False(t, opened)
}

// No terminal to write to (a pipe, a service) is not a failure.
func TestWin32InputNoTerminal(t *testing.T) {
	require.NotPanics(t, func() {
		resetWin32Input("linux", func() (io.WriteCloser, error) { return nil, errors.New("no tty") })
	})
}
