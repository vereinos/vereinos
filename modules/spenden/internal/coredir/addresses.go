package coredir

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// ErrForbidden means the core refused the addresses with 403: the module
// lacks core.register.address or the club has not consented.
var ErrForbidden = errors.New("coredir: addresses forbidden")

const (
	// MaxAddressBatch is how many members one request asks for
	// (vos-address.v1).
	MaxAddressBatch = 100

	// AddressesTimeout bounds one call of Addresses over all its
	// requests: a preview of a run asks for every member in one call, and
	// a core that answers each request just within the limit must not
	// bind it past the WriteTimeout (30 s) of the module.
	AddressesTimeout = 10 * time.Second

	addressesPath = "/api/v1/module/addresses"
	// maxAddressBody bounds an answer of the core to one request.
	maxAddressBody = 64 << 10
)

// Address is the address of a member as the core gives it: street,
// postal code and city filled, country ISO 3166-1 alpha-2 or nil.
type Address struct {
	Street     string  `json:"street"`
	PostalCode string  `json:"postal_code"`
	City       string  `json:"city"`
	Country    *string `json:"country"`
}

// Addresses is the answer of Client.Addresses.
type Addresses struct {
	// Found maps the members with an address (status ok) to it; every
	// other member asked for has none (unavailable, or not asked after an
	// error).
	Found map[string]Address
	// Requests is how many members each request that the core answered
	// asked for, in order: one row of the audit log each.
	Requests []int
}

// Addresses asks the core for the addresses of members in requests of at
// most MaxAddressBatch (POST /api/v1/module/addresses, vos-address.v1),
// each for at most Config.Timeout and all of them for at most
// Config.AddressesTimeout. Nothing is cached. On a 403 it stops with
// ErrForbidden, on any other failure (the overall limit included) with
// ErrUnavailable; what was answered before stays in the result.
func (c *Client) Addresses(ctx context.Context, members []string) (Addresses, error) {
	ctx, cancel := context.WithTimeout(ctx, c.cfg.AddressesTimeout)
	defer cancel()
	out := Addresses{Found: map[string]Address{}}
	unique := slices.Compact(slices.Sorted(slices.Values(members)))
	for batch := range slices.Chunk(unique, MaxAddressBatch) {
		found, err := c.addresses(ctx, batch)
		if err != nil {
			return out, err
		}
		out.Requests = append(out.Requests, len(batch))
		for m, a := range found {
			out.Found[m] = a
		}
	}
	return out, nil
}

// addressEntry is an entry of the answer.
type addressEntry struct {
	Member  string   `json:"member"`
	Status  string   `json:"status"`
	Address *Address `json:"address"`
}

func (c *Client) addresses(ctx context.Context, batch []string) (map[string]Address, error) {
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	body, err := json.Marshal(map[string][]string{"members": batch})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.cfg.CoreURL, "/")+addressesPath, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	resp, err := c.cfg.Client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, &transportError{path: addressesPath, err: err}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAddressBody+1))
	switch {
	case resp.StatusCode == http.StatusForbidden:
		return nil, ErrForbidden
	case resp.StatusCode != http.StatusOK:
		return nil, &statusError{path: addressesPath, status: resp.StatusCode}
	case err != nil:
		return nil, &transportError{path: addressesPath, err: err}
	case len(raw) > maxAddressBody:
		return nil, fmt.Errorf("%w: %s answer too large", ErrUnavailable, addressesPath)
	}
	found, err := decodeAddresses(raw, batch)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrUnavailable, addressesPath, err)
	}
	return found, nil
}

// decodeAddresses reads an answer of vos-address.v1 to the members asked
// for: one entry per member in their order, no other field.
func decodeAddresses(raw []byte, asked []string) (map[string]Address, error) {
	var doc struct {
		Enabled   *bool          `json:"address_enabled"`
		Addresses []addressEntry `json:"addresses"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, errors.New("not JSON of vos-address.v1")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("text after the answer")
	}
	if doc.Enabled == nil || len(doc.Addresses) != len(asked) {
		return nil, errors.New("answer does not fit the request")
	}
	out := map[string]Address{}
	for i, e := range doc.Addresses {
		if e.Member != asked[i] {
			return nil, errors.New("answer does not fit the request")
		}
		switch {
		case e.Status == "unavailable" && e.Address == nil:
		case e.Status == "ok" && e.Address != nil && validAddress(*e.Address):
			out[e.Member] = *e.Address
		default:
			return nil, errors.New("entry does not fit vos-address.v1")
		}
	}
	return out, nil
}

// validAddress checks the lengths of vos-address.v1.
func validAddress(a Address) bool {
	n := func(s string, hi int) bool { c := utf8.RuneCountInString(s); return c >= 1 && c <= hi }
	if a.Country != nil && (len(*a.Country) != 2 || strings.ToUpper(*a.Country) != *a.Country) {
		return false
	}
	return n(a.Street, 100) && n(a.PostalCode, 10) && n(a.City, 100)
}
