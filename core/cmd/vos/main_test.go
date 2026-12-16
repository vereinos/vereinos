package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/version"
)

const testToken = "tok-0123456789"

// fakeCore answers like the core's API and records every request.
type fakeCore struct {
	t      *testing.T
	srv    *httptest.Server
	mu     sync.Mutex
	calls  []string
	bodies map[string][]map[string]any
	routes map[string]http.HandlerFunc
}

func newFakeCore(t *testing.T, routes map[string]http.HandlerFunc) *fakeCore {
	t.Helper()
	f := &fakeCore{t: t, routes: routes, bodies: map[string][]map[string]any{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		data, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(data))
		f.mu.Lock()
		f.calls = append(f.calls, key)
		if len(data) > 0 {
			var m map[string]any
			if err := json.Unmarshal(data, &m); err != nil {
				t.Errorf("%s: body is no JSON object: %s", key, data)
			}
			f.bodies[key] = append(f.bodies[key], m)
			if ct := r.Header.Get("Content-Type"); ct != "application/json" {
				t.Errorf("%s: Content-Type %q", key, ct)
			}
		}
		f.mu.Unlock()
		if r.Header.Get("Origin") != "" {
			t.Errorf("%s: the CLI sent an Origin header", key)
		}
		if key != "POST /api/v1/auth/cli/login" && r.Header.Get("Authorization") != "Bearer "+testToken {
			writeJSONResponse(w, http.StatusUnauthorized, map[string]string{"error": "unauthenticated"})
			return
		}
		h, ok := routes[key]
		if !ok {
			t.Errorf("unexpected request %s", key)
			writeJSONResponse(w, http.StatusNotFound, map[string]string{"error": "not_found"})
			return
		}
		h(w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeCore) callList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func writeJSONResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func reply(status int, v any) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if v == nil {
			w.WriteHeader(status)
			return
		}
		writeJSONResponse(w, status, v)
	}
}

// configDir points os.UserConfigDir at a temporary directory and returns
// the path of the session file.
func configDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	t.Setenv("HOME", dir)
	path, err := sessionPath()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(path, dir) {
		t.Skipf("config directory %s ignores the test environment", path)
	}
	return path
}

type result struct {
	code           int
	stdout, stderr string
}

func runCLI(t *testing.T, env map[string]string, stdin string, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errOut, func(k string) string { return env[k] })
	return result{code, out.String(), errOut.String()}
}

// signIn writes a session for the fake core.
func signIn(t *testing.T, f *fakeCore) map[string]string {
	t.Helper()
	if err := saveSession(savedSession{URL: f.srv.URL, Token: testToken, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	return map[string]string{"VOS_URL": f.srv.URL}
}

func TestLoginLogout(t *testing.T) {
	path := configDir(t)
	expires := time.Now().Add(12 * time.Hour).UTC().Truncate(time.Second)
	f := newFakeCore(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/cli/login": func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				t.Error("login sent an Authorization header")
			}
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			if in["code"] != "the-code" {
				writeJSONResponse(w, http.StatusUnauthorized, map[string]string{"error": "invalid_token"})
				return
			}
			writeJSONResponse(w, http.StatusOK, map[string]any{"token": testToken, "expires_at": expires.Format(time.RFC3339),
				"account": map[string]string{"id": "acc-1", "display_name": "Erika"}})
		},
		"POST /api/v1/auth/logout": reply(http.StatusOK, map[string]any{}),
	})
	env := map[string]string{"VOS_URL": f.srv.URL}

	r := runCLI(t, env, "wrong\n", "login")
	if r.code != 1 || !strings.Contains(r.stderr, "sign-in code is wrong") {
		t.Fatalf("login with a wrong code = %+v", r)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("failed login left a session file")
	}

	r = runCLI(t, env, "  the-code \n", "login")
	if r.code != 0 || !strings.Contains(r.stdout, "Signed in") || !strings.Contains(r.stdout, "Erika") {
		t.Fatalf("login = %+v", r)
	}
	if strings.Contains(r.stdout+r.stderr, testToken) || strings.Contains(r.stdout+r.stderr, "the-code") {
		t.Fatalf("login printed a secret: %+v", r)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"url": f.srv.URL, "token": testToken, "expires_at": expires.Format(time.RFC3339)}
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("session file = %v, want %v", saved, want)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
			t.Fatalf("session file mode %v, want 0600", fi.Mode().Perm())
		}
		if fi, _ := os.Stat(filepath.Dir(path)); fi.Mode().Perm() != 0o700 {
			t.Fatalf("session directory mode %v, want 0700", fi.Mode().Perm())
		}
	}

	r = runCLI(t, env, "", "logout")
	if r.code != 0 {
		t.Fatalf("logout = %+v", r)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("logout left the session file")
	}
	if got := f.callList(); got[len(got)-1] != "POST /api/v1/auth/logout" {
		t.Fatalf("calls = %v", got)
	}

	// Without a reachable core the file goes as well.
	signIn(t, f)
	f.srv.Close()
	r = runCLI(t, env, "", "logout")
	if r.code != 0 || !strings.Contains(r.stderr, "cannot reach") {
		t.Fatalf("logout without core = %+v", r)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("logout without core left the session file")
	}
}

