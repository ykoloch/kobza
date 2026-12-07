package render

import (
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/theme"
)

// ao sets "reversed" on ui.cursor and ui.cursor.primary, and real colors on
// ui.cursor.primary.normal: the cursor is those colors as they are. Layered,
// the modifier would come along and flip them into a dark, hidden block.
func TestCursorStyleIsOneScope(t *testing.T) {
	th, err := theme.Load("ao")
	require.NoError(t, err)
	s := modeCursorStyle(th, "normal", true)
	require.Equal(t, th.Get("ui.cursor.primary.normal"), s)
	require.Zero(t, s.Attrs&tcell.AttrReverse)
}

// Whatever the theme, the primary cursor is the theme's own style for it, or
// reversed text when the theme has none.
func TestCursorStyleAllThemes(t *testing.T) {
	for _, name := range theme.Names() {
		th, err := theme.Load(name)
		require.NoError(t, err, name)
		for _, m := range []string{"normal", "insert", "select"} {
			want := th.Get("ui.cursor.primary." + m)
			if want == (theme.Style{}) {
				want = theme.Style{Attrs: tcell.AttrReverse}
			}
			require.Equal(t, want, modeCursorStyle(th, m, true), name+" "+m)
		}
	}
}

// In every theme with true colors the cursor shows: against the selection
// it sits in, against the cursor line's band and against the plain
// background, and its glyph reads on it. Some themes' own cursor colors
// sink into their selection; visibleCursor draws those as inverse text.
func TestCursorVisibleInAllThemes(t *testing.T) {
	for _, name := range theme.Names() {
		th, err := theme.Load(name)
		require.NoError(t, err)
		u := newUI(th)
		backdrops := map[string]theme.Style{
			"selection": u.base.Patch(u.selection),
			"line":      u.cursorline,
			"plain":     u.base,
		}
		for what, under := range backdrops {
			if !under.Bg.IsRGB() {
				continue
			}
			s := visibleCursor(under, u.cursor, u.base)
			if s.Attrs&tcell.AttrReverse != 0 || !s.Bg.IsRGB() {
				continue
			}
			require.GreaterOrEqual(t, contrast(s.Bg, under.Bg), cursorContrast-0.01, "%s: cursor on %s", name, what)
			if s.Fg.IsRGB() {
				require.GreaterOrEqual(t, contrast(s.Fg, s.Bg), glyphContrast-0.01, "%s: glyph on cursor, over %s", name, what)
			}
		}
	}
}

// A cursor with colors of its own that stand out is left as the theme made it.
func TestCursorKeptWhenVisible(t *testing.T) {
	th, err := theme.Load("catppuccin_mocha")
	require.NoError(t, err)
	u := newUI(th)
	for _, under := range []theme.Style{u.base.Patch(u.selection), u.cursorline} {
		require.Equal(t, under.Patch(u.cursor), visibleCursor(under, u.cursor, u.base))
	}
}

// The symbol under the cursor is marked wherever it occurs, in the
// selection's own background in catppuccin_mocha. Under the selection that
// mark must give way: else the selection looks like nothing was selected,
// is drawn reversed, and the cursor with it, a light glyph on a dark cell.
func TestCursorOnOccurrenceUnderSelection(t *testing.T) {
	th, err := theme.Load("catppuccin_mocha")
	require.NoError(t, err)
	scr := newScreen(t, 40, 4)
	buf := text.New([]byte("fmt.Println(x)\nfmt.Println(y)\n"))
	sel := text.Single(text.Range{Anchor: 4, Head: 11}) // "Println", cursor on its last n
	Draw(scr, buf, 0, sel, mode.Normal, th, Status{Occurrences: [][2]int{{4, 11}, {19, 26}}})

	style := func(col, row int) (bg tcell.Color, reversed bool) {
		_, st, _ := scr.Get(textCol+col, row)
		_, bg, attrs := st.Decompose()
		return bg, attrs&tcell.AttrReverse != 0
	}
	surface1 := tcell.NewHexColor(0x45475a)
	rosewater := tcell.NewHexColor(0xf5e0dc)

	bg, rev := style(4, 0)
	require.Equal(t, surface1, bg, "selected P")
	require.False(t, rev, "selection reversed")
	bg, rev = style(10, 0)
	require.Equal(t, rosewater, bg, "cursor on the last n")
	require.False(t, rev, "cursor reversed")
	// the other place of the symbol is marked, but not as a selection is
	_, other, _ := scr.Get(textCol+4, 1)
	bg, _ = style(4, 1)
	require.NotEqual(t, surface1, bg, "the other occurrence looks selected")
	require.NotEqual(t, tcell.UnderlineStyleNone, other.GetUnderlineStyle(), "the other occurrence is marked")
}

// In no theme does the mark on a symbol's other places look like the
// selection: same background, close shades, or nothing to tell by.
func TestOccurrenceDiffersFromSelection(t *testing.T) {
	for _, name := range theme.Names() {
		th, err := theme.Load(name)
		require.NoError(t, err)
		occ := occurrenceStyle(th)
		sel := th.Get("ui.selection").Patch(th.Get("ui.selection.primary"))
		if occ.Bg == tcell.ColorDefault || sel.Bg == tcell.ColorDefault {
			continue
		}
		require.False(t, close(occ.Bg, sel.Bg), name)
		if occ.Bg.IsRGB() && sel.Bg.IsRGB() {
			require.GreaterOrEqual(t, contrast(occ.Bg, sel.Bg), occurrenceContrast-0.01, name)
		}
	}
}

// A syntax color equal to the selection's background would make the text
// vanish in the selection; it is drawn in a color that reads instead.
func TestSelectedTextKeepsReadable(t *testing.T) {
	th, err := theme.Load("catppuccin_mocha")
	require.NoError(t, err)
	u := newUI(th)
	selBg := u.selection.Bg
	line := u.base
	line.Fg = selBg // the worst case: text exactly the selection's color
	c := cells{ranges: []text.Range{{Anchor: 0, Head: 3}}, cursors: []int{2}, primary: 0}
	_, bg, _ := cellStyle(0, c, line, &u).Decompose()
	fg, _, _ := cellStyle(0, c, line, &u).Decompose()
	require.Equal(t, selBg, bg)
	require.GreaterOrEqual(t, contrast(fg, bg), glyphContrast-0.01)
}

// In every theme, each syntax color that read on the plain background
// reads in the selection too, unless the selection can't offer it.
func TestSyntaxReadsInSelectionAllThemes(t *testing.T) {
	scopes := []string{"keyword", "function", "function.method", "type", "string", "constant", "variable", "operator", "punctuation"}
	c := cells{ranges: []text.Range{{Anchor: 0, Head: 3}}, cursors: []int{2}, primary: 0}
	for _, name := range theme.Names() {
		th, err := theme.Load(name)
		require.NoError(t, err)
		u := newUI(th)
		for _, sc := range scopes {
			line := u.base.Patch(u.scope(sc))
			if !line.Fg.IsRGB() || !line.Bg.IsRGB() {
				continue
			}
			fg, bg, attrs := cellStyle(0, c, line, &u).Decompose()
			if attrs&tcell.AttrReverse != 0 || !fg.IsRGB() || !bg.IsRGB() {
				continue
			}
			was := contrast(line.Fg, line.Bg)
			require.GreaterOrEqual(t, contrast(fg, bg), min(glyphContrast, was)-0.01, "%s: %s in the selection", name, sc)
		}
	}
}
