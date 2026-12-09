package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/tutor"
)

// play types keys into a fresh editor holding src, as the tutor's
// lessons tell the reader to: ⏎ is Enter, ␛ is Esc.
func play(src, keys string) string {
	a := &App{buf: text.New([]byte(src))}
	for _, r := range keys {
		switch r {
		case '⏎':
			pressKey(a, tcell.KeyEnter)
		case '␛':
			pressKey(a, tcell.KeyEsc)
		default:
			typeKeys(a, string(r))
		}
	}
	return a.buf.String()
}

// The lessons promise what their keys do. Each case is one promise, so a
// change to a key that the tutorial teaches fails here, not in a reader's
// terminal.
func TestTutorLessonsHold(t *testing.T) {
	cases := []struct{ name, src, keys, want string }{
		{"1.3 w selects a word and its space, d deletes", "foo bar baz", "wd", "bar baz"},
		{"1.3 a count selects the whole span", "one two three four", "3wd", "four"},
		{"1.4 d alone deletes the character", "abc", "d", "bc"},
		{"1.4 x selects a line", "a\nb\nc", "xd", "b\nc"},
		{"1.4 3x selects three lines", "a\nb\nc\nd", "3xd", "d"},
		{"1.5 o opens a line below", "one\ntwo", "oX␛", "one\nX\ntwo"},
		{"1.5 O opens a line above", "one\ntwo", "OX␛", "X\none\ntwo"},
		{"1.5 A appends at the end of the line", "one\ntwo", "AX␛", "oneX\ntwo"},
		{"1.5 I inserts at the first non-blank", "  one", "IX␛", "  Xone"},
		{"1.5 a closing pair is typed over", "", "i(a)b␛", "(a)b"},
		{"1.6 u undoes, U redoes", "foo bar", "wdu", "foo bar"},
		{"1.6 U redoes", "foo bar", "wduU", "bar"},
		{"2.2 gl selects to the end of the line", "one\ntwo\nthree", "jgld", "one\n\nthree"},
		{"2.2 3G goes to line 3", "l1\nl2\nl3", "3Gd", "l1\nl2\n3"},
		{"2.3 f includes the character", "hello world", "fod", " world"},
		{"2.3 t stops before it", "hello world", "tod", "o world"},
		{"2.4 xx adds the next line", "a\nb\nc", "xxd", "c"},
		{"2.5 v extends", "foo bar", "vwd", "bar"},
		{"2.5 vgld deletes to the end of the line", "foo bar\nx", "vgld", "\nx"},
		{"2.6 c changes", "foo bar", "wcXX␛", "XXbar"},
		{"2.6 r replaces", "foo bar", "rz", "zoo bar"},
		{"2.7 y and P paste before", "foo bar", "wyP", "foo foo bar"},
		{"2.8 mi( selects inside", "call(first, second)", "fimi(d", "call()"},
		{"2.8 ma( selects around", "x (the whole) y", "fwma(d", "x  y"},
		{"2.8 mi\" selects inside quotes", `name = "replace me"`, `fpmi"d`, `name = ""`},
		{"2.8 2mi( goes one pair outward", "f(a, g(b, h(c)))", "fc2mi(d", "f(a, g())"},
		{"2.8 miw selects the word", "foo bar", "miwd", " bar"},
		{"2.8 maw takes a space with it", "a foo b", "llmawd", "a b"},
		{"2.8 mim selects inside the closest brackets", "a [b (c) d] e", "fcmimd", "a [b () d] e"},
		{"2.9 ms( wraps", "wrap word", "miwms(", "(wrap) word"},
		{"2.9 md\" deletes the quotes", `"unquote me"`, `lmd"`, "unquote me"},
		{"2.9 mr([ replaces the brackets", "(make me square)", "lmr([", "[make me square]"},
		{"3.1 C three times and i types at four places", "a\nb\nc\nd", "CCCi- ␛", "- a\n- b\n- c\n- d"},
		{"3.2 s picks every match inside the selection",
			"The cat sat. The cat ran.\nA cat is a cat.\nCats are not cat food.", "3xscat⏎cdog␛",
			"The dog sat. The dog ran.\nA dog is a dog.\nCats are not dog food."},
		{"3.2 s with a class selects the numbers", "r1, r22, r333", "xs[0-9]+⏎d", "r, r, r"},
		{"4.1 / selects the match", "x bar y bar", "/bar⏎d", "x  y bar"},
		{"4.1 n goes to the next", "x bar y bar", "/bar⏎nd", "x bar y "},
		{"5.4 > indents the line", "a\nb\nc", "jx>", "a\n\tb\nc"},
		{"5.4 J joins", "one\ntwo", "Jx", "one two"},
		{"5.5 | pipes through a command", "c\na\nb", "3x|sort⏎", "a\nb\nc\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, play(c.src, c.keys))
		})
	}
}

