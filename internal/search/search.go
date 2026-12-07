// Package search finds text by regular expression, in a buffer and across
// a project. The regex flavor is Go's RE2: no look-around, no
// backreferences, and linear time on any input.
package search

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"unicode"
)

// Compile builds the regex for a search: ^ and $ match at every line, and
// the case is ignored unless the pattern has a capital letter (smart case,
// as in Helix).
func Compile(pattern string) (*regexp.Regexp, error) {
	flags := "(?m)"
	if !hasUpper(pattern) {
		flags = "(?mi)"
	}
	return regexp.Compile(flags + pattern)
}

// hasUpper tells a capital letter the user typed, not one that is an
// escape's name like \S or \W.
func hasUpper(pattern string) bool {
	escaped := false
	for _, r := range pattern {
		switch {
		case escaped:
			escaped = false
		case r == '\\':
			escaped = true
		case unicode.IsUpper(r):
			return true
		}
	}
	return false
}

// Find is the next match of re from byte offset from, in the direction
// asked; it wraps round the text's end. Empty matches don't count.
func Find(data []byte, re *regexp.Regexp, from int, forward bool) (start, end int, ok bool) {
	from = min(max(from, 0), len(data))
	if forward {
		if s, e, ok := first(data, re, from, len(data)); ok {
			return s, e, true
		}
		return first(data, re, 0, len(data))
	}
	if s, e, ok := last(data, re, 0, from); ok {
		return s, e, true
	}
	return last(data, re, 0, len(data))
}

// first is the first non-empty match that starts in [lo, hi).
func first(data []byte, re *regexp.Regexp, lo, hi int) (int, int, bool) {
	for _, m := range re.FindAllIndex(data[lo:], -1) {
		if m[1] > m[0] && lo+m[0] < hi {
			return lo + m[0], lo + m[1], true
		}
	}
	return 0, 0, false
}

// last is the last non-empty match that starts in [lo, hi).
func last(data []byte, re *regexp.Regexp, lo, hi int) (int, int, bool) {
	var s, e int
	var ok bool
	for _, m := range re.FindAllIndex(data[lo:], -1) {
		if m[1] > m[0] && lo+m[0] < hi {
			s, e, ok = lo+m[0], lo+m[1], true
		}
	}
	return s, e, ok
}

// Hit is a match in a file of the project.
type Hit struct {
	Path string // relative to the root
	Line int    // from 0
	Col  int    // byte column
	Text string // the whole line
}

// Limits keep a search over a big tree from taking over the machine.
const (
	MaxHits     = 2000
	maxFileSize = 2 << 20
)

// Project searches the files in paths (relative to root) line by line;
// binary and huge files are skipped. At most MaxHits come back.
func Project(root string, paths []string, re *regexp.Regexp) []Hit {
	var all []Hit
	Stream(context.Background(), root, paths, re, func(h []Hit) { all = append(all, h...) })
	return all
}

// Stream is Project that hands the hits over file by file as they are
// found, and stops when ctx is done or MaxHits have been sent.
func Stream(ctx context.Context, root string, paths []string, re *regexp.Regexp, emit func([]Hit)) {
	sent := 0
	for _, p := range paths {
		if ctx.Err() != nil {
			return
		}
		full := filepath.Join(root, p)
		if info, err := os.Stat(full); err != nil || info.Size() > maxFileSize {
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil || bytes.IndexByte(data[:min(len(data), 8192)], 0) >= 0 {
			continue
		}
		var hits []Hit
		for n, line := range bytes.Split(data, []byte{'\n'}) {
			loc := re.FindIndex(line)
			if loc == nil || loc[1] == loc[0] {
				continue
			}
			hits = append(hits, Hit{Path: p, Line: n, Col: loc[0], Text: string(bytes.TrimSuffix(line, []byte{'\r'}))})
			if sent+len(hits) >= MaxHits {
				emit(hits)
				return
			}
		}
		if len(hits) > 0 {
			sent += len(hits)
			emit(hits)
		}
	}
}
