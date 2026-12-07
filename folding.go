package main

import (
	"sort"

	"github.com/ykoloch/kobza/internal/highlight"
	"github.com/ykoloch/kobza/internal/motion"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/view"
)

// foldCommands are z a, z c, z o, z M, z R: fold and unfold by syntax,
// as in Vim and Neovim.
func foldCommands() []command {
	return []command{
		{name: "fold_prefix", keys: "z", prefix: true, run: func(a *App, _ int) { a.pending = 'z' }},
		{name: "fold_toggle", doc: "Toggle the fold at the cursor", keys: "z a", run: func(a *App, _ int) { a.toggleFold() }},
		{name: "fold_close", doc: "Close the innermost fold around the cursor", keys: "z c", run: func(a *App, _ int) { a.closeFold() }},
		{name: "fold_open", doc: "Open the fold at the cursor", keys: "z o", run: func(a *App, _ int) { a.openFold() }},
		{name: "fold_close_all", doc: "Close every fold", keys: "z M", run: func(a *App, _ int) { a.closeAllFolds() }},
		{name: "fold_open_all", doc: "Open every fold", keys: "z R", run: func(a *App, _ int) { a.folds.Clear() }},
	}
}

// foldRanges are the stretches of the buffer that can be folded; false,
// with the reason shown, when the file has no syntax tree.
func (a *App) foldRanges() ([]highlight.LineRange, bool) {
	a.refreshHighlight()
	if a.syn.session == nil {
		a.msg = message{text: "no syntax tree for this file", err: true}
		return nil, false
	}
	return a.syn.session.FoldRanges(), true
}

// cursorLine is the line of the primary cursor.
func (a *App) cursorLine() int {
	line, _ := a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
	return line
}

// addFold folds a range and takes the cursor to its first line, the one
// that stays on screen.
func (a *App) addFold(r highlight.LineRange) {
	a.folds.Add(view.Fold{Start: r.Start, End: r.End, Head: string(a.buf.Line(r.Start))})
	a.folds.Ver, a.folds.Lines = a.buf.Version(), a.buf.LineCount()
	if c := a.cursorLine(); c > r.Start && c <= r.End {
		a.sel = a.sel.Transform(func(rg text.Range) text.Range { return motion.VerticalTo(a.buf, rg, r.Start) })
	}
}

// closeFold folds the smallest range around the cursor that isn't
// folded yet; one starting on the cursor's line comes first.
func (a *App) closeFold() {
	// a selection over several lines is folded as it is, syntax or not
	if a.foldSelection() {
		return
	}
	ranges, ok := a.foldRanges()
	if !ok {
		return
	}
	line := a.cursorLine()
	var best *highlight.LineRange
	for i, r := range ranges {
		if r.Start > line || r.End < line {
			continue
		}
		if o, folded := a.folds.At(r.Start); folded && o.End >= r.End {
			continue // already inside a closed one
		}
		if best == nil || r.End-r.Start < best.End-best.Start {
			best = &ranges[i]
		}
	}
	if best == nil {
		a.msg = message{text: "nothing to fold here", err: true}
		return
	}
	a.addFold(*best)
}

// openFold opens the fold that starts on the cursor's line.
func (a *App) openFold() {
	if !a.folds.Remove(a.cursorLine()) {
		a.msg = message{text: "no fold here", err: true}
	}
}

// toggleFold opens a closed fold on the cursor's line, else closes one.
func (a *App) toggleFold() {
	if _, ok := a.folds.At(a.cursorLine()); ok {
		a.folds.Remove(a.cursorLine())
		return
	}
	a.closeFold()
}

// closeAllFolds folds every top-level range.
func (a *App) closeAllFolds() {
	ranges, ok := a.foldRanges()
	if !ok {
		return
	}
	// outermost first, so what they hold is not folded on its own
	sort.SliceStable(ranges, func(i, j int) bool {
		return ranges[i].End-ranges[i].Start > ranges[j].End-ranges[j].Start
	})
	for _, r := range ranges {
		a.addFold(r)
	}
}

// syncFolds keeps the folds on their lines after the text changed: ones
// below the edit move with it, ones whose first line is not what it was
// are dropped.
func (a *App) syncFolds() {
	f := &a.folds
	if f.Len() == 0 || f.Ver == a.buf.Version() {
		return
	}
	delta := a.buf.LineCount() - f.Lines
	line := a.cursorLine()
	old := append([]view.Fold(nil), f.All()...)
	f.Clear()
	for _, o := range old {
		if o.Start > line {
			o.Start += delta
			o.End += delta
		}
		if o.Start < 0 || o.End >= a.buf.LineCount() || string(a.buf.Line(o.Start)) != o.Head {
			continue
		}
		f.Add(o)
	}
	f.Ver, f.Lines = a.buf.Version(), a.buf.LineCount()
}

// foldSelection folds the lines of every selection that spans more than
// one, as GoLand's "fold selection" does; the selection is dropped.
// False if no selection spans lines.
func (a *App) foldSelection() bool {
	var found []highlight.LineRange
	for _, r := range a.sel.Ranges() {
		if r.From() == r.To() {
			continue
		}
		first, _ := a.buf.LineOf(r.From())
		// the end is exclusive: one ending at a line's start stops above it
		last, _ := a.buf.LineOf(r.To() - 1)
		if last > first {
			found = append(found, highlight.LineRange{Start: first, End: last})
		}
	}
	if len(found) == 0 {
		return false
	}
	// collapse first, so the cursor isn't left inside what is hidden
	a.sel = a.sel.Transform(func(r text.Range) text.Range { return motion.Deselect(a.buf, r) })
	for _, r := range found {
		a.addFold(r)
	}
	a.leaveSelect()
	return true
}
