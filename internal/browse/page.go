// Package browse holds a music service's browse page as the renderers see
// it: its sections and their entries. It keeps the facts the content API
// gives about each, so a renderer can decide from them or ignore them, and
// nothing of the API's JSON shape.
package browse

// SectionKind is how the API says a section is laid out. A kind not listed
// here is kept as sent, so a renderer can still draw it in some way.
type SectionKind string

const (
	SectionStack SectionKind = "SECTION_STACK" // a menu of folders, such as a library
	SectionRail  SectionKind = "SECTION_RAIL"  // a row of picks, with a link to all of them
)

// EntryKind is what the API says an entry is. A kind not listed is kept as
// sent.
type EntryKind string

const (
	EntryFolder   EntryKind = "ITEM_AUDIO" // a container to open
	EntryPlaylist EntryKind = "ITEM_PLAYLIST"
	EntryAlbum    EntryKind = "ITEM_ALBUM"
	EntryStation  EntryKind = "ITEM_STATION" // live radio or a station of tracks
	EntryArtist   EntryKind = "ITEM_PERSON"
	EntryTrack    EntryKind = "ITEM_TRACK"
)

// Service is the music service a page belongs to.
type Service struct {
	ID   string // the service id in the content API's paths, such as "52231"
	Name string // as the service names itself, such as "Apple Music"
	Slug string
}

// Ref names an object in a service, as a request to play or open it needs.
type Ref struct {
	Service string
	Account string
	Object  string
}

// Page is a service's browse page: its title and its sections, in order.
type Page struct {
	Service  Service
	Title    string
	Sections []Section
}

// Section is one part of a page. Size and Subtype are the API's own words
// ("LARGE", "SUBTYPE_CARD"), kept for a renderer to use or not.
type Section struct {
	ID      string
	Title   string // may be empty, as on a page with one section
	Kind    SectionKind
	Size    string
	Subtype string
	More    string // where all of the section's entries are; empty when nowhere
	Entries []Entry
}

// Entry is one thing in a section: something to open, to play, or both.
type Entry struct {
	Ref      Ref
	Kind     EntryKind
	Title    string
	Subtitle string
	Playable bool   // the API offers to play it as it is
	Opens    string // where its own page is; empty when it has none
}

// HasMore reports whether the section links to more entries than it holds.
func (s Section) HasMore() bool { return s.More != "" }

// CanOpen reports whether the entry has a page of its own to browse.
func (e Entry) CanOpen() bool { return e.Opens != "" }

// SectionsOf is the page's sections of one kind, in order.
func (p Page) SectionsOf(kind SectionKind) []Section {
	var out []Section
	for _, s := range p.Sections {
		if s.Kind == kind {
			out = append(out, s)
		}
	}
	return out
}
