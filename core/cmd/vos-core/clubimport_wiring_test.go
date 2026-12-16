package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/ai"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/clubimport"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// The import through the real handler: preview and import with the fresh
// session of the set-up, the wizard state on the desk of whoever saved it,
// "Not now", and the purge of old states.
func TestClubImportWiring(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	klaus, _, _ := invited(t, h, admin, "Klaus")

	post := func(path string, fields map[string]string) (int, map[string]any) {
		t.Helper()
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		for k, v := range fields {
			if err := mw.WriteField(k, v); err != nil {
				t.Fatal(err)
			}
		}
		fw, err := mw.CreateFormFile("file", "mitglieder.csv")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write([]byte("Vorname;Nachname;Eintritt\nErika;Muster;03.02.2021\n"))
		if err := mw.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", path, &b)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Origin", admin.origin)
		req.AddCookie(&http.Cookie{Name: admin.cookie.Name, Value: admin.cookie.Value})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s without no-store", path)
		}
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	status, preview := post(clubimport.Prefix+"/members/preview", nil)
	if status != http.StatusOK || preview["new"] != float64(1) {
		t.Fatalf("preview: %d %v", status, preview)
	}
	status, done := post(clubimport.Prefix+"/members", map[string]string{"digest": preview["digest"].(string)})
	if status != http.StatusOK || done["created"] != float64(1) {
		t.Fatalf("import: %d %v", status, done)
	}
	// Klaus is a member as well.
	list, err := c.members.List(ctx, members.ListOptions{Status: members.StatusAll})
	if err != nil || len(list) != 2 || list[0].GivenName != "Erika" || list[0].JoinedOn != "2021-02-03" {
		t.Fatalf("register: %+v %v", list, err)
	}
	klaus.want(klaus.do("GET", clubimport.Prefix+"/wizard", nil), http.StatusForbidden)

	importCard := func() []map[string]any {
		t.Helper()
		var out []map[string]any
		for _, w := range wizards(t, admin.want(admin.do("GET", desk.Prefix, nil), http.StatusOK)) {
			if w["source"] == clubimport.DeskSourceKey {
				out = append(out, w)
			}
		}
		return out
	}
	if got := importCard(); len(got) != 0 {
		t.Fatalf("card without state: %v", got)
	}
	// "Later" stores the state, the desk shows "Continue import".
	state := map[string]any{"step": 1, "sep": ";", "mapping": map[string]string{"given_name": "Vorname"}}
	admin.want(admin.do("PUT", clubimport.Prefix+"/wizard", state), http.StatusOK)
	got := importCard()
	if len(got) != 1 || got[0]["url"] != clubimport.PagePath {
		t.Fatalf("card: %v", got)
	}
	if step, _ := got[0]["step"].(map[string]any); step["done"] != float64(1) || step["total"] != float64(3) {
		t.Fatalf("card step: %v", got[0])
	}
	// "Not now" deletes it.
	admin.want(admin.do("DELETE", clubimport.Prefix+"/wizard", nil), http.StatusNoContent)
	if got := importCard(); len(got) != 0 {
		t.Fatalf("card after delete: %v", got)
	}

	// The purge deletes states older than 90 days.
	admin.want(admin.do("PUT", clubimport.Prefix+"/wizard", state), http.StatusOK)
	old := time.Now().Add(-clubimport.WizardTTL - time.Hour).UTC().Format(time.RFC3339)
	if _, err := c.st.DB().ExecContext(ctx, `UPDATE import_wizard SET updated_at = ?`, old); err != nil {
		t.Fatal(err)
	}
	if err := clubImportPurgeJob(c).run(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := c.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM import_wizard`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d states after the purge (%v)", n, err)
	}
}

// The AI suggestion through the real handler and the real AI gateway
// against a loopback fake provider: unavailable without a setup or
// without the task, with them a mapping with the headers mapped back,
// one ai.call by the user and nothing stored.
func TestClubImportSuggestionWiring(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	if _, err := c.members.Create(ctx, audit.Actor{Type: audit.ActorUser, ID: adminID}, members.NewMember{GivenName: "Kai", FamilyName: "Kowalczyk", JoinedOn: "2020-01-01"}); err != nil {
		t.Fatal(err)
	}

	var requests atomic.Int32
	var mu sync.Mutex
	var lastBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		lastBody = string(b)
		mu.Unlock()
		tokens := regexp.MustCompile(`⟨P[0-9]+⟩`).FindAllString(string(b), -1)
		content := `{"joined_on":"Eintritt"}`
		if len(tokens) > 0 {
			content = `{"family_name":"` + tokens[0] + `","joined_on":"Eintritt"}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "fake", "choices": []any{map[string]any{"message": map[string]any{"content": content}}}})
	}))
	t.Cleanup(srv.Close)

	file := "Mitgliedsname;Eintritt;Notiz Kowalczyk\nAnna Müller;01.02.2020;x\n"
	suggest := func(confirmed string) (int, map[string]any) {
		t.Helper()
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		if err := mw.WriteField("header_confirmed", confirmed); err != nil {
			t.Fatal(err)
		}
		fw, err := mw.CreateFormFile("file", "mitglieder.csv")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write([]byte(file))
		if err := mw.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", clubimport.Prefix+"/members/suggestion", &b)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Origin", admin.origin)
		req.AddCookie(&http.Cookie{Name: admin.cookie.Name, Value: admin.cookie.Value})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	unavailable := func(when string) {
		t.Helper()
		st := admin.want(admin.do("GET", clubimport.Prefix+"/suggestion", nil), http.StatusOK)
		if st.body["available"] != false || st.body["host"] != "" {
			t.Fatalf("%s: status %v", when, st.body)
		}
		if status, out := suggest(""); status != http.StatusConflict || out["error"] != "ai_unavailable" {
			t.Fatalf("%s: %d %v", when, status, out)
		}
		if n := requests.Load(); n != 0 {
			t.Fatalf("%s: %d requests to the provider", when, n)
		}
	}
	unavailable("without a setup")
	cli := audit.Actor{Type: audit.ActorSystem, ID: "cli"}
	if _, err := c.ai.Set(ctx, cli, ai.Input{BaseURL: srv.URL + "/v1", Model: "m", Country: ai.CountryLocal, Tasks: []string{ai.TaskImportMapping}}); err != nil {
		t.Fatal(err)
	}
	// The setup cannot leave out every task; the table can.
	if _, err := c.st.DB().ExecContext(ctx, `UPDATE ai_settings SET tasks = '[]'`); err != nil {
		t.Fatal(err)
	}
	unavailable("without the task")
	if _, err := c.st.DB().ExecContext(ctx, `UPDATE ai_settings SET tasks = '["`+ai.TaskImportMapping+`"]'`); err != nil {
		t.Fatal(err)
	}
	st := admin.want(admin.do("GET", clubimport.Prefix+"/suggestion", nil), http.StatusOK)
	if st.body["available"] != true || st.body["host"] != strings.TrimPrefix(srv.URL, "http://") || st.body["country"] != ai.CountryLocal || st.body["third_country"] != false {
		t.Fatalf("status %v", st.body)
	}
	stored := func() string {
		t.Helper()
		var s string
		if err := c.st.DB().QueryRowContext(ctx, `SELECT (SELECT count(*) FROM import_wizard) || '/' || (SELECT group_concat(id || given_name || family_name, ',') FROM members)`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := stored()
	status, out := suggest("")
	mapping, _ := out["mapping"].(map[string]any)
	if status != http.StatusOK || len(mapping) != 2 || mapping["family_name"] != "Mitgliedsname" || mapping["joined_on"] != "Eintritt" {
		t.Fatalf("suggestion: %d %v", status, out)
	}
	mu.Lock()
	body := lastBody
	mu.Unlock()
	for _, v := range []string{"Mitgliedsname", "Kowalczyk", "Notiz", "Anna", "Müller", "2020"} {
		if strings.Contains(body, v) {
			t.Fatalf("%q in the request to the provider:\n%s", v, body)
		}
	}
	recs, err := c.audit.List(ctx, audit.Filter{Action: ai.ActionCall})
	if err != nil || len(recs) != 1 || recs[0].Actor != (audit.Actor{Type: audit.ActorUser, ID: adminID}) || recs[0].Details["outcome"] != ai.OutcomeOK {
		t.Fatalf("audit %+v %v", recs, err)
	}
	if after := stored(); after != before {
		t.Fatalf("store changed: %q → %q", before, after)
	}
}

// aiSuggester turns the errors of the gateway into those of clubimport.
func TestAISuggesterErrors(t *testing.T) {
	ctx := context.Background()
	by := audit.Actor{Type: audit.ActorUser, ID: "aaaaaaaa-0000-4000-8000-000000000001"}
	header, rows := []string{"Vorname", "Eintritt"}, [][]string{{"Anna", "01.02.2020"}}
	release := make(chan struct{})
	entered := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/error/chat/completions":
			http.Error(w, "quota", http.StatusTooManyRequests)
		case "/invalid/chat/completions":
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"shoe_size\":\"Vorname\"}"}}]}`))
		case "/slow/chat/completions":
			<-release
		case "/busy/chat/completions":
			entered <- struct{}{}
			<-release
		}
	}))
	// Cleanups run last first: release the slow handlers, then close.
	t.Cleanup(srv.Close)
	var once sync.Once
	releaseAll := func() { once.Do(func() { close(release) }) }
	t.Cleanup(releaseAll)
	newSuggester := func(path string, opts ai.Options) aiSuggester {
		t.Helper()
		st := storetest.New(t)
		log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
		if err != nil {
			t.Fatal(err)
		}
		opts.Key = make([]byte, ai.KeySize)
		svc, err := ai.New(st, log, opts)
		if err != nil {
			t.Fatal(err)
		}
		if path != "" {
			if _, err := svc.Set(ctx, by, ai.Input{BaseURL: srv.URL + path, Model: "m", Country: ai.CountryLocal, Tasks: []string{ai.TaskImportMapping}}); err != nil {
				t.Fatal(err)
			}
		}
		return aiSuggester{svc}
	}
	for name, tc := range map[string]struct {
		path string
		opts ai.Options
		want error
	}{
		"no setup":       {"", ai.Options{}, clubimport.ErrSuggestUnavailable},
		"provider error": {"/error", ai.Options{}, clubimport.ErrSuggestFailed},
		"invalid answer": {"/invalid", ai.Options{}, clubimport.ErrSuggestFailed},
		"too large":      {"/invalid", ai.Options{MaxRequest: 100}, clubimport.ErrSuggestFailed},
		"timeout":        {"/slow", ai.Options{Timeout: 50 * time.Millisecond}, clubimport.ErrSuggestTimeout},
	} {
		t.Run(name, func(t *testing.T) {
			m, err := newSuggester(tc.path, tc.opts).Suggest(ctx, by, header, rows, true, nil)
			if !errors.Is(err, tc.want) || m != nil {
				t.Fatalf("%v %v, want %v", m, err, tc.want)
			}
		})
	}
	t.Run("busy", func(t *testing.T) {
		sg := newSuggester("/busy", ai.Options{MaxParallel: 1, Timeout: 5 * time.Second})
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, _ = sg.Suggest(ctx, by, header, rows, true, nil)
		}()
		<-entered
		_, err := sg.Suggest(ctx, by, header, rows, true, nil)
		releaseAll()
		<-done
		if !errors.Is(err, clubimport.ErrSuggestBusy) {
			t.Fatalf("err %v", err)
		}
	})
}

// A failing read of the settings is an error with context, not "unavailable".
func TestAiSuggesterStatusError(t *testing.T) {
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := ai.New(st, log, ai.Options{Key: make([]byte, ai.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := aiSuggester{svc}.Status(context.Background())
	if err == nil || !strings.HasPrefix(err.Error(), "ai settings: ") || got.Available {
		t.Fatalf("%+v %v", got, err)
	}
}
