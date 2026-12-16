package conformtest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/sdk/vosauth"
	"github.com/vereinos/vereinos/sdk/vosauth/vosauthtest"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// refModule is the smallest module that keeps the contract: notes per
// subject, one file each, and a held entry that outlives the erasure.
type refModule struct {
	// records is the contract of /vos/records, vosconform.Records if empty.
	records string
	// members makes it know members (subject_kind=member) under the key
	// "member:" + pseudonym; the others break that in one way each.
	members, ignoreKind, noReport, acceptUnknown bool
	mu                                           sync.Mutex
	notes                                        map[string][]string
	held                                         map[string][]string
	file                                         map[string]string
}

func (m *refModule) write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// subject returns the key of the subject of r and whether it is a member.
func (m *refModule) subject(w http.ResponseWriter, r *http.Request) (string, bool, bool) {
	s := r.URL.Query()["subject"]
	if len(s) != 1 || s[0] == "" || len(s[0]) > 256 {
		m.write(w, http.StatusBadRequest, map[string]string{"error": "subject_required"})
		return "", false, false
	}
	kind := r.URL.Query()["subject_kind"]
	switch {
	case !m.members || m.ignoreKind || len(kind) == 0 || (len(kind) == 1 && kind[0] == "account"):
		return s[0], false, true
	case len(kind) == 1 && kind[0] == "member":
		return "member:" + s[0], true, true
	case m.acceptUnknown:
		return s[0], false, true
	}
	m.write(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
	return "", false, false
}

// envelope is the start of an answer of export or erase for a member or not.
func (m *refModule) envelope(contract string, member bool) map[string]any {
	doc := map[string]any{"contract": contract, "module": "ref"}
	if member && !m.noReport {
		doc["subject_kind"] = "member"
	}
	return doc
}

func (m *refModule) only(method string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			w.Header().Set("Allow", method)
			m.write(w, http.StatusMethodNotAllowed, map[string]string{"error": "method_not_allowed"})
			return
		}
		h(w, r)
	}
}

func (m *refModule) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/vos/records", m.only("GET", func(w http.ResponseWriter, r *http.Request) {
		t := map[string]string{"de": "Text", "en": "text"}
		rec := func(id string, days any) map[string]any {
			return map[string]any{"id": id, "storage": id, "purpose": t, "data_categories": t, "data_subjects": t,
				"legal_basis": t, "retention": t, "retention_days": days, "recipients": t}
		}
		notes, held := rec("notes", nil), rec("held", 3650)
		doc := map[string]any{"contract": vosconform.Records, "module": "ref", "records": []any{notes, held}}
		if m.records == vosconform.RecordsV2 {
			notes["recipient_categories"], notes["third_country_transfers"] = []string{"internal", "core"}, []any{}
			held["recipient_categories"], held["third_country_transfers"] = []string{}, []any{
				map[string]any{"country": "GB", "recipient": t, "safeguard": "adequacy", "details": t}}
			doc["contract"], doc["toms"] = vosconform.RecordsV2, []any{t}
		}
		m.write(w, 200, doc)
	}))
	mux.HandleFunc("/vos/export", m.only("GET", func(w http.ResponseWriter, r *http.Request) {
		s, member, ok := m.subject(w, r)
		if !ok {
			return
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		files := []any{}
		if c, ok := m.file[s]; ok {
			sum := sha256.Sum256([]byte(c))
			files = append(files, map[string]any{"id": "f-1", "name": "a.txt", "type": "text/plain", "size": len(c), "sha256": hex.EncodeToString(sum[:])})
		}
		data := map[string]any{"notes": append([]string{}, m.notes[s]...), "held": append([]string{}, m.held[s]...)}
		doc := m.envelope(vosconform.Export, member)
		doc["data"], doc["files"] = data, files
		m.write(w, 200, doc)
	}))
	mux.HandleFunc("/vos/export/files/{id}", m.only("GET", func(w http.ResponseWriter, r *http.Request) {
		s, _, ok := m.subject(w, r)
		if !ok {
			return
		}
		m.mu.Lock()
		c, ok := m.file[s]
		m.mu.Unlock()
		if !ok || r.PathValue("id") != "f-1" {
			m.write(w, http.StatusNotFound, map[string]string{"error": "not_found"})
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(c))
	}))
	mux.HandleFunc("/vos/erase", m.only("POST", func(w http.ResponseWriter, r *http.Request) {
		s, member, ok := m.subject(w, r)
		if !ok {
			return
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.notes, s)
		delete(m.file, s)
		retained := []string{}
		if len(m.held[s]) > 0 {
			retained = append(retained, "held")
		}
		doc := m.envelope(vosconform.Erase, member)
		doc["status"], doc["retained"] = "erased", retained
		m.write(w, 200, doc)
	}))
	mux.HandleFunc("/vos/", func(w http.ResponseWriter, r *http.Request) {
		m.write(w, http.StatusNotFound, map[string]string{"error": "not_found"})
	})
	return mux
}

