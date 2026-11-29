// The service's browse page, shown under the search box while there are no
// results: read when the search opens, kept while the app runs, and entered
// with ↓ from the box.
package main

import (
	"context"
	"fmt"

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

// browsePageMsg is a service's root page, read for the speaker named.
type browsePageMsg struct {
	speaker string // the speaker's USN, so a page for another one is dropped
	page    browse.Page
	err     error
}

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

// pageKey is one key while the browse page has the keys. Up from its top
// gives them back to the box; shift+enter plays the entry under the cursor.
func (s searchContent) pageKey(msg tea.KeyMsg) (searchContent, tea.Cmd) {
	switch {
	case s.browser.Leaves(msg):
		s.inPage, s.filtering = false, true
		return s, nil
	case msg.String() == "shift+enter":
		e, ok := s.browser.Selected()
		if !ok {
			return s, nil
		}
		return s, func() tea.Msg { return browsepage.PlayMsg{Entry: e} }
	}
	var cmd tea.Cmd
	s.browser, cmd = s.browser.Update(msg)
	return s, cmd
}

// pageView is what the space under the box shows while the browse page has
// it: the page, or why it is not there yet.
func (s searchContent) pageView() string {
	switch {
	case s.service == 0:
		return listNoteStyle().Render(servicesLoading)
	case !s.supported():
		return listNoteStyle().Render(s.notSupported())
	}
	switch s.pageState {
	case pageLoading:
		return listNoteStyle().Render(fmt.Sprintf(browseLoadingFmt, s.serviceName()))
	case pageFailed:
		return listNoteStyle().Render(fmt.Sprintf(browseFailedFmt, s.serviceName(), s.pageProblem))
	case pageReady:
		return s.browser.Focus(s.inPage).View()
	}
	return listNoteStyle().Render(searchAskText)
}

// withPage is the search with the browse page asked for, when the speaker in
// view has none read and none on its way. A failed read is asked again.
func (m appModel) withPage(content searchContent) (searchContent, tea.Cmd) {
	speaker, ok := m.activeSpeaker()
	if m.cloud == nil || !ok {
		return content, nil
	}
	usn := speaker.device.USN
	if content.pageFor == usn && (content.pageState == pageReady || content.pageState == pageLoading) {
		return content, nil
	}
	content.pageFor, content.pageState, content.inPage = usn, pageLoading, false
	return content, fetchBrowsePage(m.ctx, m.cloud, speaker.device)
}

// fetchBrowsePage reads Apple Music's root page for device's household.
func fetchBrowsePage(ctx context.Context, cloud musicCloud, device *sonos.Device) tea.Cmd {
	usn := device.USN
	return func() tea.Msg {
		household, err := findHousehold(ctx, cloud, device)
		if err != nil {
			return browsePageMsg{speaker: usn, err: err}
		}
		page, err := cloud.BrowseRoot(ctx, household.ID, sonoscloud.AppleMusic)
		return browsePageMsg{speaker: usn, page: page, err: err}
	}
}

// applyBrowsePage draws the page that was read, or says why there is none.
func (m appModel) applyBrowsePage(msg browsePageMsg) (tea.Model, tea.Cmd) {
	content, ok := m.search.Content.(searchContent)
	if !ok || msg.speaker != content.pageFor {
		return m, nil
	}
	if msg.err != nil {
		content.pageState, content.pageProblem = pageFailed, searchProblem(msg.err)
		m.search.Content = content
		return m, nil
	}
	content.browser = browsepage.New(msg.page, browsePageStyles()).SetSize(content.width, content.rows)
	content.pageState = pageReady
	m.search.Content = content
	return m, nil
}

// applyBrowseOpen opens an entry of the browse page. Only albums open yet,
// as the search opens them.
func (m appModel) applyBrowseOpen(msg browsepage.OpenMsg) (tea.Model, tea.Cmd) {
	content, ok := m.search.Content.(searchContent)
	if !ok || msg.Entry.Kind != browse.EntryAlbum {
		return m, notify(panes.NoticeInfo, browseOpenNotYet)
	}
	content, cmd := content.openRow(entryResult(msg.Entry))
	m.search.Content = content
	return m, cmd
}

// applyBrowsePlay plays an entry of the browse page as the search plays a
// result. Only albums play yet.
func (m appModel) applyBrowsePlay(msg browsepage.PlayMsg) (tea.Model, tea.Cmd) {
	if msg.Entry.Kind != browse.EntryAlbum {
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
