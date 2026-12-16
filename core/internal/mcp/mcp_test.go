package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`

func toolsCall(name string) string {
	return `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"` + name + `","arguments":{}}}`
}

const toolsList = `{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{}}`

// Without a token /mcp answers 401 and points to the metadata; both
// metadata documents carry what a client needs to find its way.
func TestUnauthorizedAndMetadata(t *testing.T) {
	e := newEnv(t)
	rec := e.rpc("", initialize)
	www := rec.Header().Get("WWW-Authenticate")
	if rec.Code != http.StatusUnauthorized || !strings.Contains(www, `resource_metadata="`+publicURL+ResourceMetadataPath+`"`) || !strings.Contains(www, `scope="mcp"`) {
		t.Fatalf("POST /mcp without token: %d, WWW-Authenticate %q", rec.Code, www)
	}

	rec = e.do("GET", ResourceMetadataPath, "", "")
	var prm map[string]any
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &prm) != nil {
		t.Fatalf("PRM: %d %s", rec.Code, rec.Body)
	}
	if prm["resource"] != resource || !equalJSON(prm["authorization_servers"], []string{issuer}) || !equalJSON(prm["scopes_supported"], []string{"mcp"}) {
		t.Fatalf("PRM = %v", prm)
	}

	rec = e.do("GET", AuthServerMetadataPath, "", "")
	var as map[string]any
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &as) != nil {
		t.Fatalf("AS metadata: %d %s", rec.Code, rec.Body)
	}
	for k, want := range map[string]any{
		"issuer":                 issuer,
		"authorization_endpoint": publicURL + AuthorizePath,
		"token_endpoint":         publicURL + TokenPath,
		"revocation_endpoint":    publicURL + RevokePath,
		"authorization_response_iss_parameter_supported": true,
		"client_id_metadata_document_supported":          true,
	} {
		if as[k] != want {
			t.Errorf("AS metadata %s = %v, want %v", k, as[k], want)
		}
	}
	for k, want := range map[string][]string{
		"code_challenge_methods_supported":      {"S256"},
		"token_endpoint_auth_methods_supported": {"none"},
		"grant_types_supported":                 {"authorization_code", "refresh_token"},
		"scopes_supported":                      {"mcp"},
	} {
		if !equalJSON(as[k], want) {
			t.Errorf("AS metadata %s = %v, want %v", k, as[k], want)
		}
	}
	if _, ok := as["registration_endpoint"]; ok {
		t.Error("AS metadata offers dynamic client registration")
	}
}

func equalJSON(got any, want []string) bool {
	list, ok := got.([]any)
	if !ok || len(list) != len(want) {
		return false
	}
	for i, v := range list {
		if v != want[i] {
			return false
		}
	}
	return true
}

// bearer adds the access token to every request of the SDK client.
type bearer struct {
	token string
	next  http.RoundTripper
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return b.next.RoundTrip(r)
}

// The whole way: metadata document from a TLS server, authorize, sign-in,
// consent, code, token with PKCE and resource, then tools/list and
// tools/call with the client of the SDK.
func TestFullFlowWithSDKClient(t *testing.T) {
	e := newEnv(t)
	rec := e.do("GET", e.authorizeQuery(nil), "", "")
	loc, _ := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusFound || loc.Path != "/anmelden" || !strings.HasPrefix(loc.Query().Get("weiter"), AuthorizePath+"?") {
		t.Fatalf("authorize without session: %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
	// After the sign-in the browser comes back to the same address.
	rec = e.do("GET", loc.Query().Get("weiter"), accA, "")
	loc, _ = url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusFound || loc.Path != ConsentPage {
		t.Fatalf("authorize after sign-in: %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
	id := loc.Query().Get("anfrage")

	rec = e.do("GET", RequestsPrefix+"/"+id, accA, "")
	var req requestJSON
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &req) != nil {
		t.Fatalf("request: %d %s", rec.Code, rec.Body)
	}
	want := requestJSON{Client: clientJSON{ID: e.clientID(), Name: "TestClient", Host: "127.0.0.1"}, RedirectURI: redirectURI,
		Tools: []string{"club_info", "whoami", "member_statistics", "my_events", "my_unread"}, PersonalTools: []string{"my_events"},
		ModuleTools: []moduleToolJSON{}, Allowed: true}
	if !reflectEqual(req, want) {
		t.Fatalf("request = %+v, want %+v", req, want)
	}
	if rec := e.do("GET", RequestsPrefix+"/"+id, accB, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("request of another account: %d", rec.Code)
	}
	tr := e.redeem(e.approve(accA, id))
	if tr.TokenType != "Bearer" || tr.ExpiresIn != 600 || tr.Scope != "mcp" {
		t.Fatalf("tokens %+v", tr)
	}

	srv := httptest.NewServer(e.h)
	defer srv.Close()
	ctx := context.Background()
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, &sdk.StreamableClientTransport{
		Endpoint:             srv.URL + Path,
		HTTPClient:           &http.Client{Transport: bearer{tr.AccessToken, http.DefaultTransport}, Timeout: 10 * time.Second},
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	list, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range list.Tools {
		names = append(names, tl.Name)
		if a := tl.Annotations; a == nil || !a.ReadOnlyHint || !a.IdempotentHint || a.OpenWorldHint == nil || *a.OpenWorldHint || tl.Description == "" {
			t.Errorf("tool %s: annotations %+v, description %q", tl.Name, tl.Annotations, tl.Description)
		}
	}
	if !slices.Equal(names, []string{"club_info", "member_statistics", "my_events", "my_unread", "whoami"}) {
		t.Fatalf("tools = %v", names)
	}
	res, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "club_info", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(res.StructuredContent)
	if res.IsError || string(got) != `{"core_version":"2026.11.0","name":"Imkerverein"}` {
		t.Fatalf("club_info = %+v, %s", res, got)
	}
	res, err = cs.CallTool(ctx, &sdk.CallToolParams{Name: "whoami", Arguments: map[string]any{}})
	got, _ = json.Marshal(res.StructuredContent)
	if err != nil || res.IsError || string(got) != `{"display_name":"Anna","rights":["core.mcp.use","core.members.read"]}` {
		t.Fatalf("whoami = %v, %s", err, got)
	}
	res, err = cs.CallTool(ctx, &sdk.CallToolParams{Name: "member_statistics", Arguments: map[string]any{}})
	got, _ = json.Marshal(res.StructuredContent)
	if err != nil || res.IsError || string(got) != `{"active":41,"left":3,"total":44}` {
		t.Fatalf("member_statistics = %v, %s", err, got)
	}
	res, err = cs.CallTool(ctx, &sdk.CallToolParams{Name: "my_unread", Arguments: map[string]any{}})
	got, _ = json.Marshal(res.StructuredContent)
	if err != nil || res.IsError || string(got) != `{"documents":1,"notifications":2}` {
		t.Fatalf("my_unread = %v, %s", err, got)
	}

	conns, err := Connections(ctx, e.s.db, accA)
	if err != nil || len(conns) != 1 || conns[0].Calls != 4 || conns[0].LastUsedAt == nil || conns[0].ClientHost != "127.0.0.1" {
		t.Fatalf("connections = %+v, %v", conns, err)
	}
	// A second authorize with the connection in place needs no consent.
	rec = e.do("GET", e.authorizeQuery(nil), accA, "")
	if loc, _ := url.Parse(rec.Header().Get("Location")); rec.Code != http.StatusFound || loc.Query().Get("code") == "" || loc.Query().Get("iss") != issuer {
		t.Fatalf("authorize with connection: %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func reflectEqual(a, b requestJSON) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// Metadata documents are refused for http, redirects, private and
// loopback addresses, more than 5 KiB, another client_id and redirect URIs
// that do not match exactly.
func TestClientMetadataRefused(t *testing.T) {
	big := strings.Repeat("x", maxDocument)
	tests := []struct {
		name     string
		clientID func(e *env) string
		doc      func(e *env) any
		redirect string
		prod     bool
	}{
		{name: "http", clientID: func(e *env) string { return strings.Replace(e.clientID(), "https://", "http://", 1) }},
		{name: "redirect", clientID: func(e *env) string { return e.cimd.URL + "/moved" }},
		{name: "loopback name", clientID: func(*env) string { return "https://localhost/client.json" }, prod: true},
		{name: "loopback v4", clientID: func(*env) string { return "https://127.0.0.1/client.json" }, prod: true},
		{name: "loopback v6", clientID: func(*env) string { return "https://[::1]/client.json" }, prod: true},
		{name: "private", clientID: func(*env) string { return "https://10.1.2.3/client.json" }, prod: true},
		{name: "link-local", clientID: func(*env) string { return "https://169.254.169.254/client.json" }, prod: true},
		{name: "other port", clientID: func(*env) string { return "https://example.org:8443/client.json" }, prod: true},
		{name: "larger than 5 KiB", doc: func(e *env) any {
			return map[string]any{"client_id": e.clientID(), "client_name": big, "redirect_uris": []string{redirectURI}}
		}},
		{name: "other client_id", doc: func(e *env) any {
			return map[string]any{"client_id": e.cimd.URL + "/other.json", "redirect_uris": []string{redirectURI}}
		}},
		{name: "confidential client", doc: func(e *env) any {
			return map[string]any{"client_id": e.clientID(), "redirect_uris": []string{redirectURI}, "token_endpoint_auth_method": "private_key_jwt"}
		}},
		{name: "plain http redirect URI", doc: func(e *env) any {
			return map[string]any{"client_id": e.clientID(), "redirect_uris": []string{"http://evil.example/cb"}}
		}, redirect: "http://evil.example/cb"},
		{name: "redirect URI not exact", redirect: redirectURI + "/"},
		{name: "redirect URI with other query", redirect: redirectURI + "?x=1"},
		{name: "no path", clientID: func(e *env) string { return e.cimd.URL }},
		{name: "fragment", clientID: func(e *env) string { return e.clientID() + "#x" }},
		{name: "homograph host", clientID: func(*env) string { return "https://cl\u0430ude.ai/client.json" }, prod: true},
		{name: "escaped homograph host", clientID: func(*env) string { return "https://cl%D0%B0ude.ai/client.json" }, prod: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			if tt.doc != nil {
				e.setDoc(func() any { return tt.doc(e) })
			}
			if tt.prod {
				e.s.fetch = newFetcher()
			}
			if tt.name == "redirect" {
				// The TLS server answers every other path with 404; a
				// redirect needs its own server.
				red := httptest.NewTLSServer(http.RedirectHandler(e.clientID(), http.StatusFound))
				defer red.Close()
				e.s.fetch = testFetcher(red)
				tt.clientID = func(*env) string { return red.URL + "/client.json" }
			}
			rec := e.do("GET", e.authorizeQuery(func(q url.Values) {
				if tt.clientID != nil {
					q.Set("client_id", tt.clientID(e))
				}
				if tt.redirect != "" {
					q.Set("redirect_uri", tt.redirect)
				}
			}), accA, "")
			if rec.Code != http.StatusBadRequest || rec.Header().Get("Location") != "" || !strings.Contains(rec.Body.String(), "invalid_client_metadata") {
				t.Fatalf("authorize: %d, Location %q, body %s", rec.Code, rec.Header().Get("Location"), rec.Body)
			}
			if n := e.count(`SELECT count(*) FROM mcp_requests`); n != 0 {
				t.Fatalf("%d requests stored", n)
			}
		})
	}
}

// The dialer of the core connects to port 443 of public addresses only.
func TestCheckDial(t *testing.T) {
	tests := []struct {
		network, address string
		ok               bool
	}{
		{"tcp4", "93.184.215.14:443", true},
		{"tcp6", "[2606:4700::1111]:443", true},
		{"tcp4", "93.184.215.14:80", false},
		{"tcp4", "127.0.0.1:443", false},
		{"tcp6", "[::1]:443", false},
		{"tcp4", "10.0.0.1:443", false},
		{"tcp4", "172.16.0.1:443", false},
		{"tcp4", "192.168.1.1:443", false},
		{"tcp4", "169.254.169.254:443", false},
		{"tcp4", "100.64.0.1:443", false},
		{"tcp4", "0.0.0.0:443", false},
		{"tcp4", "255.255.255.255:443", false},
		{"tcp4", "224.0.0.1:443", false},
		{"tcp4", "192.0.2.1:443", false},
		{"tcp6", "[fe80::1]:443", false},
		{"tcp6", "[fc00::1]:443", false},
		{"tcp6", "[fd12::1]:443", false},
		{"tcp6", "[::ffff:127.0.0.1]:443", false},
		{"tcp6", "[::ffff:10.0.0.1]:443", false},
		{"tcp6", "[64:ff9b::a00:1]:443", false},
		{"tcp6", "[2001:db8::1]:443", false},
		{"tcp6", "[::]:443", false},
		{"udp4", "93.184.215.14:443", false},
		{"tcp4", "not an address", false},
	}
	for _, tt := range tests {
		err := checkDial(tt.network, tt.address, nil)
		if (err == nil) != tt.ok || (err != nil && !errors.Is(err, errBlockedAddress)) {
			t.Errorf("checkDial(%s, %s) = %v, want ok %v", tt.network, tt.address, err, tt.ok)
		}
	}
}

// The fetcher of the core refuses local addresses after name resolution,
// before any connection.
func TestFetcherRefusesLocalAddresses(t *testing.T) {
	f := newFetcher()
	for _, id := range []string{"https://localhost/client.json", "https://127.0.0.1/client.json", "https://[::1]/client.json", "https://10.0.0.1/client.json"} {
		if _, err := f.get(context.Background(), id); !errors.Is(err, errBlockedAddress) || !errors.Is(err, errClient) {
			t.Errorf("get(%s) = %v, want a blocked address", id, err)
		}
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"  Claude ":                     "Claude",
		"Evil‮Reversed":                 "EvilReversed",
		"Tab\tand\nnewline":             "Tabandnewline",
		strings.Repeat("ä", 150):        strings.Repeat("ä", 100),
		string([]byte{0xff, 0xfe, 'x'}): "",
	} {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Errors of authorize after the redirect URI is known go back to the
// client with iss; before, they stay on the core.
func TestAuthorizeErrors(t *testing.T) {
	tests := []struct {
		name   string
		change func(url.Values)
		want   string
	}{
		{"no PKCE", func(q url.Values) { q.Del("code_challenge") }, "invalid_request"},
		{"plain PKCE", func(q url.Values) { q.Set("code_challenge_method", "plain") }, "invalid_request"},
		{"no resource", func(q url.Values) { q.Del("resource") }, "invalid_target"},
		{"other resource", func(q url.Values) { q.Set("resource", "https://other.example/mcp") }, "invalid_target"},
		{"other scope", func(q url.Values) { q.Set("scope", "openid") }, "invalid_scope"},
		{"token response", func(q url.Values) { q.Set("response_type", "token") }, "unsupported_response_type"},
		{"request object", func(q url.Values) { q.Set("request", "x") }, "request_not_supported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			rec := e.do("GET", e.authorizeQuery(tt.change), accA, "")
			loc, err := url.Parse(rec.Header().Get("Location"))
			if rec.Code != http.StatusFound || err != nil || !strings.HasPrefix(loc.String(), redirectURI+"?") ||
				loc.Query().Get("error") != tt.want || loc.Query().Get("iss") != issuer || loc.Query().Get("state") != "st 1" {
				t.Fatalf("authorize: %d, Location %q", rec.Code, rec.Header().Get("Location"))
			}
		})
	}
	e := newEnv(t)
	if rec := e.do("GET", AuthorizePath+"?client_id=a&client_id=b", accA, ""); rec.Code != http.StatusBadRequest || rec.Header().Get("Location") != "" {
		t.Fatalf("repeated parameter: %d", rec.Code)
	}
	e.accounts.locked[accA] = true
	rec := e.do("GET", e.authorizeQuery(nil), accA, "")
	if loc, _ := url.Parse(rec.Header().Get("Location")); loc == nil || loc.Query().Get("error") != "access_denied" {
		t.Fatalf("locked account: %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

// Only access tokens of the gateway for its resource count at /mcp.
func TestTokensRefused(t *testing.T) {
	e := newEnv(t)
	tr := e.connect(accA)
	if rec := e.rpc(tr.AccessToken, initialize); rec.Code != http.StatusOK {
		t.Fatalf("valid token: %d %s", rec.Code, rec.Body)
	}
	// A token of the same connection, but for another resource.
	foreign := oidc.NewSecret()
	if _, err := e.s.db.Exec(`INSERT INTO mcp_tokens (token_hash, grant_id, kind, resource, expires_at)
		SELECT ?, id, 'access', 'https://other.example/mcp', ? FROM mcp_grants`, oidc.HashSecret(foreign), formatTime(e.clock.now().Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		token string
	}{
		{"unknown token", oidc.NewSecret()},
		{"other resource", foreign},
		{"refresh token", tr.RefreshToken},
		{"empty", ""},
	}
	for _, tt := range tests {
		rec := e.rpc(tt.token, initialize)
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("WWW-Authenticate"), "resource_metadata=") {
			t.Errorf("%s: %d %s", tt.name, rec.Code, rec.Header().Get("WWW-Authenticate"))
		}
	}
	// Session cookie only.
	if rec := e.do("POST", Path, accA, initialize, func(r *http.Request) {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
	}); rec.Code != http.StatusUnauthorized {
		t.Errorf("session cookie: %d", rec.Code)
	}
	// Expired after 10 minutes.
	e.clock.add(AccessTTL)
	if rec := e.rpc(tr.AccessToken, initialize); rec.Code != http.StatusUnauthorized {
		t.Errorf("expired token: %d", rec.Code)
	}
	// A locked account: no call, at once.
	e.clock.add(-AccessTTL)
	e.accounts.mu.Lock()
	e.accounts.locked[accA] = true
	e.accounts.mu.Unlock()
	if rec := e.rpc(tr.AccessToken, initialize); rec.Code != http.StatusUnauthorized {
		t.Errorf("locked account: %d", rec.Code)
	}
	if status, _ := e.refresh(tr.RefreshToken); status != http.StatusBadRequest {
		t.Errorf("refresh of a locked account: %d", status)
	}
}

// Without core.mcp.use neither consent nor calls; without the right of a
// tool it is missing from the list and a call gives an error without
// data. A right taken away counts at the next call.
func TestRights(t *testing.T) {
	e := newEnv(t)
	tr := e.connect(accA)

	e.rights.set(accA, access.MCPUse)
	rec := e.rpc(tr.AccessToken, toolsList)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "member_statistics") || !strings.Contains(rec.Body.String(), "club_info") {
		t.Fatalf("tools/list without members.read: %d %s", rec.Code, rec.Body)
	}
	rec = e.rpc(tr.AccessToken, toolsCall("member_statistics"))
	var res struct {
		Result struct {
			IsError           bool            `json:"isError"`
			StructuredContent json.RawMessage `json:"structuredContent"`
			Content           []struct{ Text string }
		}
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &res) != nil || !res.Result.IsError || res.Result.StructuredContent != nil ||
		strings.Contains(rec.Body.String(), "41") {
		t.Fatalf("tools/call without members.read: %d %s", rec.Code, rec.Body)
	}
	last := e.entries()[len(e.entries())-1]
	if last.Action != ActionToolCall || last.Target != (audit.Target{Type: TargetTool, ID: "member_statistics"}) || last.Details["outcome"] != OutcomeDenied {
		t.Fatalf("last entry %+v", last)
	}

	// The handler checks again, even if the list was built before.
	c := &caller{account: accA, tools: catalog}
	ok, err := e.s.mayCall(context.Background(), c.account, access.MembersRead)
	if ok || err != nil {
		t.Fatalf("mayCall without members.read = %v, %v", ok, err)
	}

	e.rights.set(accA)
	rec = e.rpc(tr.AccessToken, toolsList)
	www := rec.Header().Get("WWW-Authenticate")
	if rec.Code != http.StatusForbidden || !strings.Contains(www, `error="insufficient_scope"`) || !strings.Contains(www, `scope="mcp"`) {
		t.Fatalf("without core.mcp.use: %d %q", rec.Code, www)
	}
	id := e.requestID(accA)
	rec = e.do("GET", RequestsPrefix+"/"+id, accA, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"allowed":false`) {
		t.Fatalf("request without right: %d %s", rec.Code, rec.Body)
	}
	if rec := e.do("POST", RequestsPrefix+"/"+id+"/approve", accA, ""); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "insufficient_scope") {
		t.Fatalf("approve without right: %d %s", rec.Code, rec.Body)
	}
}

