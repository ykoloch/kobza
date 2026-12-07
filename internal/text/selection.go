package text

import "slices"

// Selection is one or more ranges, one of them primary (the cursor the
// view follows). Always sorted by position and never overlapping, never
// empty: Helix's invariants, kept by normalize. The zero value is one
// cursor at 0, like the zero Range.
type Selection struct {
	ranges  []Range
	primary int // index into ranges
}

// Single is a selection of one range.
func Single(r Range) Selection {
	return Selection{ranges: []Range{r}}
}

// NewSelection builds a selection from ranges, primary being the index of
// the primary one in them. Ranges are sorted and overlapping ones merged.
// It panics on no ranges.
func NewSelection(ranges []Range, primary int) Selection {
	if len(ranges) == 0 {
		panic("text: a selection can't be empty")
	}
	return Selection{ranges: slices.Clone(ranges), primary: primary}.normalize()
}

// all is the ranges, with the zero value's one cursor spelled out.
func (s Selection) all() []Range {
	if len(s.ranges) == 0 {
		return []Range{{}}
	}
	return s.ranges
}

// Primary is the range the view follows.
func (s Selection) Primary() Range {
	return s.all()[s.primary]
}

// PrimaryIndex is the primary range's index in Ranges.
func (s Selection) PrimaryIndex() int {
	return s.primary
}

// Ranges are the ranges in text order; callers must not change them.
func (s Selection) Ranges() []Range {
	return s.all()
}

// Len is the number of ranges, at least 1.
func (s Selection) Len() int {
	return len(s.all())
}

// Transform replaces every range with f's result: a motion applied to all
// cursors at once. Ranges that land on each other merge.
func (s Selection) Transform(f func(Range) Range) Selection {
	out := make([]Range, len(s.all()))
	for i, r := range s.all() {
		out[i] = f(r)
	}
	return Selection{ranges: out, primary: s.primary}.normalize()
}

// WithPrimary replaces the primary range, the rest stay.
func (s Selection) WithPrimary(r Range) Selection {
	out := slices.Clone(s.all())
	out[s.primary] = r
	return Selection{ranges: out, primary: s.primary}.normalize()
}

// KeepPrimary drops every range but the primary one.
func (s Selection) KeepPrimary() Selection {
	return Single(s.Primary())
}

// RemovePrimary drops the primary range; the next one becomes primary,
// or the previous one if it was the last. False if it is the only one: a selection is never empty.
func (s Selection) RemovePrimary() (Selection, bool) {
	if s.Len() == 1 {
		return s, false
	}
	out := slices.Delete(slices.Clone(s.ranges), s.primary, s.primary+1)
	primary := s.primary
	if primary == len(out) {
		primary--
	}
	return Selection{ranges: out, primary: primary}, true
}

// RotatePrimary makes another range primary, delta steps on, wrapping
// around; the ranges themselves don't move.
func (s Selection) RotatePrimary(delta int) Selection {
	n := s.Len()
	s.primary = ((s.primary+delta)%n + n) % n
	return s
}

// normalize sorts the ranges and merges overlapping ones; a merged range
// that swallowed the primary one is the primary.
func (s Selection) normalize() Selection {
	if len(s.ranges) < 2 {
		return s
	}
	primary := s.ranges[s.primary]
	slices.SortStableFunc(s.ranges, func(a, b Range) int { return a.From() - b.From() })

	out := s.ranges[:1]
	for _, r := range s.ranges[1:] {
		last := &out[len(out)-1]
		if !last.Overlaps(r) {
			out = append(out, r)
			continue
		}
		merged := last.Merge(r)
		if *last == primary || r == primary {
			primary = merged
		}
		*last = merged
	}
	s.ranges = out
	s.primary = slices.Index(out, primary)
	return s
}
