package main

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/haasted/sonos-tui/internal/ui/theme"
)

const (
	railPageSize = 4 // the entries a paged rail shows at a time
	teaserSize   = 5 // the entries a teaser shows before its "view all"
	railGap      = 2 // the cells between an entry's title and its subtitle

	// railColumnWidth is about how wide a paged rail's column is. The real
	// width is chosen so the last column in view is cut.
	railColumnWidth = 24
)

// railMode is how the page draws its rails, so the three can be compared.
type railMode int

const (
	railsFolded railMode = iota + 1 // a heading that opens into a list
	railsPaged                      // four entries, paged sideways
	railsTeaser                     // a grid of a few, then "view all"
)

// indicator is how the rail with the cursor says where in it the reader is,
// so the three can be compared.
type indicator int

const (
	indicatorNumbers indicator = iota // ◀ 5–8 of 15 ▶
	indicatorArrows                   // ◀ ▶, each only when a step that way is possible
	indicatorDots                     // ○ ● ○ ○, one per column
	indicators                        // how many there are, to cycle through
)

// entryKind is what an entry does when chosen: open, play, or either.
type entryKind int

const (
	kindOpenOrPlay entryKind = iota // a playlist or an album
	kindOpen                        // a folder, such as a mood or a curator
	kindPlay                        // a station
)

// railEntry is one entry of a rail, with the line under its title.
type railEntry struct {
	title    string
	subtitle string
	kind     entryKind
}

// rail is a section of picks: a title and its entries, as the API sends one.
type rail struct {
	title   string
	entries []railEntry
}

// pageSection is one section of the page, under the cursor or not. A key it
// does not take, such as down from its last line, moves the page's cursor.
type pageSection interface {
	update(key string) (pageSection, bool)
	resized(width int) pageSection
	lines(width int, focused bool) []string
	cursorLine() int                               // the line the cursor is on, of lines
	enter() string                                 // what enter would do in the client
	arrive(fromBelow bool, column int) pageSection // the cursor comes in from above or below
	column() int                                   // the column the cursor is in
}

// gridSection is the library's stack as a page section.
type gridSection struct{ grid stackGrid }

var (
	_ pageSection = gridSection{}
	_ pageSection = foldedRail{}
	_ pageSection = pagedRail{}
	_ pageSection = teaserRail{}
)

func (s gridSection) update(key string) (pageSection, bool) {
	if s.grid.leaves(key) {
		return s, false
	}
	model, _ := s.grid.Update(keyPress(key))
	s.grid = model.(stackGrid)
	return s, true
}

func (s gridSection) resized(width int) pageSection {
	s.grid.width = width
	return s
}

func (s gridSection) lines(width int, focused bool) []string {
	s.grid.width, s.grid.blurred = width, !focused
	return strings.Split(s.grid.render(), "\n")
}

func (s gridSection) cursorLine() int { return s.grid.cursorLine() }

func (s gridSection) enter() string {
	if e, ok := s.grid.selected(); ok {
		return "would open " + e.title
	}
	return ""
}

func (s gridSection) arrive(fromBelow bool, column int) pageSection {
	cols := s.grid.columns()
	row := 0
	if fromBelow {
		row = (len(s.grid.entries) - 1) / cols
	}
	s.grid.cursor = min(row*cols+min(column, cols-1), len(s.grid.entries)-1)
	return s
}

func (s gridSection) column() int { return s.grid.cursor % s.grid.columns() }

// foldedRail is a rail drawn as one heading that opens into a list of all
// its entries. cursor -1 is the heading.
type foldedRail struct {
	rail   rail
	open   bool
	cursor int
}

func (r foldedRail) update(key string) (pageSection, bool) {
	last := len(r.rail.entries) - 1
	switch {
	case r.cursor < 0 && isKey(key, "enter", "right", "l") && !r.open:
		r.open, r.cursor = true, 0
	case r.cursor < 0 && isKey(key, "enter", "left", "h") && r.open:
		r.open = false
	case r.cursor >= 0 && isKey(key, "left", "h"):
		r.open, r.cursor = false, -1
	case isKey(key, "up", "k"):
		if r.cursor < 0 {
			return r, false
		}
		r.cursor--
	case isKey(key, "down", "j"):
		if !r.open || r.cursor == last {
			return r, false
		}
		r.cursor++
	}
	return r, true
}

func (r foldedRail) resized(int) pageSection { return r }

func (r foldedRail) lines(width int, focused bool) []string {
	fold := "▸"
	if r.open {
		fold = "▾"
	}
	head := fmt.Sprintf("%s %s %d", fold, r.rail.title, len(r.rail.entries))
	out := []string{markFor(focused && r.cursor < 0) + " " + ruleHeading(head, width-gridMarkWidth)}
	if r.open {
		for i, e := range r.rail.entries {
			out = append(out, entryRow(e, r.rail.titleWidth(width), width, focused && i == r.cursor, ""))
		}
	}
	return out
}

