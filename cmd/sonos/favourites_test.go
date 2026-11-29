package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/haasted/sonos-tui/internal/sonos"
	"github.com/haasted/sonos-tui/internal/store"
	"github.com/haasted/sonos-tui/internal/ui/panes"
)

// Case: the modal opening on the media type shown last. It must show that
// type's favourites, and only those.
func TestFavourites_OpensOnTheTypeShownLast(t *testing.T) {
	f := loadedFavourites(store.FavouritePlaylist)

	assert.Equal(t, store.FavouritePlaylist, f.kind)
	assert.Equal(t, []string{"Awesome singles", "Metallica"}, favouriteTitles(f))
}

// Case: the type shown last has no favourites now. The modal must open on
// the first type that has some.
func TestFavourites_AnEmptyRememberedTypeFallsBackToTheFirst(t *testing.T) {
	f := loadedFavourites(store.FavouriteStation)

	assert.Equal(t, store.FavouriteTrack, f.kind)
}

// Case: tab and shift+tab walking the types. Albums has no favourites here
// and must be skipped; each switch must ask for the new type to be remembered.
func TestFavourites_TabSkipsEmptyTypes(t *testing.T) {
	f := loadedFavourites(store.FavouriteTrack)

	model, cmd := f.Update(keyMsgFor("tab"))
	f = model.(favouritesContent)
	assert.Equal(t, store.FavouritePlaylist, f.kind, "the empty album type was not skipped")
	require.NotNil(t, cmd)
	assert.Equal(t, favouriteKindChosenMsg{kind: store.FavouritePlaylist}, cmd())

	model, _ = f.Update(keyMsgFor("shift+tab"))
	assert.Equal(t, store.FavouriteTrack, model.(favouritesContent).kind)
}

// Case: tab on the last type. There is nowhere to go, so the edge lights, as
// at the end of a list, and nothing is remembered.
func TestFavourites_TheLastTypeBumpsTheEdge(t *testing.T) {
	f := loadedFavourites(store.FavouritePlaylist)

	model, cmd := f.Update(keyMsgFor("tab"))

	assert.Equal(t, store.FavouritePlaylist, model.(favouritesContent).kind)
	assert.True(t, model.(favouritesContent).bumping())
	assert.Nil(t, cmd)

	light := model.(favouritesContent).borderLight()
	require.NotNil(t, light)
	assert.NotNil(t, light(panes.ModalRight, 0).Color, "the right side must answer a press against it")
	assert.Nil(t, light(panes.ModalTop, 0).Color, "the top lit for a sideways press")
}

// Case: shift+tab on the first type. The left edge lights and the first dot
// flashes with it, as tab does at the other end.
func TestFavourites_TheFirstTypeBumpsTheLeftEdge(t *testing.T) {
	model, cmd := loadedFavourites(store.FavouriteTrack).Update(keyMsgFor("shift+tab"))
	f := model.(favouritesContent)

	assert.Equal(t, store.FavouriteTrack, f.kind)
	assert.Nil(t, cmd)
	assert.True(t, f.lights(panes.ModalLeft), "the left border did not light")
	assert.NotEqual(t, favouritesKindStyle().GetForeground(), f.dotStyle(f.presentKinds())(0).GetForeground(),
		"the first dot did not flash")
}

// Case: ← and →, which have no use yet. They must not change type; each
// lights its side of the box, but no dot flashes, since the type cannot
// change by these keys.
func TestFavourites_ArrowsLightTheEdgeWithoutADot(t *testing.T) {
	for key, edge := range map[string]panes.ModalEdge{"left": panes.ModalLeft, "right": panes.ModalRight} {
		for _, kind := range []store.FavouriteKind{store.FavouriteTrack, store.FavouritePlaylist} {
			model, cmd := loadedFavourites(kind).Update(keyMsgFor(key))
			f := model.(favouritesContent)
			present := f.presentKinds()
			style := f.dotStyle(present)

			assert.Equal(t, kind, f.kind, "%s changed type", key)
			assert.Nil(t, cmd, key)
			assert.True(t, f.lights(edge), "%s did not light its side", key)
			for i, k := range present {
				want := themedGoingColor()
				if k == kind {
					want = favouritesKindStyle().GetForeground()
				}
				assert.Equal(t, want, style(i).GetForeground(), "%s on %s flashed dot %d", key, kind, i)
			}
		}
	}
}

