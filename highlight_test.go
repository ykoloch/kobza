package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/highlight"
	"github.com/ykoloch/kobza/internal/text"
)

// A .go file gets spans for its text; they follow an edit; another
// language, or none, changes them; a file with no grammar has none.
func TestRefreshHighlight(t *testing.T) {
	a := &App{buf: text.New([]byte("package p\n")), path: "x.go"}
	a.refreshHighlight()
	require.Equal(t, 10, a.syn.spans.Len())
	require.True(t, strings.HasPrefix(a.syn.spans.Scope(0), "keyword"), "package")

	typeKeys(a, "iXX")
	a.refreshHighlight()
	require.Equal(t, 12, a.syn.spans.Len(), "reparsed after the edit")

	a.path = "x.zig"
	a.refreshHighlight()
	require.Equal(t, 0, a.syn.spans.Len(), "no grammar")

	a.path = ""
	a.refreshHighlight()
	require.Equal(t, 0, a.syn.spans.Len(), "scratch buffer")
}

// Opening another file replaces the spans, even if both buffers are at the
// same version.
func TestHighlightFollowsBuffer(t *testing.T) {
	a := &App{buf: text.New([]byte("package p\n")), path: "a.go"}
	a.refreshHighlight()
	a.buf = text.New([]byte("x"))
	a.path = "b.go"
	a.refreshHighlight()
	require.Equal(t, 1, a.syn.spans.Len())
}

// A text over highlight.MaxSize gets no syntax tree, so opening it doesn't
// freeze the editor; once it is cut down under the limit, the tree is back.
func TestHighlightSkipsHugeText(t *testing.T) {
	big := []byte("package p\n" + strings.Repeat("// x\n", highlight.MaxSize/5+1))
	a := &App{buf: text.New(big), path: "x.go"}
	a.refreshHighlight()
	require.Nil(t, a.syn.session, "too big for a tree")
	require.Equal(t, 0, a.syn.spans.Len())

	a.buf.Delete(len("package p\n"), a.buf.Len())
	a.refreshHighlight()
	require.NotNil(t, a.syn.session, "small again")
	require.Equal(t, len("package p\n"), a.syn.spans.Len())
	require.True(t, strings.HasPrefix(a.syn.spans.Scope(0), "keyword"))
}
