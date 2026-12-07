package markdown

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func plain(l Line) string {
	var b strings.Builder
	for _, r := range l {
		b.WriteString(r.Text)
	}
	return b.String()
}

func plains(ls []Line) []string {
	var out []string
	for _, l := range ls {
		out = append(out, plain(l))
	}
	return out
}

// Marks go and scopes come: bold, inline code, italics, links, headings.
func TestInline(t *testing.T) {
	ls := Render("# Title\n\nuse **bold**, `code`, *it* and [a link](http://x)", "go", 80)
	require.Equal(t, []string{"Title", "", "use bold, code, it and a link"}, plains(ls))
	require.Equal(t, "markup.heading", ls[0][0].Scope)
	scopes := map[string]string{}
	for _, r := range ls[2] {
		scopes[r.Text] = r.Scope
	}
	require.Equal(t, "markup.bold", scopes["bold"])
	require.Equal(t, "markup.raw.inline", scopes["code"])
	require.Equal(t, "markup.italic", scopes["it"])
}

// A fenced block is code: highlighted by its language, never wrapped; a
// fence without one takes the file's.
func TestFence(t *testing.T) {
	ls := Render("```go\nfunc f() int\n```\n\ntext", "go", 5)
	require.Equal(t, []string{"func f() int", "", "text"}, plains(ls))
	require.Equal(t, "keyword", strings.SplitN(ls[0][0].Scope, ".", 2)[0], "func is a keyword")

	ls = Render("```\nreturn 1\n```", "go", 80)
	require.Equal(t, "keyword", strings.SplitN(ls[0][0].Scope, ".", 2)[0])

	ls = Render("```nosuchlang\nx y\n```", "", 80)
	require.Equal(t, []string{"x y"}, plains(ls))
}

// Prose wraps at spaces to the width; blank lines don't pile up and none
// is left at the ends; a rule is a line of its own.
func TestWrapAndBlanks(t *testing.T) {
	ls := Render("\n\naa bb cc dd\n\n\n\nee\n---\n", "", 5)
	require.Equal(t, []string{"aa bb", "cc dd", "", "ee", "─────"}, plains(ls))
}

func TestEntities(t *testing.T) {
	require.Equal(t, []string{"a_b *c* <d>"}, plains(Render(`a\_b \*c\* &lt;d&gt;`, "", 80)))
}
