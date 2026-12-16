package topbar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
)

const adminURL = coreURL + "/verwaltung"

func newAdminHandler(t *testing.T, rights Rights) *Handler {
	t.Helper()
	h, err := NewHandler(Options{
		CoreURL:    coreURL,
		AdminURL:   adminURL,
		Modules:    testModules(),
		Identifier: fakeIdentifier{},
		Accounts:   fakeAccounts{"erika": "Erika", "admin": "Vorstand", "klaus": "Klaus", "maria": "Maria", "kassierer": "Kassierer"},
		Rights:     rights,
		Logger:     slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestAdminEntry(t *testing.T) {
	rights := fakeRights{
		"erika":     {"imkerei.voelker.lesen"},
		"maria":     {string(access.MembersRead)},
		"kassierer": {string(access.SystemRead), "kasse.buchen"},
	}
	fromModule := func(r *http.Request) { r.Header.Set("Origin", "https://imkerei-k7m2qx9a.verein.example") }
	tests := []struct {
		name    string
		account string
		mods    []func(*http.Request)
		want    bool
	}{
		{"no roles", "klaus", nil, false},
		{"only a module right", "erika", nil, false},
		{"members read", "maria", nil, true},
		{"system read next to a module right", "kassierer", nil, true},
		{"admin", "admin", nil, true},
		{"members read from a module origin", "maria", []func(*http.Request){fromModule}, true},
		{"module right from a module origin", "erika", []func(*http.Request){fromModule}, false},
	}
	h := newAdminHandler(t, rights)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := get(h, tt.account, tt.mods...)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
				t.Fatal(err)
			}
			_, has := raw["admin"]
			if has != tt.want {
				t.Fatalf("admin present = %v, want %v: %s", has, tt.want, rec.Body)
			}
			if tt.want && string(raw["admin"]) != `{"url":"`+adminURL+`"}` {
				t.Fatalf("admin = %s", raw["admin"])
			}
			// Never the rights themselves.
			for _, leak := range []string{"core.", "kasse.buchen", "imkerei.voelker"} {
				if strings.Contains(rec.Body.String(), leak) {
					t.Errorf("answer contains %q: %s", leak, rec.Body)
				}
			}
			validateContract(t, rec.Body.Bytes())
		})
	}
}

func TestAdminEntryWithoutURL(t *testing.T) {
	// Without AdminURL nobody gets the field, not even admin.
	rec := get(newTestHandler(t, testModules()), "admin")
	if strings.Contains(rec.Body.String(), `"admin"`) {
		t.Fatalf("admin without AdminURL: %s", rec.Body)
	}
}

func TestAdminURLMustBeAbsolute(t *testing.T) {
	_, err := NewHandler(Options{CoreURL: coreURL, AdminURL: "/verwaltung", Identifier: fakeIdentifier{}, Accounts: fakeAccounts{}, Rights: fakeRights{}})
	if err == nil {
		t.Fatal("relative admin URL accepted")
	}
}

type failingRights struct{}

func (failingRights) HasRight(context.Context, string, access.Right) (bool, error) {
	return false, errors.New("db gone")
}

func (failingRights) Guest(context.Context, string) (bool, error) { return false, nil }

func (failingRights) GuestHosts(context.Context, string) ([]string, error) { return []string{}, nil }

func (failingRights) HasMember(context.Context, string) (bool, error) { return false, nil }

