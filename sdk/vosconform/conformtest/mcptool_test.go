package conformtest

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/sdk/vosauth/vosauthtest"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// toolModule keeps vos-mcp-tool.v1 for the tool count_items; broken
// changes one thing about it.
type toolModule struct {
	items  map[string][]string
	broken string
}

func (m *toolModule) handler() http.Handler {
	ref := &refModule{}
	mux := http.NewServeMux()
	mux.HandleFunc("/vos/mcp-tool/{name}", ref.only("GET", func(w http.ResponseWriter, r *http.Request) {
		subject, _, ok := ref.subject(w, r)
		if !ok {
			return
		}
		name := r.PathValue("name")
		if name != "count_items" && m.broken != "unknown" {
			ref.write(w, http.StatusNotFound, map[string]string{"error": "not_found"})
			return
		}
		var in struct {
			Status *string `json:"status"`
		}
		raw, err := base64.RawURLEncoding.DecodeString(r.URL.Query().Get("input"))
		if err == nil {
			err = json.Unmarshal(raw, &in)
		}
		if err != nil && m.broken != "input" {
			ref.write(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
			return
		}
		n := 0
		for _, s := range m.items[subject] {
			if in.Status == nil || *in.Status == s {
				n++
			}
		}
		answer := map[string]any{"contract": vosconform.MCPTool, "module": "ref", "tool": "count_items", "result": map[string]any{"count": n}, "is_error": false}
		switch m.broken {
		case "contract":
			answer["contract"] = "vos-mcp-tool.v0"
		case "tool":
			answer["tool"] = "list_items"
		case "error":
			answer["is_error"] = true
		case "unknown subject":
			if len(m.items[subject]) == 0 {
				answer["is_error"], answer["result"] = true, map[string]any{"message": "unknown"}
			}
		}
		ref.write(w, http.StatusOK, answer)
	}))
	return mux
}

func newToolModule(broken string) *toolModule {
	return &toolModule{items: map[string][]string{"pairwise-ada": {"open", "open", "done"}}, broken: broken}
}

func TestMCPTool(t *testing.T) {
	opts := MCPToolOptions{ModuleID: "ref", Tool: "count_items", Input: map[string]any{"status": "open"}, Subject: "pairwise-ada", UnknownSubject: "never-seen"}
	MCPTool(t, callOf(newToolModule("").handler()), opts)

	key := vosauthtest.NewKey(t, "k-1")
	_, call, raw := guarded(t, newToolModule("").handler(), key)
	withRaw := opts
	withRaw.Raw = raw
	MCPTool(t, call, withRaw)

	for _, tc := range []struct{ broken, fails string }{
		{"contract", "$.contract"},
		{"tool", "not the tool asked"},
		{"error", "only a message string"},
		{"unknown", "unknown mcp tool: status 200, want 404"},
		{"input", "input not base64url: status 200, want 400"},
		{"unknown subject", "of an unknown subject: is_error true"},
	} {
		t.Run(tc.broken, func(t *testing.T) {
			var r recorder
			mcpTool(&r, callOf(newToolModule(tc.broken).handler()), opts)
			if all := strings.Join(r.errs, "\n"); !strings.Contains(all, tc.fails) {
				t.Fatalf("failures %q, want %q in them", all, tc.fails)
			}
		})
	}
	// Without a token the guard must refuse; a module that answers fails.
	var r recorder
	unguarded := opts
	unguarded.Raw = rawOf(newToolModule("").handler())
	mcpTool(&r, callOf(newToolModule("").handler()), unguarded)
	if all := strings.Join(r.errs, "\n"); !strings.Contains(all, "without a token") {
		t.Fatalf("failures %q", all)
	}
	// An input the core would never send is a mistake of the test.
	r = recorder{}
	big := opts
	big.Input = map[string]any{"status": strings.Repeat("a", 1100)}
	mcpTool(&r, callOf(newToolModule("").handler()), big)
	if all := strings.Join(r.errs, "\n"); !strings.Contains(all, "the core sends at most 1024") {
		t.Fatalf("failures %q", all)
	}
}

func TestMCPToolTarget(t *testing.T) {
	got := MCPToolTarget("count_items", "a+b/c", []byte(`{"status":"open"}`))
	if want := "/vos/mcp-tool/count_items?subject=a%2Bb%2Fc&input=eyJzdGF0dXMiOiJvcGVuIn0"; got != want {
		t.Fatalf("MCPToolTarget = %s, want %s", got, want)
	}
}
