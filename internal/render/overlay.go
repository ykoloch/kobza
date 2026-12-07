package render

import (
	"github.com/gdamore/tcell/v2"
	"strings"

	"github.com/ykoloch/kobza/internal/markdown"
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

// hoverRows is how many lines of documentation the box shows at a time.
const hoverRows = 14

// drawHover shows the documentation in a bordered box under the cursor's
// line, or above it when there is no room below; top is the first line
// shown, and an arrow marks more below.
func drawHover(scr tcell.Screen, u *ui, lines []markdown.Line, top, cursorY, left, width, height int) {
	if left+8 >= width {
		return
	}
	top = min(max(top, 0), max(len(lines)-hoverRows, 0))
	shown := lines[top:min(top+hoverRows, len(lines))]
	w := 0
	for _, l := range shown {
		w = max(w, l.Width())
	}
	w = min(w, width-left-6)
	box := rect{left + 1, cursorY + 1, w + 4, len(shown) + 2}
	if box.y+box.h > height {
		box.y = max(cursorY-box.h, 0)
	}
	popup := u.base.Patch(u.th.Get("ui.popup"))
	fill(scr, box, popup.Tcell())
	drawBox(scr, box, popup.Tcell(), "")
	for i, l := range shown {
		x := box.x + 2
		for _, run := range l {
			st := popup.Patch(u.scope(run.Scope)).Tcell()
			for _, r := range run.Text {
				if x >= box.x+box.w-2 {
					break
				}
				scr.SetContent(x, box.y+1+i, r, nil, st)
				x = view.RuneEnd(r, x)
			}
		}
	}
	if top+hoverRows < len(lines) {
		scr.SetContent(box.x+box.w-2, box.y+box.h-1, '↓', nil, popup.Tcell())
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

// drawMenu paints the completion candidates under the cursor, the word's
// start at the box's left edge; above the cursor if there is no room below.
func drawMenu(scr tcell.Screen, u *ui, c *Complete, cursorX, cursorY, width, height int) {
	n := min(len(c.Items), maxComplete)
	if n == 0 {
		return
	}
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
	x0 := max(min(cursorX-c.Prefix-1, width-w), 0)
	y0 := cursorY + 1
	if y0+n > height {
		y0 = max(cursorY-n, 0)
	}
	menu := u.base.Patch(u.th.Get("ui.menu"))
	selected := menu.Patch(u.th.Get("ui.menu.selected"))
	dim := menu.Patch(u.th.Get("ui.text.inactive")).Tcell()
	for i := range n {
		it := c.Items[first+i]
		st, docSt := menu.Tcell(), dim
		if first+i == c.Index {
			st = selected.Tcell()
			docSt = st
		}
		for x := range w {
			scr.SetContent(x0+x, y0+i, ' ', nil, st)
		}
		x := 1
		for _, r := range it.Text {
			if x < w {
				scr.SetContent(x0+x, y0+i, r, nil, st)
			}
			x = view.RuneEnd(r, x)
		}
		x = 1 + nameW + 2
		for _, r := range it.Doc {
			if x < w-1 {
				scr.SetContent(x0+x, y0+i, r, nil, docSt)
			}
			x = view.RuneEnd(r, x)
		}
	}
}

// drawSignature paints a one-line box with the signature just above the
// cursor's row (below it on the first rows), the current parameter in the
// text's own bold.
func drawSignature(scr tcell.Screen, u *ui, sig *Signature, cursorY, left, width int) {
	if left+8 >= width {
		return
	}
	text := []rune(sig.Text)
	w := min(len(text), width-left-6)
	box := rect{left + 1, cursorY - 3, w + 4, 3}
	if box.y < 0 {
		box.y = cursorY + 1
	}
	popup := u.base.Patch(u.th.Get("ui.popup"))
	fill(scr, box, popup.Tcell())
	drawBox(scr, box, popup.Tcell(), "")
	// the signature's runes map to byte offsets of Text
	b := 0
	for i, r := range text {
		if i >= w {
			break
		}
		st := popup.Tcell()
		if b >= sig.Start && b < sig.End {
			st = popup.Patch(u.scope("markup.bold")).Tcell().Bold(true).Underline(true)
		}
		scr.SetContent(box.x+2+i, box.y+1, r, nil, st)
		b += len(string(r))
	}
}
