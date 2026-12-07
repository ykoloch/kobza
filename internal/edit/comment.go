package edit

import (
	"bytes"
	"strings"

	"github.com/ykoloch/kobza/internal/text"
)

// indentOf is how many leading blanks (tabs and spaces) the line has.
func indentOf(line []byte) int {
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	return n
}

func blank(line []byte) bool { return len(bytes.TrimSpace(line)) == 0 }

// ToggleComment comments the selected lines with token, or uncomments
// them if every one that has text is already commented. The token goes at
// the shallowest indent of the lines so the block stays aligned; blank
// lines are left alone. The selection stays on the same text.
func ToggleComment(buf *text.Buffer, sel text.Selection, token string) text.Selection {
	var lines []int
	for _, l := range selectedLines(buf, sel) {
		if !blank(buf.Line(l)) {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return sel
	}

	all := true
	minIndent := -1
	for _, l := range lines {
		line := buf.Line(l)
		ind := indentOf(line)
		if minIndent < 0 || ind < minIndent {
			minIndent = ind
		}
		if !bytes.HasPrefix(line[ind:], []byte(token)) {
			all = false
		}
	}

	var shifts []shift
	for _, l := range lines {
		line := buf.Line(l)
		start := buf.Offset(l, 0)
		if all {
			ind := indentOf(line)
			cut := len(token)
			if ind+cut < len(line) && line[ind+cut] == ' ' {
				cut++
			}
			shifts = append(shifts, shift{at: start + ind, delta: -cut, removed: cut})
			continue
		}
		pad := token + " "
		shifts = append(shifts, shift{at: start + minIndent, delta: len(pad), text: pad})
	}
	return apply(buf, sel, shifts)
}

// ToggleBlockComment wraps each selection in the block comment tokens, or
// unwraps it if it is wrapped already; a bare cursor takes its whole line.
func ToggleBlockComment(buf *text.Buffer, sel text.Selection, open, close string) text.Selection {
	var shifts []shift
	for _, r := range sel.Ranges() {
		from, to := r.From(), r.To()
		if from == to {
			l, _ := buf.LineOf(from)
			line := buf.Line(l)
			start := buf.Offset(l, 0)
			from = start + indentOf(line)
			to = start + len(strings.TrimRight(string(line), " \t\r\n"))
			if to <= from {
				continue
			}
		}
		body := string(buf.Slice(from, to))
		if strings.HasPrefix(body, open) && strings.HasSuffix(body, close) && len(body) >= len(open)+len(close) {
			cutOpen, cutClose := len(open), len(close)
			if len(body) > cutOpen+cutClose && body[cutOpen] == ' ' {
				cutOpen++
			}
			if len(body) > cutOpen+cutClose && body[len(body)-len(close)-1] == ' ' {
				cutClose++
			}
			shifts = append(shifts,
				shift{at: from, delta: -cutOpen, removed: cutOpen},
				shift{at: to - cutClose, delta: -cutClose, removed: cutClose})
			continue
		}
		shifts = append(shifts,
			shift{at: from, delta: len(open) + 1, text: open + " "},
			shift{at: to, delta: len(close) + 1, text: " " + close})
	}
	return apply(buf, sel, shifts)
}