// Case: → after tab has flashed the end dot. The bump now comes from →, so
// the dot stops flashing while the border stays lit.
func TestFavourites_AnArrowAfterTabStopsTheDotFlash(t *testing.T) {
	f := pressOn(loadedFavourites(store.FavouritePlaylist), "tab", "right")

	assert.True(t, f.lights(panes.ModalRight))
	assert.Equal(t, favouritesKindStyle().GetForeground(), f.dotStyle(f.presentKinds())(1).GetForeground(),
		"the end dot flashed for →")
}

// Case: a notice arriving while the favourites are open, such as the one n
// sends. It must show in the modal's border, where the reader is looking,
// since the tab row it would go to is under the modal.
func TestFavourites_ANoticeShowsInTheModal(t *testing.T) {
	m := pressKey(sizedModel(t), "f")

	m = deliver(m, panes.NoticeMsg{Level: panes.NoticeInfo, Text: "Metallica plays next", Confirmation: true})

	assert.True(t, m.favourites.NoticeShowing(), "the notice did not reach the modal")
}

// Case: the heading of a short list. It names the modal on the left and the
// type at the right edge, with its dots, and counts nothing: a few rows can
// be counted at a glance.
func TestFavourites_TheHeadingNamesTheTypeAtTheRight(t *testing.T) {
	heading := loadedFavourites(store.FavouritePlaylist).heading()

	assert.Equal(t, "Favourites", heading[:len("Favourites")])
	assert.True(t, strings.HasSuffix(heading, "Playlists ○ ●"), "the type is not at the right edge: %q", heading)
	assert.Equal(t, 60, lipgloss.Width(heading), "the heading does not reach the right edge")
	assert.NotContains(t, heading, headingSeparator, "a short list was counted")
}

// Case: a list longer than favouritesCountFloor. The count sits beside the
// modal's name, after the separator; one row fewer shows neither.
func TestFavourites_ALongerListIsCounted(t *testing.T) {
	assert.True(t, strings.HasPrefix(stationsHeading(favouritesCountFloor+1), "Favourites · 8 "))
	assert.False(t, strings.Contains(stationsHeading(favouritesCountFloor), headingSeparator),
		"a list of %d was counted", favouritesCountFloor)
}

// Case: a list longer than the box. The heading says which part is showing,
// whatever the floor, since that is not something seen at a glance.
func TestFavourites_AnOverflowingListSaysWhichPartShows(t *testing.T) {
	f := favouritesContent{listView: listView[store.Favourite]{rows: 4, width: 60}}.loaded(
		favouritesLoadedMsg{favourites: stations(5), kind: store.FavouriteStation})

	assert.True(t, strings.HasPrefix(f.heading(), "Favourites · 1-2 of 5 "), f.heading())
}

// Case: each type in turn. The heading ends with the type's name, padded to
// the widest name, and four dots with the type's own dot filled.
func TestFavourites_TheDotsFillTheTypeInView(t *testing.T) {
	want := map[store.FavouriteKind]string{
		store.FavouriteTrack:    "Tracks    ● ○ ○ ○",
		store.FavouriteAlbum:    "Albums    ○ ● ○ ○",
		store.FavouritePlaylist: "Playlists ○ ○ ● ○",
		store.FavouriteStation:  "Stations  ○ ○ ○ ●",
	}
	for _, kind := range favouriteKinds {
		heading := everyKindFavourites(kind).heading()
		assert.True(t, strings.HasSuffix(heading, want[kind]), "%s: %q", kind, heading)
	}
}

