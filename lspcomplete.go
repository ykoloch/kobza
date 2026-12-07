package main

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/lsp"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
)

// maxCandidates caps the filtered list: the popup shows ten at a time.
const maxCandidates = 200

// candidate is a server's item with where its text goes.
type candidate struct {
	item  lsp.CompletionItem
	start int // offset where the replaced text starts
	extra []byteEdit
	score int
}

// lspCompletion is the open completion popup. Choosing an item inserts it
// in the buffer as a preview, as Helix does: Enter keeps it, Esc brings
// the text back to what was typed.
type lspCompletion struct {
	all   []candidate
	shown []candidate
	idx   int // the chosen one in shown; -1 until Tab

	// the buffer as it was when the preview began
	previewing bool
	snap       text.Snapshot
	sel        text.Selection
}

func isWordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// wordStart is the offset where the identifier ending at off begins.
func (a *App) wordStart(off int) int {
	start := off
	for o, r := range a.buf.RunesBack(off) {
		if !isWordRune(r) {
			break
		}
		start = o
	}
	return start
}

// completionTyped is called after a rune was typed in insert mode: it
// asks the server for candidates when the config says so, or narrows the
// popup that is open.
func (a *App) completionTyped(r rune) {
	if a.sel.Len() != 1 {
		return
	}
	// an open popup is narrowed by what is typed, with no new request
	if a.lc != nil && isWordRune(r) {
		a.refilterCompletion()
		return
	}
	cl := a.completionClient()
	if cl == nil {
		a.lc = nil
		return
	}
	switch {
	case slices.Contains(cl.TriggerCharacters(), string(r)):
		a.lc = nil
		a.requestCompletion(cl, string(r), false)
	case !isWordRune(r):
		a.lc = nil
	case a.cfg.Editor.AutoCompletion:
		cur := a.sel.Primary().Head
		if utf8.RuneCount(a.buf.Slice(a.wordStart(cur), cur)) >= a.cfg.Editor.CompletionTriggerLen {
			a.requestCompletion(cl, "", false)
		}
	}
}

// completionClient is the language server of this buffer if it completes.
func (a *App) completionClient() *lsp.Client {
	a.syncLSP()
	if cl := a.lsp.client; cl != nil && a.lsp.buf == a.buf && cl.CanComplete() {
		return cl
	}
	return nil
}

// requestCompletion asks for candidates at the cursor and opens the popup
// with the answer, if the text is still as it was. manual says the user
// asked: an empty answer is then told.
func (a *App) requestCompletion(cl *lsp.Client, trigger string, manual bool) {
	a.lsp.complReq++
	id := a.lsp.complReq
	enc := cl.Encoding()
	// the line up to the cursor as it was asked about: the answer is still
	// good if the user has only typed more word characters since
	asked := a.sel.Primary().Head
	line, lo := a.buf.LineOf(asked)
	lineStart := asked - lo
	before := append([]byte(nil), a.buf.Slice(lineStart, asked)...)
	cl.Complete(a.path, a.cursorPosition(cl), trigger, func(items []lsp.CompletionItem, err error) {
		// an answer older than one already shown is of no use; a newer
		// request doesn't void it, the text typed since is filtered locally
		if id < a.lsp.complShown || a.mode != mode.Insert || a.sel.Len() != 1 || !a.stillAt(line, before, asked) {
			return
		}
		if err != nil {
			if manual {
				a.msg = message{text: err.Error(), err: true}
			}
			return
		}
		a.lsp.complShown = id
		content := a.buf.Bytes()
		cur := a.sel.Primary().Head
		lc := &lspCompletion{idx: -1}
		for _, it := range items {
			c := candidate{item: it, start: a.wordStart(cur)}
			if it.Edit != nil {
				c.start = offsetIn(content, it.Edit.Start, enc)
			}
			for _, e := range it.Extra {
				c.extra = append(c.extra, byteEdit{offsetIn(content, e.Range.Start, enc), offsetIn(content, e.Range.End, enc), e.NewText})
			}
			lc.all = append(lc.all, c)
		}
		a.lc = lc
		a.refilterCompletion()
		if a.lc == nil && manual {
			a.msg = message{text: "no completions"}
		}
	})
}

// stillAt reports whether the cursor is on the line, after the text it
// was after, with only word characters typed since.
func (a *App) stillAt(line int, before []byte, asked int) bool {
	cur := a.sel.Primary().Head
	l, lo := a.buf.LineOf(cur)
	if l != line || cur < asked || lo < len(before) {
		return false
	}
	if string(a.buf.Slice(cur-lo, cur-lo+len(before))) != string(before) {
		return false
	}
	for _, r := range string(a.buf.Slice(asked, cur)) {
		if !isWordRune(r) {
			return false
		}
	}
	return true
}

