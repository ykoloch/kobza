package render

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/markdown"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
)

func TestWrap(t *testing.T) {
	require.Equal(t, []string{"aa bb", "cc"}, wrap("aa bb cc", 5))
	require.Equal(t, []string{"one", "two"}, wrap("one\ntwo", 20), "a line break stays")
	require.Equal(t, []string{"abcd", "ef"}, wrap("abcdef", 4), "a long word is cut")
	require.Equal(t, []string{""}, wrap("", 4))
}

// The message of a diagnostic over the cursor is written against the
// right edge, starting a row below the top; none over it, none shown.
func TestDrawDiagnosticMessage(t *testing.T) {
	scr := newScreen(t, 30, 6)
	diags := []Diag{{Start: 0, End: 3, Severity: 1, Message: "oops"}}

	Draw(scr, text.New([]byte("abcdef")), 0, at(1), mode.Normal, ao, Status{Diags: diags})
	require.Equal(t, "oops", rowText(scr, 1)[26:])

	scr = newScreen(t, 30, 6)
	Draw(scr, text.New([]byte("abcdef")), 0, at(5), mode.Normal, ao, Status{Diags: diags})
	require.NotContains(t, rowText(scr, 1), "oops", "cursor is past it")
}

// Severities have glyphs of their own.
func TestSignGlyphs(t *testing.T) {
	require.Equal(t, []rune{'●', '▲', '◆', '○'}, []rune{signGlyph(1), signGlyph(2), signGlyph(3), signGlyph(4)})
}

// A hover box is drawn under the cursor line with its text inside, long
// documentation scrolls and says there is more.
func TestDrawHover(t *testing.T) {
	scr := newScreen(t, 40, 24)
	lines := []markdown.Line{{{Text: "func f()", Scope: "keyword"}}, {{Text: "docs here"}}}
	Draw(scr, text.New([]byte("abc\n")), 0, at(0), mode.Normal, ao, Status{Hover: lines})
	require.Contains(t, rowText(scr, 2), "func f()")
	require.Contains(t, rowText(scr, 3), "docs here")

	var long []markdown.Line
	for i := range 30 {
		long = append(long, markdown.Line{{Text: strings.Repeat("x", i%3+1)}})
	}
	scr = newScreen(t, 40, 24)
	Draw(scr, text.New([]byte("abc\n")), 0, at(0), mode.Normal, ao, Status{Hover: long})
	require.Contains(t, rowText(scr, 2+hoverRows), "↓")
	scr = newScreen(t, 40, 24)
	Draw(scr, text.New([]byte("abc\n")), 0, at(0), mode.Normal, ao, Status{Hover: long, HoverTop: 99})
	require.NotContains(t, rowText(scr, 2+hoverRows), "↓", "scrolled to the end")
}
