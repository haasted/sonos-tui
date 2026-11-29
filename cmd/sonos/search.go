package main

import (
	"fmt"
	"image/color"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/haasted/sonos-tui/internal/sonoscloud"
	"github.com/haasted/sonos-tui/internal/ui/panes"
	"github.com/haasted/sonos-tui/internal/ui/theme"
)

// searchTypes is the order of the type row, and of tab and → through it.
// Playlists are left out: the search has never sent one.
var searchTypes = []sonoscloud.ResultType{
	sonoscloud.TypeArtist, sonoscloud.TypeAlbum, sonoscloud.TypeTrack, sonoscloud.TypeProgram,
}

// searchTypeNames is what the type row calls each type it knows. Another
// type is called by its own name.
var searchTypeNames = map[sonoscloud.ResultType]string{
	sonoscloud.TypeArtist:  "Artists",
	sonoscloud.TypeAlbum:   "Albums",
	sonoscloud.TypeTrack:   "Tracks",
	sonoscloud.TypeProgram: "Stations",
	"STREAM":               "Live radio",
	"CONTAINER":            "Folders",
	"PODCAST":              "Podcasts",
}

const (
	searchTypeGap    = "   "
	searchBoxRows    = 1 // the search box, above the list's own heading
	searchAskText    = "Type what to look for, then press enter."
	searchRunningFmt = "Searching for “%s”…"
	searchNothingFmt = "Nothing found for “%s”."
)

// searchAskMsg asks the application to run a search for query.
type searchAskMsg struct{ query string }

// searchMarkMsg asks for a result to be marked as a favourite.
type searchMarkMsg struct{ result sonoscloud.Result }

// searchActionMsg asks for a result to start on the speaker in view. from is
// set for enter on an album's track: the album then plays from that track.
type searchActionMsg struct {
	result sonoscloud.Result
	action startAction
	from   *albumStart
}

var _ listContent = searchContent{}

// searchContent is the search modal: a box for the query, a row of the result
// types, and the results of the type in view, or an artist or album stepped
// into from them. At the results, listView's filtering flag says the query box
// has the keys; inside a level it is the filter over its rows, as in the lists.
type searchContent struct {
	listView[sonoscloud.Result]

	query   string                                        // what the box holds
	asked   string                                        // the query the results are for
	byType  map[sonoscloud.ResultType][]sonoscloud.Result // the results, by type
	kind    sonoscloud.ResultType                         // the type in view; empty with no results
	running bool                                          // a search is on its way
	problem string                                        // why there are no results, said in the body
	guess   sonoscloud.ResultType                         // the type the local model guessed for the search running; empty without one

	levels       []browseLevel[sonoscloud.Result] // what was stepped into, the last on top; none at the results
	opening      bool                             // the level on top waits for what it holds
	levelProblem string                           // why the level on top has nothing to show
	levelAlbum   sonoscloud.Album                 // the album on top, as read so far
	loadingMore  bool                             // the rest of the album on top is on its way

	pages   map[int]servicePage // each service's browse page, shown while there are no results
	pageFor string              // the speaker (USN) the pages were read for
	inPage  bool                // the page has the keys, not the box

	services []sonoscloud.Registration       // the household's linked services, one account each; none before they are read
	service  int                             // the service the search uses; 0 before the services are read
	seen     map[int][]sonoscloud.ResultType // each other service's result types, in the order its searches gave them
}

var (
	_ listContent      = searchContent{}
	_ panes.EscClaimer = searchContent{}
)

func (searchContent) Init() tea.Cmd { return nil }

