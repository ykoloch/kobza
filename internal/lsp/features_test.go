package lsp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSignatureHelpDecode(t *testing.T) {
	s := signatureHelp(json.RawMessage(`{"signatures":[{"label":"f(a int, b string)","documentation":{"kind":"markdown","value":"doc"},
		"parameters":[{"label":"a int"},{"label":"b string"}]}],"activeSignature":0,"activeParameter":1}`))
	require.NotNil(t, s)
	require.Equal(t, "f(a int, b string)", s.Label)
	require.Equal(t, "doc", s.Doc)
	require.Equal(t, "b string", s.Label[s.Start:s.End])
	require.Nil(t, signatureHelp(json.RawMessage(`null`)))

	// offsets in place of text
	s = signatureHelp(json.RawMessage(`{"signatures":[{"label":"f(a, b)","parameters":[{"label":[2,3]},{"label":[5,6]}]}],"activeParameter":0}`))
	require.Equal(t, "a", s.Label[s.Start:s.End])
}

func TestCodeActionsDecode(t *testing.T) {
	acts := codeActions(json.RawMessage(`[
	 {"title":"Fix","kind":"quickfix","edit":{"changes":{"file:///x.go":[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":0}},"newText":"a"}]}}},
	 {"title":"Organize","kind":"source","command":{"title":"o","command":"gopls.org","arguments":[1]}},
	 {"title":"Bare","command":"cmd.bare","arguments":[2]},
	 {"title":"Lazy","kind":"refactor"},
	 {"title":"Off","disabled":{"reason":"no"}}]`))
	require.Len(t, acts, 4)
	require.Len(t, acts[0].Edits["file:///x.go"], 1)
	require.Equal(t, "gopls.org", acts[1].Command)
	require.JSONEq(t, "[1]", string(acts[1].Args))
	require.Equal(t, "cmd.bare", acts[2].Command)
	require.True(t, acts[3].NeedsLazy)
}
