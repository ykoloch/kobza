package text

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
	original []byte
	add      []byte
	pieces   []piece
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
	} else {
		buf.pieces = make([]piece, 0)
	}

	return buf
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
	var sum int
	for _, p := range b.pieces {
		sum += p.length
	}
	return sum
}

func (b *Buffer) Bytes() []byte {
	result := make([]byte, 0, b.Len())
	for _, p := range b.pieces {
		data := b.data(p.src)
		result = append(result, data[p.start:p.start+p.length]...)
	}

	return result
}

func (b *Buffer) String() string {
	return string(b.Bytes())
}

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
