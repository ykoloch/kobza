// Package highlight turns source text into scopes with tree-sitter: a
// grammar parses it, Helix's highlight queries name the parts, and the
// result is a scope per byte for the renderer to look up in a theme.
package highlight

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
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
type Spans struct {
	names []string
	ids   []uint16 // per byte: 0 is none, else index+1 into names
}

// Scope is the scope of the byte at off, "" outside the text or where
// nothing was captured.
func (s Spans) Scope(off int) string {
	if off < 0 || off >= len(s.ids) || s.ids[off] == 0 {
		return ""
	}
	return s.names[s.ids[off]-1]
}

// Len is the length of the text the spans are for.
func (s Spans) Len() int { return len(s.ids) }

type capture struct {
	pattern    uint16
	start, end int
	name       uint16
}

// Highlight parses src and names its parts. Where captures overlap, the
// one from the later pattern in the query wins, as in Helix.
func (h *Highlighter) Highlight(src []byte) Spans {
	tree := h.parser.Parse(nil, src)
	if tree == nil {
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
}

// Session starts one for a document; Close it when done.
func (h *Highlighter) Session() *Session { return &Session{h: h} }

// Close frees the tree.
func (s *Session) Close() {
	if s.tree != nil {
		s.tree.Close()
		s.tree = nil
	}
}

// Highlight is Highlighter.Highlight for the document's next text. What
// differs from the last text is taken for one edit, from the first byte
// that changed to the last: tree-sitter then reuses every subtree outside.
func (s *Session) Highlight(src []byte) Spans {
	if s.tree != nil {
		s.tree.Edit(diff(s.src, src))
	}
	tree := s.h.parser.Parse(s.tree, src)
	if tree == nil {
		s.Close()
		return Spans{}
	}
	if s.tree != nil {
		s.tree.Close()
	}
	s.tree, s.src = tree, src
	return s.h.spans(tree, src)
}

// diff is the one edit that turns old into next: what is left after
// cutting the text they share at the start and at the end.
func diff(old, next []byte) sitter.EditInput {
	start := 0
	for start < min(len(old), len(next)) && old[start] == next[start] {
		start++
	}
	tail := 0
	for tail < min(len(old), len(next))-start && old[len(old)-1-tail] == next[len(next)-1-tail] {
		tail++
	}
	return sitter.EditInput{
		StartIndex:  uint32(start),
		OldEndIndex: uint32(len(old) - tail),
		NewEndIndex: uint32(len(next) - tail),
		StartPoint:  point(old, start),
		OldEndPoint: point(old, len(old)-tail),
		NewEndPoint: point(next, len(next)-tail),
	}
}

// point is the row and the byte column of offset off in src.
func point(src []byte, off int) sitter.Point {
	row := bytes.Count(src[:off], []byte{'\n'})
	return sitter.Point{Row: uint32(row), Column: uint32(off - (bytes.LastIndexByte(src[:off], '\n') + 1))}
}

// spans names the parts of the parsed src.
func (h *Highlighter) spans(tree *sitter.Tree, src []byte) Spans {
	qc := sitter.NewQueryCursor()
	defer qc.Close()
	qc.Exec(h.query, tree.RootNode())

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
	sort.SliceStable(caps, func(i, j int) bool { return caps[i].pattern < caps[j].pattern })

	ids := make([]uint16, len(src))
	for _, c := range caps {
		for i := c.start; i < min(c.end, len(ids)); i++ {
			ids[i] = c.name
		}
	}
	return Spans{names: names, ids: ids}
}

// predicate is one (#op? args...) of a pattern; an arg is a capture name or a string.
type predicate struct {
	op   string
	args []arg
}

type arg struct {
	capture bool
	value   string
}

func parsePredicates(q *sitter.Query, pattern uint32) []predicate {
	var out []predicate
	for _, steps := range q.PredicatesForPattern(pattern) {
		if len(steps) == 0 {
			continue
		}
		p := predicate{op: q.StringValueForId(steps[0].ValueId)}
		for _, s := range steps[1:] {
			switch s.Type {
			case sitter.QueryPredicateStepTypeCapture:
				p.args = append(p.args, arg{true, q.CaptureNameForId(s.ValueId)})
			case sitter.QueryPredicateStepTypeString:
				p.args = append(p.args, arg{false, q.StringValueForId(s.ValueId)})
			}
		}
		out = append(out, p)
	}
	return out
}

// holds checks the match's predicates: eq?, not-eq?, match?, not-match?
// and any-of?; the ones that only steer Helix's other passes (set!,
// is-not? local, ...) count as true.
func (h *Highlighter) holds(m *sitter.QueryMatch, src []byte) bool {
	return h.holdsIn(h.query, h.preds, m, src)
}

// holdsIn is holds for any of the highlighter's queries.
func (h *Highlighter) holdsIn(q *sitter.Query, preds [][]predicate, m *sitter.QueryMatch, src []byte) bool {
	for _, p := range preds[m.PatternIndex] {
		if len(p.args) == 0 || !p.args[0].capture {
			continue
		}
		texts := h.texts(q, m, p.args[0].value, src)
		switch p.op {
		case "eq?", "not-eq?":
			want := false
			for _, t := range texts {
				other := p.args[len(p.args)-1]
				if other.capture {
					want = want || slices.Contains(h.texts(q, m, other.value, src), t)
				} else {
					want = want || t == other.value
				}
			}
			if want != (p.op == "eq?") {
				return false
			}
		case "match?", "not-match?":
			re := h.regexp(p.args[len(p.args)-1].value)
			ok := false
			for _, t := range texts {
				ok = ok || (re != nil && re.MatchString(t))
			}
			if ok != (p.op == "match?") {
				return false
			}
		case "any-of?":
			ok := false
			for _, t := range texts {
				for _, a := range p.args[1:] {
					ok = ok || t == a.value
				}
			}
			if !ok {
				return false
			}
		}
	}
	return true
}

// texts is the source text of every node the match captured under name.
func (h *Highlighter) texts(q *sitter.Query, m *sitter.QueryMatch, name string, src []byte) []string {
	var out []string
	for _, c := range m.Captures {
		if q.CaptureNameForId(c.Index) == name {
			out = append(out, string(src[c.Node.StartByte():c.Node.EndByte()]))
		}
	}
	return out
}

func (h *Highlighter) regexp(pattern string) *regexp.Regexp {
	re, seen := h.regex[pattern]
	if !seen {
		re, _ = regexp.Compile(pattern) // nil if it isn't RE2: never matches
		h.regex[pattern] = re
	}
	return re
}

// querySource is lang's highlights.scm with the queries it inherits in
// front: "; inherits: a,b" on a line of its own, parents first, so the
// language's own patterns take precedence.
func querySource(lang string, seen map[string]bool) (string, error) {
	return querySourceFile(lang, "highlights.scm", seen)
}

// querySourceFile is querySource for any of a language's query files.
func querySourceFile(lang, file string, seen map[string]bool) (string, error) {
	if seen[lang] {
		return "", nil
	}
	seen[lang] = true
	data, err := queryFS.ReadFile("queries/" + lang + "/" + file)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	for line := range strings.SplitSeq(string(data), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "; inherits:"); ok {
			for _, parent := range strings.Split(rest, ",") {
				src, err := querySourceFile(strings.TrimSpace(parent), file, seen)
				if err != nil {
					return "", fmt.Errorf("%s inherits %s: %w", lang, parent, err)
				}
				out.WriteString(src)
				out.WriteByte('\n')
			}
		}
	}
	out.Write(data)
	return out.String(), nil
}

