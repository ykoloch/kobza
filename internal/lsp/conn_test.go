package lsp

import (
	"bufio"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// peer is the other end of a Conn in a test: a pair of pipes and a way to
// read what the Conn sent and to send things to it.
type peer struct {
	in  *bufio.Reader  // what the Conn wrote
	out io.WriteCloser // what the Conn reads
	cw  io.Closer
}

type recorder struct {
	notes chan string
	reqs  chan string
	reply any
	err   error
}

func (r *recorder) Notification(method string, params json.RawMessage) {
	r.notes <- method + " " + string(params)
}

func (r *recorder) Request(method string, params json.RawMessage) (any, error) {
	r.reqs <- method
	return r.reply, r.err
}

func newPair(t *testing.T, h Handler) (*Conn, *peer) {
	t.Helper()
	// the Conn reads from serverToClient and writes to clientToServer
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	conn := NewConn(cr, cw, h)
	t.Cleanup(func() { _ = sw.Close(); _ = cw.Close() })
	return conn, &peer{in: bufio.NewReader(sr), out: sw, cw: cw}
}

func (p *peer) send(t *testing.T, body string) {
	t.Helper()
	_, err := io.WriteString(p.out, "Content-Length: "+strconv.Itoa(len(body))+"\r\n\r\n"+body)
	require.NoError(t, err)
}

func (p *peer) read(t *testing.T) message {
	t.Helper()
	body, err := readFrame(p.in)
	require.NoError(t, err)
	var m message
	require.NoError(t, json.Unmarshal(body, &m))
	return m
}

func wait[T any](t *testing.T, ch chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(2 * time.Second):
		t.Fatal("timed out")
		panic("unreachable")
	}
}

// A call goes out framed, with an id; the reply with that id reaches its
// callback, and the result is the raw JSON.
func TestCallAndReply(t *testing.T) {
	conn, p := newPair(t, &recorder{})
	type res struct {
		raw json.RawMessage
		err error
	}
	got := make(chan res, 1)

	go conn.Call("x/y", map[string]int{"a": 1}, func(raw json.RawMessage, err error) { got <- res{raw, err} })
	m := p.read(t)
	require.Equal(t, "x/y", m.Method)
	require.JSONEq(t, `{"a":1}`, string(m.Params))

	p.send(t, `{"jsonrpc":"2.0","id":`+string(*m.ID)+`,"result":{"ok":true}}`)
	r := wait(t, got)
	require.NoError(t, r.err)
	require.JSONEq(t, `{"ok":true}`, string(r.raw))
}

// An error reply reaches the callback as an error.
func TestCallError(t *testing.T) {
	conn, p := newPair(t, &recorder{})
	got := make(chan error, 1)
	go conn.Call("x", nil, func(_ json.RawMessage, err error) { got <- err })
	m := p.read(t)
	p.send(t, `{"jsonrpc":"2.0","id":`+string(*m.ID)+`,"error":{"code":-32601,"message":"nope"}}`)

	var re *ResponseError
	require.ErrorAs(t, wait(t, got), &re)
	require.Equal(t, -32601, re.Code)
}

// Replies find their calls by id, in any order.
func TestRepliesOutOfOrder(t *testing.T) {
	conn, p := newPair(t, &recorder{})
	got := make(chan string, 2)
	go conn.Call("a", nil, func(raw json.RawMessage, _ error) { got <- "a:" + string(raw) })
	first := p.read(t)
	go conn.Call("b", nil, func(raw json.RawMessage, _ error) { got <- "b:" + string(raw) })
	second := p.read(t)

	p.send(t, `{"jsonrpc":"2.0","id":`+string(*second.ID)+`,"result":2}`)
	require.Equal(t, "b:2", wait(t, got))
	p.send(t, `{"jsonrpc":"2.0","id":`+string(*first.ID)+`,"result":1}`)
	require.Equal(t, "a:1", wait(t, got))
}

// A notification from the other side goes to the handler; a request is
// answered with the handler's result under the request's id, or its error.
func TestIncoming(t *testing.T) {
	rec := &recorder{notes: make(chan string, 1), reqs: make(chan string, 1), reply: map[string]int{"n": 7}}
	_, p := newPair(t, rec)

	p.send(t, `{"jsonrpc":"2.0","method":"window/logMessage","params":{"m":1}}`)
	require.Equal(t, `window/logMessage {"m":1}`, wait(t, rec.notes))

	p.send(t, `{"jsonrpc":"2.0","id":9,"method":"workspace/configuration","params":{}}`)
	require.Equal(t, "workspace/configuration", wait(t, rec.reqs))
	m := p.read(t)
	require.Equal(t, "9", string(*m.ID))
	require.JSONEq(t, `{"n":7}`, string(m.Result))
}

// A handler's error goes back as a JSON-RPC error: its own code if it is
// one, else an internal error; a nil result still answers with null.
func TestIncomingErrors(t *testing.T) {
	rec := &recorder{reqs: make(chan string, 3), err: &ResponseError{Code: -32601, Message: "no"}}
	_, p := newPair(t, rec)
	p.send(t, `{"jsonrpc":"2.0","id":1,"method":"m"}`)
	m := p.read(t)
	require.Equal(t, -32601, m.Error.Code)

	rec.err = io.ErrUnexpectedEOF
	p.send(t, `{"jsonrpc":"2.0","id":2,"method":"m"}`)
	require.Equal(t, codeInternalError, p.read(t).Error.Code)

	rec.err, rec.reply = nil, nil
	p.send(t, `{"jsonrpc":"2.0","id":3,"method":"m"}`)
	m = p.read(t)
	require.Nil(t, m.Error)
	require.Equal(t, "null", string(m.Result))
}

// When the stream ends, the calls still waiting get ErrClosed, and so
// does any call after it.
func TestClosed(t *testing.T) {
	conn, p := newPair(t, &recorder{})
	got := make(chan error, 1)
	go conn.Call("x", nil, func(_ json.RawMessage, err error) { got <- err })
	p.read(t)
	require.NoError(t, p.out.Close())
	require.ErrorIs(t, wait(t, got), ErrClosed)

	after := make(chan error, 1)
	conn.Call("y", nil, func(_ json.RawMessage, err error) { after <- err })
	require.ErrorIs(t, wait(t, after), ErrClosed)
	require.ErrorIs(t, conn.Notify("z", nil), ErrClosed)
}

// Other headers are ignored, and a body split over reads is put together.
func TestFraming(t *testing.T) {
	body, err := readFrame(bufio.NewReader(strings.NewReader("Content-Type: x\r\ncontent-length: 7\r\n\r\n{\"a\":1}")))
	require.NoError(t, err)
	require.Equal(t, `{"a":1}`, string(body))

	_, err = readFrame(bufio.NewReader(strings.NewReader("Foo: bar\r\n\r\n{}")))
	require.Error(t, err, "no Content-Length")
}
