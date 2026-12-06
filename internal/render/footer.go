package render

import (
	"fmt"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/mode"
)

// branchIcon is the Nerd Font git-branch glyph: it needs a Nerd Font in
// the terminal, as the Zig port did.
const branchIcon = '\ue0a0'

// Status is what the statusline shows besides the mode.
type Status struct {
	Path   string // as typed; "" for a scratch buffer
	Branch string // "" outside a git repository
}

// drawStatusline paints row y as the statusline's bar, edge to edge: the
// mode chip at its left end, the git branch chip if any, then the file's
// path or "[scratch]".
func drawStatusline(scr tcell.Screen, u *ui, y int, st Status, m mode.Mode) {
	width, _ := scr.Size()
	for x := range width {
		scr.SetContent(x, y, ' ', nil, u.statusline)
	}

	start := setString(scr, 0, y, fmt.Sprintf(" %s ", m), u.modeNormal)
	if st.Branch != "" {
		start = setString(scr, start, y, fmt.Sprintf(" %c %s ", branchIcon, st.Branch), u.branch)
	}
	path := st.Path
	if path == "" {
		path = "[scratch]"
	}
	setString(scr, start, y, fmt.Sprintf(" %s ", path), u.statusline)
}

// setString writes s on row y from column x, one cell per rune, and
// returns the column right after it, where the next piece can start.
func setString(scr tcell.Screen, x, y int, s string, style tcell.Style) int {
	for _, r := range s {
		scr.SetContent(x, y, r, nil, style)
		x++
	}
	return x
}
