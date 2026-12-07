package view

import "sort"

// Fold is a folded stretch of lines: Start stays on screen, the lines
// after it up to End (inclusive) are hidden.
type Fold struct {
	Start, End int
	// Head is the text of the Start line when the fold was made: a fold
	// whose first line has changed is stale
	Head string
}

// Folds is the set of folds of a buffer, outermost only: a fold inside a
// closed one is not kept. The zero value and nil are no folds.
type Folds struct {
	list []Fold // by Start, not overlapping
	// the buffer's version and line count the folds are valid for
	Ver, Lines int
}

// Len is how many folds there are.
func (f *Folds) Len() int {
	if f == nil {
		return 0
	}
	return len(f.list)
}

// All are the folds, by start line.
func (f *Folds) All() []Fold {
	if f == nil {
		return nil
	}
	return f.list
}

// Add folds lines start..end. Folds it covers are replaced by it; one that
// covers it keeps the outer. A fold of one line hides nothing and is not
// added.
func (f *Folds) Add(fold Fold) {
	if fold.End <= fold.Start {
		return
	}
	for _, o := range f.list {
		if o.Start <= fold.Start && o.End >= fold.End {
			return
		}
	}
	kept := f.list[:0]
	for _, o := range f.list {
		if o.Start >= fold.Start && o.End <= fold.End {
			continue
		}
		// a partial overlap can't be shown: the new one wins
		if o.End >= fold.Start && o.Start <= fold.End {
			continue
		}
		kept = append(kept, o)
	}
	f.list = append(kept, fold)
	sort.Slice(f.list, func(i, j int) bool { return f.list[i].Start < f.list[j].Start })
}

// Remove opens the fold that hides line or starts on it.
func (f *Folds) Remove(line int) bool {
	for i, o := range f.list {
		if line >= o.Start && line <= o.End {
			f.list = append(f.list[:i], f.list[i+1:]...)
			return true
		}
	}
	return false
}

// Clear opens everything.
func (f *Folds) Clear() { f.list = nil }

// At is the fold that has line as its first line or hides it.
func (f *Folds) At(line int) (Fold, bool) {
	if f == nil {
		return Fold{}, false
	}
	i := sort.Search(len(f.list), func(i int) bool { return f.list[i].End >= line })
	if i < len(f.list) && f.list[i].Start <= line {
		return f.list[i], true
	}
	return Fold{}, false
}

// Hidden reports whether line is folded away.
func (f *Folds) Hidden(line int) bool {
	o, ok := f.At(line)
	return ok && line > o.Start
}

// Next is the line below line on the screen: the one after it, or after
// the fold line starts.
func (f *Folds) Next(line int) int {
	if o, ok := f.At(line); ok {
		return o.End + 1
	}
	return line + 1
}

// Prev is the line above line on the screen: the one before it, or the
// first line of the fold that ends there.
func (f *Folds) Prev(line int) int {
	line--
	if o, ok := f.At(line); ok {
		return o.Start
	}
	return line
}

// Visible maps line to its place among the lines on the screen, hidden
// ones not counted; a hidden line has its fold's place.
func (f *Folds) Visible(line int) int {
	if f == nil {
		return line
	}
	hidden := 0
	for _, o := range f.list {
		if o.Start >= line {
			break
		}
		hidden += min(o.End, line-1) - o.Start
	}
	return line - hidden
}

// LineAt is the inverse of Visible: the line at place v among the lines
// on the screen.
func (f *Folds) LineAt(v int) int {
	line := v
	if f == nil {
		return line
	}
	for _, o := range f.list {
		if o.Start >= line {
			break
		}
		line += o.End - o.Start
	}
	return line
}
