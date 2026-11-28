// Package grid draws a short list of entries as a matrix of up to three
// equal columns, read row by row, under a rule heading. A handful of short
// entries then take a few rows, not a screen of them.
package grid

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	maxColumns = 3  // the most columns a grid is laid out in
	gap        = 2  // the cells between two columns
	minCell    = 14 // the narrowest a column gets before one is dropped

	// MarkWidth is the cursor and the space after it, before a title.
	MarkWidth = 2

	// CursorGlyph marks the entry the reader is on, as in every list.
	CursorGlyph = "▶"
)

// Styles colour a grid: its heading's title and rule, and its entries.
type Styles struct {
	Title lipgloss.Style
	Rule  lipgloss.Style
	Entry lipgloss.Style
}

// Grid is a titled list of entries of the caller's type, drawn in columns.
// The caller adds any entry of its own, such as "View all", to entries.
type Grid[T any] struct {
	Title  string
	Styles Styles

	entries []T
	label   func(T) string // an entry's title
	cursor  int            // the index of the entry under the cursor
	width   int            // the cells the grid may use
	blurred bool           // another component has the cursor, so none is drawn
}

// New is a grid of entries, each drawn as label says.
func New[T any](title string, entries []T, label func(T) string) Grid[T] {
	return Grid[T]{Title: title, entries: entries, label: label}
}

// SetWidth sets the cells the grid may use.
func (g Grid[T]) SetWidth(width int) Grid[T] {
	g.width = width
	return g
}

// Focus says whether the grid has the cursor. Without it, none is drawn.
func (g Grid[T]) Focus(focused bool) Grid[T] {
	g.blurred = !focused
	return g
}

// Columns is how many columns fit in the width. It does not follow the
// titles or their count, so grids on one page line up.
func (g Grid[T]) Columns() int {
	cols := maxColumns
	for cols > 1 && (g.width-(cols-1)*gap)/cols < minCell {
		cols--
	}
	return cols
}

// cellWidth is an equal share of the width for each column.
func (g Grid[T]) cellWidth() int {
	cols := g.Columns()
	return max((g.width-(cols-1)*gap)/cols, 1)
}

// Update moves the cursor. The edges do not wrap; a step down onto a row too
// short for the column lands on the last entry.
func (g Grid[T]) Update(msg tea.KeyMsg) Grid[T] {
	if len(g.entries) == 0 {
		return g
	}
	cols, last := g.Columns(), len(g.entries)-1
	switch msg.String() {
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
	}
	return g
}

// Leaves reports whether msg would take the cursor out of the grid, up from
// its first row or down from its last, rather than move it inside.
func (g Grid[T]) Leaves(msg tea.KeyMsg) bool {
	cols, last := g.Columns(), max(len(g.entries)-1, 0)
	switch msg.String() {
	case "up", "k":
		return g.cursor < cols
	case "down", "j":
		return g.cursor/cols == last/cols
	}
	return false
}

// Arrive puts the cursor in the grid as it comes from above or below: on the
// first or last row, in column as near as the row allows.
func (g Grid[T]) Arrive(fromBelow bool, column int) Grid[T] {
	if len(g.entries) == 0 {
		return g
	}
	cols, row := g.Columns(), 0
	if fromBelow {
		row = (len(g.entries) - 1) / cols
	}
	g.cursor = min(row*cols+min(column, cols-1), len(g.entries)-1)
	return g
}

// Column is the column the cursor is in.
func (g Grid[T]) Column() int { return g.cursor % g.Columns() }

// Cursor is the index of the entry under the cursor.
func (g Grid[T]) Cursor() int { return g.cursor }

// CursorLine is the line of View the cursor is on, the heading counted.
func (g Grid[T]) CursorLine() int {
	line := g.cursor / g.Columns()
	if g.Title != "" {
		line++
	}
	return line
}

// Selected is the entry under the cursor.
func (g Grid[T]) Selected() (T, bool) {
	if g.cursor >= len(g.entries) {
		var zero T
		return zero, false
	}
	return g.entries[g.cursor], true
}

// View draws the heading, then the entries in rows of Columns cells.
func (g Grid[T]) View() string {
	var lines []string
	if g.Title != "" {
		lines = append(lines, Heading(g.Title, "", g.width, g.Styles))
	}
	cols, cell := g.Columns(), g.cellWidth()
	for start := 0; start < len(g.entries); start += cols {
		cells := make([]string, 0, cols)
		for i := start; i < min(start+cols, len(g.entries)); i++ {
			cells = append(cells, g.cell(i, cell))
		}
		lines = append(lines, strings.Join(cells, strings.Repeat(" ", gap)))
	}
	return strings.Join(lines, "\n")
}

// cell draws entry i in a cell width cells wide, with the cursor mark when
// the cursor is on it.
func (g Grid[T]) cell(i, width int) string {
	mark := " "
	if i == g.cursor && !g.blurred {
		mark = CursorGlyph
	}
	title := ansi.Truncate(g.label(g.entries[i]), width-MarkWidth, "…")
	return g.Styles.Entry.Width(width).Render(mark + " " + title)
}

// Heading draws title set into a rule across width, with right set into its
// right end when given, so it reads as a break between sections.
func Heading(title, right string, width int, s Styles) string {
	lead := "── "
	used := lipgloss.Width(lead) + lipgloss.Width(title) + 1
	if right != "" {
		used += lipgloss.Width(right) + 4
	}
	line := s.Rule.Render(lead) + s.Title.Render(title) +
		s.Rule.Render(" "+strings.Repeat("─", max(width-used, 0)))
	if right != "" {
		line += s.Rule.Render(" ") + right + s.Rule.Render(" ──")
	}
	return line
}
