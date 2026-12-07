package shell

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRun(t *testing.T) {
	out, err := Run("tr a-z A-Z", []byte("abc\n"))
	require.Nil(t, err)
	require.Equal(t, "ABC\n", string(out))

	_, err = Run("echo boom >&2; exit 3", nil)
	require.NotNil(t, err)
	require.Equal(t, "boom", err.Error())

	_, err = Run("exit 1", nil)
	require.Error(t, err)

	out, err = Run("printf 'a b'", nil)
	require.Nil(t, err)
	require.Equal(t, "a b", string(out))
}
