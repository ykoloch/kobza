package lsp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// ErrStarting is what a request gets before the handshake is done.
var ErrStarting = errors.New("the language server is still starting")

// Client is one language server: a process, a connection to it, and the
// documents it was told about. Methods are called from the UI goroutine;
// answers come back through the post function given to Start, so they too
// run there.
type Client struct {
	cmd  *exec.Cmd
	conn *Conn
	post func(func())
	// OnDiagnostics is called, on the UI goroutine, when the server
	// publishes a file's diagnostics (an empty list clears them).
	OnDiagnostics func(path string, ds []Diagnostic)
	// OnApplyEdit is called, on the UI goroutine, when the server asks the
	// editor to make edits (after a code action's command).
	OnApplyEdit func(edits map[string][]TextEdit)

	mu       sync.Mutex
	ready    bool
	queue    []func() // notifications waiting for the handshake
	enc      Encoding
	docs     map[string]int // open documents' versions, by URI
	triggers []string
	settings Settings
	caps     struct {
		Hover, Definition, References, Declaration, TypeDefinition, Implementation bool
		DocumentSymbol, WorkspaceSymbol, Rename, Formatting, Completion, InlayHint bool
		SignatureHelp, CodeAction, DocumentHighlight                               bool
	}
	sigTriggers   []string
	prepareRename bool
	syncKind      int               // 2: the server takes ranged changes
	sent          map[string][]byte // what each server document was last told
}

// Start runs the server and begins the handshake; it doesn't wait for it:
// what is sent before the server answers is held back and goes out after.
// root is the workspace folder.
func Start(argv []string, root string, post func(func())) (*Client, error) {
	return StartWith(argv, root, post, Settings{})
}

// StartWith is Start with the settings the server gets: as its
// initialization options, and as the answer to its configuration requests.
func StartWith(argv []string, root string, post func(func()), set Settings) (*Client, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = root
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := &Client{cmd: cmd, post: post, docs: map[string]int{}, sent: map[string][]byte{}, settings: set}
	c.conn = NewConn(stdout, stdin, (*handler)(c))
	c.conn.Call("initialize", map[string]any{
		"processId":             os.Getpid(),
		"clientInfo":            map[string]string{"name": "kobza"},
		"initializationOptions": set.Init,
		"rootUri":               URI(root),
		"workspaceFolders": []map[string]string{
			{"uri": URI(root), "name": "root"},
		},
		"capabilities": map[string]any{
			"general": map[string]any{"positionEncodings": []string{"utf-8", "utf-16"}},
			"textDocument": map[string]any{
				"synchronization":    map[string]any{"didSave": true},
				"publishDiagnostics": map[string]any{"tagSupport": map[string]any{"valueSet": []int{1, 2}}},
				"hover":              map[string]any{"contentFormat": []string{"plaintext", "markdown"}},
				"definition":         map[string]any{"linkSupport": true},
				"declaration":        map[string]any{"linkSupport": true},
				"typeDefinition":     map[string]any{"linkSupport": true},
				"implementation":     map[string]any{"linkSupport": true},
				"references":         map[string]any{},
				"documentSymbol":     map[string]any{"hierarchicalDocumentSymbolSupport": true},
				"rename":             map[string]any{"prepareSupport": true},
				"formatting":         map[string]any{},
				"inlayHint":          map[string]any{},
				"signatureHelp": map[string]any{"signatureInformation": map[string]any{
					"documentationFormat": []string{"plaintext"}, "activeParameterSupport": true,
					"parameterInformation": map[string]any{"labelOffsetSupport": false},
				}},
				"documentHighlight": map[string]any{},
				"codeAction": map[string]any{
					"codeActionLiteralSupport": map[string]any{"codeActionKind": map[string]any{
						"valueSet": []string{"quickfix", "refactor", "refactor.extract", "refactor.inline", "refactor.rewrite", "source", "source.organizeImports"},
					}},
					"resolveSupport": map[string]any{"properties": []string{"edit"}},
				},
				"completion": map[string]any{"completionItem": map[string]any{
					"snippetSupport": false, "documentationFormat": []string{"plaintext"},
				}},
			},
			"workspace": map[string]any{"workspaceFolders": true, "configuration": true, "applyEdit": true, "workspaceEdit": map[string]any{"documentChanges": true}},
		},
	}, func(raw json.RawMessage, err error) { c.post(func() { c.initialized(raw, err) }) })
	return c, nil
}

