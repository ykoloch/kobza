package lsp

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

// CompletionItem is a candidate of textDocument/completion, reduced to
// what an editor needs.
type CompletionItem struct {
	Label      string
	Kind       string // "function", "field"...; "" if unknown
	Detail     string
	Doc        string
	SortText   string
	FilterText string
	// Text is what to insert, a snippet's placeholders already reduced to
	// their defaults
	Text string
	// Edit is the range the server wants Text to replace, if it said
	Edit *Range
	// Stops are the tabstops of a snippet's Text, in order
	Stops []Stop
	// Extra are the other edits that go with it (an import to add)
	Extra []TextEdit
}

// Filter is the text the typed prefix is matched against.
func (c CompletionItem) Filter() string {
	if c.FilterText != "" {
		return c.FilterText
	}
	return c.Label
}

var completionKinds = [...]string{
	1: "text", 2: "method", 3: "function", 4: "constructor", 5: "field",
	6: "variable", 7: "class", 8: "interface", 9: "module", 10: "property",
	11: "unit", 12: "value", 13: "enum", 14: "keyword", 15: "snippet",
	16: "color", 17: "file", 18: "reference", 19: "folder", 20: "enum member",
	21: "constant", 22: "struct", 23: "event", 24: "operator", 25: "type param",
}

// completionItems decodes a completion answer: null, a list, or a
// CompletionList.
func completionItems(raw json.RawMessage) []CompletionItem {
	var wire []struct {
		Label         string          `json:"label"`
		Kind          int             `json:"kind"`
		Detail        string          `json:"detail"`
		Documentation json.RawMessage `json:"documentation"`
		SortText      string          `json:"sortText"`
		FilterText    string          `json:"filterText"`
		InsertText    string          `json:"insertText"`
		Format        int             `json:"insertTextFormat"`
		TextEdit      json.RawMessage `json:"textEdit"`
		Extra         []TextEdit      `json:"additionalTextEdits"`
		LabelDetails  struct {
			Detail string `json:"detail"`
		} `json:"labelDetails"`
	}
	if json.Unmarshal(raw, &wire) != nil {
		var list struct {
			Items json.RawMessage `json:"items"`
		}
		if json.Unmarshal(raw, &list) != nil || json.Unmarshal(list.Items, &wire) != nil {
			return nil
		}
	}
	out := make([]CompletionItem, 0, len(wire))
	for _, w := range wire {
		it := CompletionItem{
			Label: w.Label, Detail: w.Detail, SortText: w.SortText,
			FilterText: w.FilterText, Extra: w.Extra, Text: w.InsertText,
		}
		if it.Detail == "" {
			it.Detail = w.LabelDetails.Detail
		}
		if w.Kind > 0 && w.Kind < len(completionKinds) {
			it.Kind = completionKinds[w.Kind]
		}
		if it.Text == "" {
			it.Text = w.Label
		}
		// a TextEdit, or an InsertReplaceEdit: take the "insert" range
		var te struct {
			NewText string `json:"newText"`
			Range   *Range `json:"range"`
			Insert  *Range `json:"insert"`
		}
		if len(w.TextEdit) > 0 && json.Unmarshal(w.TextEdit, &te) == nil && (te.Range != nil || te.Insert != nil) {
			it.Text = te.NewText
			it.Edit = te.Range
			if it.Edit == nil {
				it.Edit = te.Insert
			}
		}
		if w.Format == 2 {
			it.Text, it.Stops = ParseSnippet(it.Text)
		}
		var doc string
		if json.Unmarshal(w.Documentation, &doc) != nil {
			var m struct {
				Value string `json:"value"`
			}
			_ = json.Unmarshal(w.Documentation, &m)
			doc = m.Value
		}
		it.Doc = doc
		out = append(out, it)
	}
	return out
}

// Stop is a tabstop of a snippet: bytes [Start, End) of its text, End
// past Start when it has a default to overtype. Index is its number; 0 is
// where the cursor ends up.
type Stop struct {
	Index      int
	Start, End int
}

