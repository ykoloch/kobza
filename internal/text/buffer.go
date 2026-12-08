package text

import (
	"bytes"
	"iter"
	"slices"
	"unicode/utf8"
)

// kind names the backing slice, original or add.
type kind int

const (
	original kind = iota
	add
)

type piece struct {
	src    kind
	start  int
	length int
}

type Buffer struct {
	original    []byte
	add         []byte
	pieces      []piece
	lineStarts  []int
	size        int // total length of pieces, kept so Len doesn't add them up
	version     int // id of the current content; Restore rolls it back
	lastVersion int // last id handed out; only grows, so ids are never reused
	watchers    []func(start, removed, added int)
}

// Watch calls f after every Insert and Delete with where the text changed:
// at start, removed bytes went and added came. Undo and Restore don't
// report; whoever keeps offsets clamps them.
func (b *Buffer) Watch(f func(start, removed, added int)) {
	b.watchers = append(b.watchers, f)
}

func (b *Buffer) notify(start, removed, added int) {
	for _, f := range b.watchers {
		f(start, removed, added)
	}
}

// Snapshot is a frozen buffer state for undo. original and add stay out:
// they never change, so the pieces stay valid. The line index stays out
// too: it is as big as the file's line count, and one is taken per edit.
// Restore scans it again.
type Snapshot struct {
	pieces  []piece
	size    int
	version int
}

func New(b []byte) *Buffer {
	buf := &Buffer{
		original: b,
		add:      make([]byte, 0),
	}
	if len(b) > 0 {
		p := piece{
			src:    original,
			start:  0,
			length: len(b),
		}
		buf.pieces = []piece{p}
		buf.size = len(b)
	} else {
		buf.pieces = make([]piece, 0)
	}

	buf.lineStarts = make([]int, 0, bytes.Count(b, []byte{'\n'})+1)
	buf.scanLines()

	return buf
}

// scanLines builds the line index from the pieces, reusing its memory.
func (b *Buffer) scanLines() {
	b.lineStarts = append(b.lineStarts[:0], 0)
	pos := 0
	for _, p := range b.pieces {
		data := b.data(p.src)[p.start : p.start+p.length]
		for from := 0; ; {
			i := bytes.IndexByte(data[from:], '\n')
			if i < 0 {
				break
			}
			from += i + 1
			b.lineStarts = append(b.lineStarts, pos+from)
		}
		pos += p.length
	}
}

// data returns content of corresponding buffer's source:
// "original" or "add"
func (b *Buffer) data(k kind) []byte {
	if k == original {
		return b.original
	}
	return b.add
}

// Len returns total number of bytes
// in all buffer's pieces
func (b *Buffer) Len() int {
	return b.size
}

// Bytes return whole byte content of the buffer
func (b *Buffer) Bytes() []byte {
	result := make([]byte, 0, b.Len())
	for _, p := range b.pieces {
		data := b.data(p.src)
		result = append(result, data[p.start:p.start+p.length]...)
	}

	return result
}

// Slice returns a copy of bytes [start, end), copying only the pieces
// that overlap the range, not the whole buffer.
func (b *Buffer) Slice(start, end int) []byte {
	remaining := end - start
	result := make([]byte, 0, remaining)

	i, local := b.locate(start)
	for ; remaining > 0; i++ {
		p := b.pieces[i]
		n := min(p.length-local, remaining)
		data := b.data(p.src)
		result = append(result, data[p.start+local:p.start+local+n]...)
		remaining -= n
		local = 0 // pieces after the first are read from their start
	}

	return result
}

// String representation of the buffer's byte content
func (b *Buffer) String() string {
	return string(b.Bytes())
}

// locate returns the number of piece
// and a positions of an element in the piece
// where the element is located
func (b *Buffer) locate(offset int) (int, int) {
	var i, sum, local int
	for i = 0; i < len(b.pieces); i++ {
		if sum+b.pieces[i].length > offset {
			local = offset - sum
			break
		}
		sum += b.pieces[i].length
	}
	return i, local
}

// firstStartAfter returns the index in lineStarts
// of the first line start strictly greater than offset
func (b *Buffer) firstStartAfter(offset int) int {
	// pos is the first element >= offset
	pos, found := slices.BinarySearch(b.lineStarts, offset)
	if found {
		// a line starting exactly at offset is not "after" it
		return pos + 1
	}
	return pos
}

func (b *Buffer) Insert(offset int, text []byte) {
	// nothing to insert: no empty piece, no new version
	if len(text) == 0 {
		return
	}
	offset = min(offset, b.size)
	b.bump()
	b.size += len(text)
	pNum, location := b.locate(offset)
	addStart := len(b.add)
	b.add = append(b.add, text...)
	newPiece := piece{
		src:    add,
		start:  addStart,
		length: len(text),
	}

	if location == 0 && pNum > 0 && b.extendsPrev(pNum, addStart) {
		// typing on: one piece for the whole run, not one per key
		b.pieces[pNum-1].length += len(text)
	} else if location == 0 {
		b.pieces = slices.Insert(b.pieces, pNum, newPiece)
	} else {
		old := b.pieces[pNum]
		// split through location
		left := piece{
			src:    old.src,
			start:  old.start,
			length: location,
		}

		right := piece{
			src:    old.src,
			start:  old.start + location,
			length: old.length - location,
		}

		b.pieces = slices.Replace(b.pieces, pNum, pNum+1, left, newPiece, right)
	}
	// modify lines starts
	// idx is where to shift lines starts
	idx := b.firstStartAfter(offset)
	tail := b.lineStarts[idx:]
	for i, num := range tail {
		tail[i] = num + len(text)
	}

	// manage '\n's from the inserted text
	nCount := bytes.Count(text, []byte{'\n'})
	newStarts := make([]int, 0, nCount)
	for i, c := range text {
		if c == '\n' {
			newStarts = append(newStarts, offset+i+1)
		}
	}
	b.lineStarts = slices.Insert(b.lineStarts, idx, newStarts...)
	b.notify(offset, 0, len(text))
}

