package lsp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// UTF-16 columns count an astral rune (emoji) as two; UTF-8 ones are bytes.
// "a😀b": byte columns 0,1,5,6; UTF-16 columns 0,1,3,4.
func TestEncoding(t *testing.T) {
	line := []byte("a😀b")
	require.Equal(t, 3, UTF16.ToCharacter(line, 5))
	require.Equal(t, 4, UTF16.ToCharacter(line, 6))
	require.Equal(t, 5, UTF8.ToCharacter(line, 5))

	require.Equal(t, 5, UTF16.ToColumn(line, 3))
	require.Equal(t, 6, UTF16.ToColumn(line, 4))
	require.Equal(t, 6, UTF16.ToColumn(line, 99), "past the end: the end")
	require.Equal(t, 6, UTF8.ToColumn(line, 99))

	// Cyrillic is one UTF-16 unit, two bytes
	require.Equal(t, 2, UTF16.ToCharacter([]byte("пр"), 4))
	require.Equal(t, 4, UTF16.ToColumn([]byte("пр"), 2))
}

func TestURI(t *testing.T) {
	uri := URI("/a b/c.go")
	require.Equal(t, "file:///a%20b/c.go", uri)
	p, ok := Path(uri)
	require.True(t, ok)
	require.Equal(t, "/a b/c.go", p)
	_, ok = Path("https://x/y")
	require.False(t, ok)
}

// A goto result is a Location, a list of them, a list of LocationLinks
// (the target's selection range is the place) or null.
func TestLocations(t *testing.T) {
	r := `{"start":{"line":1,"character":2},"end":{"line":1,"character":5}}`
	one := locations(json.RawMessage(`{"uri":"file:///a","range":` + r + `}`))
	require.Len(t, one, 1)
	require.Equal(t, 1, one[0].Range.Start.Line)

	many := locations(json.RawMessage(`[{"uri":"file:///a","range":` + r + `},{"uri":"file:///b","range":` + r + `}]`))
	require.Len(t, many, 2)

	links := locations(json.RawMessage(`[{"targetUri":"file:///t","targetRange":` + r + `,"targetSelectionRange":` + r + `}]`))
	require.Equal(t, []Location{{"file:///t", Range{Position{1, 2}, Position{1, 5}}}}, links)

	require.Nil(t, locations(json.RawMessage(`null`)))
	require.Nil(t, locations(nil))
}

func TestHoverText(t *testing.T) {
	for in, want := range map[string]string{
		`{"contents":{"kind":"markdown","value":"  func f()  "}}`: "func f()",
		`{"contents":"plain"}`:                             "plain",
		`{"contents":["a",{"language":"go","value":"b"}]}`: "a\n\nb",
		`{}`: "",
	} {
		require.Equal(t, want, hoverText(json.RawMessage(in)), in)
	}
}

// A documentSymbol result is nested DocumentSymbols or a flat list of
// SymbolInformation (whose place is its location); both give Symbols.
func TestSymbols(t *testing.T) {
	r := `{"start":{"line":1,"character":0},"end":{"line":3,"character":1}}`
	tree := symbols(json.RawMessage(`[{"name":"T","kind":23,"range":`+r+`,"children":[{"name":"f","kind":8,"range":`+r+`}]}]`), "file:///a")
	require.Len(t, tree, 1)
	require.Equal(t, "file:///a", tree[0].URI)
	require.Equal(t, "f", tree[0].Children[0].Name)
	require.True(t, tree[0].Scopes())
	require.False(t, tree[0].Children[0].Scopes(), "a field is not something you are inside")

	flat := symbols(json.RawMessage(`[{"name":"g","kind":12,"containerName":"pkg","location":{"uri":"file:///b","range":`+r+`}}]`), "")
	require.Equal(t, "file:///b", flat[0].URI)
	require.Equal(t, "pkg", flat[0].Container)
	require.Equal(t, 3, flat[0].Range.End.Line)

	require.Empty(t, symbols(json.RawMessage(`null`), ""))
}

// A rename's edits come as `changes` or as `documentChanges`, whose file
// operations are ignored.
func TestWorkspaceEdit(t *testing.T) {
	e := func(s string) map[string][]TextEdit { return workspaceEdit(json.RawMessage(s)) }
	edit := `{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":1}},"newText":"X"}`

	got := e(`{"changes":{"file:///a":[` + edit + `]}}`)
	require.Equal(t, "X", got["file:///a"][0].NewText)

	got = e(`{"documentChanges":[{"textDocument":{"uri":"file:///b","version":1},"edits":[` + edit + `,` + edit + `]},{"kind":"rename","oldUri":"x","newUri":"y"}]}`)
	require.Len(t, got["file:///b"], 2)
	require.Len(t, got, 1)

	require.Empty(t, e(`null`))
}
