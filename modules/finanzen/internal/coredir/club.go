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

// clubCache is the last name of the club the core gave.
type clubCache struct {
	// mu is held during a fetch, so concurrent printouts share it.
	mu      sync.Mutex
	name    string
	etag    string
	checked time.Time
	ok      bool
	failed  time.Time
	// pause is how long after failed it answers "" without asking.
	pause  time.Duration
	warned time.Time
}

// ClubName returns the name of the club (GET /api/v1/module/club,
// vos-club.v1) for the printouts, at most MaxAge old and revalidated with
// If-None-Match. Every failure is "": the page goes without a name. A
// core older than the route (404) is no failure and only logged at debug
// level, and it asks again only after MaxAge; other failures warn at most
// once per ClubWarnEvery and it answers "" for RetryAfter without asking.
// The name is never logged.
func (c *Client) ClubName(ctx context.Context) string {
	cc := &c.club
	cc.mu.Lock()
	defer cc.mu.Unlock()
	now := c.cfg.Now()
	if cc.ok && now.Sub(cc.checked) < MaxAge && !now.Before(cc.checked) {
		return cc.name
	}
	if !cc.failed.IsZero() && now.Sub(cc.failed) < cc.pause && !now.Before(cc.failed) {
		return ""
	}
	etag := ""
	if cc.ok {
		etag = cc.etag
	}
	var doc struct {
		Name *string `json:"name"`
	}
	notModified, newETag, err := c.fetch(ctx, clubPath, etag, &doc)
	if err == nil && !notModified {
		err = checkClubName(doc.Name)
	}
	if err != nil {
		cc.ok, cc.name, cc.etag = false, "", ""
		if ctx.Err() == nil {
			cc.failed, cc.pause = now, RetryAfter
		}
		switch {
		case errors.Is(err, errNotFound):
			// A core older than the route will not get it within seconds.
			cc.pause = MaxAge
			c.cfg.Logger.DebugContext(ctx, "coredir: the core has no club name, printouts go without")
		case cc.warned.IsZero() || now.Sub(cc.warned) >= ClubWarnEvery || now.Before(cc.warned):
			cc.warned = now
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
