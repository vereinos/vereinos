package conformtest

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/sdk/vosauth"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// MCPToolOptions describe one tool of provides.tools for MCPTool.
type MCPToolOptions struct {
	// ModuleID is the id of the manifest.
	ModuleID string
	// Tool is the name of the tool in provides.tools, without the module.
	Tool string
	// Input is a valid input of the tool; nil sends {}.
	Input map[string]any
	// Subject sees data the tool reads.
	Subject string
	// UnknownSubject has no data in the module.
	UnknownSubject string
	// Raw, if set, sends method and target with exactly authorization as
	// Authorization header; MCPTool then first checks that the module
	// refuses a call without a token.
	Raw func(method, target, authorization string) *http.Response
}

// MCPToolTarget is the request target of the tool name for subject with
// input as JSON, base64url without padding, as the core sends it.
func MCPToolTarget(name, subject string, input []byte) string {
	return "/vos/mcp-tool/" + url.PathEscape(name) + "?subject=" + url.QueryEscape(subject) + "&input=" + base64.RawURLEncoding.EncodeToString(input)
}

// MCPTool puts the optional endpoint GET /vos/mcp-tool/{name} of a module
// with provides.tools through the checks of the contract
// (sdk/pflicht-endpunkte.md, vos-mcp-tool.v1): a valid answer for Subject
// with Input, a valid answer without is_error for UnknownSubject, and the
// errors for a broken input, an unknown tool, a missing subject and
// another method. It changes no data.
func MCPTool(t *testing.T, call Call, opts MCPToolOptions) {
	t.Helper()
	mcpTool(t, call, opts)
}

func mcpTool(t reporter, call Call, opts MCPToolOptions) {
	t.Helper()
	input := []byte("{}")
	if opts.Input != nil {
		var err error
		if input, err = json.Marshal(opts.Input); err != nil {
			t.Errorf("MCPToolOptions: input: %v", err)
			return
		}
	}
	if len(input) > vosconform.MaxMCPToolInput {
		t.Errorf("MCPToolOptions: input has %d bytes, the core sends at most %d", len(input), vosconform.MaxMCPToolInput)
		return
	}
	if opts.Raw != nil {
		what := "GET /vos/mcp-tool without a token"
		resp := opts.Raw(http.MethodGet, MCPToolTarget(opts.Tool, opts.Subject, input), "")
		if a, ok := read(t, resp, what); ok && (a.status != http.StatusUnauthorized || a.body != vosauth.RejectBody) {
			t.Errorf("%s: status %d, want 401 with %q", what, a.status, vosauth.RejectBody)
		}
	}
	answer := func(subject, what string) (bool, bool) {
		t.Helper()
		a, ok := read(t, call(http.MethodGet, MCPToolTarget(opts.Tool, subject, input)), what)
		if !ok || !jsonAnswer(t, a, what, http.StatusOK, "") {
			return false, false
		}
		if err := vosconform.ValidateMCPTool([]byte(a.body), opts.ModuleID, opts.Tool); err != nil {
			t.Errorf("%s: %v", what, err)
			return false, false
		}
		var v struct {
			IsError bool `json:"is_error"`
		}
		_ = json.Unmarshal([]byte(a.body), &v)
		return v.IsError, true
	}
	answer(opts.Subject, "GET /vos/mcp-tool/"+opts.Tool)
	if isError, ok := answer(opts.UnknownSubject, "GET /vos/mcp-tool/"+opts.Tool+" of an unknown subject"); ok && isError {
		t.Errorf("GET /vos/mcp-tool/%s of an unknown subject: is_error true, want an empty result", opts.Tool)
	}

	unknown := url.QueryEscape(opts.UnknownSubject)
	path := "/vos/mcp-tool/" + url.PathEscape(opts.Tool)
	enc := base64.RawURLEncoding.EncodeToString
	for _, c := range []struct {
		what, method, target string
		status               int
		code, allow          string
	}{
		{"mcp tool with input not base64url", http.MethodGet, path + "?subject=" + unknown + "&input=" + url.QueryEscape("*{}*"), http.StatusBadRequest, "invalid", ""},
		{"mcp tool with input not an object", http.MethodGet, path + "?subject=" + unknown + "&input=" + enc([]byte("[1]")), http.StatusBadRequest, "invalid", ""},
		{"mcp tool with input not JSON", http.MethodGet, path + "?subject=" + unknown + "&input=" + enc([]byte("{")), http.StatusBadRequest, "invalid", ""},
		{"unknown mcp tool", http.MethodGet, MCPToolTarget("conformtest_unknown", opts.UnknownSubject, input), http.StatusNotFound, "not_found", ""},
		{"mcp tool without subject", http.MethodGet, path + "?input=" + enc(input), http.StatusBadRequest, "subject_required", ""},
		{"POST /vos/mcp-tool", http.MethodPost, MCPToolTarget(opts.Tool, opts.UnknownSubject, input), http.StatusMethodNotAllowed, "method_not_allowed", http.MethodGet},
	} {
		a, ok := read(t, call(c.method, c.target), c.what)
		if !ok || !jsonAnswer(t, a, c.what, c.status, vosconform.Error) {
			continue
		}
		var e struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal([]byte(a.body), &e); err != nil || e.Error != c.code {
			t.Errorf("%s: error %q, want %q", c.what, e.Error, c.code)
		}
		if c.allow != "" && !strings.Contains(strings.Join(a.header.Values("Allow"), ","), c.allow) {
			t.Errorf("%s: Allow %q, want %s in it", c.what, a.header.Values("Allow"), c.allow)
		}
	}
}
