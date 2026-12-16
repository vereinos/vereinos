// Package inbox fetches the booking suggestions of the sources of the
// ledger inbox (F8-i) over the core: the list of sources
// (GET /api/v1/module/ledger, vos-ledger-sources.v1) and a page of a feed
// (GET /api/v1/module/ledger/{module}?after=&limit=, vos-ledger.v1), both
// with HTTP Basic of the module's client (sdk/kern-erreichen.md,
// "Buchungsvorschläge"). Never at a source directly. Every answer is read
// up to vosconform.MaxLedgerAnswer, decoded strictly and checked once
// more with vosconform, whatever the core checked before; the Fetcher
// stores a page with store.StoreInboxPage. Logs name sources, counts,
// status and durations, never contents, amounts or bank_ref.
package inbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// pageLimit is limit of every feed request.
const pageLimit = vosconform.MaxLedgerPage

// fetchError is a failed request: code is store.SourceInvalid,
// SourceUnavailable or SourceMissing; busy is a 429 of the core, which
// is no failure of the source.
type fetchError struct {
	code   string
	busy   bool
	status int
}

func (e *fetchError) Error() string {
	if e.busy {
		return "inbox: core busy"
	}
	return fmt.Sprintf("inbox: %s (status %d)", e.code, e.status)
}

// ErrCoreUnavailable means the core did not answer the list of sources
// usably.
var ErrCoreUnavailable = errors.New("inbox: core unavailable")

// Name is a name in German and English.
type Name struct {
	De string `json:"de"`
	En string `json:"en"`
}

// Kind is a kind of entries a source delivers.
type Kind struct {
	Kind     string `json:"kind"`
	Name     Name   `json:"name"`
	Personal bool   `json:"personal"`
}

// CoreSource is a source as the core lists it.
type CoreSource struct {
	Module    string `json:"module"`
	Name      Name   `json:"name"`
	Reachable bool   `json:"reachable"`
	Kinds     []Kind `json:"kinds"`
}

// kinds are the kinds of c.
func (c CoreSource) kinds() []string {
	out := make([]string, len(c.Kinds))
	for i, k := range c.Kinds {
		out[i] = k.Kind
	}
	return out
}

// feedEntry is an entry of vos-ledger.v1.
type feedEntry struct {
	Seq int64 `json:"seq"`
	store.LedgerEntry
}

// feedPage is a page of vos-ledger.v1.
type feedPage struct {
	Contract string      `json:"contract"`
	Module   string      `json:"module"`
	Epoch    string      `json:"epoch"`
	Head     int64       `json:"head"`
	Entries  []feedEntry `json:"entries"`
}

// get asks the core for path and returns status and at most
// MaxLedgerAnswer+1 bytes of the body.
func (f *Fetcher) get(ctx context.Context, path string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.cfg.CoreURL+path, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(url.QueryEscape(f.cfg.ClientID), url.QueryEscape(f.cfg.ClientSecret))
	resp, err := f.cfg.Client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return resp.StatusCode, nil, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, vosconform.MaxLedgerAnswer+1))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, body, nil
}

// strict decodes exactly one JSON value of body into v, without unknown
// fields.
func strict(body []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("more than one JSON value")
	}
	return nil
}

// CoreSources asks the core for its sources, for at most
// Config.SourcesTimeout. Errors are ErrCoreUnavailable.
func (f *Fetcher) CoreSources(ctx context.Context) ([]CoreSource, error) {
	ctx, cancel := context.WithTimeout(ctx, f.cfg.SourcesTimeout)
	defer cancel()
	status, body, err := f.get(ctx, "/api/v1/module/ledger")
	switch {
	case err != nil:
		return nil, fmt.Errorf("%w: no answer", ErrCoreUnavailable)
	case status != http.StatusOK:
		return nil, fmt.Errorf("%w: status %d", ErrCoreUnavailable, status)
	case len(body) > vosconform.MaxLedgerAnswer:
		return nil, fmt.Errorf("%w: answer too large", ErrCoreUnavailable)
	}
	var doc struct {
		Sources []CoreSource `json:"sources"`
	}
	if strict(body, &doc) != nil || vosconform.Validate(vosconform.LedgerSources, body) != nil {
		return nil, fmt.Errorf("%w: answer does not fit %s", ErrCoreUnavailable, vosconform.LedgerSources)
	}
	return doc.Sources, nil
}

// page asks the core for the entries of src after after, for at most
// Config.PageTimeout and what is left of ctx: 502 is invalid, 404 missing, 429 busy, anything
// else without a usable answer unavailable; an answer 200 against the
// contract is invalid.
func (f *Fetcher) page(ctx context.Context, src CoreSource, after int64) (feedPage, error) {
	ctx, cancel := context.WithTimeout(ctx, f.cfg.PageTimeout)
	defer cancel()
	status, body, err := f.get(ctx, "/api/v1/module/ledger/"+url.PathEscape(src.Module)+
		"?after="+strconv.FormatInt(after, 10)+"&limit="+strconv.Itoa(pageLimit))
	switch {
	case err != nil:
		return feedPage{}, &fetchError{code: store.SourceUnavailable}
	case status == http.StatusTooManyRequests:
		return feedPage{}, &fetchError{busy: true, status: status}
	case status == http.StatusBadGateway:
		return feedPage{}, &fetchError{code: store.SourceInvalid, status: status}
	case status == http.StatusNotFound:
		return feedPage{}, &fetchError{code: store.SourceMissing, status: status}
	case status != http.StatusOK:
		return feedPage{}, &fetchError{code: store.SourceUnavailable, status: status}
	}
	var p feedPage
	if vosconform.ValidateLedger(body, src.Module, src.kinds(), after, pageLimit) != nil || strict(body, &p) != nil {
		return feedPage{}, &fetchError{code: store.SourceInvalid, status: status}
	}
	return p, nil
}
