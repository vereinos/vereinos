package erasure

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

var admin = audit.Actor{Type: audit.ActorUser, ID: "acc-admin"}

// stateOf returns state and attempts of each open part as "part:state:n".
func stateOf(t *testing.T, e *env) []string {
	t.Helper()
	open, _, err := e.svc.OpenErasures(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, o := range open {
		for _, p := range o.Parts {
			out = append(out, p.Part+":"+p.State+":"+strconv.Itoa(p.Attempts))
		}
	}
	return out
}

// The open parts carry their state: due, failing after a failure,
// waiting for a module without route.
func TestOpenErasures(t *testing.T) {
	e := newEnv(t)
	e.addModule("chat", status(http.StatusServiceUnavailable))
	e.addModule("imkerei", erased("imkerei"))
	e.addModule("kalender", erased("kalender"))
	e.exec(`DELETE FROM module_ingress WHERE module_id = 'kalender'`)
	e.enqueue(account, "request")
	if got, want := stateOf(t, e), []string{"chat:due:0", "imkerei:due:0", "kalender:waiting:0", "core:due:0"}; !slices.Equal(got, want) {
		t.Fatalf("before a run = %q, want %q", got, want)
	}
	e.runOnce()
	if got, want := stateOf(t, e), []string{"chat:failing:1", "kalender:waiting:0"}; !slices.Equal(got, want) {
		t.Fatalf("after a run = %q, want %q", got, want)
	}
	open, total, err := e.svc.OpenErasures(context.Background())
	if err != nil || total != 1 || len(open) != 1 {
		t.Fatalf("open = %v, %d, %v", open, total, err)
	}
	o := open[0]
	if o.Target != account || o.Reason != "request" || !o.CreatedAt.Equal(e.clock.now()) || o.Parts[0].LastError != ErrStatus5xx ||
		!o.Parts[0].NextAttemptAt.Equal(e.clock.now().Add(FirstRetry)) {
		t.Fatalf("open erasure = %+v", o)
	}
}

// Retry makes the open parts of routed modules and of the core due now,
// keeps the attempts and wakes the worker; the parts of a module without
// route stay as they are. A second call within a minute is refused.
func TestRetry(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	chat := e.addModule("chat", status(http.StatusServiceUnavailable))
	e.addModule("kalender", erased("kalender"))
	e.exec(`DELETE FROM module_ingress WHERE module_id = 'kalender'`)
	e.enqueue(account, "admin")
	e.runOnce()
	e.runOnce() // nothing due: chat waits for its pause
	if n := len(chat.calls()); n != 1 {
		t.Fatalf("calls before the retry: %d", n)
	}
	_, kalenderNext, _ := e.part("kalender")
	e.clock.advance(10 * time.Second)
	// Drain a kick of the enqueue, so the one of Retry can be seen.
	select {
	case <-e.svc.kick:
	default:
	}
	n, err := e.svc.Retry(ctx, admin)
	if err != nil || n != 1 {
		t.Fatalf("Retry = %d, %v; want the part of chat", n, err)
	}
	select {
	case <-e.svc.kick:
	default:
		t.Fatal("Retry did not wake the worker")
	}
	attempts, next, _ := e.part("chat")
	if attempts != 1 || next != formatTime(e.clock.now()) {
		t.Fatalf("chat after Retry: attempts %d, next %s", attempts, next)
	}
	if _, next, _ := e.part("kalender"); next != kalenderNext {
		t.Fatalf("the part of a module without route moved: %s, was %s", next, kalenderNext)
	}
	e.runOnce()
	if n := len(chat.calls()); n != 2 {
		t.Fatalf("calls after the retry: %d", n)
	}
	// The pause after this failure grew: the second one.
	if attempts, next, _ := e.part("chat"); attempts != 2 || next != formatTime(e.clock.now().Add(Backoff(2))) {
		t.Fatalf("chat after the next failure: attempts %d, next %s", attempts, next)
	}

	e.clock.advance(RetryEvery - time.Second)
	if _, err := e.svc.Retry(ctx, admin); !errors.Is(err, ErrTooSoon) {
		t.Fatalf("second Retry within a minute: %v", err)
	}
	e.clock.advance(time.Second)
	if _, err := e.svc.Retry(ctx, admin); err != nil {
		t.Fatalf("Retry after a minute: %v", err)
	}
	recs, err := e.log.List(ctx, audit.Filter{Action: ActionRetry})
	if err != nil || len(recs) != 2 || recs[1].Actor != admin || recs[1].Details["parts"] != "1" || recs[1].Target != (audit.Target{}) {
		t.Fatalf("erasure.retry entries = %+v, %v", recs, err)
	}
}

// A replay of a target goes with its erasure; Replays lists accounts
// first; QueueReplaysTx keeps a row there already and records the count.
func TestReplays(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	member := Target{Type: TargetMember, ID: "mem-1"}
	other := Target{Type: TargetAccount, ID: "acc-2"}
	at := e.clock.now().Add(-time.Hour)
	queue := func(deleted map[Target]time.Time) {
		t.Helper()
		if err := e.st.Tx(ctx, func(tx *sql.Tx) error {
			return QueueReplaysTx(ctx, tx, e.log, audit.Actor{Type: audit.ActorSystem, ID: "cli"}, audit.Target{Type: "backup", ID: "b.tar.age"}, deleted)
		}); err != nil {
			t.Fatal(err)
		}
	}
	queue(map[Target]time.Time{member: at, account: at.Add(time.Minute), other: at.Add(2 * time.Minute)})
	queue(map[Target]time.Time{account: at.Add(time.Hour)})
	got, err := e.svc.Replays(ctx)
	if err != nil || !slices.Equal(got, []Target{account, other, member}) {
		t.Fatalf("Replays = %v, %v", got, err)
	}
	var deletedAt string
	if err := e.st.DB().QueryRow(`SELECT deleted_at FROM erasure_replays WHERE target_id = ?`, account.ID).Scan(&deletedAt); err != nil || deletedAt != formatTime(at.Add(time.Minute)) {
		t.Fatalf("a second queue changed the row: %s, %v", deletedAt, err)
	}
	recs, err := e.log.List(ctx, audit.Filter{Action: ActionReplayQueued})
	if err != nil || len(recs) != 2 || recs[1].Details["count"] != "3" || recs[1].Target.ID != "b.tar.age" {
		t.Fatalf("erasure.replay_queued = %+v, %v", recs, err)
	}

	e.enqueue(account, "restore")
	if _, err := e.svc.Enqueue(ctx, other, "restore"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Enqueue(ctx, member, "restore"); err != nil {
		t.Fatal(err)
	}
	if n := e.count("erasure_replays"); n != 0 {
		t.Fatalf("%d replays left", n)
	}
	if n := e.count("erasures"); n != 3 {
		t.Fatalf("%d erasures, want 3", n)
	}
}

func TestModulesWithData(t *testing.T) {
	e := newEnv(t)
	e.addModule("imkerei", erased("imkerei"))
	e.addModule("chat", erased("chat"))
	e.addModule("kalender", erased("kalender"))
	e.exec(`DELETE FROM module_ingress WHERE module_id = 'kalender'`)
	e.exec(`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
		VALUES ('signin-only', '{}', '["https://x.verein.example/callback"]', zeroblob(32), '2026-10-24T09:00:00Z', '2026-10-24T09:00:00Z')`)
	got, err := e.svc.ModulesWithData(context.Background())
	if err != nil || !slices.Equal(got, []string{"chat", "imkerei", "kalender"}) {
		t.Fatalf("ModulesWithData = %q, %v", got, err)
	}
}

// fixedAuth answers every request with p or err and records the rights.
type fixedAuth struct {
	p      access.Principal
	err    error
	rights []access.Right
}

func (a *fixedAuth) Authorize(_ *http.Request, r access.Right) (access.Principal, error) {
	a.rights = append(a.rights, r)
	return a.p, a.err
}

// The API needs core.accounts.manage, lists open parts and the history
// erasure.* without any subject, and answers a second retry with 429.
func TestHandler(t *testing.T) {
	e := newEnv(t)
	e.addModule("chat", status(http.StatusServiceUnavailable))
	e.addModule("imkerei", erased("imkerei", "medicine_record_holds"))
	e.enqueue(account, "request")
	e.runOnce()
	authz := &fixedAuth{p: access.Principal{ID: "acc-admin"}}
	h, err := NewHandler(e.svc, authz)
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec
	}

	rec := do("GET", Prefix)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "subject") {
		t.Fatalf("the list holds a subject: %s", rec.Body)
	}
	var out struct {
		Open []struct {
			TargetType string `json:"target_type"`
			TargetID   string `json:"target_id"`
			Reason     string `json:"reason"`
			Parts      []struct {
				Part      string  `json:"part"`
				State     string  `json:"state"`
				Attempts  int     `json:"attempts"`
				LastError *string `json:"last_error"`
			} `json:"parts"`
		} `json:"open"`
		OpenTotal int `json:"open_total"`
		History   []struct {
			Seq     int64  `json:"seq"`
			Action  string `json:"action"`
			Target  *struct{ Type, ID string }
			Details map[string]string `json:"details"`
		} `json:"history"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.OpenTotal != 1 || len(out.Open) != 1 || out.Open[0].TargetID != account.ID || out.Open[0].Reason != "request" ||
		len(out.Open[0].Parts) != 1 || out.Open[0].Parts[0].State != StateFailing || *out.Open[0].Parts[0].LastError != ErrStatus5xx {
		t.Fatalf("open = %+v", out.Open)
	}
	var actions []string
	for _, h := range out.History {
		actions = append(actions, h.Action+" "+h.Details["part"]+h.Details["retained"])
	}
	if want := []string{"erasure.part core", "erasure.part imkereimedicine_record_holds", "erasure.part chat", "erasure.start "}; !slices.Equal(actions, want) {
		t.Fatalf("history = %q, want %q", actions, want)
	}
	if rec := do("GET", Prefix+"?limit=1&before="+strconv.FormatInt(out.History[0].Seq, 10)); !strings.Contains(rec.Body.String(), `"medicine_record_holds"`) ||
		strings.Count(rec.Body.String(), `"seq"`) != 1 {
		t.Fatalf("page = %s", rec.Body)
	}
	for _, q := range []string{"?before=x", "?before=0", "?limit=-1"} {
		if rec := do("GET", Prefix+q); rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s = %d", q, rec.Code)
		}
	}

	if rec := do("POST", Prefix+"/retry"); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"parts":1}` {
		t.Fatalf("retry = %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", Prefix+"/retry"); rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "60" ||
		!strings.Contains(rec.Body.String(), `"too_soon"`) {
		t.Fatalf("second retry = %d %s", rec.Code, rec.Body)
	}
	for _, r := range authz.rights {
		if r != access.AccountsManage {
			t.Fatalf("asked for %q", r)
		}
	}
	authz.err = access.ErrForbidden
	for _, m := range []string{"GET", "POST"} {
		path := Prefix
		if m == "POST" {
			path += "/retry"
		}
		if rec := do(m, path); rec.Code != http.StatusForbidden {
			t.Fatalf("%s without the right = %d", m, rec.Code)
		}
	}
	authz.err = access.ErrUnauthenticated
	if rec := do("GET", Prefix); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without session = %d", rec.Code)
	}
}