// Update types into the box while it has the keys, and otherwise moves
// through the list, steps into an artist and back, switches type, and acts
// on the result under the cursor.
func (s searchContent) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		var delta int
		if s.listView, delta = s.wheelStep(msg); delta != 0 {
			s.filtering = false
			s.listView = s.wheelMove(delta)
		}
		return s, nil
	case listClickMsg:
		msg.line -= searchBoxRows
		s.listView, _, _, _ = s.click(msg.line, msg.at)
		return s, nil
	case tea.KeyMsg:
		key := msg.String()
		switch {
		case s.inPage && s.showsPage():
			return s.pageKey(msg)
		case s.filtering && len(s.levels) == 0:
			return s.boxKey(msg)
		// tab and shift+tab type nothing, so they switch type with the filter
		// box open, as in the favourites.
		case s.filtering && key != "tab" && key != "shift+tab":
			s.listView = s.filterKey(levelFilter, key)
			return s, nil
		}
		return s.listKey(msg)
	}
	return s, nil
}

// boxKey is one key while the box has the keys. Every key that types text is
// text here, q and ? too. esc on an empty box does not get here: it closes
// the search.
func (s searchContent) boxKey(msg tea.KeyMsg) (searchContent, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc", "ctrl+u":
		s = s.cleared()
	case "tab":
		return s.switchService(1)
	case "shift+tab":
		return s.switchService(-1)
	case "enter":
		query := strings.TrimSpace(s.query)
		if query == "" {
			return s, nil
		}
		if s.service == 0 {
			return s, notify(panes.NoticeInfo, searchNoServiceYet)
		}
		s.filtering = false
		return s, func() tea.Msg { return searchAskMsg{query: query} }
	case "down":
		if s.showsPage() && s.page().state == pageReady {
			s.inPage, s.filtering = true, false
			return s, nil
		}
		s.filtering = len(s.items) == 0
	case "backspace":
		if runes := []rune(s.query); len(runes) > 0 {
			s.query = string(runes[:len(runes)-1])
		}
		if s.query == "" {
			s = s.cleared()
		}
	case "space":
		s.query += " "
	default:
		if text := msg.Key().Text; text != "" {
			s.query += text
		}
	}
	return s, nil
}

// listKey is one key while the list has the keys.
func (s searchContent) listKey(msg tea.KeyMsg) (searchContent, tea.Cmd) {
	if list, moved := s.navigate(msg.String()); moved {
		s.listView = list
		return s, nil
	}
	switch msg.String() {
	case "enter", "shift+enter", "n", "N", "a", "right", "l":
		if s.searchOnly() && s.onResult() {
			return s, notify(panes.NoticeInfo, fmt.Sprintf(resultsNotSupportedFmt, s.serviceName()))
		}
	}
	switch msg.String() {
	// Inside an artist, tab leaves it first, then switches type.
	case "tab":
		s = s.leaveAll().switchKind(1)
	case "shift+tab":
		s = s.leaveAll().switchKind(-1)
	case "right", "l":
		return s.open()
	case "left", "h":
		s = s.back()
	case "/":
		if len(s.levels) > 0 {
			s.listView = s.openFilter(levelFilter)
		} else {
			s.filtering = true
		}
	case "esc":
		switch {
		case s.listView.ClaimsEsc():
			s.listView = s.closeFilter(levelFilter)
		case len(s.levels) == 0:
			s = s.cleared() // the results go and the browse page comes back
			s.filtering = true
		default:
			s = s.back()
		}
	case "enter":
		switch {
		case s.onBackRow():
			return s.back(), nil
		case s.cursor < len(s.items) && s.items[s.cursor].Type == rowMore:
			return s.loadMore()
		// An artist cannot be played, so enter does what the reader most
		// likely wants of it: it opens it, as → does.
		case s.cursor < len(s.items) && s.items[s.cursor].Type == sonoscloud.TypeArtist:
			return s.open()
		}
		return s, s.ask(startPlay)
	case "shift+enter":
		return s, s.ask(startPlayShuffled)
	case "n":
		return s, s.ask(startPlayNext)
	case "N":
		return s, s.ask(startAddToQueue)
	case "a":
		return s, s.mark()
	}
	return s, nil
}

// searching shows that a search for query is on its way. The results of the
// last one go, so they are not taken for the new one's.
func (s searchContent) searching(query string) searchContent {
	s = s.leaveAll()
	s.running, s.problem, s.asked, s.guess = true, "", query, ""
	s.byType, s.kind = nil, ""
	return s.show()
}