// Case: tab stepping through every type. The name and the dots must keep
// their columns, so nothing in the heading moves as the type changes.
func TestFavourites_TheDotsDoNotMoveAcrossTypes(t *testing.T) {
	f := everyKindFavourites(store.FavouriteTrack)
	names, dotColumns := map[int]bool{}, map[int]bool{}
	for range favouriteKinds {
		heading := f.heading()
		name := strings.Index(heading, favouriteKindNames[f.kind])
		dot := strings.IndexAny(heading, "○●")
		names[lipgloss.Width(heading[:name])] = true
		dotColumns[lipgloss.Width(heading[:dot])] = true

		model, _ := f.Update(keyMsgFor("tab"))
		f = model.(favouritesContent)
	}
	assert.Equal(t, store.FavouriteStation, f.kind, "tab did not step through every type")
	assert.Len(t, names, 1, "the type's name moved between types")
	assert.Len(t, dotColumns, 1, "the dots moved between types")
}

// Case: a list with no albums or stations. Only tracks and playlists get a
// dot, so every dot stands for something to step to.
func TestFavourites_OnlyTypesWithFavouritesGetADot(t *testing.T) {
	f := loadedFavourites(store.FavouritePlaylist)
	style := f.dotStyle(f.presentKinds())

	assert.True(t, strings.HasSuffix(f.heading(), "Playlists ○ ●"), "%q", f.heading())
	assert.Equal(t, themedGoingColor(), style(0).GetForeground(), "tracks is not drawn as a type to step to")
	assert.Equal(t, favouritesKindStyle().GetForeground(), style(1).GetForeground(), "the type in view is not lit")
}

// Case: favourites of one type only. There is nothing to step to, so the
// heading ends with the type's name alone: no dots, no padding.
func TestFavourites_OneTypeHasNoDots(t *testing.T) {
	f := favouritesContent{listView: listView[store.Favourite]{rows: 20, width: 40}}.loaded(
		favouritesLoadedMsg{favourites: stations(2), kind: store.FavouriteStation})

	assert.True(t, strings.HasSuffix(f.heading(), " Stations"), "%q", f.heading())
	assert.NotContains(t, f.heading(), "●")
}

// Case: tab on the last type with favourites, whose dot is the last dot. It
// flashes in the border's bump colour, as the right border does, and the
// first dot stays as it was; once the bump has cooled, it is lit as before.
func TestFavourites_APressAgainstAnEndFlashesTheEndDot(t *testing.T) {
	model, _ := loadedFavourites(store.FavouritePlaylist).Update(keyMsgFor("tab"))
	f := model.(favouritesContent)
	style := f.dotStyle(f.presentKinds())
	lit := favouritesKindStyle().GetForeground()

	assert.NotEqual(t, lit, style(1).GetForeground(), "the end dot did not flash")
	assert.True(t, f.lights(panes.ModalRight), "the right border did not light with it")
	assert.Equal(t, themedGoingColor(), style(0).GetForeground(), "the first dot changed though nothing pressed against it")

	f.bumpedAt = time.Now().Add(-2 * bumpDuration)
	assert.Equal(t, lit, f.dotStyle(f.presentKinds())(1).GetForeground(), "the end dot stayed flashed after the bump cooled")
}

// Case: every type, in a box of one width. The heading fills the box on
// every one, so the type's right edge never moves as tab switches.
func TestFavourites_TheHeadingKeepsOneWidthAcrossTypes(t *testing.T) {
	all := []store.Favourite{
		{Kind: store.FavouriteTrack, Title: "a"}, {Kind: store.FavouriteAlbum, Title: "b"},
		{Kind: store.FavouritePlaylist, Title: "c"}, {Kind: store.FavouriteStation, Title: "d"},
	}
	widths := map[int]bool{}
	for _, kind := range favouriteKinds {
		f := favouritesContent{listView: listView[store.Favourite]{rows: 12, width: 60}}.loaded(
			favouritesLoadedMsg{favourites: all, kind: kind})
		widths[lipgloss.Width(f.heading())] = true
	}
	assert.Len(t, widths, 1, "the heading changed width between types")
}

