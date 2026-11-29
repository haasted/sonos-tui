package main

import (
	"fmt"

	"github.com/haasted/sonos-tui/internal/browse"
)

// madeUpPage is a service's root page shaped as Apple Music's is: the
// library's stack, then rails with the same counts and kinds of entries, all
// with made-up names.
var madeUpPage = browse.Page{
	Service: browse.Service{ID: "1", Name: "A Service"},
	Title:   "A Service",
	Sections: []browse.Section{
		{Title: "Your Apple Music Library", Kind: browse.SectionStack, Size: "LARGE", Entries: folders(
			"Artists", "Albums", "Songs", "Playlists", "Recently Added")},
		madeUp("Browse Our Picks", 15, browse.EntryPlaylist, "Playlist", "Picks for a Sunday", "Late Night Jazz", "Garage Rock Revival", "Quiet Piano", "Summer Hits", "Deep Focus", "Road Trip", "Indie Essentials", "Soul Classics", "Kitchen Disco"),
		madeUp("Featured Playlists", 20, browse.EntryPlaylist, "Playlist", "New Music Daily", "Chill Mix", "Acoustic Mornings", "Rap Now", "Pure Pop", "Rock Throwbacks"),
		madeUp("Now in Spatial Audio", 20, browse.EntryAlbum, "Album", "Northern Lights", "Paper Houses", "The Long Way Round", "Glass Animals", "Low Tide"),
		madeUp("Music by Mood", 10, browse.EntryFolder, "Mood", "Feel Good", "Calm", "Party", "Focus", "Sleep", "Workout", "Romance", "Melancholy", "Energy", "Dinner"),
		madeUp("Daily Top 100", 20, browse.EntryPlaylist, "Chart", "Top 100: Global", "Top 100: Denmark", "Top 100: USA", "Top 100: UK", "Top 100: Germany"),
		madeUp("On the Air 24/7", 7, browse.EntryStation, "Live radio", "Station One", "Country Live", "Hits Hits Hits", "Chill Radio", "Club Nights", "Talk Back", "Classics FM"),
		madeUp("Radio Shows", 20, browse.EntryFolder, "Show", "The Morning Show", "Weekend Mix", "New Music Hour", "Deep Cuts", "Live Sessions"),
		madeUp("Stations by Genre", 20, browse.EntryStation, "Station", "Pop Station", "Rock Station", "Jazz Station", "Hip-Hop Station", "Electronic Station", "Classical Station"),
	},
}

// folders are entries that only open, one per title.
func folders(titles ...string) []browse.Entry {
	out := make([]browse.Entry, 0, len(titles))
	for _, t := range titles {
		out = append(out, browse.Entry{Kind: browse.EntryFolder, Title: t, Opens: "containers/" + t})
	}
	return out
}

// madeUp is a rail of n entries of one kind. Past the names given, the
// entries are numbered, as "<label> <n>". Folders only open, stations only
// play, and the rest do both.
func madeUp(title string, n int, kind browse.EntryKind, label string, names ...string) browse.Section {
	s := browse.Section{Title: title, Kind: browse.SectionRail, Size: "REGULAR", Subtype: "SUBTYPE_CARD", More: "containers/" + title}
	for i := range n {
		name := fmt.Sprintf("%s %d", label, i+1)
		if i < len(names) {
			name = names[i]
		}
		e := browse.Entry{Kind: kind, Title: name, Subtitle: label, Playable: kind != browse.EntryFolder}
		if kind != browse.EntryStation {
			e.Opens = "items/" + name
		}
		s.Entries = append(s.Entries, e)
	}
	return s
}