// initialized finishes the handshake: reads what the server can do, says
// "initialized", and sends what was held back.
func (c *Client) initialized(raw json.RawMessage, err error) {
	if err != nil {
		return
	}
	var res struct {
		Capabilities map[string]json.RawMessage `json:"capabilities"`
	}
	_ = json.Unmarshal(raw, &res)
	on := func(name string) bool {
		v, ok := res.Capabilities[name]
		return ok && string(v) != "false" && string(v) != "null"
	}
	var enc string
	_ = json.Unmarshal(res.Capabilities["positionEncoding"], &enc)

	c.mu.Lock()
	if enc == "utf-8" {
		c.enc = UTF8
	}
	var ts struct {
		Change int `json:"change"`
	}
	if json.Unmarshal(res.Capabilities["textDocumentSync"], &ts) != nil {
		_ = json.Unmarshal(res.Capabilities["textDocumentSync"], &ts.Change) // a bare number
	}
	c.syncKind = ts.Change
	c.caps.Hover = on("hoverProvider")
	c.caps.Definition = on("definitionProvider")
	c.caps.References = on("referencesProvider")
	c.caps.Declaration = on("declarationProvider")
	c.caps.TypeDefinition = on("typeDefinitionProvider")
	c.caps.Implementation = on("implementationProvider")
	c.caps.DocumentSymbol = on("documentSymbolProvider")
	c.caps.WorkspaceSymbol = on("workspaceSymbolProvider")
	c.caps.Rename = on("renameProvider")
	c.caps.Formatting = on("documentFormattingProvider")
	c.caps.Completion = on("completionProvider")
	c.caps.InlayHint = on("inlayHintProvider")
	c.caps.SignatureHelp = on("signatureHelpProvider")
	c.caps.CodeAction = on("codeActionProvider")
	c.caps.DocumentHighlight = on("documentHighlightProvider")
	var rp struct {
		Prepare bool `json:"prepareProvider"`
	}
	_ = json.Unmarshal(res.Capabilities["renameProvider"], &rp)
	c.prepareRename = rp.Prepare
	var sp struct {
		Triggers  []string `json:"triggerCharacters"`
		Retrigger []string `json:"retriggerCharacters"`
	}
	_ = json.Unmarshal(res.Capabilities["signatureHelpProvider"], &sp)
	c.sigTriggers = append(sp.Triggers, sp.Retrigger...)
	var cp struct {
		Triggers []string `json:"triggerCharacters"`
	}
	_ = json.Unmarshal(res.Capabilities["completionProvider"], &cp)
	c.triggers = cp.Triggers
	c.ready = true
	queue := c.queue
	c.queue = nil
	c.mu.Unlock()

	_ = c.conn.Notify("initialized", map[string]any{})
	for _, send := range queue {
		send()
	}
}

// Encoding is how this server counts columns; known after the handshake.
func (c *Client) Encoding() Encoding {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.enc
}

// notify sends now, or after the handshake.
func (c *Client) notify(method string, params any) {
	send := func() { _ = c.conn.Notify(method, params) }
	c.mu.Lock()
	if !c.ready {
		c.queue = append(c.queue, send)
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	send()
}

// Open tells the server about a document; Change sends its whole new
// text (a change without a range replaces everything, which every server
// takes); Save and Close are as they say.
func (c *Client) Open(path, languageID string, content []byte) {
	c.mu.Lock()
	c.docs[URI(path)] = 1
	c.sent[URI(path)] = append([]byte(nil), content...)
	c.mu.Unlock()
	c.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": URI(path), "languageId": languageID, "version": 1, "text": string(content),
	}})
}

func (c *Client) Change(path string, content []byte) {
	uri := URI(path)
	c.mu.Lock()
	c.docs[uri]++
	version := c.docs[uri]
	old, known := c.sent[uri]
	incremental := c.syncKind == 2 && known
	enc := c.enc
	c.sent[uri] = append(old[:0:0], content...)
	c.mu.Unlock()
	var changes any = []map[string]string{{"text": string(content)}}
	if incremental {
		ch := diffChange(old, content, enc)
		if ch == nil {
			return // nothing differs from what the server has
		}
		changes = []*change{ch}
	}
	c.notify("textDocument/didChange", map[string]any{
		"textDocument":   map[string]any{"uri": uri, "version": version},
		"contentChanges": changes,
	})
}

