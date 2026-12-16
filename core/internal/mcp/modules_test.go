package mcp

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/jws"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modcall"
)

const (
	moduleIssuer = "https://verein.example"
	itemsRead    = access.Right("testmod.items.read")
	notesRead    = access.Right("testmod.notes.read")
	countItems   = "testmod__count_items"
	listNotes    = "testmod__list_notes"
	// secretSubject is what pairwise subjects contain in these tests; it
	// must never show up in a log or the audit log.
	secretSubject = "pairwise-geheim"
)

var testModuleManifest = `{
  "id": "testmod", "version": "2026.11.0", "name": {"de": "Testmodul", "en": "Test module"},
  "image": "ghcr.io/vereinos/vereinos-testmod", "permissions": [],
  "provides": {
    "rights": ["testmod.items.read", "testmod.notes.read"],
    "tools": [{
      "name": "count_items",
      "title": {"de": "Einträge zählen", "en": "Count items"},
      "description": {"de": "Zahl der Einträge je Status.", "en": "Number of items by status."},
      "right": "testmod.items.read",
      "input": {
        "type": "object", "additionalProperties": false,
        "properties": {
          "status": {"type": "string", "description": "Only this status.", "maxLength": 10, "enum": ["open", "done"]},
          "since": {"type": "string", "description": "Only since this day.", "maxLength": 10, "format": "date"},
          "limit": {"type": "integer", "description": "At most this many.", "minimum": 1},
          "q": {"type": "string", "description": "Search text.", "maxLength": 200},
          "q2": {"type": "string", "description": "More search text.", "maxLength": 200},
          "archived": {"type": "boolean", "description": "Also archived items."}
        },
        "required": ["status"]
      }
    }, {
      "name": "list_notes",
      "title": {"de": "Notizen auflisten", "en": "List notes"},
      "description": {"de": "Notizen mit Namen.", "en": "Notes with names."},
      "right": "testmod.notes.read",
      "personal": true,
      "input": {"type": "object", "additionalProperties": false}
    }]
  },
  "resources": {"memory_mb": 64, "cpu": 0.25}
}`

// testSigner issues call tokens like oidc.CallSigner.
type testSigner struct{ key *ecdsa.PrivateKey }

func (s testSigner) CallToken(moduleID, method, target string) (string, error) {
	now := time.Now().Unix()
	return jws.SignES256Typed(s.key, modcall.TokenType, "k1", map[string]any{
		"iss": moduleIssuer, "aud": moduleID, "iat": now, "exp": now + 60, "jti": "j-" + target[:5], "htm": method, "vos_path": target,
	})
}

type pairwise struct{}

func (pairwise) Subject(clientID, accountID string) string {
	return secretSubject + "-" + clientID + "-" + accountID[len(accountID)-1:]
}

// testModule is the module behind the tools: it checks every request
// with modcall.Verify, counts the calls and remembers what it saw.
type testModule struct {
	t    *testing.T
	keys modcall.KeySet
	srv  *httptest.Server

	mu       sync.Mutex
	calls    int
	refused  int
	subjects []string
	inputs   []string
	paths    []string
	// mode changes the answer: "", "error", "slow", "invalid", "large",
	// "status", "other tool".
	mode string
}

func (m *testModule) setMode(mode string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mode = mode
}

func (m *testModule) seen() (calls int, subjects, inputs, paths []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls, slices.Clone(m.subjects), slices.Clone(m.inputs), slices.Clone(m.paths)
}

func (m *testModule) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	claims, err := modcall.Verify(r, m.keys, moduleIssuer, "testmod", time.Now())
	m.mu.Lock()
	if err != nil {
		m.refused++
		m.mu.Unlock()
		modcall.Reject(w)
		return
	}
	m.calls++
	q := r.URL.Query()
	in, _ := base64.RawURLEncoding.Strict().DecodeString(q.Get("input"))
	m.subjects = append(m.subjects, q.Get("subject"))
	m.inputs = append(m.inputs, string(in))
	m.paths = append(m.paths, claims.VosPath)
	mode := m.mode
	m.mu.Unlock()

	name := strings.TrimPrefix(r.URL.Path, modcall.MCPToolPath)
	answer := map[string]any{"contract": "vos-mcp-tool.v1", "module": "testmod", "tool": name, "is_error": false,
		"result": map[string]any{"count": 7, "note": "Anna mag Honig"}}
	switch mode {
	case "error":
		answer["is_error"], answer["result"] = true, map[string]any{"message": "Stand nicht gefunden"}
	case "slow":
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
		return
	case "invalid":
		answer["contract"] = "vos-mcp-tool.v2"
	case "other tool":
		answer["tool"] = "list_notes"
	case "large":
		answer["result"] = map[string]any{"x": strings.Repeat("Anna", modcall.MaxMCPToolAnswer/4)}
	case "status":
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"internal"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(answer)
}