// refilterCompletion narrows the candidates to those the typed prefix
// matches, best first; no candidate left closes the popup.
func (a *App) refilterCompletion() {
	lc := a.lc
	cur := a.sel.Primary().Head
	lc.shown = lc.shown[:0]
	for _, c := range lc.all {
		if c.start > cur {
			continue
		}
		prefix := string(a.buf.Slice(c.start, cur))
		score, _, ok := picker.Match(prefix, c.item.Filter())
		if !ok {
			continue
		}
		c.score = score
		lc.shown = append(lc.shown, c)
	}
	sort.SliceStable(lc.shown, func(i, j int) bool {
		x, y := lc.shown[i], lc.shown[j]
		return cmp.Or(cmp.Compare(y.score, x.score), cmp.Compare(x.item.SortText, y.item.SortText), strings.Compare(x.item.Label, y.item.Label)) < 0
	})
	if len(lc.shown) > maxCandidates {
		lc.shown = lc.shown[:maxCandidates]
	}
	lc.idx = -1
	if len(lc.shown) == 0 {
		a.lc = nil
	}
}

// completionBackspaced narrows or closes the popup after a Backspace.
func (a *App) completionBackspaced() {
	if a.lc == nil {
		return
	}
	cur := a.sel.Primary().Head
	if cur <= a.lc.all[0].start && a.wordStart(cur) == cur {
		a.lc = nil
		return
	}
	a.refilterCompletion()
}

// completionKey handles the keys of an open popup; false: not its key.
func (a *App) completionKey(ev *tcell.EventKey) bool {
	lc := a.lc
	switch ev.Key() {
	case tcell.KeyTab, tcell.KeyCtrlN, tcell.KeyDown:
		a.previewCompletion(lc, 1)
	case tcell.KeyBacktab, tcell.KeyCtrlP, tcell.KeyUp:
		a.previewCompletion(lc, -1)
	case tcell.KeyEnter:
		if !lc.previewing {
			a.lc = nil
			return false
		}
		a.acceptCompletion()
	case tcell.KeyCtrlC:
		a.cancelCompletion()
	default:
		return false
	}
	return true
}

// previewCompletion moves the choice by delta and shows it in the text.
func (a *App) previewCompletion(lc *lspCompletion, delta int) {
	n := len(lc.shown)
	switch {
	case lc.idx < 0 && delta < 0:
		lc.idx = n - 1
	case lc.idx < 0:
		lc.idx = 0
	default:
		lc.idx = ((lc.idx+delta)%n + n) % n
	}
	if !lc.previewing {
		a.checkpointInsert()
		lc.snap, lc.sel, lc.previewing = a.buf.Snapshot(), a.sel, true
	}
	a.buf.Restore(lc.snap)
	a.sel = lc.sel
	a.insertCandidate(lc.shown[lc.idx], false)
}

// insertCandidate puts the candidate's text in place of what was typed
// of it, the cursor after it; withExtra adds the server's side edits too.
func (a *App) insertCandidate(c candidate, withExtra bool) (base int) {
	cur := a.sel.Primary().Head
	start := min(c.start, cur)
	spans := []byteEdit{{start, cur, c.item.Text}}
	shift := 0
	if withExtra {
		for _, e := range c.extra {
			spans = append(spans, e)
			if e.end <= start {
				shift += len(e.text) - (e.end - e.start)
			}
		}
	}
	sort.SliceStable(spans, func(i, j int) bool { return spans[i].start > spans[j].start })
	a.applySpans(spans)
	at := start + len(c.item.Text) + shift
	a.sel = text.Single(text.Range{Anchor: at, Head: at})
	return start + shift
}

// acceptCompletion keeps the chosen candidate, side edits and all.
func (a *App) acceptCompletion() {
	lc := a.lc
	a.buf.Restore(lc.snap)
	a.sel = lc.sel
	c := lc.shown[lc.idx]
	base := a.insertCandidate(c, true)
	a.lc = nil
	a.startSnippet(c.item.Stops, base)
}

// cancelCompletion closes the popup and takes a previewed text back out.
func (a *App) cancelCompletion() {
	if lc := a.lc; lc != nil && lc.previewing {
		a.buf.Restore(lc.snap)
		a.sel = lc.sel
	}
	a.lc = nil
}

// completeNow is Ctrl-X: ask for candidates whatever was typed.
func (a *App) completeNow() {
	cl := a.completionClient()
	if cl == nil {
		a.msg = message{text: "no completion from a language server here", err: true}
		return
	}
	a.requestCompletion(cl, "", true)
}

// completionView is the popup for the frame; nil when closed.
func (a *App) lcView() *render.Complete {
	lc := a.lc
	if lc == nil || a.mode != mode.Insert {
		return nil
	}
	v := &render.Complete{Index: lc.idx}
	for _, c := range lc.shown {
		doc := c.item.Kind
		if d := c.item.Detail; d != "" {
			d, _, _ = strings.Cut(d, "\n")
			doc = strings.TrimSpace(doc + " " + d)
		}
		if r := []rune(doc); len(r) > 40 {
			doc = string(r[:39]) + "…"
		}
		v.Items = append(v.Items, render.CompleteItem{Text: c.item.Label, Doc: doc})
	}
	// the menu hangs from the word's start, the typed prefix or the
	// previewed candidate before the cursor
	cur := a.sel.Primary().Head
	start := lc.shown[max(lc.idx, 0)].start
	v.Prefix = utf8.RuneCount(a.buf.Slice(min(start, cur), cur))
	return v
}
