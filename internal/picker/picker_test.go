package picker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func texts(p *Picker) []string {
	var out []string
	for _, m := range p.Matches() {
		out = append(out, m.Text)
	}
	return out
}

// An empty query keeps the walk's order; typing ranks: best score first,
// a tie goes to the shorter path, then by name.
func TestPickerRank(t *testing.T) {
	items := []string{"internal/text/buffer.go", "zz/b_u_f.go", "buf.go", "abuf.go"}
	p := New(".", items)
	require.Equal(t, items, texts(p), "no query, no ranking")
	require.Equal(t, 4, p.Total())

	for _, r := range "buf" {
		p.Type(r)
	}
	require.Equal(t, "buf", p.Query())
	// buf.go and buffer.go tie, each opening a path segment: the shorter
	// wins. b_u_f is scattered but every rune starts a word, so it still
	// beats abuf.go, whose b is mid-word (fzf ranks them the same way)
	require.Equal(t, []string{"buf.go", "internal/text/buffer.go", "zz/b_u_f.go", "abuf.go"}, texts(p))
}

// Typing narrows, Backspace widens back: the full list returns, not just
// what the longer query kept. Total never changes.
func TestPickerTypeBackspace(t *testing.T) {
	p := New(".", []string{"main.go", "app.go", "ёж.go"})
	p.Type('ё')
	require.Equal(t, []string{"ёж.go"}, texts(p))
	p.Backspace()
	require.Equal(t, "", p.Query(), "ё cut whole, not one byte of it")
	require.Len(t, p.Matches(), 3)

	p.Type('x')
	require.Empty(t, p.Matches())
	_, ok := p.Selected()
	require.False(t, ok, "nothing to select")
	p.Move(1) // no panic on an empty list
	p.Backspace()
	p.Backspace() // on an empty query: nothing
	require.Len(t, p.Matches(), 3)
	require.Equal(t, 3, p.Total())
}

// Move wraps both ways, like Helix; a new query puts the cursor back on top.
func TestPickerMove(t *testing.T) {
	p := New(".", []string{"a", "b", "c"})
	sel := func() string { s, _ := p.Selected(); return s }
	require.Equal(t, "a", sel())
	p.Move(1)
	require.Equal(t, "b", sel())
	p.Move(-2)
	require.Equal(t, "c", sel(), "up from the top wraps to the bottom")
	p.Move(1)
	require.Equal(t, "a", sel(), "down from the bottom wraps to the top")

	p.Move(2)
	p.Type('a')
	require.Zero(t, p.Cursor())
}

// Files lists files only, relative to root, skipping hidden ones and
// whole hidden folders (.git); the limit stops the walk.
func TestFiles(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"main.go", "internal/text/buffer.go", ".env", ".git/HEAD", "a/.hidden/x"} {
		path := filepath.Join(root, f)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte("x"), 0o644))
	}

	got := Files(root, MaxFiles)
	require.ElementsMatch(t, []string{"main.go", filepath.Join("internal", "text", "buffer.go")}, got)
	require.Len(t, Files(root, 1), 1, "limit")
}

// The preview reads the selected file once per selection: text splits
// into lines (CR of CRLF dropped), the rest becomes a note.
func TestPreview(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o644))
	}
	write("a.txt", "one\r\ntwo\n")
	write("bin", "ELF\x00\x01")
	write("empty", "")

	p := New(root, []string{"a.txt", "bin", "empty", "gone"})
	// "one\r\n" is 5 bytes: the starts are offsets in the text as it is
	require.Equal(t, Preview{Lines: []string{"one", "two", ""}, Starts: []int{0, 5, 9}}, p.Preview())

	// cached: a change on disk shows only after the selection moves
	write("a.txt", "changed")
	require.Equal(t, "one", p.Preview().Lines[0])

	p.Move(1)
	require.Equal(t, Preview{Note: "<binary file>"}, p.Preview())
	p.Move(1)
	require.Equal(t, Preview{Note: "<empty file>"}, p.Preview())
	p.Move(1)
	require.Equal(t, Preview{Note: "<cannot read file>"}, p.Preview())
	p.Move(1)
	require.Equal(t, Preview{Lines: []string{"changed"}, Starts: []int{0}}, p.Preview(), "re-read after moving away")

	p.Type('q')
	require.Equal(t, Preview{}, p.Preview(), "no match, no preview")
}

// A list picker is plain lines: they match and rank like file paths, and
// there is no file to preview.
func TestNewList(t *testing.T) {
	p := NewList([]string{"yank  y  Yank", "paste_after  p  Paste"})

	require.False(t, p.HasPreview())
	require.Equal(t, 2, p.Total())

	p.Type('p')
	p.Type('a')
	p.Type('s')
	sel, ok := p.Selected()
	require.True(t, ok)
	require.Equal(t, "paste_after  p  Paste", sel)

	require.True(t, New("", nil).HasPreview(), "a file picker has one")
}

// A Go file's preview carries syntax scopes and where each line starts in
// the text they were made for; a file with no grammar carries none.
func TestPreviewHighlights(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.go"), []byte("package p\n\nfunc f() {}\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "b.zzz"), []byte("package p\n"), 0o644))

	p := New(root, []string{"a.go", "b.zzz"})
	pv := p.Preview()
	require.Equal(t, []int{0, 10, 11, 23}, pv.Starts)
	require.NotEmpty(t, pv.Spans.Scope(0), "package")
	require.NotEmpty(t, pv.Spans.Scope(pv.Starts[2]), "func")

	p.Move(1)
	require.Equal(t, 0, p.Preview().Spans.Len())
}