// compile builds the query; Helix's queries are for newer grammars than
// the ones we link, so a pattern naming a node type that doesn't exist
// here is cut out, and the rest is kept. nil if nothing is left.
func compile(lang *sitter.Language, src string) *sitter.Query {
	text := []byte(src)
	for range 500 {
		q, err := sitter.NewQuery(text, lang)
		if err == nil {
			return q
		}
		off, ok := errorOffset(err, text)
		if !ok || !blank(text, off) {
			return nil
		}
	}
	return nil
}

var atLine = regexp.MustCompile(`at line (\d+)`)

// errorOffset is where in text the query error is: the offset it carries,
// or else the start of the line its message names.
func errorOffset(err error, text []byte) (int, bool) {
	var qe *sitter.QueryError
	if errors.As(err, &qe) {
		return int(qe.Offset), true
	}
	m := atLine.FindStringSubmatch(err.Error())
	if m == nil {
		return 0, false
	}
	line, _ := strconv.Atoi(m[1])
	off := 0
	for ; line > 1 && off < len(text); off++ {
		if text[off] == '\n' {
			line--
		}
	}
	// the first non-blank of the line, which is inside the pattern
	for off < len(text) && (text[off] == ' ' || text[off] == '\t') {
		off++
	}
	return off, true
}

// blank wipes the top-level pattern around offset from text, with spaces,
// so every other offset stays where it is; false if none is around it.
func blank(text []byte, offset int) bool {
	for _, s := range patterns(text) {
		if offset >= s[0] && offset < s[1] {
			for i := s[0]; i < s[1]; i++ {
				if text[i] != '\n' {
					text[i] = ' '
				}
			}
			return true
		}
	}
	return false
}

