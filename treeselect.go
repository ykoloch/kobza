package main

import (
	"github.com/ykoloch/kobza/internal/text"
)

// objSel is a selection set aside by A-o, for A-i to give back.
type objSel struct {
	version int
	sel     text.Selection
}

// treeSelection applies a tree-sitter step to every selection; the
// result keeps each one's direction. False, with the reason shown, when
// the file has no syntax tree.
func (a *App) treeSelection(step func(from, to int) (int, int)) (text.Selection, bool) {
	a.refreshHighlight()
	if a.syn.session == nil {
		a.msg = message{text: "no syntax tree for this file", err: true}
		return a.sel, false
	}
	return a.sel.Transform(func(r text.Range) text.Range {
		w := r.MinWidth1(a.buf) // a cursor is the rune under it
		from, to := step(w.From(), w.To())
		if r.Head < r.Anchor {
			return text.Range{Anchor: to, Head: from}
		}
		return text.Range{Anchor: from, Head: to}
	}), true
}

// expandSelection is A-o: each selection grows to the syntax node around
// it. The selection it grew from is kept for shrinkSelection.
func (a *App) expandSelection() {
	next, ok := a.treeSelection(func(f, t int) (int, int) { return a.syn.session.Expand(f, t) })
	if !ok {
		return
	}
	if !sameSelection(next, a.sel) {
		a.objStack = append(a.objStack, objSel{a.buf.Version(), a.sel})
		a.sel = next
	}
}

// shrinkSelection is A-i: back to what A-o grew from, if the text is as
// it was; else to the first child of the node.
func (a *App) shrinkSelection() {
	if n := len(a.objStack); n > 0 {
		top := a.objStack[n-1]
		a.objStack = a.objStack[:n-1]
		if top.version == a.buf.Version() && selectionContains(a.sel, top.sel) {
			a.sel = top.sel
			return
		}
		a.objStack = nil // stale: they can't be shrunk to
	}
	if next, ok := a.treeSelection(func(f, t int) (int, int) { return a.syn.session.Shrink(f, t) }); ok {
		a.sel = next
	}
}

// siblingSelection is A-n and A-p.
func (a *App) siblingSelection(next bool) {
	step := func(from, to int) (int, int) { return a.syn.session.Sibling(from, to, next) }
	if sel, ok := a.treeSelection(step); ok {
		a.sel = sel
	}
}

func sameSelection(a, b text.Selection) bool { return jumpSame(a, b) }

// selectionContains reports whether every range of outer holds the range
// of inner at the same place in the list.
func selectionContains(outer, inner text.Selection) bool {
	o, i := outer.Ranges(), inner.Ranges()
	if len(o) != len(i) {
		return false
	}
	for k := range o {
		if i[k].From() < o[k].From() || i[k].To() > o[k].To() {
			return false
		}
	}
	return true
}
