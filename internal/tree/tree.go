// Package tree is the file tree's state: which folders are open, the rows
// they show and the cursor among them. It reads the disk, never draws.
package tree

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ykoloch/kobza/internal/view"
)

// Row is one visible line of the tree: a file or a folder.
type Row struct {
	Path  string // absolute
	Name  string
	Depth int // 0 for the root's own entries
	Dir   bool
	Open  bool // a folder showing its entries below it
	// Match is the indices of Name's runes the filter's query matched, for
	// highlighting; nil without a filter, and for folders
	Match []int
}

type Tree struct {
	Root   string // absolute; not a row itself
	Top    int    // the first visible row
	cursor int
	open   map[string]bool // folders by path
	rows   []Row

	filter filter
}

// New is a tree over root with every folder closed.
func New(root string) *Tree {
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	t := &Tree{Root: root, open: map[string]bool{}}
	t.Refresh()
	return t
}

func (t *Tree) Rows() []Row { return t.rows }
func (t *Tree) Cursor() int { return t.cursor }

// Selected is the row under the cursor; false in an empty tree.
func (t *Tree) Selected() (Row, bool) {
	if t.cursor >= len(t.rows) {
		return Row{}, false
	}
	return t.rows[t.cursor], true
}

// Move steps the cursor n rows, down if positive, stopping at the ends.
func (t *Tree) Move(n int) {
	t.cursor = max(0, min(t.cursor+n, len(t.rows)-1))
}

// Expand opens the folder under the cursor; on a file it does nothing.
func (t *Tree) Expand() {
	// a filtered tree shows its folders open already
	if t.filter.on {
		return
	}
	if r, ok := t.Selected(); ok && r.Dir && !r.Open {
		t.open[r.Path] = true
		t.Refresh()
	}
}

// Toggle opens the folder under the cursor, or closes an open one.
func (t *Tree) Toggle() {
	r, ok := t.Selected()
	if !ok || !r.Dir || t.filter.on {
		return
	}
	if r.Open {
		delete(t.open, r.Path)
		t.Refresh()
		return
	}
	t.Expand()
}

// Collapse closes the open folder under the cursor; anywhere else the
// cursor goes up to the parent folder's row, if it has one.
func (t *Tree) Collapse() {
	r, ok := t.Selected()
	if !ok {
		return
	}
	if r.Open {
		t.Toggle()
		return
	}
	t.find(filepath.Dir(r.Path))
}

// CollapseAll closes every open folder; the cursor goes to the top-level
// row that held the one it was on.
func (t *Tree) CollapseAll() {
	if t.filter.on {
		return
	}
	cur, had := t.Selected()
	t.open = map[string]bool{}
	t.Refresh()
	if !had {
		return
	}
	// the ancestor of the old row that is a child of the root
	top := cur.Path
	for filepath.Dir(top) != t.Root && filepath.Dir(top) != top {
		top = filepath.Dir(top)
	}
	t.find(top)
}

// Reveal opens every folder between the root and path and puts the cursor
// on path; false if path isn't a row under the root.
func (t *Tree) Reveal(path string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(t.Root, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	for d := filepath.Dir(abs); d != t.Root; d = filepath.Dir(d) {
		t.open[d] = true
	}
	t.Refresh()
	return t.find(abs)
}

// Scroll keeps the cursor in view on a panel of height rows.
func (t *Tree) Scroll(height int) {
	// the filter's query takes the panel's last row
	if t.FilterActive() {
		height--
	}
	t.Top = view.Scroll(t.Top, max(height, 1), t.cursor)
}

// Refresh rereads the open folders from disk; the cursor stays on its
// path if it's still there.
func (t *Tree) Refresh() {
	cur, had := t.Selected()
	t.rows = nil
	if t.filter.on {
		t.walkFiltered(t.Root, 0)
	} else {
		t.walk(t.Root, 0)
	}
	t.cursor = max(0, min(t.cursor, len(t.rows)-1))
	if had {
		t.find(cur.Path)
	}
}

// walk appends dir's entries as rows, each open folder's entries right
// after it, one level deeper.
func (t *Tree) walk(dir string, depth int) {
	for _, e := range list(dir) {
		path := filepath.Join(dir, e.name)
		open := e.dir && t.open[path]
		t.rows = append(t.rows, Row{Path: path, Name: e.name, Depth: depth, Dir: e.dir, Open: open})
		if open {
			t.walk(path, depth+1)
		}
	}
}

// find puts the cursor on the row with path; false if there is none.
func (t *Tree) find(path string) bool {
	i := slices.IndexFunc(t.rows, func(r Row) bool { return r.Path == path })
	if i < 0 {
		return false
	}
	t.cursor = i
	return true
}

type entry struct {
	name string
	dir  bool
}

// list is one level of dir: folders first, then files, each by name;
// hidden entries are skipped. An unreadable folder is empty.
func list(dir string) []entry {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var dirs, files []entry
	for _, e := range des {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if isDir(dir, e) {
			dirs = append(dirs, entry{e.Name(), true})
		} else {
			files = append(files, entry{e.Name(), false})
		}
	}
	return append(dirs, files...)
}

// isDir follows a symlink to tell whether e is a folder.
func isDir(dir string, e os.DirEntry) bool {
	if e.Type()&os.ModeSymlink == 0 {
		return e.IsDir()
	}
	info, err := os.Stat(filepath.Join(dir, e.Name()))
	return err == nil && info.IsDir()
}
