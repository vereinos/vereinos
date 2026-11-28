package coredir

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
	"unicode/utf8"
)

const clubPath = "/api/v1/module/club"

// MaxClubNameLen is the longest name vos-club.v1 allows, in characters.
const MaxClubNameLen = 100

// ClubWarnEvery is the shortest time between two warnings of ClubName,
// so a core that is down does not fill the log.
const ClubWarnEvery = 10 * time.Minute

// ClubTimeout is the longest ClubName asks the core. The name only
// decorates a printout, while GET /api/me and the printouts wait for it,
// so it gets far less than the time limit of the HTTP client.
const ClubTimeout = 2 * time.Second

// clubCache is the last name of the club the core gave. mu guards it and
// is not held during a fetch.
type clubCache struct {
	mu      sync.Mutex
	name    string
	etag    string
	checked time.Time
	ok      bool
	// fetching is set while one call asks the core.
	fetching bool
	failed   time.Time
	// pause is how long after failed it answers "" without asking.
	pause  time.Duration
	warned time.Time
}

// ClubName returns the name of the club (GET /api/v1/module/club,
// vos-club.v1) for the printouts, at most MaxAge old and revalidated with
// If-None-Match. Every failure is "": the page goes without a name. It
// asks the core for at most ClubTimeout and never more than once at a
// time: while one call asks, the others get the name of before or ""
// at once. A core older than the route (404) is no failure and only
// logged at debug level, and it asks again only after MaxAge; other
// failures warn at most once per ClubWarnEvery and it answers "" for
// RetryAfter from the end of the fetch without asking. A caller that
// gives up (ctx) says nothing about the core: no pause, no warning. The
// name is never logged.
func (c *Client) ClubName(ctx context.Context) string {
	cc := &c.club
	cc.mu.Lock()
	now := c.cfg.Now()
	switch {
	case cc.ok && now.Sub(cc.checked) < MaxAge && !now.Before(cc.checked):
		defer cc.mu.Unlock()
		return cc.name
	case !cc.failed.IsZero() && now.Sub(cc.failed) < cc.pause && !now.Before(cc.failed):
		cc.mu.Unlock()
		return ""
	case cc.fetching:
		defer cc.mu.Unlock()
		if cc.ok {
			return cc.name
		}
		return ""
	}
	cc.fetching = true
	etag := ""
	if cc.ok {
		etag = cc.etag
	}
	cc.mu.Unlock()
	defer func() {
		cc.mu.Lock()
		cc.fetching = false
		cc.mu.Unlock()
	}()

	fctx, cancel := context.WithTimeout(ctx, ClubTimeout)
	defer cancel()
	var doc struct {
		Name *string `json:"name"`
	}
	notModified, newETag, err := c.fetch(fctx, clubPath, etag, &doc)
	if err == nil && !notModified {
		err = checkClubName(doc.Name)
	}

	cc.mu.Lock()
	defer cc.mu.Unlock()
	if err != nil {
		if ctx.Err() != nil {
			// The next call asks again; the name of before stays for it.
			return ""
		}
		// The pause starts at the end of the fetch.
		end := c.cfg.Now()
		cc.ok, cc.name, cc.etag = false, "", ""
		cc.failed, cc.pause = end, RetryAfter
		switch {
		case errors.Is(err, errNotFound):
			// A core older than the route will not get it within seconds.
			cc.pause = MaxAge
			c.cfg.Logger.DebugContext(ctx, "coredir: the core has no club name, printouts go without")
		case cc.warned.IsZero() || end.Sub(cc.warned) >= ClubWarnEvery || end.Before(cc.warned):
			cc.warned = end
			c.cfg.Logger.WarnContext(ctx, "coredir: club name unavailable, printouts go without", "err", err)
		}
		return ""
	}
	if !notModified {
		cc.name = *doc.Name
	}
	cc.ok, cc.etag, cc.checked, cc.failed = true, newETag, now, time.Time{}
	return cc.name
}

// checkClubName checks a name against vos-club.v1.
func checkClubName(name *string) error {
	if name == nil || !utf8.ValidString(*name) || utf8.RuneCountInString(*name) > MaxClubNameLen {
		return fmt.Errorf("%w: answer does not fit vos-club", ErrUnavailable)
	}
	return nil
}
