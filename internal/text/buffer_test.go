package text

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"
	"unicode/utf8"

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

// All cases start from "ab\ncd\nef" -> lineStarts [0, 3, 6].
//
//	a b \n c d \n e f
//	0 1 2  3 4 5  6 7
func TestDeleteLineStarts(t *testing.T) {
	cases := []struct {
		name       string
		start, end int
		want       []int
	}{
		{"inside a line shifts the rest", 0, 1, []int{0, 2, 5}},
		{"deleting a newline joins lines", 2, 3, []int{0, 5}},
		{"start of line survives", 3, 4, []int{0, 3, 5}},
		{"whole line", 3, 6, []int{0, 3}},
		{"across several lines", 1, 7, []int{0}},
		{"to the end", 5, 8, []int{0, 3}},
		{"everything", 0, 8, []int{0}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := New([]byte("ab\ncd\nef"))
			b.Delete(c.start, c.end)
			require.Equal(t, c.want, b.lineStarts)
			require.Equal(t, scanLineStarts(b.Bytes()), b.lineStarts)
		})
	}
}

// Inserts and deletes interleaved, checked against the oracle after every step.
func TestEditLineStartsSequential(t *testing.T) {
	b := New([]byte("package main\n\nfunc main() {\n}\n"))

	check := func(step string) {
		t.Helper()
		require.Equal(t, scanLineStarts(b.Bytes()), b.lineStarts, "after %s -> %q", step, b.String())
	}

	b.Insert(27, []byte("\n\tprintln(1)\n\tprintln(2)"))
	check("insert two println lines")
	b.Delete(13, 14)
	check("join the blank line")
	b.Delete(26, 38)
	check(`drop "\n\tprintln(1)"`)
	require.Equal(t, "package main\nfunc main() {\n\tprintln(2)\n}\n", b.String())
	b.Insert(0, []byte("// header\n"))
	check("insert header line")
	b.Delete(0, b.Len())
	check("delete everything")
}

// collectLines drains b.Lines(from) into strings, checking on the way that
// line numbers start at `from` and go up by one.
func collectLines(t *testing.T, b *Buffer, from int) []string {
	t.Helper()
	var out []string
	for n, line := range b.Lines(from) {
		require.Equal(t, from+len(out), n, "line numbers must be from, from+1, ...")
		out = append(out, string(line))
	}
	return out
}

func TestLines(t *testing.T) {
	cases := []struct {
		name    string
		content string
		from    int
		want    []string
	}{
		{"empty buffer is one empty line", "", 0, []string{""}},
		{"no newline", "ab", 0, []string{"ab"}},
		{"newline is not part of the line", "ab\ncd", 0, []string{"ab", "cd"}},
		{"trailing newline opens an empty last line", "ab\n", 0, []string{"ab", ""}},
		{"only newlines", "\n\n", 0, []string{"", "", ""}},
		{"from the middle", "a\nb\nc", 1, []string{"b", "c"}},
		{"from the last line", "a\nb\nc", 2, []string{"c"}},
		{"from past the end yields nothing", "a\nb\nc", 3, nil},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, collectLines(t, New([]byte(c.content)), c.from))
		})
	}
}

// Lines must reflect edits, not the original file.
func TestLinesAfterEdits(t *testing.T) {
	b := New([]byte("ab\ncd"))
	b.Insert(2, []byte("X\nY")) // "abX\nY\ncd"
	b.Delete(0, 1)              // "bX\nY\ncd"
	require.Equal(t, []string{"bX", "Y", "cd"}, collectLines(t, b, 0))
}

// A break in the caller's loop makes yield return false; the iterator must
// stop right there. If it calls yield again, Go panics:
// "range function continued iteration after function for loop body returned false".
func TestLinesBreak(t *testing.T) {
	b := New([]byte("a\nb\nc"))
	var got []string
	for _, line := range b.Lines(0) {
		got = append(got, string(line))
		if len(got) == 2 {
			break
		}
	}
	require.Equal(t, []string{"a", "b"}, got)
}

