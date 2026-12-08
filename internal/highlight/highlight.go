// Package highlight turns source text into scopes with tree-sitter: a
// grammar parses it, Helix's highlight queries name the parts, and the
// result is a scope per byte for the renderer to look up in a theme.
package highlight

import (
	"bytes"
	"context"
	"embed"
	"regexp"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/bash"
	"github.com/smacker/go-tree-sitter/c"
	"github.com/smacker/go-tree-sitter/cpp"
	"github.com/smacker/go-tree-sitter/css"
	"github.com/smacker/go-tree-sitter/golang"
	"github.com/smacker/go-tree-sitter/html"
	"github.com/smacker/go-tree-sitter/javascript"
	"github.com/smacker/go-tree-sitter/lua"
	"github.com/smacker/go-tree-sitter/python"
	"github.com/smacker/go-tree-sitter/rust"
	"github.com/smacker/go-tree-sitter/toml"
	"github.com/smacker/go-tree-sitter/typescript/typescript"
	"github.com/smacker/go-tree-sitter/yaml"

	"github.com/ykoloch/kobza/internal/highlight/nasm"
)

// all: embeds the "_javascript" folders too
//
//go:embed all:queries
var queryFS embed.FS

// grammars by the language id lang.Detect gives, which is Helix's.
var grammars = map[string]func() *sitter.Language{
	"go":         golang.GetLanguage,
	"c":          c.GetLanguage,
	"cpp":        cpp.GetLanguage,
	"python":     python.GetLanguage,
	"javascript": javascript.GetLanguage,
	"typescript": typescript.GetLanguage,
	"html":       html.GetLanguage,
	"css":        css.GetLanguage,
	"bash":       bash.GetLanguage,
	"rust":       rust.GetLanguage,
	"lua":        lua.GetLanguage,
	"toml":       toml.GetLanguage,
	"yaml":       yaml.GetLanguage,
	"nasm":       nasm.GetLanguage,
}

// MaxSize is the biggest text worth a syntax tree: the first parse takes
// about a second per 3 MB, and the editor waits for it. Bigger texts are
// shown plain, like Helix does for its long lines.
const MaxSize = 2 << 20

// Supported reports whether there is a grammar for language id lang.
func Supported(lang string) bool {
	_, ok := grammars[lang]
	return ok
}

// Highlighter parses text of one language and names its parts. Not safe
// for concurrent use: it owns a parser.
type Highlighter struct {
	parser *sitter.Parser
	query  *sitter.Query
	preds  [][]predicate // per pattern, parsed once
	regex  map[string]*regexp.Regexp
	// the textobjects query, compiled on first use
	lang        *sitter.Language
	name        string
	objects     *sitter.Query
	objPreds    [][]predicate
	objectsDone bool
}

// New builds a highlighter for language id lang; false when the language
// has no grammar, or its queries can't be used at all.
func New(lang string) (*Highlighter, bool) {
	get, ok := grammars[lang]
	if !ok {
		return nil, false
	}
	l := get()
	src, err := querySource(lang, map[string]bool{})
	if err != nil {
		return nil, false
	}
	q := compile(l, stripLocals(src))
	if q == nil {
		return nil, false
	}
	p := sitter.NewParser()
	p.SetLanguage(l)
	h := &Highlighter{parser: p, query: q, regex: map[string]*regexp.Regexp{}, lang: l, name: lang}
	for i := range q.PatternCount() {
		h.preds = append(h.preds, parsePredicates(q, i))
	}
	return h, true
}

var cache = map[string]*Highlighter{}

// Cached is New, once per language: building one compiles the queries, so
// the editor and the picker's preview share the highlighters. Single
// threaded, like the UI; callers must not Close what they get.
func Cached(lang string) (*Highlighter, bool) {
	if h, ok := cache[lang]; ok {
		return h, h != nil
	}
	h, _ := New(lang)
	cache[lang] = h
	return h, h != nil
}

// Close frees the parser and the query, which live outside Go's memory.
func (h *Highlighter) Close() {
	h.parser.Close()
	h.query.Close()
	if h.objects != nil {
		h.objects.Close()
	}
}