func TestLoginReadsStdinOnly(t *testing.T) {
	configDir(t)
	r := runCLI(t, nil, "", "login", "the-code")
	if r.code != 2 {
		t.Fatalf("login with the code as argument = %+v", r)
	}
	r = runCLI(t, map[string]string{"VOS_URL": "http://127.0.0.1:1"}, "", "login")
	if r.code != 1 || !strings.Contains(r.stderr, "no input") {
		t.Fatalf("login without input = %+v", r)
	}
}

func TestMembersListPages(t *testing.T) {
	configDir(t)
	all := make([]map[string]any, 501)
	for i := range all {
		all[i] = map[string]any{"id": fmt.Sprintf("m%03d", i), "given_name": "Erika", "family_name": fmt.Sprintf("Muster%03d", i),
			"joined_on": "2020-01-01", "left_on": nil, "status": "active"}
	}
	all[500]["left_on"] = "2026-12-31"
	var queries []string
	f := newFakeCore(t, map[string]http.HandlerFunc{
		"GET /api/v1/members": func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			queries = append(queries, q.Encode())
			var off int
			fmt.Sscan(q.Get("offset"), &off)
			end := min(off+500, len(all))
			writeJSONResponse(w, http.StatusOK, map[string]any{"members": all[off:end], "limit": 500, "offset": off})
		},
	})
	env := signIn(t, f)
	r := runCLI(t, env, "", "members", "list", "--status", "all")
	if r.code != 0 {
		t.Fatalf("members list = %+v", r)
	}
	want := []string{"limit=500&offset=0&status=all", "limit=500&offset=500&status=all"}
	if !reflect.DeepEqual(queries, want) {
		t.Fatalf("queries = %v, want %v", queries, want)
	}
	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if len(lines) != 502 || !strings.HasPrefix(lines[0], "ID") || !strings.Contains(lines[501], "Muster500") || !strings.Contains(lines[501], "2026-12-31") {
		t.Fatalf("table has %d lines: %q … %q", len(lines), lines[0], lines[len(lines)-1])
	}

	queries = nil
	r = runCLI(t, env, "", "members", "list", "--json")
	var got []map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil || len(got) != 501 {
		t.Fatalf("--json: %d members, %v", len(got), err)
	}
	if !strings.HasSuffix(queries[0], "status=active") {
		t.Fatalf("default status: %v", queries)
	}
	if r := runCLI(t, env, "", "members", "list", "--status", "gone"); r.code != 2 {
		t.Fatalf("invalid status = %+v", r)
	}
}

