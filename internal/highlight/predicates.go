package highlight

import (
	"regexp"
	"slices"

	sitter "github.com/smacker/go-tree-sitter"
)

// predicate is one (#op? args...) of a pattern; an arg is a capture name or a string.
type predicate struct {
	op   string
	args []arg
}

type arg struct {
	capture bool
	value   string
}

func parsePredicates(q *sitter.Query, pattern uint32) []predicate {
	var out []predicate
	for _, steps := range q.PredicatesForPattern(pattern) {
		if len(steps) == 0 {
			continue
		}
		p := predicate{op: q.StringValueForId(steps[0].ValueId)}
		for _, s := range steps[1:] {
			switch s.Type {
			case sitter.QueryPredicateStepTypeCapture:
				p.args = append(p.args, arg{true, q.CaptureNameForId(s.ValueId)})
			case sitter.QueryPredicateStepTypeString:
				p.args = append(p.args, arg{false, q.StringValueForId(s.ValueId)})
			}
		}
		out = append(out, p)
	}
	return out
}

// holds checks the match's predicates: eq?, not-eq?, match?, not-match?
// and any-of?; the ones that only steer Helix's other passes (set!,
// is-not? local, ...) count as true.
func (h *Highlighter) holds(m *sitter.QueryMatch, src []byte) bool {
	return h.holdsIn(h.query, h.preds, m, src)
}

// holdsIn is holds for any of the highlighter's queries.
func (h *Highlighter) holdsIn(q *sitter.Query, preds [][]predicate, m *sitter.QueryMatch, src []byte) bool {
	for _, p := range preds[m.PatternIndex] {
		if len(p.args) == 0 || !p.args[0].capture {
			continue
		}
		texts := h.texts(q, m, p.args[0].value, src)
		switch p.op {
		case "eq?", "not-eq?":
			want := false
			for _, t := range texts {
				other := p.args[len(p.args)-1]
				if other.capture {
					want = want || slices.Contains(h.texts(q, m, other.value, src), t)
				} else {
					want = want || t == other.value
				}
			}
			if want != (p.op == "eq?") {
				return false
			}
		case "match?", "not-match?":
			re := h.regexp(p.args[len(p.args)-1].value)
			ok := false
			for _, t := range texts {
				ok = ok || (re != nil && re.MatchString(t))
			}
			if ok != (p.op == "match?") {
				return false
			}
		case "any-of?":
			ok := false
			for _, t := range texts {
				for _, a := range p.args[1:] {
					ok = ok || t == a.value
				}
			}
			if !ok {
				return false
			}
		}
	}
	return true
}

// texts is the source text of every node the match captured under name.
func (h *Highlighter) texts(q *sitter.Query, m *sitter.QueryMatch, name string, src []byte) []string {
	var out []string
	for _, c := range m.Captures {
		if q.CaptureNameForId(c.Index) == name {
			out = append(out, string(src[c.Node.StartByte():c.Node.EndByte()]))
		}
	}
	return out
}

func (h *Highlighter) regexp(pattern string) *regexp.Regexp {
	re, seen := h.regex[pattern]
	if !seen {
		re, _ = regexp.Compile(pattern) // nil if it isn't RE2: never matches
		h.regex[pattern] = re
	}
	return re
}
