// Package coredir reads the role directory of the core over the back
// channel (GET /api/v1/module/roles with core.roles.read,
// sdk/kern-erreichen.md#rollenverzeichnis) with HTTP Basic of the
// module's client. The module needs it only to check settings.notify_role
// when the club data are saved, so it asks afresh each time and keeps
// nothing: names and holders of the roles are dropped while decoding and
// never stored or logged.
package coredir

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// ErrUnavailable means the core did not answer usably: no connection, a
// status other than 200, or a body that does not fit the contract.
var ErrUnavailable = errors.New("coredir: core unavailable")

// maxBody bounds an answer of the core.
const maxBody = 4 << 20

// Config wires the client.
type Config struct {
	// CoreURL is VOS_CORE_URL.
	CoreURL      string
	ClientID     string
	ClientSecret string
	// Client must have time limits.
	Client *http.Client
}

// Client asks the core for its roles.
type Client struct {
	cfg Config
}

// New returns a client.
func New(cfg Config) *Client { return &Client{cfg: cfg} }

// RoleKnown reports whether the club has a role with the ID id.
func (c *Client) RoleKnown(ctx context.Context, id string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.CoreURL+"/api/v1/module/roles", nil)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	req.Header.Set("Accept", "application/json")
	// Like at the token endpoint: id and secret form-encoded before Basic.
	req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	resp, err := c.cfg.Client.Do(req)
	if err != nil {
		// The error holds the URL of the core only, no data.
		return false, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return false, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	var doc struct {
		Roles *[]struct {
			ID string `json:"id"`
		} `json:"roles"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&doc); err != nil || doc.Roles == nil {
		return false, fmt.Errorf("%w: answer does not fit vos-roles", ErrUnavailable)
	}
	for _, r := range *doc.Roles {
		if r.ID == id {
			return true, nil
		}
	}
	return false, nil
}
