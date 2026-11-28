// Command browsepage tries out how a service's browse page is drawn, with
// made-up entries only: the library's stack, then the rails of picks, which
// 1, 2 and 3 draw in three ways to compare.
package main

import (
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/haasted/sonos-tui/internal/ui/panes"
)

// sectionGap is the blank lines between two sections of the page.
const sectionGap = 1

// pageContent is the page of sections in the modal: one has the cursor, and
// the page scrolls to keep it in view.
type pageContent struct {
	sections []pageSection
	focus    int       // the section with the cursor
	mode     railMode  // how the rails are drawn
	shows    indicator // how the paged rail with the cursor says where it is
	top      int       // the first line in view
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
	modal := panes.NewModal(newContent(railsFolded))
	modal.Mode = panes.ModalFixed
	modal, _ = modal.Open()
	return pageModel{modal: modal}
}

// newContent is the page with the library first and the rails drawn in mode.
func newContent(mode railMode) pageContent {
	library := gridSection{grid: stackGrid{title: "Your Apple Music Library", entries: libraryEntries}}
	sections := []pageSection{library}
	for _, r := range madeUpRails {
		sections = append(sections, railSection(r, mode))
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
		switch key := msg.String(); key {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "1", "2", "3":
			next := newContent(railMode(key[0]-'0')).sized(content.width, content.rows)
			m.modal.Content, m.said = next.showing(content.shows), ""
		case "i":
			m.modal.Content = content.showing((content.shows + 1) % indicators)
		case "enter":
			m.said = content.sections[content.focus].enter() // empty on a heading, which opens
			m.modal.Content = content.move(key).scrolled()
		default:
			m.modal.Content = content.move(key).scrolled()
		}
	}
	return m, nil
}

// showing sets how the paged rails say where they are.
func (c pageContent) showing(shows indicator) pageContent {
	c.shows = shows
	c.sections = append([]pageSection(nil), c.sections...)
	for i, s := range c.sections {
		if r, ok := s.(pagedRail); ok {
			r.indicator = shows
			c.sections[i] = r
		}
	}
	return c
}

// sized gives the page and each of its sections the room they have.
func (c pageContent) sized(width, rows int) pageContent {
	c.width, c.rows = width, rows
	c.sections = append([]pageSection(nil), c.sections...)
	for i, s := range c.sections {
		c.sections[i] = s.resized(width)
	}
	return c
}

// move hands key to the section with the cursor. A key it does not take,
// up or down, moves the cursor into the section above or below.
func (c pageContent) move(key string) pageContent {
	c.sections = append([]pageSection(nil), c.sections...)
	s, handled := c.sections[c.focus].update(key)
	c.sections[c.focus] = s
	if handled {
		return c
	}
	column := s.column()
	switch {
	case isKey(key, "down", "j") && c.focus < len(c.sections)-1:
		c.focus++
		c.sections[c.focus] = c.sections[c.focus].arrive(false, column)
	case isKey(key, "up", "k") && c.focus > 0:
		c.focus--
		c.sections[c.focus] = c.sections[c.focus].arrive(true, column)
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
		lines = append(lines, s.lines(c.width, i == c.focus)...)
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
	modes := map[railMode]string{railsFolded: "1 folded", railsPaged: "2 paged", railsTeaser: "3 teaser"}
	shows := map[indicator]string{indicatorNumbers: "numbers", indicatorArrows: "arrows", indicatorDots: "dots"}
	status := lipgloss.NewStyle().Faint(true).Render(fmt.Sprintf(
		"rails: %s (1 2 3) · position: %s (i) · arrows/hjkl move · enter acts · q quits   %s",
		modes[content.mode], shows[content.shows], m.said))
	backdrop := strings.Repeat("\n", max(m.height-2, 0))
	v := tea.NewView(m.modal.ViewOver(lipgloss.NewStyle().Width(m.width).Render(backdrop)) + "\n" + status)
	v.AltScreen = true
	return v
}

// keyPress is the key message for a key's name, for handing a key on to a
// component that reads messages.
func keyPress(name string) tea.KeyMsg {
	codes := map[string]rune{
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"home": tea.KeyHome, "end": tea.KeyEnd, "enter": tea.KeyEnter,
	}
	if code, ok := codes[name]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	r := []rune(name)[0]
	return tea.KeyPressMsg{Code: r, Text: name}
}
