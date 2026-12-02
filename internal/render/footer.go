package render

import tcell "github.com/gdamore/tcell/v2"

// drawStatusline paints row y as the statusline's bar, edge to edge.
func drawStatusline(scr tcell.Screen, u *ui, y int) {
	width, _ := scr.Size()
	for x := range width {
		scr.SetContent(x, y, ' ', nil, u.statusline)
	}
}
