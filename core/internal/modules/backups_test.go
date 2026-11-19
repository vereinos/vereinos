package modules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const backupEntry = `{"module":"imkerei","file":"vereinos-module-imkerei-20261110T031500Z.tar.age","size":1024,"created_at":"2026-11-10T03:15:00Z"}`

func TestClientBackups(t *testing.T) {
	logger, _ := newLogger()
	withPath := strings.Replace(backupEntry, `"size"`, `"path":"/var/backups/vereinos/modules/x","sha256":"ab","size"`, 1)
	body := `{"backups":[` + withPath + `,` + strings.Replace(strings.ReplaceAll(backupEntry, "imkerei", "chat"), "1024", "0", 1) + `]}`
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/backups": fixed(200, body)})), logger)
	got, err := c.Backups(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 10, 3, 15, 0, 0, time.UTC)
	want := []Backup{
		{Module: "imkerei", File: "vereinos-module-imkerei-20261110T031500Z.tar.age", Size: 1024, CreatedAt: at},
		{Module: "chat", File: "vereinos-module-chat-20261110T031500Z.tar.age", Size: 0, CreatedAt: at},
	}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i].Module != want[i].Module || got[i].File != want[i].File || got[i].Size != want[i].Size || !got[i].CreatedAt.Equal(want[i].CreatedAt) {
			t.Errorf("%d: %+v, want %+v", i, got[i], want[i])
		}
	}
	// Backup has no field for a path, checksum or anything else.
	if b, _ := json.Marshal(got[0]); strings.Contains(string(b), "/var/backups") || strings.Contains(string(b), "sha256") {
		t.Errorf("passed on: %s", b)
	}

	entries := func(n int) string {
		return `{"backups":[` + strings.TrimSuffix(strings.Repeat(backupEntry+",", n), ",") + `]}`
	}
	cases := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"name of another module", 200, `{"backups":[` + strings.Replace(backupEntry, `"module":"imkerei"`, `"module":"chat"`, 1) + `]}`, ErrInvalid},
		{"core backup", 200, `{"backups":[` + strings.Replace(backupEntry, "module-imkerei", "core", 1) + `]}`, ErrInvalid},
		{"no backup name", 200, `{"backups":[` + strings.Replace(backupEntry, ".tar.age", ".tar.age.part", 1) + `]}`, ErrInvalid},
		{"path as name", 200, `{"backups":[` + strings.Replace(backupEntry, `"file":"`, `"file":"../`, 1) + `]}`, ErrInvalid},
		{"invalid module", 200, `{"backups":[` + strings.ReplaceAll(backupEntry, "imkerei", "Imkerei") + `]}`, ErrInvalid},
		{"negative size", 200, `{"backups":[` + strings.Replace(backupEntry, "1024", "-1", 1) + `]}`, ErrInvalid},
		{"no size", 200, `{"backups":[` + strings.Replace(backupEntry, `"size":1024,`, ``, 1) + `]}`, ErrInvalid},
		{"more than 200", 200, entries(MaxBackups + 1), ErrInvalid},
		{"no list", 200, `{"backups":null}`, ErrInvalid},
		{"no JSON", 200, `backups`, ErrInvalid},
		{"error status", 503, `{"error":"backups_unavailable"}`, ErrStatus},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/backups": fixed(tc.status, tc.body)})), logger)
			if got, err := c.Backups(context.Background()); !errors.Is(err, tc.want) || got != nil {
				t.Fatalf("%+v %v, want %v", got, err, tc.want)
			}
		})
	}
	t.Run("200 entries", func(t *testing.T) {
		c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/backups": fixed(200, entries(MaxBackups))})), logger)
		if got, err := c.Backups(context.Background()); err != nil || len(got) != MaxBackups {
			t.Fatalf("%d %v", len(got), err)
		}
	})
}

// The run markers come checked; one invalid marker refuses the whole
// answer, as an invalid file name does.
func TestClientBackupOverview(t *testing.T) {
	logger, _ := newLogger()
	run := `{"module":"imkerei","at":"2026-11-19T03:15:00Z","result":"failed","code":"no_recipients"}`
	ok := `{"module":"chat","at":"2026-11-19T03:15:00Z","result":"ok","code":""}`
	withSum := strings.Replace(backupEntry, `"size"`, `"checksum":true,"size"`, 1)
	body := func(runs ...string) string {
		return `{"backups":[` + withSum + `],"last_runs":[` + strings.Join(runs, ",") + `]}`
	}
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/backups": fixed(200, body(run, ok))})), logger)
	got, err := c.BackupOverview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 19, 3, 15, 0, 0, time.UTC)
	if len(got.Backups) != 1 || !got.Backups[0].Checksum || len(got.LastRuns) != 2 ||
		got.LastRuns[0].Module != "imkerei" || got.LastRuns[0].Code != "no_recipients" || !got.LastRuns[0].At.Equal(at) ||
		got.LastRuns[1].Module != "chat" || got.LastRuns[1].Result != "ok" {
		t.Fatalf("%+v", got)
	}
	cases := []struct{ name, body string }{
		{"invalid module", body(strings.Replace(run, "imkerei", "Imkerei", 1))},
		{"invalid result", body(strings.Replace(run, `"failed"`, `"maybe"`, 1))},
		{"failed without code", body(strings.Replace(run, "no_recipients", "", 1))},
		{"ok with code", body(strings.Replace(ok, `"code":""`, `"code":"x"`, 1))},
		{"code with text", body(strings.Replace(run, "no_recipients", "open /etc/vereinos: permission denied", 1))},
		{"no time", body(strings.Replace(run, `"at":"2026-11-19T03:15:00Z",`, "", 1))},
		{"two markers of one module", body(run, run)},
		{"more than 200", body(strings.TrimSuffix(strings.Repeat(run+",", MaxBackups+1), ","))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/backups": fixed(200, tc.body)})), logger)
			if _, err := c.BackupOverview(context.Background()); !errors.Is(err, ErrInvalid) {
				t.Fatalf("err %v", err)
			}
			if _, err := c.Backups(context.Background()); !errors.Is(err, ErrInvalid) {
				t.Fatalf("Backups: err %v", err)
			}
		})
	}
}