// Lesson 6.2 teaches two ways to switch soft wrap, in the command line.
func TestTutorSoftWrapCommands(t *testing.T) {
	a := &App{buf: text.New(nil)}
	run(a, "toggle-soft-wrap")
	require.True(t, a.cfg.Editor.SoftWrap.Enable)
	run(a, "toggle-soft-wrap")
	require.False(t, a.cfg.Editor.SoftWrap.Enable)
	run(a, "set soft-wrap on")
	require.True(t, a.cfg.Editor.SoftWrap.Enable)
	run(a, "set soft-wrap off")
	require.False(t, a.cfg.Editor.SoftWrap.Enable)
}

// The tutorial says a key that is not a plain letter: every command with a
// prefix or a chord is in the text, in the way the lessons write it. A
// feature with no word there is one nobody learns; this fails the day one
// is added. The window keys (C-w) are taught as a menu, in lesson 4.5.
func TestTutorMentionsEveryChord(t *testing.T) {
	page := string(tutor.Text())
	var missing []string
	for _, c := range commands {
		if !strings.Contains(c.keys, " ") || strings.HasPrefix(c.keys, "C-w ") {
			continue
		}
		forms := []string{
			c.keys,
			strings.ReplaceAll(c.keys, " ", ""),
			strings.ReplaceAll(c.keys, "space", "Space"),
		}
		found := false
		for _, f := range forms {
			found = found || strings.Contains(page, f)
		}
		if !found {
			missing = append(missing, fmt.Sprintf("%q (%s)", c.keys, c.name))
		}
	}
	require.Empty(t, missing, "not in the tutorial")
}

// :tutor opens the text in a buffer with no file behind it.
func TestTutorOpensAnUnnamedBuffer(t *testing.T) {
	a := bufDir(t, nil)
	run(a, "tutor")
	require.Equal(t, "", a.path)
	require.True(t, bytes.HasPrefix(a.buf.Bytes(), tutor.Text()[:200]))
	require.False(t, a.modified())
	require.True(t, a.practice)
}

// The student types in the tutorial and nothing of it counts: the buffer
// is not "modified", quitting does not ask, and nothing can write it.
func TestTutorEditsAreNeverSaved(t *testing.T) {
	a := bufDir(t, nil)
	run(a, "tutor")
	typeKeys(a, "xd")
	typeKeys(a, "iscribble")
	pressKey(a, tcell.KeyEsc)
	require.Contains(t, a.buf.String(), "scribble", "the edits are in the buffer")

	require.False(t, a.modified())
	require.False(t, a.anyModified())
	require.False(t, a.tabs()[0].Modified)

	for _, line := range []string{"w", "w notes.txt", "write-all"} {
		run(a, line)
	}
	run(a, "w notes.txt")
	require.True(t, a.msg.err)
	require.Contains(t, a.msg.text, "never saved")
	require.NoFileExists(t, "notes.txt")
	require.Equal(t, "", a.path, "the name was not taken either")

	require.False(t, run(a, "wq"), "a write that fails does not quit")
	require.True(t, run(a, "q"), "quitting does not ask about the edits")
}

