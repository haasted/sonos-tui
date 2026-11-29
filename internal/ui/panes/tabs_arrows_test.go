package panes_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/haasted/sonos-tui/internal/ui/panes"
)

// Case: stepping right through more rooms than fit. The first visible tab
// must stay in its column when rooms start to hide on the left.
func TestTabs_OverflowRowKeepsFirstTabStillWhileStepping(t *testing.T) {
	tabs := overflowingTabs()

	var columns []int
	for active := range tabs.Items {
		tabs.Active = active
		columns = append(columns, firstTabColumn(t, plainRow(tabs)))
	}

	for active, column := range columns {
		assert.Equal(t, columns[0], column, "first tab moved when room %d is active", active)
	}
}

// Case: the left end of an overflowing row. The ‹ is drawn, but dim,
// because nothing is hidden on that side.
func TestTabs_OverflowRowDrawsDimLeftArrowAtTheStart(t *testing.T) {
	tabs := overflowingTabs()

	tabs.Active = 0
	resting := arrowStyle(t, tabs, "‹")
	tabs.Active = len(tabs.Items) - 1
	usable := arrowStyle(t, tabs, "‹")

	assert.NotEqual(t, usable, resting, "the ‹ with nothing behind it reads like one that can go")
}

// Case: the right end of an overflowing row. The › stays, dim, as the ‹
// does at the other end.
func TestTabs_OverflowRowDrawsDimRightArrowAtTheEnd(t *testing.T) {
	tabs := overflowingTabs()

	tabs.Active = len(tabs.Items) - 1
	resting := arrowStyle(t, tabs, "›")
	tabs.Active = 0
	usable := arrowStyle(t, tabs, "›")

	assert.NotEqual(t, usable, resting, "the › with nothing behind it reads like one that can go")
}

// Case: a row that fits. It has no arrows and starts at the left edge.
func TestTabs_RowThatFitsHasNoArrows(t *testing.T) {
	tabs := panes.NewTabs([]panes.Tab{
		{Title: "Stue", Content: panes.StaticContent("a")},
		{Title: "Køkken", Content: panes.StaticContent("b")},
	})
	tabs.Width = 60

	for active := range tabs.Items {
		tabs.Active = active
		assert.Equal(t, " ⣀ Stue  ⣀ Køkken", strings.TrimRight(plainRow(tabs), " "))
	}
}

// overflowingTabs is a household with more rooms than fit in its width.
func overflowingTabs() panes.Tabs {
	names := []string{"Stue", "Køkken", "Bad", "Kontor", "Soveværelse", "Gang", "Have", "Kælder"}
	items := make([]panes.Tab, len(names))
	for i, name := range names {
		items[i] = panes.Tab{Title: name, Content: panes.StaticContent(name)}
	}
	tabs := panes.NewTabs(items)
	tabs.Width = 40
	return tabs
}

// plainRow is the tab row without its escape sequences.
func plainRow(tabs panes.Tabs) string {
	return ansi.Strip(strings.Split(tabs.View(), "\n")[0])
}

// firstTabColumn is the column of the first status glyph on the row.
func firstTabColumn(t *testing.T, row string) int {
	t.Helper()
	at := strings.Index(row, "⣀")
	require.GreaterOrEqual(t, at, 0, "no tab on row %q", row)
	return ansi.StringWidth(row[:at])
}

// arrowStyle is the escape sequence the arrow is drawn with. It fails when
// the arrow is not on the row.
func arrowStyle(t *testing.T, tabs panes.Tabs, arrow string) string {
	t.Helper()
	row := strings.Split(tabs.View(), "\n")[0]
	require.Contains(t, ansi.Strip(row), arrow)
	return styleAround(row, arrow)
}
