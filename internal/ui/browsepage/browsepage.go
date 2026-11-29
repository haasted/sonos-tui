// Package browsepage draws a music service's browse page (browse.Page) as a
// column of sections, each a grid or a rail, with one cursor that moves
// through them. The page scrolls only as far as the cursor needs.
package browsepage

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/haasted/sonos-tui/internal/browse"
	"github.com/haasted/sonos-tui/internal/ui/grid"
	"github.com/haasted/sonos-tui/internal/ui/rail"
)

// sectionGap is the blank lines between two sections.
const sectionGap = 1

// viewAllTitle is the entry at a section's end that opens all its entries.
const viewAllTitle = "View all →"

// Layout is how a section is drawn.
type Layout int

const (
	LayoutGrid Layout = iota // up to three columns, read row by row
	LayoutRail               // columns of four, paged sideways
)

type (
	// OpenMsg asks the caller to open an entry's own page.
	OpenMsg struct{ Entry browse.Entry }

	// PlayMsg asks the caller to play an entry as it is.
	PlayMsg struct{ Entry browse.Entry }

	// ViewAllMsg asks the caller to show all of a section's entries.
	ViewAllMsg struct{ Section browse.Section }
)

// Styles colour the page's grids and rails, and the ↑ and ↓ that say there
// is more above or below the box.
type Styles struct {
	Grid  grid.Styles
	Rail  rail.Styles
	Arrow lipgloss.Style
}

// Page is a browse page drawn in a box of a given size. Sections with no
// entries are left out.
type Page struct {
	sections []section
	arrow    lipgloss.Style
	focus    int  // the section with the cursor
	blurred  bool // something else has the keys, so no cursor is drawn
	top      int  // the first line in view
	width    int
	rows     int
}

// section is one drawn section: its source, and the grid or rail it is
// drawn with. Entry viewAt of the drawn entries is "view all"; -1 when none.
type section struct {
	source browse.Section
	layout Layout
	viewAt int
	grid   grid.Grid[browse.Entry]
	rail   rail.Rail[browse.Entry]
}

// Generic is the layout a section gets from what the API says it is: a rail
// is a rail, and anything else, a stack or a kind not known, is a grid.
func Generic(s browse.Section) Layout {
	if s.Kind == browse.SectionRail {
		return LayoutRail
	}
	return LayoutGrid
}

// New is page p, each section drawn as Generic says.
func New(p browse.Page, s Styles) Page {
	out := Page{arrow: s.Arrow}
	for _, src := range p.Sections {
		if len(src.Entries) == 0 {
			continue
		}
		out.sections = append(out.sections, newSection(src, Generic(src), s))
	}
	return out
}

// newSection draws src with layout. A section with a link to all its
// entries ends with "view all".
func newSection(src browse.Section, layout Layout, s Styles) section {
	entries, viewAt := src.Entries, -1
	if src.HasMore() {
		viewAt = len(entries)
		entries = append(slices.Clip(entries), browse.Entry{Title: viewAllTitle})
	}
	title := func(e browse.Entry) string { return e.Title }
	sec := section{source: src, layout: layout, viewAt: viewAt}
	if layout == LayoutRail {
		sec.rail = rail.New(src.Title, entries, title)
		sec.rail.Styles = s.Rail
	} else {
		sec.grid = grid.New(src.Title, entries, title)
		sec.grid.Styles = s.Grid
	}
	return sec
}

// Focus says whether the page has the keys. Without them, no cursor shows.
func (p Page) Focus(focused bool) Page {
	p.blurred = !focused
	return p
}

// SetSize gives the page the box it is drawn in.
func (p Page) SetSize(width, rows int) Page {
	p.width, p.rows = width, rows
	p.sections = slices.Clone(p.sections)
	for i, s := range p.sections {
		s.grid, s.rail = s.grid.SetWidth(width), s.rail.SetWidth(width)
		p.sections[i] = s
	}
	return p.scrolled()
}

// Update moves the cursor, or asks the caller to act on the entry under it.
// A key that would leave a section moves the cursor into the next one.
func (p Page) Update(msg tea.KeyMsg) (Page, tea.Cmd) {
	if len(p.sections) == 0 {
		return p, nil
	}
	if msg.String() == "enter" {
		return p, p.act()
	}
	p.sections = slices.Clone(p.sections)
	s := p.sections[p.focus]
	if !s.leaves(msg) {
		p.sections[p.focus] = s.update(msg)
		return p.scrolled(), nil
	}
	switch msg.String() {
	case "down", "j":
		if p.focus < len(p.sections)-1 {
			p.focus++
			p.sections[p.focus] = p.sections[p.focus].arrive(false, s.column())
		}
	case "up", "k":
		if p.focus > 0 {
			p.focus--
			p.sections[p.focus] = p.sections[p.focus].arrive(true, s.column())
		}
	}
	return p.scrolled(), nil
}