// Case: a box too narrow for the name, the count and the type. The count
// goes first; the type, which tab changes, stays.
func TestFavourites_ANarrowBoxDropsTheCountFirst(t *testing.T) {
	f := favouritesContent{listView: listView[store.Favourite]{rows: 20, width: 26}}.loaded(
		favouritesLoadedMsg{favourites: withATrack(stations(favouritesCountFloor + 1)), kind: store.FavouriteStation})

	heading := f.heading()
	assert.NotContains(t, heading, headingSeparator, "the count stayed in a narrow box")
	assert.True(t, strings.HasSuffix(heading, "Stations  ○ ●"), "the type was dropped: %q", heading)
	assert.Equal(t, 26, lipgloss.Width(heading))
}

// Case: a box too narrow for the type too. The dots go with the name, and
// are never left without it.
func TestFavourites_ATooNarrowBoxDropsTheDotsWithTheType(t *testing.T) {
	f := favouritesContent{listView: listView[store.Favourite]{rows: 20, width: 20}}.loaded(
		favouritesLoadedMsg{favourites: withATrack(stations(1)), kind: store.FavouriteStation})

	assert.Equal(t, "Favourites", f.heading())
}

// Case: no favourites at all. The body says so, and the heading names no type.
func TestFavourites_NoneAtAllSaysSo(t *testing.T) {
	f := favouritesContent{listView: listView[store.Favourite]{rows: 12, width: 60}}.loaded(favouritesLoadedMsg{})

	assert.Contains(t, plain(f.View().Content), "No favourites yet.")
	assert.Equal(t, "Favourites", f.heading())
	assert.True(t, f.HoldsHint())
}

// Case: the three keys that act. Each must ask for the favourite under the
// cursor, with its own action.
func TestFavourites_KeysAskForTheFavouriteUnderTheCursor(t *testing.T) {
	f := loadedFavourites(store.FavouritePlaylist)
	model, _ := f.Update(keyMsgFor("down"))
	f = model.(favouritesContent)

	for key, want := range map[string]startAction{
		"enter": startPlay, "shift+enter": startPlayShuffled, "n": startPlayNext, "N": startAddToQueue,
	} {
		_, cmd := f.Update(keyMsgFor(key))
		require.NotNil(t, cmd, key)
		msg := cmd().(favouriteActionMsg)
		assert.Equal(t, "Metallica", msg.favourite.Title, key)
		assert.Equal(t, want, msg.action, key)
	}
}

// Case: f on the player. It must open the favourites modal, and esc must
// close it again.
func TestFavourites_FOpensAndEscCloses(t *testing.T) {
	m := sizedModel(t)

	m = pressKey(m, "f")
	require.True(t, m.favourites.IsOpen(), "f did not open the favourites")

	m = pressKey(m, "esc")
	assert.False(t, m.favourites.IsOpen(), "esc did not close the favourites")
}

// Case: n on a station. Stations cannot be queued, so the reader is told and
// nothing is sent; the modal stays open.
func TestFavourites_AStationCannotBeQueued(t *testing.T) {
	m := pressKey(sizedModel(t), "f")
	station := store.Favourite{Kind: store.FavouriteStation, Title: "DR P1"}

	model, cmd := m.Update(favouriteActionMsg{favourite: station, action: startPlayNext})

	require.NotNil(t, cmd)
	notice, ok := cmd().(panes.NoticeMsg)
	require.True(t, ok, "expected a notice")
	assert.Equal(t, favouriteStationNotQueued, notice.Text)
	assert.True(t, model.(appModel).favourites.IsOpen())
}

