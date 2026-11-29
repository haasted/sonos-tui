package browsepage_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/haasted/sonos-tui/internal/browse"
	"github.com/haasted/sonos-tui/internal/ui/browsepage"
)

// Case: a stack, a rail, and a kind the API may add later. The rail is a
// rail; the stack and the unknown kind are grids.
func TestGeneric_ChoosesFromTheSectionKind(t *testing.T) {
	assert.Equal(t, browsepage.LayoutGrid, browsepage.Generic(browse.Section{Kind: browse.SectionStack}))
	assert.Equal(t, browsepage.LayoutRail, browsepage.Generic(browse.Section{Kind: browse.SectionRail}))
	assert.Equal(t, browsepage.LayoutGrid, browsepage.Generic(browse.Section{Kind: "SECTION_GRID"}))
}

// Case: enter on a folder, a playlist and a station. The folder and the
// playlist ask to open, as both have a page; the station asks to play.
func TestPage_EnterAsksToOpenOrPlay(t *testing.T) {
	p := page(t)

	assert.Equal(t, browsepage.OpenMsg{Entry: madeUp().Sections[0].Entries[0]}, enter(p))

	p = press(p, "down", "down")
	assert.IsType(t, browsepage.OpenMsg{}, enter(p), "the first playlist")

	p = press(p, "down", "down", "down", "down")
	assert.Equal(t, browsepage.PlayMsg{Entry: madeUp().Sections[2].Entries[0]}, enter(p))
}

// Case: the rail's "view all", at its end, past its last entry. Enter asks
// for all of the rail's section.
func TestPage_ViewAllAsksForTheWholeSection(t *testing.T) {
	p := press(page(t), "down", "down", "right", "right", "down", "down")

	assert.Equal(t, browsepage.ViewAllMsg{Section: madeUp().Sections[1]}, enter(p))
	assert.Contains(t, p.View(), "View all →")
}

// Case: down through every section and up again. The cursor goes from the
// stack into the rail and on, and back, without being lost.
func TestPage_TheCursorMovesThroughTheSections(t *testing.T) {
	p := press(page(t), "down", "down", "down", "down", "down", "down", "down", "down")
	assert.IsType(t, browsepage.PlayMsg{}, enter(p), "the stations rail")

	p = press(p, "up", "up", "up", "up", "up", "up", "up", "up")
	assert.Equal(t, browsepage.OpenMsg{Entry: madeUp().Sections[0].Entries[0]}, enter(p))
}

// Case: a box shorter than the page. Moving down scrolls only once the
// cursor would leave the box, and the cursor's line is always in view.
func TestPage_ScrollsToKeepTheCursorInView(t *testing.T) {
	p := page(t).SetSize(60, 6)
	first := p.View()

	p = press(p, "down")
	assert.Equal(t, strings.Count(first, "\n"), strings.Count(p.View(), "\n"))
	assert.Contains(t, p.View(), "Library", "the view moved before it needed to")

	p = press(p, "down", "down", "down", "down", "down")
	assert.Contains(t, p.View(), "▶", "the cursor left the view")
	assert.NotContains(t, p.View(), "Library", "the view did not follow the cursor")
}

// Case: a section with no entries. It is not drawn, and the cursor never
// lands in it.
func TestPage_AnEmptySectionIsLeftOut(t *testing.T) {
	src := madeUp()
	src.Sections = append([]browse.Section{{Title: "Empty", Kind: browse.SectionRail}}, src.Sections...)
	p := browsepage.New(src, browsepage.Styles{}).SetSize(60, 40)

	assert.NotContains(t, p.View(), "Empty")
	assert.Equal(t, browsepage.OpenMsg{Entry: src.Sections[1].Entries[0]}, enter(p))
}

// Case: up from the first section's top leaves the page; up from lower down,
// and every other key, does not.
func TestPage_LeavesUpFromTheTop(t *testing.T) {
	up := tea.KeyPressMsg{Code: tea.KeyUp}

	assert.True(t, page(t).Leaves(up))
	assert.False(t, press(page(t), "down").Leaves(up))
	assert.False(t, page(t).Leaves(tea.KeyPressMsg{Code: tea.KeyDown}))
}

// Case: the entry under the cursor, and "view all", which is not an entry.
func TestPage_Selected(t *testing.T) {
	e, ok := page(t).Selected()
	assert.True(t, ok)
	assert.Equal(t, "Artists", e.Title)

	_, ok = press(page(t), "down", "down", "right", "right", "down", "down").Selected()
	assert.False(t, ok, "view all is not an entry")
}

// Case: the page without the keys. It draws no cursor and no dots.
func TestPage_WithoutFocusNoCursorShows(t *testing.T) {
	assert.Contains(t, page(t).View(), "▶")
	assert.NotContains(t, page(t).Focus(false).View(), "▶")
}

// Case: a box shorter than the page, at its top, then scrolled down. ↓
// shows while more is below, ↑ once more is above; a page that fits shows
// neither.
func TestPage_ArrowsSayThereIsMore(t *testing.T) {
	p := page(t).SetSize(60, 6)
	lines := strings.Split(p.View(), "\n")
	assert.NotContains(t, lines[0], "↑")
	assert.True(t, strings.HasSuffix(lines[len(lines)-1], "↓"))

	p = press(p, "down", "down", "down", "down", "down", "down", "down")
	assert.True(t, strings.HasSuffix(strings.Split(p.View(), "\n")[0], "↑"))

	assert.NotContains(t, page(t).View(), "↓")
	assert.NotContains(t, page(t).View(), "↑")
}

// madeUp is a page with a library stack of two rows, a rail of ten
// playlists with a link to all, and a rail of stations.
func madeUp() browse.Page {
	library := browse.Section{Title: "Library", Kind: browse.SectionStack}
	for _, t := range []string{"Artists", "Albums", "Songs", "Playlists"} {
		library.Entries = append(library.Entries, browse.Entry{Kind: browse.EntryFolder, Title: t, Opens: "c/" + t})
	}
	picks := browse.Section{Title: "Picks", Kind: browse.SectionRail, More: "c/picks"}
	for i := range 10 {
		picks.Entries = append(picks.Entries, browse.Entry{
			Kind: browse.EntryPlaylist, Title: fmt.Sprintf("Playlist %d", i+1), Playable: true, Opens: fmt.Sprintf("p/%d", i),
		})
	}
	stations := browse.Section{Title: "Stations", Kind: browse.SectionRail}
	for i := range 3 {
		stations.Entries = append(stations.Entries, browse.Entry{
			Kind: browse.EntryStation, Title: fmt.Sprintf("Station %d", i+1), Playable: true,
		})
	}
	return browse.Page{Title: "A Service", Sections: []browse.Section{library, picks, stations}}
}

func page(t *testing.T) browsepage.Page {
	t.Helper()
	p := browsepage.New(madeUp(), browsepage.Styles{}).SetSize(60, 40)
	require.NotEmpty(t, p.View())
	return p
}

func press(p browsepage.Page, keys ...string) browsepage.Page {
	codes := map[string]rune{"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight}
	for _, k := range keys {
		p, _ = p.Update(tea.KeyPressMsg{Code: codes[k]})
	}
	return p
}

// enter is the message enter asks for, or nil.
func enter(p browsepage.Page) tea.Msg {
	_, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		return nil
	}
	return cmd()
}