// The flag belongs to the tutorial's buffer: another file opened next to
// it is saved as usual, and the tutorial stays practice after a round trip.
func TestPracticeStaysWithItsBuffer(t *testing.T) {
	a := bufDir(t, map[string]string{"a.txt": "alpha"})
	run(a, "tutor")
	run(a, "o a.txt")
	require.False(t, a.practice)
	typeKeys(a, "iX")
	pressKey(a, tcell.KeyEsc)
	require.True(t, a.modified(), "a real file still counts")
	require.False(t, run(a, "q"))
	require.True(t, a.msg.err, "and still blocks quitting")
	run(a, "w")
	require.Equal(t, "Xalpha", readTestFile(t, "a.txt"))

	run(a, "b 1")
	require.True(t, a.practice)
	require.False(t, a.modified())
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

// Reading the tutorial and quitting leaves the next one clean: the buffer
// is a copy.
func TestTutorTextIsACopy(t *testing.T) {
	first := tutor.Text()
	first[0] = 'X'
	require.NotEqual(t, byte('X'), tutor.Text()[0])
}

// The page is for a terminal: it is valid text and its lines fit a
// narrow one, so nothing wraps in the middle of a lesson.
func TestTutorFitsATerminal(t *testing.T) {
	require.True(t, utf8.Valid(tutor.Text()))
	for i, line := range strings.Split(string(tutor.Text()), "\n") {
		require.LessOrEqual(t, utf8.RuneCountInString(line), 65, "line %d: %q", i+1, line)
	}
}

// Every lesson is numbered once, and the chapters run in order.
func TestTutorLessonsAreNumbered(t *testing.T) {
	seen := map[string]bool{}
	for _, line := range strings.Split(string(tutor.Text()), "\n") {
		inner := strings.TrimSpace(strings.Trim(line, "= "))
		if !strings.HasPrefix(line, "=  ") || len(inner) < 4 || inner[0] < '1' || inner[0] > '9' || inner[1] != '.' {
			continue
		}
		num, _, _ := strings.Cut(inner, " ")
		require.False(t, seen[num], "lesson %s appears twice", num)
		seen[num] = true
	}
	for _, want := range []string{"1.1", "1.7", "2.1", "2.9", "3.1", "3.2", "4.1", "4.5", "4.6", "5.1", "5.5", "6.1", "6.2"} {
		require.True(t, seen[want], "lesson %s is missing", want)
	}
}

// Starting the tutor again starts it over: the open one is brought back
// from wherever the student is, fresh, instead of a second copy stacking up.
func TestTutorStartsOver(t *testing.T) {
	a := bufDir(t, map[string]string{"a.txt": "alpha"})
	run(a, "o a.txt")
	run(a, "tutor")
	require.Len(t, a.docs, 2)
	typeKeys(a, "20jxdiscribble")
	pressKey(a, tcell.KeyEsc)
	require.Contains(t, a.buf.String(), "scribble")
	require.NotZero(t, a.top+a.sel.Primary().From())

	run(a, "o a.txt") // the student wanders off to another buffer
	run(a, "tutor")
	require.Len(t, a.docs, 2, "no second copy")
	require.True(t, a.practice)
	require.Equal(t, string(tutor.Text()), a.buf.String(), "the edits are gone")
	require.Zero(t, a.sel.Primary().From(), "back on the first line")
	require.Zero(t, a.top)
	require.Equal(t, mode.Normal, a.mode)

	typeKeys(a, "u")
	require.Equal(t, string(tutor.Text()), a.buf.String(), "and nothing to undo into the old edits")
}

// The first :tutor in an untouched editor takes the empty scratch buffer's place.
func TestTutorReplacesAnEmptyScratch(t *testing.T) {
	a := bufDir(t, nil)
	run(a, "tutor")
	require.Len(t, a.docs, 1)
	require.True(t, a.practice)
}
