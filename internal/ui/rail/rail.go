// Package rail draws a long row of entries as columns of four, side by side
// from the one with the cursor. The last column in view is cut, so the
// reader sees there is more, and dots in the heading say where they are.
package rail

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/haasted/sonos-tui/internal/ui/dots"
	"github.com/haasted/sonos-tui/internal/ui/grid"
)

const (
	// Rows is how many entries a column holds, and so how many lines a rail
	// takes under its heading, whatever it holds.
	Rows = 4

	columnWidth = 24   // about how wide a column is
	shownOfCut  = 0.35 // how much of the last column in view shows
	titleGap    = 2    // the cells kept free after a title
)

// Styles colour a rail: its heading, its entries and its dots.
type Styles struct {
	Heading grid.Styles
	Entry   lipgloss.Style
	Dots    dots.Styles
}

// Rail is a titled row of entries of the caller's type. Its height never
// changes, so turning a column moves nothing above or below it.
type Rail[T any] struct {
	Title  string
	Styles Styles

	entries []T
	label   func(T) string // an entry's title
	column  int            // the column with the cursor, drawn first
	row     int            // the cursor's row in that column
	width   int            // the cells the rail may use
	focused bool           // the rail has the cursor
}

// New is a rail of entries, each drawn as label says.
func New[T any](title string, entries []T, label func(T) string) Rail[T] {
	return Rail[T]{Title: title, entries: entries, label: label}
}

// SetWidth sets the cells the rail may use.
func (r Rail[T]) SetWidth(width int) Rail[T] {
	r.width = width
	return r
}

// Focus says whether the rail has the cursor. Only then are the cursor and
// the dots drawn: on the others, the cut column says there is more.
func (r Rail[T]) Focus(focused bool) Rail[T] {
	r.focused = focused
	return r
}

// columns is how many columns the entries fill.
func (r Rail[T]) columns() int { return (len(r.entries) + Rows - 1) / Rows }

// inColumn is how many entries the column with the cursor holds.
func (r Rail[T]) inColumn() int { return min(Rows, len(r.entries)-r.column*Rows) }

// Update moves the cursor: up and down in its column, left and right a
// column at a time. The edges do not wrap.
func (r Rail[T]) Update(msg tea.KeyMsg) Rail[T] {
	switch msg.String() {
	case "up", "k":
		r.row = max(r.row-1, 0)
	case "down", "j":
		r.row = min(r.row+1, max(r.inColumn()-1, 0))
	case "right", "l":
		if r.column < r.columns()-1 {
			r.column++
			r.row = min(r.row, r.inColumn()-1)
		}
	case "left", "h":
		r.column = max(r.column-1, 0)
	}
	return r
}

// Leaves reports whether msg would take the cursor out of the rail, up from
// its first row or down from the last of its column.
func (r Rail[T]) Leaves(msg tea.KeyMsg) bool {
	switch msg.String() {
	case "up", "k":
		return r.row == 0
	case "down", "j":
		return r.row >= r.inColumn()-1
	}
	return false
}

// Arrive puts the cursor in the rail as it comes from above or below: on the
// first or last row of the column in view. A rail has one column in view, so
// the caller's column does not count.
func (r Rail[T]) Arrive(fromBelow bool, _ int) Rail[T] {
	r.row = 0
	if fromBelow {
		r.row = max(r.inColumn()-1, 0)
	}
	return r
}

// Column is the column the cursor is in, as a page sees it: always the first.
func (r Rail[T]) Column() int { return 0 }

// CursorLine is the line of View the cursor is on, the heading counted.
func (r Rail[T]) CursorLine() int { return r.row + 1 }

// Index is the index of the entry under the cursor.
func (r Rail[T]) Index() int { return r.column*Rows + r.row }

// Selected is the entry under the cursor.
func (r Rail[T]) Selected() (T, bool) {
	n := r.Index()
	if n >= len(r.entries) {
		var zero T
		return zero, false
	}
	return r.entries[n], true
}

// View draws the heading, with the dots when the rail has the cursor, and
// Rows lines of columns from the one with the cursor, the last in view cut.
func (r Rail[T]) View() string {
	where := ""
	if r.focused {
		where = dots.Render(r.column, r.columns(), r.Styles.Dots)
	}
	lines := []string{grid.Heading(r.Title, where, r.width, r.Styles.Heading)}
	width := cutColumnWidth(r.width)
	for row := range Rows {
		var b strings.Builder
		for col, left := r.column, r.width; col < r.columns() && left > 0; col, left = col+1, left-width {
			// No ellipsis: the cell reads as cut off by the edge, not shortened.
			b.WriteString(r.Styles.Entry.Render(ansi.Truncate(r.cell(col, row, width), left, "")))
		}
		lines = append(lines, b.String())
	}
	return strings.Join(lines, "\n")
}

// cell is the entry at col and row, width cells wide, with the cursor mark
// when the cursor is on it. Past the last entry it is blank.
func (r Rail[T]) cell(col, row, width int) string {
	n := col*Rows + row
	if n >= len(r.entries) {
		return strings.Repeat(" ", width)
	}
	mark := " "
	if r.focused && col == r.column && row == r.row {
		mark = grid.CursorGlyph
	}
	cell := mark + " " + ansi.Truncate(r.label(r.entries[n]), width-grid.MarkWidth-titleGap, "…")
	return cell + strings.Repeat(" ", max(width-lipgloss.Width(cell), 0))
}

// cutColumnWidth is the width of a column: near columnWidth, and such that
// the last column in view shows about a third of itself, so most titles
// there run off the edge.
func cutColumnWidth(width int) int {
	whole := max(int(float64(width)/columnWidth-shownOfCut), 1)
	return max(int(float64(width)/(float64(whole)+shownOfCut)), grid.MarkWidth+titleGap+1)
}
