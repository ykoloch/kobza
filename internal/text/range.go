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

// Cursor returns the offset of the byte the block cursor sits on.
// For a forward range that is the last selected byte (Head-1),
// since Head is exclusive; otherwise it is Head itself.
func (r Range) Cursor() int {
	if r.Head > r.Anchor {
		return r.Head - 1
	}
	return r.Head
}
