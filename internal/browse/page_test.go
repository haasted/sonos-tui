package browse_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/haasted/sonos-tui/internal/browse"
)

// Case: a page shaped as a service's root, with a stack and two rails. Its
// sections of each kind come back in page order.
func TestPage_SectionsOf(t *testing.T) {
	page := madeUpPage()

	assert.Equal(t, []string{"Library"}, titles(page.SectionsOf(browse.SectionStack)))
	assert.Equal(t, []string{"Featured", "Stations"}, titles(page.SectionsOf(browse.SectionRail)))
	assert.Empty(t, page.SectionsOf("SECTION_GRID"))
}

// Case: a kind the API may add later. It is kept as sent, so a renderer can
// still find and draw the section.
func TestPage_AnUnknownKindIsKept(t *testing.T) {
	page := browse.Page{Sections: []browse.Section{{Title: "New", Kind: "SECTION_GRID"}}}

	assert.Equal(t, []string{"New"}, titles(page.SectionsOf("SECTION_GRID")))
}

// Case: a rail with a link to all its entries, and a stack without one.
func TestSection_HasMore(t *testing.T) {
	page := madeUpPage()

	assert.False(t, page.Sections[0].HasMore())
	assert.True(t, page.Sections[1].HasMore())
}

// Case: a folder that only opens, a playlist that opens and plays, and a
// station that only plays.
func TestEntry_OpensAndPlays(t *testing.T) {
	page := madeUpPage()
	folder, playlist, station := page.Sections[0].Entries[0], page.Sections[1].Entries[0], page.Sections[2].Entries[0]

	assert.True(t, folder.CanOpen())
	assert.False(t, folder.Playable)
	assert.True(t, playlist.CanOpen())
	assert.True(t, playlist.Playable)
	assert.False(t, station.CanOpen())
	assert.True(t, station.Playable)
}

// madeUpPage is a root page with a library stack, a rail of playlists and a
// rail of stations, all made up.
func madeUpPage() browse.Page {
	return browse.Page{
		Service: browse.Service{ID: "1", Name: "A Service", Slug: "a-service"},
		Title:   "A Service",
		Sections: []browse.Section{
			{Title: "Library", Kind: browse.SectionStack, Size: "LARGE", Entries: []browse.Entry{
				{Kind: browse.EntryFolder, Title: "Artists", Opens: "containers/artists"},
			}},
			{Title: "Featured", Kind: browse.SectionRail, Size: "REGULAR", Subtype: "SUBTYPE_CARD", More: "containers/featured",
				Entries: []browse.Entry{
					{Kind: browse.EntryPlaylist, Title: "Morning", Playable: true, Opens: "playlists/morning"},
				}},
			{Title: "Stations", Kind: browse.SectionRail, More: "containers/stations", Entries: []browse.Entry{
				{Kind: browse.EntryStation, Title: "Radio One", Playable: true},
			}},
		},
	}
}

func titles(sections []browse.Section) []string {
	out := make([]string, 0, len(sections))
	for _, s := range sections {
		out = append(out, s.Title)
	}
	return out
}
