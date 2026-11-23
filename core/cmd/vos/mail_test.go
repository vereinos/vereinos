package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	mailDept    = "22222222-0000-4000-8000-000000000001"
	mailGroupA  = "33333333-0000-4000-8000-000000000001"
	mailGroupB  = "33333333-0000-4000-8000-000000000002"
	mailSubject = "Geheimer Betreff"
	mailText    = "Geheimer Text\nzweite Zeile\n"
)

var mailTargetsReady = map[string]any{
	"departments": []map[string]any{{"id": mailDept, "name": "Fußball / Jugend", "mandatory": true}},
	"groups": []map[string]any{
		{"id": mailGroupA, "name": "Übungsleiter"},
		{"id": mailGroupB, "name": "Vorstand"},
		{"id": "33333333-0000-4000-8000-000000000003", "name": "Vorstand"},
	},
	"mailbox":   "ready",
	"mandatory": "club",
}

// mailCore is a fake core for the club mail; send answers the POST of a
// run.
func mailCore(t *testing.T, targets any, send http.HandlerFunc) *fakeCore {
	t.Helper()
	routes := map[string]http.HandlerFunc{
		"GET /api/v1/mail/broadcasts/targets":  reply(http.StatusOK, targets),
		"POST /api/v1/mail/broadcasts/preview": reply(http.StatusOK, map[string]int{"recipients": 40, "no_address": 3, "objected": 2}),
		"GET /api/v1/auth/status": reply(http.StatusOK, map[string]any{"authenticated": true,
			"account": map[string]any{"id": "acc-1", "factors": map[string]any{"passkeys": 1, "totp": true}}}),
	}
	if send != nil {
		routes["POST /api/v1/mail/broadcasts"] = send
	}
	return newFakeCore(t, routes)
}

func textFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "text.txt")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// AC 1: wrong usage is exit 2 without a request.
func TestMailBroadcastUsage(t *testing.T) {
	configDir(t)
	f := mailCore(t, mailTargetsReady, nil)
	env := signIn(t, f)
	text := textFile(t, mailText)
	empty := textFile(t, " \n\t\n")
	base := []string{"mail", "broadcast", "--subject", mailSubject}
	for _, tc := range []struct {
		name string
		args []string
		msg  string
	}{
		{"no target", []string{"--text-file", text}, "exactly one target"},
		{"two targets", []string{"--department", mailDept, "--group", mailGroupA, "--text-file", text}, "exactly one target"},
		{"club without mandatory", []string{"--club", "--text-file", text}, "--club needs --mandatory"},
		{"basis without mandatory", []string{"--department", mailDept, "--basis", "§ 9", "--text-file", text}, "--basis goes with --mandatory"},
		{"no text", []string{"--department", mailDept}, "--text-file is missing"},
		{"empty text", []string{"--department", mailDept, "--text-file", empty}, "the text is empty"},
		{"missing file", []string{"--department", mailDept, "--text-file", filepath.Join(t.TempDir(), "none.txt")}, "cannot read the text file"},
		{"unknown option", []string{"--department", mailDept, "--text-file", text, "--bcc", "x"}, "flag provided but not defined"},
		{"wrong language", []string{"--department", mailDept, "--text-file", text, "--lang", "fr"}, "--lang must be de or en"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runCLI(t, env, "", append(slices.Clone(base), tc.args...)...)
			if r.code != 2 || !strings.Contains(r.stderr, tc.msg) || r.stdout != "" {
				t.Fatalf("result = %+v, want exit 2 with %q", r, tc.msg)
			}
			if strings.Contains(r.stderr, "Geheim") {
				t.Fatalf("subject or text in the message: %q", r.stderr)
			}
		})
	}
	r := runCLI(t, env, "", "mail", "broadcast", "--department", mailDept, "--subject", "s", "--text-file", "-")
	if r.code != 2 || !strings.Contains(r.stderr, "the text is empty") {
		t.Fatalf("empty stdin = %+v", r)
	}
	if got := f.callList(); len(got) != 0 {
		t.Fatalf("calls = %v", got)
	}
}

