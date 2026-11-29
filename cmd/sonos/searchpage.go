// The service's browse page, shown under the search box while there are no
// results: read when the search opens on a service, kept per service while
// the app runs, and entered with ↓ from the box.
package main

import (
	"context"
	"fmt"
	"maps"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/haasted/sonos-tui/internal/browse"
	"github.com/haasted/sonos-tui/internal/sonos"
	"github.com/haasted/sonos-tui/internal/sonoscloud"
	"github.com/haasted/sonos-tui/internal/ui/browsepage"
	"github.com/haasted/sonos-tui/internal/ui/dots"
	"github.com/haasted/sonos-tui/internal/ui/grid"
	"github.com/haasted/sonos-tui/internal/ui/panes"
	"github.com/haasted/sonos-tui/internal/ui/rail"
)

const (
	browseLoadingFmt    = "Loading %s…"
	browseFailedFmt     = "%s could not be loaded: %s"
	browseOpenNotYet    = "opening this is not implemented yet"
	browsePlayNotYet    = "playing this is not implemented yet"
	browseViewAllNotYet = "view all is not implemented yet"
)

// pageState is how far the browse page has come.
type pageState int

const (
	pageNone    pageState = iota // not asked for yet
	pageLoading                  // on its way
	pageReady                    // read, and drawn
	pageFailed                   // could not be read; the next open asks again
)

type (
	// servicePage is one service's browse page, as far as it has come.
	servicePage struct {
		state   pageState
		view    browsepage.Page
		problem string // why the page could not be read
	}

	// browsePageMsg is a service's root page, read for the speaker named.
	browsePageMsg struct {
		speaker string // the speaker's USN, so a page for another one is dropped
		service int
		page    browse.Page
		err     error
	}
)

// showsPage reports that the browse page has the space under the box: no
// level is open, and no search has results, runs or failed.
func (s searchContent) showsPage() bool {
	return len(s.levels) == 0 && !s.running && s.problem == "" && s.byType == nil
}

// cleared empties the box and lets the last results go, so the browse page
// comes back.
func (s searchContent) cleared() searchContent {
	s = s.leaveAll()
	s.query, s.asked, s.running, s.problem = "", "", false, ""
	s.byType, s.kind = nil, ""
	return s.show()
}

// page is the browse page of the service in use.
func (s searchContent) page() servicePage { return s.pages[s.service] }

// withServicePage is the search with service's page set to p. The map is
// copied, so an earlier copy of the search keeps its own.
func (s searchContent) withServicePage(service int, p servicePage) searchContent {
	pages := maps.Clone(s.pages)
	if pages == nil {
		pages = map[int]servicePage{}
	}
	pages[service] = p
	s.pages = pages
	return s
}

// pagesResized is the search with every page sized to the space under the box.
func (s searchContent) pagesResized() searchContent {
	pages := maps.Clone(s.pages)
	for service, p := range pages {
		p.view = p.view.SetSize(s.width, s.rows)
		pages[service] = p
	}
	s.pages = pages
	return s
}

// pageKey is one key while the browse page has the keys. Up from its top
// gives them back to the box; shift+enter plays the entry under the cursor.
func (s searchContent) pageKey(msg tea.KeyMsg) (searchContent, tea.Cmd) {
	p := s.page()
	switch {
	case p.view.Leaves(msg):
		s.inPage, s.filtering = false, true
		return s, nil
	case msg.String() == "shift+enter":
		e, ok := p.view.Selected()
		if !ok {
			return s, nil
		}
		return s, func() tea.Msg { return browsepage.PlayMsg{Entry: e} }
	}
	var cmd tea.Cmd
	p.view, cmd = p.view.Update(msg)
	return s.withServicePage(s.service, p), cmd
}

// pageView is what the space under the box shows while the browse page has
// it: the page, or why it is not there yet.
func (s searchContent) pageView() string {
	if s.service == 0 {
		return listNoteStyle().Render(servicesLoading)
	}
	switch p := s.page(); {
	case p.state == pageLoading, p.state == pageNone && s.pageFor != "":
		// A page not asked for yet, for a known speaker, is asked for next.
		return listNoteStyle().Render(fmt.Sprintf(browseLoadingFmt, s.serviceName()))
	case p.state == pageFailed:
		return listNoteStyle().Render(fmt.Sprintf(browseFailedFmt, s.serviceName(), p.problem))
	case p.state == pageReady:
		return p.view.Focus(s.inPage).View()
	}
	return listNoteStyle().Render(searchAskText)
}

