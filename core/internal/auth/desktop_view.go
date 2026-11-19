package auth

import (
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

// The web UI keeps critical administration on a phone behind a notice
// (docs/nur-am-computer.md). Who opens it there anyway says so here, and
// the core records it. This grants nothing: it is a guard rail of the
// surface, not a security boundary.

const actionDesktopView = "auth.desktop_view"

// DesktopViewAreas are the areas of the web UI that are locked on a phone
// (web/app/src/lib/desktop-only.ts holds the same list).
var DesktopViewAreas = []string{"roles", "accounts", "modules", "transport", "domain", "club", "terminal", "members", "groups", "backup"}

// Limits of POST desktop-view: entries per account and window, and how
// many accounts the limiter tracks at most.
const (
	desktopViewMax         = 30
	desktopViewWindow      = time.Hour
	desktopViewMaxAccounts = 1000
)

// desktopViewLimiter counts the entries per account within the last
// window, in memory only.
type desktopViewLimiter struct {
	mu        sync.Mutex
	byAccount map[string][]time.Time
}

// allow takes one entry for account at now. It returns false and how long
// until the next one is free when the account used up its entries in the
// window or the map is full of accounts that did.
func (l *desktopViewLimiter) allow(account string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byAccount == nil {
		l.byAccount = map[string][]time.Time{}
	}
	since := now.Add(-desktopViewWindow)
	recent := func(ts []time.Time) []time.Time {
		return slices.DeleteFunc(ts, func(t time.Time) bool { return !t.After(since) })
	}
	ts := recent(l.byAccount[account])
	if len(ts) >= desktopViewMax {
		l.byAccount[account] = ts
		return false, ts[0].Sub(since)
	}
	if _, known := l.byAccount[account]; !known && len(l.byAccount) >= desktopViewMaxAccounts {
		for id, old := range l.byAccount {
			if old = recent(old); len(old) == 0 {
				delete(l.byAccount, id)
			} else {
				l.byAccount[id] = old
			}
		}
		if len(l.byAccount) >= desktopViewMaxAccounts {
			return false, desktopViewWindow
		}
	}
	l.byAccount[account] = append(ts, now)
	return true, 0
}

// desktopView answers POST desktop-view {area}: the signed-in account opens
// a locked area on a phone anyway. 204 after the entry auth.desktop_view
// (actor and target the account, detail area); 400 invalid_body for an
// unknown area; 429 too_many after desktopViewMax entries in the window.
// A guest has no such area and gets 401 like everywhere off GuestRoutes.
func (h *handler) desktopView(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Area string `json:"area"`
	}
	if !decode(w, r, &in) {
		return
	}
	sess, ok := h.current(w, r)
	if !ok {
		return
	}
	if !slices.Contains(DesktopViewAreas, in.Area) {
		writeError(w, http.StatusBadRequest, "invalid_body", nil)
		return
	}
	if ok, wait := h.desktop.allow(sess.AccountID, h.s.now()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(wait.Seconds()))))
		writeError(w, http.StatusTooManyRequests, "too_many", nil)
		return
	}
	if _, err := h.s.log.Append(r.Context(), userEntry(sess.AccountID, actionDesktopView, map[string]string{"area": in.Area})); err != nil {
		h.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
