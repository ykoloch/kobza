package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/lsp"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
)

// refreshSymbols asks the server for the file's symbols once the text has
// changed and typing has stopped (Normal mode): the breadcrumb reads them.
func (a *App) refreshSymbols() {
	s := &a.lsp
	cl := s.client
	if cl == nil || s.buf != a.buf || a.mode != mode.Normal || s.symWaiting {
		return
	}
	if s.symBuf == a.buf && s.symVer == a.buf.Version() {
		return
	}
	buf, ver := a.buf, a.buf.Version()
	s.symWaiting = true
	cl.DocumentSymbols(a.path, func(syms []lsp.Symbol, err error) {
		s.symWaiting = false
		if errors.Is(err, lsp.ErrStarting) {
			return // asked too early: the next frame asks again
		}
		if err == nil && s.buf == buf {
			s.symbols = syms
		}
		// asked for this version either way: no retry loop on a server without them
		s.symBuf, s.symVer = buf, ver
	})
}

// breadcrumb names the functions and types the cursor is inside, outermost
// first, joined with › ; "" outside any or without a server.
func (a *App) breadcrumb() string {
	cl := a.lsp.client
	if cl == nil || a.lsp.symBuf != a.buf {
		// no server (or no answer yet): the syntax tree knows the scopes too
		if a.syn.session != nil {
			return strings.Join(a.syn.session.Scopes(a.sel.Primary().Cursor(a.buf)), " › ")
		}
		return ""
	}
	pos := a.cursorPosition(cl)
	var names []string
	for level := a.lsp.symbols; ; {
		i := slices.IndexFunc(level, func(s lsp.Symbol) bool { return s.Scopes() && contains(s.Range, pos) })
		if i < 0 {
			break
		}
		names = append(names, level[i].Name)
		level = level[i].Children
	}
	return strings.Join(names, " › ")
}

func contains(r lsp.Range, p lsp.Position) bool {
	after := func(a, b lsp.Position) bool { return a.Line > b.Line || a.Line == b.Line && a.Character >= b.Character }
	return after(p, r.Start) && !after(p, r.End)
}

// diagSpans are the buffer's diagnostics as byte ranges, for underlining.
func (a *App) diagSpans() []render.Diag { return a.diagSpansFor(a.buf, a.path) }

// diagSpansFor is the diagnostics of the file at path, held in buf. Only a
// server already running is asked its encoding: drawing a window starts
// none.
func (a *App) diagSpansFor(buf *text.Buffer, path string) []render.Diag {
	ds := a.lsp.diags[absPath(path)]
	cl := a.lsp.clients[lang.Detect(path).Name]
	if buf == a.buf && a.lsp.client != nil {
		cl = a.lsp.client
	}
	if len(ds) == 0 || cl == nil {
		return nil
	}
	enc := cl.Encoding()
	out := make([]render.Diag, 0, len(ds))
	for _, d := range ds {
		start, end := bufOffset(buf, d.Range.Start, enc), bufOffset(buf, d.Range.End, enc)
		out = append(out, render.Diag{Start: start, End: max(end, start+1), Severity: max(int(d.Severity), 1), Message: d.Message, Tags: d.Tags})
	}
	return out
}

var kindNames = map[int]string{
	lsp.KindModule: "module", lsp.KindNamespace: "namespace", lsp.KindPackage: "package",
	lsp.KindClass: "class", lsp.KindMethod: "method", 7: "property", 8: "field",
	lsp.KindConstructor: "constructor", lsp.KindEnum: "enum", lsp.KindInterface: "interface",
	lsp.KindFunction: "function", 13: "variable", 14: "constant", 15: "string", 22: "enum member",
	lsp.KindStruct: "struct", 25: "operator", 26: "type parameter",
}

// kindScopes colors a symbol picker's first column like the same thing in
// code: a function as a function, a type as a type.
var kindScopes = map[string]string{
	"module": "namespace", "namespace": "namespace", "package": "namespace",
	"class": "type", "struct": "type", "interface": "type", "enum": "type", "type parameter": "type",
	"method": "function", "function": "function", "constructor": "function",
	"property": "variable.other.member", "field": "variable.other.member", "variable": "variable",
	"constant": "constant", "enum member": "constant", "string": "string", "operator": "operator",
}

func kindName(k int) string {
	if n, ok := kindNames[k]; ok {
		return n
	}
	return "symbol"
}

// symbolPicker lists the file's symbols, nested ones indented; Enter jumps.
func (a *App) symbolPicker() {
	cl := a.lspClient()
	if cl == nil {
		return
	}
	cl.DocumentSymbols(a.path, func(syms []lsp.Symbol, err error) {
		if err != nil {
			a.msg = message{text: err.Error(), err: true}
			return
		}
		var flat []lsp.Symbol
		var depths []int
		var walk func([]lsp.Symbol, int)
		walk = func(list []lsp.Symbol, d int) {
			for _, s := range list {
				flat, depths = append(flat, s), append(depths, d)
				for i := range s.Children {
					if s.Children[i].Container == "" {
						s.Children[i].Container = s.Name
					}
				}
				walk(s.Children, d+1)
			}
		}
		walk(syms, 0)
		_ = depths
		a.showSymbols(cl.Encoding(), flat, nil, true)
	})
}

