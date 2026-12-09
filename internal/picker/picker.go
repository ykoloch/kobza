package picker

import (
	"bytes"
	"cmp"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ykoloch/kobza/internal/highlight"
	"github.com/ykoloch/kobza/internal/lang"
)

// MaxFiles caps the walk: a picker opened in / must not eat the disk.
const MaxFiles = 100_000

// previewBytes is how much of a file the preview reads: a screenful and
// more, never a whole log.
const previewBytes = 64 << 10

// Item is a match: the candidate and the indices of its matched runes,
// for highlighting.
type Item struct {
	Text string
	Pos  []int
	// ranking keys
	score int
}

// Picker holds a fuzzy search over a fixed list of candidates: file
// paths relative to Root, or any lines (see NewList).
type Picker struct {
	Root    string
	list    bool // plain lines, not files: no preview
	all     []string
	query   string
	matches []Item
	cursor  int

	previewOf string // the path preview was read for
	preview   Preview
	// for a list of places: the preview of an item; nil for no preview
	previewFn func(item string) Preview
	// dynamic: the items come from outside for each query, not from
	// filtering a fixed list
	dynamic bool
	// column titles above the matches; "" for none
	Header string
	// Columns says the items are cells joined by ColSep, which the drawing
	// lines up: for a list that fills while it is open, whose widest cell
	// isn't known when the first rows are
	Columns bool
	// Tint says how much of an item, from its start, is a label and the
	// theme scope that colors it; nil, or n == 0, for none.
	Tint func(item string) (n int, scope string)
}

// New opens a picker over items with an empty query: everything matches,
// in the given order.
func New(root string, items []string) *Picker {
	p := &Picker{Root: root, all: items}
	p.filter(items)
	return p
}

// NewList opens a picker over plain lines, the command palette's: no file
// behind them, so no preview.
func NewList(items []string) *Picker {
	p := &Picker{all: items, list: true}
	p.filter(items)
	return p
}

// NewListPreview is NewList with a preview: fn makes the right box for
// the selected item (a place in a file, say).
func NewListPreview(items []string, fn func(item string) Preview) *Picker {
	p := NewList(items)
	p.previewFn = fn
	return p
}

// NewDynamic is a list whose items are set by SetItems as the query
// changes, for searches done elsewhere (a language server's symbols). It
// starts empty; fn is the preview, nil for none.
func NewDynamic(fn func(item string) Preview) *Picker {
	p := NewList(nil)
	p.dynamic, p.previewFn = true, fn
	return p
}

// Dynamic reports whether the query is searched elsewhere.
func (p *Picker) Dynamic() bool { return p.dynamic }

// SetItems replaces the items of a dynamic picker, shown as they are.
func (p *Picker) SetItems(items []string) {
	p.all = items
	p.matches = p.matches[:0]
	for _, it := range items {
		p.matches = append(p.matches, Item{Text: it})
	}
	p.cursor, p.previewOf = 0, ""
}

// Append adds items to the end of a dynamic picker's list, shown as they
// are; the cursor stays on its item. For results that arrive in parts.
func (p *Picker) Append(items []string) {
	if len(p.matches) == 0 {
		p.previewOf = "" // the first one is selected now
	}
	p.all = append(p.all, items...)
	for _, it := range items {
		p.matches = append(p.matches, Item{Text: it})
	}
}

// AddItems appends candidates to a list picker, keeping the query and the
// selected one: for a list that fills while it is open.
func (p *Picker) AddItems(items []string) {
	sel, had := p.Selected()
	p.all = append(p.all, items...)
	p.filter(p.all)
	if had {
		p.SetCursor(sel)
	}
	p.previewOf = ""
}

// HasPreview reports whether the picker shows a preview of its selection.
func (p *Picker) HasPreview() bool { return !p.list || p.previewFn != nil }

// Query is what has been typed.
func (p *Picker) Query() string { return p.query }

// Matches are the candidates the query matches, best first.
func (p *Picker) Matches() []Item { return p.matches }

// Total is how many candidates there are, matched or not.
func (p *Picker) Total() int { return len(p.all) }

