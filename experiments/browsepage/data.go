package main

import "fmt"

// libraryEntries are the folders a service's library holds, in the order
// seen.
var libraryEntries = []railEntry{
	{title: "Artists"},
	{title: "Albums"},
	{title: "Songs"},
	{title: "Playlists"},
	{title: "Recently Added"},
}

// madeUpRails are rails shaped as a service's picks are: the same counts and
// kinds of entries, with made-up names.
var madeUpRails = []pickRail{
	madeUp("Browse Our Picks", 15, kindOpenOrPlay, "Playlist", "Picks for a Sunday", "Late Night Jazz", "Garage Rock Revival", "Quiet Piano", "Summer Hits", "Deep Focus", "Road Trip", "Indie Essentials", "Soul Classics", "Kitchen Disco"),
	madeUp("Featured Playlists", 20, kindOpenOrPlay, "Playlist", "New Music Daily", "Chill Mix", "Acoustic Mornings", "Rap Now", "Pure Pop", "Rock Throwbacks"),
	madeUp("Now in Spatial Audio", 20, kindOpenOrPlay, "Album", "Northern Lights", "Paper Houses", "The Long Way Round", "Glass Animals", "Low Tide"),
	madeUp("Music by Mood", 10, kindOpen, "Mood", "Feel Good", "Calm", "Party", "Focus", "Sleep", "Workout", "Romance", "Melancholy", "Energy", "Dinner"),
	madeUp("Daily Top 100", 20, kindOpenOrPlay, "Chart", "Top 100: Global", "Top 100: Denmark", "Top 100: USA", "Top 100: UK", "Top 100: Germany"),
	madeUp("On the Air 24/7", 7, kindPlay, "Live radio", "Station One", "Country Live", "Hits Hits Hits", "Chill Radio", "Club Nights", "Talk Back", "Classics FM"),
	madeUp("Radio Shows", 20, kindOpen, "Show", "The Morning Show", "Weekend Mix", "New Music Hour", "Deep Cuts", "Live Sessions"),
	madeUp("Stations by Genre", 20, kindPlay, "Station", "Pop Station", "Rock Station", "Jazz Station", "Hip-Hop Station", "Electronic Station", "Classical Station"),
}

// madeUp is a rail of n entries of one kind. Past the names given, the
// entries are numbered, as "<subtitle> <n>".
func madeUp(title string, n int, kind entryKind, subtitle string, names ...string) pickRail {
	r := pickRail{title: title}
	for i := range n {
		name := fmt.Sprintf("%s %d", subtitle, i+1)
		if i < len(names) {
			name = names[i]
		}
		r.entries = append(r.entries, railEntry{title: name, kind: kind})
	}
	return r
}
