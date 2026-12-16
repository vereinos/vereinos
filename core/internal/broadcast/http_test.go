package broadcast

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	vmail "github.com/vereinos/vereinos/core/internal/mail"
)

var update = flag.Bool("update", false, "write the golden files to testdata")

type api struct {
	t *testing.T
	h http.Handler
}

func (f *fixture) api(a auth) api {
	f.t.Helper()
	h, err := NewHandler(f.svc, a, a)
	if err != nil {
		f.t.Fatal(err)
	}
	return api{t: f.t, h: h}
}

func (a api) do(method, path string, body any) (int, map[string]any) {
	a.t.Helper()
	var r *http.Request
	if body == nil {
		r = httptest.NewRequest(method, path, nil)
	} else {
		b, err := json.Marshal(body)
		if err != nil {
			a.t.Fatal(err)
		}
		r = httptest.NewRequest(method, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func fresh(id string, sc access.Scope) auth {
	return auth{p: access.Principal{ID: id, Fresh: true}, sc: sc}
}

// AC 2 over HTTP: 404 outside the scope, 403 without the right,
// reauth_required without a fresh session.
func TestHTTPAccess(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	other := f.dept("Tennis", "")
	scoped := access.Scope{Departments: []string{c.top, c.sub}}
	dept := map[string]any{"target": map[string]string{"kind": "department", "id": c.top}}
	send := map[string]any{"target": map[string]string{"kind": "department", "id": c.top}, "subject": "s", "text": "t", "lang": "de"}

	for _, tc := range []struct {
		name   string
		a      auth
		method string
		path   string
		body   any
		status int
		code   string
	}{
		{"without the right", auth{err: access.Forbidden(access.MailBroadcast)}, "GET", Prefix, nil, 403, "forbidden"},
		{"without session", auth{err: access.ErrUnauthenticated}, "GET", Prefix + "/targets", nil, 401, "unauthenticated"},
		{"not fresh", auth{p: access.Principal{ID: sender.ID}, sc: scoped}, "POST", Prefix, send, 403, "reauth_required"},
		{"other department", fresh(sender.ID, scoped), "POST", Prefix + "/preview",
			map[string]any{"target": map[string]string{"kind": "department", "id": other}}, 404, "not_found"},
		{"group with a scope", fresh(sender.ID, scoped), "POST", Prefix,
			map[string]any{"target": map[string]string{"kind": "group", "id": c.top}, "subject": "s", "text": "t", "lang": "de"}, 404, "not_found"},
		{"unknown", fresh(sender.ID, scoped), "POST", Prefix,
			map[string]any{"target": map[string]string{"kind": "department", "id": "00000000-0000-4000-8000-000000000000"}, "subject": "s", "text": "t", "lang": "de"}, 404, "not_found"},
		{"subject with line break", fresh(sender.ID, scoped), "POST", Prefix,
			map[string]any{"target": map[string]string{"kind": "department", "id": c.top}, "subject": "a\r\nBcc: x@y.example", "text": "t", "lang": "de"}, 400, "invalid"},
		{"text too long", fresh(sender.ID, scoped), "POST", Prefix,
			map[string]any{"target": map[string]string{"kind": "department", "id": c.top}, "subject": "s", "text": strings.Repeat("x", MaxTextLen+1), "lang": "de"}, 400, "invalid"},
		{"preview", fresh(sender.ID, scoped), "POST", Prefix + "/preview", dept, 200, ""},
		{"send", fresh(sender.ID, scoped), "POST", Prefix, send, 202, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, body := f.api(tc.a).do(tc.method, tc.path, tc.body)
			if status != tc.status || (tc.code != "" && body["error"] != tc.code) {
				t.Fatalf("%d %v", status, body)
			}
		})
	}
	status, body := f.api(fresh(sender.ID, scoped)).do("POST", Prefix+"/preview", dept)
	if status != 200 || body["recipients"] != 2.0 || body["no_address"] != 1.0 || body["objected"] != 1.0 {
		t.Fatalf("preview: %d %v", status, body)
	}
	status, body = f.api(fresh(sender.ID, scoped)).do("GET", Prefix+"/targets", nil)
	if status != 200 || len(body["departments"].([]any)) != 2 || len(body["groups"].([]any)) != 0 || body["mailbox"] != "ready" {
		t.Fatalf("targets: %d %v", status, body)
	}
	// Another account with a scope sees its own runs only and cannot cancel.
	status, body = f.api(fresh("acc-other", scoped)).do("GET", Prefix, nil)
	if status != 200 || len(body["runs"].([]any)) != 0 {
		t.Fatalf("runs of another: %d %v", status, body)
	}
	status, body = f.api(fresh(sender.ID, scoped)).do("GET", Prefix, nil)
	runs := body["runs"].([]any)
	if status != 200 || len(runs) != 1 {
		t.Fatalf("own runs: %d %v", status, body)
	}
	id := runs[0].(map[string]any)["id"].(string)
	if status, _ := f.api(fresh("acc-other", scoped)).do("POST", Prefix+"/"+id+"/cancel", nil); status != 404 {
		t.Fatalf("cancel by another: %d", status)
	}
	if status, _ := f.api(fresh("acc-admin", everyone)).do("POST", Prefix+"/"+id+"/cancel", nil); status != 204 {
		t.Fatalf("cancel club-wide: %d", status)
	}
	if status, body := f.api(fresh("acc-admin", everyone)).do("POST", Prefix+"/"+id+"/cancel", nil); status != 409 || body["error"] != "finished" {
		t.Fatalf("cancel again: %d %v", status, body)
	}
	f.box.configured = false
	if _, body := f.api(fresh(sender.ID, scoped)).do("GET", Prefix+"/targets", nil); body["mailbox"] != "not_configured" {
		t.Fatalf("targets without mailbox: %v", body)
	}
	if status, body := f.api(fresh(sender.ID, scoped)).do("POST", Prefix, send); status != 409 || body["error"] != "not_configured" {
		t.Fatalf("without mailbox: %d %v", status, body)
	}
}

// AC 7: the unsubscribe link sets the objection once; every other token
// gets the same answer; GET changes nothing; the 11th POST in a minute
// from one address is refused.
func TestUnsubscribe(t *testing.T) {
	f := newFixture(t)
	m := f.member("A", "a@example.net", "")
	gone := f.member("B", "b@example.net", "")
	goneToken := f.svc.Token(gone)
	if _, err := f.st.DB().Exec(`DELETE FROM members WHERE id = ?`, gone); err != nil {
		t.Fatal(err)
	}
	token := f.svc.Token(m)
	if got, ok := f.svc.memberOf(token); !ok || got != m {
		t.Fatalf("token does not name the member: %q %v", got, ok)
	}
	foreign := func() string {
		g := newFixture(t)
		g.key[0] ^= 1
		return g.newService().Token(m)
	}()
	tampered := []byte(token)
	tampered[3] ^= 1
	a := f.api(auth{err: access.ErrUnauthenticated})

	// GET is not a route: a link scanner changes nothing.
	for _, p := range []string{UnsubscribePath + "/" + token, UnsubscribePath} {
		if status, _ := a.do("GET", p, nil); status != http.StatusMethodNotAllowed {
			t.Fatalf("GET %d", status)
		}
	}
	for _, tok := range []string{string(tampered), foreign, "", "x", goneToken, strings.Repeat("A", 400)} {
		if status, _ := a.do("POST", UnsubscribePath, map[string]string{"token": tok}); status != 204 {
			t.Fatalf("token %q: %d", tok, status)
		}
	}
	if o, _ := f.svc.ObjectionOf(f.ctx, m); o != nil {
		t.Fatal("objection without a valid token")
	}
	if status, _ := a.do("POST", UnsubscribePath, map[string]string{"token": token}); status != 204 {
		t.Fatalf("valid token: %d", status)
	}
	// One-click of a mail program: form body, no JSON.
	r := httptest.NewRequest("POST", UnsubscribePath+"/"+token, strings.NewReader("List-Unsubscribe=One-Click"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	if w.Code != 204 || w.Body.Len() != 0 {
		t.Fatalf("one-click: %d %q", w.Code, w.Body.String())
	}
	o, err := f.svc.ObjectionOf(f.ctx, m)
	if err != nil || o == nil || o.Source != SourceLink {
		t.Fatalf("objection = %+v, %v", o, err)
	}
	if es := entries(t, f, ActionObjection); len(es) != 1 || es[0].Details["source"] != SourceLink || es[0].Target.ID != m {
		t.Fatalf("audit = %+v", es)
	}
	// Invalid tokens count per address: 5 so far (goneToken is valid), the
	// 6th to 10th pass, the 11th not.
	for i := 6; i <= 10; i++ {
		if status, _ := a.do("POST", UnsubscribePath+"/x", nil); status != 204 {
			t.Fatalf("request %d: %d", i, status)
		}
	}
	if status, body := a.do("POST", UnsubscribePath+"/x", nil); status != 429 || body["error"] != "too_many_requests" {
		t.Fatalf("11th: %d %v", status, body)
	}
	// A valid token from the same address still passes; it counts per
	// member: 2 so far, the 3rd to 10th pass, the 11th not.
	for i := 3; i <= 10; i++ {
		if status, _ := a.do("POST", UnsubscribePath+"/"+token, nil); status != 204 {
			t.Fatalf("valid %d: %d", i, status)
		}
	}
	if status, body := a.do("POST", UnsubscribePath+"/"+token, nil); status != 429 || body["error"] != "too_many_requests" {
		t.Fatalf("valid 11th: %d %v", status, body)
	}
	if es := entries(t, f, ActionObjection); len(es) != 1 {
		t.Fatalf("repeated tokens: %d audit entries", len(es))
	}
	f.clock.advance(time.Minute)
	if status, _ := a.do("POST", UnsubscribePath+"/x", nil); status != 204 {
		t.Fatalf("a minute later: %d", status)
	}
}

// Many members of one mail provider unsubscribe at once from the same
// address; a flood of invalid tokens from other addresses fills the
// address limiter. Neither refuses a valid token.
func TestUnsubscribeValidNotLimitedPerAddress(t *testing.T) {
	f := newFixture(t)
	h, err := NewHandler(f.svc, auth{err: access.ErrUnauthenticated}, auth{err: access.ErrUnauthenticated})
	if err != nil {
		t.Fatal(err)
	}
	a := api{t: t, h: h}
	hh := h.(*handler)
	hh.addrs.maxKeys, hh.members.maxKeys = 3, 3
	for i := range 3 {
		r := httptest.NewRequest("POST", UnsubscribePath+"/x", nil)
		r.RemoteAddr = fmt.Sprintf("198.51.100.%d:1234", i+1)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 204 {
			t.Fatalf("invalid %d: %d", i, w.Code)
		}
	}
	// Full: a new address with an invalid token is refused.
	if status, _ := a.do("POST", UnsubscribePath+"/x", nil); status != 429 {
		t.Fatalf("invalid with full limiter: %d", status)
	}
	for i := range 2 * unsubscribePerMin {
		m := f.member(fmt.Sprintf("M%d", i), fmt.Sprintf("m%d@example.net", i), "")
		if status, _ := a.do("POST", UnsubscribePath+"/"+f.svc.Token(m), nil); status != 204 {
			t.Fatalf("member %d: %d", i, status)
		}
		if o, err := f.svc.ObjectionOf(f.ctx, m); err != nil || o == nil {
			t.Fatalf("member %d: no objection (%v)", i, err)
		}
	}
}

// AC 9: neither the log, the audit log nor the list of runs holds an
// address, subject, text or token.
func TestNoContentLeaks(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	f := newFixture(t)
	f.svc.logger = slog.Default()
	c := f.club()
	tries := 0
	f.box.fail = func(vmail.Message) error {
		if tries++; tries == 1 {
			return &vmail.SendError{Code: vmail.CodeRecipientRejected}
		}
		return nil
	}
	a := f.api(fresh(sender.ID, everyone))
	if status, _ := a.do("POST", Prefix, map[string]any{"target": map[string]string{"kind": "department", "id": c.top},
		"subject": "Geheimer Betreff", "text": "Geheimer Text", "lang": "de"}); status != 202 {
		t.Fatal(status)
	}
	f.drain(f.svc)
	_, _ = a.do("POST", UnsubscribePath+"/"+f.svc.Token(c.a), nil)
	_, list := a.do("GET", Prefix, nil)
	listJSON, _ := json.Marshal(list)
	rs, err := f.log.List(f.ctx, audit.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	auditJSON, _ := json.Marshal(rs)
	if !strings.Contains(string(auditJSON), ActionDone) || !strings.Contains(logs.String(), "recipient_rejected") {
		t.Fatalf("nothing recorded: %s\n%s", auditJSON, logs.String())
	}
	for _, secret := range []string{"anna@example.net", "ben@example.net", "Geheimer", f.svc.Token(c.a), f.svc.Token(c.b)} {
		for name, out := range map[string]string{"log": logs.String(), "audit": string(auditJSON), "list": string(listJSON)} {
			if strings.Contains(out, secret) {
				t.Errorf("%s holds %q", name, secret)
			}
		}
	}
}

var messageID = regexp.MustCompile(`(?m)^Message-ID: <[0-9a-f]{32}@`)

// AC 8: the mail of a run byte for byte, in German and English, with the
// headers of RFC 8058.
func TestMessageGolden(t *testing.T) {
	for _, lang := range []string{"de", "en"} {
		t.Run(lang, func(t *testing.T) {
			page := "https://verein.example/abmelden#TOKEN"
			api := "https://verein.example/api/v1/mail/unsubscribe/TOKEN"
			m := Compose(lang, "TSV Musterstadt", "Fußball / Jugend", "Training am Samstag", "Hallo,\n\ndas Training beginnt um 10 Uhr.\n", page, api)
			m.To = "anna@example.net"
			b, err := vmail.Format(mail.Address{Name: "TSV Musterstadt", Address: "verein@verein.example"}, m, time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC))
			if err != nil {
				t.Fatal(err)
			}
			got := messageID.ReplaceAllString(string(b), "Message-ID: <00000000000000000000000000000000@")
			for _, h := range []string{"List-Unsubscribe: <" + api + ">\r\n", "List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n"} {
				if !strings.Contains(got, h) {
					t.Errorf("missing %q", h)
				}
			}
			if strings.Contains(strings.ReplaceAll(got, "\r\n", ""), "\n") {
				t.Error("a line ends without CR")
			}
			// The file has LF line ends (.gitattributes); the mail has CRLF.
			got = strings.ReplaceAll(got, "\r\n", "\n")
			path := filepath.Join("testdata", "broadcast-"+lang+".golden.eml")
			if *update {
				if err := os.MkdirAll("testdata", 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("mail differs from %s:\n%s", path, got)
			}
		})
	}
	// Without https there is no List-Unsubscribe; the link stays in the text.
	m := Compose("de", "", "", "s", "t", "http://127.0.0.1:8300/abmelden#T", "")
	if m.Unsubscribe != "" || !strings.Contains(m.Text, "http://127.0.0.1:8300/abmelden#T") || !strings.Contains(m.Text, "Empfängerkreis gelöscht") {
		t.Fatalf("message = %+v", m)
	}
}

// The answer to a reached limit names that limit.
func TestCreateRateLimitedNamesLimit(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	for range MaxQueued {
		f.create(everyone, Target{TargetDepartment, c.top})
	}
	a := f.api(fresh(sender.ID, everyone))
	status, body := a.do("POST", Prefix, map[string]any{"target": map[string]string{"kind": "department", "id": c.top},
		"subject": "s", "text": "t", "lang": "de"})
	fields, _ := body["fields"].(map[string]any)
	if status != 429 || body["error"] != "rate_limited" || fields["limit"] != LimitQueued {
		t.Fatalf("%d %v", status, body)
	}
}
