package sonoscloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// Registration is one of the household's linked accounts on a music service.
// A service can be linked more than once, with another account each time.
type Registration struct {
	Service       int    // the service type the content API's paths take, such as AppleMusic
	Account       int    // the household's account on it, as the paths and sn= take it
	Name          string // as the service names itself, such as "DR LYD"
	IntegrationID string // such as "dk.dr.api.sonos"
}

// wireRegistration is a registration as the content API sends it. The
// nickname, which can hold the owner's name, is not read.
type wireRegistration struct {
	ServiceID     string `json:"service-id"`
	AccountID     string `json:"account-id"`
	Name          string `json:"name"`
	IntegrationID string `json:"integration-id"`
}

// Registrations reads the household's linked accounts on music services, in
// the order the cloud gives them. An entry it cannot read is left out.
func (c *Client) Registrations(ctx context.Context, household string) ([]Registration, error) {
	path := fmt.Sprintf("/api/content/v1/households/%s/integrations/registrations", url.PathEscape(household))
	body, err := c.get(ctx, path, nil)
	var status *StatusError
	if errors.As(err, &status) && status.Status == http.StatusGone {
		return nil, c.wrongHousehold()
	}
	if err != nil {
		return nil, err
	}
	var wire []wireRegistration
	if err := json.Unmarshal(body, &wire); err != nil {
		return nil, fmt.Errorf("sonoscloud: reading the registrations: %w", err)
	}
	var out []Registration
	for _, w := range wire {
		service, serviceErr := strconv.Atoi(w.ServiceID)
		account, accountErr := strconv.Atoi(w.AccountID)
		if serviceErr != nil || accountErr != nil {
			continue
		}
		out = append(out, Registration{Service: service, Account: account, Name: w.Name, IntegrationID: w.IntegrationID})
	}
	return out, nil
}
