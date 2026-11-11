package modules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func fixedTime() time.Time { return time.Date(2026, 10, 26, 9, 0, 0, 0, time.UTC) }

// route answers each "METHOD path" with status and body; others 418.
func route(routes map[string]func(body []byte) (int, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f, ok := routes[r.Method+" "+r.URL.Path]
		if !ok {
			http.Error(w, "unexpected request", http.StatusTeapot)
			return
		}
		body, _ := io.ReadAll(r.Body)
		status, out := f(body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, out)
	}
}

func fixed(status int, body string) func([]byte) (int, string) {
	return func([]byte) (int, string) { return status, body }
}

const catalogEntry = `{"id":"imkerei","name":{"de":"Imkerei","en":"Beekeeping"},"version":"2026.10.0","database":"postgres",
	"egress":false,"ingress":true,"resources":{"memory_mb":384,"cpu":1},"permissions":["core.members.read","core.ai.use"],"installed":false}`

func TestClientCatalog(t *testing.T) {
	bad := func(field, value string) string {
		var m map[string]any
		_ = json.Unmarshal([]byte(catalogEntry), &m)
		var v any
		_ = json.Unmarshal([]byte(value), &v)
		m[field] = v
		b, _ := json.Marshal(m)
		return string(b)
	}
	body := `{"modules":[` + strings.Join([]string{
		catalogEntry,
		strings.Replace(catalogEntry, `"imkerei"`, `"kasse"`, 1),
		catalogEntry, // duplicate
		bad("id", `"../etc"`),
		bad("version", `"latest"`),
		bad("name", `{"de":"ohne en"}`),
		bad("database", `"mysql"`),
		bad("resources", `{"memory_mb":-1,"cpu":1}`),
		bad("resources", `null`),
		bad("permissions", `["core.members.read; rm -rf"]`),
		bad("permissions", `"core.members.read"`),
		`null`, `7`, `{"id":"x"}`,
	}, ",") + `]}`
	logger, logs := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/catalog": fixed(200, body)})), logger)
	mods, err := c.Catalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 2 || mods[0].ID != "imkerei" || mods[1].ID != "kasse" {
		t.Fatalf("catalog: %+v", mods)
	}
	m := mods[0]
	if m.Name["en"] != "Beekeeping" || m.Database != "postgres" || !m.Ingress || m.Egress || m.MemoryMB != 384 || m.CPU != 1 ||
		strings.Join(m.Permissions, ",") != "core.members.read,core.ai.use" || m.Installed {
		t.Fatalf("entry: %+v", m)
	}
	for _, problem := range []string{"duplicate", "id", "version", "name", "database", "resources", "permissions", "malformed"} {
		if !strings.Contains(logs.String(), "problem="+problem) {
			t.Errorf("log lacks %s: %s", problem, logs.String())
		}
	}
	if strings.Contains(logs.String(), "rm -rf") || strings.Contains(logs.String(), "../etc") {
		t.Fatalf("log shows content: %s", logs.String())
	}
}

func TestClientCatalogBroken(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"error status": {500, `{"error":"internal"}`, ErrStatus},
		"no modules":   {200, `{}`, ErrInvalid},
		"no JSON":      {200, `<html>`, ErrInvalid},
		"too large":    {200, `{"modules":[` + strings.Repeat(`{"id":"x"},`, MaxAnswer/10) + `{}]}`, ErrTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			logger, _ := newLogger()
			c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/catalog": fixed(tc.status, tc.body)})), logger)
			if _, err := c.Catalog(context.Background()); !errors.Is(err, tc.want) {
				t.Fatalf("err %v, want %v", err, tc.want)
			}
		})
	}
}

const runningJob = `{"id":"0123456789abcdef0123456789abcdef","action":"%s","module":"%s","purge":%t,"state":"running","code":"","started_at":"2026-10-26T09:00:00Z","finished_at":null}`

