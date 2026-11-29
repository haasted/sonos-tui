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

// Case: a row that fits. It has no arrows, starts at the left edge and is
// not padded out to the full width.
func TestTabs_RowThatFitsHasNoArrows(t *testing.T) {
	tabs := panes.NewTabs([]panes.Tab{
		{Title: "Stue", Content: panes.StaticContent("a")},
		{Title: "Køkken", Content: panes.StaticContent("b")},
	})
	tabs.Width = 60

	for active := range tabs.Items {
		tabs.Active = active
		assert.Equal(t, " ⣀ Stue  ⣀ Køkken ", plainRow(tabs))
	}
}

// Case: stepping through more rooms than fit. The › must stay in one
// column, at the right edge of the row, while the tabs in view change.
func TestTabs_OverflowRowKeepsRightArrowAtTheEdge(t *testing.T) {
	tabs := overflowingTabs()

	for active := range tabs.Items {
		tabs.Active = active
		row := plainRow(tabs)
		at := strings.Index(row, "›")
		require.GreaterOrEqual(t, at, 0, "no › on row %q", row)
		assert.Equal(t, tabs.Width-2, ansi.StringWidth(row[:at]),
			"› is not at the right edge when room %d is active: %q", active, row)
	}
}

// Case: an overflowing row with notes. Each note must start under the
// title of its own tab, for every room in view. Each note is its tab's
// title, so that no note is wider than its tab.
func TestTabs_OverflowRowKeepsNotesUnderTheirTabs(t *testing.T) {
	tabs := overflowingTabs()
	for i := range tabs.Items {
		tabs.Items[i].Notes = []string{tabs.Items[i].Title}
	}

	for active := range tabs.Items {
		tabs.Active = active
		lines := strings.Split(ansi.Strip(tabs.View()), "\n")
		notes, row := lines[0], lines[1]
		for _, item := range tabs.Items {
			title := strings.Index(row, " "+item.Title+" ")
			if title < 0 {
				continue
			}
			note := strings.Index(notes, item.Title)
			require.GreaterOrEqual(t, note, 0, "no note for %s on %q", item.Title, notes)
			assert.Equal(t, ansi.StringWidth(row[:title+1]), ansi.StringWidth(notes[:note]),
				"note of %s is not under its tab when room %d is active", item.Title, active)
		}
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