// moduleEnv is env with the test module registered and active; accA holds
// core.mcp.use and core.members.read, but no right of the module yet.
type moduleEnv struct {
	*env
	mod    *testModule
	logs   *bytes.Buffer
	mu     sync.Mutex
	active bool
	tools  []manifest.Tool
}

func newModuleEnv(t *testing.T) *moduleEnv {
	t.Helper()
	m, err := manifest.Parse([]byte(testModuleManifest))
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	mod := &testModule{t: t, keys: modcall.KeySet{"k1": &key.PublicKey}}
	mod.srv = httptest.NewServer(mod)
	t.Cleanup(mod.srv.Close)
	me := &moduleEnv{env: newEnv(t), mod: mod, logs: &bytes.Buffer{}, active: true, tools: m.Provides.Tools}
	me.s.opts.Caller = modcall.New(testSigner{key}, modcall.Options{})
	me.s.opts.Subjects = pairwise{}
	me.s.opts.Modules = func(context.Context) ([]Module, error) {
		me.mu.Lock()
		defer me.mu.Unlock()
		up := ""
		if me.active {
			up = mod.srv.URL
		}
		return []Module{
			{ID: "testmod", Name: m.Name, Upstream: up, Tools: slices.Clone(me.tools)},
			// Registered, but not active: its tools never show.
			{ID: "aaa", Name: map[string]string{"en": "A"}, Tools: m.Provides.Tools},
		}, nil
	}
	// These tests call more often than an account may per minute.
	me.s.calls = newLimiter(me.s.now, limit{perMin: 6000, burst: 1000}, limit{perMin: 6000, burst: 1000})
	me.s.logger = slog.New(slog.NewTextHandler(me.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return me
}

func (me *moduleEnv) setActive(on bool) {
	me.mu.Lock()
	defer me.mu.Unlock()
	me.active = on
}

func callWith(name, args string) string {
	return `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
}

type toolResult struct {
	Result struct {
		IsError           bool            `json:"isError"`
		StructuredContent json.RawMessage `json:"structuredContent"`
		Content           []struct {
			Type, Text string
		}
	}
	Error *struct{ Message string }
}

func (e *env) call(token, name, args string) (toolResult, string) {
	e.t.Helper()
	rec := e.rpc(token, callWith(name, args))
	var res toolResult
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &res) != nil {
		e.t.Fatalf("tools/call %s: %d %s", name, rec.Code, rec.Body)
	}
	return res, rec.Body.String()
}

type listedTool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Annotations struct {
		Title          string `json:"title"`
		ReadOnlyHint   bool   `json:"readOnlyHint"`
		IdempotentHint bool   `json:"idempotentHint"`
		OpenWorldHint  *bool  `json:"openWorldHint"`
		Destructive    *bool  `json:"destructiveHint"`
	} `json:"annotations"`
}

func (e *env) list(token string) []listedTool {
	e.t.Helper()
	rec := e.rpc(token, toolsList)
	var res struct {
		Result struct {
			Tools []listedTool `json:"tools"`
		}
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &res) != nil {
		e.t.Fatalf("tools/list: %d %s", rec.Code, rec.Body)
	}
	return res.Result.Tools
}

// names are the names of ts, sorted: the SDK lists tools by name.
func names(ts []listedTool) []string {
	out := []string{}
	for _, t := range ts {
		out = append(out, t.Name)
	}
	slices.Sort(out)
	return out
}

func sorted(s ...string) []string { return slices.Sorted(slices.Values(s)) }

// tools/list shows a module tool only while its module is active and the
// account holds its right, with the schema of the manifest and the
// annotations of the core; the consent page shows the same.
func TestModuleToolsList(t *testing.T) {
	me := newModuleEnv(t)
	tr := me.connect(accA)
	core := []string{"club_info", "whoami", "member_statistics", "my_events", "my_unread"}
	if got := names(me.list(tr.AccessToken)); !slices.Equal(got, sorted(core...)) {
		t.Fatalf("without the right of the module: %v", got)
	}

	me.rights.set(accA, access.MCPUse, access.MembersRead, itemsRead)
	tools := me.list(tr.AccessToken)
	if got := names(tools); !slices.Equal(got, sorted(append(slices.Clone(core), countItems)...)) {
		t.Fatalf("with items.read: %v", got)
	}
	ct := tools[slices.IndexFunc(tools, func(t listedTool) bool { return t.Name == countItems })]
	a := ct.Annotations
	if ct.Title != "Count items" || ct.Description != "Number of items by status." || a.Title != "Count items" ||
		!a.ReadOnlyHint || !a.IdempotentHint || a.OpenWorldHint == nil || *a.OpenWorldHint || a.Destructive != nil {
		t.Fatalf("listed tool %+v", ct)
	}
	want, _ := me.tools[0].Input.Schema()
	var got, wantSchema any
	_ = json.Unmarshal(ct.InputSchema, &got)
	_ = json.Unmarshal(want, &wantSchema)
	if b1, _ := json.Marshal(got); string(b1) != string(mustJSON(t, wantSchema)) {
		t.Fatalf("inputSchema %s, want %s", ct.InputSchema, want)
	}

	me.rights.set(accA, access.MCPUse, access.MembersRead, itemsRead, notesRead)
	if got := names(me.list(tr.AccessToken)); !slices.Equal(got, sorted(append(slices.Clone(core), countItems, listNotes)...)) {
		t.Fatalf("with both rights: %v", got)
	}

	// The consent page lists them apart from the tools of the core.
	me.rights.set(accB, access.MCPUse, access.MembersRead, itemsRead, notesRead)
	id := me.requestID(accB)
	rec := me.do("GET", RequestsPrefix+"/"+id, accB, "")
	var req struct {
		Tools       []string         `json:"tools"`
		ModuleTools []moduleToolJSON `json:"module_tools"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &req) != nil {
		t.Fatalf("request: %d %s", rec.Code, rec.Body)
	}
	wantTools := []moduleToolJSON{
		{Name: countItems, Module: "testmod", ModuleName: map[string]string{"de": "Testmodul", "en": "Test module"}, Title: map[string]string{"de": "Einträge zählen", "en": "Count items"}},
		{Name: listNotes, Module: "testmod", ModuleName: map[string]string{"de": "Testmodul", "en": "Test module"}, Title: map[string]string{"de": "Notizen auflisten", "en": "List notes"}, Personal: true},
	}
	if !slices.Equal(req.Tools, core) || len(req.ModuleTools) != 2 || string(mustJSON(t, req.ModuleTools)) != string(mustJSON(t, wantTools)) {
		t.Fatalf("request tools %v, module tools %+v", req.Tools, req.ModuleTools)
	}

	// Right taken away or module deactivated: gone at the next request.
	me.rights.set(accA, access.MCPUse, access.MembersRead, notesRead)
	if got := names(me.list(tr.AccessToken)); !slices.Equal(got, sorted(append(slices.Clone(core), listNotes)...)) {
		t.Fatalf("after taking items.read: %v", got)
	}
	me.setActive(false)
	if got := names(me.list(tr.AccessToken)); !slices.Equal(got, sorted(core...)) {
		t.Fatalf("module inactive: %v", got)
	}
	rec = me.do("GET", RequestsPrefix+"/"+id, accB, "")
	if !strings.Contains(rec.Body.String(), `"module_tools":[]`) {
		t.Fatalf("request with module inactive: %s", rec.Body)
	}
	// A call of a tool of an inactive module is the SDK's unknown tool and
	// leaves no entry.
	before := len(me.entries())
	if _, body := me.call(tr.AccessToken, listNotes, `{}`); !strings.Contains(body, "unknown tool") {
		t.Fatalf("call with module inactive: %s", body)
	}
	if len(me.entries()) != before {
		t.Fatal("a call of an unknown tool was recorded")
	}
	if calls, _, _, _ := me.mod.seen(); calls != 0 {
		t.Fatalf("the module was called %d times", calls)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A valid call reaches the module with a valid call token for exactly its
// target, the pairwise subject of the account and the input; the client
// gets structuredContent and the text.
func TestModuleToolCall(t *testing.T) {
	me := newModuleEnv(t)
	tr := me.connect(accA)
	me.rights.set(accA, access.MCPUse, itemsRead)

	res, body := me.call(tr.AccessToken, countItems, `{"status":"open","limit":5,"since":"2026-01-31","q":"<b>&ü","archived":true}`)
	if res.Result.IsError || string(res.Result.StructuredContent) != `{"count":7,"note":"Anna mag Honig"}` ||
		len(res.Result.Content) != 1 || res.Result.Content[0].Type != "text" || res.Result.Content[0].Text != `{"count":7,"note":"Anna mag Honig"}` {
		t.Fatalf("result %s", body)
	}
	calls, subjects, inputs, paths := me.mod.seen()
	wantInput := `{"archived":true,"limit":5,"q":"<b>&ü","since":"2026-01-31","status":"open"}`
	wantSubject := pairwise{}.Subject("testmod", accA)
	me.mod.mu.Lock()
	refused := me.mod.refused
	me.mod.mu.Unlock()
	if calls != 1 || refused != 0 || subjects[0] != wantSubject || inputs[0] != wantInput ||
		paths[0] != modcall.MCPToolTarget("count_items", wantSubject, []byte(wantInput)) {
		t.Fatalf("module saw %d calls, subjects %v, inputs %v, paths %v", calls, subjects, inputs, paths)
	}

	// No arguments at all are {}.
	me.rights.set(accA, access.MCPUse, notesRead)
	if res, body := me.call(tr.AccessToken, listNotes, `null`); res.Result.IsError {
		t.Fatalf("no arguments: %s", body)
	}
	if _, _, inputs, _ := me.mod.seen(); inputs[1] != `{}` {
		t.Fatalf("input without arguments %q", inputs[1])
	}

	// An error of the matter reaches the client as isError with the
	// message and counts as ok.
	me.mod.setMode("error")
	res, body = me.call(tr.AccessToken, listNotes, `{}`)
	if !res.Result.IsError || res.Result.StructuredContent != nil || len(res.Result.Content) != 1 || res.Result.Content[0].Text != "Stand nicht gefunden" {
		t.Fatalf("is_error: %s", body)
	}
	last := me.entries()[len(me.entries())-1]
	if last.Target != (audit.Target{Type: TargetTool, ID: listNotes}) || last.Details["outcome"] != OutcomeOK || last.Details["module"] != "testmod" || len(last.Details) != 2 {
		t.Fatalf("entry %+v", last)
	}
}

// Without the right the call ends with an error result and no data,
// recorded as denied; invalid input ends before the module, too.
func TestModuleToolRefused(t *testing.T) {
	me := newModuleEnv(t)
	tr := me.connect(accA)

	res, body := me.call(tr.AccessToken, countItems, `{"status":"open"}`)
	if !res.Result.IsError || res.Result.StructuredContent != nil || strings.Contains(body, "Anna") || !strings.Contains(body, "permission denied") {
		t.Fatalf("without right: %s", body)
	}
	last := me.entries()[len(me.entries())-1]
	if last.Action != ActionToolCall || last.Target.ID != countItems || last.Details["outcome"] != OutcomeDenied || last.Details["module"] != "testmod" {
		t.Fatalf("entry %+v", last)
	}
	// The handler checks again, even if the list was built with the right.
	me.rights.set(accA, access.MCPUse, itemsRead)
	c := &caller{account: accA, grant: "g"}
	srvTools, _ := me.s.allowedTools(context.Background(), accA)
	me.rights.set(accA, access.MCPUse)
	if ok, err := me.s.mayCall(context.Background(), c.account, srvTools[len(srvTools)-1].right); ok || err != nil {
		t.Fatalf("mayCall after taking the right = %v, %v", ok, err)
	}

	me.rights.set(accA, access.MCPUse, itemsRead)
	for _, tc := range []struct{ name, args, want string }{
		{"wrong type", `{"status":1}`, "invalid input"},
		{"other value", `{"status":"lost"}`, "invalid input"},
		{"missing required", `{}`, "invalid input"},
		{"additional property", `{"status":"open","secret":"x"}`, "invalid input"},
		{"too long", `{"status":"open","q":"` + strings.Repeat("a", 201) + `"}`, "invalid input"},
		{"no date", `{"status":"open","since":"31.01.2026"}`, "a date YYYY-MM-DD"},
		{"impossible date", `{"status":"open","since":"2026-02-30"}`, "a date YYYY-MM-DD"},
		{"below minimum", `{"status":"open","limit":0}`, "invalid input"},
		{"fraction", `{"status":"open","limit":1.5}`, "invalid input"},
		{"unsafe integer", `{"status":"open","limit":9007199254740993}`, "integer out of range"},
		{"not an object", `["open"]`, "invalid input"},
		{"over 1 KiB", `{"status":"open","q":"` + strings.Repeat("€", 200) + `","q2":"` + strings.Repeat("€", 200) + `"}`, "at most 1024 bytes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, body := me.call(tr.AccessToken, countItems, tc.args)
			if !res.Result.IsError && res.Error == nil || !strings.Contains(body, tc.want) {
				t.Fatalf("result %s, want %q", body, tc.want)
			}
		})
	}
	if calls, _, _, _ := me.mod.seen(); calls != 0 {
		t.Fatalf("the module was called %d times", calls)
	}
	last = me.entries()[len(me.entries())-1]
	if last.Details["outcome"] != OutcomeError || last.Details["module"] != "testmod" {
		t.Fatalf("entry %+v", last)
	}
}

// A confirmed manifest update may change the right of a tool after the
// server of a request was built; the call checks the right of the current
// manifest, never the one the tool was listed with.
func TestModuleToolRightChanged(t *testing.T) {
	me := newModuleEnv(t)
	tr := me.connect(accA)
	me.rights.set(accA, access.MCPUse, itemsRead)
	if got := names(me.list(tr.AccessToken)); !slices.Contains(got, countItems) {
		t.Fatalf("listed %v", got)
	}

	// Between the list and the call: the tool now needs notesRead.
	me.mu.Lock()
	me.tools = slices.Clone(me.tools)
	me.tools[0].Right = string(notesRead)
	me.mu.Unlock()
	if res, body := me.call(tr.AccessToken, countItems, `{"status":"open"}`); !res.Result.IsError || !strings.Contains(body, "permission denied") {
		t.Fatalf("old right only: %s", body)
	}

	// Within one request: the server was built with the old right, the
	// handler sees the new one.
	me.mu.Lock()
	me.tools[0].Right = string(itemsRead)
	me.mu.Unlock()
	modules := me.s.opts.Modules
	var n int
	me.s.opts.Modules = func(ctx context.Context) ([]Module, error) {
		mods, err := modules(ctx)
		if n++; n > 1 {
			for i := range mods {
				mods[i].Tools = slices.Clone(mods[i].Tools)
				mods[i].Tools[0].Right = string(notesRead)
			}
		}
		return mods, err
	}
	if res, body := me.call(tr.AccessToken, countItems, `{"status":"open"}`); !res.Result.IsError || !strings.Contains(body, "permission denied") {
		t.Fatalf("right changed during the request: %s", body)
	}
	last := me.entries()[len(me.entries())-1]
	if last.Details["outcome"] != OutcomeDenied || last.Details["module"] != "testmod" {
		t.Fatalf("entry %+v", last)
	}

	// The new right is enough on its own.
	n = 0
	me.rights.set(accA, access.MCPUse, notesRead)
	me.s.opts.Modules = modules
	me.mu.Lock()
	me.tools[0].Right = string(notesRead)
	me.mu.Unlock()
	if res, body := me.call(tr.AccessToken, countItems, `{"status":"open"}`); res.Result.IsError || res.Error != nil {
		t.Fatalf("new right: %s", body)
	}
	if calls, _, _, _ := me.mod.seen(); calls != 1 {
		t.Fatalf("the module was called %d times", calls)
	}
}

// A module that is slow, gone or answers wrongly gives a generic error;
// neither the log nor the audit log hold subject, input or result.
func TestModuleToolFailures(t *testing.T) {
	me := newModuleEnv(t)
	me.s.moduleTimeout = 300 * time.Millisecond
	tr := me.connect(accA)
	me.rights.set(accA, access.MCPUse, itemsRead)
	args := `{"status":"open","q":"Eingabe-geheim"}`

	for _, tc := range []struct{ mode, reason string }{
		{"slow", reasonUnreachable},
		{"invalid", reasonInvalid},
		{"other tool", reasonInvalid},
		{"large", reasonTooLarge},
		{"status", reasonStatus},
		{"gone", reasonUnreachable},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			me.logs.Reset()
			me.mod.setMode(tc.mode)
			if tc.mode == "gone" {
				me.mod.srv.Close()
			}
			start := time.Now()
			res, body := me.call(tr.AccessToken, countItems, args)
			if time.Since(start) > 3*time.Second {
				t.Fatalf("took %v", time.Since(start))
			}
			if !res.Result.IsError || res.Result.StructuredContent != nil || !strings.Contains(body, "module unavailable") || strings.Contains(body, "Anna") {
				t.Fatalf("result %s", body)
			}
			last := me.entries()[len(me.entries())-1]
			if last.Details["outcome"] != OutcomeError || last.Details["module"] != "testmod" {
				t.Fatalf("entry %+v", last)
			}
			logs := me.logs.String()
			if !strings.Contains(logs, "reason="+tc.reason) {
				t.Fatalf("log %q, want reason %s", logs, tc.reason)
			}
			for _, secret := range []string{secretSubject, "Eingabe-geheim", "Anna", "input="} {
				if strings.Contains(logs, secret) {
					t.Fatalf("log holds %q: %s", secret, logs)
				}
			}
		})
	}
}