func getBackupsAnswer(t *testing.T, h http.Handler, who, query string) (*httptest.ResponseRecorder, []map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, BackupsPath+query, nil)
	req.Header.Set("X-Test", who)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out struct{ Backups []map[string]any }
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Backups == nil {
			t.Fatalf("answer: %v: %s", err, rec.Body)
		}
	}
	return rec, out.Backups
}

func TestHandlerBackups(t *testing.T) {
	at := time.Date(2026, 11, 10, 3, 15, 0, 0, time.FixedZone("CET", 3600))
	list := []Backup{
		{Module: "imkerei", File: "vereinos-module-imkerei-20261110T021500Z.tar.age", Size: 2048, CreatedAt: at},
		{Module: "chat", File: "vereinos-module-chat-20261109T021500Z.tar.age", Size: 512, CreatedAt: at.Add(-24 * time.Hour)},
	}
	cases := []struct {
		name, who, query string
		sup              *fakeSup
		off              bool
		status           int
		code             string
		files            []string
	}{
		{"not signed in", "", "", &fakeSup{backups: list}, false, http.StatusUnauthorized, "unauthenticated", nil},
		{"neither right", "member", "", &fakeSup{backups: list}, false, http.StatusForbidden, "forbidden", nil},
		{"authorization fails", "broken", "", &fakeSup{backups: list}, false, http.StatusInternalServerError, "internal", nil},
		{"core.system.read alone", "viewer", "", &fakeSup{backups: list}, false, http.StatusOK, "", []string{list[0].File, list[1].File}},
		{"core.modules.manage alone", "manager", "", &fakeSup{backups: list}, false, http.StatusOK, "", []string{list[0].File, list[1].File}},
		{"stale session is enough", "stale", "", &fakeSup{backups: list}, false, http.StatusOK, "", []string{list[0].File, list[1].File}},
		{"filter", "admin", "?module=chat", &fakeSup{backups: list}, false, http.StatusOK, "", []string{list[1].File}},
		{"filter without backups", "admin", "?module=kasse", &fakeSup{backups: list}, false, http.StatusOK, "", []string{}},
		{"invalid module", "admin", "?module=../x", &fakeSup{backups: list}, false, http.StatusBadRequest, "invalid_request", nil},
		{"empty module", "admin", "?module=", &fakeSup{backups: list}, false, http.StatusBadRequest, "invalid_request", nil},
		{"no supervisor", "admin", "", nil, true, http.StatusServiceUnavailable, "supervisor_off", nil},
		{"supervisor fails", "admin", "", &fakeSup{backupsErr: ErrInvalid}, false, http.StatusServiceUnavailable, "supervisor_unavailable", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			audit := &fakeAudit{}
			opts := Options{Audit: audit}
			if !tc.off {
				opts.Supervisor = tc.sup
			}
			rec, got := getBackupsAnswer(t, newTestHandler(t, opts), tc.who, tc.query)
			if rec.Code != tc.status || tc.code != "" && !strings.Contains(rec.Body.String(), fmt.Sprintf("%q", tc.code)) {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("Cache-Control %q", rec.Header().Get("Cache-Control"))
			}
			if tc.status != http.StatusOK && tc.sup != nil && tc.code != "supervisor_unavailable" && tc.sup.calls != 0 {
				t.Errorf("supervisor asked %d times", tc.sup.calls)
			}
			if tc.files != nil {
				var files []string
				for _, b := range got {
					files = append(files, b["file"].(string))
				}
				if strings.Join(files, " ") != strings.Join(tc.files, " ") {
					t.Errorf("files %v, want %v", files, tc.files)
				}
			}
			if n := len(audit.all()); n != 0 {
				t.Errorf("%d audit entries", n)
			}
		})
	}
	// The answer has exactly these fields, times in UTC.
	_, got := getBackupsAnswer(t, newTestHandler(t, Options{Supervisor: &fakeSup{backups: list[:1]}}), "admin", "")
	if len(got) != 1 || len(got[0]) != 4 || got[0]["module"] != "imkerei" || got[0]["size"] != float64(2048) || got[0]["created_at"] != "2026-11-10T02:15:00Z" {
		t.Fatalf("%v", got)
	}
}
