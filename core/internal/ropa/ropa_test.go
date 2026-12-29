package ropa

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/modcall"
	"vereinos.org/vereinos/core/internal/records"
)

// testSigner hands out a fixed token; the fake modules do not check it.
type testSigner struct{}

func (testSigner) CallToken(moduleID, method, target string, _ []byte) (string, error) {
	return "token", nil
}

var testNow = time.Date(2026, 11, 4, 9, 30, 0, 0, time.UTC)

// fakeModule answers /vos/records; answer overrides the default answer.
type fakeModule struct {
	id     string
	srv    *httptest.Server
	mu     sync.Mutex
	asked  []string
	answer func(w http.ResponseWriter, r *http.Request)
}

func newFakeModule(t *testing.T, id string) *fakeModule {
	t.Helper()
	fm := &fakeModule{id: id}
	fm.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fm.mu.Lock()
		fm.asked = append(fm.asked, r.Method+" "+r.RequestURI)
		fm.mu.Unlock()
		if fm.answer != nil {
			fm.answer(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(recordsBody(id, "notes", "Purpose of "+id))
	}))
	t.Cleanup(fm.srv.Close)
	return fm
}

func (fm *fakeModule) calls() []string {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return append([]string(nil), fm.asked...)
}

func (fm *fakeModule) module() Module {
	return Module{ID: fm.id, Name: map[string]string{"de": "Modul " + fm.id, "en": "Module " + fm.id}, Upstream: fm.srv.URL}
}

func recordsBody(module, id, purpose string) []byte {
	t := func(s string) map[string]string { return map[string]string{"de": s + " (de)", "en": s + " (en)"} }
	b, _ := json.Marshal(map[string]any{"contract": "vos-records.v1", "module": module, "records": []any{map[string]any{
		"id": id, "storage": "notes", "purpose": t(purpose), "data_categories": t("Notes"), "data_subjects": t("Members"),
		"legal_basis": t("Art. 6(1)(b)"), "retention": t("Until erased"), "retention_days": nil, "recipients": t("None"),
	}}})
	return b
}

// recordsBodyV2 is an answer of vos-records.v2 with one record that is
// sent to GB and one that goes nowhere; edit changes the document first.
func recordsBodyV2(module string, edit func(doc map[string]any)) []byte {
	t := func(s string) map[string]string { return map[string]string{"de": s + " (de)", "en": s + " (en)"} }
	rec := func(id string) map[string]any {
		return map[string]any{"id": id, "storage": "browser", "purpose": t("Map"), "data_categories": t("IP address"), "data_subjects": t("Members"),
			"legal_basis": t("Art. 6(1)(b)"), "retention": t("None"), "retention_days": 0, "recipients": t("Tile host"),
			"recipient_categories": []string{}, "third_country_transfers": []any{}}
	}
	tiles, notes := rec("map-tiles"), rec("notes")
	tiles["recipient_categories"] = []string{"third_party"}
	tiles["third_country_transfers"] = []any{map[string]any{"country": "GB", "recipient": t("OpenStreetMap Foundation"), "safeguard": "adequacy", "details": t("Default host")}}
	doc := map[string]any{"contract": "vos-records.v2", "module": module, "toms": []any{t("Map only on a click")}, "records": []any{tiles, notes}}
	if edit != nil {
		edit(doc)
	}
	b, _ := json.Marshal(doc)
	return b
}

func newBuilder(t *testing.T, mods []Module, caller Caller, opts ...func(*Options)) (*Builder, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	o := Options{
		Modules:    func(context.Context) ([]Module, error) { return mods, nil },
		Caller:     caller,
		ClubName:   func(context.Context) (string, error) { return "Imkerverein Musterstadt", nil },
		Controller: func(context.Context) (ControllerSettings, error) { return ControllerSettings{}, nil },
		Now:        func() time.Time { return testNow },
		Logger:     slog.New(slog.NewTextHandler(&logs, nil)),
	}
	if caller == nil {
		o.Caller = modcall.New(testSigner{}, modcall.Options{TotalTimeout: 5 * time.Second})
	}
	for _, f := range opts {
		f(&o)
	}
	b, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return b, &logs
}