// Agreeing needs a freshly confirmed session; refusing sends the client
// back with access_denied and iss.
func TestApproveAndDeny(t *testing.T) {
	e := newEnv(t)
	e.sessions.fresh[accA] = false
	id := e.requestID(accA)
	if rec := e.do("POST", RequestsPrefix+"/"+id+"/approve", accA, ""); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "reauth_required") {
		t.Fatalf("approve without fresh session: %d %s", rec.Code, rec.Body)
	}
	if rec := e.do("POST", RequestsPrefix+"/"+id+"/deny", accB, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("deny by another account: %d", rec.Code)
	}
	if rec := e.do("POST", RequestsPrefix+"/"+id+"/deny", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("deny without session: %d", rec.Code)
	}
	rec := e.do("POST", RequestsPrefix+"/"+id+"/deny", accA, "")
	var body struct{ Redirect string }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		t.Fatalf("deny: %d %s", rec.Code, rec.Body)
	}
	u, _ := url.Parse(body.Redirect)
	if !strings.HasPrefix(body.Redirect, redirectURI+"?") || u.Query().Get("error") != "access_denied" || u.Query().Get("iss") != issuer || u.Query().Get("state") != "st 1" || u.Query().Get("code") != "" {
		t.Fatalf("deny redirect %q", body.Redirect)
	}
	if rec := e.do("POST", RequestsPrefix+"/"+id+"/deny", accA, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("second deny: %d", rec.Code)
	}
	if n := e.count(`SELECT count(*) FROM mcp_grants`); n != 0 {
		t.Fatalf("%d connections after deny", n)
	}
	// A request lives 10 minutes.
	id = e.requestID(accA)
	e.sessions.fresh[accA] = true
	e.clock.add(RequestTTL)
	if rec := e.do("POST", RequestsPrefix+"/"+id+"/approve", accA, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("approve of an expired request: %d", rec.Code)
	}
}

