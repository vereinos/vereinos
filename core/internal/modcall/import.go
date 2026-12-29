package modcall

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"vereinos.org/vereinos/sdk/vosconform"
)

const (
	// ImportPath is the start of the optional endpoints
	// POST /vos/import/{kind}/check and /save of a module with
	// provides.imports.
	ImportPath = "/vos/import/"
	// ImportTimeout is how long the core waits for the whole answer and for
	// its headers. A module gives up and rolls back after 30 seconds, so a
	// module that keeps to it always answers in time.
	ImportTimeout = 35 * time.Second
)

// ImportCall is an import into a list of a module.
type ImportCall struct {
	Module, Upstream string
	// Subject is the pairwise subject of the importing account at Module.
	Subject string
	// Request is the body; the core sets its contract. State is required
	// for ImportSave and must be empty for ImportCheck.
	Request vosconform.ImportRequest
}

// ImportCheck calls POST /vos/import/{kind}/check: the module looks at the
// rows and stores nothing. An answer other than 200 is a *StatusError. No
// error holds a cell, the subject or a message of the module.
func (c *Client) ImportCheck(ctx context.Context, call ImportCall) (*vosconform.ImportCheckAnswer, error) {
	res, _, err := c.importRows(ctx, &call, false)
	if err != nil {
		return nil, err
	}
	if res.Status != http.StatusOK {
		return nil, &StatusError{Status: res.Status}
	}
	a, err := vosconform.ValidateImportCheck(res.Body, call.Module, &call.Request)
	if err != nil {
		return nil, fmt.Errorf("modcall: import: %w", err)
	}
	return a, nil
}

// StatusError is an answer with another status than the contract gives a
// success.
type StatusError struct{ Status int }

func (e *StatusError) Error() string {
	return fmt.Sprintf("modcall: the module answered with status %d", e.Status)
}

// ImportOutcome is what the core knows after ImportSave.
type ImportOutcome string

const (
	// ImportSaved: every row is in the module.
	ImportSaved ImportOutcome = "saved"
	// ImportChanged: the state no longer fits, nothing was stored.
	ImportChanged ImportOutcome = "changed"
	// ImportNotSent: the module never saw the request.
	ImportNotSent ImportOutcome = "not_sent"
	// ImportUnclear: the module may have stored all rows or none. Only a new
	// check tells; ImportSave never repeats a call.
	ImportUnclear ImportOutcome = "unclear"
)

// ImportSaveResult is the result of ImportSave. Created and Existing are
// set for ImportSaved, Err for ImportNotSent and ImportUnclear.
type ImportSaveResult struct {
	Outcome           ImportOutcome
	Created, Existing int
	Err               error
}

// ImportSave calls POST /vos/import/{kind}/save once. Once a connection
// stood, everything but a valid answer is ImportUnclear: a timeout, a
// cancelled ctx, any status other than 200 and an invalid answer.
func (c *Client) ImportSave(ctx context.Context, call ImportCall) ImportSaveResult {
	res, connected, err := c.importRows(ctx, &call, true)
	switch {
	case err != nil && !connected:
		return ImportSaveResult{Outcome: ImportNotSent, Err: err}
	case err != nil:
		return ImportSaveResult{Outcome: ImportUnclear, Err: err}
	case res.Status != http.StatusOK:
		return ImportSaveResult{Outcome: ImportUnclear, Err: &StatusError{Status: res.Status}}
	}
	a, err := vosconform.ValidateImportSave(res.Body, call.Module, &call.Request)
	if err != nil {
		return ImportSaveResult{Outcome: ImportUnclear, Err: fmt.Errorf("modcall: import: %w", err)}
	}
	if a.Status == vosconform.ImportChanged {
		return ImportSaveResult{Outcome: ImportChanged}
	}
	return ImportSaveResult{Outcome: ImportSaved, Created: a.Created, Existing: a.Existing}
}

// importRows sends call.Request once it keeps the contract.
func (c *Client) importRows(ctx context.Context, call *ImportCall, save bool) (*Response, bool, error) {
	call.Request.Contract = vosconform.ImportRows
	if call.Request.Rights == nil {
		call.Request.Rights = []string{}
	}
	body, err := json.Marshal(call.Request)
	if err != nil {
		return nil, false, fmt.Errorf("modcall: import: %w", err)
	}
	if _, err := vosconform.ValidateImportRequest(body, call.Request.Kind, save); err != nil {
		return nil, false, fmt.Errorf("modcall: import: %w", err)
	}
	maxBody := int64(vosconform.MaxImportCheckAnswer)
	if save {
		maxBody = vosconform.MaxImportSaveAnswer
	}
	return c.do(ctx, Request{
		Module: call.Module, Upstream: call.Upstream, Method: http.MethodPost,
		Target: ImportTarget(call.Request.Kind, call.Subject, save), MaxBody: maxBody,
		Body: body, Timeout: c.importing,
	})
}

// ImportTarget returns the request target of check or save of the list
// kind for subject. Like every target it carries the subject, so it never
// reaches a log.
func ImportTarget(kind, subject string, save bool) string {
	step := "/check"
	if save {
		step = "/save"
	}
	return ImportPath + url.PathEscape(kind) + step + "?subject=" + url.QueryEscape(subject)
}
