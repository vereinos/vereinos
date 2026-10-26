package api_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestLogsHoldNoPersonalData runs a whole flow (sign-in, CRUD, export,
// erase, refused calls) and checks the log: method, route, status and
// duration only, no subject, name, token, coordinates, notes or names of
// apiaries.
func TestLogsHoldNoPersonalData(t *testing.T) {
	// Lines written to the default logger by mistake land here too.
	var fallback bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&fallback, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	e := newEnv(t)
	c := e.signIn(anna)
	secretWords := []string{
		anna.sub, anna.name, "Anna", "Imkerin", c.Value, secret,
		"Lindenhof", "50.8312", "12.9255", "aggressiv", "Ostvolk", "Königin",
	}
	var a idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Lindenhof", "location": "Lindenhof", "latitude": 50.8312, "longitude": 12.9255}), &a)
	var h idJSON
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Ostvolk", "apiaryId": a.ID, "notes": "aggressiv, Königin unbegattet"}), &h)
	e.call(c, "GET", "/api/apiaries", nil)
	e.call(c, "GET", "/api/apiaries/"+a.ID, nil)
	e.call(c, "PATCH", "/api/apiaries/"+a.ID, map[string]any{"location": "Lindenhof Süd"})
	e.call(c, "GET", "/api/hives", nil)
	e.call(c, "GET", "/api/hives/"+h.ID, nil)
	e.call(c, "PATCH", "/api/hives/"+h.ID, map[string]any{"notes": "aggressiv"})
	e.call(c, "POST", "/api/hives", map[string]any{"name": "Ostvolk", "apiaryId": a.ID, "notes": "aggressiv", "oops": 1})
	e.call(c, "DELETE", "/api/hives/"+h.ID, nil)
	e.vosCall("GET", "/vos/export?subject="+anna.sub)
	e.vosCall("GET", "/vos/records")
	e.vosCall("GET", "/vos/health")
	// A refused call token and a failed sign-in.
	r := httptest.NewRequest("GET", "/vos/export?subject="+anna.sub, nil)
	r.Header.Set("Authorization", "Bearer "+e.key.CallToken(t, issuer, clientID, "GET", "/vos/export?subject=other", e.now))
	mustStatus(t, e.do(r), http.StatusUnauthorized)
	loc, login := e.startLogin()
	e.callback(login, e.authorize(loc, anna), "forged", issuer)
	e.call(c, "DELETE", "/api/apiaries/"+a.ID, nil)
	e.vosCall("POST", "/vos/erase?subject="+anna.sub)
	// Erase ended the session.
	mustStatus(t, e.call(c, "GET", "/api/apiaries", nil), http.StatusUnauthorized)
	r = httptest.NewRequest("POST", "/logout", nil)
	r.AddCookie(c)
	r.Header.Set("Origin", moduleURL)
	e.do(r)
	secretWords = append(secretWords, e.issued...)
	secretWords = append(secretWords, loc.Query().Get("state"), loc.Query().Get("nonce"), login.Value)

	logs := e.logs.String() + fallback.String()
	for _, word := range secretWords {
		if word != "" && strings.Contains(logs, word) {
			t.Errorf("log holds %q", word)
		}
	}
	// IDs are no personal data, but the log keeps to route patterns.
	if strings.Contains(logs, a.ID) || strings.Contains(logs, "subject=") {
		t.Error("log holds a path instead of its pattern")
	}
	for _, want := range []string{"route=/api/apiaries", "route=/api/hives/{id}", "route=/vos/export", "status=401", "route=/callback"} {
		if !strings.Contains(logs, want) {
			t.Errorf("log lacks %q", want)
		}
	}
	if t.Failed() {
		t.Logf("log:\n%s", logs)
	}
}
