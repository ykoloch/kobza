package highlight

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// scopeOf is the scope at the first occurrence of word in src.
func scopeOf(t *testing.T, lang, src, word string) string {
	t.Helper()
	h, ok := New(lang)
	require.True(t, ok, lang)
	defer h.Close()
	i := strings.Index(src, word)
	require.GreaterOrEqual(t, i, 0, word)
	return h.Highlight([]byte(src)).Scope(i)
}

// Every language we have a grammar for gets a working query, even though
// Helix's queries are for newer grammars: unusable patterns are cut out.
func TestEveryGrammarLoads(t *testing.T) {
	for lang := range grammars {
		h, ok := New(lang)
		require.True(t, ok, lang)
		h.Close()
	}
	require.True(t, Supported("go"))
	require.False(t, Supported("racket"))
	_, ok := New("racket")
	require.False(t, ok)
}

// Go: keywords, strings, comments and the name of a function each get a
// scope of their own family, which a theme maps to colors.
func TestGoScopes(t *testing.T) {
	const src = "package main\n\n// note\nfunc main() {\n\tx := \"hi\"\n\tappend(nil, 1)\n}\n"

	require.True(t, strings.HasPrefix(scopeOf(t, "go", src, "func"), "keyword"))
	require.True(t, strings.HasPrefix(scopeOf(t, "go", src, "\"hi\""), "string"))
	require.True(t, strings.HasPrefix(scopeOf(t, "go", src, "// note"), "comment"))
	require.True(t, strings.HasPrefix(scopeOf(t, "go", src, "main()"), "function"))
	// the identifier x, a plain variable
	require.True(t, strings.HasPrefix(scopeOf(t, "go", src, "x :="), "variable"))
}

// A predicate decides which identifiers a pattern takes: append is a
// builtin function by #match?/#any-of?, any other call is a plain one.
func TestPredicates(t *testing.T) {
	const src = "package p\nfunc f() { append(a, b); other(a) }\n"
	require.Equal(t, "function.builtin", scopeOf(t, "go", src, "append"))
	require.Equal(t, "function", scopeOf(t, "go", src, "other"))
}

// Python and C: the same pipeline, other grammars and queries.
func TestOtherLanguages(t *testing.T) {
	require.True(t, strings.HasPrefix(scopeOf(t, "python", "def f():\n    return 'x'\n", "return"), "keyword"))
	require.True(t, strings.HasPrefix(scopeOf(t, "python", "def f():\n    return 'x'\n", "'x'"), "string"))
	require.True(t, strings.HasPrefix(scopeOf(t, "c", "int main(void) { return 0; }\n", "return"), "keyword"))
}

// JavaScript's query is the ecma ones first and its own after; an
// inherited pattern works, and so does one of its own.
func TestInheritance(t *testing.T) {
	const src = "const x = `a`; // c\n"
	require.True(t, strings.HasPrefix(scopeOf(t, "javascript", src, "const"), "keyword"))
	require.True(t, strings.HasPrefix(scopeOf(t, "javascript", src, "// c"), "comment"))
	require.True(t, strings.HasPrefix(scopeOf(t, "typescript", "let n: number = 1\n", "let"), "keyword"))
}

// Where patterns overlap, the later one in the query wins.
func TestLaterPatternWins(t *testing.T) {
	// "true" is a plain identifier-ish node first and a builtin constant
	// by a later pattern
	require.True(t, strings.HasPrefix(scopeOf(t, "go", "package p\nvar a = true\n", "true"), "constant"))
}

// Scope outside the text, and where nothing was captured, is "".
func TestScopeBounds(t *testing.T) {
	h, _ := New("go")
	defer h.Close()
	sp := h.Highlight([]byte("package p\n"))
	require.Equal(t, 10, sp.Len())
	require.Equal(t, "", sp.Scope(-1))
	require.Equal(t, "", sp.Scope(100))
	require.Equal(t, "", sp.Scope(9), "the newline")

	empty := h.Highlight(nil)
	require.Equal(t, 0, empty.Len())
}

