// Package picker is the fuzzy picker's state: the candidates, the query,
// the matches ranked best first, the cursor, and the selected file's
// preview. Drawing it is render's job.
package picker

import (
	"slices"
	"unicode"
)

// Scoring, after fzf's v1: every matched rune earns scoreMatch, more at a
// word's start or right after the previous match; a gap costs per rune.
const (
	scoreMatch        = 16
	bonusBoundary     = 8  // after _ - . or a space
	bonusSlash        = 10 // a path segment's start: after / or at index 0
	bonusCamel        = 7  // a capital after a lower: fooBar
	bonusConsecutive  = 6
	penaltyGapStart   = 3
	penaltyGapExtends = 1
)

// Match finds query's runes in candidate in order, not necessarily
// adjacent. It returns the score (higher is better) and the matched
// runes' indices; ok is false if some rune is missing. Smart case: an
// all-lowercase query ignores case, one capital makes it exact.
func Match(query, candidate string) (score int, pos []int, ok bool) {
	q := []rune(query)
	if len(q) == 0 {
		return 0, nil, true
	}
	c := []rune(candidate)
	fold := !slices.ContainsFunc(q, unicode.IsUpper)
	eq := func(i, qi int) bool {
		r := c[i]
		if fold {
			r = unicode.ToLower(r)
		}
		return r == q[qi]
	}

	// forward: the first window that holds the whole query ends at end
	end, qi := -1, 0
	for i := range c {
		if eq(i, qi) {
			qi++
			if qi == len(q) {
				end = i + 1
				break
			}
		}
	}
	if end < 0 {
		return 0, nil, false
	}

	// backward from end: the tightest window, its matches hug the end
	pos = make([]int, len(q))
	qi = len(q) - 1
	for i := end - 1; qi >= 0; i-- {
		if eq(i, qi) {
			pos[qi] = i
			qi--
		}
	}
	return scoreOf(c, pos), pos, true
}

// scoreOf adds up the bonuses and the gap penalties of the matches at pos.
func scoreOf(c []rune, pos []int) int {
	score := 0
	for k, i := range pos {
		score += scoreMatch + bonusAt(c, i)
		if k == 0 {
			continue
		}
		gap := i - pos[k-1] - 1
		if gap == 0 {
			score += bonusConsecutive
		} else {
			score -= penaltyGapStart + (gap-1)*penaltyGapExtends
		}
	}
	return score
}

// bonusAt is the bonus for a match at c[i]: the start of a word scores.
func bonusAt(c []rune, i int) int {
	if i == 0 {
		return bonusSlash
	}
	prev, cur := c[i-1], c[i]
	switch {
	case prev == '/':
		return bonusSlash
	case prev == '_' || prev == '-' || prev == '.' || prev == ' ':
		return bonusBoundary
	case unicode.IsLower(prev) && unicode.IsUpper(cur):
		return bonusCamel
	}
	return 0
}
