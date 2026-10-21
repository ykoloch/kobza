package text

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuffer(t *testing.T) {
	b := New([]byte("hello"))
	require.Equal(t, 5, b.Len())
	require.Equal(t, "hello", b.String())
}

func TestNilBuffer(t *testing.T) {
	b := New(nil)
	require.Equal(t, 0, b.Len())
	require.Equal(t, "", b.String())
}

func TestLocate(t *testing.T) {
	hello := piece{original, 0, 5}
	world := piece{add, 0, 5}
	b := Buffer{
		original: []byte("hello"),
		add:      []byte("world"),
		pieces:   []piece{hello, world},
	}

	i, l := b.locate(0)
	require.Equal(t, 0, i)
	require.Equal(t, 0, l)

	i, l = b.locate(4)
	require.Equal(t, 0, i)
	require.Equal(t, 4, l)

	i, l = b.locate(5)
	require.Equal(t, 1, i)
	require.Equal(t, 0, l)

	i, l = b.locate(10)
	require.Equal(t, 2, i)
	require.Equal(t, 0, l)
}

func TestInsert(t *testing.T) {
	cases := []struct {
		name    string
		initial []byte
		offset  int
		insert  []byte
		want    string
	}{
		{"into empty", nil, 0, []byte("hi"), "hi"},
		{"at end", []byte("hello"), 5, []byte("!"), "hello!"},
		{"at start", []byte("hello"), 0, []byte(">"), ">hello"},
		{"in middle", []byte("hello"), 2, []byte("XYZ"), "heXYZllo"},
		{"middle of word", []byte("helloworld"), 5, []byte("XYZ"), "helloXYZworld"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := New(c.initial)
			b.Insert(c.offset, c.insert)
			require.Equal(t, c.want, b.String())
			require.Equal(t, len(c.want), b.Len())
		})
	}
}

func TestInsertSequential(t *testing.T) {
	b := New([]byte("hello"))
	b.Insert(5, []byte("!"))
	b.Insert(0, []byte(">"))
	require.Equal(t, ">hello!", b.String())
	require.Equal(t, 7, b.Len())
}

// Splits a piece that lives in the add buffer, so left/right must inherit
// src == add (not original).
func TestInsertSplitAddPiece(t *testing.T) {
	b := New([]byte("hello"))
	b.Insert(5, []byte("world")) // -> "helloworld", "world" is one add piece
	b.Insert(7, []byte("XYZ"))   // splits the add piece at local 2
	require.Equal(t, "hellowoXYZrld", b.String())
	require.Equal(t, 13, b.Len())
}

func TestDelete(t *testing.T) {
	cases := []struct {
		name       string
		initial    []byte
		start, end int
		want       string
	}{
		{"empty range is no-op", []byte("hello"), 2, 2, "hello"},
		{"whole buffer", []byte("hello"), 0, 5, ""},
		{"prefix", []byte("hello"), 0, 2, "llo"},
		{"suffix", []byte("hello"), 3, 5, "hel"},
		{"middle of one piece", []byte("hello"), 1, 4, "ho"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := New(c.initial)
			b.Delete(c.start, c.end)
			require.Equal(t, c.want, b.String())
			require.Equal(t, len(c.want), b.Len())
		})
	}
}

// Range starts in one piece and ends in another: both pieces get trimmed,
// nothing in between survives.
func TestDeleteAcrossPieces(t *testing.T) {
	b := New([]byte("helloworld"))
	b.Insert(5, []byte("XYZ")) // [hello][XYZ][world]
	b.Delete(3, 10)            // "hel|loXYZwo|rld"
	require.Equal(t, "helrld", b.String())
	require.Equal(t, 6, b.Len())
}

// Range covers exactly one piece, edge to edge. The piece must vanish
// entirely — no zero-length leftovers in the piece list.
func TestDeleteWholePiece(t *testing.T) {
	b := New([]byte("helloworld"))
	b.Insert(5, []byte("XYZ")) // [hello][XYZ][world]
	b.Delete(5, 8)
	require.Equal(t, "helloworld", b.String())
	require.Len(t, b.pieces, 2)
}

// scanLineStarts is the oracle: the slow, obviously-correct full scan.
// Incremental updates must always agree with it.
func scanLineStarts(b []byte) []int {
	starts := []int{0}
	for i, c := range b {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func TestNewLineStarts(t *testing.T) {
	cases := []struct {
		name    string
		initial []byte
		want    []int
	}{
		{"empty buffer has one line", nil, []int{0}},
		{"no newline", []byte("abc"), []int{0}},
		{"one newline", []byte("ab\ncd"), []int{0, 3}},
		{"two newlines", []byte("a\nb\nc"), []int{0, 2, 4}},
		{"trailing newline", []byte("ab\n"), []int{0, 3}},
		{"empty lines", []byte("\n\n"), []int{0, 1, 2}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := New(c.initial)
			require.Equal(t, c.want, b.lineStarts)
		})
	}
}

// All cases start from "ab\ncd" -> lineStarts [0, 3].
// "shift" cases insert text without '\n': only existing starts move.
// "new" cases insert text with '\n': starts move AND new ones appear.
func TestInsertLineStarts(t *testing.T) {
	cases := []struct {
		name   string
		offset int
		insert string
		want   []int
	}{
		{"shift before line start", 1, "XY", []int{0, 5}},
		{"shift at buffer start", 0, "XY", []int{0, 5}},
		{"shift at line start", 3, "XY", []int{0, 3}},
		{"shift at end", 5, "XY", []int{0, 3}},
		{"new in middle", 1, "\n", []int{0, 2, 4}},
		{"new at line start", 3, "x\n", []int{0, 3, 5}},
		{"new several at end", 5, "\n\n", []int{0, 3, 6, 7}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := New([]byte("ab\ncd"))
			b.Insert(c.offset, []byte(c.insert))
			require.Equal(t, c.want, b.lineStarts)
			require.Equal(t, scanLineStarts(b.Bytes()), b.lineStarts)
		})
	}
}

// A run of edits checked against the oracle after every step.
func TestInsertLineStartsSequential(t *testing.T) {
	b := New(nil)
	edits := []struct {
		offset int
		text   string
	}{
		{0, "hello"},
		{5, "\nworld"},
		{0, "// top\n"},
		{7, "\n\n"},
		{12, "X\nY"},
	}
	for _, e := range edits {
		b.Insert(e.offset, []byte(e.text))
		require.Equal(t, scanLineStarts(b.Bytes()), b.lineStarts, "after Insert(%d, %q)", e.offset, e.text)
	}
}
