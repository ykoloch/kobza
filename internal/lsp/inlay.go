package lsp

import (
	"encoding/json"
	"strings"
)

// InlayHint is text a language server wants shown inside the code, like
// the type of a variable or the name of a parameter; it is not in the file.
type InlayHint struct {
	Pos      Position
	Label    string
	Kind     int // 1 type, 2 parameter, 0 other
	PadLeft  bool
	PadRight bool
}

// Inlay hint kinds.
const (
	HintType      = 1
	HintParameter = 2
)

// inlayHints decodes a textDocument/inlayHint answer.
func inlayHints(raw json.RawMessage) []InlayHint {
	var wire []struct {
		Position     Position        `json:"position"`
		Label        json.RawMessage `json:"label"`
		Kind         int             `json:"kind"`
		PaddingLeft  bool            `json:"paddingLeft"`
		PaddingRight bool            `json:"paddingRight"`
	}
	if json.Unmarshal(raw, &wire) != nil {
		return nil
	}
	out := make([]InlayHint, 0, len(wire))
	for _, w := range wire {
		var label string
		if json.Unmarshal(w.Label, &label) != nil {
			var parts []struct {
				Value string `json:"value"`
			}
			_ = json.Unmarshal(w.Label, &parts)
			var b strings.Builder
			for _, p := range parts {
				b.WriteString(p.Value)
			}
			label = b.String()
		}
		if label == "" {
			continue
		}
		out = append(out, InlayHint{w.Position, label, w.Kind, w.PaddingLeft, w.PaddingRight})
	}
	return out
}

// CanInlayHints reports whether the server has inlay hints.
func (c *Client) CanInlayHints() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ready && c.caps.InlayHint
}

// InlayHints asks for the hints of the lines from..to of a file; done
// runs on the UI goroutine.
func (c *Client) InlayHints(path string, fromLine, toLine int, done func([]InlayHint, error)) {
	rng := Range{Start: Position{Line: fromLine}, End: Position{Line: toLine}}
	c.request("textDocument/inlayHint", func() bool { return c.caps.InlayHint },
		map[string]any{"textDocument": map[string]string{"uri": URI(path)}, "range": rng},
		func(raw json.RawMessage) any { return inlayHints(raw) },
		func(v any, err error) {
			h, _ := v.([]InlayHint)
			done(h, err)
		})
}