// extendsPrev reports whether the piece before pNum ends exactly where the
// text just appended to add starts, so that text continues it.
func (b *Buffer) extendsPrev(pNum, addStart int) bool {
	prev := b.pieces[pNum-1]
	return prev.src == add && prev.start+prev.length == addStart
}

func (b *Buffer) Delete(start, end int) {
	end = min(end, b.size) // a cut past the end stops at it; size must stay true
	if start >= end {
		return
	}
	b.bump()
	b.size -= end - start

	startPiece, startLocal := b.locate(start)
	endPiece, endLocal := b.locate(end)

	keep := make([]piece, 0, 2)
	// start cuts the [old] piece
	if startLocal > 0 {
		old := b.pieces[startPiece]
		left := piece{
			src:    old.src,
			start:  old.start,
			length: startLocal,
		}
		keep = append(keep, left)
	}

	// endPiece is replaced only if the cut ends inside it
	upper := endPiece
	if endLocal > 0 {
		old := b.pieces[endPiece]
		right := piece{
			src:    old.src,
			start:  old.start + endLocal,
			length: old.length - endLocal,
		}
		keep = append(keep, right)
		upper++
	}

	b.pieces = slices.Replace(b.pieces, startPiece, upper, keep...)

	// modify lines starts
	// [lo:hi] lost their '\n', [hi:] lie after the cut
	lo := b.firstStartAfter(start)
	hi := b.firstStartAfter(end)
	// shift first: hi is still valid before the removal
	tail := b.lineStarts[hi:]
	for i, num := range tail {
		tail[i] = num - (end - start)
	}
	b.lineStarts = slices.Delete(b.lineStarts, lo, hi)
	b.notify(start, end-start, 0)
}

// Version identifies the current content: a saved version different
// from the current one means unsaved changes.
func (b *Buffer) Version() int {
	return b.version
}

// bump gives the content a fresh id, never one handed out before.
func (b *Buffer) bump() {
	b.lastVersion++
	b.version = b.lastVersion
}

// Lines yields each line's number and content from line from on,
// copying a line only when it is reached.
func (b *Buffer) Lines(from int) iter.Seq2[int, []byte] {
	return func(yield func(int, []byte) bool) {
		for n := from; n < len(b.lineStarts); n++ {
			if !yield(n, b.Line(n)) {
				return
			}
		}
	}
}

// LineCount returns the number
// of lines in the buffer
func (b *Buffer) LineCount() int {
	return len(b.lineStarts)
}

// LineOf returns the line of offset and its line offset:
// bytes from the start of that line. Offset is the inverse.
func (b *Buffer) LineOf(offset int) (line, lineOff int) {
	line = b.firstStartAfter(offset) - 1
	return line, offset - b.lineStarts[line]
}

// Offset returns the offset of the byte
// at line offset lineOff in line
func (b *Buffer) Offset(line, lineOff int) int {
	return b.lineStarts[line] + lineOff
}

// Line returns content of a line with number "n"
func (b *Buffer) Line(n int) []byte {
	start, end := b.lineBounds(n)
	return b.Slice(start, end)
}

// lineBounds returns indexes of start and exclusive without '\n' end
// of the line with number "n"
func (b *Buffer) lineBounds(n int) (start, end int) {
	start = b.lineStarts[n]
	if (n + 1) < len(b.lineStarts) {
		end = b.lineStarts[n+1] - 1 // -1 to drop the trailing '\n'
	} else {
		end = b.Len()
	}
	return start, end
}

// RuneAt returns the rune starting at offset and its width in bytes, as
// decoded: an invalid byte is RuneError of width 1. At Len the width is 0.
func (b *Buffer) RuneAt(offset int) (rune, int) {
	// a rune is at most UTFMax bytes: no need for more of the buffer
	return utf8.DecodeRune(b.Slice(offset, min(offset+utf8.UTFMax, b.Len())))
}

// Runes yields each rune's start offset and the rune, from offset from
// to the end, decoding UTFMax-byte windows instead of copying the buffer.
func (b *Buffer) Runes(from int) iter.Seq2[int, rune] {
	return func(yield func(int, rune) bool) {
		end := b.Len()
		for off := from; off < end; {
			r, width := b.RuneAt(off)
			if !yield(off, r) {
				return
			}
			off += width
		}
	}
}

// RunesBack yields each rune's start offset and the rune, going left from
// offset from to the start: the mirror of Runes.
func (b *Buffer) RunesBack(from int) iter.Seq2[int, rune] {
	return func(yield func(int, rune) bool) {
		for off := from; off > 0; {
			window := b.Slice(max(off-utf8.UTFMax, 0), off)
			r, width := utf8.DecodeLastRune(window)
			off -= width
			if !yield(off, r) {
				return
			}
		}
	}
}

// Snapshot copies the piece list: edits mutate it in place, so sharing its
// array would leak later edits into the snapshot.
func (b *Buffer) Snapshot() Snapshot {
	return Snapshot{
		pieces:  slices.Clone(b.pieces),
		size:    b.size,
		version: b.version,
	}
}

// Restore rolls the buffer back to s. It copies again, so edits after
// the restore can't corrupt s if it is restored later.
func (b *Buffer) Restore(s Snapshot) {
	b.version = s.version
	b.size = s.size
	b.pieces = slices.Clone(s.pieces)
	b.scanLines()
}