// Case: shift+enter on a station. A stream has nothing to shuffle, so the
// reader is told, nothing is sent, and the modal stays open.
func TestFavourites_AStationDoesNotShuffle(t *testing.T) {
	m := pressKey(sizedModel(t), "f")
	station := store.Favourite{Kind: store.FavouriteStation, Title: "DR P1"}

	model, cmd := m.Update(favouriteActionMsg{favourite: station, action: startPlayShuffled})

	require.NotNil(t, cmd)
	assert.Equal(t, favouriteNotShuffled, cmd().(panes.NoticeMsg).Text)
	assert.True(t, model.(appModel).favourites.IsOpen())
}

// Case: shift+enter on a track. One track has nothing to shuffle, so it plays
// in order, from its start, and the modal closes, as enter does.
func TestFavourites_ShiftEnterPlaysATrackInOrder(t *testing.T) {
	device, heard := recordingDevice(t)
	device.Speaker.USN = "uuid:RINCON_TEST01400::urn:schemas-upnp-org:device:ZonePlayer:1" // selecting the queue needs the id
	m := pressKey(sizedModel(t), "f")
	m.tabs.Items[m.tabs.Active].Content = speakerModel{ctx: t.Context(), device: device}
	track := store.Favourite{Kind: store.FavouriteTrack, Title: "/=/", URI: "x-sonos-http:song%3a1774570881.mp4?sid=204&flags=8232&sn=2", Metadata: "<DIDL-Lite/>"}

	model, cmd := m.Update(favouriteActionMsg{favourite: track, action: startPlayShuffled})
	flatten(cmd)

	assert.False(t, model.(appModel).favourites.IsOpen())
	// Only an in-order start goes to track 1; a shuffled one does not.
	assert.Contains(t, strings.Join(heard(), " "), "#Seek", "the track was shuffled")
}

// Case: shift+enter on a playlist. It closes the modal, as enter does.
func TestFavourites_ShiftEnterClosesTheModal(t *testing.T) {
	m := pressKey(sizedModel(t), "f")

	model, cmd := m.Update(favouriteActionMsg{favourite: sampleFavourites()[1], action: startPlayShuffled})

	assert.NotNil(t, cmd)
	assert.False(t, model.(appModel).favourites.IsOpen())
}

// Case: a playlist started shuffled. The speaker is told to shuffle and is not
// sent to track 1, which only an in-order start asks for.
func TestFavourites_AShuffledStartTellsTheSpeakerToShuffle(t *testing.T) {
	device, heard := recordingDevice(t)
	device.Speaker.USN = "uuid:RINCON_TEST01400::urn:schemas-upnp-org:device:ZonePlayer:1" // selecting the queue needs the id
	speaker := speakerModel{ctx: t.Context(), device: device}
	playable := sonos.Playable{URI: "x-rincon-cpcontainer:00060000libraryplaylist%3ap.X?sid=204&flags=0&sn=2", Metadata: "<DIDL-Lite/>", Title: "X"}

	startPlayable(speaker, playable, startPlayShuffled, false)()

	actions := strings.Join(heard(), " ")
	assert.Contains(t, actions, "#SetPlayMode")
	assert.NotContains(t, actions, "#Seek", "a shuffled start was sent to track 1")
}

// Case: enter on a favourite. It closes the modal, as enter does in the queue.
func TestFavourites_EnterClosesTheModal(t *testing.T) {
	m := pressKey(sizedModel(t), "f")

	model, cmd := m.Update(favouriteActionMsg{favourite: sampleFavourites()[1], action: startPlay})

	assert.NotNil(t, cmd)
	assert.False(t, model.(appModel).favourites.IsOpen())
}