func (r foldedRail) cursorLine() int { return r.cursor + 1 }

func (r foldedRail) enter() string {
	if r.cursor < 0 {
		return ""
	}
	return action(r.rail.entries[r.cursor])
}

func (r foldedRail) column() int { return 0 }

func (r foldedRail) arrive(fromBelow bool, _ int) pageSection {
	r.cursor = -1
	if fromBelow && r.open {
		r.cursor = len(r.rail.entries) - 1
	}
	return r
}

// pagedRail is a rail drawn as columns of railPageSize entries, side by side
// from the one with the cursor. Its height never changes, so turning a page
// moves nothing above or below it.
type pagedRail struct {
	rail      rail
	page      int
	cursor    int // the row on the page
	indicator indicator
}

func (r pagedRail) pages() int { return (len(r.rail.entries) + railPageSize - 1) / railPageSize }

// onPage is how many entries the current page holds.
func (r pagedRail) onPage() int {
	return min(railPageSize, len(r.rail.entries)-r.page*railPageSize)
}

func (r pagedRail) update(key string) (pageSection, bool) {
	switch {
	case isKey(key, "up", "k"):
		if r.cursor == 0 {
			return r, false
		}
		r.cursor--
	case isKey(key, "down", "j"):
		if r.cursor == r.onPage()-1 {
			return r, false
		}
		r.cursor++
	case isKey(key, "right", "l") && r.page < r.pages()-1:
		r.page++
		r.cursor = min(r.cursor, r.onPage()-1)
	case isKey(key, "left", "h") && r.page > 0:
		r.page--
	}
	return r, true
}

func (r pagedRail) resized(int) pageSection { return r }

func (r pagedRail) lines(width int, focused bool) []string {
	// Only the rail with the cursor says where it is: on the others, the cut
	// column already says there is more.
	where := ""
	if focused {
		where = r.where()
	}
	out := []string{ruleHeadingWith(r.rail.title, where, width)}
	colWidth := cutColumnWidth(width)
	for row := range railPageSize {
		var b strings.Builder
		for col, left := r.page, width; col < r.pages() && left > 0; col, left = col+1, left-colWidth {
			n := col*railPageSize + row
			if n >= len(r.rail.entries) {
				b.WriteString(strings.Repeat(" ", min(colWidth, left)))
				continue
			}
			under := focused && col == r.page && row == r.cursor
			cell := markFor(under) + " " + clip(r.rail.entries[n].title, colWidth-gridMarkWidth-railGap)
			cell += strings.Repeat(" ", max(colWidth-lipgloss.Width(cell), 0))
			b.WriteString(gridCellStyle().Render(cutHard(cell, left)))
		}
		out = append(out, b.String())
	}
	return out
}

// where is the rail's position, drawn as its indicator says.
func (r pagedRail) where() string {
	back, on := arrowFor("◀", r.page > 0, true), arrowFor("▶", r.page < r.pages()-1, true)
	switch r.indicator {
	case indicatorArrows:
		return back + " " + on
	case indicatorDots:
		dots := make([]string, r.pages())
		for i := range dots {
			dots[i] = gridRuleStyle().Render("○")
			if i == r.page {
				dots[i] = gridTitleStyle().Render("●")
			}
		}
		return strings.Join(dots, " ")
	}
	first := r.page*railPageSize + 1
	return fmt.Sprintf("%s %d–%d of %d %s", back, first, first+r.onPage()-1, len(r.rail.entries), on)
}

// cutColumnWidth is the width of a paged rail's column: near railColumnWidth,
// and such that the last column in view shows a third of itself, so most
// titles there run off the edge and the reader sees there is more.
func cutColumnWidth(width int) int {
	const shown = 0.35
	whole := max(int(float64(width)/railColumnWidth-shown), 1)
	return max(int(float64(width)/(float64(whole)+shown)), gridMarkWidth+railGap+1)
}