// patterns finds each top-level pattern with what trails it on its line:
// groups, alternations and bare strings.
func TestPatterns(t *testing.T) {
	src := "; c (not a pattern)\n(a (b)) @x\n\"s\" @y\n[ \"c\" \"d\" ] @z ; t\n"
	var got []string
	for _, s := range patterns([]byte(src)) {
		got = append(got, strings.TrimSpace(src[s[0]:s[1]]))
	}
	require.Equal(t, []string{"(a (b)) @x", "\"s\" @y", "[ \"c\" \"d\" ] @z"}, got)
}

// A pattern the grammar can't take is cut out and the rest stays.
func TestCompileCutsBadPatterns(t *testing.T) {
	get := grammars["go"]
	q := compile(get(), "(no_such_node) @x\n(identifier) @variable\n\"nope-token-xyz\" @y\n")
	require.NotNil(t, q)
	defer q.Close()
	require.Equal(t, uint32(1), q.PatternCount())
}

// Locals predicates are wiped without moving anything else.
func TestStripLocals(t *testing.T) {
	src := "((identifier) @a (#is-not? local)) @b\n((x) @c (#is? local))\n"
	got := stripLocals(src)
	require.Len(t, got, len(src))
	require.NotContains(t, got, "#is")
	require.Contains(t, got, "@a")
}

// The query source is the parents' first, so a language's own patterns
// are later and take precedence.
func TestQuerySourceOrder(t *testing.T) {
	src, err := querySource("javascript", map[string]bool{})
	require.NoError(t, err)
	own, _ := queryFS.ReadFile("queries/javascript/highlights.scm")
	require.True(t, strings.HasSuffix(src, string(own)))
	require.Greater(t, len(src), len(own), "the ecma queries come first")

	_, err = querySource("nope", map[string]bool{})
	require.Error(t, err)
}

// NASM has no grammar in the smacker bindings: it is ours, under nasm/.
func TestNasm(t *testing.T) {
	const src = "; note\nsection .text\n_start:\n    mov rax, 1\n"
	require.Equal(t, "comment", scopeOf(t, "nasm", src, "; note"))
	require.Equal(t, "keyword", scopeOf(t, "nasm", src, "section"))
	require.Equal(t, "function", scopeOf(t, "nasm", src, "mov"))
	require.Equal(t, "constant.builtin", scopeOf(t, "nasm", src, "rax"))
}

// A session reparses after an edit, reusing the old tree, and must give
// exactly what a parse from scratch gives, whatever the edit was.
func TestSessionMatchesFreshParse(t *testing.T) {
	h, ok := New("go")
	require.True(t, ok)
	defer h.Close()
	s := h.Session()
	defer s.Close()

	texts := []string{
		"package p\n\nfunc f() int { return 1 }\n",
		"package p\n\nfunc f() int { return 12 }\n",                 // insert in the middle
		"package p\n\nfunc f() int { return 12 }\nvar s = \"é😀\"\n", // append, multibyte
		"package p\n\nfunc f() int { return 12 }\nvar s = \"é\n",    // an unterminated string: errors
		"package p\n\nfunc f() { return }\nvar s = \"é\"\n",         // replace a span, fix the string
		"",                  // everything deleted
		"package q\n",       // and typed again
		"// c\npackage q\n", // prepend
	}
	for i, src := range texts {
		got := s.Highlight([]byte(src))
		want := h.Highlight([]byte(src))
		require.Equal(t, want.Len(), got.Len(), "text %d", i)
		for off := range want.Len() {
			require.Equal(t, want.Scope(off), got.Scope(off), "text %d, byte %d", i, off)
		}
	}
}

// diff finds the one changed stretch: the shared start and end are cut
// off, and the points are rows and byte columns.
func TestDiff(t *testing.T) {
	e := diff([]byte("ab\ncdef\ng"), []byte("ab\ncXYZef\ng"))
	require.Equal(t, uint32(4), e.StartIndex)
	require.Equal(t, uint32(5), e.OldEndIndex, "d is gone")
	require.Equal(t, uint32(7), e.NewEndIndex, "XYZ came")
	require.Equal(t, uint32(1), e.StartPoint.Row)
	require.Equal(t, uint32(1), e.StartPoint.Column)
	require.Equal(t, uint32(4), e.NewEndPoint.Column)

	same := diff([]byte("abc"), []byte("abc"))
	require.Equal(t, same.StartIndex, same.OldEndIndex)
	require.Equal(t, same.StartIndex, same.NewEndIndex)

	// "aa" -> "aaa": the shared start takes everything, nothing is left to remove
	e = diff([]byte("aa"), []byte("aaa"))
	require.Equal(t, uint32(2), e.StartIndex)
	require.Equal(t, uint32(2), e.OldEndIndex)
	require.Equal(t, uint32(3), e.NewEndIndex)
}

