package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

const goSrc = "package p\n\ntype T struct{}\n\nfunc f(a int, b int) {\n\tx := 1\n}\n\n// note\nfunc g() {}\n"

func goApp() *App { return &App{buf: text.New([]byte(goSrc)), path: "x.go"} }

func selected(a *App) string {
	r := a.sel.Primary()
	return string(a.buf.Slice(r.From(), r.To()))
}

// ]f selects the next function from the cursor, [f the previous; both
// wrap round, and a count skips.
func TestGotoFunction(t *testing.T) {
	a := goApp()
	typeKeys(a, "]f")
	require.Equal(t, "func f(a int, b int) {\n\tx := 1\n}", selected(a))
	typeKeys(a, "]f")
	require.Equal(t, "func g() {}", selected(a))
	typeKeys(a, "]f")
	require.Equal(t, "func f(a int, b int) {\n\tx := 1\n}", selected(a), "wrapped")
	typeKeys(a, "[f")
	require.Equal(t, "func g() {}", selected(a), "back, wrapped")
	typeKeys(a, "2]f")
	require.Equal(t, "func g() {}", selected(a), "two forward from g: f then g")
}

func TestGotoTypeAndComment(t *testing.T) {
	a := goApp()
	typeKeys(a, "]t")
	require.Equal(t, "type T struct{}", selected(a))
	typeKeys(a, "]c")
	require.Equal(t, "// note", selected(a))
}

// mif and maf select the function around the cursor: its body, or all of
// it; mia the parameter under the cursor.
func TestSelectFunctionObjects(t *testing.T) {
	a := goApp()
	a.sel = cursorAt(strings.Index(goSrc, "x := 1")) // inside f's body
	typeKeys(a, "maf")
	require.Equal(t, "func f(a int, b int) {\n\tx := 1\n}", selected(a))

	a.sel = cursorAt(strings.Index(goSrc, "x := 1"))
	typeKeys(a, "mif")
	require.Equal(t, "{\n\tx := 1\n}", selected(a))

	a.sel = cursorAt(strings.Index(goSrc, "a int")) // on "a" of "a int"
	typeKeys(a, "mia")
	require.Equal(t, "a int", selected(a))

	a.sel = text.Single(text.Range{Anchor: 0, Head: 0})
	typeKeys(a, "maf")
	require.True(t, a.msg.err, "no function around the package clause")
}

// A file with no syntax tree says so.
func TestSyntaxObjectsNoTree(t *testing.T) {
	a := &App{buf: text.New([]byte("x\n")), path: "notes.txt"}
	typeKeys(a, "]f")
	require.True(t, a.msg.err)
}

func cursorAt(off int) text.Selection { return text.Single(text.Range{Anchor: off, Head: off}) }
