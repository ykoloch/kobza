package mode

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The zero value is Normal: a fresh App starts in normal mode without
// anyone setting it.
func TestZeroIsNormal(t *testing.T) {
	var m Mode
	require.Equal(t, Normal, m)
}

// String is the statusline's label, full words like the Zig port.
func TestString(t *testing.T) {
	require.Equal(t, "NORMAL", Normal.String())
	require.Equal(t, "INSERT", Insert.String())
	require.Equal(t, "COMMAND", Command.String())
	require.Equal(t, "SELECT", Select.String())
}