// patterns are the byte spans of the query's top-level patterns: a group
// in () or [], with the @captures and quantifiers that follow it.
func patterns(text []byte) [][2]int {
	var out [][2]int
	depth, start := 0, 0
	for i := 0; i < len(text); i++ {
		switch ch := text[i]; ch {
		case ';':
			for i < len(text) && text[i] != '\n' {
				i++
			}
		case '"':
			from := i
			for i++; i < len(text) && text[i] != '"'; i++ {
				if text[i] == '\\' {
					i++
				}
			}
			// a string alone at the top level is a pattern: "using" @keyword
			if depth == 0 {
				end := i + 1
				for end < len(text) && text[end] != '\n' && text[end] != ';' {
					end++
				}
				out = append(out, [2]int{from, end})
				i = end - 1
			}
		case '(', '[':
			if depth == 0 {
				start = i
			}
			depth++
		case ')', ']':
			depth--
			if depth == 0 {
				end := i + 1
				// what trails the group on its line belongs to it
				for end < len(text) && text[end] != '\n' && text[end] != ';' && text[end] != '(' && text[end] != '[' {
					end++
				}
				out = append(out, [2]int{start, end})
				i = end - 1
			}
		}
	}
	return out
}

// stripLocals wipes the (#is? ...) and (#is-not? ...) predicates: they ask
// Helix's locals pass about a variable's scope, which we don't run, and
// our tree-sitter binding rejects them.
func stripLocals(src string) string {
	text := []byte(src)
	for _, op := range []string{"(#is-not?", "(#is?"} {
		for from := 0; ; {
			i := strings.Index(string(text[from:]), op)
			if i < 0 {
				break
			}
			start := from + i
			depth, end := 0, start
			for ; end < len(text); end++ {
				if text[end] == '(' {
					depth++
				} else if text[end] == ')' {
					if depth--; depth == 0 {
						end++
						break
					}
				}
			}
			for k := start; k < end; k++ {
				if text[k] != '\n' {
					text[k] = ' '
				}
			}
			from = end
		}
	}
	return string(text)
}

// Object is a part of the text a textobjects query names: its bytes
// [Start, End).
type Object struct{ Start, End int }