// A code counts once, for its client, redirect URI and verifier.
func TestCodeRedemption(t *testing.T) {
	tests := []struct {
		name   string
		change func(url.Values)
		want   string
	}{
		{"wrong verifier", func(v url.Values) { v.Set("code_verifier", strings.Repeat("w", 43)) }, "invalid_grant"},
		{"other redirect URI", func(v url.Values) { v.Set("redirect_uri", redirectURI+"/x") }, "invalid_grant"},
		{"other client", func(v url.Values) { v.Set("client_id", "https://other.example/c.json") }, "invalid_grant"},
		{"other resource", func(v url.Values) { v.Set("resource", "https://other.example/mcp") }, "invalid_target"},
		{"no resource", func(v url.Values) { v.Del("resource") }, "invalid_request"},
		{"client secret", func(v url.Values) { v.Set("client_secret", "x") }, "invalid_client"},
		{"unknown grant type", func(v url.Values) { v.Set("grant_type", "password") }, "unsupported_grant_type"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			code := e.approve(accA, e.requestID(accA))
			v := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI},
				"code_verifier": {verifier}, "client_id": {e.clientID()}, "resource": {resource}}
			tt.change(v)
			if status, tr := e.tokenRequest(v); status == http.StatusOK || tr.Error != tt.want {
				t.Fatalf("token: %d %+v", status, tr)
			}
		})
	}
	e := newEnv(t)
	code := e.approve(accA, e.requestID(accA))
	e.redeem(code)
	if status, tr := e.tokenRequest(url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI},
		"code_verifier": {verifier}, "client_id": {e.clientID()}, "resource": {resource}}); status != http.StatusBadRequest || tr.Error != "invalid_grant" {
		t.Fatalf("second use of a code: %d %+v", status, tr)
	}
	code = e.code(accA)
	e.clock.add(CodeTTL)
	if status, _ := e.tokenRequest(url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI},
		"code_verifier": {verifier}, "client_id": {e.clientID()}, "resource": {resource}}); status != http.StatusBadRequest {
		t.Fatalf("expired code: %d", status)
	}
}

