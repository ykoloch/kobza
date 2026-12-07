package main

import (
	"github.com/ykoloch/kobza/internal/lsp"
	"github.com/ykoloch/kobza/internal/render"
)

// hintAt is an inlay hint on a line, in bytes from its start.
type hintAt struct {
	line, col int
	hint      render.Hint
}

// inlayState is the hints of the current buffer and what they were asked
// for, so a change in any of it asks again.
type inlayState struct {
	buf      any // the *text.Buffer they are for
	hints    []hintAt
	ver      int // the buffer version they are valid for
	lines    int // the buffer's line count then
	askedTop int
	askedVer int // the buffer version the last answer was asked at
	asked    bool
	inflight bool
	// what the pending request is about
	reqBuf any
	reqVer int
	reqTop int
}

// hintMargin is how many screens above and below the window are asked for.
const hintMargin = 1

// refreshHints asks the server for the hints of the lines on screen when
// the text or the window changed since the last answer.
func (a *App) refreshHints() {
	h := &a.inlay
	cl := a.lsp.client
	if !a.cfg.Editor.LSP.DisplayInlayHints || cl == nil || a.lsp.buf != a.buf || !cl.CanInlayHints() {
		if h.hints != nil {
			h.hints = nil
		}
		return
	}
	if h.buf != any(a.buf) {
		*h = inlayState{buf: a.buf}
	}
	if h.inflight || (h.asked && h.askedVer == a.buf.Version() && h.askedTop == a.top) {
		return
	}
	h.inflight = true
	h.reqBuf, h.reqVer, h.reqTop = a.buf, a.buf.Version(), a.top
	from := max(a.top-a.height*hintMargin, 0)
	to := min(a.top+a.height*(1+hintMargin), a.buf.LineCount())
	enc := cl.Encoding()
	content := a.buf.Bytes()
	cl.InlayHints(a.path, from, to, func(got []lsp.InlayHint, err error) {
		h.inflight = false
		if h.buf != any(a.buf) || h.reqBuf != any(a.buf) {
			return
		}
		h.asked, h.askedTop, h.askedVer = true, h.reqTop, h.reqVer
		if err != nil {
			return
		}
		h.hints = h.hints[:0]
		for _, g := range got {
			off := offsetIn(content, g.Pos, enc)
			line, lo := lineOfBytes(content, off)
			h.hints = append(h.hints, hintAt{line, lo, render.Hint{
				Text: g.Label, Kind: g.Kind, PadLeft: g.PadLeft, PadRight: g.PadRight,
			}})
		}
		h.ver, h.lines = h.reqVer, lineCount(content)
		// the text may have moved on while the server thought
		a.post(func() {})
	})
}

// lineOfBytes is the line of an offset in content and its bytes from the
// line's start.
func lineOfBytes(content []byte, off int) (line, col int) {
	off = min(off, len(content))
	start := 0
	for i := range off {
		if content[i] == '\n' {
			line++
			start = i + 1
		}
	}
	return line, off - start
}

func lineCount(content []byte) int {
	n := 1
	for _, b := range content {
		if b == '\n' {
			n++
		}
	}
	return n
}

// syncHints keeps the hints on their lines after an edit: hints below the
// cursor's line move with the lines, the cursor's own are hidden until the
// server answers again.
func (a *App) syncHints() {
	h := &a.inlay
	if len(h.hints) == 0 || h.ver == a.buf.Version() {
		return
	}
	delta := a.buf.LineCount() - h.lines
	cur := a.cursorLine()
	kept := h.hints[:0]
	for _, x := range h.hints {
		switch {
		case x.line == cur:
			continue
		case x.line > cur:
			x.line += delta
		}
		if x.line < 0 || x.line >= a.buf.LineCount() {
			continue
		}
		kept = append(kept, x)
	}
	h.hints, h.ver, h.lines = kept, a.buf.Version(), a.buf.LineCount()
}

// hintsView is the hints by buffer offset for the frame.
func (a *App) hintsView() map[int][]render.Hint {
	h := &a.inlay
	if len(h.hints) == 0 || !a.cfg.Editor.LSP.DisplayInlayHints {
		return nil
	}
	out := make(map[int][]render.Hint, len(h.hints))
	for _, x := range h.hints {
		if x.line >= a.buf.LineCount() {
			continue
		}
		off := a.buf.Offset(x.line, min(x.col, len(a.buf.Line(x.line))))
		out[off] = append(out[off], x.hint)
	}
	return out
}