// LineCount must agree with what Lines yields, including after edits.
func TestLineCount(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    int
	}{
		{"empty buffer is one line", "", 1},
		{"no newline", "ab", 1},
		{"one newline", "ab\ncd", 2},
		{"trailing newline adds an empty line", "ab\n", 2},
		{"only newlines", "\n\n", 3},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := New([]byte(c.content))
			require.Equal(t, c.want, b.LineCount())
			require.Len(t, collectLines(t, b, 0), b.LineCount())
		})
	}

	b := New([]byte("ab\ncd"))
	b.Insert(2, []byte("\n\n"))
	require.Equal(t, 4, b.LineCount())
	b.Delete(0, b.Len())
	require.Equal(t, 1, b.LineCount())
}

// LineOf splits an offset into its line and its line offset in that line.
// "ab\ncd\n\nef" -> lineStarts [0, 3, 6, 7]
//
//	a b \n c d \n \n e f
//	0 1 2  3 4 5  6  7 8   (Len = 9)
func TestLineOf(t *testing.T) {
	cases := []struct {
		name          string
		offset        int
		line, lineOff int
	}{
		{"buffer start", 0, 0, 0},
		{"inside first line", 1, 0, 1},
		{"the newline belongs to its line", 2, 0, 2},
		{"start of a line", 3, 1, 0},
		{"end of a line (on its newline)", 5, 1, 2},
		{"empty line", 6, 2, 0},
		{"last line", 8, 3, 1},
		{"one past the last byte is valid", 9, 3, 2},
	}

	b := New([]byte("ab\ncd\n\nef"))
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			line, lineOff := b.LineOf(c.offset)
			require.Equal(t, c.line, line, "line")
			require.Equal(t, c.lineOff, lineOff, "lineOff")
		})
	}
}

// Offset is the inverse of LineOf: (line, line offset) back to an offset.
func TestOffset(t *testing.T) {
	cases := []struct {
		name          string
		line, lineOff int
		want          int
	}{
		{"buffer start", 0, 0, 0},
		{"inside first line", 0, 1, 1},
		{"the newline of a line", 0, 2, 2},
		{"start of a line", 1, 0, 3},
		{"empty line", 2, 0, 6},
		{"one past the last byte", 3, 2, 9},
	}

	b := New([]byte("ab\ncd\n\nef"))
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, b.Offset(c.line, c.lineOff))
		})
	}
}

// Every valid offset survives the round trip LineOf -> Offset.
// This is the property j/k rely on: decompose, change the line, recompose.
func TestOffsetLineOfRoundTrip(t *testing.T) {
	b := New([]byte("ab\ncd\n\nef"))
	b.Insert(4, []byte("x\ny"))
	for off := 0; off <= b.Len(); off++ {
		line, lineOff := b.LineOf(off)
		require.Equal(t, off, b.Offset(line, lineOff), "offset %d", off)
	}
}

// Line returns one line's content without its '\n', like Lines does.
func TestLine(t *testing.T) {
	cases := []struct {
		name    string
		content string
		n       int
		want    string
	}{
		{"empty buffer has one empty line", "", 0, ""},
		{"first line drops the newline", "ab\ncd", 0, "ab"},
		{"last line has no newline", "ab\ncd", 1, "cd"},
		{"empty line in the middle", "a\n\nb", 1, ""},
		{"empty last line after a trailing newline", "a\n", 1, ""},
		{"multi-byte runes are kept whole", "пр\nx", 0, "пр"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := New([]byte(c.content))
			require.Equal(t, c.want, string(b.Line(c.n)))
		})
	}
}

// Line must agree with Lines after edits: both read the same line index.
func TestLineAfterEdits(t *testing.T) {
	b := New([]byte("one\ntwo"))
	b.Insert(3, []byte("\nmid"))
	b.Delete(0, 1)
	for n, line := range b.Lines(0) {
		require.Equal(t, string(line), string(b.Line(n)), "line %d", n)
	}
}

// Slice copies [start, end) out of the pieces. "hello, world" below is
// three pieces: "hello" (original), "," (add), " world" (original).
func TestSlice(t *testing.T) {
	b := New([]byte("hello world"))
	b.Insert(5, []byte(","))

	cases := []struct {
		name       string
		start, end int
		want       string
	}{
		{"empty range", 3, 3, ""},
		{"inside one piece", 1, 4, "ell"},
		{"exactly one piece", 5, 6, ","},
		{"starts on a piece boundary", 6, 12, " world"},
		{"across two boundaries", 3, 8, "lo, w"},
		{"whole buffer", 0, 12, "hello, world"},
		{"ends at Len", 7, 12, "world"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, string(b.Slice(c.start, c.end)))
		})
	}
}

