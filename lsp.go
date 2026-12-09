package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/lsp"
	"github.com/ykoloch/kobza/internal/markdown"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/text"
)

// lspState is the language servers the editor talks to and what the
// buffer's document looks like to them.
type lspState struct {
	clients map[string]*lsp.Client // by language; nil: none installed or it failed
	diags   map[string][]lsp.Diagnostic

	// the document the server was last told about
	buf    *text.Buffer
	path   string
	ver    int
	client *lsp.Client

	// the document's symbols, for the breadcrumb; symVer is the version
	// they were asked for
	symbols    []lsp.Symbol
	symBuf     *text.Buffer
	symVer     int
	symWaiting bool

	// completion requests: the number of the last, and of the last whose
	// answer was shown, to drop answers that came late
	complReq, complShown int
}

// post runs f on the UI goroutine: the server's answers arrive on others.
func (a *App) post(f func()) {
	if a.scr != nil {
		_ = a.scr.PostEvent(tcell.NewEventInterrupt(f))
	}
}

// clientFor is the server for language name, started on first use; nil if
// there is none.
func (a *App) clientFor(name string) *lsp.Client {
	if cl, tried := a.lsp.clients[name]; tried {
		return cl
	}
	if a.lsp.clients == nil {
		a.lsp.clients = map[string]*lsp.Client{}
		a.lsp.diags = map[string][]lsp.Diagnostic{}
	}
	var cl *lsp.Client
	if argv, ok := lsp.Command(name); ok {
		cl, _ = lsp.StartWith(argv, a.root(), a.post, lsp.SettingsFor(name, a.cfg.Editor.LSP.DisplayInlayHints))
	}
	if cl != nil {
		cl.OnApplyEdit = func(edits map[string][]lsp.TextEdit) { a.applyEdits(cl.Encoding(), edits) }
		cl.OnDiagnostics = func(path string, ds []lsp.Diagnostic) {
			a.lsp.diags[absPath(path)] = ds
		}
	}
	a.lsp.clients[name] = cl
	return cl
}

func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// maxLSPSize is the biggest buffer worth a language server.
const maxLSPSize = 8 << 20

// syncLSP keeps the server's copy of the buffer current: it opens the
// document when the buffer or file changes, and sends the text after
// every edit.
func (a *App) syncLSP() {
	s := &a.lsp
	if a.path == "" {
		return
	}
	var cl *lsp.Client
	// every edit sends the whole text, and a server chokes on a text this big
	if a.buf.Len() <= maxLSPSize {
		cl = a.clientFor(lang.Detect(a.path).Name)
	}
	if s.client == cl && s.buf == a.buf && s.path == a.path {
		if cl != nil && s.ver != a.buf.Version() {
			s.ver = a.buf.Version()
			cl.Change(a.path, a.buf.Bytes())
		}
		return
	}
	if s.client != nil {
		s.client.Close(s.path)
	}
	s.client, s.buf, s.path, s.ver = cl, a.buf, a.path, a.buf.Version()
	if cl != nil {
		cl.Open(a.path, lsp.LanguageID(lang.Detect(a.path).Name), a.buf.Bytes())
	}
}

// lspSaved tells the server the file was written.
func (a *App) lspSaved() {
	if a.lsp.client != nil && a.lsp.path == a.path {
		a.lsp.client.Save(a.path)
	}
}

// shutdownLSP stops every server.
func (a *App) shutdownLSP() {
	for _, cl := range a.lsp.clients {
		if cl != nil {
			cl.Shutdown()
		}
	}
}

// signs is the gutter marks of the buffer's diagnostics: the worst
// severity on each line.
func (a *App) signs() map[int]int { return a.signsFor(a.path) }

// signsFor is the same for the file at path, which a window that is not
// the active one may show.
func (a *App) signsFor(path string) map[int]int {
	ds := a.lsp.diags[absPath(path)]
	if len(ds) == 0 {
		return nil
	}
	out := map[int]int{}
	for _, d := range ds {
		sev := max(int(d.Severity), 1)
		if old, ok := out[d.Range.Start.Line]; !ok || sev < old {
			out[d.Range.Start.Line] = sev
		}
	}
	return out
}

