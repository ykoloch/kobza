// Package lsp is a language server client: JSON-RPC over a process's
// stdio (conn.go, generic enough for a debug adapter to reuse), the
// protocol's types (protocol.go) and the client that speaks it (client.go).
package lsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

// ErrClosed is what a call gets when the connection ends before the reply.
var ErrClosed = errors.New("lsp: connection closed")

// ResponseError is a JSON-RPC error the other side answered with.
type ResponseError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *ResponseError) Error() string {
	return fmt.Sprintf("lsp error %d: %s", e.Code, e.Message)
}

// JSON-RPC error codes the client answers with.
const (
	codeMethodNotFound = -32601
	codeInternalError  = -32603
)

// Handler gets what the other side starts: notifications, and requests
// that want an answer. Both run on the connection's reader goroutine, so
// they must not block on a Call's reply.
type Handler interface {
	Notification(method string, params json.RawMessage)
	// Request returns the result to answer with, or an error: a
	// *ResponseError goes out as it is, any other as an internal error.
	Request(method string, params json.RawMessage) (any, error)
}

// message is any JSON-RPC message: which fields are set tells the kind.
type message struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method,omitempty"`
	Params  json.RawMessage  `json:"params,omitempty"`
	Result  json.RawMessage  `json:"result,omitempty"`
	Error   *ResponseError   `json:"error,omitempty"`
}

// Conn is a JSON-RPC 2.0 connection with Content-Length framing, as the
// language server protocol has it.
type Conn struct {
	w       io.Writer
	handler Handler

	mu      sync.Mutex // guards the fields below and serializes writes
	nextID  int64
	pending map[int64]func(json.RawMessage, error)
	closed  bool
}

// NewConn starts reading from r on its own goroutine, writing to w. The
// connection ends when r does; the calls still waiting get ErrClosed.
func NewConn(r io.Reader, w io.Writer, h Handler) *Conn {
	c := &Conn{w: w, handler: h, pending: map[int64]func(json.RawMessage, error){}}
	go c.read(bufio.NewReader(r))
	return c
}

// Call sends a request; done gets the reply, on the reader goroutine.
func (c *Conn) Call(method string, params any, done func(json.RawMessage, error)) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		done(nil, ErrClosed)
		return
	}
	c.nextID++
	id := c.nextID
	c.pending[id] = done
	err := c.writeLocked(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		delete(c.pending, id)
	}
	c.mu.Unlock()
	if err != nil {
		done(nil, err)
	}
}

// Notify sends a notification: no reply is expected.
func (c *Conn) Notify(method string, params any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return ErrClosed
	}
	return c.writeLocked(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

// writeLocked frames and writes one message; c.mu is held.
func (c *Conn) writeLocked(msg any) error {
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(c.w, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
		return err
	}
	_, err = c.w.Write(body)
	return err
}

// read dispatches what comes in until the stream ends.
func (c *Conn) read(r *bufio.Reader) {
	for {
		body, err := readFrame(r)
		if err != nil {
			c.shutdown()
			return
		}
		var m message
		if json.Unmarshal(body, &m) != nil {
			continue // not JSON-RPC: nothing to answer
		}
		switch {
		case m.Method != "" && m.ID != nil:
			c.answer(m)
		case m.Method != "":
			c.handler.Notification(m.Method, m.Params)
		case m.ID != nil:
			c.reply(m)
		}
	}
}

// reply hands a response to the call that waits for it.
func (c *Conn) reply(m message) {
	id, err := strconv.ParseInt(string(*m.ID), 10, 64)
	if err != nil {
		return
	}
	c.mu.Lock()
	done := c.pending[id]
	delete(c.pending, id)
	c.mu.Unlock()
	if done == nil {
		return
	}
	if m.Error != nil {
		done(nil, m.Error)
		return
	}
	done(m.Result, nil)
}

// answer runs a request the other side made and sends the reply.
func (c *Conn) answer(m message) {
	result, err := c.handler.Request(m.Method, m.Params)
	reply := map[string]any{"jsonrpc": "2.0", "id": m.ID}
	var re *ResponseError
	switch {
	case errors.As(err, &re):
		reply["error"] = re
	case err != nil:
		reply["error"] = &ResponseError{Code: codeInternalError, Message: err.Error()}
	default:
		// a null result is still a result: the key must be there
		reply["result"] = result
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		_ = c.writeLocked(reply)
	}
}

// shutdown fails every call still waiting.
func (c *Conn) shutdown() {
	c.mu.Lock()
	c.closed = true
	pending := c.pending
	c.pending = map[int64]func(json.RawMessage, error){}
	c.mu.Unlock()
	for _, done := range pending {
		done(nil, ErrClosed)
	}
}

// readFrame reads one message's body: the headers up to the blank line,
// of which Content-Length is the one that matters, then that many bytes.
func readFrame(r *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if name, value, ok := strings.Cut(line, ":"); ok && strings.EqualFold(name, "Content-Length") {
			if length, err = strconv.Atoi(strings.TrimSpace(value)); err != nil {
				return nil, err
			}
		}
	}
	if length < 0 {
		return nil, errors.New("lsp: frame without Content-Length")
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(body), nil
}
