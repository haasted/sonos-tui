// Command browsepage tries out how a service's browse page is drawn, with
// made-up entries only: the library as a grid, then the rails of picks,
// which 2 and 3 draw as rails or as teaser grids.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/haasted/sonos-tui/internal/browse"
	"github.com/haasted/sonos-tui/internal/ui/panes"
)

// sectionGap is the blank lines between two sections of the page.
const sectionGap = 1

// pageContent is the page of sections in the modal: one has the cursor, and
// the page scrolls to keep it in view.
type pageContent struct {
	sections []pageSection
	focus    int      // the section with the cursor
	mode     railMode // how the rails are drawn
	top      int      // the first line in view
	width    int
	rows     int
}

// pageModel holds the page in a fixed modal, as the search draws one, and
// says on the last line what a key would have done in the client.
type pageModel struct {
	modal         panes.Modal
	said          string // what the last action would have done
	width, height int
}

var (
	_ tea.Model = pageModel{}
	_ tea.Model = pageContent{}
)

func main() {
	if _, err := tea.NewProgram(newPage()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func newPage() pageModel {
	modal := panes.NewModal(newContent(railsRail))
	modal.Mode = panes.ModalFixed
	modal, _ = modal.Open()
	return pageModel{modal: modal}
}

// newContent is the page with the library first and the rails drawn in mode.
func newContent(mode railMode) pageContent {
	var sections []pageSection
	for _, s := range madeUpPage.Sections {
		if s.Kind == browse.SectionStack {
			sections = append(sections, stackSection(s))
		} else {
			sections = append(sections, pickSection(s, mode))
		}
	}
	return pageContent{sections: sections, mode: mode}
}

func (m pageModel) Init() tea.Cmd { return nil }

func (m pageModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	content, _ := m.modal.Content.(pageContent)
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.modal = m.modal.SetSize(msg.Width, msg.Height-1)
		m.modal.Content = content.sized(m.modal.ContentColumns(), m.modal.ContentRows()).scrolled()
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "2", "3":
			mode := railMode(msg.String()[0] - '0')
			m.modal.Content, m.said = newContent(mode).sized(content.width, content.rows), ""
		case "enter":
			m.said = content.sections[content.focus].enter()
		default:
			m.modal.Content = content.move(msg).scrolled()
		}
	}
	return m, nil
}

// sized gives the page and each of its sections the room they have.
func (c pageContent) sized(width, rows int) pageContent {
	c.width, c.rows = width, rows
	c.sections = slices.Clone(c.sections)
	for i, s := range c.sections {
		c.sections[i] = s.resized(width)
	}
	return c
}

// move hands msg to the section with the cursor, or, when it would leave
// that section, moves the cursor into the one above or below.
func (c pageContent) move(msg tea.KeyMsg) pageContent {
	c.sections = slices.Clone(c.sections)
	s := c.sections[c.focus]
	if !s.leaves(msg) {
		c.sections[c.focus] = s.update(msg)
		return c
	}
	switch msg.String() {
	case "down", "j":
		if c.focus < len(c.sections)-1 {
			c.focus++
			c.sections[c.focus] = c.sections[c.focus].arrive(false, s.column())
		}
	case "up", "k":
		if c.focus > 0 {
			c.focus--
			c.sections[c.focus] = c.sections[c.focus].arrive(true, s.column())
		}
	}
	return c
}

// layout draws every section and says on which line the cursor is.
func (c pageContent) layout() (lines []string, cursor int) {
	for i, s := range c.sections {
		if i > 0 {
			lines = append(lines, make([]string, sectionGap)...)
		}
		if i == c.focus {
			cursor = len(lines) + s.cursorLine()
		}
		lines = append(lines, strings.Split(s.view(i == c.focus), "\n")...)
	}
	return lines, cursor
}

// scrolled moves the view only as far as needed to keep the cursor in it,
// with the line above the cursor shown too where it can be.
func (c pageContent) scrolled() pageContent {
	if c.rows <= 0 {
		return c
	}
	_, cursor := c.layout()
	switch {
	case cursor < c.top+1:
		c.top = max(cursor-1, 0)
	case cursor >= c.top+c.rows:
		c.top = cursor - c.rows + 1
	}
	return c
}

func (c pageContent) Init() tea.Cmd { return nil }

func (c pageContent) Update(tea.Msg) (tea.Model, tea.Cmd) { return c, nil }

func (c pageContent) View() tea.View {
	lines, _ := c.layout()
	end := min(c.top+c.rows, len(lines))
	return tea.NewView(strings.Join(lines[min(c.top, end):end], "\n"))
}

func (m pageModel) View() tea.View {
	content, _ := m.modal.Content.(pageContent)
	modes := map[railMode]string{railsRail: "2 rails", railsTeaser: "3 teasers"}
	status := lipgloss.NewStyle().Faint(true).Render(fmt.Sprintf(
		"picks: %s (2 3) · arrows/hjkl move · enter acts · q quits   %s", modes[content.mode], m.said))
	backdrop := strings.Repeat("\n", max(m.height-2, 0))
	v := tea.NewView(m.modal.ViewOver(lipgloss.NewStyle().Width(m.width).Render(backdrop)) + "\n" + status)
	v.AltScreen = true
	return v
}