func (c *Client) Save(path string) {
	c.notify("textDocument/didSave", map[string]any{"textDocument": map[string]string{"uri": URI(path)}})
}

func (c *Client) Close(path string) {
	uri := URI(path)
	c.mu.Lock()
	delete(c.sent, uri)
	delete(c.docs, uri)
	c.mu.Unlock()
	c.notify("textDocument/didClose", map[string]any{"textDocument": map[string]string{"uri": uri}})
}

// Kind of a goto request.
type Kind string

const (
	Definition     Kind = "definition"
	Declaration    Kind = "declaration"
	TypeDefinition Kind = "typeDefinition"
	Implementation Kind = "implementation"
	References     Kind = "references"
)

// Goto asks where the symbol at pos is defined, declared, typed,
// implemented or referenced; done gets the places, on the UI goroutine.
func (c *Client) Goto(kind Kind, path string, pos Position, done func([]Location, error)) {
	c.mu.Lock()
	ready := c.ready
	ok := map[Kind]bool{
		Definition: c.caps.Definition, Declaration: c.caps.Declaration, TypeDefinition: c.caps.TypeDefinition,
		Implementation: c.caps.Implementation, References: c.caps.References,
	}[kind]
	c.mu.Unlock()
	switch {
	case !ready:
		done(nil, ErrStarting)
		return
	case !ok:
		done(nil, fmt.Errorf("the language server can't do %s", kind))
		return
	}
	params := map[string]any{
		"textDocument": map[string]string{"uri": URI(path)},
		"position":     pos,
	}
	if kind == References {
		params["context"] = map[string]bool{"includeDeclaration": true}
	}
	c.conn.Call("textDocument/"+string(kind), params, func(raw json.RawMessage, err error) {
		c.post(func() {
			if err != nil {
				done(nil, err)
				return
			}
			done(locations(raw), nil)
		})
	})
}

// Hover asks for the documentation of the symbol at pos; "" if none.
func (c *Client) Hover(path string, pos Position, done func(string, error)) {
	c.mu.Lock()
	ready, ok := c.ready, c.caps.Hover
	c.mu.Unlock()
	switch {
	case !ready:
		done("", ErrStarting)
		return
	case !ok:
		done("", fmt.Errorf("the language server has no hover"))
		return
	}
	c.conn.Call("textDocument/hover", map[string]any{
		"textDocument": map[string]string{"uri": URI(path)},
		"position":     pos,
	}, func(raw json.RawMessage, err error) {
		c.post(func() {
			if err != nil {
				done("", err)
				return
			}
			done(hoverText(raw), nil)
		})
	})
}

// request is the shape of the calls below: check the server can do it,
// send, and hand the decoded answer to done on the UI goroutine.
func (c *Client) request(method string, can func() bool, params any, decode func(json.RawMessage) any, done func(any, error)) {
	c.mu.Lock()
	ready, ok := c.ready, can()
	c.mu.Unlock()
	switch {
	case !ready:
		done(nil, ErrStarting)
		return
	case !ok:
		done(nil, fmt.Errorf("the language server can't do that"))
		return
	}
	c.conn.Call(method, params, func(raw json.RawMessage, err error) {
		c.post(func() {
			if err != nil {
				done(nil, err)
				return
			}
			done(decode(raw), nil)
		})
	})
}

// DocumentSymbols asks for the symbols of a file, nested as the server
// has them.
func (c *Client) DocumentSymbols(path string, done func([]Symbol, error)) {
	uri := URI(path)
	c.request("textDocument/documentSymbol", func() bool { return c.caps.DocumentSymbol },
		map[string]any{"textDocument": map[string]string{"uri": uri}},
		func(raw json.RawMessage) any { return symbols(raw, uri) },
		func(v any, err error) {
			s, _ := v.([]Symbol)
			done(s, err)
		})
}

// WorkspaceSymbols asks for the symbols of the project matching query.
func (c *Client) WorkspaceSymbols(query string, done func([]Symbol, error)) {
	c.request("workspace/symbol", func() bool { return c.caps.WorkspaceSymbol },
		map[string]any{"query": query},
		func(raw json.RawMessage) any { return symbols(raw, "") },
		func(v any, err error) {
			s, _ := v.([]Symbol)
			done(s, err)
		})
}