// Spans is the scope of every byte of a text: Scope(i) is the capture
// name, like "keyword.control" or "string", or "" for plain text.
//
// A Session's Spans are lazy: they name a chunk of the text only when
// Scope asks for a byte in it, so what is drawn is all that is paid for.
type Spans struct {
	names []string
	ids   []uint16 // per byte: 0 is none, else index+1 into names
	lazy  *lazySpans
}

// Scope is the scope of the byte at off, "" outside the text or where
// nothing was captured.
func (s Spans) Scope(off int) string {
	if s.lazy != nil {
		return s.lazy.scope(off)
	}
	if off < 0 || off >= len(s.ids) || s.ids[off] == 0 {
		return ""
	}
	return s.names[s.ids[off]-1]
}

// Len is the length of the text the spans are for.
func (s Spans) Len() int {
	if s.lazy != nil {
		return s.lazy.length()
	}
	return len(s.ids)
}

const (
	chunkSize = 8 << 10 // bytes named per query
	maxChunks = 128     // kept per text version; more are dropped
)

type chunk struct {
	names []string
	ids   []uint16 // per byte of the chunk, as in Spans
}

// lazySpans names the text of one syntax tree chunk by chunk. It dies with
// its tree: after that it knows nothing.
type lazySpans struct {
	h      *Highlighter
	tree   *sitter.Tree
	src    []byte
	chunks map[int]chunk
	dead   bool
}

func (l *lazySpans) length() int {
	if l.dead {
		return 0
	}
	return len(l.src)
}

func (l *lazySpans) scope(off int) string {
	if l.dead || off < 0 || off >= len(l.src) {
		return ""
	}
	i := off / chunkSize
	c, ok := l.chunks[i]
	if !ok {
		if len(l.chunks) >= maxChunks {
			clear(l.chunks)
		}
		from := i * chunkSize
		names, ids := l.h.spansIn(l.tree, l.src, from, min(from+chunkSize, len(l.src)))
		c = chunk{names, ids}
		l.chunks[i] = c
	}
	id := c.ids[off-i*chunkSize]
	if id == 0 {
		return ""
	}
	return c.names[id-1]
}

type capture struct {
	pattern    uint16
	start, end int
	name       uint16
}

// Highlight parses src and names its parts. Where captures overlap, the
// one from the later pattern in the query wins, as in Helix.
func (h *Highlighter) Highlight(src []byte) Spans {
	tree, err := h.parser.ParseCtx(context.Background(), nil, src)
	if err != nil || tree == nil {
		return Spans{}
	}
	defer tree.Close()
	return h.spans(tree, src)
}

// Session is a Highlighter for one document that changes: it keeps the
// last syntax tree and reparses only what an edit touched.
type Session struct {
	h    *Highlighter
	tree *sitter.Tree
	src  []byte
	lazy *lazySpans
}

// Session starts one for a document; Close it when done.
func (h *Highlighter) Session() *Session { return &Session{h: h} }

// Close frees the tree. Spans taken before are empty from now on.
func (s *Session) Close() {
	if s.lazy != nil {
		s.lazy.dead = true
		s.lazy = nil
	}
	if s.tree != nil {
		s.tree.Close()
		s.tree = nil
	}
}

// Parse makes the session's tree the tree of the document's next text.
// What differs from the last text is taken for one edit, from the first
// byte that changed to the last: tree-sitter then reuses every subtree
// outside. False, with no tree, if parsing failed. Spans taken before
// are empty from now on: take them again.
func (s *Session) Parse(src []byte) bool {
	if s.tree != nil {
		s.tree.Edit(diff(s.src, src))
	}
	tree, err := s.h.parser.ParseCtx(context.Background(), s.tree, src)
	if err != nil || tree == nil {
		s.Close()
		return false
	}
	old := s.tree
	s.tree, s.src = tree, src
	if s.lazy != nil {
		s.lazy.dead = true
	}
	s.lazy = &lazySpans{h: s.h, tree: tree, src: src, chunks: map[int]chunk{}}
	if old != nil {
		old.Close()
	}
	return true
}