// Cursor is the selected match's index in Matches.
func (p *Picker) Cursor() int { return p.cursor }

// SetCursor moves the cursor to the match with this text, if it is there.
func (p *Picker) SetCursor(item string) {
	for i, m := range p.matches {
		if m.Text == item {
			p.cursor = i
			return
		}
	}
}

// Selected is the selected candidate; false when nothing matches.
func (p *Picker) Selected() (string, bool) {
	if len(p.matches) == 0 {
		return "", false
	}
	return p.matches[p.cursor].Text, true
}

// Type adds r to the query. A longer query matches a subset of what the
// shorter one did, so only the current matches are searched again.
func (p *Picker) Type(r rune) {
	p.query += string(r)
	if p.dynamic {
		return
	}
	prev := make([]string, len(p.matches))
	for i, m := range p.matches {
		prev[i] = m.Text
	}
	p.filter(prev)
}

// Backspace cuts the query's last rune and searches all candidates again.
func (p *Picker) Backspace() {
	if p.query == "" {
		return
	}
	_, size := utf8.DecodeLastRuneInString(p.query)
	p.query = p.query[:len(p.query)-size]
	if p.dynamic {
		return
	}
	p.filter(p.all)
}

// Move steps the cursor by delta, wrapping around the ends like Helix.
func (p *Picker) Move(delta int) {
	n := len(p.matches)
	if n == 0 {
		return
	}
	p.cursor = ((p.cursor+delta)%n + n) % n
}

// filter matches the query against candidates and ranks them: a higher
// score, then a shorter text, then by name. The cursor goes to the top.
func (p *Picker) filter(candidates []string) {
	p.matches = p.matches[:0]
	for _, c := range candidates {
		if score, pos, ok := Match(p.query, c); ok {
			p.matches = append(p.matches, Item{Text: c, Pos: pos, score: score})
		}
	}
	// no query, no ranking: keep the walk's order
	if p.query != "" {
		slices.SortStableFunc(p.matches, func(a, b Item) int {
			return cmp.Or(
				cmp.Compare(b.score, a.score),
				cmp.Compare(len(a.Text), len(b.Text)),
				strings.Compare(a.Text, b.Text),
			)
		})
	}
	p.cursor = 0
}

// Preview is the head of the selected file for the preview pane: its
// lines, or a note in their place (binary, unreadable, empty). For a
// folder the lines are its Dir entries.
type Preview struct {
	Lines []string
	Note  string
	Dir   bool
	// the syntax scopes of the text the lines were cut from, and the
	// offset in it where each line starts; the zero Spans for none
	Spans  highlight.Spans
	Starts []int
	// the line to show in the middle and mark, in a preview of a place
	Mark   int
	Marked bool
}

// Preview reads the selected file's head, once per selection.
func (p *Picker) Preview() Preview {
	path, ok := p.Selected()
	if !ok {
		return Preview{}
	}
	if path != p.previewOf {
		p.previewOf = path
		if p.previewFn != nil {
			p.preview = p.previewFn(path)
		} else {
			p.preview = readPreview(filepath.Join(p.Root, path))
		}
	}
	return p.preview
}

func readPreview(path string) Preview {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		entries, err := Dir(path)
		switch {
		case err != nil:
			return Preview{Note: "<cannot read folder>"}
		// "../" alone: nothing inside
		case len(entries) == 0 || len(entries) == 1 && entries[0] == "../":
			return Preview{Note: "<empty folder>"}
		}
		return Preview{Lines: slices.DeleteFunc(entries, func(e string) bool { return e == "../" }), Dir: true}
	}

	f, err := os.Open(path)
	if err != nil {
		return Preview{Note: "<cannot read file>"}
	}
	defer func() { _ = f.Close() }() // read-only: nothing to lose

	buf := make([]byte, previewBytes)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return Preview{Note: "<cannot read file>"}
	}
	data := buf[:n]
	switch {
	case n == 0:
		return Preview{Note: "<empty file>"}
	// a NUL byte doesn't occur in text: Git's own binary test
	case bytes.IndexByte(data, 0) >= 0:
		return Preview{Note: "<binary file>"}
	}
	return previewText(path, data)
}