// Every [start, end) agrees with slicing the whole buffer.
func TestSliceMatchesBytes(t *testing.T) {
	b := New([]byte("ab\ncd"))
	b.Insert(2, []byte("XY"))
	b.Delete(0, 1)
	all := b.Bytes()

	for start := 0; start <= len(all); start++ {
		for end := start; end <= len(all); end++ {
			require.Equal(t, string(all[start:end]), string(b.Slice(start, end)), "[%d, %d)", start, end)
		}
	}
}

// An empty buffer has only the empty range.
func TestSliceEmptyBuffer(t *testing.T) {
	require.Empty(t, New(nil).Slice(0, 0))
}

// The result is a copy: writing to it never changes the buffer.
func TestSliceIsACopy(t *testing.T) {
	b := New([]byte("hello"))
	s := b.Slice(0, 5)
	s[0] = 'X'
	require.Equal(t, "hello", b.String())
}

// collectRunes drains Runes(from) into "offset:rune" pairs.
func collectRunes(b *Buffer, from int) []string {
	out := []string{}
	for off, r := range b.Runes(from) {
		out = append(out, fmt.Sprintf("%d:%c", off, r))
	}
	return out
}

// Runes yields each rune's start offset and the rune, from offset from
// to the end. Offsets step by the rune's width in bytes, not by one.
func TestRunes(t *testing.T) {
	cases := []struct {
		name    string
		content string
		from    int
		want    []string
	}{
		{"empty buffer", "", 0, []string{}},
		{"ascii", "foo", 0, []string{"0:f", "1:o", "2:o"}},
		{"from the middle", "foo bar", 4, []string{"4:b", "5:a", "6:r"}},
		{"from Len yields nothing", "foo", 3, []string{}},
		// "п" and "р" are 2 bytes each: offsets jump by 2
		{"cyrillic", "пр", 0, []string{"0:п", "2:р"}},
		// an invalid byte is one RuneError of width 1, then decoding resyncs
		{"invalid byte", "\xffa", 0, []string{"0:�", "1:a"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, collectRunes(New([]byte(c.content)), c.from))
		})
	}
}

// A multi-byte rune inserted between pieces decodes whole.
func TestRunesAcrossPieces(t *testing.T) {
	b := New([]byte("ab"))
	b.Insert(1, []byte("п"))
	require.Equal(t, []string{"0:a", "1:п", "3:b"}, collectRunes(b, 0))
}

// A break in the range loop stops the iterator: no more runes are decoded.
func TestRunesBreak(t *testing.T) {
	b := New([]byte("foo"))
	got := []rune{}
	for _, r := range b.Runes(0) {
		got = append(got, r)
		if r == 'f' {
			break
		}
	}
	require.Equal(t, []rune{'f'}, got)
}

// collectRunesBack drains RunesBack(from) into "offset:rune" pairs.
func collectRunesBack(b *Buffer, from int) []string {
	out := []string{}
	for off, r := range b.RunesBack(from) {
		out = append(out, fmt.Sprintf("%d:%c", off, r))
	}
	return out
}

// RunesBack yields the runes before from, right to left, each with its
// start offset: the same numbers Runes gives, in reverse.
func TestRunesBack(t *testing.T) {
	cases := []struct {
		name    string
		content string
		from    int
		want    []string
	}{
		{"empty buffer", "", 0, []string{}},
		{"from 0 yields nothing", "foo", 0, []string{}},
		{"ascii from Len", "foo", 3, []string{"2:o", "1:o", "0:f"}},
		// the rune at from itself ('b') is not yielded
		{"from the middle", "foo bar", 4, []string{"3: ", "2:o", "1:o", "0:f"}},
		// offsets jump by 2: each is where the rune starts, not ends
		{"cyrillic", "пр", 4, []string{"2:р", "0:п"}},
		// a 2-byte rune right after ascii: the window must decode the last rune
		{"cyrillic after ascii", "aп", 3, []string{"1:п", "0:a"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, collectRunesBack(New([]byte(c.content)), c.from))
		})
	}
}