// Objects are the "kind" objects of the document the session last parsed,
// kind being function, class, parameter, comment, test or entry; the
// around ones, or the inside ones. Sorted by start; none for a language
// without textobjects queries.
func (s *Session) Objects(kind string, inside bool) []Object {
	h := s.h
	if s.tree == nil {
		return nil
	}
	if !h.objectsDone {
		h.objectsDone = true
		if src, err := querySourceFile(h.name, "textobjects.scm", map[string]bool{}); err == nil {
			if q := compile(h.lang, stripLocals(src)); q != nil {
				h.objects = q
				for i := range q.PatternCount() {
					h.objPreds = append(h.objPreds, parsePredicates(q, i))
				}
			}
		}
	}
	if h.objects == nil {
		return nil
	}
	want := kind + ".around"
	if inside {
		want = kind + ".inside"
	}
	qc := sitter.NewQueryCursor()
	defer qc.Close()
	qc.Exec(h.objects, s.tree.RootNode())
	var out []Object
	for {
		m, ok := qc.NextMatch()
		if !ok {
			break
		}
		if !h.holdsIn(h.objects, h.objPreds, m, s.src) {
			continue
		}
		for _, c := range m.Captures {
			if h.objects.CaptureNameForId(c.Index) == want {
				out = append(out, Object{int(c.Node.StartByte()), int(c.Node.EndByte())})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		return out[i].End > out[j].End
	})
	return slices.Compact(out)
}

// LineRange is a stretch of lines, both ends included.
type LineRange struct{ Start, End int }

// FoldRanges are the stretches of lines worth folding in the parsed
// document: functions and types (by their textobjects, which also covers
// languages that indent instead of using braces), anything the tree
// closes with a bracket over several lines, and runs of comment lines.
// Sorted by start, outermost first.
func (s *Session) FoldRanges() []LineRange {
	if s.tree == nil {
		return nil
	}
	seen := map[LineRange]bool{}
	var out []LineRange
	add := func(start, end int) {
		r := LineRange{start, end}
		if end > start && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	lineOf := func(off int) int { return bytes.Count(s.src[:min(off, len(s.src))], []byte{'\n'}) }

	for _, kind := range []string{"function", "class"} {
		for _, o := range s.Objects(kind, false) {
			// a trailing newline in the object belongs to the line before
			add(lineOf(o.Start), lineOf(max(o.End-1, o.Start)))
		}
	}

	var walk func(n *sitter.Node)
	walk = func(n *sitter.Node) {
		start, end := int(n.StartPoint().Row), int(n.EndPoint().Row)
		if end > start && n.IsNamed() && n.ChildCount() > 1 {
			switch n.Child(int(n.ChildCount()) - 1).Type() {
			case "}", ")", "]", "end":
				add(start, end)
			}
		}
		if end == start {
			return
		}
		for i := range int(n.ChildCount()) {
			walk(n.Child(i))
		}
	}
	walk(s.tree.RootNode())

	// comments on neighbouring lines are one block
	var run *LineRange
	for _, o := range s.Objects("comment", false) {
		a, b := lineOf(o.Start), lineOf(max(o.End-1, o.Start))
		if run != nil && a <= run.End+1 {
			run.End = max(run.End, b)
			continue
		}
		if run != nil {
			add(run.Start, run.End)
		}
		run = &LineRange{a, b}
	}
	if run != nil {
		add(run.Start, run.End)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		return out[i].End > out[j].End
	})
	return out
}

// point is the tree-sitter position of a byte offset of the parsed text.
func (s *Session) point(off int) sitter.Point {
	off = min(off, len(s.src))
	row := bytes.Count(s.src[:off], []byte{'\n'})
	col := off - (bytes.LastIndexByte(s.src[:off], '\n') + 1)
	return sitter.Point{Row: uint32(row), Column: uint32(col)}
}

// covering is the smallest named node that holds the bytes [from, to).
func (s *Session) covering(from, to int) *sitter.Node {
	if s.tree == nil {
		return nil
	}
	return s.tree.RootNode().NamedDescendantForPointRange(s.point(from), s.point(to))
}

func nodeRange(n *sitter.Node) (int, int) { return int(n.StartByte()), int(n.EndByte()) }

// Expand is the bytes of the smallest node that holds [from, to) and is
// bigger than it: Helix's A-o. The same bytes if there is none.
func (s *Session) Expand(from, to int) (int, int) {
	n := s.covering(from, to)
	for n != nil {
		a, b := nodeRange(n)
		if a != from || b != to {
			return a, b
		}
		n = n.Parent()
	}
	return from, to
}

// Shrink is the bytes of the first named child of the node that holds
// [from, to), or of that node if it has none: A-i.
func (s *Session) Shrink(from, to int) (int, int) {
	n := s.covering(from, to)
	if n == nil {
		return from, to
	}
	if n.NamedChildCount() > 0 {
		return nodeRange(n.NamedChild(0))
	}
	return nodeRange(n)
}

// Sibling is the bytes of the named node after (or before) the one that
// holds [from, to), climbing to a parent that has one: A-n and A-p.
func (s *Session) Sibling(from, to int, next bool) (int, int) {
	n := s.covering(from, to)
	for n != nil {
		sib := n.PrevSibling()
		if next {
			sib = n.NextSibling()
		}
		for sib != nil && !sib.IsNamed() {
			if next {
				sib = sib.NextSibling()
			} else {
				sib = sib.PrevSibling()
			}
		}
		if sib != nil {
			return nodeRange(sib)
		}
		n = n.Parent()
	}
	return from, to
}

// scopeKinds are the node types that name a scope the cursor can be in:
// functions, methods, classes, types and the like, across the grammars.
var scopeKinds = map[string]bool{
	"function_declaration": true, "method_declaration": true, "type_spec": true,
	"function_definition": true, "class_definition": true, "function_item": true,
	"impl_item": true, "struct_item": true, "enum_item": true, "trait_item": true,
	"mod_item": true, "class_declaration": true, "method_definition": true,
	"interface_declaration": true, "struct_specifier": true, "class_specifier": true,
	"enum_specifier": true, "namespace_definition": true, "module": false,
}

// scopeName is the name of a scope node: its name field, the declarator
// of a C function, or the type an impl is for; "" if it has none.
func scopeName(n *sitter.Node, src []byte) string {
	if c := n.ChildByFieldName("name"); c != nil {
		return c.Content(src)
	}
	// C: function_definition > declarator > ... > identifier
	isID := func(c *sitter.Node) bool { return c.Type() == "identifier" || c.Type() == "field_identifier" }
	for c := n.ChildByFieldName("declarator"); c != nil; c = c.ChildByFieldName("declarator") {
		if isID(c) {
			return c.Content(src)
		}
		if c.ChildByFieldName("declarator") == nil && c.NamedChildCount() > 0 && isID(c.NamedChild(0)) {
			return c.NamedChild(0).Content(src)
		}
	}
	// Rust: impl S { .. }
	if c := n.ChildByFieldName("type"); c != nil && n.Type() == "impl_item" {
		return c.Content(src)
	}
	return ""
}

// Scopes are the names of the functions and types the byte off is in,
// outermost first.
func (s *Session) Scopes(off int) []string {
	n := s.covering(off, off)
	var names []string
	for ; n != nil; n = n.Parent() {
		if scopeKinds[n.Type()] {
			if name := scopeName(n, s.src); name != "" {
				names = append(names, name)
			}
		}
	}
	slices.Reverse(names)
	return names
}
