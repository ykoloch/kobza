package main

import (
	"strings"

	"github.com/ykoloch/kobza/internal/edit"
	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/motion"
	"github.com/ykoloch/kobza/internal/selection"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/textobject"
	"github.com/ykoloch/kobza/internal/view"
)

// pending values of the commands that wait for a char; not keys
const (
	pendingSurAdd    rune = 3 // ms
	pendingSurDelete rune = 4 // md
	pendingSurOld    rune = 5 // mr, the pair to replace
	pendingSurNew    rune = 6 // mr, the pair to put
)

// findKinds are the keys of the find commands: f t F T.
const findKinds = "ftFT"

// lastFind is what A-. repeats.
type lastFind struct {
	kind rune
	ch   rune
	ok   bool
}

// smallCommands are the single-purpose commands Helix has on one key each.
func smallCommands() []command {
	long := func(m motion.Motion) func(*App, int) { return span(m) }
	return []command{
		{name: "join_selections", doc: "Join the lines of the selections", keys: "J", run: func(a *App, _ int) { a.join(false) }},
		{name: "join_selections_space", doc: "Join the lines and select the spaces", keys: "A-J", run: func(a *App, _ int) { a.join(true) }},

		{name: "move_next_long_word_start", doc: "Select to the next long word start", keys: "W", run: long(motion.NextLongWordStart)},
		{name: "move_prev_long_word_start", doc: "Select to the previous long word start", keys: "B", run: long(motion.PrevLongWordStart)},
		{name: "move_next_long_word_end", doc: "Select to the next long word end", keys: "E", run: long(motion.NextLongWordEnd)},

		{name: "find_next_char", doc: "Select to the next occurrence of a char", keys: "f", run: func(a *App, n int) { a.pending, a.objCount = 'f', n }},
		{name: "find_till_char", doc: "Select till before the next occurrence of a char", keys: "t", run: func(a *App, n int) { a.pending, a.objCount = 't', n }},
		{name: "find_prev_char", doc: "Select back to the previous occurrence of a char", keys: "F", run: func(a *App, n int) { a.pending, a.objCount = 'F', n }},
		{name: "till_prev_char", doc: "Select back till after the previous occurrence of a char", keys: "T", run: func(a *App, n int) { a.pending, a.objCount = 'T', n }},
		{name: "repeat_last_motion", doc: "Repeat the last f, t, F or T", keys: "A-.", run: func(a *App, n int) {
			if a.lastFind.ok {
				a.findChar(a.lastFind.kind, a.lastFind.ch, n)
			}
		}},

		{name: "goto_line", doc: "Go to line N (the last without a count)", keys: "G", run: func(a *App, n int) {
			target := n - 1
			if !a.counted {
				target = a.buf.LineCount()
			}
			a.pushJump()
			a.sel = a.jumpTo0(motion.GotoLine(a.buf, target))
		}},
		{name: "goto_column", doc: "Go to column N of the line", keys: "g |", run: func(a *App, n int) { a.gotoColumn(n) }},
		{name: "goto_window_top", doc: "Go to the top of the screen", keys: "g t", run: func(a *App, _ int) { a.gotoRow(0) }},
		{name: "goto_window_center", doc: "Go to the middle of the screen", keys: "g c", run: func(a *App, _ int) { a.gotoRow(a.height / 2) }},
		{name: "goto_window_bottom", doc: "Go to the bottom of the screen", keys: "g b", run: func(a *App, _ int) { a.gotoRow(a.height - 1) }},

		{name: "switch_case", doc: "Swap the case of the selection", keys: "~", run: func(a *App, _ int) { a.mapText(edit.SwapCase) }},
		{name: "switch_to_lowercase", doc: "Lowercase the selection", keys: "`", run: func(a *App, _ int) { a.mapText(strings.ToLower) }},
		{name: "switch_to_uppercase", doc: "Uppercase the selection", keys: "A-`", run: func(a *App, _ int) { a.mapText(strings.ToUpper) }},

		{name: "extend_to_line_bounds", doc: "Grow the selection to whole lines", keys: "X", run: func(a *App, _ int) {
			a.sel = a.sel.Transform(func(r text.Range) text.Range { return edit.ExtendToLines(a.buf, r) })
		}},
		{name: "shrink_to_line_bounds", doc: "Shrink the selection to the whole lines in it", keys: "A-x", run: func(a *App, _ int) {
			a.sel = a.sel.Transform(func(r text.Range) text.Range { return edit.ShrinkToLines(a.buf, r) })
		}},
		{name: "trim_selections", doc: "Trim the whitespace off the selections", keys: "_", run: func(a *App, _ int) {
			sel, ok := selection.Trim(a.buf, a.sel)
			a.applyOrNothing(sel, ok)
		}},
		{name: "flip_selections", doc: "Swap the cursor and the anchor", keys: "A-;", run: func(a *App, _ int) { a.sel = selection.Flip(a.sel) }},
		{name: "ensure_selections_forward", doc: "Make every selection point forward", keys: "A-:", run: func(a *App, _ int) { a.sel = selection.Forward(a.sel) }},
		{name: "merge_selections", doc: "Merge all selections into one", keys: "A--", run: func(a *App, _ int) { a.sel = selection.Merge(a.sel) }},

		{name: "add_newline_above", doc: "Add blank lines above", keys: "[ space", run: func(a *App, n int) { a.blankLines(n, false) }},
		{name: "add_newline_below", doc: "Add blank lines below", keys: "] space", run: func(a *App, n int) { a.blankLines(n, true) }},

		{name: "match_brackets", doc: "Go to the matching bracket", keys: "m m", run: func(a *App, _ int) { a.matchBrackets() }},
		{name: "surround_add", doc: "Surround the selections with a pair: ms(", keys: "m s", run: func(a *App, _ int) { a.pending = pendingSurAdd }},
		{name: "surround_delete", doc: "Delete the surrounding pair: md(", keys: "m d", run: func(a *App, _ int) { a.pending = pendingSurDelete }},
		{name: "surround_replace", doc: "Replace the surrounding pair: mr(<", keys: "m r", run: func(a *App, _ int) { a.pending = pendingSurOld }},

		{name: "align_view_center", doc: "Scroll so the cursor is in the middle", keys: "z z", run: func(a *App, _ int) { a.alignView(a.height / 2) }},
		{name: "align_view_top", doc: "Scroll so the cursor is at the top", keys: "z t", run: func(a *App, _ int) { a.alignView(0) }},
		{name: "align_view_bottom", doc: "Scroll so the cursor is at the bottom", keys: "z b", run: func(a *App, _ int) { a.alignView(a.height - 1) }},
		{name: "page_down", doc: "Scroll a page down", keys: "C-f", run: func(a *App, _ int) { a.page(true) }},
		{name: "page_up", doc: "Scroll a page up", keys: "C-b", run: func(a *App, _ int) { a.page(false) }},
	}
}

