package lsp

import "bytes"

// Incremental sync: the server gets what changed, not the whole file. The
// editor doesn't track edits for it; it compares the text with what the
// server was last sent and describes the one stretch that differs, which
// is exact for typing and a fair cover for anything else.

// change is a ranged edit for didChange.
type change struct {
	Range       Range  `json:"range"`
	RangeLength int    `json:"rangeLength,omitempty"`
	Text        string `json:"text"`
}

// position of byte offset off in content, as the protocol counts it.
func position(content []byte, off int, enc Encoding) Position {
	line := bytes.Count(content[:off], []byte{'\n'})
	start := bytes.LastIndexByte(content[:off], '\n') + 1
	return Position{Line: line, Character: enc.ToCharacter(content[start:], off-start)}
}

func isContinuation(b byte) bool { return b&0xC0 == 0x80 }

// diffChange is the one edit that turns old into cur, nil if they are the
// same.
func diffChange(old, cur []byte, enc Encoding) *change {
	if bytes.Equal(old, cur) {
		return nil
	}
	n := min(len(old), len(cur))
	pre := 0
	for pre < n && old[pre] == cur[pre] {
		pre++
	}
	// both cuts fall between runes
	for pre > 0 && (pre < len(old) && isContinuation(old[pre]) || pre < len(cur) && isContinuation(cur[pre])) {
		pre--
	}
	suf := 0
	for suf < n-pre && old[len(old)-1-suf] == cur[len(cur)-1-suf] {
		suf++
	}
	for suf > 0 && (isContinuation(old[len(old)-suf]) || isContinuation(cur[len(cur)-suf])) {
		suf--
	}
	from, to := pre, len(old)-suf
	return &change{
		Range: Range{Start: position(old, from, enc), End: position(old, to, enc)},
		Text:  string(cur[pre : len(cur)-suf]),
	}
}