// AC 2: targets and preview always, the numbers on stderr; the POST only
// with --yes, once, with every field.
func TestMailBroadcastFlow(t *testing.T) {
	configDir(t)
	f := mailCore(t, mailTargetsReady, reply(http.StatusAccepted, map[string]string{"id": "run-1"}))
	env := signIn(t, f)
	text := textFile(t, mailText)
	args := []string{"mail", "broadcast", "--group", "Übungsleiter", "--subject", mailSubject, "--text-file", text}

	r := runCLI(t, env, "", args...)
	if r.code != 2 || !strings.Contains(r.stderr, "add --yes to send") || !strings.Contains(r.stderr, "Recipients: 40") ||
		!strings.Contains(r.stderr, "Without address: 3") || !strings.Contains(r.stderr, "Unsubscribed: 2 – they do not get it") || r.stdout != "" {
		t.Fatalf("without --yes = %+v", r)
	}
	r = runCLI(t, env, "", append(args, "--dry-run", "--yes")...)
	if r.code != 0 || !strings.Contains(r.stderr, "Recipients: 40") || r.stdout != "" {
		t.Fatalf("--dry-run = %+v", r)
	}
	if got := f.bodies["POST /api/v1/mail/broadcasts"]; got != nil {
		t.Fatalf("sent without --yes: %v", got)
	}
	if got := f.bodies["POST /api/v1/mail/broadcasts/preview"][0]; !reflect.DeepEqual(got, map[string]any{"target": map[string]any{"kind": "group", "id": mailGroupA}, "mandatory": false}) {
		t.Fatalf("preview body = %v", got)
	}

	r = runCLI(t, env, "", "mail", "broadcast", "--department", mailDept, "--subject", mailSubject, "--text-file", text,
		"--lang", "en", "--mandatory", "--basis", "§ 9", "--yes")
	if r.code != 0 || r.stdout != "run-1\n" || !strings.Contains(r.stderr, "Unsubscribed: 2 – they get it anyway") {
		t.Fatalf("--yes = %+v", r)
	}
	want := []map[string]any{{"target": map[string]any{"kind": "department", "id": mailDept}, "subject": mailSubject, "text": mailText,
		"lang": "en", "mandatory": true, "basis": "§ 9"}}
	if got := f.bodies["POST /api/v1/mail/broadcasts"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v, want %v", got, want)
	}
	// The club, and the text from stdin.
	r = runCLI(t, env, mailText, "mail", "broadcast", "--club", "--mandatory", "--subject", mailSubject, "--text-file", "-", "--yes")
	if r.code != 0 || r.stdout != "run-1\n" {
		t.Fatalf("--club = %+v", r)
	}
	last := f.bodies["POST /api/v1/mail/broadcasts"][1]
	if !reflect.DeepEqual(last["target"], map[string]any{"kind": "club", "id": ""}) || last["text"] != mailText || last["lang"] != "de" {
		t.Fatalf("club body = %v", last)
	}
}

// AC 3: reauth_required asks for the code and tries exactly once more.
func TestMailBroadcastReauth(t *testing.T) {
	text := textFile(t, mailText)
	for _, tc := range []struct {
		name      string
		freshened bool
		code      int
		posts     int
	}{
		{"confirmed", true, 0, 2},
		{"still not fresh", false, 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configDir(t)
			fresh := false
			f := mailCore(t, mailTargetsReady, func(w http.ResponseWriter, _ *http.Request) {
				if !fresh {
					writeJSONResponse(w, http.StatusForbidden, map[string]string{"error": "reauth_required"})
					return
				}
				writeJSONResponse(w, http.StatusAccepted, map[string]string{"id": "run-2"})
			})
			f.routes["POST /api/v1/auth/reauth/totp"] = func(w http.ResponseWriter, _ *http.Request) {
				fresh = tc.freshened
				writeJSONResponse(w, http.StatusOK, map[string]any{})
			}
			env := signIn(t, f)
			r := runCLI(t, env, "123456\n", "mail", "broadcast", "--department", mailDept, "--subject", mailSubject, "--text-file", text, "--yes")
			if r.code != tc.code || !strings.Contains(r.stderr, "Code from the authenticator app") {
				t.Fatalf("result = %+v", r)
			}
			if tc.code == 0 && r.stdout != "run-2\n" || tc.code != 0 && !strings.Contains(r.stderr, "needs a fresh confirmation") {
				t.Fatalf("result = %+v", r)
			}
			if n := len(f.bodies["POST /api/v1/mail/broadcasts"]); n != tc.posts {
				t.Fatalf("%d posts, want %d", n, tc.posts)
			}
			if got := f.bodies["POST /api/v1/auth/reauth/totp"]; !reflect.DeepEqual(got, []map[string]any{{"code": "123456"}}) {
				t.Fatalf("reauth = %v", got)
			}
		})
	}
	// With the text on stdin there is no line left for the code.
	configDir(t)
	f := mailCore(t, mailTargetsReady, reply(http.StatusForbidden, map[string]string{"error": "reauth_required"}))
	env := signIn(t, f)
	r := runCLI(t, env, mailText, "mail", "broadcast", "--department", mailDept, "--subject", mailSubject, "--text-file", "-", "--yes")
	if r.code != 1 || !strings.Contains(r.stderr, "stdin held the text") || len(f.bodies["POST /api/v1/mail/broadcasts"]) != 1 {
		t.Fatalf("stdin = %+v", r)
	}
}