// diagnosticAtCursor is the message of the diagnostic on the cursor's line.
func (a *App) diagnosticAtCursor() (message, bool) {
	line, _ := a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
	for _, d := range a.lsp.diags[absPath(a.path)] {
		if d.Range.Start.Line == line {
			text, _, _ := strings.Cut(d.Message, "\n")
			return message{text: text, err: d.Severity <= lsp.SeverityError}, true
		}
	}
	return message{}, false
}

// lspClient is the server of the buffer's file, or says there is none.
func (a *App) lspClient() *lsp.Client {
	if a.lsp.client == nil || a.lsp.buf != a.buf {
		a.msg = message{text: "no language server for this file", err: true}
		return nil
	}
	return a.lsp.client
}

// cursorPosition is the primary cursor as the server wants it.
func (a *App) cursorPosition(cl *lsp.Client) lsp.Position {
	line, col := a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
	return lsp.Position{Line: line, Character: cl.Encoding().ToCharacter(a.buf.Line(line), col)}
}

// gotoLSP asks the server where the symbol under the cursor is.
func (a *App) gotoLSP(kind lsp.Kind) {
	cl := a.lspClient()
	if cl == nil {
		return
	}
	cl.Goto(kind, a.path, a.cursorPosition(cl), func(locs []lsp.Location, err error) {
		switch {
		case err != nil:
			a.msg = message{text: err.Error(), err: true}
		case len(locs) == 0:
			a.msg = message{text: "no " + string(kind) + " found", err: true}
		case len(locs) == 1:
			a.jumpTo(cl.Encoding(), locs[0])
		default:
			a.pickLocation(cl.Encoding(), locs)
		}
	})
}

// hover shows the documentation of the symbol under the cursor in a box
// at the cursor; the next key closes it.
func (a *App) hover() {
	cl := a.lspClient()
	if cl == nil {
		return
	}
	cl.Hover(a.path, a.cursorPosition(cl), func(s string, err error) {
		switch {
		case err != nil:
			a.msg = message{text: err.Error(), err: true}
		case s == "":
			a.msg = message{text: "no hover information"}
		default:
			a.hoverLines, a.hoverTop = markdown.Render(s, lang.Detect(a.path).Name, 76), 0
		}
	})
}

// diagnosticsPicker lists the buffer's diagnostics, worst first.
func (a *App) diagnosticsPicker() {
	cl := a.lspClient()
	if cl == nil {
		return
	}
	ds := append([]lsp.Diagnostic(nil), a.lsp.diags[absPath(a.path)]...)
	if len(ds) == 0 {
		a.msg = message{text: "no diagnostics"}
		return
	}
	sort.SliceStable(ds, func(i, j int) bool { return ds[i].Severity < ds[j].Severity })
	rows := make([][]string, len(ds))
	for i, d := range ds {
		msg, _, _ := strings.Cut(d.Message, "\n")
		rows[i] = []string{severityName(d.Severity), d.Source, msg, fmt.Sprintf("%d:%d", d.Range.Start.Line+1, d.Range.Start.Character+1)}
	}
	head, items := picker.Table([]string{"severity", "source", "message", "line"}, rows)
	places := make([]place, len(ds))
	for i, d := range ds {
		places[i] = place{items[i], lsp.Location{URI: lsp.URI(a.path), Range: d.Range}}
	}
	a.placeTable(cl.Encoding(), head, places)
	a.picker.Tint = picker.FirstColumn(severityScopes)
}

// severityScopes colors a diagnostics picker's first column.
var severityScopes = map[string]string{"error": "error", "warning": "warning", "info": "info", "hint": "hint"}

func severityName(s lsp.Severity) string {
	return [...]string{"", "error", "warning", "info", "hint"}[min(max(int(s), 1), 4)]
}

