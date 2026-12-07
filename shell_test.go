package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// :insert-output and :append-output run the rest of the line as a shell
// command and put what it prints before or after the selection.
func TestInsertAppendOutputCommands(t *testing.T) {
	a := newText("abc")
	a.sel = text.Single(text.Range{Anchor: 1, Head: 2}) // "b"
	run(a, "insert-output echo   hi there")
	require.Equal(t, "ahi thereb"+"c", a.buf.String())

	b := newText("abc")
	b.sel = text.Single(text.Range{Anchor: 1, Head: 2})
	run(b, "append-output printf X")
	require.Equal(t, "abXc", b.buf.String())

	run(b, "append-output")
	require.True(t, b.msg.err, "no command")
}