// A refresh token is replaced at every use; using an old one again ends
// the connection. Unused for 30 days, it no longer counts.
func TestRefreshRotation(t *testing.T) {
	e := newEnv(t)
	first := e.connect(accA)
	e.clock.add(time.Hour)
	status, second := e.refresh(first.RefreshToken)
	if status != http.StatusOK || second.RefreshToken == first.RefreshToken || second.AccessToken == "" {
		t.Fatalf("refresh: %d %+v", status, second)
	}
	if rec := e.rpc(second.AccessToken, initialize); rec.Code != http.StatusOK {
		t.Fatalf("new access token: %d", rec.Code)
	}
	if status, tr := e.refresh(first.RefreshToken); status != http.StatusBadRequest || tr.Error != "invalid_grant" {
		t.Fatalf("reuse of the old refresh token: %d %+v", status, tr)
	}
	for _, tok := range []string{second.AccessToken, first.AccessToken} {
		if rec := e.rpc(tok, initialize); rec.Code != http.StatusUnauthorized {
			t.Fatalf("access token after reuse: %d", rec.Code)
		}
	}
	if status, _ := e.refresh(second.RefreshToken); status != http.StatusBadRequest {
		t.Fatalf("new refresh token after reuse: %d", status)
	}
	if n := e.count(`SELECT count(*) FROM mcp_grants`) + e.count(`SELECT count(*) FROM mcp_tokens`); n != 0 {
		t.Fatalf("%d rows left after reuse", n)
	}
	last := e.entries()[len(e.entries())-1]
	if last.Action != ActionDisconnect || last.Details["reason"] != "refresh_reuse" {
		t.Fatalf("last entry %+v", last)
	}

	// 30 days count from the last use.
	tr := e.connect(accA)
	e.clock.add(29 * 24 * time.Hour)
	status, tr = e.refresh(tr.RefreshToken)
	if status != http.StatusOK {
		t.Fatalf("refresh after 29 days: %d", status)
	}
	e.clock.add(31 * 24 * time.Hour)
	if status, _ := e.refresh(tr.RefreshToken); status != http.StatusBadRequest {
		t.Fatalf("refresh after 31 unused days: %d", status)
	}
	if status, _ := e.tokenRequest(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tr.RefreshToken}, "client_id": {"https://other.example/c.json"}}); status != http.StatusBadRequest {
		t.Fatalf("refresh by another client: %d", status)
	}
}

