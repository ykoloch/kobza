package render

import (
	"fmt"
	"unicode/utf8"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/view"
)

// minPreviewWidth is the narrowest picker that still gets a preview pane,
// Helix's MIN_AREA_WIDTH_FOR_PREVIEW.
const minPreviewWidth = 72

// Info is a key hint box, like Helix's after space: a title and rows of
// a key and what it does.
type Info struct {
	Title string
	Rows  [][2]string // key, description
}

// rect is a screen area: its top-left cell and its size.
type rect struct{ x, y, w, h int }

// inner is the area inside r's border.
func (r rect) inner() rect { return rect{r.x + 1, r.y + 1, r.w - 2, r.h - 2} }

// fill paints every cell of r blank in style.
func fill(scr tcell.Screen, r rect, style tcell.Style) {
	for y := r.y; y < r.y+r.h; y++ {
		for x := r.x; x < r.x+r.w; x++ {
			scr.SetContent(x, y, ' ', nil, style)
		}
	}
}

// drawBox fills r and draws a thin border around it, with title set into
// the top edge if given.
func drawBox(scr tcell.Screen, r rect, style tcell.Style, title string) {
	if r.w < 2 || r.h < 2 {
		return
	}
	fill(scr, r, style)
	right, bottom := r.x+r.w-1, r.y+r.h-1
	for x := r.x + 1; x < right; x++ {
		scr.SetContent(x, r.y, '─', nil, style)
		scr.SetContent(x, bottom, '─', nil, style)
	}
	for y := r.y + 1; y < bottom; y++ {
		scr.SetContent(r.x, y, '│', nil, style)
		scr.SetContent(right, y, '│', nil, style)
	}
	scr.SetContent(r.x, r.y, '┌', nil, style)
	scr.SetContent(right, r.y, '┐', nil, style)
	scr.SetContent(r.x, bottom, '└', nil, style)
	scr.SetContent(right, bottom, '┘', nil, style)
	if title != "" {
		setStringN(scr, r.x+1, r.y, title, r.w-2, style)
	}
}

// setStringN is setString clipped to n cells.
func setStringN(scr tcell.Screen, x, y int, s string, n int, style tcell.Style) int {
	for _, r := range s {
		if n <= 0 {
			break
		}
		scr.SetContent(x, y, r, nil, style)
		x++
		n--
	}
	return x
}

// drawInfo puts the hint box at the text area's bottom right, right above
// the statusline at row bottom, like Helix's.
func drawInfo(scr tcell.Screen, u *ui, info *Info, bottom int) {
	keyW, descW := 0, 0
	for _, row := range info.Rows {
		keyW = max(keyW, utf8.RuneCountInString(row[0]))
		descW = max(descW, utf8.RuneCountInString(row[1]))
	}
	// border and a blank margin on each side, two blanks between columns
	w := max(keyW+2+descW, utf8.RuneCountInString(info.Title)) + 4
	h := len(info.Rows) + 2
	width, _ := scr.Size()
	box := rect{width - w, bottom - h, w, h}
	if box.x < 0 || box.y < 0 {
		return
	}
	drawBox(scr, box, u.popupInfo, info.Title)
	for i, row := range info.Rows {
		line := fmt.Sprintf("%-*s  %s", keyW, row[0], row[1])
		setString(scr, box.x+2, box.y+1+i, line, u.textInfo)
	}
}

// drawPicker lays p over the text area, 90% of it and centered, like
// Helix: the query and the matches on the left, the selected file's head
// on the right when wide enough.
func drawPicker(scr tcell.Screen, u *ui, p *picker.Picker, textHeight int) {
	width, _ := scr.Size()
	w, h := width*9/10, textHeight*9/10
	area := rect{(width - w) / 2, (textHeight - h) / 2, w, h}
	// border, prompt, separator, one match
	if area.w < 10 || area.h < 4 {
		return
	}

	list := area
	if p.HasPreview() && area.w > minPreviewWidth {
		list.w = area.w / 2
		preview := rect{area.x + list.w, area.y, area.w - list.w, area.h}
		drawPreview(scr, u, p.Preview(), preview)
	}
	drawMatches(scr, u, p, list)
}