func part(t *testing.T, r Register, id string) ModulePart {
	t.Helper()
	for _, p := range r.Modules {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("no part %q in %+v", id, r.Modules)
	return ModulePart{}
}

func TestBuild(t *testing.T) {
	alpha := newFakeModule(t, "alpha")
	gone := newFakeModule(t, "gone")
	// Closing the server would free its port for the next test server, so
	// gone keeps it and drops every connection without an answer instead.
	gone.answer = func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)
			return
		}
		_ = conn.Close()
	}
	liar := newFakeModule(t, "liar")
	liar.answer = func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(recordsBody("alpha", "notes", "SECRET ANSWER TEXT"))
	}
	broken := newFakeModule(t, "broken")
	broken.answer = func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"contract":"vos-records.v1"}`)) }
	b, logs := newBuilder(t, []Module{liar.module(), gone.module(), alpha.module(), broken.module()}, nil)

	r, err := b.Build(context.Background(), "de")
	if err != nil {
		t.Fatal(err)
	}
	if !r.GeneratedAt.Equal(testNow) || r.Lang != "de" || r.Controller.ClubName != "Imkerverein Musterstadt" {
		t.Fatalf("head = %v %q %+v", r.GeneratedAt, r.Lang, r.Controller)
	}
	if r.Core != records.Core || len(r.Core.Records) == 0 || len(r.TOMs) == 0 {
		t.Fatal("core records or measures missing")
	}
	want := []struct{ id, name, status string }{
		{"alpha", "Modul alpha", StatusOK}, {"broken", "Modul broken", StatusInvalid},
		{"gone", "Modul gone", StatusUnreachable}, {"liar", "Modul liar", StatusInvalid},
	}
	if len(r.Modules) != len(want) {
		t.Fatalf("modules = %+v", r.Modules)
	}
	for i, w := range want {
		p := r.Modules[i]
		if p.ID != w.id || p.Name != w.name || p.Status != w.status {
			t.Errorf("module %d = %s %q %s, want %+v", i, p.ID, p.Name, p.Status, w)
		}
		if (p.Status == StatusOK) != (len(p.Records) > 0) || p.Records == nil {
			t.Errorf("%s: records %+v with status %s", p.ID, p.Records, p.Status)
		}
	}
	if got := part(t, r, "alpha").Records[0].Purpose.En; got != "Purpose of alpha (en)" {
		t.Errorf("alpha purpose = %q", got)
	}
	// Modules learn only that /vos/records was called: no subject, no query.
	if got := alpha.calls(); len(got) != 1 || got[0] != "GET "+modcall.RecordsPath {
		t.Errorf("alpha was asked %v", got)
	}
	if strings.Contains(logs.String(), "SECRET") || !strings.Contains(logs.String(), "module=liar") {
		t.Errorf("logs = %s", logs)
	}

	en, err := b.Build(context.Background(), "en")
	if err != nil {
		t.Fatal(err)
	}
	if en.Lang != "en" || part(t, en, "alpha").Name != "Module alpha" {
		t.Errorf("en = %q %q", en.Lang, part(t, en, "alpha").Name)
	}
	if fr, _ := b.Build(context.Background(), "fr"); fr.Lang != "de" {
		t.Errorf("unknown language gave %q", fr.Lang)
	}
}

// callerFunc is a Caller from a function.
type callerFunc func(ctx context.Context, req modcall.Request) (*modcall.Response, error)

func (f callerFunc) Do(ctx context.Context, req modcall.Request) (*modcall.Response, error) {
	return f(ctx, req)
}

func TestModulesThatCannotBeAsked(t *testing.T) {
	var calls atomic.Int32
	caller := callerFunc(func(context.Context, modcall.Request) (*modcall.Response, error) {
		calls.Add(1)
		return nil, errors.New("must not be called")
	})
	b, _ := newBuilder(t, []Module{{ID: "stopped"}, {ID: "Bad ID", Upstream: "http://127.0.0.1:1"}, {ID: "core", Upstream: "http://127.0.0.1:1"}}, caller)
	r, err := b.Build(context.Background(), "de")
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 0 {
		t.Fatalf("%d calls", calls.Load())
	}
	for id, want := range map[string]string{"stopped": StatusUnreachable, "Bad ID": StatusInvalid, "core": StatusInvalid} {
		if p := part(t, r, id); p.Status != want || len(p.Records) != 0 || p.Name != id {
			t.Errorf("%s = %+v, want %s", id, p, want)
		}
	}
}

func TestTooLarge(t *testing.T) {
	big := newFakeModule(t, "big")
	big.answer = func(w http.ResponseWriter, r *http.Request) {
		body := recordsBody("big", "notes", strings.Repeat("x", 3000))
		_, _ = w.Write(append(body[:len(body)-1], []byte(`,"pad":"`+strings.Repeat("y", modcall.MaxRecordsBody)+`"}`)...))
	}
	b, _ := newBuilder(t, []Module{big.module()}, nil)
	r, err := b.Build(context.Background(), "de")
	if err != nil {
		t.Fatal(err)
	}
	if p := part(t, r, "big"); p.Status != StatusTooLarge || len(p.Records) != 0 {
		t.Fatalf("big = %+v", p)
	}
}

func TestHangingModulesHoldTheBuildOnlyUntilTheirLimit(t *testing.T) {
	hang := func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
	t.Run("one module", func(t *testing.T) {
		slow := newFakeModule(t, "slow")
		slow.answer = hang
		alpha := newFakeModule(t, "alpha")
		b, _ := newBuilder(t, []Module{slow.module(), alpha.module()}, nil, func(o *Options) { o.ModuleTimeout = 200 * time.Millisecond })
		start := time.Now()
		r, err := b.Build(context.Background(), "de")
		if err != nil {
			t.Fatal(err)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("build took %s", d)
		}
		if part(t, r, "slow").Status != StatusUnreachable || part(t, r, "alpha").Status != StatusOK {
			t.Fatalf("parts = %+v", r.Modules)
		}
	})
	t.Run("more modules than slots", func(t *testing.T) {
		var mods []Module
		for _, id := range []string{"h1", "h2", "h3", "h4", "h5", "h6"} {
			fm := newFakeModule(t, id)
			fm.answer = hang
			mods = append(mods, fm.module())
		}
		b, _ := newBuilder(t, mods, nil, func(o *Options) { o.ModuleTimeout = 5 * time.Second; o.TotalTimeout = 300 * time.Millisecond })
		start := time.Now()
		r, err := b.Build(context.Background(), "de")
		if err != nil {
			t.Fatal(err)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("build took %s", d)
		}
		for _, p := range r.Modules {
			if p.Status != StatusUnreachable {
				t.Errorf("%s = %s", p.ID, p.Status)
			}
		}
	})
}

func TestBuildFailsOnlyWithoutModulesClubOrController(t *testing.T) {
	fail := errors.New("db down")
	b, _ := newBuilder(t, nil, nil, func(o *Options) { o.Modules = func(context.Context) ([]Module, error) { return nil, fail } })
	if _, err := b.Build(context.Background(), "de"); !errors.Is(err, fail) {
		t.Errorf("modules: %v", err)
	}
	b, _ = newBuilder(t, nil, nil, func(o *Options) { o.ClubName = func(context.Context) (string, error) { return "", fail } })
	if _, err := b.Build(context.Background(), "de"); !errors.Is(err, fail) {
		t.Errorf("club: %v", err)
	}
	b, _ = newBuilder(t, nil, nil, func(o *Options) {
		o.Controller = func(context.Context) (ControllerSettings, error) { return ControllerSettings{}, fail }
	})
	if _, err := b.Build(context.Background(), "de"); !errors.Is(err, fail) {
		t.Errorf("controller: %v", err)
	}
	if _, err := New(Options{}); err == nil {
		t.Error("New without options")
	}
}

func TestRegisterJSON(t *testing.T) {
	b, _ := newBuilder(t, []Module{{ID: "stopped", Name: map[string]string{"en": "Stopped"}}}, nil)
	r, err := b.Build(context.Background(), "de")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		GeneratedAt string `json:"generated_at"`
		Controller  struct {
			ClubName     string   `json:"club_name"`
			DPOAppointed *bool    `json:"dpo_appointed"`
			Missing      []string `json:"missing"`
		} `json:"controller"`
		Core struct {
			Records []json.RawMessage `json:"records"`
		} `json:"core"`
		Modules []struct {
			ID, Name, Status string
			Records          []json.RawMessage `json:"records"`
		} `json:"modules"`
		TOMs []records.Text `json:"toms"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.GeneratedAt != "2026-11-04T09:30:00Z" || got.Controller.ClubName == "" || len(got.Core.Records) == 0 || len(got.TOMs) == 0 {
		t.Fatalf("register = %s", raw)
	}
	if !strings.Contains(string(raw), `"dpo_appointed":null`) || !slices.Equal(got.Controller.Missing, []string{"address", "representation", "contact", "dpo"}) {
		t.Fatalf("controller = %s", raw)
	}
	// The name falls back to any language; records are [] rather than null.
	if len(got.Modules) != 1 || got.Modules[0].Name != "Stopped" || !strings.Contains(string(raw), `"records":[]`) {
		t.Fatalf("modules = %s", raw)
	}
}

