// How the app keeps the Sonos cloud session alive: a renewal at startup and
// about once a day after, as the web app renews it on each page load.
// internal/sonoscloud does the request and keeps a session it cannot renew.
package main

import (
	"context"
	"math/rand/v2"
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	renewEvery  = 24 * time.Hour // how often the session is renewed while the app runs
	renewJitter = time.Hour      // the most a renewal is moved earlier or later, so they do not fall on the minute
)

type (
	// sessionRenewDueMsg says the next renewal is due.
	sessionRenewDueMsg struct{}

	// sessionRenewedMsg says a renewal is done. The cloud client logs how it
	// went; the app only plans the next one.
	sessionRenewedMsg struct{}
)

// renewSession renews the session in the background, when one is saved and
// has not run out.
func renewSession(ctx context.Context, cloud musicCloud) tea.Cmd {
	return func() tea.Msg {
		if cloud.SignedIn() {
			_ = cloud.RenewSession(ctx) // a session not renewed is kept, and logged
		}
		return sessionRenewedMsg{}
	}
}

// renewDelay is the time to the next renewal: a day, give or take up to an
// hour.
func renewDelay() time.Duration {
	return renewEvery + time.Duration(rand.Int64N(int64(2*renewJitter)+1)) - renewJitter
}

func (m appModel) applySessionRenewed(sessionRenewedMsg) (tea.Model, tea.Cmd) {
	return m, tea.Tick(renewDelay(), func(time.Time) tea.Msg { return sessionRenewDueMsg{} })
}

func (m appModel) applySessionRenewDue(sessionRenewDueMsg) (tea.Model, tea.Cmd) {
	if m.cloud == nil {
		return m, nil
	}
	return m, renewSession(m.ctx, m.cloud)
}