// drawMatches draws the left box: the query with a cursor and the
// matched/total count, a separator, then a page of matches.
func drawMatches(scr tcell.Screen, u *ui, p *picker.Picker, box rect) {
	text := u.base.Tcell()
	drawBox(scr, box, text, "")
	in := box.inner()

	// the prompt row, one blank in from the border
	count := fmt.Sprintf("%d/%d", len(p.Matches()), p.Total())
	countW := len(count)
	end := setStringN(scr, in.x+1, in.y, p.Query(), in.w-countW-3, text)
	scr.SetContent(end, in.y, ' ', nil, u.base.Patch(u.cursor).Tcell())
	if in.w > countW+1 {
		setString(scr, in.x+in.w-countW-1, in.y, count, text)
	}

	for x := in.x; x < in.x+in.w; x++ {
		scr.SetContent(x, in.y+1, '─', nil, u.separator)
	}

	// a page at a time, like Helix: the cursor's page starts at a
	// multiple of the page height
	rows := in.h - 2
	top := in.y + 2
	if p.Header != "" {
		setStringN(scr, in.x+3, top, p.Header, in.w-3, u.inactive)
		rows--
		top++
	}
	if rows <= 0 {
		return
	}
	matches := p.Matches()
	var widths []int
	if p.Columns {
		// the widest cells of the first rows: more would cost a frame too much
		widths = picker.ColumnWidths(matches, 1000, in.w/2)
	}
	first := p.Cursor() - p.Cursor()%rows
	for i := first; i < min(first+rows, len(matches)); i++ {
		y := top + i - first
		style, hl := text, u.match
		if picker.IsDir(matches[i].Text) {
			style = u.directory
		}
		symbol := "   "
		if i == p.Cursor() {
			style, hl = u.focus, u.focusMatch
			symbol = " > "
		}
		x := setStringN(scr, in.x, y, symbol, in.w, style)
		m := matches[i]
		if p.Columns {
			m = picker.Item{Text: picker.Align(m.Text, widths)}
		}
		label, labelEnd := style, 0
		if p.Tint != nil {
			if n, scope := p.Tint(matches[i].Text); n > 0 {
				// only the color: the row's background and the cursor's stay
				label = style.Foreground(u.scope(scope).Fg)
				labelEnd = n
			}
		}
		drawMatch(scr, x, y, in.x+in.w-x, m, style, hl, label, labelEnd)
	}
}

// drawMatch writes a match's text in n cells from x, its matched runes
// in hl so the eye sees why it matched. The first labelEnd bytes are in
// label instead of style.
func drawMatch(scr tcell.Screen, x, y, n int, m picker.Item, style, hl, label tcell.Style, labelEnd int) {
	next := 0 // index into m.Pos, which is sorted
	i := 0
	for off, r := range m.Text {
		if n <= 0 {
			return
		}
		st := style
		if off < labelEnd {
			st = label
		}
		if next < len(m.Pos) && m.Pos[next] == i {
			st = hl
			next++
		}
		scr.SetContent(x, y, r, nil, st)
		x++
		n--
		i++
	}
}

// drawPreview draws the right box: the file's first lines, tabs laid out
// like the text area's, clipped at the border; or the note in their place.
func drawPreview(scr tcell.Screen, u *ui, pv picker.Preview, box rect) {
	text := u.base.Tcell()
	drawBox(scr, box, text, "")
	in := box.inner()
	if pv.Note != "" {
		setStringN(scr, in.x+1, in.y, pv.Note, in.w-1, u.inactive)
		return
	}
	// a place is shown with its line in the middle
	first := 0
	if pv.Marked {
		first = max(pv.Mark-in.h/2, 0)
	}
	for n := first; n < len(pv.Lines); n++ {
		line, i, y := pv.Lines[n], n, in.y+n-first
		if y >= in.y+in.h {
			break
		}
		style, base := text, u.base
		if pv.Marked && n == pv.Mark {
			base = u.cursorline
			style = base.Tcell()
			for x := in.x; x < in.x+in.w; x++ {
				scr.SetContent(x, y, ' ', nil, style)
			}
		}
		if pv.Dir && picker.IsDir(line) {
			style = u.directory
		}
		x := 0
		for off, r := range line {
			end := view.RuneEnd(r, x)
			if end > in.w-1 {
				break
			}
			if r != '\t' {
				st := style
				if i < len(pv.Starts) {
					st = base.Patch(u.scope(pv.Spans.Scope(pv.Starts[i] + off))).Tcell()
				}
				scr.SetContent(in.x+1+x, y, r, nil, st)
			}
			x = end
		}
	}
}