// failed says why a search has no results.
func (s searchContent) failed(problem string) searchContent {
	s = s.leaveAll()
	s.running, s.problem = false, problem
	s.byType, s.kind = nil, ""
	return s.show()
}

// found shows a search's results, on the first type that has any. On Apple
// Music a type the row does not name is left out; on another service each
// type is kept, and added to the row.
func (s searchContent) found(query string, results sonoscloud.SearchResults) searchContent {
	s = s.leaveAll()
	s.running, s.problem, s.asked = false, "", query
	s.byType, s.kind = map[sonoscloud.ResultType][]sonoscloud.Result{}, ""
	for _, group := range results.Groups {
		for _, r := range group.Results {
			if slices.Contains(searchTypes, r.Type) || s.searchOnly() {
				s.byType[r.Type] = append(s.byType[r.Type], r)
				s = s.withSeen(r.Type)
			}
		}
	}
	// The local model's guess, when it came in time and its type has
	// results; otherwise the first type that has any.
	if len(s.byType[s.guess]) > 0 {
		s.kind = s.guess
		return s.show()
	}
	for _, kind := range s.types() {
		if len(s.byType[kind]) > 0 {
			s.kind = kind
			break
		}
	}
	return s.show()
}

// types are the type row's types: Apple Music's fixed ones, also before the
// services are read, or the ones the other service's searches have given so
// far, so the row stays put.
func (s searchContent) types() []sonoscloud.ResultType {
	if !s.searchOnly() {
		return searchTypes
	}
	return s.seen[s.service]
}

// withSeen adds kind to the service's types, unless it is there. The map is
// copied, so an earlier copy of the search keeps its own.
func (s searchContent) withSeen(kind sonoscloud.ResultType) searchContent {
	if !s.searchOnly() || slices.Contains(s.seen[s.service], kind) {
		return s
	}
	seen := maps.Clone(s.seen)
	if seen == nil {
		seen = map[int][]sonoscloud.ResultType{}
	}
	seen[s.service] = append(slices.Clone(seen[s.service]), kind)
	s.seen = seen
	return s
}

// switchKind moves to the next type with results in the direction given,
// passing over the empty ones. At either end it lights that side of the box.
func (s searchContent) switchKind(dir int) searchContent {
	types := s.types()
	at := slices.Index(types, s.kind)
	for i := at + dir; at >= 0 && i >= 0 && i < len(types); i += dir {
		if len(s.byType[types[i]]) > 0 {
			s.kind = types[i]
			return s.show()
		}
	}
	if dir < 0 {
		s.listView = s.bump(bumpLeft)
	} else {
		s.listView = s.bump(bumpRight)
	}
	return s
}

// show puts the results of the type in view on the list, with the cursor at
// the top.
func (s searchContent) show() searchContent {
	s.items, s.cursor, s.offset = s.byType[s.kind], 0, 0
	return s
}

// animating reports the arrows breathing while the list overflows, and a
// bumped edge cooling.
func (s searchContent) animating() bool { return s.overflows() || s.bumping() }

// HoldsHint holds the hint back while there are no rows for its keys.
func (s searchContent) HoldsHint() bool { return s.note() != "" }

func (s searchContent) resized(rows, width int) tea.Model {
	s.rows, s.width = rows-searchBoxRows, width
	return s.pagesResized()
}

func (s searchContent) View() tea.View {
	if s.showsPage() {
		return tea.NewView(s.boxLine() + "\n" + s.pageView())
	}
	first, second := s.columns(s.shownName, s.shownDetail)
	list := s.render(s.typeRow(), s.note(), func(index int, r sonoscloud.Result, arrow string) string {
		if isHeading(r) {
			return s.drawHeading(r.Name, [2]int{first, second}, arrow)
		}
		// The back row and the row that loads the rest are drawn quiet, as an
		// unavailable result is: they are not entries.
		style := queueRowStyle()
		if unavailable(r) || r.Type == rowBack || r.Type == rowMore {
			style = style.Foreground(themedGoingColor())
		}
		hideCursor := s.filtering && len(s.levels) == 0 // the query box has the keys
		return s.drawRow(index, s.shownName(r), s.shownDetail(r), [2]int{first, second}, style, arrow, hideCursor)
	})
	return tea.NewView(s.boxLine() + "\n" + list)
}

