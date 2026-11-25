// Package coredir reads the role directory (GET /api/v1/module/roles with
// core.roles.read, sdk/kern-erreichen.md#rollenverzeichnis) and the
// departments (GET /api/v1/module/departments with core.departments.read)
// of the core over the back channel with HTTP Basic of the module's
// client. The module needs them only to check settings.notify_role and
// the department of a cost centre when they are saved, so it asks afresh
// each time and keeps nothing but IDs: names, holders and fee types are
// dropped while decoding and never stored or logged.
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

// Client asks the core for its roles and departments.
type Client struct {
	cfg Config
}

// New returns a client.
func New(cfg Config) *Client { return &Client{cfg: cfg} }

// get decodes the answer 200 of path into v.
func (c *Client) get(ctx context.Context, path string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.CoreURL+path, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	req.Header.Set("Accept", "application/json")
	// Like at the token endpoint: id and secret form-encoded before Basic.
	req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	resp, err := c.cfg.Client.Do(req)
	if err != nil {
		// The error holds the URL of the core only, no data.
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(v); err != nil {
		return fmt.Errorf("%w: answer does not fit the contract", ErrUnavailable)
	}
	return nil
}

// RoleKnown reports whether the club has a role with the ID id.
func (c *Client) RoleKnown(ctx context.Context, id string) (bool, error) {
	var doc struct {
		Roles *[]struct {
			ID string `json:"id"`
		} `json:"roles"`
	}
	if err := c.get(ctx, "/api/v1/module/roles", &doc); err != nil {
		return false, err
	}
	if doc.Roles == nil {
		return false, fmt.Errorf("%w: answer does not fit vos-roles", ErrUnavailable)
	}
	for _, r := range *doc.Roles {
		if r.ID == id {
			return true, nil
		}
	}
	return false, nil
}

// DepartmentIDs returns the IDs of the departments of the club
// (vos-departments.v1).
func (c *Client) DepartmentIDs(ctx context.Context) ([]string, error) {
	var doc struct {
		Departments *[]struct {
			ID string `json:"id"`
		} `json:"departments"`
	}
	if err := c.get(ctx, "/api/v1/module/departments", &doc); err != nil {
		return nil, err
	}
	if doc.Departments == nil {
		return nil, fmt.Errorf("%w: answer does not fit vos-departments", ErrUnavailable)
	}
	ids := make([]string, 0, len(*doc.Departments))
	for _, d := range *doc.Departments {
		ids = append(ids, d.ID)
	}
	return ids, nil
}