// TextPreview is the preview of a place: the text, with line (from 0)
// shown in the middle and marked.
func TextPreview(path string, data []byte, line int) Preview {
	data = data[:min(len(data), 1<<20)]
	if len(data) == 0 {
		return Preview{Note: "<empty file>"}
	}
	pv := previewText(path, data)
	pv.Mark, pv.Marked = line, true
	return pv
}

// previewText cuts text into lines and highlights it by the path's language.
func previewText(path string, data []byte) Preview {
	lines := strings.Split(string(data), "\n")
	starts := make([]int, len(lines))
	for i, l := range lines {
		if i > 0 {
			// the previous line's length as it was, \r and all
			starts[i] = starts[i-1] + len(lines[i-1]) + 1
		}
		lines[i] = l
		if i > 0 {
			lines[i-1] = strings.TrimSuffix(lines[i-1], "\r")
		}
	}
	lines[len(lines)-1] = strings.TrimSuffix(lines[len(lines)-1], "\r") // CRLF files
	pv := Preview{Lines: lines, Starts: starts}
	if h, ok := highlight.Cached(lang.Detect(path).Name); ok {
		pv.Spans = h.Highlight(data)
	}
	return pv
}

// Files walks root and returns its files' paths relative to it, at most
// limit of them. Hidden files and folders (.git too) are skipped, like
// Helix's default; unreadable folders are skipped silently.
func Files(root string, limit int) []string {
	var out []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if path != root && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		out = append(out, rel)
		if len(out) >= limit {
			return filepath.SkipAll
		}
		return nil
	})
	return out
}

// Table lays rows out in aligned columns, two spaces between; the result
// is the header line and one line per row, to give to a picker as items.
func Table(header []string, rows [][]string) (head string, items []string) {
	widths := make([]int, len(header))
	for i, h := range header {
		widths[i] = utf8.RuneCountInString(h)
	}
	for _, r := range rows {
		for i, c := range r {
			widths[i] = max(widths[i], utf8.RuneCountInString(c))
		}
	}
	line := func(cells []string) string {
		var b strings.Builder
		for i, c := range cells {
			b.WriteString(c)
			// no trailing blanks after the last column
			if i < len(cells)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(c)+2))
			}
		}
		return b.String()
	}
	for _, r := range rows {
		items = append(items, line(r))
	}
	return line(header), items
}

// FirstColumn is a Tint for a Table: the first column, colored by the
// scope its text maps to; a text not in scopes stays plain.
func FirstColumn(scopes map[string]string) func(string) (int, string) {
	return func(item string) (int, string) {
		col, _, ok := strings.Cut(item, "  ")
		if !ok {
			return 0, ""
		}
		return len(col), scopes[col]
	}
}

// ColSep joins the cells of an item of a picker with Columns set.
const ColSep = "\x1f"

// ColumnWidths are the widths of the columns of the first n items, in
// runes. The first column is no wider than limit: a long path must leave
// room for what comes after it. The last column has no width, it is what
// is left of the row.
func ColumnWidths(items []Item, n, limit int) []int {
	var widths []int
	for _, it := range items[:min(len(items), n)] {
		cells := strings.Split(it.Text, ColSep)
		for i, c := range cells[:len(cells)-1] {
			for len(widths) <= i {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], utf8.RuneCountInString(c))
		}
	}
	if len(widths) > 0 {
		widths[0] = min(widths[0], max(limit, 1))
	}
	return widths
}

// Align lays an item's cells out in columns of the given widths, two
// blanks between them; a cell wider than its column is cut with "…".
func Align(item string, widths []int) string {
	cells := strings.Split(item, ColSep)
	var b strings.Builder
	for i, c := range cells {
		if i == len(cells)-1 || i >= len(widths) {
			b.WriteString(strings.Join(cells[i:], "  "))
			break
		}
		n := utf8.RuneCountInString(c)
		if n > widths[i] {
			r := []rune(c)
			c, n = string(r[:max(widths[i]-1, 0)])+"…", widths[i]
		}
		b.WriteString(c)
		b.WriteString(strings.Repeat(" ", widths[i]-n+2))
	}
	return b.String()
}
