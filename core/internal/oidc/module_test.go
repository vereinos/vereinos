package oidc

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// over sends r as if it came over the back channel of module ("" = the
// public way).
func (e *env) over(module string, r *http.Request) *httptest.ResponseRecorder {
	if module != "" {
		r = r.WithContext(WithModule(r.Context(), module))
	}
	return e.serve(r)
}

func tokenRequest(client, code, secret string) *http.Request {
	r := httptest.NewRequest("POST", TokenPath, strings.NewReader(tokenForm(client, code).Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.SetBasicAuth(client, secret)
	return r
}

func TestModuleFrom(t *testing.T) {
	if id, ok := ModuleFrom(context.Background()); ok || id != "" {
		t.Fatalf("plain context: %q %v", id, ok)
	}
	if id, ok := ModuleFrom(WithModule(context.Background(), "imkerei")); !ok || id != "imkerei" {
		t.Fatalf("back channel: %q %v", id, ok)
	}
}

// Over the back channel of a module only its own client counts; the code
// of another module stays valid for that module.
func TestBackChannelBindsClient(t *testing.T) {
	e := newEnv(t)
	code := e.code(accMember, "kasse")
	// The socket of imkerei with the credentials of kasse.
	for _, module := range []string{"imkerei", "core"} {
		rec := e.over(module, tokenRequest("kasse", code, e.secrets["kasse"]))
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"invalid_client"`) {
			t.Fatalf("%s with kasse: %d %s", module, rec.Code, rec.Body)
		}
	}
	if n := e.count("oidc_codes"); n != 1 {
		t.Fatalf("the refused request used up the code: %d codes", n)
	}
	rec := e.over("kasse", tokenRequest("kasse", code, e.secrets["kasse"]))
	if rec.Code != http.StatusOK {
		t.Fatalf("kasse over its own socket: %d %s", rec.Code, rec.Body)
	}
	var tr tokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
		t.Fatal(err)
	}
	// The token of kasse is no token at the socket of imkerei.
	ui := func(module string) int {
		r := httptest.NewRequest("GET", UserInfoPath, nil)
		r.Header.Set("Authorization", "Bearer "+tr.AccessToken)
		return e.over(module, r).Code
	}
	if code := ui("imkerei"); code != http.StatusUnauthorized {
		t.Fatalf("userinfo with the token of kasse at imkerei: %d", code)
	}
	for _, module := range []string{"kasse", ""} {
		if code := ui(module); code != http.StatusOK {
			t.Fatalf("userinfo at %q: %d", module, code)
		}
	}
	// The public way is unchanged.
	if tr := e.exchange(accMember, "kasse"); tr.AccessToken == "" {
		t.Fatal("public token endpoint")
	}
}

func TestVerifyClientOverBackChannel(t *testing.T) {
	e := newEnv(t)
	ctx := WithModule(context.Background(), "imkerei")
	if c, err := e.p.VerifyClient(ctx, "imkerei", e.secrets["imkerei"]); err != nil || c.ID != "imkerei" {
		t.Fatalf("own client: %+v %v", c, err)
	}
	for name, tc := range map[string]struct{ id, secret string }{
		"other client":      {"kasse", e.secrets["kasse"]},
		"other, bad secret": {"kasse", "x"},
		"unknown":           {"nobody", "x"},
		"own, bad secret":   {"imkerei", e.secrets["kasse"]},
	} {
		if _, err := e.p.VerifyClient(ctx, tc.id, tc.secret); !errors.Is(err, ErrInvalidClient) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := e.p.VerifyClient(context.Background(), "kasse", e.secrets["kasse"]); err != nil {
		t.Fatalf("public: %v", err)
	}
}

func TestDiscoveryOverBackChannel(t *testing.T) {
	e := newEnv(t)
	public := decodeJSON(t, e.serve(httptest.NewRequest("GET", DiscoveryPath, nil)).Body)
	back := decodeJSON(t, e.over("imkerei", httptest.NewRequest("GET", DiscoveryPath, nil)).Body)
	want := map[string]string{
		"issuer":                 issuer,
		"authorization_endpoint": issuer + AuthorizePath,
		"token_endpoint":         "http://core:8080" + TokenPath,
		"userinfo_endpoint":      "http://core:8080" + UserInfoPath,
		"jwks_uri":               "http://core:8080" + JWKSPath,
	}
	for k, v := range want {
		if back[k] != v {
			t.Errorf("back channel %s = %v, want %s", k, back[k], v)
		}
	}
	for k, v := range public {
		if _, ok := want[k]; ok {
			continue
		}
		if b, _ := json.Marshal(back[k]); string(b) != mustJSON(t, v) {
			t.Errorf("%s differs: %v / %v", k, v, back[k])
		}
	}
	if public["token_endpoint"] != issuer+TokenPath || public["jwks_uri"] != issuer+JWKSPath || public["userinfo_endpoint"] != issuer+UserInfoPath {
		t.Errorf("public discovery changed: %v", public)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
