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
