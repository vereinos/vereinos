package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

// Endpoints of the supervisor for the publishers entered in the browser.
const (
	publishersURL = "http://supervisor/v1/publishers"
	catalogsURL   = "http://supervisor/v1/catalogs"
)

// Sources of a publisher (SupervisorPublisher.Source).
const (
	// SourceBrowser: entered here; the subscription can end here.
	SourceBrowser = "browser"
	// SourceServer: a line of /etc/vereinos/allowed_signers, kept by the
	// person who runs the server.
	SourceServer = "server"
)

// SupervisorPublisher is a publisher the supervisor trusts, checked.
type SupervisorPublisher struct {
	Publisher string
	Source    string
	// Fingerprint is SHA256:<base64> of its key.
	Fingerprint string
	// Issued is when its valid catalog was issued, zero without one.
	Issued time.Time
	// ReplacementFingerprint is that of the replacement key its catalog
	// announced, "" without one.
	ReplacementFingerprint string
}

// CatalogImported is what the supervisor answers for a catalog it took.
type CatalogImported struct {
	// Rotated: the catalog was signed with the replacement key announced
	// before, which is the key of the publisher from now on;
	// Fingerprint is the key that signed the catalog.
	Rotated     bool
	Fingerprint string
}

// Errors of the publisher calls; the messages hold nothing from the answer.
var (
	ErrPublisherExists   = errors.New("modules: the supervisor knows the publisher already")
	ErrTooManyPublishers = errors.New("modules: the supervisor keeps no more publishers")
	ErrServerManaged     = errors.New("modules: the publisher is kept on the server")
	ErrPublisherUnknown  = errors.New("modules: the supervisor does not know the publisher")
	ErrInvalidPublisher  = errors.New("modules: the supervisor refused the publisher or its key")
)

// CatalogRefused is a catalog the supervisor did not take; Code is
// not_newer, invalid_signature, invalid_catalog or too_large.
type CatalogRefused struct{ Code string }

func (e *CatalogRefused) Error() string {
	return "modules: the supervisor refused the catalog: " + e.Code
}

// fingerprintRe is the SHA-256 fingerprint of an Ed25519 key as
// ssh-keygen -l shows it.
var fingerprintRe = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)

// ValidPublisher reports whether p may name a publisher other than
// vereinos, as the supervisor decides it.
func ValidPublisher(p string) bool {
	return p != PublisherVereinOS && validPublisher(p)
}

// errorOf is the code of an error answer, "" without one.
func errorOf(body []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	return e.Error
}