// AC 4: the answers of the core have their own messages, which never hold
// subject or text.
func TestMailBroadcastErrors(t *testing.T) {
	text := textFile(t, mailText)
	notReady := map[string]any{"departments": []any{}, "groups": []any{}, "mailbox": "not_configured", "mandatory": "none"}
	for _, tc := range []struct {
		name    string
		targets any
		send    http.HandlerFunc
		args    []string
		code    int
		msg     string
		calls   int
	}{
		{"mailbox", notReady, nil, []string{"--department", mailDept}, 1, "mailbox is not set up", 1},
		{"mailbox password", withMailbox(notReady, "password_missing"), nil, []string{"--department", mailDept}, 1, "enter it again under Administration → Club → Email", 1},
		{"mailbox unknown", withMailbox(notReady, "checking"), nil, []string{"--department", mailDept}, 1, "mailbox is not ready; check it in the browser under Administration → Club → Email", 1},
		{"no recipients", mailTargetsReady, reply(http.StatusConflict, map[string]string{"error": "no_recipients"}), []string{"--department", mailDept}, 1, "no member of this target", 3},
		{"rate limited", mailTargetsReady, reply(http.StatusTooManyRequests, map[string]any{"error": "rate_limited", "fields": map[string]any{"limit": "recipients", "max": 2000}}),
			[]string{"--department", mailDept}, 1, "at most 2000 members", 3},
		{"per day", mailTargetsReady, reply(http.StatusTooManyRequests, map[string]any{"error": "rate_limited", "fields": map[string]any{"limit": "per_day", "max": 5}}),
			[]string{"--department", mailDept}, 1, "at most 5 per account", 3},
		{"mandatory forbidden", mailTargetsReady, reply(http.StatusForbidden, map[string]any{"error": "forbidden", "rights": []string{"core.mail.mandatory"}}),
			[]string{"--department", mailDept, "--mandatory"}, 1, "needs core.mail.mandatory", 3},
		{"basis", mailTargetsReady, reply(http.StatusBadRequest, map[string]any{"error": "invalid", "fields": map[string]any{"basis": "required"}}),
			[]string{"--department", mailDept, "--mandatory"}, 1, "--basis is needed", 3},
		{"subject and text", mailTargetsReady, reply(http.StatusBadRequest, map[string]any{"error": "invalid", "fields": map[string]any{"subject": "too_long", "text": "invalid_chars"}}),
			[]string{"--department", mailDept}, 1, "--subject is too long: at most 200 characters; the text holds control characters", 3},
		{"ambiguous group", mailTargetsReady, nil, []string{"--group", "Vorstand"}, 2, "several groups have this name", 1},
		{"unknown group", mailTargetsReady, nil, []string{"--group", "Geheimgruppe"}, 2, "no group you may write to", 1},
		{"unknown department", mailTargetsReady, nil, []string{"--department", "x"}, 2, "Candidates:\n  " + mailDept + "  Fußball / Jugend", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configDir(t)
			f := mailCore(t, tc.targets, tc.send)
			env := signIn(t, f)
			args := append([]string{"mail", "broadcast", "--subject", mailSubject, "--text-file", text, "--yes"}, tc.args...)
			r := runCLI(t, env, "", args...)
			if r.code != tc.code || !strings.Contains(r.stderr, tc.msg) {
				t.Fatalf("result = %+v, want exit %d with %q", r, tc.code, tc.msg)
			}
			if strings.Contains(r.stderr, "Geheim") {
				t.Fatalf("subject, text or name in the message: %q", r.stderr)
			}
			if n := len(f.callList()); n != tc.calls {
				t.Fatalf("calls = %v", f.callList())
			}
		})
	}
	configDir(t)
	f := mailCore(t, mailTargetsReady, nil)
	env := signIn(t, f)
	r := runCLI(t, env, "", "mail", "broadcast", "--group", "Vorstand", "--subject", "s", "--text-file", text)
	if !strings.Contains(r.stderr, mailGroupB+"  Vorstand") || strings.Contains(r.stderr, mailGroupA) {
		t.Fatalf("ambiguous candidates = %q", r.stderr)
	}
}

