package coredir

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const clubPath = "/api/v1/module/club"

const (
	// MaxClubNameLen is the longest name vos-club.v1 allows, in
	// characters.
	MaxClubNameLen = 100
	// ClubMaxAge is how long ClubName answers from the name it read
	// without asking the core, and how long it waits after a 404 (a core
	// older than the route).
	ClubMaxAge = 60 * time.Second
	// ClubRetryAfter is how long ClubName answers "" without asking after
	// a failed fetch, counted from its end.
	ClubRetryAfter = 3 * time.Second
	// ClubTimeout is the longest ClubName asks the core. The name only
	// fills a field, so it gets far less than the time limit of the HTTP
	// client.
	ClubTimeout = 2 * time.Second
	// ClubWarnEvery is the shortest time between two warnings of
	// ClubName, so a core that is down does not fill the log.
	ClubWarnEvery = 10 * time.Minute
)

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
// vos-club.v1), at most ClubMaxAge old and revalidated with
// If-None-Match. Every failure is "": the field stays empty. It asks the
// core for at most ClubTimeout and never more than once at a time: while
// one call asks, the others get the name of before or "" at once. A core
// older than the route (404) is no failure and only logged at debug
// level, and it asks again only after ClubMaxAge; other failures warn at
// most once per ClubWarnEvery and it answers "" for ClubRetryAfter from
// the end of the fetch without asking. A caller that gives up (ctx) says
// nothing about the core: no pause, no warning. The name is never logged.
func (c *Client) ClubName(ctx context.Context) string {
	cc := &c.club
	cc.mu.Lock()
	now := c.now()
	switch {
	case cc.ok && now.Sub(cc.checked) < ClubMaxAge && !now.Before(cc.checked):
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
	var name *string
	body, newETag, notModified, err := c.get(fctx, clubPath, "", etag)
	if err == nil && !notModified {
		name, err = decodeClubName(body)
	}

	cc.mu.Lock()
	defer cc.mu.Unlock()
	if err != nil {
		if ctx.Err() != nil {
			// The next call asks again; the name of before stays for it.
			return ""
		}
		// The pause starts at the end of the fetch.
		end := c.now()
		cc.ok, cc.name, cc.etag = false, "", ""
		cc.failed, cc.pause = end, ClubRetryAfter
		var se *statusError
		switch {
		case errors.As(err, &se) && se.status == http.StatusNotFound:
			// A core older than the route will not get it within seconds.
			cc.pause = ClubMaxAge
			c.cfg.Logger.DebugContext(ctx, "coredir: the core has no club name, the setup goes without")
		case cc.warned.IsZero() || end.Sub(cc.warned) >= ClubWarnEvery || end.Before(cc.warned):
			cc.warned = end
			c.cfg.Logger.WarnContext(ctx, "coredir: club name unavailable, the setup goes without", "err", err)
		}
		return ""
	}
	if !notModified {
		cc.name = *name
	}
	cc.ok, cc.etag, cc.checked, cc.failed = true, newETag, now, time.Time{}
	return cc.name
}

// decodeClubName reads the name of vos-club.v1. A name with control or
// format characters (as store.unsafeRune) counts as no name: the core
// refuses them already, and the field must not take them in.
func decodeClubName(body []byte) (*string, error) {
	var doc struct {
		Name *string `json:"name"`
	}
	if err := json.Unmarshal(body, &doc); err != nil || doc.Name == nil || !utf8.ValidString(*doc.Name) || utf8.RuneCountInString(*doc.Name) > MaxClubNameLen {
		return nil, fmt.Errorf("%w: answer does not fit vos-club", ErrUnavailable)
	}
	if strings.IndexFunc(*doc.Name, unsafeRune) >= 0 {
		none := ""
		return &none, nil
	}
	return doc.Name, nil
}

func unsafeRune(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }
