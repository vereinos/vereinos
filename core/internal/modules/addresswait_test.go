package modules

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/certs"
)

var addressNow = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

// addressHandler serves the addresses of termine and imkerei; alt has
// none. hosts are the rows of tls_hosts by host.
func addressHandler(t *testing.T, tls string, hosts map[string]certs.HostStatus, asked *[]string) *Handler {
	t.Helper()
	return newTestHandler(t, Options{
		TLS: tls,
		URLs: func() map[string]string {
			return map[string]string{"termine": "https://Termine-x.verein.example/", "imkerei": "https://imkerei-x.verein.example/"}
		},
		CertState: func(_ context.Context, host string) (certs.HostStatus, bool, error) {
			if asked != nil {
				*asked = append(*asked, host)
			}
			if host == "imkerei-x.verein.example" && hosts == nil {
				return certs.HostStatus{}, false, errors.New("database locked")
			}
			s, ok := hosts[host]
			return s, ok, nil
		},
		Now: func() time.Time { return addressNow },
	})
}

func TestModuleAddressState(t *testing.T) {
	const host = "termine-x.verein.example"
	valid := addressNow.Add(60 * 24 * time.Hour)
	for _, tc := range []struct {
		name   string
		tls    string
		module string
		hosts  map[string]certs.HostStatus
		status int
		want   string
	}{
		{"tls off", TLSOff, "termine", map[string]certs.HostStatus{}, http.StatusOK, `{"tls":"off","state":"ready"}`},
		{"tls off ignores the store", TLSOff, "termine", map[string]certs.HostStatus{host: {State: "pending"}}, http.StatusOK, `{"tls":"off","state":"ready"}`},
		{"without address", TLSACME, "alt", map[string]certs.HostStatus{}, http.StatusOK, `{"tls":"acme","state":"ready"}`},
		{"not in tls_hosts", TLSACME, "termine", map[string]certs.HostStatus{}, http.StatusOK, `{"tls":"acme","state":"waiting"}`},
		{"pending", TLSACME, "termine", map[string]certs.HostStatus{host: {State: "pending", Reason: "dns"}}, http.StatusOK, `{"tls":"acme","state":"waiting"}`},
		{"valid certificate", TLSACME, "termine", map[string]certs.HostStatus{host: {State: "valid", NotAfter: valid}}, http.StatusOK, `{"tls":"acme","state":"ready"}`},
		{"paused with certificate", TLSACME, "termine", map[string]certs.HostStatus{host: {State: certs.StatePaused, Reason: "dns", NotAfter: valid}}, http.StatusOK, `{"tls":"acme","state":"ready"}`},
		{"paused without certificate", TLSACME, "termine", map[string]certs.HostStatus{host: {State: certs.StatePaused, Reason: "dns"}}, http.StatusOK, `{"tls":"acme","state":"paused"}`},
		{"expired certificate", TLSACME, "termine", map[string]certs.HostStatus{host: {State: "pending", NotAfter: addressNow.Add(-time.Hour)}}, http.StatusOK, `{"tls":"acme","state":"waiting"}`},
		{"expired and paused", TLSACME, "termine", map[string]certs.HostStatus{host: {State: certs.StatePaused, NotAfter: addressNow}}, http.StatusOK, `{"tls":"acme","state":"paused"}`},
		{"unknown module", TLSACME, "kasse", map[string]certs.HostStatus{}, http.StatusNotFound, `{"error":"not_found"}`},
		{"store fails", TLSACME, "imkerei", nil, http.StatusInternalServerError, `{"error":"internal"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asked []string
			h := addressHandler(t, tc.tls, tc.hosts, &asked)
			rec := do(t, h, "manager", http.MethodGet, Prefix+"/"+tc.module+"/address", "")
			if rec.Code != tc.status || strings.TrimSpace(rec.Body.String()) != tc.want || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if tc.tls == TLSACME && tc.module == "termine" && (len(asked) != 1 || asked[0] != host) {
				t.Fatalf("asked for %v, want the lowercased host", asked)
			}
			if tc.tls == TLSOff && len(asked) != 0 {
				t.Fatalf("asked the store with tls off: %v", asked)
			}
		})
	}
}

func TestModuleAddressRights(t *testing.T) {
	valid := addressNow.Add(time.Hour)
	h := addressHandler(t, TLSACME, map[string]certs.HostStatus{"termine-x.verein.example": {Host: "termine-x.verein.example", State: "valid", Reason: "x", NotAfter: valid, NextAttempt: valid}}, nil)
	path := Prefix + "/termine/address"
	for _, tc := range []struct {
		who    string
		status int
		code   string
	}{
		// A module token signs in no account; the authorizer answers as
		// for nobody.
		{"", http.StatusUnauthorized, "unauthenticated"},
		{"member", http.StatusForbidden, "forbidden"},
		// core.system.read sees the domain page, not this.
		{"viewer", http.StatusForbidden, "forbidden"},
		{"transporter", http.StatusForbidden, "forbidden"},
		{"broken", http.StatusInternalServerError, "internal"},
	} {
		rec := do(t, h, tc.who, http.MethodGet, path, "")
		if rec.Code != tc.status || errorCode(t, rec) != tc.code {
			t.Errorf("%q: %d %s", tc.who, rec.Code, rec.Body)
		}
	}
	// Reading needs no fresh confirmation.
	for _, who := range []string{"manager", "admin", "stale"} {
		rec := do(t, h, who, http.MethodGet, path, "")
		var out map[string]any
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("%s: %d %s", who, rec.Code, rec.Body)
		}
		// Neither host nor reason nor times.
		if len(out) != 2 || out["tls"] != TLSACME || out["state"] != AddressReady {
			t.Fatalf("%s: %v", who, out)
		}
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		if rec := do(t, h, "admin", method, path, ""); rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d", method, rec.Code)
		}
	}
}

func TestCatalogAddressWait(t *testing.T) {
	for _, tc := range []struct {
		tls  string
		want bool
	}{{TLSACME, true}, {TLSOff, false}, {"", false}} {
		h := newTestHandler(t, Options{Supervisor: &fakeSup{}, TLS: tc.tls})
		rec := do(t, h, "admin", http.MethodGet, CatalogPath, "")
		var out struct {
			AddressWait *bool `json:"address_wait"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.AddressWait == nil || *out.AddressWait != tc.want {
			t.Errorf("tls %q: %d %s", tc.tls, rec.Code, rec.Body)
		}
	}
}
