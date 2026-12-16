package auth

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
)

func TestDesktopView(t *testing.T) {
	e := newEnv(t)
	cookie, id := e.setup()
	guest, _ := e.guestSession("")
	entry := func(area string) audit.Entry {
		return audit.Entry{Actor: audit.Actor{Type: audit.ActorUser, ID: id}, Action: actionDesktopView, Target: audit.Target{Type: targetType, ID: id}, Details: map[string]string{"area": area}}
	}
	var want []audit.Entry
	for _, tc := range []struct {
		name   string
		body   any
		cookie *http.Cookie
		status int
		code   string
		area   string // the entry it writes
	}{
		{"roles", map[string]string{"area": "roles"}, cookie, http.StatusNoContent, "", "roles"},
		{"club", map[string]string{"area": "club"}, cookie, http.StatusNoContent, "", "club"},
		{"groups", map[string]string{"area": "groups"}, cookie, http.StatusNoContent, "", "groups"},
		{"backup", map[string]string{"area": "backup"}, cookie, http.StatusNoContent, "", "backup"},
		{"unknown area", map[string]string{"area": "calendar"}, cookie, http.StatusBadRequest, "invalid_body", ""},
		{"empty area", map[string]string{}, cookie, http.StatusBadRequest, "invalid_body", ""},
		{"unknown field", map[string]string{"area": "roles", "width": "360"}, cookie, http.StatusBadRequest, "invalid_body", ""},
		{"no session", map[string]string{"area": "roles"}, nil, http.StatusUnauthorized, "unauthenticated", ""},
		// Off GuestRoutes a guest's session does not count (fail-closed).
		{"guest", map[string]string{"area": "roles"}, guest, http.StatusUnauthorized, "unauthenticated", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.request("POST", "/desktop-view", tc.body, withCookie(tc.cookie))
			wantStatus(t, r, tc.status, tc.code)
			if tc.status == http.StatusNoContent && r.Body.Len() != 0 {
				t.Errorf("body %q", r.Body)
			}
			if tc.area != "" {
				want = append(want, entry(tc.area))
			}
			wantEntries(t, e.entries(actionDesktopView), want)
		})
	}
}

func TestDesktopViewLimit(t *testing.T) {
	e := newEnv(t)
	cookie, id := e.setup()
	post := func() response {
		return e.request("POST", "/desktop-view", map[string]string{"area": "modules"}, withCookie(cookie))
	}
	for range desktopViewMax {
		wantStatus(t, post(), http.StatusNoContent, "")
		e.clock.advance(time.Minute)
	}
	r := post()
	wantStatus(t, r, http.StatusTooManyRequests, "too_many")
	if ra := r.Header().Get("Retry-After"); ra == "" {
		t.Error("no Retry-After")
	}
	if n := len(e.entries(actionDesktopView)); n != desktopViewMax {
		t.Fatalf("%d entries, want %d", n, desktopViewMax)
	}
	// An hour after the first entry it is free again.
	e.clock.advance(desktopViewWindow - desktopViewMax*time.Minute + time.Second)
	wantStatus(t, post(), http.StatusNoContent, "")
	for _, en := range e.entries(actionDesktopView) {
		if en.Actor.ID != id || en.Details["area"] != "modules" || len(en.Details) != 1 {
			t.Fatalf("entry %+v", en)
		}
	}
}

func TestDesktopViewLimiterBounded(t *testing.T) {
	now := time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)
	var l desktopViewLimiter
	for i := range desktopViewMaxAccounts {
		if ok, _ := l.allow(fmt.Sprint("account", i), now); !ok {
			t.Fatalf("account %d refused", i)
		}
	}
	if ok, _ := l.allow("new", now); ok {
		t.Fatal("a full map took one more account")
	}
	if ok, _ := l.allow("account0", now); !ok {
		t.Fatal("a known account was refused")
	}
	// Once the window has passed, old accounts make room.
	if ok, _ := l.allow("new", now.Add(desktopViewWindow)); !ok {
		t.Fatal("expired accounts were not dropped")
	}
	if len(l.byAccount) != 1 {
		t.Fatalf("%d accounts kept, want 1", len(l.byAccount))
	}
}

// The web UI asks with the same areas as the core takes.
func TestDesktopViewAreasMatchUI(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "app", "src", "lib", "desktop-only.ts"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`DESKTOP_ONLY_AREAS = \[([^\]]*)\]`).FindSubmatch(src)
	if m == nil {
		t.Fatal("DESKTOP_ONLY_AREAS not found")
	}
	var ui []string
	for _, a := range regexp.MustCompile(`'([a-z]+)'`).FindAllSubmatch(m[1], -1) {
		ui = append(ui, string(a[1]))
	}
	if !slices.Equal(ui, DesktopViewAreas) {
		t.Fatalf("UI areas %v, core %v", ui, DesktopViewAreas)
	}
}
