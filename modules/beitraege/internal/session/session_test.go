package session

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCookieNames(t *testing.T) {
	for _, tc := range []struct {
		moduleURL, cookie string
		secure            bool
	}{
		{"https://beitraege-k7m2qx9a.verein.example", "__Host-beitraege", true},
		{"http://beitraege-k7m2qx9a.localhost:8300", "beitraege", false},
	} {
		m := New(Config{ModuleURL: tc.moduleURL})
		if m.CookieName() != tc.cookie || m.secure != tc.secure {
			t.Errorf("%s: cookie %s, secure %v", tc.moduleURL, m.CookieName(), m.secure)
		}
	}
}

func TestSameOrigin(t *testing.T) {
	m := New(Config{ModuleURL: "https://beitraege-k7m2qx9a.verein.example/"})
	for _, tc := range []struct {
		origins []string
		ok      bool
	}{
		{[]string{"https://beitraege-k7m2qx9a.verein.example"}, true},
		{nil, false},
		{[]string{"null"}, false},
		{[]string{"https://beitraege-k7m2qx9a.verein.example:443"}, false},
		{[]string{"http://beitraege-k7m2qx9a.verein.example"}, false},
		{[]string{"https://verein.example"}, false},
		{[]string{"https://beitraege-k7m2qx9a.verein.example", "https://beitraege-k7m2qx9a.verein.example"}, false},
	} {
		r := httptest.NewRequest("POST", "/api/fee-rates", nil)
		for _, o := range tc.origins {
			r.Header.Add("Origin", o)
		}
		if got := m.SameOrigin(r); got != tc.ok {
			t.Errorf("Origin %q: %v, want %v", tc.origins, got, tc.ok)
		}
	}
}

func TestSessionLimits(t *testing.T) {
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	m := New(Config{ModuleURL: "https://m.example", MaxSessions: 3, Now: func() time.Time { return now }})
	lookup := func(id string) bool {
		r := httptest.NewRequest("GET", "/", nil)
		r.AddCookie(&http.Cookie{Name: m.CookieName(), Value: id})
		_, ok := m.Lookup(r)
		return ok
	}
	var ids []string
	for i := range 3 {
		m.mu.Lock()
		ids = append(ids, m.add(&Session{Sub: "s", Expires: now.Add(TTL + time.Duration(i)*time.Second)}))
		m.mu.Unlock()
	}
	if len(ids[0]) != 43 || ids[0] == ids[1] {
		t.Fatalf("ids %q", ids)
	}
	// A fourth session pushes out the one that expires first.
	m.mu.Lock()
	ids = append(ids, m.add(&Session{Sub: "s", Expires: now.Add(TTL + time.Hour)}))
	m.mu.Unlock()
	if m.Len() != 3 || lookup(ids[0]) || !lookup(ids[1]) || !lookup(ids[3]) {
		t.Fatalf("after eviction: %d sessions", m.Len())
	}
	if lookup("forged") || lookup("") {
		t.Fatal("unknown id accepted")
	}
	// Expired sessions count no more and are cleared on the next write.
	now = now.Add(TTL + 10*time.Second)
	if lookup(ids[1]) {
		t.Fatal("expired session accepted")
	}
	m.mu.Lock()
	m.add(&Session{Sub: "s", Expires: now.Add(TTL)})
	m.mu.Unlock()
	if m.Len() != 2 {
		t.Fatalf("sessions after sweep: %d, want 2", m.Len())
	}
}

func TestPendingLimits(t *testing.T) {
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	m := New(Config{ModuleURL: "https://m.example", Now: func() time.Time { return now }})
	first := ""
	for i := range maxPending + 5 {
		m.mu.Lock()
		id := m.addLogin(&pending{state: "s", expires: now.Add(LoginTTL + time.Duration(i)*time.Millisecond)})
		m.mu.Unlock()
		if i == 0 {
			first = id
		}
	}
	m.mu.Lock()
	n := len(m.logins)
	m.mu.Unlock()
	if n != maxPending {
		t.Fatalf("pending sign-ins = %d, want %d", n, maxPending)
	}
	if _, ok := m.takeLogin(first); ok {
		t.Fatal("oldest sign-in kept")
	}
	// An expired sign-in cannot be finished.
	m.mu.Lock()
	id := m.addLogin(&pending{state: "s", expires: now.Add(LoginTTL)})
	m.mu.Unlock()
	now = now.Add(LoginTTL)
	if _, ok := m.takeLogin(id); ok {
		t.Fatal("expired sign-in accepted")
	}
}

func TestSessionHas(t *testing.T) {
	s := &Session{Rights: []string{"beitraege.lesen"}}
	if !s.Has("beitraege.lesen") || s.Has("beitraege.verwalten") || s.Has("") {
		t.Fatal("Has")
	}
}

func TestDropSubject(t *testing.T) {
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	m := New(Config{ModuleURL: "https://m.example", Now: func() time.Time { return now }})
	lookup := func(id string) bool {
		r := httptest.NewRequest("GET", "/", nil)
		r.AddCookie(&http.Cookie{Name: m.CookieName(), Value: id})
		_, ok := m.Lookup(r)
		return ok
	}
	m.mu.Lock()
	a1 := m.add(&Session{Sub: "a", Expires: now.Add(TTL)})
	a2 := m.add(&Session{Sub: "a", Expires: now.Add(TTL)})
	b := m.add(&Session{Sub: "b", Expires: now.Add(TTL)})
	m.mu.Unlock()

	m.DropSubject("a")
	if lookup(a1) || lookup(a2) || !lookup(b) || m.Len() != 1 {
		t.Fatalf("after dropping a: %d sessions", m.Len())
	}
	m.DropSubject("unknown")
	m.DropSubject("")
	if !lookup(b) {
		t.Fatal("session of b lost")
	}
}