// withPage is the search with the service's browse page asked for, when the
// speaker in view has none read for it and none on its way. A failed read is
// asked again. Another speaker's pages go.
func (m appModel) withPage(content searchContent) (searchContent, tea.Cmd) {
	speaker, ok := m.activeSpeaker()
	if m.cloud == nil || !ok || content.service == 0 {
		return content, nil
	}
	usn := speaker.device.USN
	if content.pageFor != usn {
		content.pages, content.pageFor = nil, usn
	}
	if state := content.page().state; state == pageReady || state == pageLoading {
		return content, nil
	}
	content.inPage = false
	content = content.withServicePage(content.service, servicePage{state: pageLoading})
	return content, fetchBrowsePage(m.ctx, m.cloud, speaker.device, content.service)
}

// withOpenPage is withPage for the open search; a closed one asks when it opens.
func (m appModel) withOpenPage() (appModel, tea.Cmd) {
	content, ok := m.search.Content.(searchContent)
	if !ok || !m.search.IsOpen() {
		return m, nil
	}
	content, cmd := m.withPage(content)
	m.search.Content = content
	return m, cmd
}

// fetchBrowsePage reads service's root page for device's household.
func fetchBrowsePage(ctx context.Context, cloud musicCloud, device *sonos.Device, service int) tea.Cmd {
	usn := device.USN
	return func() tea.Msg {
		household, err := findHousehold(ctx, cloud, device)
		if err != nil {
			return browsePageMsg{speaker: usn, service: service, err: err}
		}
		page, err := cloud.BrowseRoot(ctx, household.ID, service)
		return browsePageMsg{speaker: usn, service: service, page: page, err: err}
	}
}

// applyBrowsePage draws the page that was read, or says why there is none.
func (m appModel) applyBrowsePage(msg browsePageMsg) (tea.Model, tea.Cmd) {
	content, ok := m.search.Content.(searchContent)
	if !ok || msg.speaker != content.pageFor {
		return m, nil
	}
	if msg.err != nil {
		m.search.Content = content.withServicePage(msg.service, servicePage{state: pageFailed, problem: searchProblem(msg.err)})
		return m, nil
	}
	view := browsepage.New(msg.page, browsePageStyles()).SetSize(content.width, content.rows)
	m.search.Content = content.withServicePage(msg.service, servicePage{state: pageReady, view: view})
	return m, nil
}

// applyBrowseOpen opens an entry of the browse page. Only Apple Music's
// albums open yet, as the search opens them.
func (m appModel) applyBrowseOpen(msg browsepage.OpenMsg) (tea.Model, tea.Cmd) {
	content, ok := m.search.Content.(searchContent)
	if !ok || !content.supported() || msg.Entry.Kind != browse.EntryAlbum {
		return m, notify(panes.NoticeInfo, browseOpenNotYet)
	}
	content, cmd := content.openRow(entryResult(msg.Entry))
	m.search.Content = content
	return m, cmd
}

// applyBrowsePlay plays an entry of the browse page as the search plays a
// result. Only Apple Music's albums play yet.
func (m appModel) applyBrowsePlay(msg browsepage.PlayMsg) (tea.Model, tea.Cmd) {
	content, ok := m.search.Content.(searchContent)
	if !ok || !content.supported() || msg.Entry.Kind != browse.EntryAlbum {
		return m, notify(panes.NoticeInfo, browsePlayNotYet)
	}
	return m.applySearchAction(searchActionMsg{result: entryResult(msg.Entry), action: startPlay})
}

// entryResult is a browse page's album as the search's result, for the
// search's own open and play.
func entryResult(e browse.Entry) sonoscloud.Result {
	r := sonoscloud.Result{
		Type: sonoscloud.TypeAlbum, Name: e.Title, Playable: e.Playable,
		ID: sonoscloud.ResultID{ObjectID: e.Ref.Object, ServiceID: e.Ref.Service, AccountID: e.Ref.Account},
	}
	if e.Subtitle != "" {
		r.Artists = []sonoscloud.Ref{{Name: e.Subtitle}}
	}
	return r
}

// browsePageStyles are the search's own: its group headings and its rows.
func browsePageStyles() browsepage.Styles {
	g := grid.Styles{Title: searchKindStyle().UnsetUnderline(), Rule: groupRuleStyle(), Entry: queueRowStyle()}
	return browsepage.Styles{
		Grid:  g,
		Rail:  rail.Styles{Heading: g, Entry: g.Entry, Dots: dots.Styles{Current: g.Title, Other: groupRuleStyle()}},
		Arrow: lipgloss.NewStyle().Foreground(themedArrowLit()),
	}
}
