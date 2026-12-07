package render

import (
	"github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/view"
)

// Tab is one open buffer in the bufferline.
type Tab struct {
	Name     string
	Modified bool
	Active   bool
}

// shifted is a screen one row shorter, the first row hidden: Draw takes
// it for the whole screen, and the bufferline gets the row it left.
type shifted struct{ tcell.Screen }

func (s *shifted) SetContent(x, y int, r rune, c []rune, st tcell.Style) {
	s.Screen.SetContent(x, y+1, r, c, st)
}

func (s *shifted) Size() (int, int) {
	w, h := s.Screen.Size()
	return w, max(h-1, 0)
}

// drawBufferline paints row 0: the buffers side by side, the active one
// in its own colors; the ones before it are dropped when it wouldn't fit.
func drawBufferline(scr tcell.Screen, u *ui, tabs []Tab) {
	width, _ := scr.Size()
	bg := u.th.Get("ui.bufferline.background")
	inactive := u.base.Patch(bg).Patch(u.th.Get("ui.bufferline")).Tcell()
	active := u.base.Patch(bg).Patch(u.th.Get("ui.bufferline.active")).Tcell()
	for x := range width {
		scr.SetContent(x, 0, ' ', nil, u.base.Patch(bg).Tcell())
	}
	label := func(t Tab) string {
		s := " " + t.Name
		if t.Modified {
			s += " [+]"
		}
		return s + " "
	}
	// drop leading tabs until the active one fits
	first, total := 0, 0
	for i, t := range tabs {
		total += width1(label(t))
		if t.Active {
			for total > width && first < i {
				total -= width1(label(tabs[first]))
				first++
			}
		}
	}
	x := 0
	for _, t := range tabs[first:] {
		st := inactive
		if t.Active {
			st = active
		}
		for _, r := range label(t) {
			if x >= width {
				return
			}
			scr.SetContent(x, 0, r, nil, st)
			x = view.RuneEnd(r, x)
		}
	}
}

func width1(s string) int {
	x := 0
	for _, r := range s {
		x = view.RuneEnd(r, x)
	}
	return x
}
