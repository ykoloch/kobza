package render

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/tree"
)

// The tree takes min(30, width/3) columns and a line right of it; the
// gutter and the text move right past them. A row: one blank, two per
// depth level, the icon, a blank, the name.
func TestDrawTree(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "sub"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "sub", "in.go"), nil, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "notes"), nil, 0o644))
	tr := tree.New(root)
	tr.Expand() // sub/

	// 60 wide: a 20-column tree, the line at 20, the gutter from 21:
	// sign, one digit, separator, so text from 24
	scr := newScreen(t, 60, 5)
	Draw(scr, text.New([]byte("ab")), 0, at(0), mode.Normal, ao, Status{Tree: tr})
	cell := func(x, y int) rune { r, _, _, _ := scr.GetContent(x, y); return r }

	require.Equal(t, '│', cell(20, 0))
	require.Equal(t, '│', cell(20, 4), "down the whole text area")
	require.Equal(t, '1', cell(22, 0), "line number after the tree")
	require.Equal(t, 'a', cell(24, 0))

	require.Equal(t, folderOpenIcon, cell(1, 0))
	require.Equal(t, 's', cell(3, 0))
	require.Equal(t, lang.Detect("in.go").Icon, cell(3, 1), "a level deeper: two more blanks")
	require.Equal(t, 'i', cell(5, 1))
	require.Equal(t, fileIcon, cell(1, 2), "no language: the plain file icon")
}

// The cursor's row gets a band across the panel only while the tree has
// focus: unfocused, it looks like the rest.
func TestDrawTreeFocus(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "a"), nil, 0o644))
	tr := tree.New(root)
	scr := newScreen(t, 60, 5)
	style := func(x, y int) any { _, _, s, _ := scr.GetContent(x, y); return s }

	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Tree: tr})
	require.Equal(t, baseStyle, style(10, 0), "unfocused: no band")

	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Tree: tr, TreeFocus: true})
	band := u.base.Patch(u.treeFocus).Tcell()
	require.Equal(t, band, style(10, 0), "past the name, to the panel's edge")
	require.Equal(t, baseStyle, style(10, 1), "only the cursor's row")
}

// A filter shows its query on the panel's last row, with a cursor while
// typing, and the matched runes of the names in the highlight style.
func TestDrawTreeFilter(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), nil, 0o644))
	tr := tree.New(root)
	tr.StartFilter()
	tr.FilterType('m')
	tr.FilterType('n')

	scr := newScreen(t, 60, 6)
	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Tree: tr, TreeFocus: true})
	cell := func(x, y int) (rune, any) { r, _, s, _ := scr.GetContent(x, y); return r, s }

	// newScreen adds the footer: the panel is 6 rows, the query on the last
	r, _ := cell(1, 5)
	require.Equal(t, '/', r)
	r, _ = cell(2, 5)
	require.Equal(t, 'm', r)
	r, _ = cell(3, 5)
	require.Equal(t, 'n', r)

	// "main.go": m at 0 and n at 3 are matched; a at 1 is not
	// the icon is at x=1, a blank at 2, the name from x=3
	_, m := cell(3, 0)
	_, a := cell(4, 0)
	_, n := cell(6, 0)
	_, rest := cell(7, 0) // '.'
	require.NotEqual(t, a, m, "a matched rune has its own style")
	require.NotEqual(t, a, n)
	require.Equal(t, a, rest, "the unmatched ones look alike")
}