func TestMembersAddLeave(t *testing.T) {
	configDir(t)
	f := newFakeCore(t, map[string]http.HandlerFunc{
		"POST /api/v1/members":           reply(http.StatusCreated, map[string]any{"id": "new-id", "status": "active"}),
		"POST /api/v1/members/m 1/leave": reply(http.StatusOK, map[string]any{"id": "m 1", "status": "active"}),
	})
	env := signIn(t, f)
	r := runCLI(t, env, "", "members", "add", "--given-name", "Erika", "--family-name", "Mustermann", "--joined-on", "2026-10-01")
	if r.code != 0 || r.stdout != "new-id\n" {
		t.Fatalf("members add = %+v", r)
	}
	r = runCLI(t, env, "", "members", "leave", "m 1", "--on", "2026-12-31")
	if r.code != 0 {
		t.Fatalf("members leave = %+v", r)
	}
	if got, want := f.bodies["POST /api/v1/members"], []map[string]any{{"given_name": "Erika", "family_name": "Mustermann", "joined_on": "2026-10-01"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("add body = %v, want %v", got, want)
	}
	if got, want := f.bodies["POST /api/v1/members/m 1/leave"], []map[string]any{{"left_on": "2026-12-31"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("leave body = %v, want %v", got, want)
	}

	r = runCLI(t, env, "", "members", "add", "--given-name", "Erika", "--family-name", "Mustermann", "--joined-on", "2026-10-01",
		"--department", "d-1", "--fee-type", "f-1")
	if r.code != 0 || r.stdout != "new-id\n" {
		t.Fatalf("members add --department = %+v", r)
	}
	if got, want := f.bodies["POST /api/v1/members"][1], map[string]any{"given_name": "Erika", "family_name": "Mustermann",
		"joined_on": "2026-10-01", "department_id": "d-1", "fee_type_id": "f-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("add body with department = %v, want %v", got, want)
	}

	for _, args := range [][]string{
		{"members", "add", "--given-name", "Erika", "--family-name", "M", "--joined-on", "2026-10-01", "--fee-type", "f-1"},
		{"members", "add", "--given-name", "Erika", "--family-name", "M"},
		{"members", "add", "--given-name", "Erika", "--family-name", "M", "--joined-on", "1.10.2026"},
		{"members", "leave", "m1"},
		{"members", "leave", "--on", "2026-12-31"},
		{"members", "leave", "a", "b", "--on", "2026-12-31"},
		{"members", "show", "m1"},
	} {
		if r := runCLI(t, env, "", args...); r.code != 2 {
			t.Errorf("%v = %+v, want exit 2", args, r)
		}
	}
	if n := len(f.callList()); n != 3 {
		t.Fatalf("wrong invocations reached the core: %v", f.callList())
	}
}

// With a role for some departments only, the core asks for a department;
// the CLI says which flag gives it. Other field codes stay as they are.
func TestMembersAddDepartmentRequired(t *testing.T) {
	for _, c := range []struct {
		fields map[string]string
		want   string
	}{
		{map[string]string{"department_id": "required"}, "vos: " + errDepartmentRequired.Error() + "\n"},
		{map[string]string{"department_id": "unknown"}, "vos: invalid input (department_id: unknown)\n"},
		{map[string]string{"fee_type_id": "other_department"}, "vos: invalid input (fee_type_id: other_department)\n"},
	} {
		configDir(t)
		f := newFakeCore(t, map[string]http.HandlerFunc{
			"POST /api/v1/members": reply(http.StatusBadRequest, map[string]any{"error": "invalid", "fields": c.fields}),
		})
		env := signIn(t, f)
		r := runCLI(t, env, "", "members", "add", "--given-name", "Erika", "--family-name", "M", "--joined-on", "2026-10-01")
		if r.code != 1 || r.stderr != c.want {
			t.Errorf("%v = %+v, want %q", c.fields, r, c.want)
		}
	}
}

func TestRoles(t *testing.T) {
	configDir(t)
	f := newFakeCore(t, map[string]http.HandlerFunc{
		"GET /api/v1/roles": reply(http.StatusOK, map[string]any{"roles": []map[string]any{
			{"id": "admin", "name": "Administration", "builtin": true, "rights": []string{}},
			{"id": "kasse", "name": "Kasse", "builtin": false, "rights": []string{"core.members.read", "core.roles.read"}},
			{"id": "leitung", "name": "Leitung", "builtin": false, "rights": []string{"core.members.read"}},
		}}),
		"GET /api/v1/roles/rights": reply(http.StatusOK, map[string]any{"rights": []string{"core.members.read", "core.roles.read"}}),
		// Only roles that can be assigned with a scope are asked.
		"GET /api/v1/roles/leitung/scoped": reply(http.StatusOK, map[string]any{"scoped": []map[string]string{{"principal": "acc-7", "department": "dep-1"}}}),
	})
	env := signIn(t, f)
	r := runCLI(t, env, "", "roles", "list")
	if r.code != 0 || !strings.Contains(r.stdout, "all (built-in)") || !strings.Contains(r.stdout, "core.members.read, core.roles.read") {
		t.Fatalf("roles list = %+v", r)
	}
	scoped := regexp.MustCompile(`(?s)With a scope.*\nROLE\s+PRINCIPAL\s+DEPARTMENT\s*\nleitung\s+acc-7\s+dep-1\s*\n$`)
	if !scoped.MatchString(r.stdout) {
		t.Fatalf("roles list does not show the assignment with a scope apart:\n%s", r.stdout)
	}
	r = runCLI(t, env, "", "roles", "list", "--json")
	var roles []map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &roles); err != nil || len(roles) != 3 {
		t.Fatalf("roles list --json = %+v", r)
	}
	r = runCLI(t, env, "", "roles", "rights")
	if r.code != 0 || r.stdout != "core.members.read\ncore.roles.read\n" {
		t.Fatalf("roles rights = %+v", r)
	}
}

func TestRolesAssignReauth(t *testing.T) {
	status := func(totp bool) http.HandlerFunc {
		return reply(http.StatusOK, map[string]any{"authenticated": true, "account": map[string]any{"id": "acc-1", "factors": map[string]any{"passkeys": 1, "totp": totp}}})
	}
	const assign = "PUT /api/v1/roles/kasse/principals/acc-2"
	cases := []struct {
		name      string
		totp      bool
		reauth    http.HandlerFunc
		args      []string
		code      int
		calls     []string
		msg       string
		reauthReq map[string]any
	}{
		{
			name: "totp", totp: true, reauth: reply(http.StatusOK, map[string]any{}), args: []string{"roles", "assign", "kasse", "acc-2"},
			code: 0, calls: []string{assign, "GET /api/v1/auth/status", "POST /api/v1/auth/reauth/totp", assign}, msg: "assigned",
		},
		{
			name: "wrong code", totp: true, reauth: reply(http.StatusUnauthorized, map[string]string{"error": "totp_invalid"}), args: []string{"roles", "assign", "kasse", "acc-2"},
			code: 1, calls: []string{assign, "GET /api/v1/auth/status", "POST /api/v1/auth/reauth/totp"}, msg: "the code is wrong",
		},
		{
			name: "passkey only", totp: false, args: []string{"roles", "assign", "kasse", "acc-2"},
			code: 1, calls: []string{assign, "GET /api/v1/auth/status"}, msg: "vos login",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			configDir(t)
			fresh := false
			routes := map[string]http.HandlerFunc{
				assign: func(w http.ResponseWriter, _ *http.Request) {
					if !fresh {
						writeJSONResponse(w, http.StatusForbidden, map[string]string{"error": "reauth_required"})
						return
					}
					w.WriteHeader(http.StatusNoContent)
				},
				"GET /api/v1/auth/status": status(tc.totp),
			}
			if tc.reauth != nil {
				routes["POST /api/v1/auth/reauth/totp"] = func(w http.ResponseWriter, r *http.Request) {
					tc.reauth(w, r)
					fresh = tc.code == 0
				}
			}
			f := newFakeCore(t, routes)
			env := signIn(t, f)
			r := runCLI(t, env, "123456\n", tc.args...)
			if r.code != tc.code || !strings.Contains(r.stdout+r.stderr, tc.msg) {
				t.Fatalf("result = %+v", r)
			}
			if got := f.callList(); !reflect.DeepEqual(got, tc.calls) {
				t.Fatalf("calls = %v, want %v", got, tc.calls)
			}
			if tc.reauth != nil {
				if got := f.bodies["POST /api/v1/auth/reauth/totp"]; !reflect.DeepEqual(got, []map[string]any{{"code": "123456"}}) {
					t.Fatalf("reauth body = %v", got)
				}
			}
			if strings.Contains(r.stdout+r.stderr, "123456") || strings.Contains(r.stdout+r.stderr, testToken) {
				t.Fatalf("printed a secret: %+v", r)
			}
		})
	}
}

