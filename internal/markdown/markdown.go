// Package markdown turns the Markdown a language server answers with into
// styled lines for a popup: headings, bold, inline code and links lose
// their marks and get a scope of the theme instead, and fenced code is
// highlighted by its language.
package markdown

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ykoloch/kobza/internal/highlight"
)

// Run is some text in one scope of the theme ("" for plain).
type Run struct{ Text, Scope string }

// Line is runs side by side.
type Line []Run

// Width is the line's width in runes.
func (l Line) Width() int {
	n := 0
	for _, r := range l {
		n += utf8.RuneCountInString(r.Text)
	}
	return n
}

var (
	heading = regexp.MustCompile(`^\s{0,3}#{1,6}\s+(.*?)\s*#*\s*$`)
	rule    = regexp.MustCompile(`^\s{0,3}([-*_])(\s*[-*_]){2,}\s*$`)
	link    = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	inline  = regexp.MustCompile("`[^`]+`|\\*\\*[^*]+\\*\\*|\\*[^*\\s][^*]*\\*")
)

// Render lays md out in lines of at most width runes; prose is wrapped,
// code is not. lang is the language of code fences that name none.
func Render(md, lang string, width int) []Line {
	var out []Line
	blankBefore := true // no blank line first or twice
	push := func(l Line) {
		blank := len(l) == 0
		if blank && blankBefore {
			return
		}
		out = append(out, l)
		blankBefore = blank
	}

	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if rest, ok := strings.CutPrefix(t, "```"); ok {
			fence := strings.ToLower(strings.TrimSpace(rest))
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
				code = append(code, lines[i])
			}
			if fence == "" {
				fence = lang
			}
			for _, l := range highlightCode(strings.Join(code, "\n"), fence) {
				push(l)
			}
			continue
		}
		switch {
		case t == "":
			push(nil)
		case rule.MatchString(lines[i]):
			push(Line{{Text: strings.Repeat("─", width), Scope: "punctuation.delimiter"}})
		case heading.MatchString(lines[i]):
			m := heading.FindStringSubmatch(lines[i])
			for _, l := range wrap(Line{{Text: m[1], Scope: "markup.heading"}}, width) {
				push(l)
			}
		default:
			for _, l := range wrap(spans(lines[i]), width) {
				push(l)
			}
		}
	}
	for len(out) > 0 && len(out[len(out)-1]) == 0 {
		out = out[:len(out)-1]
	}
	return out
}

// spans splits a line of prose into runs by its inline marks.
func spans(s string) Line {
	s = link.ReplaceAllString(s, "$1")
	s = strings.NewReplacer(`\_`, "_", `\*`, "\x01", "&nbsp;", " ", "&lt;", "<", "&gt;", ">", "&amp;", "&").Replace(s)
	var out Line
	last := 0
	for _, m := range inline.FindAllStringIndex(s, -1) {
		if m[0] > last {
			out = append(out, Run{Text: s[last:m[0]]})
		}
		tok := s[m[0]:m[1]]
		switch {
		case strings.HasPrefix(tok, "**"):
			out = append(out, Run{Text: tok[2 : len(tok)-2], Scope: "markup.bold"})
		case strings.HasPrefix(tok, "`"):
			out = append(out, Run{Text: tok[1 : len(tok)-1], Scope: "markup.raw.inline"})
		default:
			out = append(out, Run{Text: tok[1 : len(tok)-1], Scope: "markup.italic"})
		}
		last = m[1]
	}
	if last < len(s) {
		out = append(out, Run{Text: s[last:]})
	}
	// an escaped star was kept out of the marks above
	for i := range out {
		out[i].Text = strings.ReplaceAll(out[i].Text, "\x01", "*")
	}
	return out
}

// wrap breaks a line at spaces into lines of at most width runes.
func wrap(l Line, width int) []Line {
	var out []Line
	var cur Line
	w := 0
	flush := func() {
		out = append(out, cur)
		cur, w = nil, 0
	}
	for _, run := range l {
		// words with their trailing space, so the text stays as it was
		for _, word := range strings.SplitAfter(run.Text, " ") {
			if word == "" {
				continue
			}
			ww := utf8.RuneCountInString(word)
			if w > 0 && w+utf8.RuneCountInString(strings.TrimRight(word, " ")) > width {
				flush()
			}
			cur = append(cur, Run{Text: word, Scope: run.Scope})
			w += ww
		}
	}
	if len(cur) > 0 || len(out) == 0 {
		flush()
	}
	// a line doesn't end with the space it was broken at
	for i, line := range out {
		if n := len(line); n > 0 {
			line[n-1].Text = strings.TrimRight(line[n-1].Text, " ")
			out[i] = line
		}
	}
	return out
}

// highlightCode is code as lines of runs in the scopes of its language.
func highlightCode(code, lang string) []Line {
	var spansOf highlight.Spans
	if h, ok := highlight.Cached(lang); ok {
		spansOf = h.Highlight([]byte(code))
	}
	var out []Line
	off := 0
	for _, text := range strings.Split(code, "\n") {
		var line Line
		start := 0
		scope := ""
		for i := range text {
			s := spansOf.Scope(off + i)
			if s != scope && i > start {
				line = append(line, Run{Text: text[start:i], Scope: scope})
				start = i
			}
			scope = s
		}
		if start < len(text) || len(line) == 0 {
			line = append(line, Run{Text: text[start:], Scope: scope})
		}
		out = append(out, line)
		off += len(text) + 1
	}
	return out
}
