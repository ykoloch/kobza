package lsp

import (
	"encoding/json"
	"fmt"
)

// Signature is a function signature with the parameter in use.
type Signature struct {
	Label  string
	Doc    string
	Active int // the parameter's [start, end) in Label, or -1
	Start  int
	End    int
}

// CanSignatureHelp, CanCodeAction, CanHighlight and CanPrepareRename say
// what the server offers.
func (c *Client) can(f func() bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ready && f()
}

func (c *Client) CanSignatureHelp() bool { return c.can(func() bool { return c.caps.SignatureHelp }) }
func (c *Client) CanCodeAction() bool    { return c.can(func() bool { return c.caps.CodeAction }) }
func (c *Client) CanHighlight() bool     { return c.can(func() bool { return c.caps.DocumentHighlight }) }

// SignatureTriggers are the characters that open signature help while
// typing.
func (c *Client) SignatureTriggers() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sigTriggers
}

func textDocPos(path string, pos Position) map[string]any {
	return map[string]any{"textDocument": map[string]string{"uri": URI(path)}, "position": pos}
}

// signatureHelp decodes a textDocument/signatureHelp answer to the active
// signature, nil for none.
func signatureHelp(raw json.RawMessage) *Signature {
	var h struct {
		Signatures []struct {
			Label         string          `json:"label"`
			Documentation json.RawMessage `json:"documentation"`
			Parameters    []struct {
				Label json.RawMessage `json:"label"`
			} `json:"parameters"`
			ActiveParameter *int `json:"activeParameter"`
		} `json:"signatures"`
		ActiveSignature int  `json:"activeSignature"`
		ActiveParameter *int `json:"activeParameter"`
	}
	if json.Unmarshal(raw, &h) != nil || len(h.Signatures) == 0 {
		return nil
	}
	i := h.ActiveSignature
	if i < 0 || i >= len(h.Signatures) {
		i = 0
	}
	s := h.Signatures[i]
	out := &Signature{Label: s.Label, Doc: docText(s.Documentation), Active: -1}
	p := h.ActiveParameter
	if s.ActiveParameter != nil {
		p = s.ActiveParameter
	}
	if p == nil || *p < 0 || *p >= len(s.Parameters) {
		return out
	}
	out.Active = *p
	var name string
	var span [2]int
	switch lab := s.Parameters[*p].Label; {
	case json.Unmarshal(lab, &name) == nil:
		// the label is text found in the signature
		for k := 0; k+len(name) <= len(s.Label); k++ {
			if s.Label[k:k+len(name)] == name {
				out.Start, out.End = k, k+len(name)
				break
			}
		}
	case json.Unmarshal(lab, &span) == nil:
		// offsets are in UTF-16 units; for ASCII signatures bytes agree
		out.Start, out.End = min(span[0], len(s.Label)), min(span[1], len(s.Label))
	}
	return out
}

// docText is a documentation field: a string or {kind, value}.
func docText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var m struct {
		Value string `json:"value"`
	}
	_ = json.Unmarshal(raw, &m)
	return m.Value
}

// SignatureHelp asks for the signature of the call around pos.
func (c *Client) SignatureHelp(path string, pos Position, done func(*Signature, error)) {
	c.request("textDocument/signatureHelp", func() bool { return c.caps.SignatureHelp },
		textDocPos(path, pos),
		func(raw json.RawMessage) any { return signatureHelp(raw) },
		func(v any, err error) {
			s, _ := v.(*Signature)
			done(s, err)
		})
}

// Highlight is a place where the symbol under the cursor occurs.
type Highlight struct {
	Range Range
	Kind  int // 1 text, 2 read, 3 write
}

// DocumentHighlight asks for the other occurrences of the symbol at pos.
func (c *Client) DocumentHighlight(path string, pos Position, done func([]Highlight, error)) {
	c.request("textDocument/documentHighlight", func() bool { return c.caps.DocumentHighlight },
		textDocPos(path, pos),
		func(raw json.RawMessage) any {
			var hs []Highlight
			_ = json.Unmarshal(raw, &hs)
			return hs
		},
		func(v any, err error) {
			h, _ := v.([]Highlight)
			done(h, err)
		})
}

