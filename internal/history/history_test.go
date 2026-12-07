package history

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

func TestSaveDropsRedo(t *testing.T) {
	b := text.New([]byte("a"))
	h := History{redo: []entry{{snap: b.Snapshot()}}} // a future left by undo

	h.Save(b.Snapshot(), text.Single(text.Range{Anchor: 1, Head: 1}))

	require.Len(t, h.undo, 1)
	require.Equal(t, text.Single(text.Range{Anchor: 1, Head: 1}), h.undo[0].sel)
	require.Empty(t, h.redo)
}

func TestUndoEmpty(t *testing.T) {
	var h History
	b := text.New([]byte("a"))

	_, _, ok := h.Undo(b.Snapshot(), text.Single(text.Range{}))

	require.False(t, ok)
}

func TestRedoEmpty(t *testing.T) {
	var h History
	b := text.New([]byte("a"))

	_, _, ok := h.Redo(b.Snapshot(), text.Single(text.Range{}))

	require.False(t, ok)
}

// Two edits, two undos, two redos: each step lands on the right state,
// which pins down that Undo pops and that the current state goes to the
// other stack.
func TestUndoRedoWalk(t *testing.T) {
	var h History
	b := text.New([]byte("a"))

	h.Save(b.Snapshot(), text.Single(text.Range{Anchor: 0, Head: 0}))
	b.Insert(1, []byte("b"))
	h.Save(b.Snapshot(), text.Single(text.Range{Anchor: 1, Head: 1}))
	b.Insert(2, []byte("c"))
	cur := text.Single(text.Range{Anchor: 2, Head: 2})

	snap, sel, ok := h.Undo(b.Snapshot(), cur)
	require.True(t, ok)
	b.Restore(snap)
	require.Equal(t, "ab", string(b.Bytes()))
	require.Equal(t, text.Single(text.Range{Anchor: 1, Head: 1}), sel)

	snap, sel, ok = h.Undo(b.Snapshot(), sel)
	require.True(t, ok)
	b.Restore(snap)
	require.Equal(t, "a", string(b.Bytes()))
	require.Equal(t, text.Single(text.Range{}), sel)

	_, _, ok = h.Undo(b.Snapshot(), sel)
	require.False(t, ok)

	snap, sel, ok = h.Redo(b.Snapshot(), sel)
	require.True(t, ok)
	b.Restore(snap)
	require.Equal(t, "ab", string(b.Bytes()))

	snap, sel, ok = h.Redo(b.Snapshot(), sel)
	require.True(t, ok)
	b.Restore(snap)
	require.Equal(t, "abc", string(b.Bytes()))
	require.Equal(t, cur, sel)

	_, _, ok = h.Redo(b.Snapshot(), sel)
	require.False(t, ok)
}
