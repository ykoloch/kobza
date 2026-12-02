package render

import tcell "github.com/gdamore/tcell/v2"

// The Helix "ao" palette, hard-coded until themes come from config.
var (
	deepAbyss = tcell.NewRGBColor(0x08, 0x0d, 0x15) // editor background
	lightPurp = tcell.NewRGBColor(0x75, 0x33, 0xbd) // selection
	cursorBg  = tcell.NewRGBColor(0xd8, 0xde, 0xe9) // block cursor
	slateGray = tcell.NewRGBColor(0x83, 0x8a, 0x97) // inactive line numbers
	white     = tcell.NewRGBColor(0xda, 0xda, 0xda) // text
)

// Styles are built on baseStyle
var (
	baseStyle      = tcell.StyleDefault.Background(deepAbyss).Foreground(white)
	selectionStyle = baseStyle.Background(lightPurp)
	cursorStyle    = baseStyle.Background(cursorBg).Foreground(deepAbyss)
	lineNrStyle    = baseStyle.Foreground(slateGray).Dim(true)
)