// A multi-byte rune inserted between pieces decodes whole going left too.
func TestRunesBackAcrossPieces(t *testing.T) {
	b := New([]byte("ab"))
	b.Insert(1, []byte("п"))
	require.Equal(t, []string{"3:b", "1:п", "0:a"}, collectRunesBack(b, 4))
}

// A break in the range loop stops the iterator.
func TestRunesBackBreak(t *testing.T) {
	b := New([]byte("foo"))
	got := []rune{}
	for _, r := range b.RunesBack(3) {
		got = append(got, r)
		if r == 'o' {
			break
		}
	}
	require.Equal(t, []rune{'o'}, got)
}

// RuneAt decodes the rune at an offset and reports the bytes it really
// takes: a stray byte is RuneError of width 1, Len gives width 0.
func TestRuneAt(t *testing.T) {
	cases := []struct {
		name      string
		content   string
		offset    int
		wantRune  rune
		wantWidth int
	}{
		{"ascii", "ab", 1, 'b', 1},
		{"cyrillic", "пр", 2, 'р', 2},
		{"emoji", "a😀", 1, '😀', 4},
		{"invalid byte", "a\xffb", 1, utf8.RuneError, 1},
		{"at Len", "ab", 2, utf8.RuneError, 0},
		{"empty buffer", "", 0, utf8.RuneError, 0},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, w := New([]byte(c.content)).RuneAt(c.offset)
			require.Equal(t, c.wantRune, r, "rune")
			require.Equal(t, c.wantWidth, w, "width")
		})
	}
}

// A rune split across pieces still decodes whole: the window spans them.
func TestRuneAtAcrossPieces(t *testing.T) {
	buf := New([]byte("a\xd0"))
	buf.Insert(2, []byte("\xbfb")) // "a" + "п" split over two pieces + "b"
	r, w := buf.RuneAt(1)
	require.Equal(t, 'п', r)
	require.Equal(t, 2, w)
}

// Version moves on every edit that changes the content and stays put on
// one that doesn't: an empty insert or an empty delete is no change.
func TestVersion(t *testing.T) {
	b := New([]byte("abc"))
	require.Zero(t, b.Version(), "a fresh buffer")

	b.Insert(1, []byte("x"))
	require.Equal(t, 1, b.Version())
	b.Delete(0, 2)
	require.Equal(t, 2, b.Version())

	b.Insert(0, nil)
	b.Delete(1, 1)
	require.Equal(t, 2, b.Version(), "no-op edits")
	require.Equal(t, "bc", b.String())
}

func TestSnapshotDoesNotLeak(t *testing.T) {
	b := New([]byte("ab\ncd\nef"))
	b.Insert(8, []byte("gh")) // spare capacity: the next Insert mutates in place
	s := b.Snapshot()
	pieces := slices.Clone(s.pieces)

	b.Insert(1, []byte("X\n")) // splits a piece and shifts line starts
	b.Delete(0, 4)

	require.Equal(t, pieces, s.pieces)
	require.Equal(t, 1, s.version)
}

func TestRestore(t *testing.T) {
	b := New([]byte("ab\ncd"))
	s := b.Snapshot()

	b.Insert(2, []byte("X\nY"))
	b.Delete(0, 1)
	b.Restore(s)

	require.Equal(t, "ab\ncd", b.String())
	require.Equal(t, 2, b.LineCount())
	require.Equal(t, "cd", string(b.Line(1)))
	require.Equal(t, 0, b.Version())

	// edits after the restore must not reach into s
	b.Delete(0, 3)
	b.Insert(0, []byte("Z\n"))
	b.Restore(s)
	require.Equal(t, "ab\ncd", b.String())
	require.Equal(t, "cd", string(b.Line(1)))
}

func TestVersionNeverReusedAfterRestore(t *testing.T) {
	b := New([]byte("a"))
	s := b.Snapshot()

	b.Insert(1, []byte("x")) // "ax"
	saved := b.Version()     // :w here

	b.Restore(s)             // undo -> "a"
	b.Insert(1, []byte("y")) // "ay": differs from what was saved

	require.NotEqual(t, saved, b.Version(), "unsaved \"ay\" looks saved")
}