// Rename asks what to change to give the symbol at pos another name: the
// edits of each file, by URI.
func (c *Client) Rename(path string, pos Position, name string, done func(map[string][]TextEdit, error)) {
	c.request("textDocument/rename", func() bool { return c.caps.Rename },
		map[string]any{"textDocument": map[string]string{"uri": URI(path)}, "position": pos, "newName": name},
		func(raw json.RawMessage) any { return workspaceEdit(raw) },
		func(v any, err error) {
			e, _ := v.(map[string][]TextEdit)
			done(e, err)
		})
}

// CanFormat reports whether the server formats whole documents.
func (c *Client) CanFormat() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ready && c.caps.Formatting
}

// Format asks the server how to format a document and waits for the
// answer, up to timeout: it is for writing a file, which must not go on
// before the text is final. Not from the goroutine that runs post'ed
// functions' consumers waiting on it, since the reply is read elsewhere.
func (c *Client) Format(path string, tabSize int, insertSpaces bool, timeout time.Duration) ([]TextEdit, error) {
	if !c.CanFormat() {
		return nil, ErrStarting
	}
	type result struct {
		edits []TextEdit
		err   error
	}
	done := make(chan result, 1)
	c.conn.Call("textDocument/formatting", map[string]any{
		"textDocument": map[string]string{"uri": URI(path)},
		"options":      map[string]any{"tabSize": tabSize, "insertSpaces": insertSpaces},
	}, func(raw json.RawMessage, err error) {
		var edits []TextEdit
		if err == nil && len(raw) > 0 && string(raw) != "null" {
			err = json.Unmarshal(raw, &edits)
		}
		done <- result{edits, err}
	})
	select {
	case r := <-done:
		return r.edits, r.err
	case <-time.After(timeout):
		return nil, errors.New("the language server didn't format in time")
	}
}

// Shutdown asks the server to stop, and kills it if it doesn't within a
// moment. Blocks for that moment at most.
func (c *Client) Shutdown() {
	gone := make(chan struct{})
	go func() { _ = c.cmd.Wait(); close(gone) }()
	c.conn.Call("shutdown", nil, func(json.RawMessage, error) { _ = c.conn.Notify("exit", nil) })
	select {
	case <-gone:
	case <-time.After(time.Second):
		_ = c.cmd.Process.Kill()
	}
}

// handler is what the server starts: the Client answers as a Handler.
type handler Client

func (h *handler) Notification(method string, params json.RawMessage) {
	if method != "textDocument/publishDiagnostics" {
		return
	}
	var p struct {
		URI         string       `json:"uri"`
		Diagnostics []Diagnostic `json:"diagnostics"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	path, ok := Path(p.URI)
	if !ok {
		return
	}
	c := (*Client)(h)
	c.post(func() {
		if c.OnDiagnostics != nil {
			c.OnDiagnostics(path, p.Diagnostics)
		}
	})
}

func (h *handler) Request(method string, params json.RawMessage) (any, error) {
	switch method {
	case "workspace/configuration":
		var p struct {
			Items []struct {
				Section string `json:"section"`
			} `json:"items"`
		}
		_ = json.Unmarshal(params, &p)
		out := make([]any, len(p.Items)) // null for a section nobody set
		for i, it := range p.Items {
			out[i] = (*Client)(h).settings.Sections[it.Section]
		}
		return out, nil
	case "workspace/applyEdit":
		var p struct {
			Edit json.RawMessage `json:"edit"`
		}
		_ = json.Unmarshal(params, &p)
		c := (*Client)(h)
		edits := workspaceEdit(p.Edit)
		c.post(func() {
			if c.OnApplyEdit != nil {
				c.OnApplyEdit(edits)
			}
		})
		return map[string]bool{"applied": c.OnApplyEdit != nil}, nil
	case "client/registerCapability", "client/unregisterCapability",
		"window/workDoneProgress/create", "window/showMessageRequest", "workspace/diagnostic/refresh":
		return nil, nil
	}
	return nil, &ResponseError{Code: codeMethodNotFound, Message: "unsupported: " + method}
}

// NewTestClient is a Client that talks to nobody, for tests of code that
// only reads its encoding.
func NewTestClient() *Client { return &Client{docs: map[string]int{}, sent: map[string][]byte{}} }