func TestAdminEntryRightsFail(t *testing.T) {
	h, err := NewHandler(Options{
		CoreURL: coreURL, AdminURL: adminURL, Identifier: fakeIdentifier{},
		Accounts: fakeAccounts{"erika": "Erika"}, Rights: failingRights{}, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	if rec := get(h, "erika"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rec.Code)
	}
}

// scopedRights is fakeRights with access.Scope: scopes holds the
// departments per account and right; fail makes Scope fail.
type scopedRights struct {
	fakeRights
	scopes map[string]map[access.Right][]string
	fail   bool
}

func (s scopedRights) Scope(_ context.Context, id string, r access.Right) (access.Scope, error) {
	if s.fail {
		return access.Scope{}, errors.New("db gone")
	}
	if has, _ := s.HasRight(context.Background(), id, r); has {
		return access.Scope{All: true}, nil
	}
	return access.Scope{Departments: s.scopes[id][r]}, nil
}

func TestAdminEntryScoped(t *testing.T) {
	base := fakeRights{"erika": {"imkerei.voelker.lesen"}, "maria": {string(access.MembersRead)}}
	scopes := map[string]map[access.Right][]string{
		// Klaus leads football: reading members there opens the way.
		"klaus": {access.MembersRead: {"d-fussball", "d-fussball-jugend"}},
		// Writing alone within a scope is not in ScopedAdminRights.
		"erika": {access.MembersWrite: {"d-fussball"}},
	}
	// Club mail to a department is administration, too.
	mailScopes := map[string]map[access.Right][]string{"erika": {access.MailBroadcast: {"d-tennis"}}}
	tests := []struct {
		name    string
		rights  Rights
		account string
		want    bool
	}{
		{"members read for a department", scopedRights{base, scopes, false}, "klaus", true},
		{"only another scoped right", scopedRights{base, scopes, false}, "erika", false},
		{"club mail for a department", scopedRights{base, mailScopes, false}, "erika", true},
		{"no scope", scopedRights{base, scopes, false}, "kassierer", false},
		{"club-wide right", scopedRights{base, scopes, false}, "maria", true},
		{"scope fails: no tile, still 200", scopedRights{base, scopes, true}, "klaus", false},
		{"rights without Scope", base, "klaus", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := get(newAdminHandler(t, tt.rights), tt.account)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
				t.Fatal(err)
			}
			if _, has := raw["admin"]; has != tt.want {
				t.Fatalf("admin present = %v, want %v: %s", has, tt.want, rec.Body)
			}
			// Neither rights nor departments leave the core here.
			for _, leak := range []string{"core.", "d-fussball"} {
				if strings.Contains(rec.Body.String(), leak) {
					t.Errorf("answer contains %q: %s", leak, rec.Body)
				}
			}
			validateContract(t, rec.Body.Bytes())
		})
	}
}

// validateContract checks body against sdk/contracts/topbar.v1.json with
// the few JSON Schema keywords the contract uses.
func validateContract(t *testing.T, body []byte) {
	t.Helper()
	var doc any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	if err := checkSchema(contractSchema(t), doc, "$"); err != nil {
		t.Fatalf("answer does not fit topbar.v1: %v\n%s", err, body)
	}
}

// contractSchema reads sdk/contracts/topbar.v1.json.
func contractSchema(t *testing.T) any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "contracts", "topbar.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	return schema
}

func checkSchema(schema, v any, at string) error {
	s, ok := schema.(map[string]any)
	if !ok {
		if b, ok := schema.(bool); ok && !b {
			return fmt.Errorf("%s: not allowed", at)
		}
		return nil
	}
	switch s["type"] {
	case "object":
		obj, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: not an object", at)
		}
		req, _ := s["required"].([]any)
		for _, k := range req {
			if _, ok := obj[k.(string)]; !ok {
				return fmt.Errorf("%s: %s missing", at, k)
			}
		}
		props, _ := s["properties"].(map[string]any)
		names, _ := s["propertyNames"].(map[string]any)
		for k, child := range obj {
			if enum, ok := names["enum"].([]any); ok && !slices.Contains(enum, any(k)) {
				return fmt.Errorf("%s: property %q not allowed", at, k)
			}
			if p, ok := props[k]; ok {
				if err := checkSchema(p, child, at+"."+k); err != nil {
					return err
				}
			} else if ap, ok := s["additionalProperties"]; ok {
				if err := checkSchema(ap, child, at+"."+k); err != nil {
					return err
				}
			} else if props != nil {
				// The contract allows unknown properties for readers, but
				// the core must only send what it documents.
				return fmt.Errorf("%s: property %q is not in the contract", at, k)
			}
		}
	case "array":
		arr, ok := v.([]any)
		if !ok {
			return fmt.Errorf("%s: not an array", at)
		}
		for i, item := range arr {
			if err := checkSchema(s["items"], item, fmt.Sprintf("%s[%d]", at, i)); err != nil {
				return err
			}
		}
	case "string":
		str, ok := v.(string)
		if !ok {
			return fmt.Errorf("%s: not a string", at)
		}
		if p, ok := s["pattern"].(string); ok && !regexp.MustCompile(p).MatchString(str) {
			return fmt.Errorf("%s: %q does not match %s", at, str, p)
		}
		if enum, ok := s["enum"].([]any); ok && !slices.Contains(enum, any(str)) {
			return fmt.Errorf("%s: %q is not one of %v", at, str, enum)
		}
	case "integer":
		n, ok := v.(float64)
		if !ok || n != float64(int64(n)) {
			return fmt.Errorf("%s: not an integer", at)
		}
		if m, ok := s["minimum"].(float64); ok && n < m {
			return fmt.Errorf("%s: below %v", at, m)
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("%s: not a boolean", at)
		}
	}
	if c, ok := s["const"]; ok && c != v {
		return fmt.Errorf("%s: %v is not %v", at, v, c)
	}
	return nil
}

