package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Case: the time to the next renewal, asked many times. It is always a day,
// give or take at most an hour, and not always the same.
func TestCloudRenew_TheDelayIsADayGiveOrTakeAnHour(t *testing.T) {
	seen := map[int64]bool{}
	for range 200 {
		delay := renewDelay()
		require.GreaterOrEqual(t, delay, renewEvery-renewJitter)
		require.LessOrEqual(t, delay, renewEvery+renewJitter)
		seen[int64(delay)] = true
	}
	assert.Greater(t, len(seen), 1, "the delay never varies")
}

// Case: sessions that run out in 1 day, 6 days and at no time the cookie
// says. Only the one with more than 5 days left is not renewed.
func TestCloudRenew_OnlyASessionNearItsEndIsRenewed(t *testing.T) {
	for name, tc := range map[string]struct {
		ends  time.Time
		renew bool
	}{
		"1 day left":  {time.Now().Add(24 * time.Hour), true},
		"6 days left": {time.Now().Add(6 * 24 * time.Hour), false},
		"no expiry":   {time.Time{}, true},
	} {
		cloud := &fakeCloud{signedIn: true, ends: tc.ends}

		assert.Equal(t, sessionRenewedMsg{}, renewSession(t.Context(), cloud)(), name)

		assert.Equal(t, tc.renew, cloud.renewals.Load() == 1, name)
	}
}

// Case: a renewal due, with a session and without one. Only a saved session
// is renewed; either way the next renewal is planned.
func TestCloudRenew_ARenewalDue(t *testing.T) {
	signedIn := &fakeCloud{signedIn: true}
	m := searchModel(t, signedIn)
	_, cmd := deliverCmd(m, sessionRenewDueMsg{})
	require.NotNil(t, cmd)
	assert.Equal(t, sessionRenewedMsg{}, cmd())
	assert.EqualValues(t, 1, signedIn.renewals.Load())

	signedOut := &fakeCloud{}
	_, cmd = deliverCmd(searchModel(t, signedOut), sessionRenewDueMsg{})
	require.NotNil(t, cmd)
	cmd()
	assert.Zero(t, signedOut.renewals.Load(), "a session not saved was renewed")

	_, next := deliverCmd(m, sessionRenewedMsg{})
	assert.NotNil(t, next, "no next renewal was planned")
}

// Case: the app starting with a cloud client, and without one. Only the
// first renews the session among its startup commands.
func TestCloudRenew_StartupRenewsTheSession(t *testing.T) {
	cloud := &fakeCloud{signedIn: true}
	m := sizedModel(t)
	m.cloud = cloud

	runBranches(m.Init())

	assert.Eventually(t, func() bool { return cloud.renewals.Load() == 1 }, time.Second, 10*time.Millisecond)
}
