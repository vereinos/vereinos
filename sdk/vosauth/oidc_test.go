package vosauth_test

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/sdk/vosauth"
)

func TestNewSecret(t *testing.T) {
	a, b := vosauth.NewSecret(), vosauth.NewSecret()
	if a == b {
		t.Fatal("two secrets are equal")
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(a)
	if err != nil || len(raw) != 32 {
		t.Fatalf("secret %q: %d bytes, err %v", a, len(raw), err)
	}
}

func TestAuthorizeURL(t *testing.T) {
	// The challenge is base64url(SHA-256(verifier)), computed elsewhere.
	const verifier = "dBjftJeZ4CVP-mJ0kxRU2ELKCK3ROY6WZb1vR0f6Q2c"
	const challenge = "D3wJD5usu_gtiITUX_dGK5QwXLOBY9XGkBnUiWul-lk"
	base := vosauth.AuthRequest{
		ClientID:    "imkerei",
		RedirectURI: "https://bienen.verein.example/callback",
		State:       "st-1",
		Nonce:       "n-1",
		Verifier:    verifier,
	}
	silent := base
	silent.Prompt = "none"
	odd := base
	odd.ClientID, odd.State = "a b&c", "x=y"
	cases := []struct {
		name string
		req  vosauth.AuthRequest
		want string
	}{
		{"as the login of the imkerei", base, "https://verein.example/oidc/authorize?client_id=imkerei&code_challenge=" + challenge +
			"&code_challenge_method=S256&nonce=n-1&redirect_uri=https%3A%2F%2Fbienen.verein.example%2Fcallback&response_type=code&scope=openid&state=st-1"},
		{"with prompt", silent, "https://verein.example/oidc/authorize?client_id=imkerei&code_challenge=" + challenge +
			"&code_challenge_method=S256&nonce=n-1&prompt=none&redirect_uri=https%3A%2F%2Fbienen.verein.example%2Fcallback&response_type=code&scope=openid&state=st-1"},
		{"escaped values", odd, "https://verein.example/oidc/authorize?client_id=a+b%26c&code_challenge=" + challenge +
			"&code_challenge_method=S256&nonce=n-1&redirect_uri=https%3A%2F%2Fbienen.verein.example%2Fcallback&response_type=code&scope=openid&state=x%3Dy"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := vosauth.AuthorizeURL("https://verein.example/oidc/authorize", tc.req); got != tc.want {
				t.Fatalf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestExchangeCode(t *testing.T) {
	const (
		code     = "code-0123456789"
		verifier = "verifier-0123456789"
		redirect = "https://bienen.verein.example/callback"
		idToken  = "eyJ.id-token.sig"
	)
	creds := vosauth.ClientCredentials{ID: "mod:ule+1 %/ä", Secret: "s:e/c r+et&=?"}
	// RFC 6749 §2.3.1: both parts form-encoded, then Basic.
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("mod%3Aule%2B1+%25%2F%C3%A4:s%3Ae%2Fc+r%2Bet%26%3D%3F"))
	// Answers that echo every secret, so a leak into an error shows.
	echo := code + " " + verifier + " " + idToken + " " + creds.Secret
	cases := []struct {
		name    string
		status  int
		body    string
		want    string // "" means success
		wantErr string
	}{
		{"ok", 200, `{"id_token":"` + idToken + `","token_type":"Bearer"}`, idToken, ""},
		{"ok at the size limit", 200, `{"id_token":"` + idToken + `"}` + strings.Repeat(" ", 64<<10-len(`{"id_token":"`+idToken+`"}`)), idToken, ""},
		{"status 400", 400, `{"error":"invalid_grant","error_description":"` + echo + `"}`, "", "status 400"},
		{"status 500", 500, echo, "", "status 500"},
		{"too large", 200, `{"id_token":"` + idToken + `"}` + strings.Repeat(" ", 64<<10), "", "answer too large"},
		{"no id_token", 200, `{"access_token":"` + echo + `"}`, "", "answer has no id_token"},
		{"empty id_token", 200, `{"id_token":""}`, "", "answer has no id_token"},
		{"not JSON", 200, echo, "", "answer has no id_token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/oidc/token" {
					t.Errorf("request %s %s", r.Method, r.URL.Path)
				}
				if got := r.Header.Get("Authorization"); got != wantAuth {
					t.Errorf("Authorization = %q, want %q", got, wantAuth)
				}
				if got := r.Header.Get("Content-Type"); got != "application/x-www-form-urlencoded" {
					t.Errorf("Content-Type = %q", got)
				}
				if got := r.Header.Get("Accept"); got != "application/json" {
					t.Errorf("Accept = %q", got)
				}
				if err := r.ParseForm(); err != nil {
					t.Error(err)
				}
				want := map[string]string{"grant_type": "authorization_code", "code": code, "redirect_uri": redirect, "code_verifier": verifier}
				if len(r.PostForm) != len(want) {
					t.Errorf("form = %v", r.PostForm)
				}
				for k, v := range want {
					if got := r.PostForm[k]; len(got) != 1 || got[0] != v {
						t.Errorf("form %s = %q, want %q", k, got, v)
					}
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			got, err := vosauth.ExchangeCode(context.Background(), srv.Client(), srv.URL+"/oidc/token", creds, code, redirect, verifier)
			if tc.wantErr == "" {
				if err != nil || got != tc.want {
					t.Fatalf("got %q, %v; want %q", got, err, tc.want)
				}
				return
			}
			if err == nil || err.Error() != tc.wantErr {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
			if got != "" {
				t.Fatalf("token %q with error", got)
			}
			noSecrets(t, err, code, verifier, idToken, creds.Secret)
		})
	}
}

// roundTrip is an http.RoundTripper from a function.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestExchangeCodeTimeLimit(t *testing.T) {
	const code, verifier = "code-0123456789", "verifier-0123456789"
	creds := vosauth.ClientCredentials{ID: "imkerei", Secret: "secret-0123456789"}

	t.Run("at most 10 seconds", func(t *testing.T) {
		var deadline time.Time
		start := time.Now()
		client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			var ok bool
			if deadline, ok = r.Context().Deadline(); !ok {
				t.Error("request has no deadline")
			}
			return nil, errors.New("refused")
		})}
		_, err := vosauth.ExchangeCode(context.Background(), client, "http://core.invalid/oidc/token", creds, code, "https://m.example/callback", verifier)
		end := time.Now()
		if err == nil {
			t.Fatal("no error")
		}
		if deadline.Before(start.Add(10*time.Second)) || deadline.After(end.Add(10*time.Second)) {
			t.Fatalf("deadline %v after the start, want 10s", deadline.Sub(start))
		}
	})

	t.Run("slow core", func(t *testing.T) {
		release := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-release:
			}
		}))
		defer srv.Close()
		defer close(release)
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		_, err := vosauth.ExchangeCode(ctx, srv.Client(), srv.URL+"/oidc/token?x="+code, creds, code, "https://m.example/callback", verifier)
		if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), "call: ") {
			t.Fatalf("err = %v, want call: … deadline exceeded", err)
		}
		// The URL of the request stays out of the error.
		if strings.Contains(err.Error(), "/oidc/token") {
			t.Fatalf("err %q names the endpoint", err)
		}
		noSecrets(t, err, code, verifier, creds.Secret)
	})

	t.Run("bad endpoint", func(t *testing.T) {
		_, err := vosauth.ExchangeCode(context.Background(), http.DefaultClient, "://bad/"+code, creds, code, "https://m.example/callback", verifier)
		if err == nil || err.Error() != "build request" {
			t.Fatalf("err = %v, want build request", err)
		}
	})
}

func noSecrets(t *testing.T, err error, secrets ...string) {
	t.Helper()
	for _, s := range secrets {
		if strings.Contains(err.Error(), s) {
			t.Fatalf("err %q contains %q", err, s)
		}
	}
}
