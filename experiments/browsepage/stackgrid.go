package main

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/haasted/sonos-tui/internal/ui/theme"
)

const (
	maxGridColumns = 3  // the most columns a stack is laid out in
	gridGap        = 2  // the cells between two columns
	gridMarkWidth  = 2  // the cursor and the space after it, before a title
	minGridCell    = 14 // the narrowest a column may get before one is dropped

	// gridCursorGlyph marks the entry the reader is on, as in every list.
	gridCursorGlyph = "▶"
)

// gridEntry is one entry of a stack, opened to browse it, whatever kind of
// container the service says it is.
type gridEntry struct {
	title string
}

// stackGrid draws a section stack as a matrix of up to three columns, read
// row by row, so a handful of short folders do not take a screen of rows.
type stackGrid struct {
	title   string
	entries []gridEntry
	cursor  int  // the index of the entry under the cursor
	width   int  // the cells the grid may use
	blurred bool // another section has the cursor, so none is drawn here
}

var _ tea.Model = stackGrid{}

func (g stackGrid) Init() tea.Cmd { return nil }

// columns is how many columns fit in the width, at most maxGridColumns. It
// does not follow the titles or their count, so grids on one page line up.
func (g stackGrid) columns() int {
	cols := maxGridColumns
	for cols > 1 && (g.width-(cols-1)*gridGap)/cols < minGridCell {
		cols--
	}
	return cols
}

// cellWidth is an equal share of the width for each column. A longer title
// is cut.
func (g stackGrid) cellWidth() int {
	cols := g.columns()
	return max((g.width-(cols-1)*gridGap)/cols, 1)
}

// Update moves the cursor. The edges do not wrap; a step down onto a row too
// short for the column lands on the last entry.
func (g stackGrid) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok || len(g.entries) == 0 {
		return g, nil
	}
	cols, last := g.columns(), len(g.entries)-1
	switch key.String() {
	case "left", "h":
		if g.cursor%cols > 0 {
			g.cursor--
		}
	case "right", "l":
		if g.cursor%cols < cols-1 && g.cursor < last {
			g.cursor++
		}
	case "up", "k":
		if g.cursor >= cols {
			g.cursor -= cols
		}
	case "down", "j":
		if g.cursor/cols < last/cols {
			g.cursor = min(g.cursor+cols, last)
		}
	case "home", "g":
		g.cursor = 0
	case "end", "G":
		g.cursor = last
	}
	return g, nil
}

// leaves reports whether key would take the cursor out of the grid, up from
// its first row or down from its last, rather than move it inside.
func (g stackGrid) leaves(key string) bool {
	cols, last := g.columns(), max(len(g.entries)-1, 0)
	switch key {
	case "up", "k":
		return g.cursor < cols
	case "down", "j":
		return g.cursor/cols == last/cols
	}
	return false
}

// cursorLine is the line of the drawn grid the cursor is on, the heading
// counted.
func (g stackGrid) cursorLine() int {
	line := g.cursor / g.columns()
	if g.title != "" {
		line++
	}
	return line
}

// selected is the entry under the cursor.
func (g stackGrid) selected() (gridEntry, bool) {
	if g.cursor >= len(g.entries) {
		return gridEntry{}, false
	}
	return g.entries[g.cursor], true
}

func (g stackGrid) View() tea.View { return tea.NewView(g.render()) }

// render draws the title, then the entries in rows of columns() cells.
func (g stackGrid) render() string {
	var b strings.Builder
	if g.title != "" {
		b.WriteString(g.heading())
		b.WriteString("\n")
	}
	cols, cell := g.columns(), g.cellWidth()
	for start := 0; start < len(g.entries); start += cols {
		cells := make([]string, 0, cols)
		for i := start; i < min(start+cols, len(g.entries)); i++ {
			cells = append(cells, g.cell(i, cell))
		}
		b.WriteString(strings.Join(cells, strings.Repeat(" ", gridGap)))
		if start+cols < len(g.entries) {
			b.WriteString("\n")
		}
	}
	return b.String()
}

// cell draws entry i in a cell of width cells, with the cursor mark when the
// cursor is on it.
func (g stackGrid) cell(i, width int) string {
	mark := " "
	if i == g.cursor && !g.blurred {
		mark = gridCursorGlyph
	}
	title := clip(g.entries[i].title, width-gridMarkWidth)
	return gridCellStyle().Width(width).Render(mark + " " + title)
}

// heading draws the title set into a rule across the grid, as the search
// draws "Albums" and "Singles & EPs", so it reads as a break, not an entry.
func (g stackGrid) heading() string {
	lead := "── "
	tail := max(g.width-lipgloss.Width(lead)-lipgloss.Width(g.title)-1, 0)
	return gridRuleStyle().Render(lead) + gridTitleStyle().Render(g.title) +
		gridRuleStyle().Render(" "+strings.Repeat("─", tail))
}

// gridTitleStyle and gridRuleStyle are copies of the search's searchKindStyle
// (without the underline) and groupRuleStyle.
func gridTitleStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).
		Foreground(theme.LightDark(lipgloss.Color("#134E4A"), lipgloss.Color("#CCFBF1")))
}

func gridRuleStyle() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(theme.LightDark(lipgloss.Color("#A3A3A3"), lipgloss.Color("#7A7A7A")))
}

func gridCellStyle() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(theme.LightDark(lipgloss.Color("#1F2937"), lipgloss.Color("#E5E7EB")))
}
