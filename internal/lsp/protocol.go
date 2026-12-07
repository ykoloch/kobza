package lsp

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// The protocol's types, only the parts the editor uses.

// Position is a line and a column in it; what a column counts (UTF-16
// units, or bytes) is the Client's encoding.
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

type Location struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

// Severity of a diagnostic: 1 is the worst.
type Severity int

const (
	SeverityError Severity = 1 + iota
	SeverityWarning
	SeverityInfo
	SeverityHint
)

type Diagnostic struct {
	Range    Range    `json:"range"`
	Severity Severity `json:"severity,omitempty"`
	Source   string   `json:"source,omitempty"`
	Message  string   `json:"message"`
	// 1: unnecessary (unused code, shown faded), 2: deprecated (struck out)
	Tags []int `json:"tags,omitempty"`
}

// URI is the file:// URI of a path.
func URI(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}).String()
}

// Path is the file path of a file:// URI; false for any other kind.
func Path(uri string) (string, bool) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return "", false
	}
	return filepath.FromSlash(u.Path), true
}

// Encoding is how a Position's Character counts the line's text.
type Encoding int

const (
	UTF16 Encoding = iota // the protocol's default
	UTF8                  // bytes, when the server agrees to it
)

// ToCharacter is the Character for a byte column of line.
func (e Encoding) ToCharacter(line []byte, col int) int {
	col = min(col, len(line))
	if e == UTF8 {
		return col
	}
	n := 0
	for _, r := range string(line[:col]) {
		n += utf16.RuneLen(r)
	}
	return n
}

// ToColumn is the byte column of line for a Character; past the end of
// the line it is the line's length, as the protocol says.
func (e Encoding) ToColumn(line []byte, character int) int {
	if e == UTF8 {
		return min(character, len(line))
	}
	col := 0
	for col < len(line) && character > 0 {
		r, size := utf8.DecodeRune(line[col:])
		character -= utf16.RuneLen(r)
		col += size
	}
	return col
}

// locations reads the result of a goto request: one Location, a list of
// them, or LocationLinks (which carry the target in other fields).
func locations(raw json.RawMessage) []Location {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var many []struct {
		Location
		TargetURI            string `json:"targetUri"`
		TargetSelectionRange Range  `json:"targetSelectionRange"`
	}
	if json.Unmarshal(raw, &many) != nil {
		var one Location
		if json.Unmarshal(raw, &one) == nil && one.URI != "" {
			return []Location{one}
		}
		return nil
	}
	out := make([]Location, 0, len(many))
	for _, m := range many {
		if m.TargetURI != "" {
			out = append(out, Location{m.TargetURI, m.TargetSelectionRange})
		} else {
			out = append(out, m.Location)
		}
	}
	return out
}

// hoverText is the text of a hover result, whatever shape the server
// used: MarkupContent, a MarkedString or a list of them.
func hoverText(raw json.RawMessage) string {
	var h struct {
		Contents json.RawMessage `json:"contents"`
	}
	if json.Unmarshal(raw, &h) != nil || len(h.Contents) == 0 {
		return ""
	}
	var one func(json.RawMessage) string
	one = func(c json.RawMessage) string {
		var s string
		if json.Unmarshal(c, &s) == nil {
			return s
		}
		var v struct {
			Value string `json:"value"`
		}
		if json.Unmarshal(c, &v) == nil {
			return v.Value
		}
		var list []json.RawMessage
		if json.Unmarshal(c, &list) == nil {
			var parts []string
			for _, p := range list {
				parts = append(parts, one(p))
			}
			return strings.Join(parts, "\n\n")
		}
		return ""
	}
	return strings.TrimSpace(one(h.Contents))
}

// Symbol is a named thing in a file: a function, a type, a field...
type Symbol struct {
	Name      string
	Kind      int // the protocol's SymbolKind
	URI       string
	Range     Range // the whole thing; for workspace symbols maybe zero
	Selection Range // where its name is; zero if the server didn't say
	Container string
	Children  []Symbol
}

// SymbolKind values the editor tells apart: what the breadcrumb names.
const (
	KindModule      = 2
	KindNamespace   = 3
	KindPackage     = 4
	KindClass       = 5
	KindMethod      = 6
	KindConstructor = 9
	KindEnum        = 10
	KindInterface   = 11
	KindFunction    = 12
	KindStruct      = 23
)

// Scopes tells a symbol you can be "inside": a function, a type, a module.
func (s Symbol) Scopes() bool {
	switch s.Kind {
	case KindModule, KindNamespace, KindPackage, KindClass, KindMethod,
		KindConstructor, KindEnum, KindInterface, KindFunction, KindStruct:
		return true
	}
	return false
}

// symbols reads the result of documentSymbol or workspace/symbol, which
// is a tree of DocumentSymbol or a flat list of SymbolInformation.
func symbols(raw json.RawMessage, uri string) []Symbol {
	var list []struct {
		Name          string          `json:"name"`
		Kind          int             `json:"kind"`
		ContainerName string          `json:"containerName"`
		Range         Range           `json:"range"`
		Selection     Range           `json:"selectionRange"`
		Location      *Location       `json:"location"`
		Children      json.RawMessage `json:"children"`
	}
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	out := make([]Symbol, 0, len(list))
	for _, s := range list {
		sym := Symbol{Name: s.Name, Kind: s.Kind, URI: uri, Range: s.Range, Selection: s.Selection, Container: s.ContainerName}
		if s.Location != nil {
			sym.URI, sym.Range = s.Location.URI, s.Location.Range
		}
		if len(s.Children) > 0 {
			sym.Children = symbols(s.Children, uri)
		}
		out = append(out, sym)
	}
	return out
}

// TextEdit replaces a range of a file's text.
type TextEdit struct {
	Range   Range  `json:"range"`
	NewText string `json:"newText"`
}

// workspaceEdit is the edits of every file a rename touches, by URI;
// file creations, renames and deletions are left out.
func workspaceEdit(raw json.RawMessage) map[string][]TextEdit {
	var e struct {
		Changes         map[string][]TextEdit `json:"changes"`
		DocumentChanges []json.RawMessage     `json:"documentChanges"`
	}
	out := map[string][]TextEdit{}
	if json.Unmarshal(raw, &e) != nil {
		return out
	}
	for uri, edits := range e.Changes {
		out[uri] = append(out[uri], edits...)
	}
	for _, c := range e.DocumentChanges {
		var d struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			Edits []TextEdit `json:"edits"`
		}
		if json.Unmarshal(c, &d) == nil && d.TextDocument.URI != "" {
			out[d.TextDocument.URI] = append(out[d.TextDocument.URI], d.Edits...)
		}
	}
	return out
}
