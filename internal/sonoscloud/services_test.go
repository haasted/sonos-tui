package sonoscloud_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/haasted/sonos-tui/internal/sonoscloud"
)

// Case: the household's registrations, made up in the cloud's shape: a
// service linked twice, a service with no nickname, and an entry with no
// account. Every readable entry comes back, in order; the broken one is
// left out.
func TestRegistrations_ReadsTheLinkedAccounts(t *testing.T) {
	f := newFakeBrowse(t)
	f.registrations = []byte(`[
		{"service-id":"52231","integration-id":"com.apple.sonos-music","account-id":"2","nickname":"Someone","name":"Apple Music"},
		{"service-id":"74247","integration-id":"dk.dr.api.sonos","account-id":"3","nickname":null,"name":"DR LYD"},
		{"service-id":"68615","integration-id":"mobi.mytuner.sonos","account-id":null,"name":"myTuner Radio"},
		{"service-id":"52231","integration-id":"com.apple.sonos-music","account-id":"4","nickname":"Someone else","name":"Apple Music"}
	]`)

	got, err := f.client(t).Registrations(t.Context(), "Sonos_home.cloud")

	require.NoError(t, err)
	assert.Equal(t, "/api/content/v1/households/Sonos_home.cloud/integrations/registrations", f.paths[0])
	assert.Equal(t, []sonoscloud.Registration{
		{Service: 52231, Account: 2, Name: "Apple Music", IntegrationID: "com.apple.sonos-music"},
		{Service: 74247, Account: 3, Name: "DR LYD", IntegrationID: "dk.dr.api.sonos"},
		{Service: 52231, Account: 4, Name: "Apple Music", IntegrationID: "com.apple.sonos-music"},
	}, got)
}

// Case: the cloud answers 410 Gone, as for a household it does not know.
func TestRegistrations_AnUnknownHousehold(t *testing.T) {
	f := newFakeBrowse(t)
	f.gone = true

	_, err := f.client(t).Registrations(t.Context(), "Sonos_home.cloud")

	assert.ErrorIs(t, err, sonoscloud.ErrWrongHousehold)
}