// Publishers returns the publishers the supervisor trusts. Entries that
// fail a check are left out.
func (c *Client) Publishers(ctx context.Context) ([]SupervisorPublisher, error) {
	status, body, err := c.call(ctx, http.MethodGet, publishersURL, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("%w %d", ErrStatus, status)
	}
	var top struct {
		Publishers *[]wirePublisher `json:"publishers"`
	}
	if err := json.Unmarshal(body, &top); err != nil || top.Publishers == nil {
		return nil, ErrInvalid
	}
	out := []SupervisorPublisher{}
	for _, w := range *top.Publishers {
		p, ok := w.check()
		if !ok {
			c.drop("", "publisher malformed")
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

type wirePublisher struct {
	Publisher   string `json:"publisher"`
	Source      string `json:"source"`
	Fingerprint string `json:"fingerprint"`
	Issued      string `json:"issued"`
	// ReplacementFingerprint is missing at a supervisor before 2026.12.6.
	ReplacementFingerprint string `json:"replacement_fingerprint"`
}

func (w wirePublisher) check() (SupervisorPublisher, bool) {
	p := SupervisorPublisher{Publisher: w.Publisher, Source: w.Source, Fingerprint: w.Fingerprint, ReplacementFingerprint: w.ReplacementFingerprint}
	if !ValidPublisher(w.Publisher) || (w.Source != SourceBrowser && w.Source != SourceServer) || !fingerprintRe.MatchString(w.Fingerprint) ||
		(w.ReplacementFingerprint != "" && !fingerprintRe.MatchString(w.ReplacementFingerprint)) {
		return p, false
	}
	if w.Issued != "" {
		t, err := time.Parse(time.RFC3339, w.Issued)
		if err != nil {
			return p, false
		}
		p.Issued = t.UTC()
	}
	return p, true
}

// AddPublisher hands the key of publisher p to the supervisor and returns
// what it keeps. It returns ErrPublisherExists, ErrTooManyPublishers and
// ErrInvalidPublisher for those answers.
func (c *Client) AddPublisher(ctx context.Context, p, key string) (SupervisorPublisher, error) {
	body, err := json.Marshal(map[string]string{"publisher": p, "key": key})
	if err != nil {
		return SupervisorPublisher{}, err
	}
	status, out, err := c.call(ctx, http.MethodPost, publishersURL, body)
	if err != nil {
		return SupervisorPublisher{}, err
	}
	switch code := errorOf(out); {
	case status == http.StatusCreated:
	case status == http.StatusConflict && code == "publisher_exists":
		return SupervisorPublisher{}, ErrPublisherExists
	case status == http.StatusConflict && code == "too_many_publishers":
		return SupervisorPublisher{}, ErrTooManyPublishers
	case status == http.StatusBadRequest && (code == "invalid_publisher" || code == "invalid_key"):
		return SupervisorPublisher{}, ErrInvalidPublisher
	default:
		return SupervisorPublisher{}, fmt.Errorf("%w %d", ErrStatus, status)
	}
	var w wirePublisher
	if err := json.Unmarshal(out, &w); err != nil {
		return SupervisorPublisher{}, ErrInvalid
	}
	got, ok := w.check()
	if !ok || got.Publisher != p || got.Source != SourceBrowser {
		return SupervisorPublisher{}, ErrInvalid
	}
	return got, nil
}

// RemovePublisher removes the key and the catalog of publisher p. It
// returns ErrServerManaged and ErrPublisherUnknown for those answers.
func (c *Client) RemovePublisher(ctx context.Context, p string) error {
	if !ValidPublisher(p) {
		return ErrInvalidPublisher
	}
	status, out, err := c.call(ctx, http.MethodDelete, publishersURL+"/"+url.PathEscape(p), nil)
	if err != nil {
		return err
	}
	switch code := errorOf(out); {
	case status == http.StatusNoContent:
		return nil
	case status == http.StatusConflict && code == "server_managed":
		return ErrServerManaged
	case status == http.StatusNotFound && code == "not_found":
		return ErrPublisherUnknown
	}
	return fmt.Errorf("%w %d", ErrStatus, status)
}

// ImportCatalog hands the catalog raw of publisher p and its signature
// sig to the supervisor. A catalog it refuses gives a *CatalogRefused.
func (c *Client) ImportCatalog(ctx context.Context, p string, raw, sig []byte) (CatalogImported, error) {
	if !ValidPublisher(p) {
		return CatalogImported{}, ErrInvalidPublisher
	}
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	for _, part := range []struct {
		name string
		data []byte
	}{{"catalog", raw}, {"signature", sig}} {
		w, err := mw.CreateFormFile(part.name, part.name)
		if err != nil {
			return CatalogImported{}, err
		}
		if _, err := w.Write(part.data); err != nil {
			return CatalogImported{}, err
		}
	}
	if err := mw.Close(); err != nil {
		return CatalogImported{}, err
	}
	status, out, err := c.callType(ctx, http.MethodPost, catalogsURL+"/"+url.PathEscape(p), mw.FormDataContentType(), b.Bytes())
	if err != nil {
		return CatalogImported{}, err
	}
	code := errorOf(out)
	switch {
	case status == http.StatusOK:
		// A supervisor before 2026.12.6 answers neither field.
		var res struct {
			Rotated     bool   `json:"rotated"`
			Fingerprint string `json:"fingerprint"`
		}
		if err := json.Unmarshal(out, &res); err != nil || (res.Rotated && !fingerprintRe.MatchString(res.Fingerprint)) {
			return CatalogImported{}, ErrInvalid
		}
		return CatalogImported{Rotated: res.Rotated, Fingerprint: res.Fingerprint}, nil
	case status == http.StatusConflict && code == "not_newer",
		status == http.StatusBadRequest && (code == "invalid_signature" || code == "invalid_catalog"):
		return CatalogImported{}, &CatalogRefused{Code: code}
	case status == http.StatusRequestEntityTooLarge:
		return CatalogImported{}, &CatalogRefused{Code: "too_large"}
	}
	return CatalogImported{}, fmt.Errorf("%w %d", ErrStatus, status)
}
