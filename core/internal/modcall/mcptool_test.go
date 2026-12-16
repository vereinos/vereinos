package modcall

import (
	"bytes"
	"encoding/base64"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/jws"
	"github.com/vereinos/vereinos/sdk/vosconform"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

func TestMCPToolTarget(t *testing.T) {
	if MaxMCPToolAnswer != vosconform.MaxMCPToolAnswer || MaxMCPToolInput != vosconform.MaxMCPToolInput {
		t.Fatalf("limits %d/%d, vosconform says %d/%d", MaxMCPToolAnswer, MaxMCPToolInput, vosconform.MaxMCPToolAnswer, vosconform.MaxMCPToolInput)
	}
	up, err := ingress.ParseUpstream("http://127.0.0.1:9")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, subject, input, want string
	}{
		{"count_items", "s-1", `{}`, "/vos/mcp-tool/count_items?subject=s-1&input=e30"},
		{"count_items", "a+b/c d", `{"status":"open"}`, "/vos/mcp-tool/count_items?subject=a%2Bb%2Fc+d&input=eyJzdGF0dXMiOiJvcGVuIn0"},
		{"a/b", "s&input=x", `{"q":"ü?&="}`, "/vos/mcp-tool/a%2Fb?subject=s%26input%3Dx&input=eyJxIjoiw7w_Jj0ifQ"},
	}
	for _, tc := range cases {
		got := MCPToolTarget(tc.name, tc.subject, []byte(tc.input))
		if got != tc.want {
			t.Errorf("MCPToolTarget = %s, want %s", got, tc.want)
		}
		if sdk := conformtest.MCPToolTarget(tc.name, tc.subject, []byte(tc.input)); sdk != got {
			t.Errorf("conformtest.MCPToolTarget = %s, core %s", sdk, got)
		}
		// It goes out byte for byte, so the token fits.
		if _, err := targetURL(up, got); err != nil {
			t.Errorf("%s: %v", got, err)
		}
		u, _ := url.ParseRequestURI(got)
		in, err := base64.RawURLEncoding.Strict().DecodeString(u.Query().Get("input"))
		if q := u.Query(); err != nil || q.Get("subject") != tc.subject || string(in) != tc.input || len(q["subject"]) != 1 || len(q["input"]) != 1 {
			t.Errorf("%s: query %v, input %q %v", got, q, in, err)
		}
	}
}

// The largest input with the longest subject a module accepts, escaped in
// full, and the longest issuer, module ID and tool name still give a call
// token within MaxTokenLen, and Verify accepts it.
func TestMCPToolTokenLength(t *testing.T) {
	key := newTestKey(t, "k-"+strings.Repeat("k", 40))
	issuer := "https://" + strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 57) + ".example"
	module := "m" + strings.Repeat("-", 31)
	input := append([]byte(`{"q":"`), bytes.Repeat([]byte("x"), MaxMCPToolInput-8)...)
	input = append(input, `"}`...)
	if len(input) != MaxMCPToolInput {
		t.Fatalf("input has %d bytes", len(input))
	}
	target := MCPToolTarget(strings.Repeat("t", 30), strings.Repeat("/", 256), input)
	now := time.Now().Unix()
	tok, err := jws.SignES256Typed(key.priv, TokenType, key.kid, map[string]any{
		"iss": issuer, "aud": module, "iat": now, "exp": now + 60, "jti": b64.EncodeToString(bytes.Repeat([]byte{0xff}, 16)), "htm": "GET", "vos_path": target,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) > MaxTokenLen {
		t.Fatalf("token has %d characters, more than %d", len(tok), MaxTokenLen)
	}
	t.Logf("longest token: %d of %d characters", len(tok), MaxTokenLen)
	keys, err := ParseJWKS(jwksJSON(t, key))
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", target, nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	if _, err := Verify(r, keys, issuer, module, time.Now()); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}
