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
