// The music service the search uses: the household's linked services, read
// at startup, one chosen with tab in the box, and the choice remembered.
package main

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/haasted/sonos-tui/internal/sonos"
	"github.com/haasted/sonos-tui/internal/sonoscloud"
	"github.com/haasted/sonos-tui/internal/store"
	"github.com/haasted/sonos-tui/internal/ui/dots"
)

const (
	resultsNotSupportedFmt = "only searching %s is supported yet"
	servicesLoading        = "Loading your music services…"
	searchNoServiceYet     = "the music services are not read yet"
)

type (
	// servicesReadMsg is the household's linked services, one account each,
	// and the service chosen last, as stored; 0 when none is. speaker is the
	// one whose household was asked.
	servicesReadMsg struct {
		speaker  string
		services []sonoscloud.Registration
		saved    int
		stored   bool // read from the database at startup, not from the cloud
		err      error
	}

	// searchServiceChosenMsg asks for the service switched to to be stored.
	searchServiceChosenMsg struct{ service int }
)

// loadStoredServices reads the services as last read from the cloud, so the
// search can switch service at once; the cloud's answer replaces them later.
func loadStoredServices(ctx context.Context, db *store.Store) tea.Cmd {
	if db == nil {
		return nil
	}
	return func() tea.Msg {
		kept, err := db.MusicServices().List(ctx)
		if err != nil {
			return servicesReadMsg{stored: true, err: err}
		}
		services := make([]sonoscloud.Registration, 0, len(kept))
		for _, k := range kept {
			services = append(services, sonoscloud.Registration{
				Service: k.Service, Account: k.Account, Name: k.Name, IntegrationID: k.IntegrationID,
			})
		}
		return servicesReadMsg{stored: true, services: services, saved: savedService(ctx, db)}
	}
}

// storeServices keeps the services read from the cloud for the next start.
func storeServices(ctx context.Context, db *store.Store, services []sonoscloud.Registration) tea.Cmd {
	if db == nil {
		return nil
	}
	return func() tea.Msg {
		kept := make([]store.MusicService, 0, len(services))
		for _, r := range services {
			kept = append(kept, store.MusicService{
				Service: r.Service, Account: r.Account, Name: r.Name, IntegrationID: r.IntegrationID,
			})
		}
		if err := db.MusicServices().Replace(ctx, kept); err != nil {
			slog.Warn("keeping the household's music services", "err", err)
		}
		return nil
	}
}

// askServices reads the household's linked services through device, once,
// at startup or after signing in. A speaker whose household the account does
// not hold leaves them for the next speaker to try.
func (m appModel) askServices(device *sonos.Device) (appModel, tea.Cmd) {
	switch {
	case m.servicesKnown || m.servicesAsking || m.cloud == nil || device == nil || !m.cloud.SignedIn():
		return m, nil
	case slices.Contains(m.servicesAsked, device.USN):
		return m, nil
	}
	m.servicesAsking = true
	m.servicesAsked = append(slices.Clone(m.servicesAsked), device.USN)
	return m, readServices(m.ctx, m.cloud, m.db, device)
}

// readServices reads device's household's linked services and the stored
// choice, in the background.
func readServices(ctx context.Context, cloud musicCloud, db *store.Store, device *sonos.Device) tea.Cmd {
	usn := device.USN
	return func() tea.Msg {
		household, err := findHousehold(ctx, cloud, device)
		if err != nil {
			return servicesReadMsg{speaker: usn, err: err}
		}
		registrations, err := cloud.Registrations(ctx, household.ID)
		if err != nil {
			return servicesReadMsg{speaker: usn, err: err}
		}
		return servicesReadMsg{speaker: usn, services: oneAccountEach(registrations), saved: savedService(ctx, db)}
	}
}

// oneAccountEach keeps the first account of a service linked more than once,
// which is the one the content API answers with, and warns of the rest.
func oneAccountEach(registrations []sonoscloud.Registration) []sonoscloud.Registration {
	var out []sonoscloud.Registration
	first := map[int]int{} // a service's first account
	for _, r := range registrations {
		if account, seen := first[r.Service]; seen {
			slog.Warn("a music service is linked more than once; only the first account is used",
				"service", r.Service, "name", r.Name, "used", account, "ignored", r.Account)
			continue
		}
		first[r.Service] = r.Account
		out = append(out, r)
	}
	return out
}

// savedService is the service the search used last, or 0 when none is stored.
func savedService(ctx context.Context, db *store.Store) int {
	if db == nil {
		return 0
	}
	value, err := db.Settings().Get(ctx, store.SettingSearchService, "")
	if err != nil {
		slog.Warn("reading the search's service", "err", err)
	}
	service, _ := strconv.Atoi(value)
	return service
}