func callOf(h http.Handler) Call {
	return func(method, target string) *http.Response {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, target, nil))
		return w.Result()
	}
}

func TestRunReferenceModule(t *testing.T) {
	tests := []struct {
		name     string
		records  string
		held     []string
		retained []string
	}{
		{"nothing retained", "", nil, nil},
		{"held entry retained", "", []string{"2026-01-02 Oxalsäure"}, []string{"held"}},
		{"records v2", vosconform.RecordsV2, nil, nil},
		{"records v2, held entry retained", vosconform.RecordsV2, []string{"2026-01-02 Oxalsäure"}, []string{"held"}},
	}
	for _, tc := range tests {
		for _, members := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, members %v", tc.name, members), func(t *testing.T) {
				const ada, bert = "pairwise-ada", "member:pseudo-bert"
				m := &refModule{
					records: tc.records,
					members: members,
					notes:   map[string][]string{ada: {"Notiz"}, bert: {"Beitrag"}},
					held:    map[string][]string{ada: tc.held, bert: tc.held},
					file:    map[string]string{ada: strings.Repeat("x", 10), bert: "y"},
				}
				opts := Options{
					ModuleID: "ref", Subject: ada, UnknownSubject: "never-seen",
					Retained: tc.retained, RetainedData: map[string][]string{"held": {"held"}},
					RequireRecordsV2: tc.records == vosconform.RecordsV2,
				}
				if members {
					opts.MemberSubject, opts.UnknownMemberSubject = "pseudo-bert", "pseudo-never-seen"
				}
				Run(t, callOf(m.handler()), opts)
				if len(m.notes[ada]) != 0 || m.file[ada] != "" {
					t.Fatal("Run did not erase the subject")
				}
				if members && (len(m.notes[bert]) != 0 || m.file[bert] != "") {
					t.Fatal("Run did not erase the member")
				}
			})
		}
	}
}

const refIssuer = "https://verein.example"

// guarded puts h behind a CallGuard that trusts key, and returns it with
// a Call that signs with key and a Raw that sends what it is given.
func guarded(t *testing.T, h http.Handler, key vosauthtest.Key) (http.Handler, Call, func(method, target, authorization string) *http.Response) {
	keys, err := vosauth.ParseJWKS(vosauthtest.JWKS(key))
	if err != nil {
		t.Fatal(err)
	}
	g := vosauth.CallGuard{Keys: keys, Issuer: refIssuer, ModuleID: "ref"}.Wrap(h)
	raw := rawOf(g)
	call := func(method, target string) *http.Response {
		return raw(method, target, "Bearer "+key.CallToken(t, refIssuer, "ref", method, target, time.Now()))
	}
	return g, call, raw
}

func rawOf(h http.Handler) func(method, target, authorization string) *http.Response {
	return func(method, target, authorization string) *http.Response {
		r := httptest.NewRequest(method, target, nil)
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Result()
	}
}

func newRefModule() *refModule {
	return &refModule{
		notes: map[string][]string{"pairwise-ada": {"Notiz"}},
		held:  map[string][]string{},
		file:  map[string]string{"pairwise-ada": "x"},
	}
}

// TestRunWithRaw: a module behind vosauth.CallGuard passes the refusal
// checks, with and without the issuer and kid of its core.
func TestRunWithRaw(t *testing.T) {
	for _, tc := range []struct {
		name     string
		withCore bool
	}{{"issuer and kid of the core", true}, {"own issuer and kid", false}} {
		t.Run(tc.name, func(t *testing.T) {
			key := vosauthtest.NewKey(t, "k-1")
			m := newRefModule()
			_, call, raw := guarded(t, m.handler(), key)
			opts := Options{ModuleID: "ref", Subject: "pairwise-ada", UnknownSubject: "never-seen", Raw: raw}
			if tc.withCore {
				opts.Issuer, opts.Kid = refIssuer, key.Kid
			}
			Run(t, call, opts)
		})
	}
}

