package main

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/haasted/sonos-tui/internal/browse"
	"github.com/haasted/sonos-tui/internal/sonoscloud"
	"github.com/haasted/sonos-tui/internal/ui/browsepage"
	"github.com/haasted/sonos-tui/internal/ui/panes"
)

// Case: the search opened, and the page read for the speaker in view. The
// cloud is asked for the household's page, which is drawn under the box.
func TestSearchPage_IsReadAndDrawnUnderTheBox(t *testing.T) {
	cloud := &fakeCloud{signedIn: true, root: madeUpRoot()}
	m := pressKey(searchModel(t, cloud), "s")
	speaker, _ := m.activeSpeaker()

	msg := fetchBrowsePage(t.Context(), cloud, speaker.device, sonoscloud.AppleMusic)()
	m = deliver(m, msg)

	assert.Equal(t, 1, cloud.roots)
	view := plain(searchOf(m).View().Content)
	assert.Contains(t, view, "Library")
	assert.Contains(t, view, "Artists")
	assert.NotContains(t, view, "▶", "the box has the keys, so the page shows no cursor")
}

// Case: the search closed and opened again. The page read once is kept; a
// page that could not be read is asked for again.
func TestSearchPage_IsKeptButAFailureIsAskedAgain(t *testing.T) {
	m := pageShown(t)
	m.search = m.search.Close()
	m = pressKey(m, "s")
	assert.Equal(t, pageReady, searchOf(m).page().state, "the kept page was asked for again")

	content := searchOf(m)
	m = deliver(m, browsePageMsg{speaker: content.pageFor, service: sonoscloud.AppleMusic, err: errors.New("down")})
	assert.Contains(t, plain(searchOf(m).View().Content), "Apple Music could not be loaded")
	m.search = m.search.Close()
	m = pressKey(m, "s")
	assert.Equal(t, pageLoading, searchOf(m).page().state)
}

// Case: a page read for another speaker than the one it is now for. It is
// dropped.
func TestSearchPage_APageForAnotherSpeakerIsDropped(t *testing.T) {
	m := pressKey(searchModel(t, &fakeCloud{signedIn: true}), "s")

	m = deliver(m, browsePageMsg{speaker: "uuid:RINCON_OTHER", service: sonoscloud.AppleMusic, page: madeUpRoot()})

	assert.Equal(t, pageLoading, searchOf(m).page().state)
}

// Case: ↓ in the empty box, then ↑ at the page's top. The page takes the
// keys and shows its cursor; ↑ gives them back to the box.
func TestSearchPage_DownEntersAndUpLeaves(t *testing.T) {
	m := pressKey(pageShown(t), "down")
	assert.True(t, searchOf(m).inPage)
	assert.False(t, searchOf(m).filtering)
	assert.Contains(t, plain(searchOf(m).View().Content), "▶")

	m = pressKey(m, "up")
	assert.False(t, searchOf(m).inPage)
	assert.True(t, searchOf(m).filtering)
}

// Case: a search, then esc, then esc again. The results replace the page;
// the first esc lets them go and the page comes back; the second closes.
func TestSearchPage_ResultsReplaceItAndEscBringsItBack(t *testing.T) {
	m := searchInOpen(t, pageShown(t), "bowie")
	assert.False(t, searchOf(m).showsPage(), "the results did not replace the page")

	m = pressKey(m, "esc")
	require.True(t, m.search.IsOpen())
	assert.True(t, searchOf(m).showsPage())
	assert.Contains(t, plain(searchOf(m).View().Content), "Library")

	m = pressKey(m, "esc")
	assert.False(t, m.search.IsOpen())
}

// Case: a query typed, searched, then backspaced to nothing. The results go
// with the last letter, and the page comes back.
func TestSearchPage_AnEmptiedBoxBringsItBack(t *testing.T) {
	m := searchInOpen(t, pageShown(t), "ab")
	m = pressKey(m, "/")

	for range 2 {
		model, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
		m = model.(appModel)
	}

	assert.True(t, searchOf(m).showsPage())
}

// Case: a search still on its way when the box is cleared. Its results come
// too late and are not drawn over the page.
func TestSearchPage_ResultsAfterClearingAreDropped(t *testing.T) {
	m := pageShown(t)
	m = deliver(m, searchAskMsg{query: "bowie"})
	m = pressKey(m, "esc")

	m = deliver(m, searchDoneMsg{gen: m.searchRun, query: "bowie", results: sampleResults()})

	assert.True(t, searchOf(m).showsPage())
}