// applyServicesRead gives the search the household's services, on the one
// used last, else Apple Music, else the first.
func (m appModel) applyServicesRead(msg servicesReadMsg) (tea.Model, tea.Cmd) {
	if msg.stored {
		return m.applyStoredServices(msg)
	}
	m.servicesAsking = false
	if errors.Is(msg.err, sonoscloud.ErrHouseholdUnknown) {
		// A speaker of a household the account does not hold: try another.
		slog.Debug("the account does not hold this speaker's household; trying another", "speaker", msg.speaker)
		for _, item := range m.tabs.Items {
			if speaker, ok := item.Content.(speakerModel); ok {
				if next, cmd := m.askServices(speaker.device); cmd != nil {
					return next, cmd
				}
			}
		}
	}
	if msg.err != nil {
		slog.Warn("reading the household's music services", "err", msg.err)
		return m, nil
	}
	m.servicesKnown = true
	content, ok := m.search.Content.(searchContent)
	if !ok || len(msg.services) == 0 {
		slog.Info("the household has no music services the search can use")
		return m, nil
	}
	m.search.Content = content.withServices(msg.services, msg.saved)
	slog.Info("the household's music services were read", "services", len(msg.services))
	m, page := m.withOpenPage()
	return m, tea.Batch(storeServices(m.ctx, m.db, msg.services), page)
}

// applyStoredServices gives the search the services as last read, unless the
// cloud has answered already.
func (m appModel) applyStoredServices(msg servicesReadMsg) (tea.Model, tea.Cmd) {
	content, ok := m.search.Content.(searchContent)
	switch {
	case msg.err != nil:
		slog.Warn("reading the kept music services", "err", msg.err)
		return m, nil
	case !ok || m.servicesKnown || len(msg.services) == 0:
		return m, nil
	}
	m.search.Content = content.withServices(msg.services, msg.saved)
	return m.withOpenPage()
}

// withServices is the search with services to switch between. It stays on
// the service in use when that is among them; else it takes the one used
// last, else the first.
func (s searchContent) withServices(services []sonoscloud.Registration, saved int) searchContent {
	current := s.service
	s.services, s.service = services, services[0].Service
	for _, want := range []int{current, saved} {
		if want != 0 && s.serviceAt(want) >= 0 {
			s.service = want
			break
		}
	}
	return s
}

// applySearchServiceChosen asks for the browse page of the service switched
// to, and stores the choice in the background.
func (m appModel) applySearchServiceChosen(msg searchServiceChosenMsg) (tea.Model, tea.Cmd) {
	m, page := m.withOpenPage()
	if m.db == nil {
		return m, page
	}
	db, ctx := m.db, m.ctx
	return m, tea.Batch(page, func() tea.Msg {
		if err := db.Settings().Set(ctx, store.SettingSearchService, strconv.Itoa(msg.service)); err != nil {
			slog.Warn("remembering the search's service", "err", err)
		}
		return nil
	})
}

// serviceAt is the index of service in the search's services, or -1.
func (s searchContent) serviceAt(service int) int {
	for i, r := range s.services {
		if r.Service == service {
			return i
		}
	}
	return -1
}

// serviceName is the name of the service the search uses; empty before the
// services are read.
func (s searchContent) serviceName() string {
	if at := s.serviceAt(s.service); at >= 0 {
		return s.services[at].Name
	}
	return ""
}

// supported reports whether the app can open and play what the service in
// use offers: only Apple Music so far. Every service can be searched, and its
// page shown.
func (s searchContent) supported() bool { return s.service == sonoscloud.AppleMusic }

// searchOnly reports a service the app can search but not open or play
// from; false before the services are read.
func (s searchContent) searchOnly() bool { return s.service != 0 && !s.supported() }

// title is the box's name: what it searches, once that is known.
func (s searchContent) title() string {
	if name := s.serviceName(); name != "" {
		return "Search " + name
	}
	return "Search"
}

// switchService moves to the next service in dir, keeping what is typed and
// letting the results of the last one go. At either end it lights that side.
func (s searchContent) switchService(dir int) (searchContent, tea.Cmd) {
	at := s.serviceAt(s.service)
	next := at + dir
	if at < 0 || next < 0 || next >= len(s.services) {
		if dir < 0 {
			s.listView = s.bump(bumpLeft)
		} else {
			s.listView = s.bump(bumpRight)
		}
		return s, nil
	}
	query := s.query
	s = s.cleared()
	s.query, s.filtering, s.inPage = query, true, false
	s.service = s.services[next].Service
	service := s.service
	return s, func() tea.Msg { return searchServiceChosenMsg{service: service} }
}

// serviceDots is one dot per service, the one in use filled; empty with one
// service or none.
func (s searchContent) serviceDots() string {
	return dots.Render(s.serviceAt(s.service), len(s.services),
		dots.Styles{Current: searchHeadingStyle(), Other: groupRuleStyle()})
}
