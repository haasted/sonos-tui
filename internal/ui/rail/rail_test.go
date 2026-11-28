package rail_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/assert"

	"github.com/haasted/sonos-tui/internal/ui/rail"
)

// Case: fifteen entries, so four columns, the last of three. Keys move the
// cursor in its column and a column at a time, and do not wrap.
func TestRail_Moves(t *testing.T) {
	r := fifteen(72)

	r = r.Update(key("down")).Update(key("down"))
	assert.Equal(t, "Entry 3", selected(t, r))

	r = r.Update(key("right"))
	assert.Equal(t, "Entry 7", selected(t, r))

	r = r.Update(key("right")).Update(key("right"))
	assert.Equal(t, "Entry 15", selected(t, r), "the short last column takes its last entry")

	r = r.Update(key("right")).Update(key("left"))
	assert.Equal(t, "Entry 11", selected(t, r))
}

// Case: up from the first row and down from the last of the column leave
// the rail. On the short last column, its own last row counts.
func TestRail_Leaves(t *testing.T) {
	r := fifteen(72)
	assert.True(t, r.Leaves(key("up")))
	assert.False(t, r.Leaves(key("down")))

	r = r.Update(key("right")).Update(key("right")).Update(key("right"))
	r = r.Update(key("down")).Update(key("down"))
	assert.True(t, r.Leaves(key("down")), "the last column holds three")
}

// Case: the cursor comes in from below. It lands on the column's last row.
func TestRail_ArriveFromBelow(t *testing.T) {
	assert.Equal(t, 4, fifteen(72).Arrive(true, 2).CursorLine())
	assert.Equal(t, 1, fifteen(72).Arrive(false, 2).CursorLine())
}

// Case: the first column in view, and the last. With more to the right, the
// last column in view is cut; at the end nothing is. The titles are long
// enough to reach the cut.
func TestRail_TheLastColumnInViewIsCut(t *testing.T) {
	entries := make([]string, 15)
	for i := range entries {
		entries[i] = fmt.Sprintf("A long title, number %d", i+1)
	}
	r := rail.New("Picks", entries, func(s string) string { return s }).SetWidth(72)
	assert.True(t, cutAtTheEdge(r.View(), 72), "more to the right")

	r = r.Update(key("right")).Update(key("right"))
	assert.False(t, cutAtTheEdge(r.View(), 72), "the end reached")
}

// Case: the last column holds three. The rail still takes a heading and
// Rows lines, so nothing below it moves.
func TestRail_TheHeightNeverChanges(t *testing.T) {
	r := fifteen(72)
	for range 3 {
		r = r.Update(key("right"))
	}
	assert.Len(t, strings.Split(r.View(), "\n"), rail.Rows+1)
}

// Case: the rail with the cursor and without. Only the first has the dots
// and the cursor mark.
func TestRail_OnlyTheFocusedRailHasDotsAndCursor(t *testing.T) {
	focused := fifteen(72).Focus(true).View()
	blurred := fifteen(72).View()

	assert.Contains(t, focused, "● ○ ○ ○")
	assert.Contains(t, focused, "▶")
	assert.NotContains(t, blurred, "●")
	assert.NotContains(t, blurred, "▶")
}

// Case: every line of the rail stays inside its width.
func TestRail_StaysInsideItsWidth(t *testing.T) {
	for _, line := range strings.Split(fifteen(72).Focus(true).View(), "\n") {
		assert.LessOrEqual(t, lipgloss.Width(line), 72)
	}
}

func fifteen(width int) rail.Rail[string] {
	entries := make([]string, 15)
	for i := range entries {
		entries[i] = fmt.Sprintf("Entry %d", i+1)
	}
	return rail.New("Picks", entries, func(s string) string { return s }).SetWidth(width)
}

func selected(t *testing.T, r rail.Rail[string]) string {
	t.Helper()
	s, ok := r.Selected()
	assert.True(t, ok)
	return s
}

// cutAtTheEdge reports whether a title runs into the right edge on any line
// under the heading.
func cutAtTheEdge(view string, width int) bool {
	for _, line := range strings.Split(view, "\n")[1:] {
		if lipgloss.Width(line) == width && !strings.HasSuffix(line, " ") {
			return true
		}
	}
	return false
}

func key(name string) tea.KeyMsg {
	codes := map[string]rune{"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight}
	return tea.KeyPressMsg{Code: codes[name]}
}