// ask is the command a key sends for the result under the cursor, or nil when
// the list has none.
// On an album's track, enter plays the album from it and shift+enter the
// album shuffled; n and N take the track alone.
func (s searchContent) ask(action startAction) tea.Cmd {
	if !s.onResult() {
		return nil
	}
	msg := searchActionMsg{result: s.items[s.cursor], action: action}
	if s.openedType() == sonoscloud.TypeAlbum {
		album := s.levels[len(s.levels)-1].item
		switch action {
		case startPlay:
			msg.from = &albumStart{album: album, position: s.trackPosition(msg.result)}
		case startPlayShuffled:
			msg.result = album
		}
	}
	return func() tea.Msg { return msg }
}

// mark is the command a asks for the result under the cursor, or nil when the
// list has none.
func (s searchContent) mark() tea.Cmd {
	if !s.onResult() {
		return nil
	}
	r := s.items[s.cursor]
	return func() tea.Msg { return searchMarkMsg{result: r} }
}

// onResult reports the cursor on a result, not on the back row or a heading.
func (s searchContent) onResult() bool {
	if s.cursor >= len(s.items) {
		return false
	}
	t := s.items[s.cursor].Type
	return t != rowBack && t != rowHeading && t != rowMore
}

// unavailable reports a result the service says cannot be played, such as one
// not offered in the account's country. An artist is never playable as such,
// so it is not one.
func unavailable(r sonoscloud.Result) bool {
	switch r.Type {
	case sonoscloud.TypeArtist, rowBack, rowHeading, rowMore:
		return false
	}
	return !r.Playable
}

// boxLine is the line above the list: the modal's name and the query. While
// the box has the keys, / is its prompt, as in the filter box.
func (s searchContent) boxLine() string {
	if len(s.levels) > 0 {
		return s.levelLine()
	}
	parts := []headingPart{{text: s.title(), style: searchHeadingStyle()}}
	switch {
	case s.filtering:
		parts = append(parts,
			headingPart{text: headingSeparator, style: searchHeadingStyle()},
			headingPart{text: "/", style: queueFilterPromptStyle()},
			headingPart{text: s.query, style: searchHeadingStyle()})
	case s.query != "":
		parts = append(parts, headingPart{text: headingSeparator + s.query, style: searchHeadingStyle(), shrink: true})
	}
	// The services' dots sit at the right end, so they stay put as the
	// query grows and the service's name changes.
	marks := s.serviceDots()
	width := s.width
	if marks != "" {
		width -= lipgloss.Width(marks) + 1
	}
	var b strings.Builder
	for _, part := range fitHeading(parts, width) {
		b.WriteString(part.style.Render(part.text))
	}
	if marks == "" {
		return b.String()
	}
	return b.String() + strings.Repeat(" ", max(s.width-lipgloss.Width(b.String())-lipgloss.Width(marks), 1)) + marks
}

// levelLine is the line above the list inside an artist: its name, and the
// filter over its albums, as the favourites draw theirs.
func (s searchContent) levelLine() string {
	parts := []headingPart{{text: s.levels[len(s.levels)-1].name, style: searchHeadingStyle()}}
	if s.filtering || s.filter != "" {
		parts = append(parts,
			headingPart{text: headingSeparator, style: searchHeadingStyle()},
			headingPart{text: "/", style: queueFilterPromptStyle()},
			headingPart{text: s.filter, style: searchHeadingStyle()})
	} else if shown := len(s.levelAlbum.Tracks); s.levelAlbum.Total > shown && shown > 0 {
		// A long album is cut off, and says so.
		parts = append(parts, headingPart{
			text: fmt.Sprintf("%s%d of %d", headingSeparator, shown, s.levelAlbum.Total), style: searchHeadingStyle(),
		})
	}
	var b strings.Builder
	for _, part := range fitHeading(parts, s.width) {
		b.WriteString(part.style.Render(part.text))
	}
	return b.String()
}