// join is J: join the lines of every selection.
func (a *App) join(selectSpace bool) {
	token, _, _ := lang.Comment(lang.Detect(a.path).Name)
	a.checkpoint()
	a.editRanges(func(buf *text.Buffer, r text.Range) text.Range { return edit.Join(buf, r, token, selectSpace) })
	a.leaveSelect()
}

// mapText replaces the selected text with f of it.
func (a *App) mapText(f func(string) string) {
	a.checkpoint()
	a.editRanges(func(buf *text.Buffer, r text.Range) text.Range { return edit.MapText(buf, r, f) })
	a.leaveSelect()
}

// blankLines adds n empty lines above or below.
func (a *App) blankLines(n int, below bool) {
	a.checkpoint()
	a.editRanges(func(buf *text.Buffer, r text.Range) text.Range { return edit.BlankLines(buf, r, max(n, 1), below) })
}

// findChar is f, t, F, T on the char ch: every selection reaches the n-th
// one from its cursor; in select mode the anchor stays.
func (a *App) findChar(kind, ch rune, n int) {
	a.lastFind = lastFind{kind, ch, true}
	forward, till := kind == 'f' || kind == 't', kind == 't' || kind == 'T'
	found := false
	a.sel = a.sel.Transform(func(r text.Range) text.Range {
		got, ok := motion.FindChar(a.buf, r, ch, n, forward, till)
		if !ok {
			return r
		}
		found = true
		if a.mode == mode.Select {
			return r.PutCursor(a.buf, got.Cursor(a.buf), true)
		}
		return got
	})
	if !found {
		a.msg = message{text: "no such char", err: true}
	}
}

