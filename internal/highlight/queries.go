package highlight

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

// querySource is lang's highlights.scm with the queries it inherits in
// front: "; inherits: a,b" on a line of its own, parents first, so the
// language's own patterns take precedence.
func querySource(lang string, seen map[string]bool) (string, error) {
	return querySourceFile(lang, "highlights.scm", seen)
}

// querySourceFile is querySource for any of a language's query files.
func querySourceFile(lang, file string, seen map[string]bool) (string, error) {
	if seen[lang] {
		return "", nil
	}
	seen[lang] = true
	data, err := queryFS.ReadFile("queries/" + lang + "/" + file)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	for line := range strings.SplitSeq(string(data), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "; inherits:"); ok {
			for _, parent := range strings.Split(rest, ",") {
				src, err := querySourceFile(strings.TrimSpace(parent), file, seen)
				if err != nil {
					return "", fmt.Errorf("%s inherits %s: %w", lang, parent, err)
				}
				out.WriteString(src)
				out.WriteByte('\n')
			}
		}
	}
	out.Write(data)
	return out.String(), nil
}

// compile builds the query; Helix's queries are for newer grammars than
// the ones we link, so a pattern naming a node type that doesn't exist
// here is cut out, and the rest is kept. nil if nothing is left.
func compile(lang *sitter.Language, src string) *sitter.Query {
	text := []byte(src)
	for range 500 {
		q, err := sitter.NewQuery(text, lang)
		if err == nil {
			return q
		}
		off, ok := errorOffset(err, text)
		if !ok || !blank(text, off) {
			return nil
		}
	}
	return nil
}

var atLine = regexp.MustCompile(`at line (\d+)`)

// errorOffset is where in text the query error is: the offset it carries,
// or else the start of the line its message names.
func errorOffset(err error, text []byte) (int, bool) {
	var qe *sitter.QueryError
	if errors.As(err, &qe) {
		return int(qe.Offset), true
	}
	m := atLine.FindStringSubmatch(err.Error())
	if m == nil {
		return 0, false
	}
	line, _ := strconv.Atoi(m[1])
	off := 0
	for ; line > 1 && off < len(text); off++ {
		if text[off] == '\n' {
			line--
		}
	}
	// the first non-blank of the line, which is inside the pattern
	for off < len(text) && (text[off] == ' ' || text[off] == '\t') {
		off++
	}
	return off, true
}

// blank wipes the top-level pattern around offset from text, with spaces,
// so every other offset stays where it is; false if none is around it.
func blank(text []byte, offset int) bool {
	for _, s := range patterns(text) {
		if offset >= s[0] && offset < s[1] {
			for i := s[0]; i < s[1]; i++ {
				if text[i] != '\n' {
					text[i] = ' '
				}
			}
			return true
		}
	}
	return false
}

// patterns are the byte spans of the query's top-level patterns: a group
// in () or [], with the @captures and quantifiers that follow it.
func patterns(text []byte) [][2]int {
	var out [][2]int
	depth, start := 0, 0
	for i := 0; i < len(text); i++ {
		switch ch := text[i]; ch {
		case ';':
			for i < len(text) && text[i] != '\n' {
				i++
			}
		case '"':
			from := i
			for i++; i < len(text) && text[i] != '"'; i++ {
				if text[i] == '\\' {
					i++
				}
			}
			// a string alone at the top level is a pattern: "using" @keyword
			if depth == 0 {
				end := i + 1
				for end < len(text) && text[end] != '\n' && text[end] != ';' {
					end++
				}
				out = append(out, [2]int{from, end})
				i = end - 1
			}
		case '(', '[':
			if depth == 0 {
				start = i
			}
			depth++
		case ')', ']':
			depth--
			if depth == 0 {
				end := i + 1
				// what trails the group on its line belongs to it
				for end < len(text) && text[end] != '\n' && text[end] != ';' && text[end] != '(' && text[end] != '[' {
					end++
				}
				out = append(out, [2]int{start, end})
				i = end - 1
			}
		}
	}
	return out
}

// stripLocals wipes the (#is? ...) and (#is-not? ...) predicates: they ask
// Helix's locals pass about a variable's scope, which we don't run, and
// our tree-sitter binding rejects them.
func stripLocals(src string) string {
	text := []byte(src)
	for _, op := range []string{"(#is-not?", "(#is?"} {
		for from := 0; ; {
			i := strings.Index(string(text[from:]), op)
			if i < 0 {
				break
			}
			start := from + i
			depth, end := 0, start
			for ; end < len(text); end++ {
				if text[end] == '(' {
					depth++
				} else if text[end] == ')' {
					if depth--; depth == 0 {
						end++
						break
					}
				}
			}
			for k := start; k < end; k++ {
				if text[k] != '\n' {
					text[k] = ' '
				}
			}
			from = end
		}
	}
	return string(text)
}