// cutHard cuts s to width cells with no ellipsis, so it reads as cut off by
// the edge rather than shortened.
func cutHard(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if lipgloss.Width(b.String()+string(r)) > width {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (r pagedRail) cursorLine() int { return r.cursor + 1 }

func (r pagedRail) enter() string {
	return action(r.rail.entries[r.page*railPageSize+r.cursor])
}

func (r pagedRail) column() int { return 0 }

func (r pagedRail) arrive(fromBelow bool, _ int) pageSection {
	r.cursor = 0
	if fromBelow {
		r.cursor = r.onPage() - 1
	}
	return r
}

// teaserRail is a rail drawn as the stack is, with its first few entries and
// "view all" to open the whole rail.
type teaserRail struct {
	rail rail
	grid stackGrid
}

func newTeaser(r rail) teaserRail {
	entries := make([]gridEntry, 0, teaserSize+1)
	for _, e := range r.entries[:min(teaserSize, len(r.entries))] {
		entries = append(entries, gridEntry{title: e.title})
	}
	if len(r.entries) > teaserSize {
		entries = append(entries, gridEntry{title: fmt.Sprintf("View all %d →", len(r.entries))})
	}
	return teaserRail{rail: r, grid: stackGrid{title: r.title, entries: entries}}
}

func (r teaserRail) update(key string) (pageSection, bool) {
	s, ok := gridSection{grid: r.grid}.update(key)
	r.grid = s.(gridSection).grid
	return r, ok
}

func (r teaserRail) resized(width int) pageSection {
	r.grid.width = width
	return r
}

func (r teaserRail) lines(width int, focused bool) []string {
	return gridSection{grid: r.grid}.lines(width, focused)
}

func (r teaserRail) cursorLine() int { return r.grid.cursorLine() }

func (r teaserRail) enter() string {
	if r.grid.cursor >= teaserSize {
		return "would show all of " + r.rail.title
	}
	return action(r.rail.entries[r.grid.cursor])
}

func (r teaserRail) arrive(fromBelow bool, column int) pageSection {
	r.grid = gridSection{grid: r.grid}.arrive(fromBelow, column).(gridSection).grid
	return r
}

func (r teaserRail) column() int { return gridSection{grid: r.grid}.column() }

// railSection draws r the way mode says.
func railSection(r rail, mode railMode) pageSection {
	switch mode {
	case railsPaged:
		return pagedRail{rail: r}
	case railsTeaser:
		return newTeaser(r)
	}
	return foldedRail{rail: r, cursor: -1}
}

// action is what enter on e would do in the client.
func action(e railEntry) string {
	if e.kind == kindPlay {
		return "would play " + e.title
	}
	return "would open " + e.title
}

// titleWidth is the column the rail's titles take: the widest, at most half
// the width, so every subtitle starts in one column.
func (r rail) titleWidth(width int) int {
	widest := 0
	for _, e := range r.entries {
		widest = max(widest, lipgloss.Width(e.title))
	}
	return min(widest, width/2)
}

// entryRow draws an entry as the lists do: the cursor mark, its title in a
// column titleWidth wide, its subtitle faint beside it, and more at the end.
func entryRow(e railEntry, titleWidth, width int, under bool, more string) string {
	title := clip(e.title, titleWidth)
	title += strings.Repeat(" ", titleWidth-lipgloss.Width(title))
	row := markFor(under) + " " + gridCellStyle().Render(title) +
		strings.Repeat(" ", railGap) + subtitleStyle().Render(e.subtitle)
	row = clip(row, width-1)
	if more == "" {
		return row
	}
	pad := max(width-lipgloss.Width(row)-1, 1)
	return row + strings.Repeat(" ", pad) + gridTitleStyle().Render(more)
}

func markFor(under bool) string {
	if under {
		return gridCursorGlyph
	}
	return " "
}

// arrowFor is a paging arrow, lit when a step that way is possible and the
// rail has the cursor.
func arrowFor(glyph string, possible, focused bool) string {
	switch {
	case !possible:
		return " "
	case focused:
		return gridTitleStyle().Render(glyph)
	}
	return gridRuleStyle().Render(glyph)
}

// ruleHeading draws title set into a rule across width, as the search draws
// its group headings.
func ruleHeading(title string, width int) string {
	return ruleHeadingWith(title, "", width)
}

// ruleHeadingWith draws a rule heading with right set into its right end.
func ruleHeadingWith(title, right string, width int) string {
	lead := "── "
	used := lipgloss.Width(lead) + lipgloss.Width(title) + 1
	if right != "" {
		used += lipgloss.Width(right) + 4
	}
	line := gridRuleStyle().Render(lead) + gridTitleStyle().Render(title) +
		gridRuleStyle().Render(" "+strings.Repeat("─", max(width-used, 0)))
	if right != "" {
		line += gridRuleStyle().Render(" ") + right + gridRuleStyle().Render(" ──")
	}
	return line
}

// clip cuts s to width cells, with an ellipsis when it was longer.
func clip(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	return lipgloss.NewStyle().MaxWidth(max(width-1, 0)).Render(s) + "…"
}

func isKey(key string, names ...string) bool { return slices.Contains(names, key) }

func subtitleStyle() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(theme.LightDark(lipgloss.Color("#6B7280"), lipgloss.Color("#9CA3AF")))
}