// matchBrackets is mm: from a bracket to its partner, else to the opener
// of the pair around the cursor.
func (a *App) matchBrackets() {
	a.sel = a.sel.Transform(func(r text.Range) text.Range {
		c := r.Cursor(a.buf)
		pair, ok := textobject.Closest(a.buf, r, true, 1)
		if !ok {
			return r
		}
		target := pair.From()
		if ch, _ := a.buf.RuneAt(c); c == pair.From() && c < a.buf.Len() && ch != 0 {
			target = pair.To() - 1 // on the opener: its closer
		}
		if a.mode == mode.Select {
			return r.PutCursor(a.buf, target, true)
		}
		return text.Range{Anchor: target, Head: target}
	})
}

// surround handles the char after ms, md and mr.
func (a *App) surround(step rune, ch rune) {
	switch step {
	case pendingSurAdd:
		open, closeCh, ok := textobject.PairOf(ch)
		if !ok {
			a.msg = message{text: "not a pair char", err: true}
			return
		}
		a.checkpoint()
		a.editRanges(func(buf *text.Buffer, r text.Range) text.Range {
			from, to := r.From(), r.MinWidth1(buf).To()
			buf.Insert(to, []byte(string(closeCh)))
			buf.Insert(from, []byte(string(open)))
			return text.Range{Anchor: from, Head: to + len(string(open)) + len(string(closeCh))}
		})
		a.leaveSelect()
	case pendingSurDelete:
		a.rewrapPairs(ch, "", "")
	case pendingSurOld:
		a.surOld = ch
		a.pending = pendingSurNew
	case pendingSurNew:
		open, closeCh, ok := textobject.PairOf(ch)
		if !ok {
			a.msg = message{text: "not a pair char", err: true}
			return
		}
		a.rewrapPairs(a.surOld, string(open), string(closeCh))
	}
}

// rewrapPairs replaces the pair named old around each cursor with
// open and close; both empty deletes it.
func (a *App) rewrapPairs(old rune, open, closeStr string) {
	if _, _, ok := textobject.PairOf(old); !ok {
		a.msg = message{text: "not a pair char", err: true}
		return
	}
	a.checkpoint()
	done := false
	a.editRanges(func(buf *text.Buffer, r text.Range) text.Range {
		pair, ok := textobject.Pair(buf, r, old, true, 1)
		if !ok {
			return r
		}
		done = true
		from, to := pair.From(), pair.To()
		_, wo := buf.RuneAt(from)
		_, wc := buf.RuneAt(to - 1)
		buf.Delete(to-wc, to)
		buf.Insert(to-wc, []byte(closeStr))
		buf.Delete(from, from+wo)
		buf.Insert(from, []byte(open))
		at := min(r.Cursor(buf)+len(open)-wo, buf.Len())
		at = max(at, from)
		return text.Range{Anchor: at, Head: at}
	})
	if !done {
		a.msg = message{text: "no such pair here", err: true}
	}
}

// gotoColumn is g|: the cursor to column n (from 1) of its line.
func (a *App) gotoColumn(n int) {
	a.sel = a.sel.Transform(func(r text.Range) text.Range {
		line, _ := a.buf.LineOf(r.Cursor(a.buf))
		runes := []rune(string(a.buf.Line(line)))
		at := a.buf.Offset(line, len(string(runes[:min(max(n-1, 0), len(runes))])))
		return text.Range{Anchor: at, Head: at}
	})
}

// gotoRow is gt, gc, gb: the cursor to a screen row.
func (a *App) gotoRow(row int) {
	l := a.layout()
	target := l.Move(l.Clamp(view.Pos{Line: a.top, Sub: a.topSub}), max(row, 0))
	a.sel = a.sel.Transform(func(text.Range) text.Range {
		return motion.VisualTo(l, text.Range{HasGoal: true}, target)
	})
}

// alignView scrolls so the cursor's row is at the screen row.
func (a *App) alignView(row int) {
	l := a.layout()
	cursorRow, _ := l.RowOf(a.sel.Primary().Cursor(a.buf))
	top := l.Move(cursorRow, -row)
	a.top, a.topSub = top.Line, top.Sub
}

// page scrolls a screenful, the cursor along.
func (a *App) page(down bool) {
	for range 2 {
		a.halfPage(down)
	}
}

// jumpTo0 gives a selection with only the primary range replaced, for
// commands that jump instead of moving every cursor.
func (a *App) jumpTo0(r text.Range) text.Selection {
	if a.mode == mode.Select {
		return a.sel.WithPrimary(a.sel.Primary().PutCursor(a.buf, r.Head, true))
	}
	return a.sel.WithPrimary(r)
}
