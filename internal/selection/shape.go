package selection

import (
	"strings"

	"github.com/ykoloch/kobza/internal/text"
)

// Flip swaps anchor and head of every range (Helix's A-;).
func Flip(sel text.Selection) text.Selection {
	return sel.Transform(func(r text.Range) text.Range {
		return text.Range{Anchor: r.Head, Head: r.Anchor}
	})
}

// Forward turns every backward range forward (A-:).
func Forward(sel text.Selection) text.Selection {
	return sel.Transform(func(r text.Range) text.Range {
		return text.Range{Anchor: r.From(), Head: r.To()}
	})
}

// Merge makes one range of all of them, from the first start to the last
// end (A-minus).
func Merge(sel text.Selection) text.Selection {
	rs := sel.Ranges()
	from, to := rs[0].From(), rs[0].To()
	for _, r := range rs {
		from, to = min(from, r.From()), max(to, r.To())
	}
	return text.Single(text.Range{Anchor: from, Head: to})
}

// Trim cuts the whitespace off both ends of every range (_); a range of
// nothing else goes. False if none is left.
func Trim(buf *text.Buffer, sel text.Selection) (text.Selection, bool) {
	var out []text.Range
	primary := 0
	for i, r := range sel.Ranges() {
		s := string(buf.Slice(r.From(), r.To()))
		lead := len(s) - len(strings.TrimLeft(s, " \t\n\r"))
		trimmed := strings.TrimRight(s[lead:], " \t\n\r")
		if trimmed == "" {
			continue
		}
		from := r.From() + lead
		nr := text.Range{Anchor: from, Head: from + len(trimmed)}
		if r.Head < r.Anchor {
			nr = text.Range{Anchor: nr.Head, Head: nr.Anchor}
		}
		if i <= sel.PrimaryIndex() {
			primary = len(out)
		}
		out = append(out, nr)
	}
	if len(out) == 0 {
		return sel, false
	}
	return text.NewSelection(out, primary), true
}
