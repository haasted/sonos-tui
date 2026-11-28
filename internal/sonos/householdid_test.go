package sonos_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Case: a speaker's answer, as captured from a real one. The id is read
// from DeviceProperties, not from /MediaRenderer.
func TestHouseholdID_ReadsItFromASpeaker(t *testing.T) {
	var path, body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		path, body = r.URL.Path, string(raw)
		io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">`+
			`<s:Body><u:GetHouseholdIDResponse xmlns:u="urn:schemas-upnp-org:service:DeviceProperties:1">`+
			`<CurrentHouseholdID>Sonos_abcdefghijklmnopqrstuvwxyz</CurrentHouseholdID>`+
			`</u:GetHouseholdIDResponse></s:Body></s:Envelope>`)
	}))
	defer server.Close()

	id, err := clientFor(server).GetHouseholdID(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "Sonos_abcdefghijklmnopqrstuvwxyz", id)
	assert.Equal(t, "/DeviceProperties/Control", path)
	assert.Contains(t, body, "u:GetHouseholdID")
}

// Case: a device keeps its first answer, so later calls do not ask the
// speaker again.
func TestDeviceHouseholdID_KeepsTheFirstAnswer(t *testing.T) {
	var asked atomic.Int32
	server := householdIDServer(t, func() bool { asked.Add(1); return true })
	defer server.Close()
	d := newTestDevice(t, server)

	first, err := d.HouseholdID(context.Background())
	require.NoError(t, err)
	second, err := d.HouseholdID(context.Background())
	require.NoError(t, err)

	assert.Equal(t, "Sonos_abcdefghijklmnopqrstuvwxyz", first)
	assert.Equal(t, first, second)
	assert.Equal(t, int32(1), asked.Load())
}

// Case: a failed read is not kept, so the next call asks the speaker again.
func TestDeviceHouseholdID_DoesNotKeepAFailure(t *testing.T) {
	var asked atomic.Int32
	server := householdIDServer(t, func() bool { return asked.Add(1) > 1 })
	defer server.Close()
	d := newTestDevice(t, server)

	_, err := d.HouseholdID(context.Background())
	require.Error(t, err)
	id, err := d.HouseholdID(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "Sonos_abcdefghijklmnopqrstuvwxyz", id)
	assert.Equal(t, int32(2), asked.Load())
}

// Case: calls at the same time all get the id. Run it with -race.
func TestDeviceHouseholdID_IsSafeForConcurrentCalls(t *testing.T) {
	server := householdIDServer(t, func() bool { return true })
	defer server.Close()
	d := newTestDevice(t, server)

	var wg sync.WaitGroup
	ids := make([]string, 8)
	for i := range ids {
		wg.Go(func() {
			id, err := d.HouseholdID(context.Background())
			assert.NoError(t, err)
			ids[i] = id
		})
	}
	wg.Wait()

	for _, id := range ids {
		assert.Equal(t, "Sonos_abcdefghijklmnopqrstuvwxyz", id)
	}
}

// Case: a speaker that answers with no id. Better an error than an empty
// id that matches no household.
func TestHouseholdID_RefusesAnEmptyAnswer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/">`+
			`<s:Body><u:GetHouseholdIDResponse/></s:Body></s:Envelope>`)
	}))
	defer server.Close()

	_, err := clientFor(server).GetHouseholdID(context.Background())

	assert.Error(t, err)
}

// householdIDServer fakes a speaker's DeviceProperties. It answers with the
// id when answer returns true, and with an HTTP error otherwise.
func householdIDServer(t *testing.T, answer func() bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		if !answer() {
			http.Error(w, "no answer", http.StatusInternalServerError)
			return
		}
		io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/">`+
			`<s:Body><u:GetHouseholdIDResponse xmlns:u="urn:schemas-upnp-org:service:DeviceProperties:1">`+
			`<CurrentHouseholdID>Sonos_abcdefghijklmnopqrstuvwxyz</CurrentHouseholdID>`+
			`</u:GetHouseholdIDResponse></s:Body></s:Envelope>`)
	}))
}