// workspaceSymbolPicker is a picker whose list is the project's symbols
// matching what is typed: every change of the query asks the server.
func (a *App) workspaceSymbolPicker() {
	cl := a.lspClient()
	if cl == nil {
		return
	}
	enc := cl.Encoding()
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	byItem := map[string]lsp.Location{}
	p := picker.NewDynamic(func(item string) picker.Preview {
		l := byItem[item]
		path, ok := lsp.Path(l.URI)
		if !ok {
			return picker.Preview{Note: "<not a file>"}
		}
		return picker.TextPreview(path, a.contentOf(path), l.Range.Start.Line)
	})
	a.picker = p
	p.Tint = picker.FirstColumn(kindScopes)
	query := func(q string) {
		cl.WorkspaceSymbols(q, func(syms []lsp.Symbol, err error) {
			// the answer to an older query, or to a picker that is gone
			if err != nil || a.picker != p || p.Query() != q {
				return
			}
			rows := make([][]string, len(syms))
			for i, s := range syms {
				path, _ := lsp.Path(s.URI)
				rows[i] = []string{kindName(s.Kind), s.Name, s.Container, fmt.Sprintf("%s:%d", displayPath(path, cwd, home), s.Range.Start.Line+1)}
			}
			head, items := picker.Table([]string{"kind", "name", "container", "path"}, rows)
			byItem = map[string]lsp.Location{}
			for i, s := range syms {
				byItem[items[i]] = symbolPlace(s)
			}
			p.Header = head
			p.SetItems(items)
		})
	}
	a.hooks.onQuery = query
	a.hooks.onPick = func(item string) bool {
		a.jumpTo(enc, byItem[item])
		return false
	}
	query("")
}

// showSymbols is the picker over a file's symbols: a table of kind, name
// and container; inFile drops the path column nobody needs there.
func (a *App) showSymbols(enc lsp.Encoding, syms []lsp.Symbol, _ []int, inFile bool) {
	if len(syms) == 0 {
		a.msg = message{text: "no symbols"}
		return
	}
	rows := make([][]string, len(syms))
	for i, s := range syms {
		rows[i] = []string{kindName(s.Kind), s.Name, s.Container}
	}
	head, items := picker.Table([]string{"kind", "name", "container"}, rows)
	places := make([]place, len(syms))
	for i, s := range syms {
		places[i] = place{items[i], symbolPlace(s)}
	}
	a.placeTable(enc, head, places)
	a.picker.Tint = picker.FirstColumn(kindScopes)
}

// workspaceDiagnostics lists every diagnostic the servers published,
// worst first.
func (a *App) workspaceDiagnostics() {
	cl := a.lspClient()
	type entry struct {
		path string
		d    lsp.Diagnostic
	}
	var all []entry
	for path, ds := range a.lsp.diags {
		for _, d := range ds {
			all = append(all, entry{path, d})
		}
	}
	if cl == nil {
		return
	}
	if len(all) == 0 {
		a.msg = message{text: "no diagnostics"}
		return
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].d.Severity != all[j].d.Severity {
			return all[i].d.Severity < all[j].d.Severity
		}
		if all[i].path != all[j].path {
			return all[i].path < all[j].path
		}
		return all[i].d.Range.Start.Line < all[j].d.Range.Start.Line
	})
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	rows := make([][]string, len(all))
	for i, e := range all {
		msg, _, _ := strings.Cut(e.d.Message, "\n")
		rows[i] = []string{severityName(e.d.Severity), e.d.Source, msg, fmt.Sprintf("%s:%d", displayPath(e.path, cwd, home), e.d.Range.Start.Line+1)}
	}
	head, items := picker.Table([]string{"severity", "source", "message", "path"}, rows)
	places := make([]place, len(all))
	for i, e := range all {
		places[i] = place{items[i], lsp.Location{URI: lsp.URI(e.path), Range: e.d.Range}}
	}
	a.placeTable(cl.Encoding(), head, places)
	a.picker.Tint = picker.FirstColumn(severityScopes)
}

// wordAtCursor is the identifier under the primary cursor.
func (a *App) wordAtCursor() string {
	src := a.buf.Bytes()
	at := a.sel.Primary().Cursor(a.buf)
	start, end := at, at
	for start > 0 && isWordByte(src[start-1]) {
		start--
	}
	for end < len(src) && isWordByte(src[end]) {
		end++
	}
	return string(src[start:end])
}

func isWordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= 0x80
}

