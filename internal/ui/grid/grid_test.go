package grid_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/assert"

	"github.com/haasted/sonos-tui/internal/ui/grid"
)

// Case: five entries in three columns. Each key, from a given entry, lands
// where reading order says; the edges do not wrap.
func TestGrid_Moves(t *testing.T) {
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
	} {
		g := fiveAt(t, tc.from, 80)
		assert.Equal(t, tc.want, g.Update(key(tc.key)).Cursor(), name)
	}
}

// Case: up from the first row and down from the last leave the grid; other
// moves stay inside it.
func TestGrid_Leaves(t *testing.T) {
	assert.True(t, fiveAt(t, 1, 80).Leaves(key("up")))
	assert.False(t, fiveAt(t, 1, 80).Leaves(key("down")))
	assert.True(t, fiveAt(t, 3, 80).Leaves(key("down")))
	assert.False(t, fiveAt(t, 3, 80).Leaves(key("up")))
	assert.False(t, fiveAt(t, 3, 80).Leaves(key("right")))
}

// Case: the cursor comes in from above in the third column, and from below
// in the third column of a short last row. It keeps the column it can.
func TestGrid_ArriveKeepsTheColumn(t *testing.T) {
	g := five(80)

	assert.Equal(t, 2, g.Arrive(false, 2).Cursor())
	assert.Equal(t, 4, g.Arrive(true, 2).Cursor())
	assert.Equal(t, 3, g.Arrive(true, 0).Cursor())
}

// Case: the terminal narrows. Columns go from three to one, and two entries
// still take a third of the width each, so grids on one page line up.
func TestGrid_ColumnsFitTheWidth(t *testing.T) {
	assert.Equal(t, 3, five(80).Columns())
	assert.Equal(t, 2, five(34).Columns())
	assert.Equal(t, 1, five(10).Columns())
	assert.Equal(t, 3, grid.New("", []string{"a", "b"}, label).SetWidth(80).Columns())
}

// Case: five entries in three columns, with and without the cursor. A
// heading the full width and two rows, the mark only where it has focus.
func TestGrid_View(t *testing.T) {
	lines := strings.Split(five(80).View(), "\n")

	assert.Len(t, lines, 3)
	assert.Equal(t, 80, lipgloss.Width(lines[0]))
	assert.True(t, strings.HasPrefix(lines[1], grid.CursorGlyph+" Artists"))
	assert.NotContains(t, five(80).Focus(false).View(), grid.CursorGlyph)
}

// Case: a title longer than its column. It is cut with an ellipsis and the
// row stays inside the width.
func TestGrid_ALongTitleIsCut(t *testing.T) {
	g := grid.New("", []string{strings.Repeat("x", 40)}, label).SetWidth(48)

	assert.Contains(t, g.View(), "…")
	assert.LessOrEqual(t, lipgloss.Width(g.View()), 48)
}

// Case: a heading with something set into its right end, and without. Both
// are the full width.
func TestHeading_IsTheFullWidth(t *testing.T) {
	assert.Equal(t, 60, lipgloss.Width(grid.Heading("Picks", "", 60, grid.Styles{})))
	assert.Equal(t, 60, lipgloss.Width(grid.Heading("Picks", "○ ● ○", 60, grid.Styles{})))
}

func label(s string) string { return s }

func five(width int) grid.Grid[string] {
	entries := []string{"Artists", "Albums", "Songs", "Playlists", "Recently Added"}
	return grid.New("Library", entries, label).SetWidth(width)
}

// fiveAt is five(width) with the cursor on entry at, reached by keys.
func fiveAt(t *testing.T, at, width int) grid.Grid[string] {
	t.Helper()
	g := five(width)
	for range at / g.Columns() {
		g = g.Update(key("down"))
	}
	for range at % g.Columns() {
		g = g.Update(key("right"))
	}
	assert.Equal(t, at, g.Cursor())
	return g
}

func key(name string) tea.KeyMsg {
	codes := map[string]rune{"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight}
	if code, ok := codes[name]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	return tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
}
