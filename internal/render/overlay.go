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
