package render

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// newScreen returns an in-memory screen of the given size: no terminal needed.
func newScreen(t *testing.T, w, h int) tcell.SimulationScreen {
	t.Helper()
	scr := tcell.NewSimulationScreen("UTF-8")
	require.NoError(t, scr.Init())
	scr.SetSize(w, h)
	t.Cleanup(scr.Fini)
	return scr
}

// rows reads the screen back as one string per row, trailing blanks trimmed.
func rows(scr tcell.Screen) []string {
	w, h := scr.Size()
	out := make([]string, h)
	for y := range h {
		var sb strings.Builder
		for x := range w {
			r, _, _, _ := scr.GetContent(x, y)
			sb.WriteRune(r)
		}
		out[y] = strings.TrimRight(sb.String(), " ")
	}
	return out
}

func TestDraw(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    []string
	}{
		{"empty buffer", "", []string{"", "", ""}},
		{"lines start at column 0", "ab\ncd", []string{"ab", "cd", ""}},
		{"empty line", "a\n\nb", []string{"a", "", "b"}},
		{"cyrillic is one cell per rune", "привет", []string{"привет", "", ""}},
		{"clipped at bottom edge", "a\nb\nc\nd", []string{"a", "b", "c"}},
		// tabs: tab width 4, a tab jumps to the NEXT multiple of 4
		{"tab at line start", "\tx", []string{"    x", "", ""}},
		{"tab mid stop", "ab\tc", []string{"ab  c", "", ""}},
		{"tab exactly on stop", "abcd\te", []string{"abcd    e", "", ""}},
		{"two tabs", "\t\tx", []string{"        x", "", ""}},
		{"tab does not leak to next line", "\tx\ny", []string{"    x", "y", ""}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 10, 3)
			Draw(scr, text.New([]byte(c.content)))
			require.Equal(t, c.want, rows(scr))
		})
	}
}

// Each frame is drawn from scratch: cells from the previous frame that the
// new one doesn't cover must not survive.
func TestDrawClearsPreviousFrame(t *testing.T) {
	scr := newScreen(t, 10, 3)
	Draw(scr, text.New([]byte("hello\nworld")))
	Draw(scr, text.New([]byte("hi")))
	require.Equal(t, []string{"hi", "", ""}, rows(scr))
}