// rename reads a new name for the symbol under the cursor, the old one
// there to edit, and has the server rename it everywhere. A server that
// can say where a rename is possible is asked first.
func (a *App) rename() {
	cl := a.lspClient()
	if cl == nil {
		return
	}
	pos := a.cursorPosition(cl)
	buf := a.buf
	cl.PrepareRename(a.path, pos, func(r *lsp.Range, placeholder string, supported bool, err error) {
		if a.buf != buf {
			return
		}
		old := a.wordAtCursor()
		switch {
		case err != nil || supported && r == nil:
			a.msg = message{text: "can't rename here", err: true}
			return
		case placeholder != "":
			old = placeholder
		case r != nil:
			src := a.buf.Bytes()
			old = string(src[offsetIn(src, r.Start, cl.Encoding()):offsetIn(src, r.End, cl.Encoding())])
		}
		a.openTextPrompt("rename:", func(name string) {
			if name == "" || name == old {
				return
			}
			cl.Rename(a.path, pos, name, func(edits map[string][]lsp.TextEdit, err error) {
				switch {
				case err != nil:
					a.msg = message{text: err.Error(), err: true}
				case len(edits) == 0:
					a.msg = message{text: "nothing to rename", err: true}
				default:
					a.applyEdits(cl.Encoding(), edits)
				}
			})
		})
		a.cmdline = old
	})
}

// byteEdit is an edit in bytes.
type byteEdit struct {
	start, end int
	text       string
}

// resolveEdits turns protocol edits into byte spans over content, the
// last one in the text first: applied in that order none moves another.
func resolveEdits(content []byte, edits []lsp.TextEdit, enc lsp.Encoding) []byteEdit {
	out := make([]byteEdit, len(edits))
	for i, e := range edits {
		out[i] = byteEdit{offsetIn(content, e.Range.Start, enc), offsetIn(content, e.Range.End, enc), e.NewText}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].start > out[j].start })
	return out
}

// applyEdits makes a server's edits of several files: open buffers are
// edited (and can be undone), other files are rewritten on disk. The
// buffer the user was in is current again after.
func (a *App) applyEdits(enc lsp.Encoding, edits map[string][]lsp.TextEdit) {
	a.stash()
	home := a.cur
	n, files := 0, 0
	uris := make([]string, 0, len(edits))
	for uri := range edits {
		uris = append(uris, uri)
	}
	sort.Strings(uris)
	for _, uri := range uris {
		path, ok := lsp.Path(uri)
		if !ok {
			continue
		}
		spans := resolveEdits(a.contentOf(path), edits[uri], enc)
		if i := a.docIndex(path); i >= 0 {
			a.switchTo(i)
			a.checkpoint()
			a.applySpans(spans)
		} else {
			content, err := os.ReadFile(path)
			if err != nil {
				a.msg = message{text: err.Error(), err: true}
				continue
			}
			for _, s := range spans {
				content = append(content[:s.start], append([]byte(s.text), content[s.end:]...)...)
			}
			if err := os.WriteFile(filepath.Clean(path), content, 0o644); err != nil {
				a.msg = message{text: err.Error(), err: true}
				continue
			}
		}
		n += len(spans)
		files++
	}
	a.switchTo(home)
	a.msg = message{text: fmt.Sprintf("%d edits in %d files", n, files)}
}

// gotoDiagnostic selects the next diagnostic after the cursor, or the
// last one before it, wrapping round.
func (a *App) gotoDiagnostic(forward bool) {
	spans := a.diagSpans()
	if len(spans) == 0 {
		a.msg = message{text: "no diagnostics"}
		return
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].Start < spans[j].Start })
	at := a.sel.Primary().Cursor(a.buf)
	if !forward {
		at = a.sel.Primary().From()
	}
	pick := spans[0]
	if !forward {
		pick = spans[len(spans)-1]
	}
	for i, d := range spans {
		if forward && d.Start > at {
			pick = d
			break
		}
		if !forward && d.Start < at {
			pick = spans[i]
		}
	}
	a.pushJump()
	a.sel = text.Single(text.Range{Anchor: pick.Start, Head: min(pick.End, a.buf.Len())})
}

// symbolPlace is where to go for a symbol: its name, if the server says
// where that is, else its whole range.
func symbolPlace(s lsp.Symbol) lsp.Location {
	if s.Selection != (lsp.Range{}) {
		return lsp.Location{URI: s.URI, Range: s.Selection}
	}
	return lsp.Location{URI: s.URI, Range: s.Range}
}

// applySpans makes byte edits, last first, in the current buffer and
// keeps the selection inside the text.
func (a *App) applySpans(spans []byteEdit) {
	for _, s := range spans {
		a.buf.Delete(s.start, s.end)
		a.buf.Insert(s.start, []byte(s.text))
	}
	a.sel = a.sel.Transform(func(r text.Range) text.Range {
		return text.Range{Anchor: a.clampToRune(r.Anchor), Head: a.clampToRune(r.Head)}
	})
}
