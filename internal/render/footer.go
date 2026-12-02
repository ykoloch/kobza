package render

import tcell "github.com/gdamore/tcell/v2"

// drawStatusline paints row y as the statusline's bar, edge to edge,
// with the mode chip at its left end.
func drawStatusline(scr tcell.Screen, u *ui, y int) {
	width, _ := scr.Size()
	for x := range width {
		scr.SetContent(x, y, ' ', nil, u.statusline)
	}

	for i, c := range " NORMAL " {
		scr.SetContent(i, y, c, nil, u.modeNormal)
	}
}