// Ending a connection in the account or through the revocation endpoint
// makes all its tokens invalid; the rows go with the account.
func TestDisconnect(t *testing.T) {
	e := newEnv(t)
	tr := e.connect(accA)
	rec := e.do("GET", ConnectionsPrefix, accA, "")
	var list struct{ Connections []Connection }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list.Connections) != 1 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	c := list.Connections[0]
	if c.ClientName != "TestClient" || c.ClientHost != "127.0.0.1" || c.ClientID != e.clientID() || strings.Contains(rec.Body.String(), "token") {
		t.Fatalf("connection %+v", c)
	}
	if rec := e.do("GET", ConnectionsPrefix, accB, ""); !strings.Contains(rec.Body.String(), `"connections":[]`) {
		t.Fatalf("list of another account: %s", rec.Body)
	}
	if rec := e.do("DELETE", ConnectionsPrefix+"/"+c.ID, accB, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("delete by another account: %d", rec.Code)
	}
	if rec := e.do("DELETE", ConnectionsPrefix+"/"+c.ID, accA, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if rec := e.rpc(tr.AccessToken, initialize); rec.Code != http.StatusUnauthorized {
		t.Fatalf("access token after delete: %d", rec.Code)
	}
	if status, _ := e.refresh(tr.RefreshToken); status != http.StatusBadRequest {
		t.Fatalf("refresh token after delete: %d", status)
	}

	revoke := func(token, clientID string) int {
		return e.do("POST", RevokePath, "", "", form(url.Values{"token": {token}, "client_id": {clientID}})).Code
	}
	tr = e.connect(accA)
	if code := revoke(tr.AccessToken, "https://other.example/c.json"); code != http.StatusOK {
		t.Fatalf("revoke by another client: %d", code)
	}
	if rec := e.rpc(tr.AccessToken, initialize); rec.Code != http.StatusOK {
		t.Fatalf("token after a foreign revoke: %d", rec.Code)
	}
	if code := revoke(tr.RefreshToken, e.clientID()); code != http.StatusOK {
		t.Fatalf("revoke: %d", code)
	}
	if rec := e.rpc(tr.AccessToken, initialize); rec.Code != http.StatusUnauthorized {
		t.Fatalf("access token after revoke: %d", rec.Code)
	}
	if code := revoke("unknown", e.clientID()); code != http.StatusOK {
		t.Fatalf("revoke of an unknown token: %d", code)
	}

	e.connect(accA)
	e.code(accA)
	// Without the right, authorize asks again despite the connection.
	e.rights.set(accA)
	e.requestID(accA)
	if _, err := e.s.db.Exec(`DELETE FROM accounts WHERE id = ?`, accA); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"mcp_grants", "mcp_requests", "mcp_codes", "mcp_tokens"} {
		if n := e.count(`SELECT count(*) FROM ` + table); n != 0 {
			t.Errorf("%s: %d rows after the account was deleted", table, n)
		}
	}
}

