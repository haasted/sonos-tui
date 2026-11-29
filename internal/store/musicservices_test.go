package store

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Case: nothing stored yet. The list is empty, not an error.
func TestMusicServices_NoneStored(t *testing.T) {
	got, err := openTemp(t).MusicServices().List(t.Context())

	require.NoError(t, err)
	assert.Empty(t, got)
}

// Case: services stored, then stored again with one gone and one new. The
// second set replaces the first, in its own order.
func TestMusicServices_ReplaceKeepsTheOrder(t *testing.T) {
	services := openTemp(t).MusicServices()
	require.NoError(t, services.Replace(t.Context(), []MusicService{
		{Service: 52231, Account: 2, Name: "Apple Music", IntegrationID: "com.apple.sonos-music"},
		{Service: 74247, Account: 3, Name: "DR LYD", IntegrationID: "dk.dr.api.sonos"},
	}))
	second := []MusicService{
		{Service: 77575, Account: 1, Name: "Sonos Radio", IntegrationID: "radio.sonos.sali"},
		{Service: 52231, Account: 2, Name: "Apple Music", IntegrationID: "com.apple.sonos-music"},
	}

	require.NoError(t, services.Replace(t.Context(), second))
	got, err := services.List(t.Context())

	require.NoError(t, err)
	assert.Equal(t, second, got)
}