// PrepareRename asks whether the symbol at pos can be renamed and what
// its name is: the range to edit, "" if it can't be renamed there. A
// server without the request says nothing: ok is false and the caller
// goes on without it.
func (c *Client) PrepareRename(path string, pos Position, done func(r *Range, placeholder string, supported bool, err error)) {
	c.mu.Lock()
	ready, can := c.ready, c.prepareRename
	c.mu.Unlock()
	if !ready || !can {
		c.post(func() { done(nil, "", false, nil) })
		return
	}
	c.conn.Call("textDocument/prepareRename", textDocPos(path, pos), func(raw json.RawMessage, err error) {
		c.post(func() {
			if err != nil {
				done(nil, "", true, err)
				return
			}
			var res struct {
				Range       *Range `json:"range"`
				Placeholder string `json:"placeholder"`
				Start       *Position
				End         *Position
			}
			if string(raw) == "null" || json.Unmarshal(raw, &res) != nil {
				done(nil, "", true, nil)
				return
			}
			if res.Range == nil {
				// a bare Range
				var r Range
				if json.Unmarshal(raw, &r) == nil {
					res.Range = &r
				}
			}
			done(res.Range, res.Placeholder, true, nil)
		})
	})
}

// CodeAction is something the server offers to do at a place: a fix, a
// refactoring. It carries edits, a command to run, or both.
type CodeAction struct {
	Title   string
	Kind    string
	Edits   map[string][]TextEdit
	Command string
	Args    json.RawMessage
	// raw is the whole action, for resolving it if it has no edit yet
	raw       json.RawMessage
	NeedsLazy bool
}

// codeActions decodes a textDocument/codeAction answer: a mix of Command
// and CodeAction.
func codeActions(raw json.RawMessage) []CodeAction {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	var out []CodeAction
	for _, item := range list {
		var a struct {
			Title    string          `json:"title"`
			Kind     string          `json:"kind"`
			Edit     json.RawMessage `json:"edit"`
			Command  json.RawMessage `json:"command"`
			Disabled *struct{}       `json:"disabled"`
		}
		if json.Unmarshal(item, &a) != nil || a.Title == "" || a.Disabled != nil {
			continue
		}
		ca := CodeAction{Title: a.Title, Kind: a.Kind, raw: item}
		// "command" is a string for a bare Command, an object inside an action
		var bare string
		if json.Unmarshal(a.Command, &bare) == nil && bare != "" {
			var c struct {
				Arguments json.RawMessage `json:"arguments"`
			}
			_ = json.Unmarshal(item, &c)
			ca.Command, ca.Args = bare, c.Arguments
		} else if len(a.Command) > 0 {
			var c struct {
				Command   string          `json:"command"`
				Arguments json.RawMessage `json:"arguments"`
			}
			if json.Unmarshal(a.Command, &c) == nil {
				ca.Command, ca.Args = c.Command, c.Arguments
			}
		}
		if len(a.Edit) > 0 {
			ca.Edits = workspaceEdit(a.Edit)
		} else if ca.Command == "" {
			ca.NeedsLazy = true
		}
		out = append(out, ca)
	}
	return out
}

// CodeActions asks what can be done on the range, with the diagnostics
// there so fixes for them are offered.
func (c *Client) CodeActions(path string, rng Range, diags []Diagnostic, done func([]CodeAction, error)) {
	if diags == nil {
		diags = []Diagnostic{}
	}
	c.request("textDocument/codeAction", func() bool { return c.caps.CodeAction },
		map[string]any{
			"textDocument": map[string]string{"uri": URI(path)},
			"range":        rng,
			"context":      map[string]any{"diagnostics": diags},
		},
		func(raw json.RawMessage) any { return codeActions(raw) },
		func(v any, err error) {
			a, _ := v.([]CodeAction)
			done(a, err)
		})
}

// Resolve fills in the edit of an action that came without one.
func (c *Client) Resolve(a CodeAction, done func(CodeAction, error)) {
	c.mu.Lock()
	ready := c.ready
	c.mu.Unlock()
	if !ready {
		done(a, ErrStarting)
		return
	}
	c.conn.Call("codeAction/resolve", json.RawMessage(a.raw), func(raw json.RawMessage, err error) {
		c.post(func() {
			if err != nil {
				done(a, err)
				return
			}
			got := codeActions(json.RawMessage("[" + string(raw) + "]"))
			if len(got) == 0 {
				done(a, fmt.Errorf("the server couldn't resolve %q", a.Title))
				return
			}
			got[0].Title = a.Title
			done(got[0], nil)
		})
	})
}

// ExecuteCommand runs a server command; edits it makes come back through
// OnApplyEdit.
func (c *Client) ExecuteCommand(command string, args json.RawMessage, done func(error)) {
	params := map[string]any{"command": command}
	if len(args) > 0 {
		params["arguments"] = args
	}
	c.conn.Call("workspace/executeCommand", params, func(_ json.RawMessage, err error) {
		c.post(func() { done(err) })
	})
}
