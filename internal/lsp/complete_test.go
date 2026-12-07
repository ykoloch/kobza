package lsp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStripSnippet(t *testing.T) {
	cases := map[string]string{
		"foo":                                   "foo",
		"foo($1)$0":                             "foo()",
		"for ${1:i} := range ${2:n} {\n\t$0\n}": "for i := range n {\n\t\n}",
		"${1|a,b,c|}":                           "a",
		`cost \$5 \\ \}`:                        `cost $5 \ }`,
		"${1:f(${2:x})}":                        "f(x)",
		"${1}tail":                              "tail",
	}
	for in, want := range cases {
		require.Equal(t, want, StripSnippet(in), in)
	}
}

func TestCompletionItems(t *testing.T) {
	raw := json.RawMessage(`{"isIncomplete":false,"items":[
		{"label":"Println","kind":3,"detail":"func(a ...any)","sortText":"01","documentation":{"kind":"markdown","value":"prints"},
		 "textEdit":{"newText":"Println","range":{"start":{"line":1,"character":4},"end":{"line":1,"character":6}}}},
		{"label":"Printf","kind":3,"insertText":"Printf(${1:f})","insertTextFormat":2,"filterText":"printf",
		 "additionalTextEdits":[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":0}},"newText":"import \"fmt\"\n"}]},
		{"label":"X","textEdit":{"newText":"X","insert":{"start":{"line":0,"character":1},"end":{"line":0,"character":2}},"replace":{"start":{"line":0,"character":1},"end":{"line":0,"character":5}}}}
	]}`)
	items := completionItems(raw)
	require.Len(t, items, 3)
	require.Equal(t, "function", items[0].Kind)
	require.Equal(t, "prints", items[0].Doc)
	require.Equal(t, 4, items[0].Edit.Start.Character)
	require.Equal(t, "Printf(f)", items[1].Text)
	require.Equal(t, "printf", items[1].Filter())
	require.Len(t, items[1].Extra, 1)
	require.Equal(t, 2, items[2].Edit.End.Character, "the insert range, not the replace one")

	require.Len(t, completionItems(json.RawMessage(`[{"label":"a"}]`)), 1, "a bare list")
	require.Empty(t, completionItems(json.RawMessage(`null`)))
}

func TestDiagnosticTags(t *testing.T) {
	var ds []Diagnostic
	require.NoError(t, json.Unmarshal([]byte(`[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":1}},"message":"x declared and not used","tags":[1]}]`), &ds))
	require.Equal(t, []int{1}, ds[0].Tags)
}

func TestParseSnippet(t *testing.T) {
	text, stops := ParseSnippet("Println(${1:a ...any})$0")
	require.Equal(t, "Println(a ...any)", text)
	require.Equal(t, []Stop{{1, 8, 16}, {0, 17, 17}}, stops)

	// the order is 1, 2, ..., then 0; a number twice is one stop
	text, stops = ParseSnippet("for ${2:i} := range ${1:xs} { $0 } $1")
	require.Equal(t, "for i := range xs {  } ", text)
	require.Equal(t, []int{1, 2, 0}, []int{stops[0].Index, stops[1].Index, stops[2].Index})
	require.Equal(t, "xs", text[stops[0].Start:stops[0].End])

	// choices, nested placeholders, variables, escapes
	text, _ = ParseSnippet(`${1|a,b|} ${2:x${3:y}} ${TM_FILENAME:f} $UNKNOWN \$ \}`)
	require.Equal(t, "a xy f  $ }", text)

	text, stops = ParseSnippet("plain")
	require.Equal(t, "plain", text)
	require.Empty(t, stops)
}
