package main

import (
	"github.com/ykoloch/kobza/internal/lsp"
	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
)

// hintAt is an inlay hint before the byte at off.
type hintAt struct {
	off  int
	hint render.Hint
}

// inlayState is the hints of a buffer and what they were asked for, so a
// change in any of it asks again. A buffer keeps its hints while another
// one is current: a window that shows it still draws them.
type inlayState struct {
	buf       any // the *text.Buffer they are for
	hints     []hintAt
	askedFrom int // the lines the last answer was asked for
	askedTo   int
	askedVer  int // the buffer version the last answer was asked at
	asked     bool
	inflight  bool
	reqVer    int // what the pending request is about
	reqFrom   int
	reqTo     int
}

// inlayFor is buf's hints, made on first use; they follow its edits from
// then on, so typing doesn't blink them.
func (a *App) inlayFor(buf *text.Buffer) *inlayState {
	if h, ok := a.inlays[buf]; ok {
		return h
	}
	if a.inlays == nil {
		a.inlays = map[*text.Buffer]*inlayState{}
	}
	h := &inlayState{buf: buf}
	a.inlays[buf] = h
	buf.Watch(func(start, removed, added int) { h.shift(buf, start, removed, added) })
	return h
}

// hintMargin is how many screens above and below the window are asked for.
const hintMargin = 1

// refreshHints asks the server for the hints of the lines on screen when
// the text or the window changed since the last answer.
func (a *App) refreshHints() {
	cl := a.lsp.client
	if !a.cfg.Editor.LSP.DisplayInlayHints || cl == nil || a.lsp.buf != a.buf || !cl.CanInlayHints() {
		if h := a.inlays[a.buf]; h != nil && h.hints != nil {
			h.hints = nil
		}
		return
	}
	h := a.inlayFor(a.buf)
	buf := a.buf
	from, to := a.hintSpan()
	if h.inflight || (h.asked && h.askedVer == buf.Version() && h.askedFrom == from && h.askedTo == to) {
		return
	}
	h.inflight = true
	h.reqVer, h.reqFrom, h.reqTo = buf.Version(), from, to
	enc := cl.Encoding()
	content := buf.Bytes()
	cl.InlayHints(a.path, from, to, func(got []lsp.InlayHint, err error) {
		h.inflight = false
		if a.buf != buf {
			return // the server has another document now
		}
		if buf.Version() != h.reqVer {
			return // the text moved on: these offsets are stale, ask again
		}
		h.asked, h.askedFrom, h.askedTo, h.askedVer = true, h.reqFrom, h.reqTo, h.reqVer
		if err != nil {
			return
		}
		h.hints = h.hints[:0]
		for _, g := range got {
			off := offsetIn(content, g.Pos, enc)
			h.hints = append(h.hints, hintAt{off, render.Hint{
				Text: g.Label, Kind: g.Kind, PadLeft: g.PadLeft, PadRight: g.PadRight,
			}})
		}
		// the text may have moved on while the server thought
		a.post(func() {})
	})
}

// hintSpan is the lines to ask hints for: the screen of every window that
// shows the current buffer, with a margin of screens around each.
func (a *App) hintSpan() (from, to int) {
	lines := a.buf.LineCount()
	cover := func(top, height int) {
		f, t := max(top-height*hintMargin, 0), min(top+height*(1+hintMargin), lines)
		if to == 0 {
			from, to = f, t
			return
		}
		from, to = min(from, f), max(to, t)
	}
	cover(a.top, a.height)
	if a.windowCount() > 1 {
		rects := a.windowRects()
		for id, w := range a.wins.byID {
			if id != a.wins.active && w.doc != nil && w.doc.buf == a.buf {
				cover(w.top, max(rects[id].H-1, 1))
			}
		}
	}
	return from, to
}

// shift moves the hints through an edit; hints inside removed text go.
func (h *inlayState) shift(buf any, start, removed, added int) {
	if h.buf != buf {
		return
	}
	kept := h.hints[:0]
	for _, x := range h.hints {
		switch {
		case x.off <= start:
		case x.off < start+removed:
			continue
		default:
			x.off += added - removed
		}
		kept = append(kept, x)
	}
	h.hints = kept
}

// hintsView is the current buffer's hints by offset for the frame.
func (a *App) hintsView() map[int][]render.Hint { return a.hintsFor(a.buf) }

// hintsFor is the hints buf had when it last was asked for them, by offset.
func (a *App) hintsFor(buf *text.Buffer) map[int][]render.Hint {
	h := a.inlays[buf]
	if h == nil || len(h.hints) == 0 || !a.cfg.Editor.LSP.DisplayInlayHints {
		return nil
	}
	out := make(map[int][]render.Hint, len(h.hints))
	for _, x := range h.hints {
		out[x.off] = append(out[x.off], x.hint)
	}
	return out
}