// The textobjects queries find a language's functions and types in the
// parsed tree: around ones take the whole thing, inside ones its body.
func TestObjects(t *testing.T) {
	h, _ := New("go")
	defer h.Close()
	s := h.Session()
	defer s.Close()
	src := "package p\n\ntype T struct{ a int }\n\nfunc f(x int) {\n\treturn\n}\n\nfunc g() {}\n"
	s.Highlight([]byte(src))

	funcs := s.Objects("function", false)
	require.Len(t, funcs, 2)
	require.Equal(t, "func f(x int) {\n\treturn\n}", src[funcs[0].Start:funcs[0].End])
	require.Equal(t, "func g() {}", src[funcs[1].Start:funcs[1].End])

	body := s.Objects("function", true)
	require.Equal(t, "{\n\treturn\n}", src[body[0].Start:body[0].End], "Helix's inside is the block")

	types := s.Objects("class", false)
	require.Len(t, types, 1)
	require.Contains(t, src[types[0].Start:types[0].End], "struct")

	params := s.Objects("parameter", true)
	require.Equal(t, "x int", src[params[0].Start:params[0].End])

	// a language with no textobjects, or no parse yet, has none
	require.Empty(t, h.Session().Objects("function", false))
	z, _ := New("toml")
	defer z.Close()
	zs := z.Session()
	defer zs.Close()
	zs.Highlight([]byte("a = 1\n"))
	require.Empty(t, zs.Objects("function", false))
}

// Folding finds functions, types, bracketed blocks and comment runs that
// take several lines; nothing for a one-liner.
func TestFoldRanges(t *testing.T) {
	h, _ := New("go")
	defer h.Close()
	s := h.Session()
	defer s.Close()
	src := "package p\n\n// one\n// two\ntype T struct {\n\ta int\n}\n\nfunc f() {\n\tif true {\n\t\treturn\n\t}\n}\n\nfunc g() {}\n"
	s.Highlight([]byte(src))
	got := s.FoldRanges()
	require.Contains(t, got, LineRange{2, 3}, "two comment lines are one block")
	require.Contains(t, got, LineRange{4, 6}, "the struct")
	require.Contains(t, got, LineRange{8, 12}, "the function")
	require.Contains(t, got, LineRange{9, 11}, "the if block")
	for _, r := range got {
		require.NotEqual(t, 14, r.Start, "func g() {} is one line")
	}
	require.True(t, got[0].Start <= got[len(got)-1].Start, "sorted")
}

// A-o, A-i and A-n, A-p walk the syntax tree from a selection.
func TestTreeSelection(t *testing.T) {
	h, _ := New("go")
	defer h.Close()
	s := h.Session()
	defer s.Close()
	src := "package p\n\nfunc f(a int, b int) {\n\tx := a + b\n}\n"
	s.Highlight([]byte(src))
	at := strings.Index(src, "a + b")
	// the cursor on "a" of "a + b": a node of one rune; expand climbs
	from, to := s.Expand(at, at+1)
	require.Equal(t, "a + b", src[from:to], "the binary expression")
	from, to = s.Expand(from, to)
	require.Equal(t, "x := a + b", src[from:to], "the statement")
	from, to = s.Expand(from, to)
	require.Equal(t, "{\n\tx := a + b\n}", src[from:to], "the block")

	from, to = s.Shrink(from, to)
	require.Equal(t, "x := a + b", src[from:to], "its first child")

	pa := strings.Index(src, "a int")
	from, to = s.Sibling(pa, pa+5, true)
	require.Equal(t, "b int", src[from:to], "the next parameter")
	from, to = s.Sibling(from, to, false)
	require.Equal(t, "a int", src[from:to])
}

