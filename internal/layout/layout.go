// Package layout is the window tree: how the text area is cut into windows.
// It knows nothing of buffers or the screen, only ids and rectangles.
package layout

// Rect is a block of screen cells.
type Rect struct{ X, Y, W, H int }

// Axis is the direction a split lays its windows out in.
type Axis int

const (
	// SideBySide puts windows in a row, with a one-column separator
	// between neighbours: Helix's vsplit.
	SideBySide Axis = iota
	// Stacked puts windows in a column, each with its own statusline
	// below it, so nothing needs to separate them: Helix's hsplit.
	Stacked
)

// Dir is a direction to look for a neighbour in.
type Dir int

const (
	Left Dir = iota
	Down
	Up
	Right
)

// node is a window (id != 0) or a split of its kids along axis.
type node struct {
	id   int
	axis Axis
	kids []*node
}

func (n *node) leaf() bool { return n.id != 0 }

// Tree is the windows of the screen. Ids are handed out in the order the
// windows are made, starting at 1, and are never reused.
type Tree struct {
	root *node
	last int
}

// New is a tree of one window, id 1.
func New() *Tree { return &Tree{root: &node{id: 1}, last: 1} }

// IDs are the windows in layout order: left to right, top to bottom.
func (t *Tree) IDs() []int {
	var ids []int
	var walk func(*node)
	walk = func(n *node) {
		if n.leaf() {
			ids = append(ids, n.id)
			return
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	walk(t.root)
	return ids
}

// Len is how many windows there are.
func (t *Tree) Len() int { return len(t.IDs()) }

// Has reports whether id is a window.
func (t *Tree) Has(id int) bool {
	_, _, ok := t.find(id)
	return ok
}

// find is the leaf id, and the split it sits in (nil for the root).
func (t *Tree) find(id int) (leaf, parent *node, ok bool) {
	var walk func(n, p *node) bool
	walk = func(n, p *node) bool {
		if n.leaf() {
			if n.id == id {
				leaf, parent = n, p
				return true
			}
			return false
		}
		for _, k := range n.kids {
			if walk(k, n) {
				return true
			}
		}
		return false
	}
	ok = walk(t.root, nil)
	return leaf, parent, ok
}

// Split cuts window id in two along axis and returns the new window's id;
// the new one comes after id, to its right or below it. 0 if there is no
// such window. Splitting along the axis its split already runs along adds
// a sibling, so a row of three stays a row, not a nest.
func (t *Tree) Split(id int, axis Axis) int {
	leaf, parent, ok := t.find(id)
	if !ok {
		return 0
	}
	t.last++
	fresh := &node{id: t.last}
	if parent != nil && parent.axis == axis {
		for i, k := range parent.kids {
			if k == leaf {
				parent.kids = append(parent.kids[:i+1], append([]*node{fresh}, parent.kids[i+1:]...)...)
				break
			}
		}
		return fresh.id
	}
	*leaf = node{axis: axis, kids: []*node{{id: id}, fresh}}
	return fresh.id
}

// Close removes window id and says which window should have the focus
// now: the one before it, or the one after if it was first. False, and
// nothing changes, if id is the only window or does not exist.
func (t *Tree) Close(id int) (focus int, ok bool) {
	ids := t.IDs()
	if len(ids) < 2 {
		return 0, false
	}
	leaf, parent, found := t.find(id)
	if !found || parent == nil {
		return 0, false
	}
	pos := 0
	for i, v := range ids {
		if v == id {
			pos = i
		}
	}
	if pos > 0 {
		focus = ids[pos-1]
	} else {
		focus = ids[pos+1]
	}
	for i, k := range parent.kids {
		if k == leaf {
			parent.kids = append(parent.kids[:i], parent.kids[i+1:]...)
			break
		}
	}
	// a split of one is just that one
	if len(parent.kids) == 1 {
		*parent = *parent.kids[0]
	}
	flatten(t.root)
	return focus, true
}

// flatten lifts the kids of a split into its parent when both run along
// the same axis: a row inside a row is one row.
func flatten(n *node) {
	if n.leaf() {
		return
	}
	var kids []*node
	for _, k := range n.kids {
		flatten(k)
		if !k.leaf() && k.axis == n.axis {
			kids = append(kids, k.kids...)
		} else {
			kids = append(kids, k)
		}
	}
	n.kids = kids
}

// Only drops every window but id.
func (t *Tree) Only(id int) {
	if t.Has(id) {
		t.root = &node{id: id}
	}
}

// Cycle is the window by steps after id in layout order, wrapping round;
// negative steps go back.
func (t *Tree) Cycle(id, by int) int {
	ids := t.IDs()
	for i, v := range ids {
		if v == id {
			n := len(ids)
			return ids[((i+by)%n+n)%n]
		}
	}
	return id
}

// share cuts total cells into n parts that differ by at most one, the
// bigger ones first.
func share(total, n int) []int {
	total = max(total, 0)
	parts := make([]int, n)
	for i := range parts {
		parts[i] = total / n
		if i < total%n {
			parts[i]++
		}
	}
	return parts
}

// Rects gives each window its place in area. Equal parts, nested splits
// counting as one part of theirs.
func (t *Tree) Rects(area Rect) map[int]Rect {
	out := map[int]Rect{}
	t.lay(t.root, area, out, nil)
	return out
}

// Separators are the one-column lines between side-by-side windows.
func (t *Tree) Separators(area Rect) []Rect {
	var seps []Rect
	t.lay(t.root, area, map[int]Rect{}, &seps)
	return seps
}

func (t *Tree) lay(n *node, area Rect, out map[int]Rect, seps *[]Rect) {
	if n.leaf() {
		out[n.id] = area
		return
	}
	count := len(n.kids)
	if n.axis == SideBySide {
		sizes := share(area.W-(count-1), count)
		x := area.X
		for i, k := range n.kids {
			t.lay(k, Rect{x, area.Y, sizes[i], area.H}, out, seps)
			x += sizes[i]
			if i < count-1 {
				if seps != nil {
					*seps = append(*seps, Rect{x, area.Y, 1, area.H})
				}
				x++
			}
		}
		return
	}
	sizes := share(area.H, count)
	y := area.Y
	for i, k := range n.kids {
		t.lay(k, Rect{area.X, y, area.W, sizes[i]}, out, seps)
		y += sizes[i]
	}
}

// Neighbor is the window next to id in direction d, as laid out in area.
// Of several, the one sharing the most of id's edge wins, the first in
// layout order on a tie. False if id is at the edge.
func (t *Tree) Neighbor(area Rect, id int, d Dir) (int, bool) {
	rects := t.Rects(area)
	cur, ok := rects[id]
	if !ok {
		return 0, false
	}
	best, bestGap, bestShare := 0, 0, 0
	for _, other := range t.IDs() {
		r := rects[other]
		if other == id {
			continue
		}
		var gap, shared int
		switch d {
		case Left:
			gap, shared = cur.X-(r.X+r.W), overlap(cur.Y, cur.H, r.Y, r.H)
		case Right:
			gap, shared = r.X-(cur.X+cur.W), overlap(cur.Y, cur.H, r.Y, r.H)
		case Up:
			gap, shared = cur.Y-(r.Y+r.H), overlap(cur.X, cur.W, r.X, r.W)
		case Down:
			gap, shared = r.Y-(cur.Y+cur.H), overlap(cur.X, cur.W, r.X, r.W)
		}
		if gap < 0 || shared <= 0 {
			continue
		}
		if best == 0 || gap < bestGap || gap == bestGap && shared > bestShare {
			best, bestGap, bestShare = other, gap, shared
		}
	}
	return best, best != 0
}

// overlap is how many cells the spans [a, a+an) and [b, b+bn) share.
func overlap(a, an, b, bn int) int {
	return max(min(a+an, b+bn)-max(a, b), 0)
}
