// How the application drives the sign-in modal: when it opens, signing in,
// what its border says, and what follows a sign-in. signin.go holds the modal
// itself.
package main

import (
	"errors"
	"log/slog"
	"net"

	tea "charm.land/bubbletea/v2"

	"github.com/haasted/sonos-tui/internal/sonoscloud"
	"github.com/haasted/sonos-tui/internal/ui/panes"
)

// What the sign-in's bottom border says. The hint comes after a wait with no
// key, as in the list modals.
const (
	signInHint      = "enter signs in · esc closes"
	signInSigning   = "signing in…"
	signInIncorrect = "incorrect email or password"
	signInOffline   = "cannot reach Sonos; check the network"
	signInChanged   = "Sonos sign-in changed; cannot sign in"
	signInFailed    = "could not sign in"
)

// signInFollow is what shows once a sign-in has worked: what asked for it.
type signInFollow int

const (
	followSearch   signInFollow = iota // the search opens, and a stopped query runs again
	followSettings                     // the settings show the new session
)

// signInDoneMsg is how a sign-in went.
type signInDoneMsg struct{ err error }

// openSignIn opens the sign-in, empty, over whatever is on screen, and
// remembers what shows once it has worked.
func (m appModel) openSignIn(then signInFollow) (appModel, tea.Cmd) {
	m.signInThen = then
	content, blink := newSignIn()
	var hint tea.Cmd
	m.signIn, hint = m.signIn.Open()
	m.signIn.Content = content
	return m, tea.Batch(blink, hint)
}

// updateSignIn hands a key, or a blink of the cursor, to the sign-in.
func (m appModel) updateSignIn(msg tea.Msg) (tea.Model, tea.Cmd) {
	modal, cmd := m.signIn.Update(msg)
	m.signIn = modal
	return m, cmd
}

// applySignInAsk signs in, in the background, and says so in the border.
func (m appModel) applySignInAsk(msg signInAskMsg) (tea.Model, tea.Cmd) {
	if m.cloud == nil {
		return m.signInFailedWith(signInFailed)
	}
	m, notice := m.signInNotice(panes.NoticeInfo, signInSigning)
	ctx, cloud := m.ctx, m.cloud
	return m, tea.Batch(notice, func() tea.Msg {
		return signInDoneMsg{err: cloud.SignIn(ctx, msg.username, msg.password)}
	})
}

// applySignInDone closes the sign-in and shows the search, or says in the
// border what went wrong and lets the reader try again.
func (m appModel) applySignInDone(msg signInDoneMsg) (tea.Model, tea.Cmd) {
	if !m.signIn.IsOpen() {
		return m, nil
	}
	if msg.err != nil {
		return m.signInFailedWith(signInProblem(msg.err))
	}
	m.signIn = m.signIn.Close()
	// Signed out at startup, the household and its services were not read.
	var lookUp, services tea.Cmd
	if speaker, ok := m.activeSpeaker(); ok {
		m, lookUp = m.lookUpHousehold(speaker.device)
		m, services = m.askServices(speaker.device)
	}
	var model tea.Model
	var cmd tea.Cmd
	if m.signInThen == followSettings {
		model, cmd = m.settingsSignedIn()
	} else {
		model, cmd = m.afterSignIn()
	}
	return model, tea.Batch(cmd, lookUp, services)
}

// signInFailedWith puts the cursor back in the password field and says why.
func (m appModel) signInFailedWith(problem string) (tea.Model, tea.Cmd) {
	content, ok := m.signIn.Content.(signInContent)
	if !ok {
		return m, nil
	}
	content, focus := content.failed()
	m.signIn.Content = content
	m, notice := m.signInNotice(panes.NoticeError, problem)
	return m, tea.Batch(focus, notice)
}

// afterSignIn shows the search. A query the signed-out session stopped runs
// again, so the reader gets what they asked for.
func (m appModel) afterSignIn() (tea.Model, tea.Cmd) {
	content, _ := m.search.Content.(searchContent)
	rerun := content.problem == searchSignedOut && content.asked != ""
	model, cmd := m.openSearch()
	m = model.(appModel)
	if !rerun {
		return m, cmd
	}
	model, ask := m.applySearchAsk(searchAskMsg{query: content.asked})
	m = model.(appModel)
	if s, ok := m.search.Content.(searchContent); ok {
		s.filtering = false // the query runs; the keys go to its results
		m.search.Content = s
	}
	return m, tea.Batch(cmd, ask)
}

// signInNotice puts a notice in the sign-in's bottom border, in place of
// whatever is there, and starts the frames that draw it.
func (m appModel) signInNotice(level panes.NoticeLevel, text string) (appModel, tea.Cmd) {
	var cmd tea.Cmd
	m.signIn, cmd = m.signIn.Notify(panes.NoticeMsg{Level: level, Text: text})
	return m, cmd
}

// signInProblem is what the border says about a failed sign-in. Nothing of
// what the reader typed is in it, or in the log.
func signInProblem(err error) string {
	var netErr net.Error
	switch {
	case errors.Is(err, sonoscloud.ErrBadCredentials):
		return signInIncorrect
	case errors.Is(err, sonoscloud.ErrFlowChanged):
		return signInChanged
	case errors.As(err, &netErr):
		return signInOffline
	default:
		slog.Warn("signing in to the Sonos cloud", "err", err)
		return signInFailed
	}
}
