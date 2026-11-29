package sonoscloud

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/haasted/sonos-tui/internal/browse"
)

// rootPath is a service's root page, under the household's account on it.
const rootPath = "containers/root/browse"

// rootQuery is the query the web app sends for a service's root page.
var rootQuery = url.Values{"muse2": {"true"}, "defaults": {"undefined"}}

type (
	// wireRootPage is a service's root page as the content API sends it.
	wireRootPage struct {
		Title        string `json:"title"`
		ProviderInfo struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Slug string `json:"slug"`
		} `json:"providerInfo"`
		Resource wireResource `json:"resource"`
		Sections struct {
			Items []wireSection `json:"items"`
		} `json:"sections"`
	}

	// wireSection is one section of a root page.
	wireSection struct {
		ID      string          `json:"id"`
		Type    string          `json:"type"`
		Title   string          `json:"title"`
		Size    string          `json:"size"`
		Subtype string          `json:"subtype"`
		Href    string          `json:"href"`
		Items   []wireRootEntry `json:"items"`
	}

	// wireRootEntry is one entry of a section. Its ids are escaped once.
	wireRootEntry struct {
		Type     string       `json:"type"`
		Title    string       `json:"title"`
		Subtitle string       `json:"subtitle"`
		Href     string       `json:"href"`
		Actions  []string     `json:"actions"`
		Resource wireResource `json:"resource"`
	}
)

// BrowseRoot reads a service's root browse page, such as Apple Music's, as
// the web app asks for it. The request names the household's account on the
// service as last seen, and the answer's account is kept for the next one.
func (c *Client) BrowseRoot(ctx context.Context, household string, service int) (browse.Page, error) {
	var wire wireRootPage
	if err := c.getPage(ctx, household, service, rootPath, rootQuery, &wire); err != nil {
		return browse.Page{}, err
	}
	c.learnAccount(service, wire.Resource.ID.AccountID)
	return wire.page(), nil
}

// page is the root page as the renderers see it.
func (w wireRootPage) page() browse.Page {
	p := browse.Page{
		Service: browse.Service{ID: w.ProviderInfo.ID, Name: w.ProviderInfo.Name, Slug: w.ProviderInfo.Slug},
		Title:   w.Title,
	}
	for _, s := range w.Sections.Items {
		section := browse.Section{
			ID: s.ID, Title: s.Title, Kind: browse.SectionKind(s.Type),
			Size: s.Size, Subtype: s.Subtype, More: linkPath(s.Href),
		}
		for _, e := range s.Items {
			section.Entries = append(section.Entries, e.entry())
		}
		p.Sections = append(p.Sections, section)
	}
	return p
}

func (e wireRootEntry) entry() browse.Entry {
	id := unescapedID(e.Resource.ID)
	return browse.Entry{
		Ref:  browse.Ref{Service: id.ServiceID, Account: id.AccountID, Object: id.ObjectID},
		Kind: browse.EntryKind(e.Type), Title: e.Title, Subtitle: e.Subtitle,
		Playable: slices.Contains(e.Actions, "ACTION_PLAY"), Opens: linkPath(e.Href),
	}
}

// linkPath is an href's path under the household's account on its service,
// as it is escaped there, such as "containers/libraryfolder%3Af.1/browse".
// The host and the query go: a request to follow it builds its own query.
func linkPath(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	_, rest, ok := strings.Cut(u.EscapedPath(), "/accounts/")
	if !ok {
		return ""
	}
	_, path, ok := strings.Cut(rest, "/")
	if !ok {
		return ""
	}
	return path
}