// The line index is not in the snapshot: Restore must rebuild exactly what
// the incremental updates had, whatever edits came in between.
func TestRestoreRebuildsLineIndex(t *testing.T) {
	b := New([]byte("ab\ncd\n\nef"))
	b.Insert(3, []byte("x\ny\n"))
	s := b.Snapshot()
	want := slices.Clone(b.lineStarts)

	b.Delete(0, 5)
	b.Insert(b.Len(), []byte("\n\n\n"))
	b.Insert(1, []byte("\n"))
	b.Restore(s)

	require.Equal(t, want, b.lineStarts)
	require.Equal(t, scanLineStarts(b.Bytes()), b.lineStarts)
	require.Equal(t, len(want), b.LineCount())

	// and the restored buffer goes on editing with a correct index
	b.Insert(0, []byte("\n"))
	require.Equal(t, scanLineStarts(b.Bytes()), b.lineStarts)
}

// Keys typed one after another extend one piece instead of adding one each;
// anything else (a jump, a delete between) still starts a new piece.
func TestInsertRunIsOnePiece(t *testing.T) {
	b := New([]byte("start|end"))
	for i, c := range "hello" {
		b.Insert(5+i, []byte(string(c)))
	}
	require.Equal(t, "starthello|end", b.String())
	require.Len(t, b.pieces, 3, "[start][hello][|end]")

	b.Insert(0, []byte("X")) // elsewhere: a piece of its own
	require.Len(t, b.pieces, 4)
	b.Insert(6, []byte("Y")) // right after "start": not the add tail anymore
	require.Equal(t, "XstartYhello|end", b.String())

	// a run at the very end of the buffer, and over a snapshot
	b2 := New(nil)
	b2.Insert(0, []byte("a"))
	snap := b2.Snapshot()
	b2.Insert(1, []byte("b"))
	b2.Insert(2, []byte("c"))
	require.Equal(t, "abc", b2.String())
	require.Len(t, b2.pieces, 1)
	b2.Restore(snap)
	require.Equal(t, "a", b2.String(), "the snapshot's piece wasn't stretched")
	b2.Insert(1, []byte("z"))
	require.Equal(t, "az", b2.String())
}

// Random inserts, deletes, snapshots and restores against the obvious
// model, a plain []byte: content, line index and length must agree after
// every step, with runs of typing in the mix to exercise piece merging.
func TestBufferAgainstModel(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	b := New([]byte("one\ntwo\nthree\n"))
	model := []byte("one\ntwo\nthree\n")
	type saved struct {
		snap  Snapshot
		model []byte
	}
	var snaps []saved
	pos := 0
	for step := range 3000 {
		switch op := r.Intn(10); {
		case op < 5: // typing: continue where the last insert ended
			if r.Intn(4) == 0 {
				pos = r.Intn(len(model) + 1)
			}
			pos = min(pos, len(model))
			text := []byte([]string{"a", "b", "\n", "п", "z"}[r.Intn(5)])
			b.Insert(pos, text)
			model = slices.Insert(model, pos, text...)
			pos += len(text)
		case op < 7: // delete
			from := r.Intn(len(model) + 1)
			to := min(from+r.Intn(6), len(model))
			b.Delete(from, to)
			model = slices.Delete(model, from, to)
			pos = min(pos, len(model))
		case op < 8:
			snaps = append(snaps, saved{b.Snapshot(), slices.Clone(model)})
		default:
			if len(snaps) > 0 {
				s := snaps[r.Intn(len(snaps))]
				b.Restore(s.snap)
				model = slices.Clone(s.model)
				pos = min(pos, len(model))
			}
		}
		if string(b.Bytes()) != string(model) {
			t.Fatalf("step %d: content %q, model %q", step, b.Bytes(), model)
		}
		if !slices.Equal(b.lineStarts, scanLineStarts(model)) {
			t.Fatalf("step %d: lineStarts %v, want %v", step, b.lineStarts, scanLineStarts(model))
		}
		if b.Len() != len(model) {
			t.Fatalf("step %d: Len %d, want %d", step, b.Len(), len(model))
		}
	}
}
