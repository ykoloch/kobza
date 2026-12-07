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
