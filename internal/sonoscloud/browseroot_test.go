package sonoscloud_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/haasted/sonos-tui/internal/browse"
	"github.com/haasted/sonos-tui/internal/sonoscloud"
)

// Case: a service's root page read, from a made-up answer shaped as Apple
// Music's. The request is the web app's; the page keeps the service, every
// section's facts and every entry, with ids unescaped and links as paths.
func TestBrowseRoot_ReadsThePage(t *testing.T) {
	f := newFakeBrowse(t)

	page, err := f.client(t).BrowseRoot(t.Context(), "Sonos_home.cloud", sonoscloud.AppleMusic)

	require.NoError(t, err)
	assert.Equal(t, "/api/content/v2/households/Sonos_home.cloud/services/52231/accounts/2/containers/root/browse", f.paths[0])
	assert.Equal(t, "defaults=undefined&muse2=true", f.queries[0])
	assert.Equal(t, browse.Service{ID: "52231", Name: "Apple Music", Slug: "apple-music"}, page.Service)
	assert.Equal(t, "Apple Music", page.Title)
	require.Len(t, page.Sections, 5)

	library := page.Sections[0]
	assert.Equal(t, browse.SectionStack, library.Kind)
	assert.Equal(t, "Library", library.Title)
	assert.Equal(t, "LARGE", library.Size)
	assert.Empty(t, library.Subtype)
	assert.False(t, library.HasMore())
	assert.Equal(t, browse.Entry{
		Ref:  browse.Ref{Service: "52231", Account: "2", Object: "libraryfolder:f.1"},
		Kind: browse.EntryFolder, Title: "Artists", Opens: "containers/libraryfolder%3Af.1/browse",
	}, library.Entries[0])
	assert.True(t, library.Entries[1].Playable, "the library's songs play as they are")

	picks := page.Sections[1]
	assert.Equal(t, browse.SectionRail, picks.Kind)
	assert.Equal(t, "SUBTYPE_CARD", picks.Subtype)
	assert.Equal(t, "containers/browseviewroom%3Apicks/browse", picks.More)
	assert.Equal(t, browse.Entry{
		Ref:  browse.Ref{Service: "52231", Account: "2", Object: "playlist:pl.1"},
		Kind: browse.EntryPlaylist, Title: "Morning Mix", Subtitle: "Made-up Curator",
		Playable: true, Opens: "playlists/playlist%3Apl.1/browse",
	}, picks.Entries[0])
}

// Case: a folder that only opens, and a station that plays and has a page.
// The actions and links say which, as the API sends them.
func TestBrowseRoot_EntriesSayWhetherTheyOpenAndPlay(t *testing.T) {
	page, err := newFakeBrowse(t).client(t).BrowseRoot(t.Context(), "Sonos_home.cloud", sonoscloud.AppleMusic)
	require.NoError(t, err)

	mood, station := page.Sections[2].Entries[0], page.Sections[3].Entries[0]
	assert.False(t, mood.Playable)
	assert.True(t, mood.CanOpen())
	assert.Equal(t, browse.EntryStation, station.Kind)
	assert.True(t, station.Playable)
	assert.Equal(t, "streams/hls%3Ara.1/browse", station.Opens)
}

// Case: a section and an entry of kinds not known today. Both are kept as
// sent, so a renderer can still draw them.
func TestBrowseRoot_KeepsKindsNotKnown(t *testing.T) {
	page, err := newFakeBrowse(t).client(t).BrowseRoot(t.Context(), "Sonos_home.cloud", sonoscloud.AppleMusic)
	require.NoError(t, err)

	unknown := page.Sections[4]
	assert.Equal(t, browse.SectionKind("SECTION_GRID"), unknown.Kind)
	assert.Equal(t, browse.EntryKind("ITEM_SOMETHING"), unknown.Entries[0].Kind)
	assert.False(t, unknown.Entries[0].CanOpen())
}

// Case: a client that does not know the household's account yet. The first
// request names account 0, and the next names the account the answer said.
func TestBrowseRoot_LearnsTheAccount(t *testing.T) {
	f := newFakeBrowse(t)
	client := newClient(t, f.srv, &memStore{session: validSession(sessionName)})

	_, err := client.BrowseRoot(t.Context(), "Sonos_home.cloud", sonoscloud.AppleMusic)
	require.NoError(t, err)
	_, err = client.BrowseRoot(t.Context(), "Sonos_home.cloud", sonoscloud.AppleMusic)
	require.NoError(t, err)

	assert.Contains(t, f.paths[0], "/accounts/0/")
	assert.Contains(t, f.paths[1], "/accounts/2/")
}

// Case: the cloud answers 410 Gone, as for a household it does not know.
func TestBrowseRoot_AnUnknownHousehold(t *testing.T) {
	f := newFakeBrowse(t)
	f.gone = true

	_, err := f.client(t).BrowseRoot(t.Context(), "Sonos_home.cloud", sonoscloud.AppleMusic)

	assert.ErrorIs(t, err, sonoscloud.ErrWrongHousehold)
}

// Case: no saved session. The client says so without asking the cloud.
func TestBrowseRoot_SignedOut(t *testing.T) {
	f := newFakeBrowse(t)
	client := newClient(t, f.srv, &memStore{})

	_, err := client.BrowseRoot(t.Context(), "Sonos_home.cloud", sonoscloud.AppleMusic)

	assert.ErrorIs(t, err, sonoscloud.ErrSignedOut)
	assert.Empty(t, f.paths)
}