// The scopes around a byte: the types and functions it sits inside.
func TestScopes(t *testing.T) {
	cases := map[string]struct{ lang, src, at, want string }{
		"go method":  {"go", "package p\n\ntype T struct{}\n\nfunc (T) Run() {\n\tx := 1\n}\n", "x :=", "Run"},
		"go type":    {"go", "package p\n\ntype T struct {\n\tA int\n}\n", "A int", "T"},
		"python":     {"python", "class C:\n    def m(self):\n        pass\n", "pass", "C,m"},
		"rust impl":  {"rust", "struct S;\nimpl S {\n    fn go(&self) {\n        let x = 1;\n    }\n}\n", "let x", "S,go"},
		"c function": {"c", "int main(void) {\n  return 0;\n}\n", "return", "main"},
	}
	for name, c := range cases {
		h, ok := New(c.lang)
		if !ok {
			t.Skip(c.lang)
		}
		s := h.Session()
		s.Highlight([]byte(c.src))
		off := strings.Index(c.src, c.at)
		require.Equal(t, c.want, strings.Join(s.Scopes(off), ","), name)
		s.Close()
		h.Close()
	}
	// outside any: nothing
	h, _ := New("go")
	defer h.Close()
	s := h.Session()
	defer s.Close()
	s.Highlight([]byte("package p\n\nvar x = 1\n"))
	require.Empty(t, s.Scopes(2))
}

// Lazy spans name a chunk at a time; stitched together they must equal a
// fresh whole-text parse, also where a comment or a string crosses the
// border between two chunks.
func TestLazySpansMatchFullParseAcrossChunks(t *testing.T) {
	h, ok := New("go")
	require.True(t, ok)
	var sb strings.Builder
	sb.WriteString("package p\n\n")
	// a block comment that starts shortly before the first border and ends after it
	for sb.Len() < chunkSize-100 {
		sb.WriteString("var x = 1 // c\n")
	}
	sb.WriteString("/*\n")
	sb.WriteString(strings.Repeat("comment line crossing the border\n", 10))
	sb.WriteString("*/\n")
	// a raw string across the second border
	for sb.Len() < 2*chunkSize-100 {
		sb.WriteString("func f() int { return 1 }\n")
	}
	sb.WriteString("var s = `\n")
	sb.WriteString(strings.Repeat("raw string line crossing the border\n", 10))
	sb.WriteString("`\n")
	for sb.Len() < 3*chunkSize+500 {
		sb.WriteString("var y = \"s\"\n")
	}
	src := []byte(sb.String())
	require.Greater(t, len(src), 3*chunkSize)

	s := h.Session()
	defer s.Close()
	got := s.Highlight(src)
	want := h.Highlight(src)
	require.Equal(t, want.Len(), got.Len())
	// ask backwards: the order of the questions must not matter
	for i := len(src) - 1; i >= 0; i-- {
		if got.Scope(i) != want.Scope(i) {
			t.Fatalf("byte %d (%q): lazy %q, full %q", i, src[i], got.Scope(i), want.Scope(i))
		}
	}
	require.Equal(t, "", got.Scope(len(src)), "past the end")
	require.Equal(t, "", got.Scope(-1))
}

// Spans taken before a new Parse or a Close must not touch the freed tree.
func TestLazySpansDieWithTheirTree(t *testing.T) {
	h, ok := New("go")
	require.True(t, ok)
	s := h.Session()
	old := s.Highlight([]byte("package p\n"))
	require.NotEmpty(t, old.Scope(0))

	s.Parse([]byte("package q\n"))
	require.Equal(t, "", old.Scope(0), "the tree behind old spans is gone")
	require.Equal(t, 0, old.Len())

	cur := s.Spans()
	require.NotEmpty(t, cur.Scope(0))
	s.Close()
	require.Equal(t, "", cur.Scope(0))
}

func TestCommonPrefixSuffix(t *testing.T) {
	a := bytes.Repeat([]byte("ab"), 5000)
	b := append(slices.Clone(a[:6000]), append([]byte("X"), a[6000:]...)...)
	require.Equal(t, 6000, commonPrefix(a, b))
	require.Equal(t, len(a)-6000, commonSuffix(a, b))
	require.Equal(t, 0, commonPrefix(nil, a))
	require.Equal(t, len(a), commonPrefix(a, a))
	require.Equal(t, len(a), commonSuffix(a, a))
}