// TestRefusals: a module that answers without a token, or takes any
// bearer token without checking its signature, fails the check.
func TestRefusals(t *testing.T) {
	key := vosauthtest.NewKey(t, "k-1")
	// anyBearer stands for a module that checks the form of a token, but
	// not its signature.
	anyBearer := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
				vosauth.Reject(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	// past is the clock of a module in a test with a fixed time, long
	// before the wall clock.
	past := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		h    func(m *refModule) http.Handler
		now  func() time.Time
		// errs is the number of failures: 8 calls, 4 of them forged.
		errs int
	}{
		{"guarded", func(m *refModule) http.Handler { g, _, _ := guarded(t, m.handler(), key); return g }, nil, 0},
		{"no token needed", func(m *refModule) http.Handler { return m.handler() }, nil, 8},
		{"signature not checked", func(m *refModule) http.Handler { return anyBearer(m.handler()) }, nil, 4},
		// The forged token must be refused for its signature alone: issued
		// at the wall clock, this module would refuse it as issued in the
		// future and pass.
		{"all but the signature checked", func(m *refModule) http.Handler {
			return claimsOnly(m.handler(), key.Kid, func() time.Time { return past })
		}, func() time.Time { return past }, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newRefModule()
			opts := Options{ModuleID: "ref", Subject: "pairwise-ada", Issuer: refIssuer, Kid: key.Kid, Raw: rawOf(tc.h(m)), Now: tc.now}
			var r recorder
			checkRefusals(&r, opts, forger(t, opts))
			if len(r.errs) != tc.errs {
				t.Fatalf("%d failures, want %d:\n%s", len(r.errs), tc.errs, strings.Join(r.errs, "\n"))
			}
			if tc.errs > 0 && len(m.notes["pairwise-ada"]) != 0 {
				t.Fatal("the erase without a valid token left the notes; the module of this case should have erased them")
			}
		})
	}
}