// A place's preview carries the marked line, and a list with a preview
// function asks it for the selected item only.
func TestTextPreviewAndListPreview(t *testing.T) {
	pv := TextPreview("a.go", []byte("package p\n\nfunc f() {}\n"), 2)
	require.True(t, pv.Marked)
	require.Equal(t, 2, pv.Mark)
	require.Equal(t, "func f() {}", pv.Lines[2])
	require.NotEmpty(t, pv.Spans.Scope(pv.Starts[2]), "highlighted")
	require.Equal(t, "<empty file>", TextPreview("a.go", nil, 0).Note)

	var asked []string
	p := NewListPreview([]string{"x", "y"}, func(item string) Preview {
		asked = append(asked, item)
		return Preview{Lines: []string{item}}
	})
	require.True(t, p.HasPreview())
	require.Equal(t, []string{"x"}, p.Preview().Lines)
	p.Preview()
	require.Equal(t, []string{"x"}, asked, "cached")
	p.Move(1)
	require.Equal(t, []string{"y"}, p.Preview().Lines)
	require.False(t, NewList([]string{"z"}).HasPreview())
}

// A dynamic picker doesn't filter: typing changes the query only, and the
// items shown are the ones set from outside.
func TestDynamic(t *testing.T) {
	p := NewDynamic(nil)
	require.True(t, p.Dynamic())
	require.False(t, p.HasPreview())
	require.Empty(t, p.Matches())

	p.Type('f')
	p.Type('o')
	require.Equal(t, "fo", p.Query())
	p.SetItems([]string{"alpha", "beta"})
	require.Len(t, p.Matches(), 2, "shown as given, though neither contains 'fo'")
	p.Move(1)
	sel, _ := p.Selected()
	require.Equal(t, "beta", sel)

	p.Backspace()
	require.Equal(t, "f", p.Query())
	require.Len(t, p.Matches(), 2)
	p.SetItems(nil)
	_, ok := p.Selected()
	require.False(t, ok)
}

// Table pads every column to its widest cell, two spaces apart, and
// leaves the last column unpadded; widths count runes.
func TestTable(t *testing.T) {
	head, items := Table([]string{"kind", "name"}, [][]string{{"function", "main"}, {"struct", "Ünï"}})
	require.Equal(t, "kind      name", head)
	require.Equal(t, []string{"function  main", "struct    Ünï"}, items)

	head, items = Table([]string{"a", "b", "c"}, nil)
	require.Equal(t, "a  b  c", head)
	require.Empty(t, items)
}

func TestFirstColumn(t *testing.T) {
	_, items := Table([]string{"kind", "name"}, [][]string{{"enum member", "A"}, {"func", "B"}, {"?", "C"}})
	tint := FirstColumn(map[string]string{"enum member": "constant", "func": "function"})

	// a label with a space in it is one column; the cut is two blanks
	n, scope := tint(items[0])
	require.Equal(t, len("enum member"), n)
	require.Equal(t, "constant", scope)

	n, scope = tint(items[1])
	require.Equal(t, 4, n)
	require.Equal(t, "function", scope)

	// a label nobody mapped has no scope: stays plain
	_, scope = tint(items[2])
	require.Empty(t, scope)

	// no second column, nothing to color
	n, _ = tint("lonely")
	require.Zero(t, n)
}

// Append adds results to the end of a dynamic list, shown as they are, and
// the cursor stays on its row while more come in.
func TestAppend(t *testing.T) {
	p := NewDynamic(nil)
	p.Append([]string{"a", "b"})
	require.Equal(t, []string{"a", "b"}, texts(p))
	p.Move(1)
	p.Append([]string{"c"})
	require.Equal(t, []string{"a", "b", "c"}, texts(p))
	require.Equal(t, 3, p.Total())
	sel, _ := p.Selected()
	require.Equal(t, "b", sel, "the cursor did not move")

	p.SetItems(nil)
	require.Empty(t, p.Matches(), "a new query starts from nothing")
}

// Cells are lined up by the widest first column, two blanks between them, so
// a list that fills while it is open reads as a table whatever came first.
func TestAlign(t *testing.T) {
	items := []Item{
		{Text: "a.go:1" + ColSep + "x"},
		{Text: "internal/long/path.go:120" + ColSep + "y"},
	}
	widths := ColumnWidths(items, 100, 80)
	require.Equal(t, []int{len("internal/long/path.go:120")}, widths)
	require.Equal(t, "a.go:1                     x", Align(items[0].Text, widths))
	require.Equal(t, "internal/long/path.go:120  y", Align(items[1].Text, widths))

	// a first column past the limit is cut, and the rest still lines up
	widths = ColumnWidths(items, 100, 10)
	require.Equal(t, []int{10}, widths)
	require.Equal(t, "a.go:1      x", Align(items[0].Text, widths))
	require.Equal(t, "internal/…  y", Align(items[1].Text, widths))

	// no separator: the text as it is
	require.Equal(t, "plain", Align("plain", nil))
}
