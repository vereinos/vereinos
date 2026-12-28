package vosauth_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/sdk/vosauth"
	"vereinos.org/vereinos/sdk/vosauth/vosauthtest"
)

// TestBodyVectors runs every case of body-cases.json against VerifyCall.
func TestBodyVectors(t *testing.T) {
	jwks, err := os.ReadFile(vecDir + "body-jwks.json")
	if err != nil {
		t.Fatal(err)
	}
	keys, err := vosauth.ParseJWKS(jwks)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(vecDir + "body-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Issuer   string `json:"issuer"`
		ModuleID string `json:"module_id"`
		Cases    []struct {
			Name          string   `json:"name"`
			Method        string   `json:"method"`
			Target        string   `json:"target"`
			Authorization []string `json:"authorization"`
			Now           int64    `json:"now"`
			Valid         bool     `json:"valid"`
			Body          []byte   `json:"body"`
			BodyRepeat    int      `json:"body_repeat"`
			HandlerBody   bool     `json:"handler_body"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) < 20 {
		t.Fatalf("only %d cases", len(file.Cases))
	}
	for _, tc := range file.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			sent := bytes.Repeat(tc.Body, max(tc.BodyRepeat, 1))
			for _, length := range []int64{int64(len(sent)), -1} {
				r := httptest.NewRequest(tc.Method, tc.Target, bytes.NewReader(sent))
				r.ContentLength = length
				for _, v := range tc.Authorization {
					r.Header.Add("Authorization", v)
				}
				_, err := vosauth.VerifyCall(r, keys, file.Issuer, file.ModuleID, time.Unix(tc.Now, 0))
				if got := err == nil; got != tc.Valid {
					t.Fatalf("valid = %v, want %v (%v)", got, tc.Valid, err)
				}
				if err != nil {
					if !errors.Is(err, vosauth.ErrInvalidToken) {
						t.Fatalf("error does not wrap ErrInvalidToken: %v", err)
					}
					continue
				}
				want := sent
				if !tc.HandlerBody {
					want = nil
				}
				if got, err := io.ReadAll(r.Body); err != nil || !bytes.Equal(got, want) || r.ContentLength != int64(len(want)) {
					t.Fatalf("the handler reads %d bytes (length %d), %v; want %d", len(got), r.ContentLength, err, len(want))
				}
			}
		})
	}
}

// countingBody counts what is read from it.
type countingBody struct {
	r    io.Reader
	read int
}

func (c *countingBody) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.read += n
	return n, err
}
func (c *countingBody) Close() error { return nil }

// Behind CallGuard a handler reads nothing without the claim and exactly
// the sent bytes with it; a wrong body gets the usual 401, and nothing of
// the body is read before signature, target and time are right.
func TestCallGuardBody(t *testing.T) {
	const (
		issuer, target = "https://verein.example", "/vos/import/a/check?subject=s"
		body           = `{"text":"Käfig"}`
	)
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	key, foreign := vosauthtest.NewKey(t, "k1"), vosauthtest.NewKey(t, "k1")
	keys, err := vosauth.ParseJWKS(vosauthtest.JWKS(key))
	if err != nil {
		t.Fatal(err)
	}
	seen, called := "", false
	h := vosauth.CallGuard{Keys: keys, Issuer: issuer, ModuleID: "ref", Now: func() time.Time { return now }}.Wrap(
		http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			seen, called = string(b), true
		}))
	for _, tc := range []struct {
		name, token, sent string
		status            int
		seen              string
		unread            bool
	}{
		{"with claim", key.CallTokenBody(t, issuer, "ref", "POST", target, []byte(body), now), body, 200, body, false},
		{"without claim", key.CallToken(t, issuer, "ref", "POST", target, now), body, 200, "", true},
		{"other body", key.CallTokenBody(t, issuer, "ref", "POST", target, []byte(body), now), body + " ", 401, "", false},
		{"wrong signature", foreign.CallTokenBody(t, issuer, "ref", "POST", target, []byte(body), now), body, 401, "", true},
		{"other target", key.CallTokenBody(t, issuer, "ref", "POST", "/vos/import/a/save?subject=s", []byte(body), now), body, 401, "", true},
		{"expired", key.CallTokenBody(t, issuer, "ref", "POST", target, []byte(body), now.Add(-time.Hour)), body, 401, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seen, called = "", false
			b := &countingBody{r: strings.NewReader(tc.sent)}
			r := httptest.NewRequest("POST", target, nil)
			r.Body, r.ContentLength = b, int64(len(tc.sent))
			r.Header.Set("Authorization", "Bearer "+tc.token)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status || called != (tc.status == 200) || seen != tc.seen {
				t.Fatalf("status %d, called %v, the handler read %q", w.Code, called, seen)
			}
			if w.Code == 401 && w.Body.String() != vosauth.RejectBody {
				t.Fatalf("body %q", w.Body)
			}
			if tc.unread && b.read != 0 {
				t.Fatalf("%d bytes read", b.read)
			}
		})
	}
}