// TestBuildV1AndV2: the register takes answers in both contracts, names
// the contract of each and keeps the fields of v2 in its JSON.
func TestBuildV1AndV2(t *testing.T) {
	old := newFakeModule(t, "old")
	answer := func(body []byte) func(w http.ResponseWriter, r *http.Request) {
		return func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(body) }
	}
	fresh := newFakeModule(t, "fresh")
	fresh.answer = answer(recordsBodyV2("fresh", nil))
	bad := map[string]func(doc map[string]any){
		"badcategory": func(doc map[string]any) {
			doc["records"].([]any)[1].(map[string]any)["recipient_categories"] = []string{"SECRET-CATEGORY"}
		},
		"lowercase": func(doc map[string]any) {
			doc["records"].([]any)[0].(map[string]any)["third_country_transfers"].([]any)[0].(map[string]any)["country"] = "gb"
		},
		"notoms":   func(doc map[string]any) { delete(doc, "toms") },
		"v1fields": func(doc map[string]any) { doc["contract"] = "vos-records.v1" },
		"v3":       func(doc map[string]any) { doc["contract"] = "vos-records.v3" },
		"v2without": func(doc map[string]any) {
			delete(doc["records"].([]any)[1].(map[string]any), "third_country_transfers")
		},
	}
	mods := []Module{old.module(), fresh.module()}
	for id, edit := range bad {
		fm := newFakeModule(t, id)
		fm.answer = answer(recordsBodyV2(id, edit))
		mods = append(mods, fm.module())
	}
	b, logs := newBuilder(t, mods, nil)
	r, err := b.Build(context.Background(), "de")
	if err != nil {
		t.Fatal(err)
	}
	if p := part(t, r, "old"); p.Status != StatusOK || p.Contract != "vos-records.v1" || len(p.TOMs) != 0 || p.TOMs == nil || p.Records[0].RecipientCategories != nil {
		t.Errorf("old = %+v", p)
	}
	p := part(t, r, "fresh")
	if p.Status != StatusOK || p.Contract != "vos-records.v2" || len(p.TOMs) != 1 || len(p.Records) != 2 {
		t.Fatalf("fresh = %+v", p)
	}
	if tr := p.Records[0].ThirdCountryTransfers; len(tr) != 1 || tr[0].Country != "GB" || tr[0].Safeguard != "adequacy" || tr[0].Recipient.En != "OpenStreetMap Foundation (en)" {
		t.Errorf("transfers = %+v", tr)
	}
	if n := p.Records[1]; n.RecipientCategories == nil || len(n.RecipientCategories) != 0 || n.ThirdCountryTransfers == nil || len(n.ThirdCountryTransfers) != 0 {
		t.Errorf("notes = %+v", n)
	}
	for id := range bad {
		if p := part(t, r, id); p.Status != StatusInvalid || p.Contract != "" || len(p.Records) != 0 {
			t.Errorf("%s = %+v, want invalid", id, p)
		}
	}
	if strings.Contains(logs.String(), "SECRET") {
		t.Errorf("logs = %s", logs)
	}

	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Modules []map[string]json.RawMessage `json:"modules"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]json.RawMessage{}
	for _, m := range got.Modules {
		var id string
		_ = json.Unmarshal(m["id"], &id)
		byID[id] = m
	}
	for id, want := range map[string]map[string]string{
		"old":         {"contract": `"vos-records.v1"`, "toms": `[]`},
		"fresh":       {"contract": `"vos-records.v2"`, "toms": `[{"de":"Map only on a click (de)","en":"Map only on a click (en)"}]`},
		"badcategory": {"toms": `[]`, "records": `[]`},
	} {
		for k, v := range want {
			if string(byID[id][k]) != v {
				t.Errorf("%s.%s = %s, want %s", id, k, byID[id][k], v)
			}
		}
	}
	if _, ok := byID["badcategory"]["contract"]; ok {
		t.Error("an invalid part names a contract")
	}
	var oldRecs, freshRecs []map[string]json.RawMessage
	_ = json.Unmarshal(byID["old"]["records"], &oldRecs)
	_ = json.Unmarshal(byID["fresh"]["records"], &freshRecs)
	if _, ok := oldRecs[0]["recipient_categories"]; ok {
		t.Errorf("v1 record has recipient_categories: %s", byID["old"]["records"])
	}
	if string(freshRecs[0]["recipient_categories"]) != `["third_party"]` || string(freshRecs[1]["recipient_categories"]) != `[]` ||
		string(freshRecs[1]["third_country_transfers"]) != `[]` || !strings.Contains(string(freshRecs[0]["third_country_transfers"]), `"country":"GB"`) {
		t.Errorf("fresh records = %s", byID["fresh"]["records"])
	}
}

// waitingCtx counts the calls of Done, which Build makes once it waits.
type waitingCtx struct {
	context.Context
	waiting *atomic.Int32
}

func (c waitingCtx) Done() <-chan struct{} {
	c.waiting.Add(1)
	return c.Context.Done()
}

// blockingModule answers like newFakeModule once release is closed.
func blockingModule(t *testing.T, id string) (*fakeModule, chan struct{}) {
	t.Helper()
	fm := newFakeModule(t, id)
	release := make(chan struct{})
	fm.answer = func(w http.ResponseWriter, r *http.Request) {
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(recordsBody(id, "notes", "Purpose of "+id))
	}
	return fm, release
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func TestConcurrentBuildsAskModulesOnce(t *testing.T) {
	alpha, release := blockingModule(t, "alpha")
	b, _ := newBuilder(t, []Module{alpha.module()}, nil)
	const n = 8
	var waiting atomic.Int32
	results := make(chan error, n)
	for range n {
		go func() {
			r, err := b.Build(waitingCtx{context.Background(), &waiting}, "de")
			if err == nil && (len(r.Modules) != 1 || r.Modules[0].Status != StatusOK) {
				err = errors.New("alpha not ok")
			}
			results <- err
		}()
	}
	waitFor(t, "all callers", func() bool { return waiting.Load() == n && len(alpha.calls()) == 1 })
	close(release)
	for range n {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if got := len(alpha.calls()); got != 1 {
		t.Fatalf("module asked %d times", got)
	}
	// Once done, the next call asks anew.
	if _, err := b.Build(context.Background(), "de"); err != nil || len(alpha.calls()) != 2 {
		t.Fatalf("err = %v, calls = %d", err, len(alpha.calls()))
	}
}

func TestBuildOutlivesTheCallerWhoStartedIt(t *testing.T) {
	alpha, release := blockingModule(t, "alpha")
	b, _ := newBuilder(t, []Module{alpha.module()}, nil)
	first, leave := context.WithCancel(context.Background())
	firstErr := make(chan error, 1)
	go func() {
		_, err := b.Build(first, "de")
		firstErr <- err
	}()
	waitFor(t, "the module call", func() bool { return len(alpha.calls()) == 1 })
	var waiting atomic.Int32
	second := make(chan Register, 1)
	go func() {
		r, _ := b.Build(waitingCtx{context.Background(), &waiting}, "de")
		second <- r
	}()
	waitFor(t, "the second caller", func() bool { return waiting.Load() == 1 })
	leave()
	if err := <-firstErr; !errors.Is(err, context.Canceled) {
		t.Fatalf("first caller: %v", err)
	}
	close(release)
	if r := <-second; part(t, r, "alpha").Status != StatusOK || len(alpha.calls()) != 1 {
		t.Fatalf("second caller: %+v, calls = %d", r.Modules, len(alpha.calls()))
	}
}

func TestBuildsPerLanguageRunApart(t *testing.T) {
	alpha, release := blockingModule(t, "alpha")
	b, _ := newBuilder(t, []Module{alpha.module()}, nil)
	langs := make(chan string, 2)
	for _, l := range []string{"de", "en"} {
		go func() {
			r, _ := b.Build(context.Background(), l)
			langs <- r.Lang
		}()
	}
	waitFor(t, "both module calls", func() bool { return len(alpha.calls()) == 2 })
	close(release)
	if a, c := <-langs, <-langs; a == c {
		t.Fatalf("languages %q and %q", a, c)
	}
}

// The head of the register takes the stored details and names what is
// missing; "dpo" only while nobody said whether there is an officer.
func TestBuildController(t *testing.T) {
	yes, no := true, false
	full := ControllerSettings{Address: "Lindenweg 1\n09111 Chemnitz", Representation: "Erika Muster (Vorsitzende)", Contact: "vorstand@example.org"}
	for _, c := range []struct {
		name    string
		club    string
		ctrl    ControllerSettings
		missing []string
	}{
		{"fresh", "Imkerverein", ControllerSettings{}, []string{"address", "representation", "contact", "dpo"}},
		{"no club name", " ", ControllerSettings{}, []string{"club_name", "address", "representation", "contact", "dpo"}},
		{"officer designated", "Imkerverein", func() ControllerSettings { c := full; c.DPOAppointed, c.DPOContact = &yes, "dsb@example.org"; return c }(), []string{}},
		{"no officer", "Imkerverein", func() ControllerSettings { c := full; c.DPOAppointed = &no; return c }(), []string{}},
		{"officer not said", "Imkerverein", full, []string{"dpo"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, _ := newBuilder(t, nil, nil, func(o *Options) {
				o.ClubName = func(context.Context) (string, error) { return c.club, nil }
				o.Controller = func(context.Context) (ControllerSettings, error) { return c.ctrl, nil }
			})
			r, err := b.Build(context.Background(), "de")
			if err != nil {
				t.Fatal(err)
			}
			h := r.Controller
			if h.Address != c.ctrl.Address || h.Representation != c.ctrl.Representation || h.Contact != c.ctrl.Contact || h.DPOAppointed != c.ctrl.DPOAppointed || h.DPOContact != c.ctrl.DPOContact {
				t.Errorf("head = %+v, want %+v", h, c.ctrl)
			}
			if !slices.Equal(h.Missing, c.missing) || h.Missing == nil {
				t.Errorf("missing = %#v, want %#v", h.Missing, c.missing)
			}
		})
	}
}

// TestBuildAI: with a setup the register holds a copy of records.Core
// whose AI record comes from Options.AI; records.Core stays as it is.
// Without a setup it is records.Core itself; a failing lookup fails the
// build.
func TestBuildAI(t *testing.T) {
	before, err := json.Marshal(records.Core)
	if err != nil {
		t.Fatal(err)
	}
	transfer := records.Transfer{Country: "US", Recipient: records.Text{De: "Anbieter", En: "Provider"}, Safeguard: "scc", Details: records.Text{De: "SCC", En: "SCC"}}
	ai := records.Record{ID: records.AIRecordID, Recipients: records.Text{De: "Anbieter", En: "Provider"},
		RecipientCategories: []string{records.CategoryProcessor}, ThirdCountryTransfers: []records.Transfer{transfer}}
	b, _ := newBuilder(t, nil, nil, func(o *Options) {
		o.AI = func(context.Context) (records.Record, bool, error) { return ai, true, nil }
	})
	r, err := b.Build(context.Background(), "de")
	if err != nil {
		t.Fatal(err)
	}
	if r.Core == records.Core || len(r.Core.Records) != len(records.Core.Records) {
		t.Fatalf("core %p, %d records", r.Core, len(r.Core.Records))
	}
	found := false
	for _, rec := range r.Core.Records {
		if rec.ID == records.AIRecordID {
			found = true
			if len(rec.ThirdCountryTransfers) != 1 || rec.ThirdCountryTransfers[0].Country != "US" {
				t.Errorf("record %+v", rec)
			}
		}
	}
	if !found {
		t.Fatal("AI record missing")
	}
	if after, _ := json.Marshal(records.Core); !bytes.Equal(before, after) {
		t.Fatal("records.Core changed")
	}

	b, _ = newBuilder(t, nil, nil, func(o *Options) {
		o.AI = func(context.Context) (records.Record, bool, error) { return records.Record{}, false, nil }
	})
	if r, err := b.Build(context.Background(), "de"); err != nil || r.Core != records.Core {
		t.Fatalf("without setup: %v", err)
	}
	b, _ = newBuilder(t, nil, nil, func(o *Options) {
		o.AI = func(context.Context) (records.Record, bool, error) {
			return records.Record{}, false, errors.New("disk")
		}
	})
	if _, err := b.Build(context.Background(), "de"); err == nil {
		t.Fatal("no error")
	}
}

// TestBuildMemberFields: exactly the turned-on member fields have a record,
// right after "members"; a failing lookup fails the build.
func TestBuildMemberFields(t *testing.T) {
	cases := []struct {
		fields []string
		want   []string
	}{
		{[]string{}, nil},
		{[]string{"email", "city", "country"}, []string{"member_email", "member_address"}},
		{[]string{"birth_date", "member_number"}, []string{"member_number", "member_birth_date"}},
	}
	for _, tc := range cases {
		b, _ := newBuilder(t, nil, nil, func(o *Options) {
			o.MemberFields = func(context.Context) ([]string, error) { return tc.fields, nil }
		})
		r, err := b.Build(context.Background(), "en")
		if err != nil {
			t.Fatal(err)
		}
		if tc.want == nil {
			if r.Core != records.Core {
				t.Errorf("%v: core is a copy", tc.fields)
			}
			continue
		}
		var got []string
		for i, rec := range r.Core.Records {
			if rec.ID == "members" {
				for _, next := range r.Core.Records[i+1 : i+1+len(tc.want)] {
					got = append(got, next.ID)
				}
			}
		}
		if !slices.Equal(got, tc.want) || len(r.Core.Records) != len(records.Core.Records)+len(tc.want) {
			t.Errorf("%v: after members %v, want %v", tc.fields, got, tc.want)
		}
	}
	b, _ := newBuilder(t, nil, nil, func(o *Options) {
		o.MemberFields = func(context.Context) ([]string, error) { return nil, errors.New("disk") }
	})
	if _, err := b.Build(context.Background(), "de"); err == nil {
		t.Fatal("no error")
	}
}

// TestBuildMailKinds: the record of module mail lists the kinds of the
// modules with core.mail.send; a failing lookup fails the build.
func TestBuildMailKinds(t *testing.T) {
	b, _ := newBuilder(t, nil, nil, func(o *Options) {
		o.MailModules = func(context.Context) ([]records.MailModule, error) {
			return []records.MailModule{{Name: records.Text{De: "Beiträge", En: "Fees"}, Kinds: []records.Text{{De: "Zahlungserinnerung", En: "Payment reminder"}}}}, nil
		}
	})
	r, err := b.Build(context.Background(), "en")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(r.Core.Records, func(rec records.Record) bool { return rec.ID == records.MailModuleID })
	if i < 0 || len(r.Core.Records[i].PurposeItems) != 1 || r.Core.Records[i].PurposeItems[0].En != "Fees: Payment reminder" {
		t.Fatalf("record of module mail: %+v", r.Core.Records)
	}
	b, _ = newBuilder(t, nil, nil, func(o *Options) {
		o.MailModules = func(context.Context) ([]records.MailModule, error) { return nil, errors.New("disk") }
	})
	if _, err := b.Build(context.Background(), "de"); err == nil {
		t.Fatal("no error")
	}
}

// Acceptance 9 of the community store: the fetch of module catalogs is in
// the register exactly while there is a subscription.
func TestBuildCatalogFetch(t *testing.T) {
	for _, subscribed := range []bool{false, true} {
		b, _ := newBuilder(t, nil, nil, func(o *Options) {
			o.CatalogSubscriptions = func(context.Context) (bool, error) { return subscribed, nil }
		})
		r, err := b.Build(context.Background(), "de")
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(r.Core.Records, func(rec records.Record) bool { return rec.ID == records.CatalogFetchID })
		if (i >= 0) != subscribed {
			t.Fatalf("subscribed %v: record at %d", subscribed, i)
		}
		if subscribed && (!strings.HasPrefix(r.Core.Records[i].Purpose.De, "Abruf von Modulkatalogen") || !slices.Contains(r.Core.Records[i].RecipientCategories, records.CategoryThirdParty)) {
			t.Fatalf("record %+v", r.Core.Records[i])
		}
	}
	if slices.ContainsFunc(records.Core.Records, func(rec records.Record) bool { return rec.ID == records.CatalogFetchID }) {
		t.Fatal("records.Core has the record itself")
	}
	b, _ := newBuilder(t, nil, nil, func(o *Options) {
		o.CatalogSubscriptions = func(context.Context) (bool, error) { return false, errors.New("disk") }
	})
	if _, err := b.Build(context.Background(), "de"); err == nil {
		t.Fatal("no error")
	}
}