// AC 5: the runs as a table or unchanged as JSON; cancel, pause and resume.
func TestMailRuns(t *testing.T) {
	configDir(t)
	const list = `{"runs":[{"id":"run-1","created_by":"acc-1","target":{"kind":"department","id":"d1"},"target_name":"Fußball","mandatory":false,"lang":"de","status":"sending","recipients":40,"sent":12,"failed":1,"skipped_objection":2,"skipped_no_address":3,"created_at":"2026-11-23T08:00:00Z","finished_at":null,"retry_at":null,"paused_at":"2026-11-23T08:05:00Z"},` +
		`{"id":"run-2","created_by":"acc-1","target":{"kind":"club","id":""},"target_name":"","mandatory":true,"lang":"de","status":"done","recipients":300,"sent":300,"failed":0,"skipped_objection":0,"skipped_no_address":0,"created_at":"2026-11-22T08:00:00Z","finished_at":"2026-11-22T09:00:00Z","retry_at":null,"paused_at":null}]}`
	f := newFakeCore(t, map[string]http.HandlerFunc{
		"GET /api/v1/mail/broadcasts": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(list))
		},
		"POST /api/v1/mail/broadcasts/run-1/cancel": reply(http.StatusNoContent, nil),
		"POST /api/v1/mail/broadcasts/run-1/pause":  reply(http.StatusNoContent, nil),
		"POST /api/v1/mail/broadcasts/run-1/resume": reply(http.StatusNoContent, nil),
		"POST /api/v1/mail/broadcasts/run-2/cancel": reply(http.StatusConflict, map[string]string{"error": "finished"}),
	})
	env := signIn(t, f)
	r := runCLI(t, env, "", "mail", "broadcasts")
	lines := strings.Split(r.stdout, "\n")
	if r.code != 0 || len(lines) != 4 || !strings.HasPrefix(lines[0], "ID") || !strings.Contains(lines[0], "SENT/FAILED/RECIPIENTS") {
		t.Fatalf("table = %+v", r)
	}
	for i, want := range [][]string{{"run-1", "Fußball", "sending", "12/1/40", "paused"}, {"run-2", "all members", "done", "300/0/300", "mandatory"}} {
		for _, w := range want {
			if !strings.Contains(lines[i+1], w) {
				t.Errorf("line %d = %q, want %q", i+1, lines[i+1], w)
			}
		}
	}
	r = runCLI(t, env, "", "mail", "broadcasts", "--json")
	if r.code != 0 || r.stdout != list+"\n" {
		t.Fatalf("--json = %q", r.stdout)
	}
	var check map[string]any
	if json.Unmarshal([]byte(r.stdout), &check) != nil {
		t.Fatal("--json is no JSON")
	}
	for action, want := range map[string]string{"cancel": "cancelled\n", "pause": "paused\n", "resume": "resumed\n"} {
		if r := runCLI(t, env, "", "mail", action, "run-1"); r.code != 0 || r.stdout != want {
			t.Fatalf("%s = %+v", action, r)
		}
	}
	r = runCLI(t, env, "", "mail", "cancel", "run-2")
	if r.code != 1 || !strings.Contains(r.stderr, "the run has ended already") {
		t.Fatalf("finished = %+v", r)
	}
	for _, args := range [][]string{{"mail"}, {"mail", "send"}, {"mail", "cancel"}, {"mail", "pause", "a", "b"}} {
		if r := runCLI(t, env, "", args...); r.code != 2 {
			t.Errorf("%v = %+v", args, r)
		}
	}
	want := []string{"GET /api/v1/mail/broadcasts", "GET /api/v1/mail/broadcasts", "POST /api/v1/mail/broadcasts/run-1/cancel",
		"POST /api/v1/mail/broadcasts/run-1/pause", "POST /api/v1/mail/broadcasts/run-1/resume", "POST /api/v1/mail/broadcasts/run-2/cancel"}
	got := f.callList()
	// The map gives the actions in any order.
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
}

// withMailbox copies targets with another state of the mailbox.
func withMailbox(targets map[string]any, state string) map[string]any {
	out := maps.Clone(targets)
	out["mailbox"] = state
	return out
}