// countingScoper counts the calls of Scope and fails while fail is set.
type countingScoper struct {
	fakeRights
	calls int
	fail  bool
}

func (c *countingScoper) Scope(_ context.Context, id string, r access.Right) (access.Scope, error) {
	c.calls++
	if c.fail {
		return access.Scope{}, errors.New("db gone")
	}
	if r == access.MembersRead {
		return access.Scope{Departments: []string{"d-fussball"}}, nil
	}
	return access.Scope{}, nil
}

func TestAdminEntryScopeCache(t *testing.T) {
	now := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	sc := &countingScoper{fakeRights: fakeRights{}}
	h, err := NewHandler(Options{
		CoreURL: coreURL, AdminURL: adminURL, Modules: testModules(), Identifier: fakeIdentifier{},
		Accounts: fakeAccounts{"klaus": "Klaus"}, Rights: sc, Logger: slog.New(slog.DiscardHandler),
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	tile := func() bool {
		t.Helper()
		e, err := h.admin(context.Background(), "klaus")
		if err != nil {
			t.Fatal(err)
		}
		return e != nil
	}
	steps := []struct {
		name      string
		advance   time.Duration
		fail      bool
		wantTile  bool
		wantCalls int
	}{
		{"first call asks", 0, false, true, 1},
		{"within 30 s from memory", ScopeCacheTTL - time.Second, false, true, 1},
		{"after 30 s asks again", time.Second, false, true, 2},
		{"a failure is no tile", ScopeCacheTTL, true, false, 3},
		{"and is not kept", 0, false, true, 4},
	}
	for _, s := range steps {
		now = now.Add(s.advance)
		sc.fail = s.fail
		if got := tile(); got != s.wantTile || sc.calls != s.wantCalls {
			t.Fatalf("%s: tile %v, calls %d; want %v, %d", s.name, got, sc.calls, s.wantTile, s.wantCalls)
		}
	}
}

func TestAdminEntryScopeCacheBounded(t *testing.T) {
	now := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	sc := &countingScoper{fakeRights: fakeRights{}}
	h, err := NewHandler(Options{
		CoreURL: coreURL, AdminURL: adminURL, Identifier: fakeIdentifier{}, Accounts: fakeAccounts{},
		Rights: sc, Logger: slog.New(slog.DiscardHandler), Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := range ScopeCacheMax + 500 {
		if i == ScopeCacheMax/2 {
			// The older half expires: making room drops those first.
			now = now.Add(ScopeCacheTTL)
		}
		if _, err := h.admin(context.Background(), fmt.Sprintf("acc-%d", i)); err != nil {
			t.Fatal(err)
		}
		if n := len(h.scoped); n > ScopeCacheMax {
			t.Fatalf("after %d accounts the memory holds %d", i+1, n)
		}
	}
	// The newest account is still remembered.
	calls := sc.calls
	if _, err := h.admin(context.Background(), fmt.Sprintf("acc-%d", ScopeCacheMax+499)); err != nil || sc.calls != calls {
		t.Fatalf("newest account asked again: %v, calls %d → %d", err, calls, sc.calls)
	}
}
