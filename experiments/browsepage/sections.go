package main

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/haasted/sonos-tui/internal/browse"
	"github.com/haasted/sonos-tui/internal/ui/dots"
	"github.com/haasted/sonos-tui/internal/ui/grid"
	"github.com/haasted/sonos-tui/internal/ui/rail"
	"github.com/haasted/sonos-tui/internal/ui/theme"
)

// teaserSize is the entries a teaser shows before its "view all".
const teaserSize = 5

// railMode is how the page draws its rails, so the two can be compared.
type railMode int

const (
	railsRail   railMode = iota + 2 // columns of four, paged sideways
	railsTeaser                     // a grid of a few, then "view all"
)

// pageSection is one section of the page. A key that would leave it, such
// as down from its last line, moves the page's cursor instead.
type pageSection interface {
	leaves(msg tea.KeyMsg) bool
	update(msg tea.KeyMsg) pageSection
	resized(width int) pageSection
	view(focused bool) string
	cursorLine() int
	column() int
	arrive(fromBelow bool, column int) pageSection
	enter() string // what enter would do in the client
}

// gridSection is a grid of entries as a page section: the library, or a
// rail's teaser.
type gridSection struct {
	grid  grid.Grid[browse.Entry]
	rail  string // the rail a teaser stands for; empty for the library
	allAt int    // the index of the teaser's "view all"; -1 when none
}

// railSection is a rail of picks as a page section.
type railSection struct{ rail rail.Rail[browse.Entry] }

var (
	_ pageSection = gridSection{}
	_ pageSection = railSection{}
)

func (s gridSection) leaves(msg tea.KeyMsg) bool { return s.grid.Leaves(msg) }

func (s gridSection) update(msg tea.KeyMsg) pageSection {
	s.grid = s.grid.Update(msg)
	return s
}

func (s gridSection) resized(width int) pageSection {
	s.grid = s.grid.SetWidth(width)
	return s
}

func (s gridSection) view(focused bool) string { return s.grid.Focus(focused).View() }

func (s gridSection) cursorLine() int { return s.grid.CursorLine() }

func (s gridSection) column() int { return s.grid.Column() }

func (s gridSection) arrive(fromBelow bool, column int) pageSection {
	s.grid = s.grid.Arrive(fromBelow, column)
	return s
}

func (s gridSection) enter() string {
	e, ok := s.grid.Selected()
	switch {
	case !ok:
		return ""
	case s.grid.Cursor() == s.allAt:
		return "would show all of " + s.rail + " (" + e.Title + ")"
	}
	return action(e)
}

func (s railSection) leaves(msg tea.KeyMsg) bool { return s.rail.Leaves(msg) }

func (s railSection) update(msg tea.KeyMsg) pageSection {
	s.rail = s.rail.Update(msg)
	return s
}

func (s railSection) resized(width int) pageSection {
	s.rail = s.rail.SetWidth(width)
	return s
}

func (s railSection) view(focused bool) string { return s.rail.Focus(focused).View() }

func (s railSection) cursorLine() int { return s.rail.CursorLine() }

func (s railSection) column() int { return s.rail.Column() }

func (s railSection) arrive(fromBelow bool, column int) pageSection {
	s.rail = s.rail.Arrive(fromBelow, column)
	return s
}

func (s railSection) enter() string {
	if e, ok := s.rail.Selected(); ok {
		return action(e)
	}
	return ""
}

// stackSection draws a stack as a grid.
func stackSection(s browse.Section) pageSection {
	g := grid.New(s.Title, s.Entries, entryTitle)
	g.Styles = gridStyles()
	return gridSection{grid: g, allAt: -1}
}

// pickSection draws a rail the way mode says: as a rail, or as a teaser grid
// of its first entries and "view all".
func pickSection(s browse.Section, mode railMode) pageSection {
	if mode == railsTeaser {
		entries := s.Entries[:min(teaserSize, len(s.Entries))]
		allAt := -1
		if len(s.Entries) > teaserSize {
			allAt = len(entries)
			entries = append(entries[:len(entries):len(entries)],
				browse.Entry{Title: fmt.Sprintf("View all %d →", len(s.Entries))})
		}
		g := grid.New(s.Title, entries, entryTitle)
		g.Styles = gridStyles()
		return gridSection{grid: g, rail: s.Title, allAt: allAt}
	}
	rl := rail.New(s.Title, s.Entries, entryTitle)
	rl.Styles = rail.Styles{Heading: gridStyles(), Entry: gridStyles().Entry, Dots: dots.Styles{
		Current: gridStyles().Title, Other: gridStyles().Rule,
	}}
	return railSection{rail: rl}
}

func entryTitle(e browse.Entry) string { return e.Title }

// action is what enter on e would do in the client: open it when it has a
// page, else play it.
func action(e browse.Entry) string {
	if e.CanOpen() {
		return "would open " + e.Title
	}
	return "would play " + e.Title
}

// gridStyles are copies of the search's colours: its group heading's title
// (without the underline), its rule, and its rows.
func gridStyles() grid.Styles {
	return grid.Styles{
		Title: lipgloss.NewStyle().Bold(true).
			Foreground(theme.LightDark(lipgloss.Color("#134E4A"), lipgloss.Color("#CCFBF1"))),
		Rule: lipgloss.NewStyle().
			Foreground(theme.LightDark(lipgloss.Color("#A3A3A3"), lipgloss.Color("#7A7A7A"))),
		Entry: lipgloss.NewStyle().
			Foreground(theme.LightDark(lipgloss.Color("#1F2937"), lipgloss.Color("#E5E7EB"))),
	}
}
