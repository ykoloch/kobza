package theme

import (
	"embed"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	tcell "github.com/gdamore/tcell/v2"
)

// themes are bundled into the binary; ao.toml comes from Helix (MPL-2.0).
//
//go:embed themes/*.toml
var themes embed.FS

// Theme maps scopes like "keyword.storage" to styles.
type Theme struct {
	styles map[string]Style
}

// Get returns the style of scope, falling back to broader scopes: for
// "ui.text.focus" it tries "ui.text", then "ui". Zero Style if none is set.
func (t *Theme) Get(scope string) Style {
	for {
		if s, ok := t.styles[scope]; ok {
			return s
		}
		dot := strings.LastIndexByte(scope, '.')
		if dot < 0 {
			return Style{}
		}
		scope = scope[:dot]
	}
}

// Load reads a bundled theme by name, e.g. "ao".
func Load(name string) (*Theme, error) {
	data, err := themes.ReadFile("themes/" + name + ".toml")
	if err != nil {
		return nil, fmt.Errorf("theme %q: %w", name, err)
	}
	t, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("theme %q: %w", name, err)
	}
	return t, nil
}

// Parse reads a Helix theme: scope = "color" (a foreground) or
// scope = { fg, bg, modifiers, underline }, colors from [palette].
func Parse(data []byte) (*Theme, error) {
	raw, err := resolve(data, 0)
	if err != nil {
		return nil, err
	}

	pal := map[string]string{}
	if p, ok := raw["palette"].(map[string]any); ok {
		for name, v := range p {
			s, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("palette %q: want a string, got %T", name, v)
			}
			pal[name] = s
		}
	}

	t := &Theme{styles: map[string]Style{}}
	for scope, v := range raw {
		// palette is the colors; rainbow is a list of them for brackets
		if scope == "palette" || scope == "rainbow" {
			continue
		}
		s, err := parseStyle(v, pal)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", scope, err)
		}
		t.styles[scope] = s
	}
	return t, nil
}

func parseStyle(v any, pal map[string]string) (Style, error) {
	var s Style
	switch v := v.(type) {
	case string:
		c, err := parseColor(v, pal)
		s.Fg = c
		return s, err
	case map[string]any:
		for key, val := range v {
			var err error
			switch key {
			case "fg":
				s.Fg, err = colorField(val, pal)
			case "bg":
				s.Bg, err = colorField(val, pal)
			case "modifiers":
				s.Attrs, err = parseModifiers(val)
			case "underline":
				err = parseUnderline(&s, val, pal)
			default:
				err = fmt.Errorf("unknown key %q", key)
			}
			if err != nil {
				return s, err
			}
		}
		return s, nil
	}
	return s, fmt.Errorf("want a color or a table, got %T", v)
}

func colorField(v any, pal map[string]string) (tcell.Color, error) {
	s, ok := v.(string)
	if !ok {
		return tcell.ColorDefault, fmt.Errorf("want a color name, got %T", v)
	}
	return parseColor(s, pal)
}

// ansi is Helix's default palette: the terminal's 16 colors by name.
var ansi = map[string]tcell.Color{
	"default":       tcell.ColorReset,
	"black":         tcell.PaletteColor(0),
	"red":           tcell.PaletteColor(1),
	"green":         tcell.PaletteColor(2),
	"yellow":        tcell.PaletteColor(3),
	"blue":          tcell.PaletteColor(4),
	"magenta":       tcell.PaletteColor(5),
	"cyan":          tcell.PaletteColor(6),
	"light-gray":    tcell.PaletteColor(7),
	"gray":          tcell.PaletteColor(8),
	"light-red":     tcell.PaletteColor(9),
	"light-green":   tcell.PaletteColor(10),
	"light-yellow":  tcell.PaletteColor(11),
	"light-blue":    tcell.PaletteColor(12),
	"light-magenta": tcell.PaletteColor(13),
	"light-cyan":    tcell.PaletteColor(14),
	"white":         tcell.PaletteColor(15),
}

