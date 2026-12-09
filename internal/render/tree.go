package render

import (
	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/tree"
)

// Nerd Font glyphs for rows with no language icon.
const (
	folderIcon     = ''
	folderOpenIcon = ''
	fileIcon       = ''
)

// treeWidth is the panel's width on a screen this wide. The default, want 0,
// is 30 columns but never more than a third of the screen; a width asked
// for is kept up to half of it, and never under 8.
func treeWidth(want, width int) int {
	if want <= 0 {
		return min(30, width/3)
	}
	return min(max(want, 8), width/2)
}

// drawTree paints t into area, and a vertical line right of it: a row is
// indented by its depth, then its icon and name.
func drawTree(scr tcell.Screen, u *ui, t *tree.Tree, focused bool, area rect) {
	for y := area.y; y < area.y+area.h; y++ {
		scr.SetContent(area.x+area.w, y, '│', nil, u.window)
	}
	rows := t.Rows()
	height := area.h
	// the filter's query takes the last row
	if t.FilterActive() {
		height--
		drawFilter(scr, u, t, rect{area.x, area.y + height, area.w, 1})
	}
	for y := range height {
		i := t.Top + y
		if i >= len(rows) {
			break
		}
		r := rows[i]

		// the cursor's row: a band across the panel, only while focused
		base := u.base
		if focused && i == t.Cursor() {
			base = base.Patch(u.treeFocus)
			fill(scr, rect{area.x, area.y + y, area.w, 1}, base.Tcell())
		}
		style := base
		if r.Dir {
			style = style.Patch(u.treeDir)
		}

		x := area.x + 1 + 2*r.Depth
		n := area.x + area.w - x // cells left on the row
		x = setStringN(scr, x, area.y+y, string(rowIcon(r))+" ", n, style.Tcell())
		drawMatch(scr, x, area.y+y, area.x+area.w-x, picker.Item{Text: r.Name, Pos: r.Match}, style.Tcell(), style.Patch(u.special).Tcell(), style.Tcell(), 0)
	}
}

// drawFilter writes the query as "/query", with a cursor after it while
// keys still go to it.
func drawFilter(scr tcell.Screen, u *ui, t *tree.Tree, row rect) {
	text := u.base.Tcell()
	fill(scr, row, text)
	end := setStringN(scr, row.x+1, row.y, "/"+t.Query(), row.w-1, text)
	if t.Filtering() && end < row.x+row.w {
		scr.SetContent(end, row.y, ' ', nil, u.base.Patch(u.cursor).Tcell())
	}
}

// rowIcon is a folder, open or closed, or the file's language icon.
func rowIcon(r tree.Row) rune {
	switch {
	case r.Dir && r.Open:
		return folderOpenIcon
	case r.Dir:
		return folderIcon
	}
	if icon := lang.Detect(r.Name).Icon; icon != 0 {
		return icon
	}
	return fileIcon
}
