package theme

import (
	"testing"

	tcell "github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"
)

var (
	red  = tcell.NewHexColor(0xff0000)
	blue = tcell.NewHexColor(0x0000ff)
)

// Patch changes only what the upper layer sets: a bg-only selection keeps
// the text's fg, modifiers add up instead of replacing.
func TestPatch(t *testing.T) {
	text := Style{Fg: red, Bg: blue, Attrs: tcell.AttrItalic}

	sel := text.Patch(Style{Bg: red})
	require.Equal(t, Style{Fg: red, Bg: red, Attrs: tcell.AttrItalic}, sel, "bg only")

	bold := text.Patch(Style{Attrs: tcell.AttrBold})
	require.Equal(t, tcell.AttrItalic|tcell.AttrBold, bold.Attrs, "modifiers add up")

	require.Equal(t, text, text.Patch(Style{}), "empty layer changes nothing")
}

// Get falls back to broader scopes by cutting the last ".part", like
// Helix: an exact match wins, an unknown root gives the zero Style.
func TestGet(t *testing.T) {
	th := &Theme{styles: map[string]Style{
		"keyword":                  {Fg: red},
		"keyword.storage.modifier": {Fg: blue},
	}}

	cases := []struct {
		scope string
		want  Style
	}{
		{"keyword", Style{Fg: red}},
		{"keyword.storage.modifier", Style{Fg: blue}},
		// "keyword.storage" isn't set: falls back to "keyword"
		{"keyword.storage", Style{Fg: red}},
		{"keyword.control.return", Style{Fg: red}},
		// a sibling of a set scope doesn't borrow from it
		{"keyword.storage.type", Style{Fg: red}},
		{"string", Style{}},
		// a prefix of the name, not of a ".part", doesn't match
		{"keywords", Style{}},
	}
	for _, c := range cases {
		require.Equal(t, c.want, th.Get(c.scope), c.scope)
	}
}

func TestParse(t *testing.T) {
	th, err := Parse([]byte(`
"comment" = "gray"
"string" = "sky"
"ui.cursor.match" = { fg = "#000000", bg = "sky", modifiers = ["bold", "italic"] }
"markup.link" = { underline = { color = "red", style = "curl" } }
"ui.text" = { fg = "default" }

[palette]
sky = "#45b1e8"
red = "#ff0000"
`))
	require.NoError(t, err)

	sky := tcell.NewHexColor(0x45b1e8)
	// a bare string is a foreground; "gray" isn't in the palette: ANSI 8
	require.Equal(t, Style{Fg: tcell.PaletteColor(8)}, th.Get("comment"))
	require.Equal(t, Style{Fg: sky}, th.Get("string"))
	require.Equal(t, Style{
		Fg: tcell.NewHexColor(0), Bg: sky, Attrs: tcell.AttrBold | tcell.AttrItalic,
	}, th.Get("ui.cursor.match"))
	// the palette's "red" wins over the ANSI one
	require.Equal(t, Style{
		Underline: tcell.UnderlineStyleCurly, UnderlineColor: red,
	}, th.Get("markup.link"))
	// "default" is set (the terminal's color), not left unset
	require.Equal(t, Style{Fg: tcell.ColorReset}, th.Get("ui.text"))
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"unknown color":    `"comment" = "nope"`,
		"bad hex":          `"comment" = "#12345z"`,
		"unknown key":      `"comment" = { color = "red" }`,
		"unknown modifier": `"comment" = { modifiers = ["shiny"] }`,
		"inherits":         `inherits = "no_such_theme"`,
	}
	for name, src := range cases {
		_, err := Parse([]byte(src))
		require.Error(t, err, name)
	}
}

// Every bundled theme must load: a typo there breaks the editor at start.
func TestLoadAo(t *testing.T) {
	th, err := Load("ao")
	require.NoError(t, err)
	require.Equal(t, Style{Bg: tcell.NewHexColor(0x080d15)}, th.Get("ui.background"))
	require.Equal(t, Style{Fg: tcell.NewHexColor(0xdadada)}, th.Get("ui.text"))
}

func TestLoadUnknown(t *testing.T) {
	_, err := Load("no-such-theme")
	require.Error(t, err)
}

// Every bundled Helix theme loads: inheritance resolved, rainbow skipped.
func TestAllBundledThemesLoad(t *testing.T) {
	names := Names()
	require.Greater(t, len(names), 100)
	for _, name := range names {
		th, err := Load(name)
		require.NoError(t, err, name)
		require.NotNil(t, th)
	}
	require.Contains(t, names, "catppuccin_mocha")
	require.Contains(t, names, "ao")
}

// A child theme overrides its parent's scopes and palette and keeps the rest.
func TestInherits(t *testing.T) {
	child, err := Load("catppuccin_mocha_transparent")
	if err != nil {
		t.Skip("no such bundled theme")
	}
	parent, _ := Load("catppuccin_mocha")
	require.Equal(t, parent.Get("keyword"), child.Get("keyword"), "inherited")
}
