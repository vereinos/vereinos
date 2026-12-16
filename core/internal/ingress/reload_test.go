package ingress

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/server"
)

// Build takes over a module that did not change, with its transport and
// breaker; any change of upstream or path makes a new one.
func TestBuildKeepsUnchangedModules(t *testing.T) {
	p, err := New(imkerei("http://imkerei:3000"), Options{PublicURL: testPublicURL, Logger: quiet})
	if err != nil {
		t.Fatal(err)
	}
	first := p.routes()
	same, err := p.Build(imkerei("http://imkerei:3000"), first)
	if err != nil {
		t.Fatal(err)
	}
	if same.module(testLabel) != first.module(testLabel) {
		t.Fatal("unchanged module built anew")
	}
	for name, mods := range map[string][]Module{
		"upstream": imkerei("http://imkerei:3001"),
		"path":     {{ID: "imkerei", Label: testLabel, Upstream: "http://imkerei:3000", Path: "/app/"}},
	} {
		r, err := p.Build(mods, first)
		if err != nil {
			t.Fatal(err)
		}
		if m := r.module(testLabel); m == nil || m == first.module(testLabel) {
			t.Errorf("%s changed: module taken over", name)
		}
	}
	if _, err := p.Build([]Module{{ID: "imkerei", Label: "imkerei", Upstream: "http://imkerei:3000", Path: "/"}}, first); err == nil {
		t.Fatal("Build accepted a label that is no address")
	}
	// Without a previous table everything is new.
	if r, err := p.Build(imkerei("http://imkerei:3000"), nil); err != nil || r.module(testLabel) == first.module(testLabel) {
		t.Fatalf("no previous table: %v", err)
	}
}

// Use switches the table at the next request; Retire closes the idle
// connections of the modules that are gone.
func TestUseAndRetire(t *testing.T) {
	var closed atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateClosed {
			closed.Add(1)
		}
	}
	srv.Start()
	t.Cleanup(srv.Close)

	p, err := New(nil, Options{PublicURL: testPublicURL, Logger: quiet})
	if err != nil {
		t.Fatal(err)
	}
	var cur atomic.Pointer[Routes]
	cur.Store(p.routes())
	p.Use(cur.Load)
	h := p.Wrap(server.NewHandler("test"))
	if rec := do(h, at("GET", "/")); rec.Code != http.StatusNotFound {
		t.Fatalf("before: %d", rec.Code)
	}
	withModule, err := p.Build(imkerei(srv.URL), cur.Load())
	if err != nil {
		t.Fatal(err)
	}
	cur.Store(withModule)
	if rec := do(h, at("GET", "/")); rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("after: %d %s", rec.Code, rec.Body)
	}
	empty, err := p.Build(nil, withModule)
	if err != nil {
		t.Fatal(err)
	}
	cur.Store(empty)
	withModule.Retire(empty)
	deadline := time.Now().Add(5 * time.Second)
	for closed.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("idle connection of the removed module still open")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if rec := do(h, at("GET", "/")); rec.Code != http.StatusNotFound {
		t.Fatalf("removed: %d", rec.Code)
	}
	if p.Disturbed("imkerei") {
		t.Fatal("a removed module is disturbed")
	}
}
