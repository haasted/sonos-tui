package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

// Case: five entries in three columns. Each key, from a given entry, lands
// where reading order says; the edges do not wrap.
func TestStackGrid_Moves(t *testing.T) {
	for name, tc := range map[string]struct {
		from int
		key  string
		want int
	}{
		"right":                   {0, "right", 1},
		"right at the row's end":  {2, "right", 2},
		"right at the last entry": {4, "l", 4},
		"left at the row's start": {3, "left", 3},
		"down":                    {1, "down", 4},
		"down onto a short row":   {2, "j", 4},
		"down on the last row":    {4, "down", 4},
		"up":                      {4, "up", 1},
		"up on the first row":     {1, "k", 1},
		"end":                     {0, "G", 4},
		"home":                    {4, "home", 0},
	} {
		g := fiveGrid(80)
		g.cursor = tc.from
		got, _ := g.Update(key(tc.key))
		assert.Equal(t, tc.want, got.(stackGrid).cursor, name)
	}
}

// Case: the terminal narrows. Columns go from three to one, never past the
// width. Two entries still take a third of the width each, to line up.
func TestStackGrid_ColumnsFitTheWidth(t *testing.T) {
	assert.Equal(t, 3, fiveGrid(80).columns())
	assert.Equal(t, 2, fiveGrid(34).columns())
	assert.Equal(t, 1, fiveGrid(10).columns())
	two := fiveGrid(80)
	two.entries = two.entries[:2]
	assert.Equal(t, 3, two.columns())
}

// Case: five entries drawn in three columns take a heading and two rows, and
// no row is wider than the grid. The heading is a rule across the full width.
func TestStackGrid_RendersRowsOfColumns(t *testing.T) {
	lines := strings.Split(fiveGrid(80).render(), "\n")
	assert.Len(t, lines, 3)
	assert.Equal(t, 80, len([]rune(stripANSI(lines[0]))))
	for _, line := range lines {
		assert.LessOrEqual(t, len([]rune(stripANSI(line))), 80)
	}
}

func fiveGrid(width int) stackGrid {
	return stackGrid{title: "Your Library", entries: libraryEntries[:5], width: width}
}

func key(s string) tea.KeyMsg {
	switch s {
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "home":
		return tea.KeyPressMsg{Code: tea.KeyHome}
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

// stripANSI drops the escape sequences, so a line's width can be counted.
func stripANSI(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '\x1b':
			in = true
		case in && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'):
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return b.String()
}
