package render

import (
	"github.com/gdamore/tcell/v2"
	"strings"

	"github.com/ykoloch/kobza/internal/view"
)

// wrap breaks text into lines of at most width cells, at spaces where it
// can; a line break in the text stays.
func wrap(text string, width int) []string {
	var out []string
	for _, para := range strings.Split(text, "\n") {
		line, w := "", 0
		for _, word := range strings.Fields(para) {
			ww := width1(word)
			switch {
			case line == "":
			case w+1+ww <= width:
				line, w = line+" ", w+1
			default:
				out = append(out, line)
				line, w = "", 0
			}
			// a word longer than the line is cut
			for ww > width {
				cut, cw := 0, 0
				for i, r := range word {
					if cw+view.RuneEnd(r, 0) > width {
						break
					}
					cw += view.RuneEnd(r, 0)
					cut = i + len(string(r))
				}
				if cut == 0 {
					break
				}
				out = append(out, word[:cut])
				word = word[cut:]
				ww = width1(word)
			}
			line, w = line+word, w+ww
		}
		out = append(out, line)
	}
	return out
}

// drawDiagnostics writes the messages of the diagnostics over the cursor
// in the upper right corner of the text, each line against the right
// edge in its severity's color, like Helix.
func drawDiagnostics(scr tcell.Screen, u *ui, st Status, cursor, width, height int) {
	var lines []string
	var sevs []int
	maxW := min(60, width/2)
	for _, d := range st.Diags {
		if cursor < d.Start || cursor > d.End || d.Message == "" {
			continue
		}
		for _, l := range wrap(d.Message, maxW) {
			lines, sevs = append(lines, l), append(sevs, d.Severity)
		}
	}
	for i, l := range lines {
		y := 1 + i
		if y >= height {
			break
		}
		style := u.base.Patch(u.scope(severityScope(sevs[i]))).Tcell()
		x := width - width1(l)
		for _, r := range l {
			scr.SetContent(x, y, r, nil, style)
			x = view.RuneEnd(r, x)
		}
	}
}

func severityScope(sev int) string {
	return [...]string{"warning", "error", "warning", "info", "hint"}[min(max(sev, 0), 4)]
}

// drawHover shows the documentation text in a box under the cursor's
// line, or above it when there is no room below.
func drawHover(scr tcell.Screen, u *ui, lines []string, cursorY, left, width, height int) {
	inner := min(width-left-6, 80)
	if inner < 10 {
		return
	}
	var body []string
	for _, l := range lines {
		body = append(body, wrap(l, inner)...)
	}
	if len(body) > 14 {
		body = append(body[:13], "…")
	}
	w := 0
	for _, l := range body {
		w = max(w, width1(l))
	}
	box := rect{left + 1, cursorY + 1, w + 4, len(body) + 2}
	if box.y+box.h > height {
		box.y = max(cursorY-box.h, 0)
	}
	text := u.base.Tcell()
	drawBox(scr, box, text, "")
	for i, l := range body {
		setString(scr, box.x+2, box.y+1+i, l, text)
	}
}

// maxComplete is how many candidates the popup shows at a time.
const maxComplete = 10

// drawComplete paints the command line's candidates in a box that ends
// right above the statusline, the chosen one in the menu's selected
// style; a long list scrolls to keep the chosen one in view.
func drawComplete(scr tcell.Screen, u *ui, c *Complete, width, statusY int) {
	n := min(len(c.Items), maxComplete)
	first := 0
	if c.Index >= n {
		first = c.Index - n + 1
	}
	nameW, docW := 0, 0
	for _, it := range c.Items {
		nameW = max(nameW, width1(it.Text))
		docW = max(docW, width1(it.Doc))
	}
	w := min(nameW+docW+4, width)
	y0 := statusY - n
	if y0 < 0 {
		return
	}
	menu := u.base.Patch(u.th.Get("ui.menu"))
	selected := u.base.Patch(u.th.Get("ui.menu")).Patch(u.th.Get("ui.menu.selected"))
	for i := range n {
		it := c.Items[first+i]
		st := menu.Tcell()
		if first+i == c.Index {
			st = selected.Tcell()
		}
		for x := range w {
			scr.SetContent(x, y0+i, ' ', nil, st)
		}
		x := 1
		for _, r := range it.Text {
			if x < w {
				scr.SetContent(x, y0+i, r, nil, st)
			}
			x = view.RuneEnd(r, x)
		}
		x = 1 + nameW + 2
		doc := u.base.Patch(u.th.Get("ui.menu")).Patch(u.th.Get("ui.text.inactive")).Tcell()
		if first+i == c.Index {
			doc = st
		}
		for _, r := range it.Doc {
			if x < w-1 {
				scr.SetContent(x, y0+i, r, nil, doc)
			}
			x = view.RuneEnd(r, x)
		}
	}
}
