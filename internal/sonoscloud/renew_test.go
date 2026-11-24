package sonoscloud_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/haasted/sonos-tui/internal/sonoscloud"
)

// Case: a renewal the server grants. The new cookie and its later expiry are
// saved, and the log says so with the expiry, but never the cookie's value.
func TestRenewSession_SavesTheRenewedSession(t *testing.T) {
	log := captureLog(t)
	const renewed = "renewed-session-value"
	var got *http.Request
	srv := fakeWebApp(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		http.SetCookie(w, &http.Cookie{Name: sessionName, Value: renewed, Path: "/", MaxAge: 864000, Secure: true})
		fmt.Fprint(w, `{"expires":"2026-12-04T12:00:00.000Z"}`)
	})
	store := &memStore{session: validSession(sessionName)}

	require.NoError(t, newClient(t, srv, store).RenewSession(t.Context()))

	assert.Equal(t, "/api/auth/session", got.URL.Path)
	assert.Equal(t, srv.URL+"/en-us/web-app", got.Header.Get("Referer"))
	saved := store.saved()
	require.Len(t, saved.Cookies, 1)
	assert.Equal(t, renewed, saved.Cookies[0].Value)
	assert.WithinDuration(t, time.Now().Add(240*time.Hour), saved.Expires(), time.Minute)
	assert.Contains(t, log.String(), "the session was renewed")
	assert.Contains(t, log.String(), "expires=")
	assert.NotContains(t, log.String(), renewed)
	assert.NotContains(t, log.String(), secret)
}

// Case: renewals the server does not grant: it deletes the cookie, answers
// with no new cookie, refuses, or cannot be reached. The session in use is
// kept, saved and sent as before.
func TestRenewSession_ARenewalNotGrantedKeepsTheSession(t *testing.T) {
	for name, answer := range map[string]http.HandlerFunc{
		"deleted": func(w http.ResponseWriter, _ *http.Request) {
			http.SetCookie(w, &http.Cookie{Name: sessionName, Value: "", Path: "/", MaxAge: -1, Secure: true})
			fmt.Fprint(w, `{}`)
		},
		"no new cookie": func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{}`) },
		"refused":       func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
	} {
		var renewing = true
		var sent string
		srv := fakeWebApp(t, func(w http.ResponseWriter, r *http.Request) {
			if renewing {
				answer(w, r)
				return
			}
			if c, err := r.Cookie(sessionName); err == nil {
				sent = c.Value
			}
			fmt.Fprint(w, `{"expires":"2026-12-04T12:00:00.000Z"}`)
		})
		store := &memStore{session: validSession(sessionName)}
		c := newClient(t, srv, store)

		err := c.RenewSession(t.Context())
		renewing = false
		_, _ = c.Session(t.Context())

		assert.ErrorIs(t, err, sonoscloud.ErrNotRenewed, name)
		assert.False(t, store.cleared, "%s: the saved session was cleared", name)
		assert.True(t, c.SignedIn(), name)
		assert.Equal(t, secret, sent, "%s: the kept session was not sent", name)
	}

	dead := fakeWebApp(t, func(http.ResponseWriter, *http.Request) {})
	store := &memStore{session: validSession(sessionName)}
	c := newClient(t, dead, store)
	dead.Close()
	assert.ErrorIs(t, c.RenewSession(t.Context()), sonoscloud.ErrNotRenewed, "unreachable")
	assert.True(t, c.SignedIn(), "unreachable")
}

// Case: no saved session, and one that has run out. There is nothing to
// renew, so nothing is asked.
func TestRenewSession_NoValidSessionAsksNothing(t *testing.T) {
	expired := validSession(sessionName)
	expired.Cookies[0].Expires = time.Now().Add(-time.Minute)
	for name, session := range map[string]sonoscloud.Session{"none": {}, "expired": expired} {
		var requests int
		srv := fakeWebApp(t, func(http.ResponseWriter, *http.Request) { requests++ })

		err := newClient(t, srv, &memStore{session: session}).RenewSession(t.Context())

		assert.True(t, errors.Is(err, sonoscloud.ErrSignedOut), name)
		assert.Zero(t, requests, name)
	}
}

// captureLog sends the default logger to a buffer for the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &log
}
