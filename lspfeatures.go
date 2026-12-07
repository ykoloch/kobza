package main

import (
	"slices"

	"github.com/ykoloch/kobza/internal/lsp"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/render"
)

// positionAt is a buffer offset as the server wants it.
func (a *App) positionAt(cl *lsp.Client, off int) lsp.Position {
	line, col := a.buf.LineOf(off)
	return lsp.Position{Line: line, Character: cl.Encoding().ToCharacter(a.buf.Line(line), col)}
}

// ---- signature help: the call being typed, above the cursor ----

// signatureTyped asks for the signature after a character that opens or
// moves within a call; a closing paren asks too, the answer hiding it.
func (a *App) signatureTyped(r rune) {
	if a.sel.Len() != 1 {
		return
	}
	cl := a.completionClient()
	if cl == nil || !cl.CanSignatureHelp() {
		return
	}
	if r != ')' && !slices.Contains(cl.SignatureTriggers(), string(r)) {
		return
	}
	a.requestSignature(cl)
}

func (a *App) requestSignature(cl *lsp.Client) {
	buf, ver := a.buf, a.buf.Version()
	cl.SignatureHelp(a.path, a.cursorPosition(cl), func(s *lsp.Signature, err error) {
		if a.buf != buf || a.mode != mode.Insert || a.buf.Version() < ver {
			return
		}
		a.sig = s
	})
}

// signatureView is the signature for the frame.
func (a *App) signatureView() *render.Signature {
	if a.sig == nil || a.mode != mode.Insert {
		return nil
	}
	return &render.Signature{Text: a.sig.Label, Start: a.sig.Start, End: a.sig.End}
}

// ---- code actions: space a ----

// codeActions lists what the server can do at the selection, fixes for
// the diagnostics there first; Enter does the chosen one.
func (a *App) codeActions() {
	cl := a.lspClient()
	if cl == nil {
		return
	}
	a.syncLSP()
	r := a.sel.Primary()
	lo, hi := min(r.Anchor, r.Head), max(r.Anchor, r.Head)
	if hi == lo {
		hi = min(lo+1, a.buf.Len())
	}
	rng := lsp.Range{Start: a.positionAt(cl, lo), End: a.positionAt(cl, hi)}
	var here []lsp.Diagnostic
	for _, d := range a.lsp.diags[absPath(a.path)] {
		if d.Range.Start.Line <= rng.End.Line && d.Range.End.Line >= rng.Start.Line {
			here = append(here, d)
		}
	}
	cl.CodeActions(a.path, rng, here, func(acts []lsp.CodeAction, err error) {
		switch {
		case err != nil:
			a.msg = message{text: err.Error(), err: true}
		case len(acts) == 0:
			a.msg = message{text: "no code actions here"}
		default:
			titles := make([]string, len(acts))
			for i, act := range acts {
				titles[i] = act.Title
			}
			a.picker = picker.NewList(titles)
			a.hooks.onPick = func(title string) bool {
				if i := slices.Index(titles, title); i >= 0 {
					a.runAction(cl, acts[i])
				}
				return false
			}
		}
	})
}

// runAction does a code action: resolves it if the server left its edit
// for later, applies its edits, then runs its command.
func (a *App) runAction(cl *lsp.Client, act lsp.CodeAction) {
	if act.NeedsLazy {
		cl.Resolve(act, func(got lsp.CodeAction, err error) {
			if err != nil {
				a.msg = message{text: err.Error(), err: true}
				return
			}
			got.NeedsLazy = false
			a.runAction(cl, got)
		})
		return
	}
	if len(act.Edits) > 0 {
		a.applyEdits(cl.Encoding(), act.Edits)
	}
	if act.Command != "" {
		cl.ExecuteCommand(act.Command, act.Args, func(err error) {
			if err != nil {
				a.msg = message{text: err.Error(), err: true}
			}
		})
	}
}

// ---- the symbol's other places, marked in the text ----

// occurrenceState is what was asked for and what came.
type occurrenceState struct {
	buf    any
	ver    int
	cursor int
	spans  [][2]int
	asked  bool
}

// refreshOccurrences asks where else the symbol under the cursor is when
// the cursor or the text has moved since the last answer.
func (a *App) refreshOccurrences() {
	o := &a.occ
	cl := a.lsp.client
	if !a.cfg.Editor.LSP.HighlightReferences || cl == nil || a.lsp.buf != a.buf || a.mode != mode.Normal || !cl.CanHighlight() {
		o.spans = nil
		o.asked = false
		return
	}
	cursor := a.sel.Primary().Cursor(a.buf)
	if o.asked && o.buf == any(a.buf) && o.ver == a.buf.Version() && o.cursor == cursor {
		return
	}
	// off a word nothing is marked
	if src := a.buf.Bytes(); cursor >= len(src) || !isWordByte(src[cursor]) {
		o.spans, o.asked, o.buf, o.ver, o.cursor = nil, true, a.buf, a.buf.Version(), cursor
		return
	}
	buf, ver := a.buf, a.buf.Version()
	o.asked, o.buf, o.ver, o.cursor = true, buf, ver, cursor
	cl.DocumentHighlight(a.path, a.positionAt(cl, cursor), func(hs []lsp.Highlight, err error) {
		if a.buf != buf || a.buf.Version() != ver || err != nil {
			return
		}
		src := a.buf.Bytes()
		enc := cl.Encoding()
		spans := make([][2]int, 0, len(hs))
		for _, h := range hs {
			spans = append(spans, [2]int{offsetIn(src, h.Range.Start, enc), offsetIn(src, h.Range.End, enc)})
		}
		// a symbol that occurs only here has nothing to point at
		if len(spans) < 2 {
			spans = nil
		}
		a.occ.spans = spans
	})
}
