// Command browsepage shows a service's browse page drawn by the browsepage
// component, from a made-up page shaped as Apple Music's. Nothing plays:
// the last line says what a key would have done in the client.
package main

import (
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/haasted/sonos-tui/internal/ui/browsepage"
	"github.com/haasted/sonos-tui/internal/ui/dots"
	"github.com/haasted/sonos-tui/internal/ui/grid"
	"github.com/haasted/sonos-tui/internal/ui/panes"
	"github.com/haasted/sonos-tui/internal/ui/rail"
	"github.com/haasted/sonos-tui/internal/ui/theme"
)

// pageContent is the browse page as a modal's content.
type pageContent struct{ page browsepage.Page }

// pageModel holds the page in a fixed modal, as the search draws one.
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
	modal := panes.NewModal(pageContent{page: browsepage.New(madeUpPage, styles())})
	modal.Mode = panes.ModalFixed
	modal, _ = modal.Open()
	return pageModel{modal: modal}
}

func (m pageModel) Init() tea.Cmd { return nil }

func (m pageModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	content, _ := m.modal.Content.(pageContent)
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.modal = m.modal.SetSize(msg.Width, msg.Height-1)
		content.page = content.page.SetSize(m.modal.ContentColumns(), m.modal.ContentRows())
	case tea.KeyMsg:
		if s := msg.String(); s == "q" || s == "ctrl+c" || s == "esc" {
			return m, tea.Quit
		}
		var cmd tea.Cmd
		content.page, cmd = content.page.Update(msg)
		m.modal.Content = content
		return m, cmd
	case browsepage.OpenMsg:
		m.said = "would open " + msg.Entry.Title
	case browsepage.PlayMsg:
		m.said = "would play " + msg.Entry.Title
	case browsepage.ViewAllMsg:
		m.said = "view all of " + msg.Section.Title + ": not implemented yet"
	}
	m.modal.Content = content
	return m, nil
}

func (m pageModel) View() tea.View {
	status := lipgloss.NewStyle().Faint(true).Render(
		"arrows/hjkl move · enter acts · q quits   " + m.said)
	backdrop := strings.Repeat("\n", max(m.height-2, 0))
	v := tea.NewView(m.modal.ViewOver(lipgloss.NewStyle().Width(m.width).Render(backdrop)) + "\n" + status)
	v.AltScreen = true
	return v
}

func (c pageContent) Init() tea.Cmd { return nil }

func (c pageContent) Update(tea.Msg) (tea.Model, tea.Cmd) { return c, nil }

func (c pageContent) View() tea.View { return tea.NewView(c.page.View()) }

// styles are copies of the search's colours: its group heading's title
// (without the underline), its rule, and its rows.
func styles() browsepage.Styles {
	g := grid.Styles{
		Title: lipgloss.NewStyle().Bold(true).
			Foreground(theme.LightDark(lipgloss.Color("#134E4A"), lipgloss.Color("#CCFBF1"))),
		Rule: lipgloss.NewStyle().
			Foreground(theme.LightDark(lipgloss.Color("#A3A3A3"), lipgloss.Color("#7A7A7A"))),
		Entry: lipgloss.NewStyle().
			Foreground(theme.LightDark(lipgloss.Color("#1F2937"), lipgloss.Color("#E5E7EB"))),
	}
	return browsepage.Styles{
		Grid: g,
		Rail: rail.Styles{Heading: g, Entry: g.Entry, Dots: dots.Styles{Current: g.Title, Other: g.Rule}},
	}
}
