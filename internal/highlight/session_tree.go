package highlight

import (
	"bytes"
	"slices"
	"sort"

	sitter "github.com/smacker/go-tree-sitter"
)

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