// A 403 forbidden names the missing rights; describe turns them into one
// message for every command. Without rights the general message stays.
func TestForbiddenNamesRights(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"one right", `{"error":"forbidden","rights":["core.roles.read"]}`,
			"vos: not allowed: this needs the right core.roles.read; ask an administrator\n"},
		{"one of two", `{"error":"forbidden","rights":["core.modules.manage","core.system.read"],"any":true}`,
			"vos: not allowed: this needs one of the rights core.modules.manage or core.system.read; ask an administrator\n"},
		{"both", `{"error":"forbidden","rights":["core.roles.read","core.system.read"]}`,
			"vos: not allowed: this needs the rights core.roles.read and core.system.read; ask an administrator\n"},
		{"three", `{"error":"forbidden","rights":["a.b.c","d.e.f","g.h.i"]}`,
			"vos: not allowed: this needs the rights a.b.c, d.e.f and g.h.i; ask an administrator\n"},
		{"any with one right", `{"error":"forbidden","rights":["core.roles.read"],"any":true}`,
			"vos: not allowed: this needs the right core.roles.read; ask an administrator\n"},
		{"without rights", `{"error":"forbidden"}`,
			"vos: " + bareForbidden + "\n"},
		{"empty rights", `{"error":"forbidden","rights":[]}`,
			"vos: " + bareForbidden + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configDir(t)
			f := newFakeCore(t, map[string]http.HandlerFunc{
				"GET /api/v1/roles": func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					_, _ = w.Write([]byte(tc.body))
				},
			})
			r := runCLI(t, signIn(t, f), "", "roles", "list")
			if r.code != 1 || r.stdout != "" || r.stderr != tc.want {
				t.Fatalf("got %+v, want exit 1 with %q", r, tc.want)
			}
		})
	}
}

