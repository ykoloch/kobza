package main

import (
	"os"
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

// bufOffset reads one line of the buffer and must agree with offsetIn on
// the whole text, also after edits split the buffer into pieces.
func TestBufOffsetAgreesWithOffsetIn(t *testing.T) {
	buf := text.New([]byte("ab\néx😀y\nlast"))
	buf.Insert(1, []byte("Q\n")) // a piece boundary and a new line
	buf.Delete(8, 9)
	src := buf.Bytes()
	for _, enc := range []lsp.Encoding{lsp.UTF8, lsp.UTF16} {
		for line := range 6 {
			for ch := range 12 {
				pos := lsp.Position{Line: line, Character: ch}
				require.Equal(t, offsetIn(src, pos, enc), bufOffset(buf, pos, enc), "%+v enc %v", pos, enc)
			}
		}
	}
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

func edit1(l1, c1, l2, c2 int, s string) lsp.TextEdit {
	return lsp.TextEdit{Range: lsp.Range{Start: lsp.Position{Line: l1, Character: c1}, End: lsp.Position{Line: l2, Character: c2}}, NewText: s}
}

// Edits are resolved against the original text and come out last first,
// so applying them in that order never moves a later one.
func TestResolveEdits(t *testing.T) {
	src := []byte("foo bar\nfoo")
	spans := resolveEdits(src, []lsp.TextEdit{edit1(0, 0, 0, 3, "x"), edit1(1, 0, 1, 3, "yy")}, lsp.UTF16)
	require.Equal(t, []byteEdit{{8, 11, "yy"}, {0, 3, "x"}}, spans)
}

// The breadcrumb is the chain of functions and types around the cursor;
// fields and variables don't count.
func TestBreadcrumb(t *testing.T) {
	a := &App{buf: text.New([]byte("type T struct{}\nfunc (T) F() {\n\tx := 1\n}\n")), path: "x.go"}
	rng := func(l1, l2 int) lsp.Range {
		return lsp.Range{Start: lsp.Position{Line: l1}, End: lsp.Position{Line: l2 + 1}}
	}
	a.lsp.client = lsp.NewTestClient()
	a.lsp.symBuf = a.buf
	a.lsp.symbols = []lsp.Symbol{
		{Name: "T", Kind: lsp.KindStruct, Range: rng(0, 0)},
		{Name: "F", Kind: lsp.KindMethod, Range: rng(1, 3), Children: []lsp.Symbol{
			{Name: "x", Kind: 13, Range: rng(2, 2)},
		}},
	}
	require.Equal(t, "T", a.breadcrumb())
	typeKeys(a, "jj")
	require.Equal(t, "F", a.breadcrumb(), "x is a variable: not named")
	typeKeys(a, "jj")
	require.Equal(t, "", a.breadcrumb(), "below the function")
}

// A rename's edits land in the open buffer (one undo step) and in files
// that aren't open, which are rewritten; the user's buffer is current after.
func TestApplyEdits(t *testing.T) {
	a := bufDir(t, map[string]string{"a.go": "foo foo", "b.go": "x foo\n"})
	run(a, "o a.go")
	edits := map[string][]lsp.TextEdit{
		lsp.URI("a.go"): {edit1(0, 0, 0, 3, "bar"), edit1(0, 4, 0, 7, "bar")},
		lsp.URI("b.go"): {edit1(0, 2, 0, 5, "bar")},
	}
	a.applyEdits(lsp.UTF16, edits)
	require.Equal(t, "bar bar", a.buf.String())
	require.Equal(t, "a.go", a.path)
	got, _ := os.ReadFile("b.go")
	require.Equal(t, "x bar\n", string(got))
	require.Len(t, a.docs, 1, "b.go was not opened")

	typeKeys(a, "u")
	require.Equal(t, "foo foo", a.buf.String(), "one undo step")
}

// ]d goes to the next diagnostic and selects it, [d to the one before,
// both wrapping round.
func TestGotoDiagnostic(t *testing.T) {
	a := &App{buf: text.New([]byte("aaa\nbbb\nccc\n")), path: "x.go"}
	a.lsp.client = lsp.NewTestClient()
	a.lsp.diags = map[string][]lsp.Diagnostic{absPath("x.go"): {
		{Range: lsp.Range{Start: lsp.Position{Line: 1}, End: lsp.Position{Line: 1, Character: 2}}, Severity: 1},
		{Range: lsp.Range{Start: lsp.Position{Line: 2}, End: lsp.Position{Line: 2, Character: 1}}, Severity: 2},
	}}
	typeKeys(a, "]d")
	require.Equal(t, text.Range{Anchor: 4, Head: 6}, a.sel.Primary())
	typeKeys(a, "]d")
	require.Equal(t, 8, a.sel.Primary().Anchor)
	typeKeys(a, "]d")
	require.Equal(t, 4, a.sel.Primary().Anchor, "wrapped")
	typeKeys(a, "[d")
	require.Equal(t, 8, a.sel.Primary().Anchor, "back, wrapped")
	typeKeys(a, "[d")
	require.Equal(t, 4, a.sel.Primary().Anchor)
}

// A symbol is gone to by its name's place when the server gives one.
func TestSymbolPlace(t *testing.T) {
	whole := lsp.Range{Start: lsp.Position{Line: 1}, End: lsp.Position{Line: 9}}
	name := lsp.Range{Start: lsp.Position{Line: 1, Character: 5}, End: lsp.Position{Line: 1, Character: 6}}
	require.Equal(t, name, symbolPlace(lsp.Symbol{Range: whole, Selection: name}).Range)
	require.Equal(t, whole, symbolPlace(lsp.Symbol{Range: whole}).Range)
}
