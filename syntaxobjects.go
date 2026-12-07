package main

import (
	"fmt"

	"github.com/ykoloch/kobza/internal/highlight"
	"github.com/ykoloch/kobza/internal/text"
)

// syntaxKinds are the parts of a program the tree-sitter textobjects
// queries name, by the key that picks them, as in Helix.
var syntaxKinds = []struct {
	key  rune
	kind string
	name string
}{
	{'f', "function", "function"},
	{'t', "class", "type"},
	{'a', "parameter", "parameter"},
	{'c', "comment", "comment"},
	{'T', "test", "test"},
	{'e', "entry", "data structure entry"},
}

// syntaxMotions are ]f [f ]t [t ...: go to the next or previous function,
// type, parameter, comment, test.
func syntaxMotions() []command {
	var out []command
	for _, k := range syntaxKinds {
		kind, name := k.kind, k.name
		out = append(out,
			command{name: "goto_next_" + kind, doc: "Go to the next " + name, keys: "] " + string(k.key),
				run: func(a *App, n int) { a.gotoSyntax(kind, true, n) }},
			command{name: "goto_prev_" + kind, doc: "Go to the previous " + name, keys: "[ " + string(k.key),
				run: func(a *App, n int) { a.gotoSyntax(kind, false, n) }})
	}
	return out
}

// syntaxObjects are the objects of a kind in the current buffer; false,
// with the reason shown, when the file has no syntax tree.
func (a *App) syntaxObjects(kind string, inside bool) ([]highlight.Object, bool) {
	a.refreshHighlight()
	if a.syn.session == nil {
		a.msg = message{text: "no syntax tree for this file", err: true}
		return nil, false
	}
	objs := a.syn.session.Objects(kind, inside)
	if len(objs) == 0 {
		a.msg = message{text: "no " + kind + " found", err: true}
		return nil, false
	}
	return objs, true
}

// gotoSyntax selects the n-th next (or previous) object of a kind from
// the cursor, wrapping round.
func (a *App) gotoSyntax(kind string, forward bool, n int) {
	objs, ok := a.syntaxObjects(kind, false)
	if !ok {
		return
	}
	cur := a.sel.Primary()
	at := cur.Cursor(a.buf)
	if !forward {
		at = cur.From()
	}
	var pick highlight.Object
	for range max(n, 1) {
		pick = objs[0]
		if !forward {
			pick = objs[len(objs)-1]
		}
		for _, o := range objs {
			if forward && o.Start > at {
				pick = o
				break
			}
			if !forward && o.Start < at {
				pick = o
			}
		}
		at = pick.Start
	}
	a.pushJump()
	a.sel = a.sel.WithPrimary(text.Range{Anchor: pick.Start, Head: min(pick.End, a.buf.Len())})
}

// selectSyntax is mif, maf, mit...: each selection becomes the n-th
// smallest object of the kind around it; false if the key isn't a kind.
func (a *App) selectSyntax(key rune, around bool, n int) bool {
	kind := ""
	for _, k := range syntaxKinds {
		if k.key == key {
			kind = k.kind
		}
	}
	if kind == "" {
		return false
	}
	objs, ok := a.syntaxObjects(kind, !around)
	if !ok {
		return true
	}
	found := false
	a.sel = a.sel.Transform(func(r text.Range) text.Range {
		from, to := r.From(), max(r.To(), r.From()+1)
		// the objects that hold the selection, the smallest first
		var holding []highlight.Object
		for _, o := range objs {
			if o.Start <= from && o.End >= to {
				holding = append(holding, o)
			}
		}
		if len(holding) < max(n, 1) {
			return r
		}
		// objects nest: sorting by size gives inner to outer
		for i := range holding {
			for j := i + 1; j < len(holding); j++ {
				if holding[j].End-holding[j].Start < holding[i].End-holding[i].Start {
					holding[i], holding[j] = holding[j], holding[i]
				}
			}
		}
		o := holding[max(n, 1)-1]
		found = true
		return text.Range{Anchor: o.Start, Head: min(o.End, a.buf.Len())}
	})
	if !found {
		a.msg = message{text: fmt.Sprintf("no %s around the cursor", kind), err: true}
	}
	a.leaveSelect()
	return true
}
