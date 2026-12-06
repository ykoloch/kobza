package render

import (
	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/tree"
)

// Nerd Font glyphs for rows with no language icon.
const (
	folderIcon     = ''
	folderOpenIcon = ''
	fileIcon       = ''
)

// treeWidth is the panel's width on a screen this wide: 30 columns, but
// never more than a third of it.
func treeWidth(width int) int {
	return min(30, width/3)
}

// drawTree paints t into area, and a vertical line right of it: a row is
// indented by its depth, then its icon and name.
func drawTree(scr tcell.Screen, u *ui, t *tree.Tree, focused bool, area rect) {
	for y := area.y; y < area.y+area.h; y++ {
		scr.SetContent(area.x+area.w, y, '│', nil, u.window)
	}
	rows := t.Rows()
	for y := range area.h {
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
		setStringN(scr, x, area.y+y, r.Name, area.x+area.w-x, style.Tcell())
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