func TestClientStartJob(t *testing.T) {
	var got []map[string]any
	logger, _ := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"POST /v1/jobs": func(body []byte) (int, string) {
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		got = append(got, m)
		purge, _ := m["purge"].(bool)
		return 202, `{"job":` + fmt.Sprintf(runningJob, m["action"], m["module"], purge) + `}`
	}})), logger)
	j, err := c.StartJob(context.Background(), JobRequest{Action: ActionInstall, Module: "imkerei", Confirm: "ignored"})
	if err != nil || j.ID != "0123456789abcdef0123456789abcdef" || j.State != JobRunning || j.FinishedAt != nil || !j.StartedAt.Equal(fixedTime()) {
		t.Fatalf("install: %+v %v", j, err)
	}
	if _, err := c.StartJob(context.Background(), JobRequest{Action: ActionRemove, Module: "imkerei", Purge: true, Confirm: "imkerei"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.StartJob(context.Background(), JobRequest{Action: ActionRemove, Module: "imkerei"}); err != nil {
		t.Fatal(err)
	}
	// install never sends purge or confirm; confirm only goes with purge.
	want := []string{`{"action":"install","module":"imkerei"}`, `{"action":"remove","confirm":"imkerei","module":"imkerei","purge":true}`, `{"action":"remove","module":"imkerei","purge":false}`}
	for i, w := range want {
		b, _ := json.Marshal(got[i])
		if string(b) != w {
			t.Errorf("request %d: %s, want %s", i, b, w)
		}
	}
}

func TestClientStartJobAnswers(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"busy":             {409, `{"error":"busy"}`, ErrBusy},
		"not in catalog":   {404, `{"error":"not_in_catalog"}`, ErrNotInCatalog},
		"other 404":        {404, `{"error":"not_found"}`, ErrStatus},
		"confirm":          {400, `{"error":"confirm_mismatch"}`, ErrConfirmMismatch},
		"peer":             {403, `{"error":"peer_not_allowed"}`, ErrStatus},
		"no job":           {202, `{}`, ErrInvalid},
		"wrong module":     {202, `{"job":` + fmt.Sprintf(runningJob, "install", "kasse", false) + `}`, ErrInvalid},
		"bad id":           {202, `{"job":` + strings.Replace(fmt.Sprintf(runningJob, "install", "imkerei", false), "0123", "XYZ!", 1) + `}`, ErrInvalid},
		"finished running": {202, `{"job":` + strings.Replace(fmt.Sprintf(runningJob, "install", "imkerei", false), `null`, `"2026-10-26T09:01:00Z"`, 1) + `}`, ErrInvalid},
		"too large":        {202, strings.Repeat(" ", MaxAnswer+1), ErrTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			logger, _ := newLogger()
			c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"POST /v1/jobs": fixed(tc.status, tc.body)})), logger)
			if _, err := c.StartJob(context.Background(), JobRequest{Action: ActionInstall, Module: "imkerei"}); !errors.Is(err, tc.want) {
				t.Fatalf("err %v, want %v", err, tc.want)
			}
		})
	}
}

func TestClientJobs(t *testing.T) {
	job := func(state, code, finished string) string {
		return `{"id":"0123456789abcdef0123456789abcdef","action":"remove","module":"imkerei","purge":true,"state":"` + state +
			`","code":"` + code + `","started_at":"2026-10-26T09:00:00Z","finished_at":` + finished + `}`
	}
	body := `{"jobs":[` + strings.Join([]string{
		job("running", "", "null"),
		job("failed", "pull_failed", `"2026-10-26T09:01:00Z"`),
		job("failed", "image_not_found", `"2026-10-26T09:01:00Z"`),
		job("failed", "no_recipients", `"2026-10-26T09:01:00Z"`),
		job("succeeded", "", `"2026-10-26T09:01:00Z"`),
		job("failed", "open /var/lib/x: permission denied", `"2026-10-26T09:01:00Z"`),
		job("failed", "manifest_unknown", `"2026-10-26T09:01:00Z"`),
		job("succeeded", "failed", `"2026-10-26T09:01:00Z"`),
		job("exploded", "", `"2026-10-26T09:01:00Z"`),
		job("running", "", `"2026-10-26T09:01:00Z"`),
		strings.Replace(job("running", "", "null"), `"remove"`, `"start"`, 1),
		strings.Replace(strings.Replace(job("running", "", "null"), `"remove"`, `"install"`, 1), `"imkerei"`, `"../x"`, 1),
		strings.Replace(job("running", "", "null"), `"remove"`, `"install"`, 1), // install with purge
		`null`, `"x"`, `{"started_at":"gestern"}`,
	}, ",") + `]}`
	logger, logs := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/jobs": fixed(200, body)})), logger)
	jobs, err := c.Jobs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 5 || jobs[0].State != JobRunning || jobs[1].Code != "pull_failed" || jobs[1].FinishedAt == nil ||
		jobs[2].Code != "image_not_found" || jobs[3].Code != "no_recipients" || jobs[4].State != JobSucceeded || !jobs[4].Purge {
		t.Fatalf("jobs: %+v", jobs)
	}
	if strings.Contains(logs.String(), "permission denied") || strings.Contains(logs.String(), "/var/lib") {
		t.Fatalf("log shows content: %s", logs.String())
	}
	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"error status": {500, `{}`, ErrStatus},
		"no jobs":      {200, `{"jobs":null}`, ErrInvalid},
		"too large":    {200, `{"jobs":[` + strings.Repeat(`1,`, MaxAnswer/2) + `1]}`, ErrTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/jobs": fixed(tc.status, tc.body)})), logger)
			if _, err := c.Jobs(context.Background()); !errors.Is(err, tc.want) {
				t.Fatalf("err %v, want %v", err, tc.want)
			}
		})
	}
}

