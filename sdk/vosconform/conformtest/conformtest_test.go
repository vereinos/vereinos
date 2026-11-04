package conformtest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"codeberg.org/oerm/vereinos/sdk/vosconform"
)

// refModule is the smallest module that keeps the contract: notes per
// subject, one file each, and a held entry that outlives the erasure.
type refModule struct {
	mu    sync.Mutex
	notes map[string][]string
	held  map[string][]string
	file  map[string]string
}

func (m *refModule) write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (m *refModule) subject(w http.ResponseWriter, r *http.Request) (string, bool) {
	s := r.URL.Query()["subject"]
	if len(s) != 1 || s[0] == "" || len(s[0]) > 256 {
		m.write(w, http.StatusBadRequest, map[string]string{"error": "subject_required"})
		return "", false
	}
	return s[0], true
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
		m.write(w, 200, map[string]any{"contract": vosconform.Records, "module": "ref", "records": []any{rec("notes", nil), rec("held", 3650)}})
	}))
	mux.HandleFunc("/vos/export", m.only("GET", func(w http.ResponseWriter, r *http.Request) {
		s, ok := m.subject(w, r)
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
		m.write(w, 200, map[string]any{"contract": vosconform.Export, "module": "ref", "data": data, "files": files})
	}))
	mux.HandleFunc("/vos/export/files/{id}", m.only("GET", func(w http.ResponseWriter, r *http.Request) {
		s, ok := m.subject(w, r)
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
		s, ok := m.subject(w, r)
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
		m.write(w, 200, map[string]any{"contract": vosconform.Erase, "module": "ref", "status": "erased", "retained": retained})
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
		held     []string
		retained []string
	}{
		{"nothing retained", nil, nil},
		{"held entry retained", []string{"2026-01-02 Oxalsäure"}, []string{"held"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			const ada = "pairwise-ada"
			m := &refModule{
				notes: map[string][]string{ada: {"Notiz"}},
				held:  map[string][]string{ada: tc.held},
				file:  map[string]string{ada: strings.Repeat("x", 10)},
			}
			Run(t, callOf(m.handler()), Options{
				ModuleID: "ref", Subject: ada, UnknownSubject: "never-seen",
				Retained: tc.retained, RetainedData: map[string][]string{"held": {"held"}},
			})
			if len(m.notes[ada]) != 0 || m.file[ada] != "" {
				t.Fatal("Run did not erase the subject")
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
