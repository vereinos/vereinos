package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func healthAnswer(status string) map[string]any {
	return map[string]any{
		"status": status, "checked_at": "2026-11-18T12:00:00Z",
		"checks": []map[string]any{
			{"id": "backup", "level": status, "code": "backup_stale", "since": "2026-11-18T11:00:00Z", "detail": map[string]string{"days": "3"}},
			{"id": "core_update", "level": "unknown", "code": "update_not_configured", "since": "2026-11-18T11:00:00Z", "detail": map[string]string{}},
		},
		"events": []map[string]any{{"at": "2026-11-18T11:30:00Z", "area": "transport", "code": "structure_conflict"}},
	}
}

// Acceptance 7: the table, --json and the exit codes 0 and 1.
func TestSystemHealth(t *testing.T) {
	for _, tt := range []struct {
		status string
		code   int
	}{{"ok", 0}, {"warn", 1}, {"error", 1}} {
		t.Run(tt.status, func(t *testing.T) {
			configDir(t)
			var query string
			f := newFakeCore(t, map[string]http.HandlerFunc{
				"GET " + systemHealthPath: func(w http.ResponseWriter, r *http.Request) {
					query = r.URL.RawQuery
					writeJSONResponse(w, http.StatusOK, healthAnswer(tt.status))
				},
			})
			env := signIn(t, f)
			r := runCLI(t, env, "", "system", "health")
			if r.code != tt.code || r.stderr != "" || !strings.HasPrefix(r.stdout, "CHECK        LEVEL    CODE                   SINCE") ||
				!strings.Contains(r.stdout, "backup       "+tt.status) || !strings.Contains(r.stdout, "days=3") ||
				!strings.Contains(r.stdout, "state: "+tt.status) || !strings.Contains(r.stdout, "transport  structure_conflict") {
				t.Fatalf("table = %+v", r)
			}
			r = runCLI(t, env, "", "system", "health", "--json", "--refresh")
			var got map[string]any
			if err := json.Unmarshal([]byte(r.stdout), &got); err != nil || r.code != tt.code || got["status"] != tt.status || query != "refresh=1" {
				t.Fatalf("--json = %+v, query %q", r, query)
			}
		})
	}
}

func TestSystemHealthErrors(t *testing.T) {
	configDir(t)
	f := newFakeCore(t, map[string]http.HandlerFunc{
		"GET " + systemHealthPath: reply(http.StatusForbidden, map[string]any{"error": "forbidden", "rights": []string{"core.system.read"}}),
	})
	env := signIn(t, f)
	if r := runCLI(t, env, "", "system", "health"); r.code != 1 || !strings.Contains(r.stderr, "core.system.read") {
		t.Fatalf("403 = %+v", r)
	}
	for _, args := range [][]string{{"system"}, {"system", "status"}, {"system", "health", "extra"}} {
		if r := runCLI(t, env, "", args...); r.code != 2 {
			t.Errorf("%v = %+v", args, r)
		}
	}
}