// Case: the whole round through a real database. The modal reads the
// favourites and the type shown last, and a switch is written back.
func TestFavourites_ReadsAndRemembersThroughTheDatabase(t *testing.T) {
	db := openTestStore(t)
	album := stationFavouriteRow()
	album.Kind, album.ItemID = store.FavouriteAlbum, "album:1888147421"
	_, err := db.Favourites().Add(t.Context(), stationFavouriteRow(), album)
	require.NoError(t, err)
	require.NoError(t, db.Settings().Set(t.Context(), store.SettingFavouritesKind, string(store.FavouriteAlbum)))

	m := sizedModel(t)
	m.db = db
	model, _ := m.Update(keyMsgFor("f"))
	m = model.(appModel)
	m = deliver(m, loadFavourites(t.Context(), db)())

	content := m.favourites.Content.(favouritesContent)
	assert.Equal(t, store.FavouriteAlbum, content.kind)

	_, cmd := m.Update(favouriteKindChosenMsg{kind: store.FavouriteStation})
	require.NotNil(t, cmd)
	cmd()
	kind, err := db.Settings().Get(t.Context(), store.SettingFavouritesKind, "")
	require.NoError(t, err)
	assert.Equal(t, string(store.FavouriteStation), kind)
}

// everyKindFavourites is the modal with one favourite of each type, on kind.
func everyKindFavourites(kind store.FavouriteKind) favouritesContent {
	all := []store.Favourite{
		{ID: 1, Kind: store.FavouriteTrack, Title: "a"}, {ID: 2, Kind: store.FavouriteAlbum, Title: "b"},
		{ID: 3, Kind: store.FavouritePlaylist, Title: "c"}, {ID: 4, Kind: store.FavouriteStation, Title: "d"},
	}
	return favouritesContent{listView: listView[store.Favourite]{rows: 12, width: 60}}.loaded(
		favouritesLoadedMsg{favourites: all, kind: kind})
}

// stationsHeading is the heading of a list of n stations with room to spare.
func stationsHeading(n int) string {
	return favouritesContent{listView: listView[store.Favourite]{rows: 20, width: 60}}.loaded(
		favouritesLoadedMsg{favourites: stations(n), kind: store.FavouriteStation}).heading()
}

// stations is n station favourites, each of its own.
func stations(n int) []store.Favourite {
	favs := make([]store.Favourite, n)
	for i := range favs {
		favs[i] = store.Favourite{ID: int64(i + 1), Kind: store.FavouriteStation, Title: fmt.Sprintf("Station %d", i+1)}
	}
	return favs
}

// loadedFavourites is the modal filled with sampleFavourites, on kind.
func loadedFavourites(kind store.FavouriteKind) favouritesContent {
	return favouritesContent{listView: listView[store.Favourite]{rows: 12, width: 60}}.loaded(
		favouritesLoadedMsg{favourites: sampleFavourites(), kind: kind})
}

// sampleFavourites has a track and two playlists, and no album or station,
// so tab and shift+tab have an empty type to skip.
func sampleFavourites() []store.Favourite {
	at := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	return []store.Favourite{
		{ID: 1, Kind: store.FavouriteTrack, Title: "Paint The Town Red", Artist: "Doja Cat", AddedAt: at},
		{ID: 2, Kind: store.FavouritePlaylist, Title: "Awesome singles", AddedAt: at},
		{ID: 3, Kind: store.FavouritePlaylist, Title: "Metallica", AddedAt: at},
	}
}

func favouriteTitles(f favouritesContent) []string {
	var out []string
	for _, fav := range f.items {
		out = append(out, fav.Title)
	}
	return out
}

// stationFavouriteRow is a station favourite to seed a test database with.
func stationFavouriteRow() store.Favourite {
	return store.Favourite{
		Kind: store.FavouriteStation, Title: "DR P1", URI: "x-sonosapi-hls:urn%3adr%3aradio%3achannel%3ap1?sid=290&flags=8232&sn=3",
		Metadata: "<DIDL-Lite/>", Service: 290, Account: 3, ItemID: "urn:dr:radio:channel:p1", AddedAt: time.Now(),
	}
}

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "sonos.db"))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

// withATrack is favs and one track, so there are two types to step between.
func withATrack(favs []store.Favourite) []store.Favourite {
	return append(favs, store.Favourite{Kind: store.FavouriteTrack, Title: "A track"})
}
