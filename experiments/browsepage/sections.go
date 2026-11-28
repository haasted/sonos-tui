package main

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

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

// entryKind is what an entry does when chosen: open, play, or either.
type entryKind int

const (
	kindOpenOrPlay entryKind = iota // a playlist or an album
	kindOpen                        // a folder, such as a mood or a curator
	kindPlay                        // a station
)

// railEntry is one entry of a rail of picks.
type railEntry struct {
	title string
	kind  entryKind
	all   bool // the teaser's "view all", not an entry of the rail
}

// pickRail is a section of picks: a title and its entries, as the API sends one.
type pickRail struct {
	title   string
	entries []railEntry
}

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
	grid grid.Grid[railEntry]
	rail string // the rail a teaser stands for; empty for the library
}

// railSection is a rail of picks as a page section.
type railSection struct{ rail rail.Rail[railEntry] }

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
	case e.all:
		return "would show all of " + s.rail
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

// librarySection is the library's stack as a grid.
func librarySection() pageSection {
	g := grid.New("Your Apple Music Library", libraryEntries, entryTitle)
	g.Styles = gridStyles()
	return gridSection{grid: g}
}

// pickSection draws r the way mode says.
func pickSection(r pickRail, mode railMode) pageSection {
	if mode == railsTeaser {
		entries := r.entries[:min(teaserSize, len(r.entries))]
		if len(r.entries) > teaserSize {
			entries = append(entries[:len(entries):len(entries)],
				railEntry{title: fmt.Sprintf("View all %d →", len(r.entries)), all: true})
		}
		g := grid.New(r.title, entries, entryTitle)
		g.Styles = gridStyles()
		return gridSection{grid: g, rail: r.title}
	}
	rl := rail.New(r.title, r.entries, entryTitle)
	rl.Styles = rail.Styles{Heading: gridStyles(), Entry: gridStyles().Entry, Dots: dots.Styles{
		Current: gridStyles().Title, Other: gridStyles().Rule,
	}}
	return railSection{rail: rl}
}

func entryTitle(e railEntry) string { return e.title }

// action is what enter on e would do in the client.
func action(e railEntry) string {
	if e.kind == kindPlay {
		return "would play " + e.title
	}
	return "would open " + e.title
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
