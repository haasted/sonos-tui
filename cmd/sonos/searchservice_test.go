package main

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/haasted/sonos-tui/internal/sonoscloud"
	"github.com/haasted/sonos-tui/internal/ui/panes"
)

// Case: Apple Music linked twice, as the reader's household has it. Only its
// first account is kept; the other services stay, in order.
func TestSearchService_OneAccountEach(t *testing.T) {
	got := oneAccountEach(linked())

	assert.Equal(t, []sonoscloud.Registration{linked()[0], linked()[1], linked()[2]}, got)
}

// Case: the services read with a stored choice, with a stored choice no
// longer linked, and with none. The search starts on the stored one, else
// the first in the household's order; no service is preferred.
func TestSearchService_StartsOnTheOneUsedLast(t *testing.T) {
	drFirst := oneAccountEach(linked())[1:]
	for name, tc := range map[string]struct {
		saved int
		want  int
	}{
		"stored":          {68615, 68615},
		"stored, unknown": {11111, 74247},
		"none stored":     {0, 74247},
	} {
		m := deliver(sizedModel(t), servicesReadMsg{services: drFirst, saved: tc.saved})
		assert.Equal(t, tc.want, searchOf(m).service, name)
	}
}

// Case: the search opened before the household's services are known, as on
// a first run. It names no service, says the services are loading, and
// enter says so rather than searching a service it guessed.
func TestSearchService_NoServiceBeforeTheyAreKnown(t *testing.T) {
	cloud := &fakeCloud{signedIn: true}
	m := sizedModel(t)
	m.cloud = cloud
	m = typeSearch(pressKey(m, "s"), "a")

	view := plain(searchOf(m).View().Content)
	assert.Contains(t, view, "Search · /")
	assert.Contains(t, view, servicesLoading)
	_, cmd := pressKeyCmd(m, "enter")
	require.NotNil(t, cmd)
	notice, ok := cmd().(panes.NoticeMsg)
	require.True(t, ok)
	assert.Equal(t, searchNoServiceYet, notice.Text)
	assert.Empty(t, cloud.queries)
}

// Case: tab and shift+tab in the box. The service changes, the title and the
// dots follow, the query stays, and the choice is asked to be stored. At the
// last service, tab lights the edge and changes nothing.
func TestSearchService_TabInTheBoxSwitchesService(t *testing.T) {
	m := typeSearch(servicesShown(t), "b", "o")

	m, cmd := pressKeyCmd(m, "tab")
	s := searchOf(m)
	assert.Equal(t, 74247, s.service)
	assert.Equal(t, "bo", s.query)
	assert.Contains(t, plain(s.View().Content), "Search DR LYD")
	assert.Contains(t, plain(s.View().Content), "○ ● ○")
	require.NotNil(t, cmd)
	assert.Equal(t, searchServiceChosenMsg{service: 74247}, cmd())

	m = pressKey(pressKey(m, "tab"), "tab")
	assert.Equal(t, 68615, searchOf(m).service, "tab went past the last service")
	assert.True(t, searchOf(m).bumping(), "the edge did not light")

	m = pressKey(m, "shift+tab")
	assert.Equal(t, 74247, searchOf(m).service)
}

// Case: a search's results, then tab in the results list. It switches the
// results' type, as before, not the service.
func TestSearchService_TabInTheResultsSwitchesType(t *testing.T) {
	m := searchInOpen(t, servicesShown(t), "bowie")
	kind := searchOf(m).kind

	m = pressKey(m, "tab")

	assert.Equal(t, sonoscloud.AppleMusic, searchOf(m).service)
	assert.NotEqual(t, kind, searchOf(m).kind)
}

// Case: a service the app does not support. The space under the box says so,
// ↓ does not enter it, and enter on a query says searching it is not
// supported, without asking the cloud.
func TestSearchService_AnUnsupportedServiceSaysSo(t *testing.T) {
	cloud := &fakeCloud{signedIn: true, results: sampleResults()}
	m := pressKey(servicesShownWith(t, cloud), "tab")

	assert.Contains(t, plain(searchOf(m).View().Content), fmt.Sprintf(serviceNotSupportedFmt, "DR LYD"))
	assert.False(t, pressKey(m, "down").search.Content.(searchContent).inPage)

	m = typeSearch(m, "p", "1")
	_, cmd := pressKeyCmd(m, "enter")
	require.NotNil(t, cmd)
	notice, ok := cmd().(panes.NoticeMsg)
	require.True(t, ok)
	assert.Equal(t, fmt.Sprintf(searchNotSupportedFmt, "DR LYD"), notice.Text)
	assert.Empty(t, cloud.queries)
}

