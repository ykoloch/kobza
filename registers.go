package main

import (
	"fmt"
	"strings"

	"github.com/ykoloch/kobza/internal/edit"
	"github.com/ykoloch/kobza/internal/text"
)

// yank copies the selections' text into register name, one value per
// selection, or only the primary one. The empty cursor's rune counts. With
// say it reports what was copied; d and c copy quietly.
func (a *App) yank(name rune, primaryOnly, say bool) {
	ranges := a.sel.Ranges()
	if primaryOnly {
		ranges = []text.Range{a.sel.Primary()}
	}
	values := make([]string, len(ranges))
	for i, r := range ranges {
		w := r.MinWidth1(a.buf)
		values[i] = string(a.buf.Slice(w.From(), w.To()))
	}
	if err := a.regs.Write(name, values); err != nil {
		a.msg = message{text: err.Error(), err: true}
		return
	}
	if say {
		s := "s"
		if len(values) == 1 {
			s = ""
		}
		a.msg = message{text: fmt.Sprintf("yanked %d selection%s to register %c", len(values), s, name)}
	}
}

// values reads register name; false, with the reason in the footer, when
// there is nothing to paste.
func (a *App) values(name rune) ([]string, bool) {
	values, err := a.regs.Read(name)
	if err != nil {
		a.msg = message{text: err.Error(), err: true}
		return nil, false
	}
	return values, len(values) > 0
}

// pick is the i-th selection's text; with fewer values than selections the
// last one is reused, repeated count times, like Helix.
func pick(values []string, i, count int) string {
	return strings.Repeat(values[min(i, len(values)-1)], count)
}

// paste puts the register's text after or before every selection, as one
// undo step; the pasted text becomes the selection. Text that ends with a
// line break goes in as whole lines.
func (a *App) paste(name rune, after bool, count int) {
	values, ok := a.values(name)
	if !ok {
		return
	}
	a.checkpoint()
	a.editRangesAt(func(buf *text.Buffer, r text.Range, i int) text.Range {
		return edit.Paste(buf, r, pick(values, i, count), after)
	})
	a.leaveSelect()
}

// replaceWithRegister swaps every selection for the register's text.
func (a *App) replaceWithRegister(name rune, count int) {
	values, ok := a.values(name)
	if !ok {
		return
	}
	a.checkpoint()
	a.editRangesAt(func(buf *text.Buffer, r text.Range, i int) text.Range {
		return edit.Overwrite(buf, r, pick(values, i, count))
	})
	a.leaveSelect()
}
