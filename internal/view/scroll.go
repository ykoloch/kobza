package view

// ScrollOff is how many lines of context Scroll keeps above and below
// the cursor's line.
var ScrollOff = 5 // set from the config

// Scroll returns the new top, the first visible line, so that the
// cursor's line has ScrollOff lines of context above and below it on a
// screen of height lines. top never goes below 0.
func Scroll(top, height, line int) int {
	// capped so the margins leave at least one line for the cursor
	so := min(ScrollOff, (height-1)/2)

	// below the window: the cursor's line becomes the last allowed one
	if line >= top+height-so {
		return line + 1 + so - height
	}
	// above the window: the cursor's line becomes the first allowed one
	if line < top+so {
		return max(line-so, 0)
	}
	return top
}