func TestUnassignAndErrors(t *testing.T) {
	configDir(t)
	f := newFakeCore(t, map[string]http.HandlerFunc{
		"DELETE /api/v1/roles/admin/principals/acc-1": reply(http.StatusConflict, map[string]string{"error": "last_admin"}),
		"DELETE /api/v1/roles/kasse/principals/acc-1": reply(http.StatusNoContent, nil),
		"POST /api/v1/members": func(w http.ResponseWriter, _ *http.Request) {
			writeJSONResponse(w, http.StatusBadRequest, map[string]any{"error": "invalid", "fields": map[string]string{"joined_on": "in_future", "family_name": "too_long"}})
		},
		"GET /api/v1/roles/rights": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "42")
			writeJSONResponse(w, http.StatusTooManyRequests, map[string]string{"error": "too_many_requests"})
		},
		"GET /api/v1/roles": reply(http.StatusForbidden, map[string]string{"error": "forbidden"}),
		// The core asks no confirmation for members; vos must not try one.
		"POST /api/v1/members/m-1/leave": reply(http.StatusForbidden, map[string]string{"error": "reauth_required"}),
		"POST /api/v1/members/m-2/leave": reply(http.StatusForbidden, map[string]string{"error": "forbidden"}),
		"POST /api/v1/members/m-3/leave": reply(http.StatusForbidden, map[string]any{"error": "forbidden", "rights": []string{"core.members.write"}}),
		"PUT /api/v1/roles/kasse/principals/acc-2": func(w http.ResponseWriter, _ *http.Request) {
			writeJSONResponse(w, http.StatusBadRequest, map[string]any{"error": "invalid", "fields": map[string]string{"principal": "member_leaving"}})
		},
		"PUT /api/v1/roles/leitung/scoped/acc-2/dep-1":    reply(http.StatusNoContent, nil),
		"DELETE /api/v1/roles/leitung/scoped/acc-2/dep-1": reply(http.StatusNoContent, nil),
		"PUT /api/v1/roles/kasse/scoped/acc-2/dep-1":      reply(http.StatusBadRequest, map[string]string{"error": "not_scopable"}),
		"PUT /api/v1/roles/admin/scoped/acc-2/dep-1":      reply(http.StatusBadRequest, map[string]string{"error": "admin_not_allowed"}),
		"PUT /api/v1/roles/leitung/scoped/acc-2/dep-9": func(w http.ResponseWriter, _ *http.Request) {
			writeJSONResponse(w, http.StatusBadRequest, map[string]any{"error": "invalid", "fields": map[string]string{"department": "unknown"}})
		},
	})
	env := signIn(t, f)
	for _, tc := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{"roles", "unassign", "kasse", "acc-1"}, 0, "Role kasse withdrawn from acc-1."},
		{[]string{"roles", "unassign", "admin", "acc-1"}, 1, "no account with the admin role"},
		{[]string{"members", "add", "--given-name", "E", "--family-name", "M", "--joined-on", "2099-01-01"}, 1, "invalid input (family_name: too_long, joined_on: in_future)"},
		{[]string{"roles", "rights"}, 1, "try again in 42 seconds"},
		{[]string{"roles", "list"}, 1, "not allowed: your roles do not permit this here; ask an administrator"},
		{[]string{"members", "leave", "m-1", "--on", "2026-10-01"}, 1, "needs a fresh confirmation"},
		{[]string{"members", "leave", "m-2", "--on", "2026-10-01"}, 1, "vos: not allowed: this person's account holds roles you may not withdraw (such as administration); ask an administrator to record the leaving\n"},
		{[]string{"members", "leave", "m-3", "--on", "2026-10-01"}, 1, "vos: not allowed: this needs the right core.members.write; ask an administrator\n"},
		{[]string{"roles", "assign", "kasse", "acc-2"}, 1, "vos: not assigned: this person has a leaving date; their account gets no new role, because its roles end on that day\n"},
		{[]string{"roles", "assign", "leitung", "acc-2", "--department", "dep-1"}, 0, "Role leitung assigned to acc-2 for department dep-1."},
		{[]string{"roles", "unassign", "leitung", "acc-2", "--department", "dep-1"}, 0, "Role leitung withdrawn from acc-2 for department dep-1."},
		{[]string{"roles", "assign", "kasse", "acc-2", "--department", "dep-1"}, 1, "vos: not assigned: the role kasse cannot be given for one department only, because it contains rights that always apply to the whole club"},
		{[]string{"roles", "assign", "admin", "acc-2", "--department", "dep-1"}, 1, "admin is assigned only directly and club-wide"},
		{[]string{"roles", "assign", "leitung", "acc-2", "--department", "dep-9"}, 1, "no such department"},
		{[]string{"roles", "assign", "kasse"}, 2, "want 2 argument(s)"},
		{[]string{"roles", "create", "x"}, 2, "unknown command"},
		{[]string{"nothing"}, 2, "vos – VereinOS administration"},
	} {
		r := runCLI(t, env, "", tc.args...)
		if r.code != tc.code || !strings.Contains(r.stdout+r.stderr, tc.msg) {
			t.Errorf("%v = %+v, want exit %d with %q", tc.args, r, tc.code, tc.msg)
		}
	}

	// 401 from the core, e.g. after the session ended there.
	if err := saveSession(savedSession{URL: f.srv.URL, Token: "other", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if r := runCLI(t, env, "", "roles", "list"); r.code != 1 || !strings.Contains(r.stderr, "not signed in, run vos login") {
		t.Fatalf("401 = %+v", r)
	}
}

func TestSessionChecks(t *testing.T) {
	path := configDir(t)
	f := newFakeCore(t, map[string]http.HandlerFunc{})
	env := map[string]string{"VOS_URL": f.srv.URL}
	if r := runCLI(t, env, "", "roles", "list"); r.code != 1 || !strings.Contains(r.stderr, "not signed in, run vos login") {
		t.Fatalf("without session = %+v", r)
	}
	if err := saveSession(savedSession{URL: f.srv.URL, Token: testToken, ExpiresAt: time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if r := runCLI(t, env, "", "roles", "list"); r.code != 1 || !strings.Contains(r.stderr, "expired") {
		t.Fatalf("expired session = %+v", r)
	}
	signIn(t, f)
	// The token only goes to the address it belongs to.
	if r := runCLI(t, nil, "", "roles", "list", "--url", "https://verein.example"); r.code != 1 || !strings.Contains(r.stderr, "signed in to "+f.srv.URL) {
		t.Fatalf("other address = %+v", r)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := runCLI(t, env, "", "roles", "list"); r.code != 1 || !strings.Contains(r.stderr, "damaged") {
		t.Fatalf("damaged session = %+v", r)
	}
	if len(f.callList()) != 0 {
		t.Fatalf("requests reached the core: %v", f.callList())
	}
}

func TestURL(t *testing.T) {
	configDir(t)
	for _, tc := range []struct {
		raw  string
		want string
		ok   bool
	}{
		{"http://127.0.0.1:8300", "http://127.0.0.1:8300", true},
		{"http://localhost:8300/", "http://localhost:8300", true},
		{"http://[::1]:8300", "http://[::1]:8300", true},
		{"https://verein.example", "https://verein.example", true},
		{"https://verein.example:8443/", "https://verein.example:8443", true},
		{"http://verein.example", "", false},
		{"http://192.168.1.10:8300", "", false},
		{"ftp://verein.example", "", false},
		{"verein.example", "", false},
		{"https://verein.example/vos", "", false},
		{"https://user@verein.example", "", false},
	} {
		got, err := baseURL(tc.raw)
		if tc.ok != (err == nil) || got != tc.want {
			t.Errorf("baseURL(%q) = %q, %v", tc.raw, got, err)
		}
	}
	for _, args := range [][]string{
		{"login", "--url", "http://verein.example"},
		{"members", "list", "--url", "http://verein.example"},
		{"roles", "list"},
	} {
		r := runCLI(t, map[string]string{"VOS_URL": "http://verein.example"}, "code\n", args...)
		if r.code != 2 || !strings.Contains(r.stderr, "unencrypted") {
			t.Errorf("%v = %+v, want exit 2", args, r)
		}
	}
}

func TestVersionAndModules(t *testing.T) {
	if r := runCLI(t, nil, "", "version"); r.code != 0 || r.stdout == "" {
		t.Fatalf("version = %+v", r)
	}
	if r := runCLI(t, nil, ""); r.code != 2 || !strings.Contains(r.stderr, "vos login") || r.stdout != "" {
		t.Fatalf("usage = %+v", r)
	}
	for _, args := range [][]string{{"version"}, {"--version"}} {
		if r := runCLI(t, nil, "", args...); r.code != 0 || r.stdout != version.Version+"\n" || r.stderr != "" {
			t.Errorf("%v = %+v", args, r)
		}
	}
	for _, arg := range []string{"help", "-h", "--help"} {
		if r := runCLI(t, nil, "", arg); r.code != 0 || r.stdout != usage || r.stderr != "" {
			t.Errorf("%s = %+v, want the usage on stdout", arg, r)
		}
	}
}

// The help fits an 80-column terminal.
func TestUsageWidth(t *testing.T) {
	for i, line := range strings.Split(usage, "\n") {
		if n := utf8.RuneCountInString(line); n > 80 {
			t.Errorf("usage line %d has %d characters: %q", i+1, n, line)
		}
	}
}

// The usage of mail broadcast says that --yes wants a file, not stdin:
// stdin holds the text, so vos could not ask for a fresh confirmation.
func TestUsageBroadcastYesFromFile(t *testing.T) {
	flat := strings.Join(strings.Fields(usage), " ")
	if !strings.Contains(flat, "with --yes read the text from a file, not -") {
		t.Error("usage lacks the hint on --yes and a file instead of -")
	}
}

// The help and unknown-command rule shared with vos-core and vos-supervisor.
func TestHelpAndUnknownCommands(t *testing.T) {
	configDir(t)
	for _, tc := range []struct {
		args []string
		code int
		// msg is the error line on stderr; empty for the help.
		msg string
		// full asks for the whole usage, otherwise the hint to it is enough.
		full bool
	}{
		{[]string{"bakup"}, 2, `vos: unknown command "bakup"`, true},
		{[]string{"members"}, 2, `vos: missing subcommand for "members"`, true},
		{[]string{"module"}, 2, `vos: missing subcommand for "module"`, true},
		{[]string{"roles"}, 2, `vos: missing subcommand for "roles"`, true},
		{[]string{"module", "validate"}, 2, `vos: missing file for "module validate"`, true},
		{[]string{"module", "check", "x.json"}, 2, `vos: unknown command "module check"`, true},
		{[]string{"members", "join"}, 2, `vos: unknown command "members join"`, true},
		{[]string{"members", "bakup", "x"}, 2, `vos: unknown command "members bakup"`, true},
		{[]string{"roles", "create", "x"}, 2, `vos: unknown command "roles create"`, true},
		{[]string{"help", "members"}, 2, `vos: unknown command "help members"`, true},
		{[]string{"--version", "x"}, 2, `vos: unknown command "--version x"`, true},
		// A bare help after a command is no help request: it may be an argument.
		{[]string{"members", "help"}, 2, `vos: unknown command "members help"`, true},
		{[]string{"version", "help"}, 2, `vos: unknown command "version help"`, true},
		{[]string{"login", "help"}, 2, `vos: login: want 0 argument(s), got 1`, false},
		{[]string{"help"}, 0, "", true},
		{[]string{"-h"}, 0, "", true},
		{[]string{"--help"}, 0, "", true},
		{[]string{"members", "--help"}, 0, "", true},
		{[]string{"roles", "-h"}, 0, "", true},
		{[]string{"login", "--help"}, 0, "", true},
		{[]string{"logout", "-h"}, 0, "", true},
		{[]string{"module", "--help"}, 0, "", true},
		{[]string{"version", "--help"}, 0, "", true},
		{[]string{"members", "list", "--help"}, 0, "", true},
	} {
		r := runCLI(t, nil, "", tc.args...)
		out := r.stdout + r.stderr
		hasUsage := strings.Contains(out, "vos login")
		if r.code != tc.code || tc.full && !hasUsage || !hasUsage && !strings.Contains(out, "Run vos without arguments for help.") {
			t.Errorf("%v = %+v, want exit %d with the usage or the hint to it", tc.args, r, tc.code)
			continue
		}
		if tc.msg == "" && strings.HasPrefix(r.stderr, "vos: ") || tc.msg != "" && !strings.HasPrefix(r.stderr, tc.msg+"\n") {
			t.Errorf("%v: stderr %q, want it to start with %q", tc.args, r.stderr, tc.msg)
		}
		if tc.code == 2 && r.stdout != "" {
			t.Errorf("%v: usage on stdout: %q", tc.args, r.stdout)
		}
	}
}

// Without --yes, members erase says what goes and calls nothing; with it,
// a reauth_required brings the code prompt and one more try.
func TestMembersErase(t *testing.T) {
	configDir(t)
	const erase = "POST /api/v1/members/m-1/erase"
	fresh := false
	f := newFakeCore(t, map[string]http.HandlerFunc{
		erase: func(w http.ResponseWriter, _ *http.Request) {
			if !fresh {
				writeJSONResponse(w, http.StatusForbidden, map[string]string{"error": "reauth_required"})
				return
			}
			writeJSONResponse(w, http.StatusOK, map[string]string{"erasure": "e-1"})
		},
		"GET /api/v1/auth/status": reply(http.StatusOK, map[string]any{"authenticated": true, "account": map[string]any{"id": "acc-1", "factors": map[string]any{"totp": true}}}),
		"POST /api/v1/auth/reauth/totp": func(w http.ResponseWriter, _ *http.Request) {
			fresh = true
			writeJSONResponse(w, http.StatusOK, map[string]any{})
		},
		"POST /api/v1/members/m-2/erase": reply(http.StatusConflict, map[string]string{"error": "self"}),
		"POST /api/v1/members/m-3/erase": reply(http.StatusForbidden, map[string]string{"error": "forbidden"}),
		"POST /api/v1/members/m-4/erase": reply(http.StatusForbidden, map[string]any{"error": "forbidden", "rights": []string{"core.privacy.manage"}}),
	})
	env := signIn(t, f)

	r := runCLI(t, env, "", "members", "erase", "m-1")
	if r.code != 2 || !strings.Contains(r.stderr, "--yes") || !strings.Contains(r.stderr, "account") || !strings.Contains(r.stderr, "members without an account") || !strings.Contains(r.stderr, "cannot be undone") {
		t.Fatalf("without --yes = %+v", r)
	}
	if calls := f.callList(); len(calls) != 0 {
		t.Fatalf("without --yes the core was called: %v", calls)
	}

	r = runCLI(t, env, "123456\n", "members", "erase", "m-1", "--yes")
	if r.code != 0 || r.stdout != "erasure queued\n" {
		t.Fatalf("with --yes = %+v", r)
	}
	if got, want := f.callList(), []string{erase, "GET /api/v1/auth/status", "POST /api/v1/auth/reauth/totp", erase}; !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	if got := f.bodies[erase]; len(got) != 0 {
		t.Fatalf("erase sent a body: %v", got)
	}

	if r := runCLI(t, env, "", "members", "erase", "m-2", "--yes"); r.code != 1 || !strings.Contains(r.stderr, "your own member") {
		t.Fatalf("own member = %+v", r)
	}
	if r := runCLI(t, env, "", "members", "erase", "m-3", "--yes"); r.code != 1 || !strings.Contains(r.stderr, "roles you may not withdraw") {
		t.Fatalf("forbidden = %+v", r)
	}
	if r := runCLI(t, env, "", "members", "erase", "m-4", "--yes"); r.code != 1 || r.stderr != "vos: not allowed: this needs the right core.privacy.manage; ask an administrator\n" {
		t.Fatalf("forbidden with right = %+v", r)
	}
	if r := runCLI(t, env, "", "members", "erase", "--yes"); r.code != 2 {
		t.Fatalf("without id = %+v", r)
	}
}
