package main

import (
	"github.com/ykoloch/kobza/internal/lsp"
	"github.com/ykoloch/kobza/internal/render"
)

// hintAt is an inlay hint before the byte at off.
type hintAt struct {
	off  int
	hint render.Hint
}

// inlayState is the hints of the current buffer and what they were asked
// for, so a change in any of it asks again.
type inlayState struct {
	buf      any // the *text.Buffer they are for
	hints    []hintAt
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
		buf := a.buf
		// hints ride along with edits, so typing doesn't blink them
		buf.Watch(func(start, removed, added int) { h.shift(buf, start, removed, added) })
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
		if a.buf.Version() != h.reqVer {
			return // the text moved on: these offsets are stale, ask again
		}
		h.asked, h.askedTop, h.askedVer = true, h.reqTop, h.reqVer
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

// hintsView is the hints by buffer offset for the frame.
func (a *App) hintsView() map[int][]render.Hint {
	h := &a.inlay
	if len(h.hints) == 0 || !a.cfg.Editor.LSP.DisplayInlayHints {
		return nil
	}
	out := make(map[int][]render.Hint, len(h.hints))
	for _, x := range h.hints {
		out[x.off] = append(out[x.off], x.hint)
	}
	return out
}