// typeRow names every type with how many results it has, the one in view
// lit and the empty ones subdued, so the row stays put from one search to the
// next. Too narrow for all of them, it shows the one in view between ‹ and ›.
func (s searchContent) typeRow() []headingPart {
	types := s.types()
	if len(types) == 0 {
		return nil
	}
	var parts []headingPart
	for i, kind := range types {
		if i > 0 {
			parts = append(parts, headingPart{text: searchTypeGap})
		}
		parts = append(parts, headingPart{text: s.typeLabel(kind), style: s.typeStyle(kind)})
	}
	if headingWidth(parts) <= s.width || s.kind == "" {
		return fitHeading(parts, s.width)
	}

	at := max(slices.Index(types, s.kind), 0)
	return fitHeading([]headingPart{
		{text: "‹", style: favouritesArrowStyle(at > 0)},
		{text: " " + s.typeLabel(s.kind) + " ", style: s.typeStyle(s.kind)},
		{text: "›", style: favouritesArrowStyle(at < len(types)-1)},
	}, s.width)
}

// typeLabel is a type's name, and its count once there are results.
func (s searchContent) typeLabel(kind sonoscloud.ResultType) string {
	if s.byType == nil {
		return typeName(kind)
	}
	return fmt.Sprintf("%s %d", typeName(kind), len(s.byType[kind]))
}

// typeName is what the type row calls kind: its own name for a type it does
// not know, such as "Episodes" for EPISODE.
func typeName(kind sonoscloud.ResultType) string {
	if name, ok := searchTypeNames[kind]; ok {
		return name
	}
	if kind == "" {
		return ""
	}
	return string(kind[:1]) + strings.ToLower(string(kind[1:])) + "s"
}

func (s searchContent) typeStyle(kind sonoscloud.ResultType) lipgloss.Style {
	switch {
	case kind == s.kind:
		return searchKindStyle()
	case len(s.byType[kind]) == 0:
		return lipgloss.NewStyle().Foreground(themedArrowRest())
	default:
		return searchHeadingStyle().Bold(false)
	}
}

// note is the whole body when there are no rows to draw, and empty otherwise.
func (s searchContent) note() string {
	switch {
	case len(s.levels) > 0:
		return s.levelNote()
	case s.running:
		return fmt.Sprintf(searchRunningFmt, s.asked)
	case s.problem != "":
		return s.problem
	case s.byType == nil:
		return searchAskText
	case s.kind == "":
		return fmt.Sprintf(searchNothingFmt, s.asked)
	default:
		return ""
	}
}

// resultDetail is a result's second column: a track's artist and album, an
// album's artist and year, a station's summary.
func resultDetail(r sonoscloud.Result) string {
	artist := artistNames(r)

	switch r.Type {
	case sonoscloud.TypeTrack:
		if r.Album != nil && r.Album.Name != "" {
			return joinDetail(artist, r.Album.Name)
		}
		return artist
	case sonoscloud.TypeAlbum:
		_, year, _ := r.GenreYear()
		return joinDetail(artist, year)
	default:
		return r.Summary
	}
}

// joinDetail joins the parts of a second column that are there.
func joinDetail(parts ...string) string {
	var there []string
	for _, part := range parts {
		if part != "" {
			there = append(there, part)
		}
	}
	return strings.Join(there, headingSeparator)
}

// searchBorderColor is teal, so the search is easy to tell from the queue's
// amber and the favourites' rose.
func searchBorderColor() color.Color {
	return theme.LightDark(lipgloss.Color("#0F766E"), lipgloss.Color("#2DD4BF"))
}

func searchHeadingStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Foreground(searchBorderColor())
}

// searchKindStyle draws the type in view in the border's teal taken nearly to
// white, or to its deepest on a light ground, as the favourites draw theirs.
func searchKindStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Underline(true).
		Foreground(theme.LightDark(lipgloss.Color("#134E4A"), lipgloss.Color("#CCFBF1")))
}
