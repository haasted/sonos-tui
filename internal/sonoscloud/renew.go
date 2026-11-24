package sonoscloud

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
)

// sessionPath is the web app's own question about the session. It is the
// only request that renews the session cookie (SONOS-CLOUD-NOTES.md).
const sessionPath = "/api/auth/session"

// ErrNotRenewed says the server did not renew the session. The session in
// use is kept until a request is refused or it runs out.
var ErrNotRenewed = errors.New("sonoscloud: the session was not renewed")

// RenewSession asks for the session, as the web app's page does on each load,
// and saves the renewed cookie. When the server does not renew it, or the
// request fails, the current session is kept as it is.
func (c *Client) RenewSession(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	before := c.jar.current()
	if !before.Valid(c.now()) {
		return ErrSignedOut
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base.JoinPath(sessionPath).String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", c.base.JoinPath(appPage).String())

	resp, _, err := c.http.fetch(req)
	after, changed := c.jar.takeChange()
	if err == nil && resp.StatusCode < 300 && changed && after.Valid(c.now()) {
		if err := c.store.Save(after); err != nil {
			return err
		}
		logSessionChange(before, after)
		return nil
	}

	if changed {
		c.jar.restore(c.base, before)
	}
	if err == nil {
		err = ErrNotRenewed
		if resp.StatusCode >= 300 {
			err = &StatusError{Method: http.MethodGet, Path: sessionPath, Status: resp.StatusCode}
		}
	}
	slog.Info("sonoscloud: the session was not renewed; the current one is kept until it runs out",
		"expires", before.Expires(), "err", err)
	return errors.Join(ErrNotRenewed, err)
}

// logSessionChange logs a saved session's new expiry and how many parts it
// has, never a cookie's value.
func logSessionChange(before, after Session) {
	if len(after.Cookies) == 0 {
		slog.Info("sonoscloud: the server ended the session", "was", before.Expires())
		return
	}
	slog.Info("sonoscloud: the session was renewed",
		"expires", after.Expires(), "was", before.Expires(), "parts", len(after.Cookies))
}
