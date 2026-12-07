package text

// Range is a selection [Anchor, Head) in byte offsets
// Head is exclusive like the end of a Go slice expression.
type Range struct {
	Anchor int
	Head   int
	// GoalCol is the screen column j/k aim for, kept across vertical moves
	// so a short line in between doesn't lose it. Meaningful only when
	// HasGoal is set; any other motion clears both by leaving them zero.
	GoalCol int
	HasGoal bool
}

// Cursor returns the start of the rune the block cursor sits on: for a
// forward range the last selected rune (Head is exclusive), otherwise Head.
func (r Range) Cursor(buf *Buffer) int {
	if r.Head > r.Anchor {
		// the first rune going left from Head is the last one selected
		for off := range buf.RunesBack(r.Head) {
			return off
		}
	}
	return r.Head
}

// From returns the start of the range, inclusive, whatever its direction.
func (r Range) From() int {
	return min(r.Anchor, r.Head)
}

// To returns the end of the range, exclusive: [From, To) is the selection.
func (r Range) To() int {
	return max(r.Anchor, r.Head)
}

// MinWidth1 widens an empty range to the rune under the cursor block, like
// Helix's min_width_1; a non-empty range or one at EOF stays as it is.
func (r Range) MinWidth1(buf *Buffer) Range {
	if r.Anchor != r.Head {
		return r
	}
	// the decoded width, not utf8.RuneLen: a stray byte is 1 wide, not 3
	_, width := buf.RuneAt(r.Head)
	return Range{Anchor: r.Head, Head: r.Head + width}
}

// PutCursor moves the cursor to pos. Not extending, the selection
// collapses there. Extending, the anchor stays and the head follows, so
// that the rune under the cursor is selected too (Helix's put_cursor).
// Stepping over the anchor moves it one rune the other way: the rune it
// stood on stays selected.
func (r Range) PutCursor(buf *Buffer, pos int, extend bool) Range {
	if !extend {
		return Range{Anchor: pos, Head: pos}
	}
	anchor := r.Anchor
	switch {
	case r.Head >= r.Anchor && pos < r.Anchor:
		anchor = nextBoundary(buf, anchor)
	case r.Head < r.Anchor && pos >= r.Anchor:
		anchor = PrevBoundary(buf, anchor)
	}
	if anchor <= pos {
		return Range{Anchor: anchor, Head: nextBoundary(buf, pos)}
	}
	return Range{Anchor: anchor, Head: pos}
}

// nextBoundary is the offset after the rune at off; at EOF it stays.
func nextBoundary(buf *Buffer, off int) int {
	_, width := buf.RuneAt(off)
	return off + width
}

// PrevBoundary is the start of the rune before off; at 0 it stays.
func PrevBoundary(buf *Buffer, off int) int {
	for start := range buf.RunesBack(off) {
		return start
	}
	return off
}

// Overlaps reports whether the ranges share a rune, or start at the same
// offset (two cursors on one rune are one cursor). Touching ranges, one's
// To at the other's From, don't overlap.
func (r Range) Overlaps(o Range) bool {
	return r.From() == o.From() || (r.To() > o.From() && o.To() > r.From())
}

// Merge is the smallest range covering both; two backward ranges stay
// backward, any other mix comes out forward.
func (r Range) Merge(o Range) Range {
	if r.Anchor > r.Head && o.Anchor > o.Head {
		return Range{Anchor: max(r.Anchor, o.Anchor), Head: min(r.Head, o.Head)}
	}
	return Range{Anchor: min(r.From(), o.From()), Head: max(r.To(), o.To())}
}