// The audit log has connect, disconnect and every tool call, with only
// the outcome and never arguments or results.
func TestAudit(t *testing.T) {
	e := newEnv(t)
	id := e.requestID(accA)
	e.do("POST", RequestsPrefix+"/"+id+"/deny", accA, "")
	tr := e.connect(accA)
	// Arguments a tool does not take fail the schema of the SDK before the
	// handler runs: no entry, and nothing of them anywhere.
	if rec := e.rpc(tr.AccessToken, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"club_info","arguments":{"secret":"geheim"}}}`); !strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("unknown argument: %s", rec.Body)
	}
	e.rpc(tr.AccessToken, toolsCall("club_info"))
	e.rights.set(accA, access.MCPUse)
	e.rpc(tr.AccessToken, toolsCall("member_statistics"))
	e.s.opts.ClubName = func(context.Context) (string, error) { return "", errors.New("down") }
	e.rpc(tr.AccessToken, toolsCall("club_info"))
	conns, _ := Connections(context.Background(), e.s.db, accA)
	e.do("DELETE", ConnectionsPrefix+"/"+conns[0].ID, accA, "")

	type entry struct {
		action, target, key, value string
	}
	var got []entry
	for _, r := range e.entries() {
		if r.Actor != (audit.Actor{Type: audit.ActorUser, ID: accA}) || len(r.Details) != 1 {
			t.Errorf("entry %+v", r)
		}
		for k, v := range r.Details {
			got = append(got, entry{r.Action, r.Target.Type + "/" + r.Target.ID, k, v})
		}
	}
	want := []entry{
		{ActionConnect, "mcp_client/127.0.0.1", "outcome", "denied"},
		{ActionConnect, "mcp_client/127.0.0.1", "outcome", "ok"},
		{ActionToolCall, "mcp_tool/club_info", "outcome", "ok"},
		{ActionToolCall, "mcp_tool/member_statistics", "outcome", "denied"},
		{ActionToolCall, "mcp_tool/club_info", "outcome", "error"},
		{ActionDisconnect, "mcp_client/127.0.0.1", "reason", "user"},
	}
	for _, r := range e.entries() {
		if strings.Contains(r.Details["outcome"]+r.Target.ID, "geheim") {
			t.Fatalf("an argument in the audit log: %+v", r)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("audit\n got %v\nwant %v", got, want)
	}
}

// The transport of the SDK: stateless JSON, limits for body, origin,
// methods and rate.
func TestTransport(t *testing.T) {
	e := newEnv(t)
	tr := e.connect(accA)
	rec := e.rpc(tr.AccessToken, initialize)
	var init struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
	}
	if rec.Code != http.StatusOK || rec.Header().Get("Mcp-Session-Id") != "" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") ||
		json.Unmarshal(rec.Body.Bytes(), &init) != nil || init.Result.ProtocolVersion != "2025-11-25" {
		t.Fatalf("initialize: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	tests := []struct {
		name string
		rec  *httptest.ResponseRecorder
		want int
	}{
		{"GET", e.do("GET", Path, "", "", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tr.AccessToken) }), http.StatusMethodNotAllowed},
		{"DELETE", e.do("DELETE", Path, "", "", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tr.AccessToken) }), http.StatusMethodNotAllowed},
		{"body over 64 KiB", e.rpc(tr.AccessToken, `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"x":"`+strings.Repeat("a", 64<<10)+`"}}`), http.StatusRequestEntityTooLarge},
		{"foreign origin", e.rpc(tr.AccessToken, initialize, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }), http.StatusForbidden},
		{"own origin", e.rpc(tr.AccessToken, initialize, func(r *http.Request) { r.Header.Set("Origin", publicURL) }), http.StatusOK},
		{"batch", e.rpc(tr.AccessToken, `[`+toolsList+`]`, func(r *http.Request) { r.Header.Set("Mcp-Protocol-Version", "2025-11-25") }), http.StatusBadRequest},
	}
	for _, tt := range tests {
		if tt.rec.Code != tt.want {
			t.Errorf("%s: %d, want %d: %s", tt.name, tt.rec.Code, tt.want, tt.rec.Body)
		}
	}
}

// Per account at most 10 calls at once and 30 a minute: the time stands
// still, so after the burst every call is refused, the 31st as well;
// two seconds later one more passes.
func TestRateLimit(t *testing.T) {
	e := newEnv(t)
	tr := e.connect(accA)
	var codes []int
	for range 31 {
		codes = append(codes, e.rpc(tr.AccessToken, toolsList).Code)
	}
	for i, c := range codes {
		if want := map[bool]int{true: http.StatusOK, false: http.StatusTooManyRequests}[i < callsBurst]; c != want {
			t.Fatalf("call %d: %d, want %d", i+1, c, want)
		}
	}
	rec := e.rpc(tr.AccessToken, toolsList)
	if rec.Header().Get("Retry-After") != "2" {
		t.Fatalf("Retry-After %q", rec.Header().Get("Retry-After"))
	}
	e.clock.add(2 * time.Second)
	if rec := e.rpc(tr.AccessToken, toolsList); rec.Code != http.StatusOK {
		t.Fatalf("after two seconds: %d", rec.Code)
	}
	// In one minute at most burst plus rate.
	e.clock.add(time.Minute)
	passed := 0
	for range 60 {
		if e.rpc(tr.AccessToken, toolsList).Code == http.StatusOK {
			passed++
		}
		e.clock.add(time.Second)
	}
	if passed > callsBurst+callsPerMin {
		t.Fatalf("%d calls in a minute", passed)
	}
}

func TestLimiter(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := newLimiter(c.now, limit{perMin: 60, burst: 2}, limit{perMin: 60, burst: 3})
	steps := []struct {
		key  string
		ok   bool
		wait time.Duration
	}{
		{"a", true, 0}, {"a", true, 0}, {"a", false, time.Second},
		{"b", true, 0}, {"c", false, time.Second},
	}
	for i, s := range steps {
		ok, wait := l.allow(s.key)
		if ok != s.ok || wait != s.wait {
			t.Fatalf("step %d (%s): %v %v, want %v %v", i, s.key, ok, wait, s.ok, s.wait)
		}
	}
	c.add(time.Minute)
	if ok, _ := l.allow("c"); !ok {
		t.Fatal("refilled bucket refused")
	}
}

// The OAuth endpoints are limited per client address.
func TestOAuthRateLimit(t *testing.T) {
	e := newEnv(t)
	same := func(r *http.Request) { r.RemoteAddr = "198.51.100.7:4000" }
	var last int
	for range oauthBurst + 1 {
		last = e.do("POST", TokenPath, "", "", same, form(url.Values{"grant_type": {"refresh_token"}})).Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("token endpoint after the burst: %d", last)
	}
}

// The consent page and the list of connections show the checked host in
// lower case and in full; a host that is not ASCII or longer than DNS
// allows never gets that far.
func TestClientHost(t *testing.T) {
	long := "claude.ai." + strings.Repeat("a", 63) + ".attacker.example"
	tests := []struct{ clientID, want string }{
		{"https://claude.ai/cimd", "claude.ai"},
		{"https://Claude.AI/cimd", "claude.ai"},
		{"https://xn--mnchen-3ya.example/cimd", "xn--mnchen-3ya.example"},
		{"https://cl\u0430ude.ai/cimd", "unknown"},
		{"https://cl%D0%B0ude.ai/cimd", "unknown"},
		{"https://m\u00fcnchen.example/cimd", "unknown"},
		{"https://cl%7Fude.ai/cimd", "unknown"},
		{"https://cl%01ude.ai/cimd", "unknown"},
		{"http://claude.ai/cimd", "unknown"},
		{"https://" + long + "/cimd", long},
		{"https://" + strings.Repeat("a", 63) + ".example/cimd", strings.Repeat("a", 63) + ".example"},
		{"https://" + strings.Repeat("a", 64) + ".example/cimd", "unknown"},
		{"https://" + host253 + "/cimd", host253},
		{"https://a" + host253 + "/cimd", "unknown"},
	}
	for _, tt := range tests {
		if got := clientHost(tt.clientID); got != tt.want {
			t.Errorf("clientHost(%q) = %q, want %q", tt.clientID, got, tt.want)
		}
	}
}

// host253 is a host of the DNS maximum of 253 bytes.
var host253 = strings.Repeat(strings.Repeat("a", 62)+".", 4)[:249] + ".com"

// The audit log keeps at most 64 characters of a host: the end, where the
// registrable domain is.
func TestAuditHost(t *testing.T) {
	long := "https://claude.ai." + strings.Repeat("a", 63) + ".attacker.example/cimd"
	got := auditHost(long)
	if utf8.RuneCountInString(got) != 64 || !strings.HasPrefix(got, "\u2026") || !strings.HasSuffix(got, "a.attacker.example") {
		t.Fatalf("auditHost = %q", got)
	}
	if got := auditHost("https://Claude.AI/cimd"); got != "claude.ai" {
		t.Fatalf("short host = %q", got)
	}
}

// A long host that starts like a known one appears in full on the consent
// page and in the list of connections, so the real domain at its end is
// visible; the audit entry ends with it too.
func TestLongHostShownInFull(t *testing.T) {
	e := newEnv(t)
	host := "claude.ai." + strings.Repeat("x", 63) + ".attacker.example"
	e.useHost(host)
	id := e.requestID(accA)
	var req requestJSON
	if rec := e.do("GET", RequestsPrefix+"/"+id, accA, ""); json.Unmarshal(rec.Body.Bytes(), &req) != nil || req.Client.Host != host {
		t.Fatalf("consent page host: %d %s", rec.Code, rec.Body)
	}
	e.redeem(e.approve(accA, id))
	var list struct{ Connections []Connection }
	if rec := e.do("GET", ConnectionsPrefix, accA, ""); json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list.Connections) != 1 || list.Connections[0].ClientHost != host {
		t.Fatalf("connections: %s", rec.Body)
	}
	found := false
	for _, r := range e.entries() {
		if r.Target.Type == TargetClient {
			found = true
			if !strings.HasSuffix(r.Target.ID, ".attacker.example") || utf8.RuneCountInString(r.Target.ID) > 64 {
				t.Fatalf("audit target %q", r.Target.ID)
			}
		}
	}
	if !found {
		t.Fatal("no audit entry for the client")
	}
}

// Tokens not shaped like the ones the gateway issues are refused without
// a database query: with the token table gone, the answer is still
// "invalid", not a server error.
func TestMalformedTokenNoQuery(t *testing.T) {
	e := newEnv(t)
	tr := e.connect(accA)
	if _, err := e.s.db.Exec(`DROP TABLE mcp_tokens`); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"x", strings.Repeat("a", 42), strings.Repeat("a", 44), strings.Repeat("a", 42) + "=", strings.Repeat("a", 42) + "+", tr.AccessToken + "a"} {
		if _, err := e.s.verifyToken(context.Background(), token, nil); !errors.Is(err, auth.ErrInvalidToken) {
			t.Errorf("verifyToken(%q): %v", token, err)
		}
		if status, body := e.refresh(token); status != http.StatusBadRequest || body.Error != "invalid_grant" {
			t.Errorf("refresh(%q): %d %+v", token, status, body)
		}
	}
	if !wellFormedSecret(tr.AccessToken) || !wellFormedSecret(tr.RefreshToken) {
		t.Fatal("issued tokens count as malformed")
	}
}

// Requests without a valid token, from one address or from many, never
// use up the limits of the connected clients.
func TestAnonymousFlood(t *testing.T) {
	e := newEnv(t)
	tr := e.connect(accA)
	same := func(r *http.Request) { r.RemoteAddr = "198.51.100.7:4000" }
	other := func(r *http.Request) { r.RemoteAddr = "203.0.113.9:4000" }
	var codes []int
	for i := range 3 * allAnonBurst {
		token := map[bool]string{true: "", false: "invalid"}[i%2 == 0]
		codes = append(codes, e.rpc(token, toolsList, same).Code)
	}
	if codes[0] != http.StatusUnauthorized || codes[len(codes)-1] != http.StatusTooManyRequests {
		t.Fatalf("flood from one address: first %d, last %d", codes[0], codes[len(codes)-1])
	}
	for name, mod := range map[string]func(*http.Request){"same address": same, "other address": other} {
		if rec := e.rpc(tr.AccessToken, toolsList, mod); rec.Code != http.StatusOK {
			t.Fatalf("valid token from the %s after the flood: %d", name, rec.Code)
		}
	}
	// Many addresses use up the overall limit for requests without token.
	last := 0
	for i := range allAnonBurst + 10 {
		last = e.rpc("", toolsList, func(r *http.Request) { r.RemoteAddr = fmt.Sprintf("10.9.%d.%d:4000", i/250, i%250+1) }).Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("flood from many addresses: last %d", last)
	}
	if rec := e.rpc(tr.AccessToken, toolsList, other); rec.Code != http.StatusOK {
		t.Fatalf("valid token after the flood from many addresses: %d", rec.Code)
	}
}

// A database error while checking a token is logged; the answer says
// nothing about it.
func TestVerifyTokenError(t *testing.T) {
	e := newEnv(t)
	tr := e.connect(accA)
	var logs bytes.Buffer
	e.s.logger = slog.New(slog.NewTextHandler(&logs, nil))
	if _, err := e.s.db.Exec(`DROP TABLE mcp_tokens`); err != nil {
		t.Fatal(err)
	}
	rec := e.rpc(tr.AccessToken, toolsList)
	if rec.Code != http.StatusInternalServerError || strings.TrimSpace(rec.Body.String()) != "server_error" {
		t.Fatalf("answer: %d %q", rec.Code, rec.Body)
	}
	if !strings.Contains(logs.String(), "mcp_tokens") {
		t.Fatalf("cause not logged: %s", logs.String())
	}
}

// A refresh with a live refresh token counts against its connection, not
// the limits of the token endpoint that other addresses can use up.
func TestRefreshRateLimit(t *testing.T) {
	e := newEnv(t)
	tr := e.connect(accA)
	last := 0
	for range allOAuthBurst + 10 {
		last, _ = e.tokenRequest(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"unknown"}, "client_id": {e.clientID()}})
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("token endpoint after the flood: %d", last)
	}
	rt := tr.RefreshToken
	for i := range oauthBurst {
		status, next := e.refresh(rt)
		if status != http.StatusOK {
			t.Fatalf("refresh %d after the flood: %d %+v", i+1, status, next)
		}
		rt = next.RefreshToken
	}
	if status, _ := e.refresh(rt); status != http.StatusTooManyRequests {
		t.Fatalf("refresh after the burst of the connection: %d", status)
	}
}

// The daily purge deletes what expired and connections unused for 30 days.
func TestPurgeExpired(t *testing.T) {
	e := newEnv(t)
	e.rights.set(accB, access.MCPUse)
	e.connect(accA)
	e.requestID(accB)
	e.approve(accB, e.requestID(accB))
	n, err := e.s.PurgeExpired(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("purge now = %d, %v", n, err)
	}
	e.clock.add(RefreshTTL)
	if _, err := e.s.PurgeExpired(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"mcp_grants", "mcp_requests", "mcp_codes", "mcp_tokens", "mcp_clients"} {
		if n := e.count(`SELECT count(*) FROM ` + table); n != 0 {
			t.Errorf("%s: %d rows after the purge", table, n)
		}
	}
}

// The access report has the connections, never a token.
func TestExport(t *testing.T) {
	e := newEnv(t)
	tr := e.connect(accA)
	ex, err := ExportOf(context.Background(), e.s.st, accA)
	if err != nil || len(ex.Connections) != 1 || ex.Counts()["mcp_connections"] != 1 {
		t.Fatalf("export = %+v, %v", ex, err)
	}
	b, _ := json.Marshal(ex)
	if strings.Contains(string(b), tr.AccessToken) || strings.Contains(string(b), tr.RefreshToken) {
		t.Fatal("export holds a token")
	}
	if ex, _ := ExportOf(context.Background(), e.s.st, accB); len(ex.Connections) != 0 {
		t.Fatalf("export of accB = %+v", ex)
	}
}