// StripSnippet turns an LSP snippet into plain text: $1, ${1}, $0 vanish,
// ${1:name} becomes name, ${1|a,b|} its first choice, "\$" a dollar.
func StripSnippet(s string) string {
	text, _ := ParseSnippet(s)
	return text
}

// ParseSnippet reads an LSP snippet: its plain text with placeholders at
// their defaults, and the tabstops in the order Tab visits them (1, 2, ...,
// then 0). A number used twice is one stop, the first place; variables
// ($TM_FILENAME) give their default or nothing.
func ParseSnippet(s string) (string, []Stop) {
	var b strings.Builder
	var stops []Stop
	seen := map[int]bool{}
	var walk func(s string)
	walk = func(s string) {
		for i := 0; i < len(s); i++ {
			c := s[i]
			switch {
			case c == '\\' && i+1 < len(s) && strings.IndexByte("$}\\", s[i+1]) >= 0:
				i++
				b.WriteByte(s[i])
			case c == '$' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9':
				n := 0
				for i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9' {
					i++
					n = n*10 + int(s[i]-'0')
				}
				if !seen[n] {
					seen[n] = true
					stops = append(stops, Stop{n, b.Len(), b.Len()})
				}
			case c == '$' && i+1 < len(s) && (s[i+1] == '_' || s[i+1] >= 'A' && s[i+1] <= 'Z' || s[i+1] >= 'a' && s[i+1] <= 'z'):
				// a variable without braces: unknown to us, so nothing
				for i+1 < len(s) && (s[i+1] == '_' || s[i+1] >= '0' && s[i+1] <= '9' || s[i+1] >= 'A' && s[i+1] <= 'Z' || s[i+1] >= 'a' && s[i+1] <= 'z') {
					i++
				}
			case c == '$' && i+1 < len(s) && s[i+1] == '{':
				depth, j := 1, i+2
				for ; j < len(s) && depth > 0; j++ {
					switch s[j] {
					case '\\':
						j++
					case '{':
						depth++
					case '}':
						depth--
					}
				}
				body := s[i+2 : max(j-1, i+2)]
				k := 0
				for k < len(body) && body[k] >= '0' && body[k] <= '9' {
					k++
				}
				rest := body[k:]
				start := b.Len()
				switch {
				case k == 0:
					// a variable: ${NAME} or ${NAME:default}
					if _, def, ok := strings.Cut(body, ":"); ok {
						walk(def)
					}
				case strings.HasPrefix(rest, ":"):
					walk(rest[1:])
				case strings.HasPrefix(rest, "|"):
					first, _, _ := strings.Cut(strings.Trim(rest, "|"), ",")
					b.WriteString(first)
				}
				if k > 0 {
					n, _ := strconv.Atoi(body[:k])
					if !seen[n] {
						seen[n] = true
						stops = append(stops, Stop{n, start, b.Len()})
					}
				}
				i = j - 1
			default:
				b.WriteByte(c)
			}
		}
	}
	walk(s)
	sort.SliceStable(stops, func(x, y int) bool {
		// 0 is last
		if (stops[x].Index == 0) != (stops[y].Index == 0) {
			return stops[y].Index == 0
		}
		return stops[x].Index < stops[y].Index
	})
	return b.String(), stops
}

// CanComplete reports whether the server completes.
func (c *Client) CanComplete() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ready && c.caps.Completion
}

// TriggerCharacters are the characters after which the server wants to be
// asked, like "." and ":".
func (c *Client) TriggerCharacters() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.triggers
}

// Complete asks for the candidates at pos; trigger is the character that
// made the editor ask, "" when it was the user. done runs on the UI
// goroutine.
func (c *Client) Complete(path string, pos Position, trigger string, done func([]CompletionItem, error)) {
	ctx := map[string]any{"triggerKind": 1}
	if trigger != "" {
		ctx = map[string]any{"triggerKind": 2, "triggerCharacter": trigger}
	}
	c.request("textDocument/completion", func() bool { return c.caps.Completion },
		map[string]any{"textDocument": map[string]string{"uri": URI(path)}, "position": pos, "context": ctx},
		func(raw json.RawMessage) any { return completionItems(raw) },
		func(v any, err error) {
			items, _ := v.([]CompletionItem)
			done(items, err)
		})
}