// Spans names the parts of the parsed text, as far as they are asked for.
// Zero before the first successful Parse.
func (s *Session) Spans() Spans {
	if s.lazy == nil {
		return Spans{}
	}
	return Spans{lazy: s.lazy}
}

// Highlight is Parse of the document's next text, then its Spans.
func (s *Session) Highlight(src []byte) Spans {
	if !s.Parse(src) {
		return Spans{}
	}
	return s.Spans()
}

// diff is the one edit that turns old into next: what is left after
// cutting the text they share at the start and at the end.
func diff(old, next []byte) sitter.EditInput {
	n := min(len(old), len(next))
	start := commonPrefix(old[:n], next[:n])
	tail := commonSuffix(old[start:], next[start:])
	return sitter.EditInput{
		StartIndex:  uint32(start),
		OldEndIndex: uint32(len(old) - tail),
		NewEndIndex: uint32(len(next) - tail),
		StartPoint:  point(old, start),
		OldEndPoint: point(old, len(old)-tail),
		NewEndPoint: point(next, len(next)-tail),
	}
}

const block = 4096

// commonPrefix is how many bytes a and b share at the start, compared a
// block at a time: most of a big file is the same before and after an edit.
func commonPrefix(a, b []byte) int {
	n := min(len(a), len(b))
	i := 0
	for i+block <= n && bytes.Equal(a[i:i+block], b[i:i+block]) {
		i += block
	}
	for i < n && a[i] == b[i] {
		i++
	}
	return i
}

// commonSuffix is commonPrefix from the end.
func commonSuffix(a, b []byte) int {
	n := min(len(a), len(b))
	i := 0
	for i+block <= n && bytes.Equal(a[len(a)-i-block:len(a)-i], b[len(b)-i-block:len(b)-i]) {
		i += block
	}
	for i < n && a[len(a)-1-i] == b[len(b)-1-i] {
		i++
	}
	return i
}

// point is the row and the byte column of offset off in src.
func point(src []byte, off int) sitter.Point {
	row := bytes.Count(src[:off], []byte{'\n'})
	return sitter.Point{Row: uint32(row), Column: uint32(off - (bytes.LastIndexByte(src[:off], '\n') + 1))}
}

// spans names the parts of the parsed src.
func (h *Highlighter) spans(tree *sitter.Tree, src []byte) Spans {
	names, ids := h.spansIn(tree, src, 0, len(src))
	return Spans{names: names, ids: ids}
}

// spansIn names the bytes [from, to) of the parsed src: ids[i] is the
// scope of byte from+i, as in Spans.
func (h *Highlighter) spansIn(tree *sitter.Tree, src []byte, from, to int) ([]string, []uint16) {
	qc := sitter.NewQueryCursor()
	defer qc.Close()
	qc.Exec(h.query, tree.RootNode())
	if from > 0 || to < len(src) {
		// only the matches that touch the range: the rest of a big file is not read
		qc.SetPointRange(point(src, from), point(src, to))
	}

	var names []string
	nameID := map[string]uint16{}
	var caps []capture
	for {
		m, ok := qc.NextMatch()
		if !ok {
			break
		}
		if !h.holds(m, src) {
			continue
		}
		for _, c := range m.Captures {
			name := h.query.CaptureNameForId(c.Index)
			// a capture that isn't a scope: Helix's helpers like @local.*
			if strings.HasPrefix(name, "_") || strings.HasPrefix(name, "local.") {
				continue
			}
			id, seen := nameID[name]
			if !seen {
				names = append(names, name)
				id = uint16(len(names))
				nameID[name] = id
			}
			caps = append(caps, capture{m.PatternIndex, int(c.Node.StartByte()), int(c.Node.EndByte()), id})
		}
	}
	// the later pattern wins, and the later match among equal patterns: the
	// order a stable sort by pattern would paint in, without sorting
	ids := make([]uint16, to-from)
	won := make([]uint16, to-from) // the pattern that painted each byte
	for _, c := range caps {
		for i := max(c.start, from); i < min(c.end, to); i++ {
			if c.pattern >= won[i-from] {
				ids[i-from], won[i-from] = c.name, c.pattern
			}
		}
	}
	return names, ids
}