// A supervisor that does not answer: the call ends within Timeout.
func TestClientJobsTimeout(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	logger, _ := newLogger()
	c := NewClient(fakeSupervisor(t, func(http.ResponseWriter, *http.Request) { <-release }), logger)
	start := time.Now()
	if _, err := c.Jobs(context.Background()); !errors.Is(err, ErrUnreachable) || time.Since(start) > Timeout+time.Second {
		t.Fatalf("%v after %s", err, time.Since(start))
	}
}

// start, stop and backup go to the supervisor as they are; a backup of
// every module has "all" and no module, in the request and in the job.
func TestClientModuleActions(t *testing.T) {
	var got []string
	logger, _ := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"POST /v1/jobs": func(body []byte) (int, string) {
		got = append(got, string(body))
		var m struct {
			Action, Module string
			All            bool
		}
		_ = json.Unmarshal(body, &m)
		return 202, fmt.Sprintf(`{"job":{"id":"0123456789abcdef0123456789abcdef","action":%q,"module":%q,"all":%t,"purge":false,"state":"running","code":"","started_at":"2026-10-26T09:00:00Z","finished_at":null}}`, m.Action, m.Module, m.All)
	}})), logger)
	for _, in := range []JobRequest{
		{Action: ActionStart, Module: "imkerei"}, {Action: ActionStop, Module: "imkerei"},
		{Action: ActionBackup, Module: "imkerei"}, {Action: ActionBackup, All: true},
	} {
		j, err := c.StartJob(context.Background(), in)
		if err != nil || j.Action != in.Action || j.Module != in.Module || j.All != in.All {
			t.Fatalf("%+v: %+v %v", in, j, err)
		}
	}
	want := []string{`{"action":"start","module":"imkerei"}`, `{"action":"stop","module":"imkerei"}`, `{"action":"backup","module":"imkerei"}`, `{"action":"backup","all":true}`}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests:\n%s", strings.Join(got, "\n"))
	}
}

func TestClientJobsAll(t *testing.T) {
	job := func(action, module string, all bool) string {
		return fmt.Sprintf(`{"id":"0123456789abcdef0123456789abcdef","action":%q,"module":%q,"all":%t,"purge":false,"state":"failed","code":"updating","started_at":"2026-10-26T09:00:00Z","finished_at":"2026-10-26T09:01:00Z"}`, action, module, all)
	}
	body := `{"jobs":[` + strings.Join([]string{job("backup", "", true), job("stop", "imkerei", false), job("backup", "imkerei", true), job("stop", "", true), job("backup", "", false)}, ",") + `]}`
	logger, logs := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/jobs": fixed(200, body)})), logger)
	jobs, err := c.Jobs(context.Background())
	if err != nil || len(jobs) != 2 || !jobs[0].All || jobs[0].Module != "" || jobs[1].Action != ActionStop || jobs[1].Code != "updating" {
		t.Fatalf("%+v %v", jobs, err)
	}
	if strings.Count(logs.String(), "problem=\"job all\"") != 2 || !strings.Contains(logs.String(), "problem=\"job module\"") {
		t.Fatalf("log: %s", logs.String())
	}
}