// claimsOnly stands for a module that checks everything of a call token
// at its clock now, but not its signature.
func claimsOnly(next http.Handler, kid string, now func() time.Time) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		parts := strings.Split(token, ".")
		if !ok || len(parts) != 3 || parts[2] == "" {
			vosauth.Reject(w)
			return
		}
		var header struct{ Alg, Typ, Kid string }
		var claims struct {
			Iss, Aud, Htm string
			Path          string `json:"vos_path"`
			Iat, Exp      int64
		}
		if !decodePart(parts[0], &header) || !decodePart(parts[1], &claims) {
			vosauth.Reject(w)
			return
		}
		at := now().Unix()
		if header.Alg != "ES256" || header.Typ != "vos-call+jwt" || header.Kid != kid ||
			claims.Iss != refIssuer || claims.Aud != "ref" || claims.Htm != r.Method || claims.Path != r.URL.RequestURI() ||
			claims.Iat > at || claims.Exp <= at {
			vosauth.Reject(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func decodePart(part string, v any) bool {
	b, err := base64.RawURLEncoding.DecodeString(part)
	return err == nil && json.Unmarshal(b, v) == nil
}

// recorder is a reporter that keeps the failures.
type recorder struct{ errs []string }

func (r *recorder) Helper() {}
func (r *recorder) Errorf(format string, args ...any) {
	r.errs = append(r.errs, fmt.Sprintf(format, args...))
}

// TestRecordIDs: /vos/records keeps the contract it names, and
// RequireRecordsV2 refuses v1.
func TestRecordIDs(t *testing.T) {
	answerOf := func(m *refModule) answer {
		resp := callOf(m.handler())("GET", "/vos/records")
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return answer{status: resp.StatusCode, header: resp.Header, body: string(b)}
	}
	v1, v2 := answerOf(&refModule{}), answerOf(&refModule{records: vosconform.RecordsV2})
	withBody := func(a answer, body string) answer { a.body = body; return a }
	tests := []struct {
		name      string
		a         answer
		requireV2 bool
		fails     string
		// errs is the exact number of failures, if not 0.
		errs int
	}{
		{"v1", v1, false, "", 0},
		{"v2", v2, false, "", 0},
		{"v2 required", v2, true, "", 0},
		{"v1 when v2 is required", v1, true, "want vos-records.v2", 0},
		{"v2 with an unknown category", withBody(v2, strings.Replace(v2.body, `"core"`, `"public"`, 1)), false, "not one of the allowed values", 0},
		{"v2 without toms", withBody(v2, strings.Replace(v2.body, `"toms":`, `"extra":`, 1)), false, "toms missing", 0},
		{"v1 with the fields of v2", withBody(v2, strings.Replace(v2.body, vosconform.RecordsV2, vosconform.Records, 1)), false, "not in the contract", 0},
		{"v3", withBody(v1, strings.Replace(v1.body, vosconform.Records, "vos-records.v3", 1)), false, "neither", 1},
		{"no contract", withBody(v1, `{"module":"ref","records":[]}`), false, "contract missing", 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var r recorder
			ids := recordIDs(&r, tc.a, Options{ModuleID: "ref", RequireRecordsV2: tc.requireV2})
			all := strings.Join(r.errs, "\n")
			if tc.fails == "" {
				if len(r.errs) > 0 || len(ids) != 2 {
					t.Fatalf("ids %v, failures %s", ids, all)
				}
				return
			}
			if !strings.Contains(all, tc.fails) {
				t.Fatalf("failures %q, want %q in them", all, tc.fails)
			}
			if tc.errs != 0 && len(r.errs) != tc.errs {
				t.Fatalf("failures %q, want %d", all, tc.errs)
			}
		})
	}
}

func TestIsEmpty(t *testing.T) {
	tests := []struct {
		json  string
		empty bool
	}{
		{`null`, true}, {`false`, true}, {`0`, true}, {`""`, true}, {`[]`, true},
		{`{"a":[],"b":null,"c":{"d":0}}`, true},
		{`true`, false}, {`1`, false}, {`"x"`, false}, {`[null]`, false}, {`{"a":[],"b":{"c":"x"}}`, false},
	}
	for _, tc := range tests {
		var v any
		if err := json.Unmarshal([]byte(tc.json), &v); err != nil {
			t.Fatal(err)
		}
		if got := isEmpty(v); got != tc.empty {
			t.Errorf("isEmpty(%s) = %v, want %v", tc.json, got, tc.empty)
		}
	}
}

// AC 9: with MemberSubject, a module that ignores subject_kind, does not
// report it or takes an unknown one fails; one that keeps the contract
// passes.
func TestCheckMember(t *testing.T) {
	for _, tc := range []struct {
		name   string
		module *refModule
		want   string
	}{
		{"keeps the contract", &refModule{members: true}, ""},
		{"ignores subject_kind", &refModule{members: true, ignoreKind: true}, "subject_kind"},
		{"does not report subject_kind", &refModule{members: true, noReport: true}, `subject_kind "", want "member"`},
		{"takes an unknown subject_kind", &refModule{members: true, acceptUnknown: true}, "unknown subject_kind: status 200, want 400"},
		{"knows no members", &refModule{}, "subject_kind"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := tc.module
			m.notes = map[string][]string{"pairwise-ada": {"Notiz"}, "member:pseudo-bert": {"Beitrag"}}
			m.held, m.file = map[string][]string{}, map[string]string{"member:pseudo-bert": "y"}
			var r recorder
			checkMember(&r, callOf(m.handler()), Options{ModuleID: "ref", MemberSubject: "pseudo-bert", UnknownMemberSubject: "pseudo-never-seen"})
			if tc.want == "" {
				if len(r.errs) > 0 {
					t.Fatalf("failures: %q", r.errs)
				}
				if len(m.notes["member:pseudo-bert"]) != 0 || len(m.notes["pairwise-ada"]) != 1 {
					t.Fatalf("notes after the checks: %v", m.notes)
				}
				return
			}
			if !strings.Contains(strings.Join(r.errs, "\n"), tc.want) {
				t.Fatalf("failures %q, want one with %q", r.errs, tc.want)
			}
		})
	}
	var r recorder
	checkMember(&r, callOf((&refModule{members: true}).handler()), Options{ModuleID: "ref", MemberSubject: "pseudo-bert"})
	if len(r.errs) != 1 || !strings.Contains(r.errs[0], "go together") {
		t.Fatalf("without UnknownMemberSubject: %q", r.errs)
	}
}