// Leaves reports whether msg would take the cursor out of the page: up from
// the top of its first section. An empty page leaves on up too.
func (p Page) Leaves(msg tea.KeyMsg) bool {
	if s := msg.String(); s != "up" && s != "k" {
		return false
	}
	return len(p.sections) == 0 || (p.focus == 0 && p.sections[0].leaves(msg))
}

// Selected is the entry under the cursor. "View all" is not an entry.
func (p Page) Selected() (browse.Entry, bool) {
	if len(p.sections) == 0 {
		return browse.Entry{}, false
	}
	s := p.sections[p.focus]
	e, at, ok := s.selected()
	if !ok || at == s.viewAt {
		return browse.Entry{}, false
	}
	return e, true
}

// act is the request for the entry under the cursor: all of the section
// for "view all", its page when it has one, else to play it.
func (p Page) act() tea.Cmd {
	s := p.sections[p.focus]
	e, at, ok := s.selected()
	var msg tea.Msg
	switch {
	case !ok:
		return nil
	case at == s.viewAt:
		msg = ViewAllMsg{Section: s.source}
	case e.CanOpen():
		msg = OpenMsg{Entry: e}
	case e.Playable:
		msg = PlayMsg{Entry: e}
	default:
		return nil
	}
	return func() tea.Msg { return msg }
}

// View draws the lines of the page that are in view. ↑ takes the last cell
// of the first line when there is more above, and ↓ that of the last line
// when there is more below: padding, a rule's end or a cut column, mostly.
func (p Page) View() string {
	lines, _ := p.layout()
	end := min(p.top+p.rows, len(lines))
	shown := slices.Clone(lines[min(p.top, end):end])
	if len(shown) == 0 {
		return ""
	}
	if p.top > 0 {
		shown[0] = p.withArrow(shown[0], "↑")
	}
	if end < len(lines) {
		shown[len(shown)-1] = p.withArrow(shown[len(shown)-1], "↓")
	}
	return strings.Join(shown, "\n")
}

// withArrow puts arrow in the last cell of line, at the page's right edge.
func (p Page) withArrow(line, arrow string) string {
	edge := max(p.width-1, 0)
	line = ansi.Truncate(line, edge, "")
	return line + strings.Repeat(" ", max(edge-lipgloss.Width(line), 0)) + p.arrow.Render(arrow)
}

// layout draws every section and says which line the cursor is on.
func (p Page) layout() (lines []string, cursor int) {
	for i, s := range p.sections {
		if i > 0 {
			lines = append(lines, make([]string, sectionGap)...)
		}
		if i == p.focus {
			cursor = len(lines) + s.cursorLine()
		}
		lines = append(lines, strings.Split(s.view(i == p.focus && !p.blurred), "\n")...)
	}
	return lines, cursor
}

// scrolled moves the view only as far as needed to keep the cursor in it,
// with the line above the cursor shown too where it can be.
func (p Page) scrolled() Page {
	if p.rows <= 0 {
		return p
	}
	_, cursor := p.layout()
	switch {
	case cursor < p.top+1:
		p.top = max(cursor-1, 0)
	case cursor >= p.top+p.rows:
		p.top = cursor - p.rows + 1
	}
	return p
}

func (s section) leaves(msg tea.KeyMsg) bool {
	if s.layout == LayoutRail {
		return s.rail.Leaves(msg)
	}
	return s.grid.Leaves(msg)
}

func (s section) update(msg tea.KeyMsg) section {
	if s.layout == LayoutRail {
		s.rail = s.rail.Update(msg)
	} else {
		s.grid = s.grid.Update(msg)
	}
	return s
}

func (s section) arrive(fromBelow bool, column int) section {
	if s.layout == LayoutRail {
		s.rail = s.rail.Arrive(fromBelow, column)
	} else {
		s.grid = s.grid.Arrive(fromBelow, column)
	}
	return s
}

func (s section) column() int {
	if s.layout == LayoutRail {
		return s.rail.Column()
	}
	return s.grid.Column()
}

func (s section) cursorLine() int {
	if s.layout == LayoutRail {
		return s.rail.CursorLine()
	}
	return s.grid.CursorLine()
}

func (s section) view(focused bool) string {
	if s.layout == LayoutRail {
		return s.rail.Focus(focused).View()
	}
	return s.grid.Focus(focused).View()
}

// selected is the drawn entry under the cursor and its index.
func (s section) selected() (browse.Entry, int, bool) {
	if s.layout == LayoutRail {
		e, ok := s.rail.Selected()
		return e, s.rail.Index(), ok
	}
	e, ok := s.grid.Selected()
	return e, s.grid.Cursor(), ok
}
