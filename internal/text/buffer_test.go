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
		[]byte("hello"),
		[]byte("world"),
		[]piece{hello, world},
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
