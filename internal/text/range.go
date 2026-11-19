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
