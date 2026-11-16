package view

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Scroll keeps the cursor's line inside [top+so, top+height-so): at least
// so lines of context above and below it. so is ScrollOff, capped at
// (height-1)/2 so the margins never overlap on a small screen. top never
// goes below 0. Cases assume ScrollOff == 5.
func TestScroll(t *testing.T) {
	cases := []struct {
		name   string
		top    int
		height int
		line   int
		want   int
	}{
		// height 20, so 5: the cursor's allowed lines are [top+5, top+15)
		{"start of buffer", 0, 20, 0, 0},
		{"inside the window", 0, 20, 14, 0},
		// line 15 is 5 lines above the bottom edge (row 19): scroll by one
		{"enters the bottom margin", 0, 20, 15, 1},
		// a far jump (like G): the cursor lands so lines above the bottom
		{"far jump down", 0, 20, 100, 86},
		{"inside after scrolling", 10, 20, 20, 10},
		{"top margin edge stays", 10, 20, 15, 10},
		{"bottom margin edge stays", 10, 20, 24, 10},
		{"enters the top margin", 10, 20, 14, 9},
		{"crosses the bottom margin", 10, 20, 25, 11},
		// line 2 wants top -3: no lines above 0, clamp
		{"near the start clamps", 3, 20, 2, 0},
		{"far jump up", 86, 20, 0, 0},
		// height 5: so is capped to 2, the cursor's allowed lines are [top+2, top+3)
		{"small screen, inside", 0, 5, 2, 0},
		{"small screen, scrolls down", 0, 5, 3, 1},
		{"small screen, scrolls up", 1, 5, 2, 0},
		// height 1 and 2: so is 0, the window is just the visible lines
		{"one line screen stays", 0, 1, 0, 0},
		{"one line screen follows", 0, 1, 1, 1},
		{"one line screen follows up", 5, 1, 3, 3},
		{"two line screen, last row", 0, 2, 1, 0},
		{"two line screen, scrolls", 0, 2, 2, 1},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, Scroll(c.top, c.height, c.line))
		})
	}
}
