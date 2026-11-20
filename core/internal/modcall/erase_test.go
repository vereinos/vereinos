package modcall

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestErase(t *testing.T) {
	s := &signer{key: newTestKey(t, "k1")}
	keys, err := ParseJWKS(jwksJSON(t, s.key))
	if err != nil {
		t.Fatal(err)
	}
	const subject = "a+b/c=d&e f"
	var got struct{ method, target, subject string }
	big := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := Verify(r, keys, vecIssuer, vecModule, time.Now()); err != nil {
			Reject(w)
			return
		}
		got.method, got.target, got.subject = r.Method, r.URL.RequestURI(), r.URL.Query().Get("subject")
		if big {
			_, _ = w.Write([]byte(strings.Repeat("x", MaxEraseBody+1)))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	c := New(s, Options{})
	ctx := context.Background()

	res, err := c.Erase(ctx, vecModule, srv.URL, subject, SubjectAccount)
	if err != nil || res.Status != http.StatusOK || string(res.Body) != `{"ok":true}` {
		t.Fatalf("erase: %+v, %v", res, err)
	}
	if got.method != http.MethodPost || got.subject != subject || !strings.HasPrefix(got.target, ErasePath+"?subject=") {
		t.Fatalf("request: %+v", got)
	}

	if _, err := c.Erase(ctx, vecModule, srv.URL, subject, SubjectMember); err != nil || got.target != EraseTarget(subject, SubjectMember) ||
		got.subject != subject {
		t.Fatalf("erase member: %+v, %v", got, err)
	}

	big = true
	if _, err := c.Erase(ctx, vecModule, srv.URL, subject, SubjectAccount); !errors.Is(err, ErrTooLarge) || strings.Contains(err.Error(), "subject") {
		t.Fatalf("answer over %d bytes: %v", MaxEraseBody, err)
	}
}