// place is a line of a picker of places: what to show, and where it goes.
type place struct {
	label string
	loc   lsp.Location
}

// placePicker lists places in a picker with the file around the selected
// one on the right; Enter goes there.
func (a *App) placePicker(enc lsp.Encoding, places []place) {
	a.placeTable(enc, "", places)
}

// placeTable is placePicker whose labels are table rows under a header.
func (a *App) placeTable(enc lsp.Encoding, header string, places []place) {
	byItem := map[string]lsp.Location{}
	items := make([]string, 0, len(places))
	for _, p := range places {
		label := p.label
		if _, dup := byItem[label]; dup {
			label += fmt.Sprintf(":%d", p.loc.Range.Start.Character+1)
		}
		items = append(items, label)
		byItem[label] = p.loc
	}
	a.picker = picker.NewListPreview(items, func(item string) picker.Preview {
		l := byItem[item]
		path, ok := lsp.Path(l.URI)
		if !ok {
			return picker.Preview{Note: "<not a file>"}
		}
		return picker.TextPreview(path, a.contentOf(path), l.Range.Start.Line)
	})
	a.picker.Header = header
	a.hooks.onPick = func(item string) bool {
		a.jumpTo(enc, byItem[item])
		return false
	}
}

// pickLocation lists several places in a picker; Enter jumps to one.
func (a *App) pickLocation(enc lsp.Encoding, locs []lsp.Location) {
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	var places []place
	for _, l := range locs {
		path, ok := lsp.Path(l.URI)
		if !ok {
			continue
		}
		places = append(places, place{fmt.Sprintf("%s:%d", displayPath(path, cwd, home), l.Range.Start.Line+1), l})
	}
	a.placePicker(enc, places)
}

// contentOf is the text of the file at path, from the buffer if it is the
// one open there.
func (a *App) contentOf(path string) []byte {
	if absPath(path) == absPath(a.path) {
		return a.buf.Bytes()
	}
	content, _ := os.ReadFile(path)
	return content
}

// jumpTo puts the cursor at a place, opening its file first if it is
// another one (which refuses over unsaved changes).
func (a *App) jumpTo(enc lsp.Encoding, l lsp.Location) {
	a.pushJump()
	path, ok := lsp.Path(l.URI)
	if !ok {
		a.msg = message{text: "not a file: " + l.URI, err: true}
		return
	}
	if absPath(path) != absPath(a.path) {
		a.open(cwdRelative(path))
		if a.msg.err {
			return
		}
	}
	off := a.clampToRune(bufOffset(a.buf, l.Range.Start, enc))
	a.sel = text.Single(text.Range{Anchor: off, Head: off})
}

// offsetIn is the byte offset in content of a protocol position.
func offsetIn(content []byte, pos lsp.Position, enc lsp.Encoding) int {
	off := 0
	for range pos.Line {
		i := bytes.IndexByte(content[off:], '\n')
		if i < 0 {
			return len(content)
		}
		off += i + 1
	}
	end := len(content)
	if i := bytes.IndexByte(content[off:], '\n'); i >= 0 {
		end = off + i
	}
	return off + enc.ToColumn(content[off:end], pos.Character)
}

// bufOffset is offsetIn for a buffer: it reads the one line the position
// is on, where offsetIn needs the whole text copied out.
func bufOffset(buf *text.Buffer, pos lsp.Position, enc lsp.Encoding) int {
	if pos.Line >= buf.LineCount() {
		return buf.Len()
	}
	return buf.Offset(pos.Line, enc.ToColumn(buf.Line(pos.Line), pos.Character))
}

func lineStart(content []byte, off int) int {
	return bytes.LastIndexByte(content[:min(off, len(content))], '\n') + 1
}

// lineAt is the text of the line holding off.
func lineAt(content []byte, off int) string {
	start := lineStart(content, off)
	end := len(content)
	if i := bytes.IndexByte(content[start:], '\n'); i >= 0 {
		end = start + i
	}
	return string(content[start:end])
}
