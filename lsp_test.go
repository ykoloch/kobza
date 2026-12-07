package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/lsp"
	"github.com/ykoloch/kobza/internal/text"
)

// A protocol position is a line and a column counted in the server's
// units; offsetIn turns it into a byte offset: "é" is 2 bytes and 1 UTF-16
// unit, the emoji 4 bytes and 2.
func TestOffsetIn(t *testing.T) {
	src := []byte("ab\néx😀y\nlast")
	require.Equal(t, 1, offsetIn(src, lsp.Position{Line: 0, Character: 1}, lsp.UTF16))
	require.Equal(t, 5, offsetIn(src, lsp.Position{Line: 1, Character: 1}, lsp.UTF16), "after é")
	require.Equal(t, 10, offsetIn(src, lsp.Position{Line: 1, Character: 4}, lsp.UTF16), "after the emoji")
	require.Equal(t, 10, offsetIn(src, lsp.Position{Line: 1, Character: 7}, lsp.UTF8), "UTF-8 counts bytes")
	require.Equal(t, 11+5, offsetIn(src, lsp.Position{Line: 2, Character: 99}, lsp.UTF16), "past the end of the line: its end")
	require.Equal(t, len(src), offsetIn(src, lsp.Position{Line: 9}, lsp.UTF16), "past the last line: the end")
}

func TestLineAt(t *testing.T) {
	src := []byte("one\ntwo\nthree")
	require.Equal(t, "two", lineAt(src, 5))
	require.Equal(t, "one", lineAt(src, 0))
	require.Equal(t, "three", lineAt(src, len(src)))
}

// The gutter marks the worst severity of a line; the footer shows the
// message of the cursor line's diagnostic.
func TestDiagnosticsSigns(t *testing.T) {
	a := &App{buf: text.New([]byte("a\nb\nc\n")), path: "x.go"}
	a.lsp.diags = map[string][]lsp.Diagnostic{absPath("x.go"): {
		{Range: lsp.Range{Start: lsp.Position{Line: 1}}, Severity: lsp.SeverityWarning, Message: "warn"},
		{Range: lsp.Range{Start: lsp.Position{Line: 1}}, Severity: lsp.SeverityError, Message: "bad\nmore"},
	}}
	require.Equal(t, map[int]int{1: 1}, a.signs())

	_, ok := a.diagnosticAtCursor()
	require.False(t, ok, "cursor is on line 0")

	typeKeys(a, "j")
	m, ok := a.diagnosticAtCursor()
	require.True(t, ok)
	require.Equal(t, message{text: "warn"}, m, "the first one, its first line")

	a.lsp.diags = nil
	require.Nil(t, a.signs())
}

// Without a server, the goto keys say so instead of doing nothing.
func TestGotoWithoutServer(t *testing.T) {
	a := &App{buf: text.New([]byte("x\n"))}
	typeKeys(a, "gd")
	require.True(t, a.msg.err)
	require.Contains(t, a.msg.text, "no language server")
}

// jumpTo in the open file moves the cursor to the place.
func TestJumpToSameFile(t *testing.T) {
	a := &App{buf: text.New([]byte("ab\ncdé\n")), path: "x.go"}
	a.jumpTo(lsp.UTF16, lsp.Location{URI: lsp.URI("x.go"), Range: lsp.Range{Start: lsp.Position{Line: 1, Character: 2}}})
	require.Equal(t, 5, a.sel.Primary().Head)
}