// parseColor resolves a palette name first (themes redefine "red" and
// the like), then an ANSI name, then "#rrggbb".
func parseColor(name string, pal map[string]string) (tcell.Color, error) {
	if hex, ok := pal[name]; ok {
		name = hex
	}
	if c, ok := ansi[name]; ok {
		return c, nil
	}
	// #rgb is #rrggbb with each digit doubled
	if len(name) == 4 && name[0] == '#' {
		name = "#" + string([]byte{name[1], name[1], name[2], name[2], name[3], name[3]})
	}
	if len(name) == 7 && name[0] == '#' {
		if v, err := strconv.ParseUint(name[1:], 16, 32); err == nil {
			return tcell.NewHexColor(int32(v)), nil
		}
	}
	return tcell.ColorDefault, fmt.Errorf("unknown color %q", name)
}

var modifiers = map[string]tcell.AttrMask{
	"bold":        tcell.AttrBold,
	"dim":         tcell.AttrDim,
	"italic":      tcell.AttrItalic,
	"slow_blink":  tcell.AttrBlink,
	"rapid_blink": tcell.AttrBlink,
	"reversed":    tcell.AttrReverse,
	"crossed_out": tcell.AttrStrikeThrough,
	// tcell can't hide text; underlined goes through Style.Underline
	"hidden": tcell.AttrNone,
}

func parseModifiers(v any) (tcell.AttrMask, error) {
	list, ok := v.([]any)
	if !ok {
		return 0, fmt.Errorf("modifiers: want a list, got %T", v)
	}
	var attrs tcell.AttrMask
	for _, m := range list {
		name, _ := m.(string)
		if name == "underlined" {
			attrs |= tcell.AttrUnderline
			continue
		}
		a, ok := modifiers[name]
		if !ok {
			return 0, fmt.Errorf("unknown modifier %v", m)
		}
		attrs |= a
	}
	return attrs, nil
}

var underlines = map[string]tcell.UnderlineStyle{
	"line":        tcell.UnderlineStyleSolid,
	"curl":        tcell.UnderlineStyleCurly,
	"dashed":      tcell.UnderlineStyleDashed,
	"dotted":      tcell.UnderlineStyleDotted,
	"double_line": tcell.UnderlineStyleDouble,
}

// parseUnderline reads underline = { color, style }.
func parseUnderline(s *Style, v any, pal map[string]string) error {
	tbl, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("underline: want a table, got %T", v)
	}
	for key, val := range tbl {
		switch key {
		case "color":
			c, err := colorField(val, pal)
			if err != nil {
				return err
			}
			s.UnderlineColor = c
		case "style":
			name, _ := val.(string)
			u, ok := underlines[name]
			if !ok {
				return fmt.Errorf("unknown underline style %v", val)
			}
			s.Underline = u
		default:
			return fmt.Errorf("underline: unknown key %q", key)
		}
	}
	return nil
}

// resolve reads a theme's TOML and puts it over the theme it inherits
// from, if any: the child's scopes win, and so do its palette's colors.
func resolve(data []byte, depth int) (map[string]any, error) {
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	parent, ok := raw["inherits"].(string)
	if !ok {
		return raw, nil
	}
	if depth > 8 {
		return nil, fmt.Errorf("inherits goes too deep at %q", parent)
	}
	pdata, err := themes.ReadFile("themes/" + parent + ".toml")
	if err != nil {
		return nil, fmt.Errorf("inherits %q: %w", parent, err)
	}
	base, err := resolve(pdata, depth+1)
	if err != nil {
		return nil, err
	}
	delete(raw, "inherits")
	basePal, _ := base["palette"].(map[string]any)
	pal := map[string]any{}
	for k, v := range basePal {
		pal[k] = v
	}
	if childPal, ok := raw["palette"].(map[string]any); ok {
		for k, v := range childPal {
			pal[k] = v
		}
	}
	for k, v := range raw {
		base[k] = v
	}
	base["palette"] = pal
	return base, nil
}

// Names lists the bundled themes, sorted.
func Names() []string {
	entries, _ := themes.ReadDir("themes")
	var out []string
	for _, e := range entries {
		out = append(out, strings.TrimSuffix(e.Name(), ".toml"))
	}
	sort.Strings(out)
	return out
}

// Straight makes every curly, dotted or dashed underline a plain one, for
// terminals or tastes without undercurl.
func (t *Theme) Straight() {
	for scope, s := range t.styles {
		if s.Underline != tcell.UnderlineStyleNone {
			s.Underline = tcell.UnderlineStyleSolid
			t.styles[scope] = s
		}
	}
}
