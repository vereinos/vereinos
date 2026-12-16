package clubimport

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
)

const (
	statusPath  = Prefix + "/suggestion"
	suggestPath = Prefix + "/members/suggestion"
)

// fakeSuggester records what Suggest got and answers with mapping or err.
type fakeSuggester struct {
	status  SuggestStatus
	mapping Mapping
	err     error

	mu    sync.Mutex
	calls []suggestCall
}

type suggestCall struct {
	by        audit.Actor
	header    []string
	rows      [][]string
	confirmed bool
	known     []string
}

func (f *fakeSuggester) Status(context.Context) (SuggestStatus, error) { return f.status, nil }

func (f *fakeSuggester) Suggest(_ context.Context, by audit.Actor, header []string, rows [][]string, confirmed bool, known []string) (Mapping, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, suggestCall{by, header, rows, confirmed, known})
	return f.mapping, f.err
}

func (f *fakeSuggester) called() []suggestCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

var availableStatus = SuggestStatus{Available: true, Recipient: "Mistral AI SAS", Host: "api.mistral.ai", Country: "FR"}

// withSuggester rebuilds service and handler of e with sg (none if nil).
func (e *env) withSuggester(sg Suggester) {
	e.t.Helper()
	opts := Options{Store: e.st, Members: e.members, Now: func() time.Time { return e.now },
		Logger: slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	if sg != nil {
		opts.Suggester = sg
	}
	var err error
	if e.s, err = New(opts); err != nil {
		e.t.Fatal(err)
	}
	if e.h, err = NewHandler(e.s, e.auth); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) suggestionStatus(account string) (int, map[string]any) {
	e.t.Helper()
	rec := e.send(account, false, "GET", statusPath, nil, "")
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// The status names the provider only while the suggestion is available.
func TestSuggestionStatus(t *testing.T) {
	for name, tc := range map[string]struct {
		sg   Suggester
		want string
	}{
		"no suggester": {nil, `{"available":false,"recipient":"","host":"","country":"","third_country":false}`},
		"unavailable": {&fakeSuggester{status: SuggestStatus{Recipient: "X", Host: "h", Country: "US", ThirdCountry: true}},
			`{"available":false,"recipient":"","host":"","country":"","third_country":false}`},
		"available": {&fakeSuggester{status: availableStatus},
			`{"available":true,"recipient":"Mistral AI SAS","host":"api.mistral.ai","country":"FR","third_country":false}`},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.withSuggester(tc.sg)
			rec := e.send(admin, false, "GET", statusPath, nil, "")
			if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != tc.want {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
		})
	}
}

// Without a suggester or with an unavailable one the suggestion is 409
// ai_unavailable, and Suggest is never asked (acceptance 5).
func TestSuggestionUnavailable(t *testing.T) {
	file := "Vorname;Nachname;Eintritt\nErika;Muster;2020-01-01\n"
	t.Run("no suggester", func(t *testing.T) {
		e := newEnv(t)
		if rec := e.post(suggestPath, form{file: file}); rec.Code != http.StatusConflict || errorCode(t, rec) != "ai_unavailable" {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("unavailable", func(t *testing.T) {
		e := newEnv(t)
		sg := &fakeSuggester{status: SuggestStatus{Host: "h"}}
		e.withSuggester(sg)
		if rec := e.post(suggestPath, form{file: file}); rec.Code != http.StatusConflict || errorCode(t, rec) != "ai_unavailable" {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		if n := len(sg.called()); n != 0 {
			t.Fatalf("%d calls", n)
		}
	})
	t.Run("disabled meanwhile", func(t *testing.T) {
		e := newEnv(t)
		e.withSuggester(&fakeSuggester{status: availableStatus, err: ErrSuggestUnavailable})
		if rec := e.post(suggestPath, form{file: file}); rec.Code != http.StatusConflict || errorCode(t, rec) != "ai_unavailable" {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	})
}

// The suggestion gets the header, at most SampleRows rows, the
// confirmation and the names of members in the header; it stores nothing.
func TestSuggestion(t *testing.T) {
	e := newEnv(t)
	e.add("Kai", "Kowalczyk", "2019-01-01", "")
	e.add("Erika", "Muster", "2020-01-01", "")
	sg := &fakeSuggester{status: availableStatus, mapping: Mapping{"given_name": "Rufname", "family_name": "Beitrag Kowalczyk"}}
	e.withSuggester(sg)
	file := "Rufname;Beitrag Kowalczyk;Seit\n" + strings.Repeat("Anna;Meier;01.01.2020\n", SampleRows+2)
	before := e.snapshot()
	for _, tc := range []struct {
		confirmed string
		want      bool
	}{{"", false}, {"true", true}} {
		f := form{file: file, extra: map[string]string{"header_confirmed": tc.confirmed}}
		rec := e.post(suggestPath, f)
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"mapping":{"family_name":"Beitrag Kowalczyk","given_name":"Rufname"}}` {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		calls := sg.called()
		c := calls[len(calls)-1]
		if c.confirmed != tc.want || c.by != by || !slices.Equal(c.header, []string{"Rufname", "Beitrag Kowalczyk", "Seit"}) ||
			len(c.rows) != SampleRows || !slices.Equal(c.known, []string{"Kowalczyk"}) {
			t.Fatalf("call %+v", c)
		}
	}
	if e.snapshot() != before {
		t.Fatal("the suggestion changed the store")
	}
	var n int
	if err := e.st.DB().QueryRow(`SELECT count(*) FROM import_wizard`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d wizard states (%v)", n, err)
	}
	// The separator of the request counts.
	rec := e.post(suggestPath, form{file: "A,B\nx,y\n", sep: ptr(",")})
	if c := sg.called(); rec.Code != http.StatusOK || !slices.Equal(c[len(c)-1].header, []string{"A", "B"}) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

// Failures of the AI answer with their code; neither the answer nor the
// log holds a header or a value (acceptance 7).
func TestSuggestionErrors(t *testing.T) {
	file := "Quirinella;Zwetschgenbaum;01.02.2020\nBartholomäus;Xylander;15.03.2019\n"
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{ErrSuggestBusy, http.StatusServiceUnavailable, "ai_busy"},
		{ErrSuggestTimeout, http.StatusGatewayTimeout, "ai_timeout"},
		{ErrSuggestFailed, http.StatusBadGateway, "ai_failed"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			e := newEnv(t)
			e.withSuggester(&fakeSuggester{status: availableStatus, err: tc.err})
			rec := e.post(suggestPath, form{file: file, extra: map[string]string{"header_confirmed": "true"}})
			if rec.Code != tc.status || strings.TrimSpace(rec.Body.String()) != `{"error":"`+tc.code+`"}` {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if !strings.Contains(e.logs.String(), "code="+tc.code) {
				t.Fatalf("log lacks the code:\n%s", e.logs)
			}
			for _, v := range []string{"Quirinella", "Zwetschgenbaum", "2020", "Bartholomäus", "Xylander"} {
				if strings.Contains(rec.Body.String(), v) || strings.Contains(e.logs.String(), v) {
					t.Fatalf("%q in answer or log:\n%s\n%s", v, rec.Body, e.logs)
				}
			}
		})
	}
}

// Both endpoints need core.members.write (acceptance 8); the suggestion
// takes only file, sep and header_confirmed.
func TestSuggestionAccessAndShape(t *testing.T) {
	e := newEnv(t)
	sg := &fakeSuggester{status: availableStatus, mapping: Mapping{}}
	e.withSuggester(sg)
	file := "Vorname;Nachname;Eintritt\nErika;Muster;2020-01-01\n"
	for _, tc := range []struct {
		account string
		status  int
		code    string
	}{{"", 401, "unauthenticated"}, {reader, 403, "forbidden"}, {other, 403, "forbidden"}} {
		if code, out := e.suggestionStatus(tc.account); code != tc.status || out["error"] != tc.code {
			t.Errorf("status as %q: %d %v", tc.account, code, out)
		}
		body, ct := form{file: file}.body(t)
		if rec := e.send(tc.account, true, "POST", suggestPath, body, ct); rec.Code != tc.status || errorCode(t, rec) != tc.code {
			t.Errorf("suggestion as %q: %d %s", tc.account, rec.Code, rec.Body)
		}
	}
	// No fresh session needed.
	body, ct := form{file: file}.body(t)
	if rec := e.send(admin, false, "POST", suggestPath, body, ct); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"mapping":{}}` {
		t.Fatalf("not fresh: %d %s", rec.Code, rec.Body)
	}
	for name, tc := range map[string]struct {
		f    form
		body string
	}{
		"mapping":       {form{file: file, mapping: `{"given_name":"Vorname"}`}, `{"error":"invalid_body"}`},
		"digest":        {form{file: file, digest: "x"}, `{"error":"invalid_body"}`},
		"confirmed 1":   {form{file: file, extra: map[string]string{"header_confirmed": "1"}}, `{"error":"invalid","fields":{"header_confirmed":"invalid"}}`},
		"no file":       {form{noFile: true}, `{"error":"invalid","fields":{"file":"required"}}`},
		"empty file":    {form{file: ""}, `{"error":"empty_file"}`},
		"bad separator": {form{file: file, sep: ptr("|")}, `{"error":"invalid","fields":{"sep":"unknown"}}`},
	} {
		t.Run(name, func(t *testing.T) {
			if rec := e.post(suggestPath, tc.f); strings.TrimSpace(rec.Body.String()) != tc.body {
				t.Fatalf("%d %s, want %s", rec.Code, rec.Body, tc.body)
			}
		})
	}
	if n := len(sg.called()); n != 1 {
		t.Fatalf("%d calls", n)
	}
	// The preview does not take the confirmation.
	rec := e.post(previewPath, form{file: file, extra: map[string]string{"header_confirmed": "true"}})
	if strings.TrimSpace(rec.Body.String()) != `{"error":"invalid_body"}` {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
}
