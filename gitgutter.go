package main

import (
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/vcs"
)

// maxGitDiffSize is the biggest text, and base, worth a diff on every
// edit: the diff reads both whole.
const maxGitDiffSize = 2 << 20

// gitCache is how the buffer differs from the file in the last commit: the
// hunks, and the marks the gutter draws.
type gitCache struct {
	buf   *text.Buffer
	path  string
	ver   int    // version of buf the hunks are for
	stamp string // of the repository, when base was read
	base  []byte
	known bool // git has the file at HEAD
	hunks []vcs.Hunk
	marks map[int]vcs.Kind
}

// refresh makes the cache hold the changes of buf at its present version.
// The committed text is read again when the file or the repository's
// commit changed: a commit in the pane next door shows on the next key.
func (c *gitCache) refresh(buf *text.Buffer, path string) {
	if path == "" {
		*c = gitCache{}
		return
	}
	stamp := vcs.Stamp(path)
	same := c.buf == buf && c.path == path
	if same && c.stamp == stamp && c.ver == buf.Version() {
		return
	}
	if !same || c.stamp != stamp {
		c.base, c.known = nil, false
		if stamp != "" {
			c.base, c.known = vcs.Base(path)
		}
	}
	c.buf, c.path, c.stamp, c.ver = buf, path, stamp, buf.Version()
	c.hunks, c.marks = nil, nil
	if c.known && buf.Len() <= maxGitDiffSize && len(c.base) <= maxGitDiffSize {
		c.hunks = vcs.Diff(c.base, buf.Bytes())
		c.marks = vcs.Marks(c.hunks, buf.LineCount())
	}
}

// gotoChange moves to the n-th next (or previous) change from the cursor's
// line and selects its lines, as Helix's ]g and [g do; a removal is the
// point where the lines were. Stays put past the last one.
func (a *App) gotoChange(forward bool, n int) {
	a.git.refresh(a.buf, a.path)
	hunks := a.git.hunks
	if len(hunks) == 0 {
		a.msg = message{text: "no changes", err: false}
		return
	}
	line, _ := a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
	n = max(n, 1)
	var idx int
	if forward {
		// the first change that starts below the cursor's line
		idx = len(hunks)
		for i, h := range hunks {
			if h.Start > line {
				idx = i
				break
			}
		}
		if idx == len(hunks) {
			return
		}
		idx = min(idx+n-1, len(hunks)-1)
	} else {
		// the last change that ends above the line; a removal at the line
		// itself is the one the cursor is on
		idx = -1
		for i, h := range hunks {
			if h.End < line || (h.End == line && h.End > h.Start) {
				idx = i
			}
		}
		if idx < 0 {
			return
		}
		idx = max(idx-(n-1), 0)
	}
	a.jumpToChange(hunks[idx], forward)
}

// gotoEdgeChange is ]G and [G: the last or the first change.
func (a *App) gotoEdgeChange(last bool) {
	a.git.refresh(a.buf, a.path)
	if len(a.git.hunks) == 0 {
		a.msg = message{text: "no changes"}
		return
	}
	h := a.git.hunks[0]
	if last {
		h = a.git.hunks[len(a.git.hunks)-1]
	}
	a.jumpToChange(h, !last)
}

// jumpToChange selects the hunk's lines, facing the way the move went.
func (a *App) jumpToChange(h vcs.Hunk, forward bool) {
	from := a.buf.Offset(min(h.Start, a.buf.LineCount()-1), 0)
	to := a.buf.Len()
	if h.End < a.buf.LineCount() {
		to = a.buf.Offset(h.End, 0)
	}
	if h.End == h.Start { // a removal: where the lines were
		to = min(from+1, a.buf.Len())
	}
	a.pushJump()
	r := text.Range{Anchor: from, Head: to}
	if !forward {
		r = text.Range{Anchor: to, Head: from}
	}
	a.sel = a.sel.WithPrimary(r)
}