// Case: a service switched to, stored, and read back as at the next start.
func TestSearchService_TheChoiceIsRemembered(t *testing.T) {
	m := sizedModel(t)
	m.db = openTestStore(t)

	_, cmd := deliverCmd(m, searchServiceChosenMsg{service: 74247})
	require.NotNil(t, cmd)
	cmd()

	assert.Equal(t, 74247, savedService(t.Context(), m.db))
}

// Case: the first speaker to load is of a household the account does not
// hold, as a separate household can be. The services are asked for again
// through another speaker, which the cloud knows, and read.
func TestSearchService_AnUnknownHouseholdTriesTheNextSpeaker(t *testing.T) {
	cloud := &fakeCloud{signedIn: true, registrations: linked()}
	m := searchModel(t, cloud)
	first, _ := m.tabs.Items[0].Content.(speakerModel)
	m, cmd := m.askServices(first.device)
	require.NotNil(t, cmd)
	assert.Nil(t, second(m.askServices(first.device)), "a second read started while one was on its way")

	m, cmd = deliverCmd(m, servicesReadMsg{speaker: first.device.USN, err: sonoscloud.ErrHouseholdUnknown})
	require.NotNil(t, cmd, "no other speaker was tried")
	assert.Len(t, m.servicesAsked, 2)

	m = deliver(m, servicesReadMsg{speaker: m.servicesAsked[1], services: oneAccountEach(linked())})
	assert.True(t, m.servicesKnown)
	assert.Equal(t, sonoscloud.AppleMusic, searchOf(m).service)
}

// Case: the services as kept from the last run, read at startup before the
// cloud answers. The search can switch service at once.
func TestSearchService_KeptServicesAreThereAtOnce(t *testing.T) {
	m := searchModel(t, &fakeCloud{signedIn: true})
	m.db = openTestStore(t)
	storeServices(t.Context(), m.db, oneAccountEach(linked()))()

	m = deliver(m, loadStoredServices(t.Context(), m.db)())
	m = pressKey(pressKey(m, "s"), "tab")

	assert.Equal(t, 74247, searchOf(m).service)
}

// Case: kept services, a switch to DR, then the cloud's answer with a new
// service added. The new list replaces the kept one, the search stays on DR,
// and the new list is kept for the next start. A kept list that comes after
// the cloud's answer is ignored.
func TestSearchService_TheCloudsAnswerReplacesTheKeptOnes(t *testing.T) {
	m := sizedModel(t)
	m.db = openTestStore(t)
	m = deliver(m, servicesReadMsg{stored: true, services: oneAccountEach(linked())})
	content := searchOf(m)
	content.service = 74247
	m.search.Content = content

	fresh := append(oneAccountEach(linked()), sonoscloud.Registration{Service: 77575, Account: 1, Name: "Sonos Radio"})
	m, cmd := deliverCmd(m, servicesReadMsg{speaker: "uuid:A", services: fresh})
	require.NotNil(t, cmd)
	cmd()

	assert.Len(t, searchOf(m).services, 4)
	assert.Equal(t, 74247, searchOf(m).service)
	kept := loadStoredServices(t.Context(), m.db)().(servicesReadMsg)
	assert.Equal(t, fresh, kept.services)

	m = deliver(m, servicesReadMsg{stored: true, services: oneAccountEach(linked())})
	assert.Len(t, searchOf(m).services, 4, "a late kept list replaced the cloud's")
}

// second is the command of a pair, to check it alone.
func second(_ appModel, cmd tea.Cmd) tea.Cmd { return cmd }

// linked is the reader's household's registrations, made up: Apple Music
// twice, DR and myTuner.
func linked() []sonoscloud.Registration {
	return []sonoscloud.Registration{
		{Service: sonoscloud.AppleMusic, Account: 2, Name: "Apple Music"},
		{Service: 74247, Account: 3, Name: "DR LYD"},
		{Service: 68615, Account: 5, Name: "myTuner Radio"},
		{Service: sonoscloud.AppleMusic, Account: 4, Name: "Apple Music"},
	}
}

// servicesShown is the search open, its page read, and the household's
// services known, on Apple Music.
func servicesShown(t *testing.T) appModel {
	t.Helper()
	return servicesShownWith(t, &fakeCloud{signedIn: true, results: sampleResults()})
}

func servicesShownWith(t *testing.T, cloud *fakeCloud) appModel {
	t.Helper()
	m := pageShownWith(t, cloud)
	m = deliver(m, servicesReadMsg{services: oneAccountEach(linked())})
	require.Equal(t, sonoscloud.AppleMusic, searchOf(m).service)
	return m
}
