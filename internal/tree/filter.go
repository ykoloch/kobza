package tree

import (
	"path/filepath"
	"unicode/utf8"

	"github.com/ykoloch/kobza/internal/picker"
)

// filter is the fuzzy search over every file under the root, not only the
// opened folders: it narrows the tree to the files whose path matches the
// query, with the folders leading to them.
type filter struct {
	on     bool // a query is typed, or being typed
	typing bool // keys go to the query
	query  string
	files  []string       // every file, relative to the root
	hits   map[string]hit // matched files by relative path
}

type hit struct {
	score int
	pos   []int // matched rune indices in the relative path
}

// FilterActive reports whether the tree is narrowed by a query, or one is
// being typed.
func (t *Tree) FilterActive() bool { return t.filter.on }

// Filtering reports whether keys go to the query.
func (t *Tree) Filtering() bool { return t.filter.typing }

// Query is the filter's text.
func (t *Tree) Query() string { return t.filter.query }

// StartFilter begins a new query: it reads the files under the root and
// shows them all, until something is typed.
func (t *Tree) StartFilter() {
	t.filter = filter{
		on:     true,
		typing: true,
		files:  picker.Files(t.Root, picker.MaxFiles),
	}
	t.narrow(t.filter.files)
}

// EditFilter goes back to typing into the query that is already there.
func (t *Tree) EditFilter() {
	if t.filter.on {
		t.filter.typing = true
	}
}

// FilterType adds r to the query. A longer query matches a subset of what
// the shorter one did, so only the current hits are searched again.
func (t *Tree) FilterType(r rune) {
	if !t.filter.typing {
		return
	}
	t.filter.query += string(r)
	prev := make([]string, 0, len(t.filter.hits))
	for _, f := range t.filter.files {
		if _, ok := t.filter.hits[f]; ok {
			prev = append(prev, f)
		}
	}
	t.narrow(prev)
}

// FilterBackspace cuts the query's last rune; on an empty query it closes
// the filter, like Helix's prompt.
func (t *Tree) FilterBackspace() {
	if !t.filter.typing {
		return
	}
	if t.filter.query == "" {
		t.ClearFilter()
		return
	}
	_, size := utf8.DecodeLastRuneInString(t.filter.query)
	t.filter.query = t.filter.query[:len(t.filter.query)-size]
	t.narrow(t.filter.files)
}

// AcceptFilter stops typing and keeps the narrowed tree to move around in.
func (t *Tree) AcceptFilter() {
	t.filter.typing = false
}

// ClearFilter drops the query and brings the whole tree back, the cursor
// staying on the row it was on.
func (t *Tree) ClearFilter() {
	t.filter = filter{}
	t.Refresh()
}

// narrow matches the query against candidates, rebuilds the rows and puts
// the cursor on the best hit.
func (t *Tree) narrow(candidates []string) {
	t.filter.hits = map[string]hit{}
	bestScore, best := -1, ""
	for _, f := range candidates {
		score, pos, ok := picker.Match(t.filter.query, f)
		if !ok {
			continue
		}
		t.filter.hits[f] = hit{score: score, pos: pos}
		if score > bestScore {
			bestScore, best = score, f
		}
	}
	t.rows = nil
	t.walkFiltered(t.Root, 0)
	t.cursor = 0
	if best != "" {
		t.find(filepath.Join(t.Root, best))
	}
}

// walkFiltered is walk for a filter: only matched files and the folders
// that lead to them, all of them open.
func (t *Tree) walkFiltered(dir string, depth int) {
	for _, e := range list(dir) {
		path := filepath.Join(dir, e.name)
		rel, err := filepath.Rel(t.Root, path)
		if err != nil {
			continue
		}
		if e.dir {
			start := len(t.rows)
			t.rows = append(t.rows, Row{Path: path, Name: e.name, Depth: depth, Dir: true, Open: true})
			t.walkFiltered(path, depth+1)
			// nothing below matched: the folder has no business here
			if len(t.rows) == start+1 {
				t.rows = t.rows[:start]
			}
			continue
		}
		if h, ok := t.filter.hits[rel]; ok {
			t.rows = append(t.rows, Row{Path: path, Name: e.name, Depth: depth, Match: inName(rel, h.pos)})
		}
	}
}

// inName moves the matched rune indices of a relative path onto its last
// element, the file's name, dropping those in the folders before it.
func inName(rel string, pos []int) []int {
	nameStart := utf8.RuneCountInString(rel) - utf8.RuneCountInString(filepath.Base(rel))
	var out []int
	for _, p := range pos {
		if p >= nameStart {
			out = append(out, p-nameStart)
		}
	}
	return out
}