// mcp.tool_call names tool, module and outcome, never input, result or
// subject.
func TestModuleToolAudit(t *testing.T) {
	me := newModuleEnv(t)
	tr := me.connect(accA)
	me.rights.set(accA, access.MCPUse, itemsRead)
	me.call(tr.AccessToken, countItems, `{"status":"open","q":"Eingabe-geheim"}`)
	me.mod.setMode("error")
	me.call(tr.AccessToken, countItems, `{"status":"done"}`)
	me.call(tr.AccessToken, countItems, `{"status":"done","q":"Zweite-geheim","x":1}`)
	me.call(tr.AccessToken, listNotes, `{}`)

	type entry struct{ target, outcome, module string }
	var got []entry
	for _, r := range me.entries() {
		if r.Action != ActionToolCall {
			continue
		}
		got = append(got, entry{r.Target.ID, r.Details["outcome"], r.Details["module"]})
		all := string(mustJSON(t, r))
		for _, secret := range []string{secretSubject, "Eingabe-geheim", "Anna", "Honig", "Stand nicht gefunden", "Zweite-geheim"} {
			if strings.Contains(all, secret) {
				t.Fatalf("entry holds %q: %s", secret, all)
			}
		}
		for k := range r.Details {
			if k != "outcome" && k != "module" {
				t.Fatalf("entry with detail %q", k)
			}
		}
	}
	want := []entry{
		{countItems, OutcomeOK, "testmod"},
		{countItems, OutcomeOK, "testmod"},
		{countItems, OutcomeError, "testmod"},
		{listNotes, OutcomeDenied, "testmod"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("audit\n got %v\nwant %v", got, want)
	}
}

func TestCheckInput(t *testing.T) {
	m, err := manifest.Parse([]byte(testModuleManifest))
	if err != nil {
		t.Fatal(err)
	}
	in := m.Provides.Tools[0].Input
	for _, tc := range []struct {
		args, want string
		ok         bool
	}{
		{`{"status":"open"}`, `{"status":"open"}`, true},
		{` {"limit":3, "status":"done"} `, `{"limit":3,"status":"done"}`, true},
		{`{"status":"open","limit":3.0}`, `{"limit":3,"status":"open"}`, true},
		{`{"status":"open","limit":9007199254740991}`, `{"limit":9007199254740991,"status":"open"}`, true},
		{`{"status":"open","q":"</script>"}`, `{"q":"</script>","status":"open"}`, true},
		{`{"status":"open"`, ``, false},
		{`"open"`, ``, false},
		{`{"status":"open","since":"2026-1-1"}`, ``, false},
	} {
		got, err := checkInput(in, json.RawMessage(tc.args))
		if (err == nil) != tc.ok || string(got) != tc.want {
			t.Errorf("checkInput(%s) = %s, %v", tc.args, got, err)
		}
		if err != nil && !errors.Is(err, errInvalidInput) {
			t.Errorf("checkInput(%s): %v is not errInvalidInput", tc.args, err)
		}
	}
	empty := m.Provides.Tools[1].Input
	for _, args := range []string{``, `null`, `{}`, ` `} {
		if got, err := checkInput(empty, json.RawMessage(args)); err != nil || string(got) != `{}` {
			t.Errorf("checkInput(%q) = %s, %v", args, got, err)
		}
	}
}

// New refuses module tools without a way to call them.
func TestNewNeedsCaller(t *testing.T) {
	e := newEnv(t)
	opts := e.s.opts
	opts.Modules = func(context.Context) ([]Module, error) { return nil, nil }
	opts.Caller = nil
	if _, err := New(e.s.st, e.log, opts); err == nil {
		t.Fatal("New without caller")
	}
}