// Case: enter on an album of the page. It opens as a search album does, and
// going back returns to the page.
func TestSearchPage_AnAlbumOpensAsInTheSearch(t *testing.T) {
	cloud := &fakeCloud{signedIn: true}
	m := pageShownWith(t, cloud)
	m = deliver(m, browsepage.OpenMsg{Entry: madeUpRoot().Sections[1].Entries[0]})

	require.Len(t, searchOf(m).levels, 1)
	assert.Equal(t, "Paper Houses", searchOf(m).levels[0].name)

	m = pressKey(m, "esc")
	assert.True(t, searchOf(m).showsPage())
}

// Case: enter on a folder, shift+enter on a playlist, and "view all". None
// is built yet, and each says so.
func TestSearchPage_WhatIsNotBuiltSaysSo(t *testing.T) {
	m := pageShown(t)
	folder := madeUpRoot().Sections[0].Entries[0]
	playlist := madeUpRoot().Sections[1].Entries[1]

	assert.Equal(t, browseOpenNotYet, noticeText(t, m, browsepage.OpenMsg{Entry: folder}))
	assert.Equal(t, browsePlayNotYet, noticeText(t, m, browsepage.PlayMsg{Entry: playlist}))
	assert.Equal(t, browseViewAllNotYet, noticeText(t, m, browsepage.ViewAllMsg{}))
}

// Case: shift+enter on an album of the page. It plays as a search result
// does, and the search closes.
func TestSearchPage_ShiftEnterPlaysAnAlbum(t *testing.T) {
	m := pageShown(t)
	m = pressKey(m, "down")
	m = pressKey(m, "down") // past the library's one row, onto the rail's album

	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
	require.NotNil(t, cmd)
	play, ok := cmd().(browsepage.PlayMsg)
	require.True(t, ok)
	assert.Equal(t, "Paper Houses", play.Entry.Title)

	m = deliver(m, play)
	assert.False(t, m.search.IsOpen())
}

// Case: ? while the page has the keys, and while the box has them. The page
// gets its own table; the box keeps the search's.
func TestSearchPage_HelpExplainsThePage(t *testing.T) {
	inPage := pressKey(pressKey(pageShown(t), "down"), "?")
	require.True(t, inPage.help.IsOpen())
	assert.Equal(t, browsePageHelp, inPage.help.Content.(helpContent).table)

	results := pressKey(searchInOpen(t, pageShown(t), "bowie"), "?")
	require.True(t, results.help.IsOpen())
	assert.Equal(t, searchHelp, results.help.Content.(helpContent).table)
}

// madeUpRoot is a root page with a library of one row and a rail with an
// album and a playlist.
func madeUpRoot() browse.Page {
	return browse.Page{Title: "Apple Music", Sections: []browse.Section{
		{Title: "Library", Kind: browse.SectionStack, Entries: []browse.Entry{
			{Kind: browse.EntryFolder, Title: "Artists", Opens: "containers/artists/browse"},
		}},
		{Title: "Picks", Kind: browse.SectionRail, More: "containers/picks/browse", Entries: []browse.Entry{
			{Kind: browse.EntryAlbum, Title: "Paper Houses", Subtitle: "A Band", Playable: true, Opens: "albums/album%3A1/browse",
				Ref: browse.Ref{Service: "52231", Account: "2", Object: "album:1"}},
			{Kind: browse.EntryPlaylist, Title: "Morning Mix", Playable: true, Opens: "playlists/pl/browse"},
		}},
	}}
}

// pageShown is the search open with madeUpRoot read and drawn.
func pageShown(t *testing.T) appModel {
	t.Helper()
	return pageShownWith(t, &fakeCloud{signedIn: true, results: sampleResults()})
}

func pageShownWith(t *testing.T, cloud *fakeCloud) appModel {
	t.Helper()
	m := pressKey(searchModel(t, cloud), "s")
	m = deliver(m, browsePageMsg{speaker: searchOf(m).pageFor, service: sonoscloud.AppleMusic, page: madeUpRoot()})
	require.Equal(t, pageReady, searchOf(m).page().state)
	return m
}

// searchInOpen types query into the open search's box and runs it, as
// searchFor does without opening the search first.
func searchInOpen(t *testing.T, m appModel, query string) appModel {
	t.Helper()
	m = typeSearch(m, strings.Split(query, "")...)
	model, cmd := m.Update(keyMsgFor("enter"))
	m = model.(appModel)
	for _, msg := range flatten(cmd) {
		if ask, ok := msg.(searchAskMsg); ok {
			model, cmd = m.Update(ask)
			m = model.(appModel)
			for _, done := range flatten(cmd) {
				m = deliver(m, done)
			}
			return m
		}
	}
	t.Fatal("enter asked for no search")
	return m
}

// noticeText is the text of the notice msg answers with.
func noticeText(t *testing.T, m appModel, msg tea.Msg) string {
	t.Helper()
	_, cmd := m.Update(msg)
	require.NotNil(t, cmd)
	notice, ok := cmd().(panes.NoticeMsg)
	require.True(t, ok, "no notice")
	return notice.Text
}
