// Package push sends notifications to the devices of the accounts as web
// push (docs/benachrichtigungen.md#push): every account subscribes each
// device after its consent (NewHandler), notify enqueues every stored
// notification for the devices of its account in the same transaction
// (Enqueue), and Run sends them encrypted end to end (RFC 8291) with a
// VAPID token of the core (RFC 8292).
//
// A push carries only the title, the link and the ID of the notification,
// never its text. Endpoints go only to the push services of the browser
// makers (allowList) and only to public addresses. Logs name the result,
// the status code and the host of the push service, never an endpoint, an
// account or a title. See docs/datenschutz/push.md.
package push

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/vereinos/vereinos/core/internal/store"
)

// Limits and retention (docs/datenschutz/push.md).
const (
	// MaxDevices is how many devices an account keeps; a new one pushes
	// out the oldest.
	MaxDevices = 10
	// DeviceRetention is how long a device stays that the app has not
	// reported again.
	DeviceRetention = 180 * 24 * time.Hour
	// QueueTTL is how long a push waits at most; then it is dropped.
	QueueTTL = 24 * time.Hour
)

// ConsentVersion is the version of the consent dialog of the app: the
// texts notifications.push.dialog.titleOnly, .service, .consent, .revoke
// and .browser in web/app/src/locales. Raise it, and PUSH_CONSENT_VERSION
// in web/app/src/lib/push.ts, whenever they change in substance: devices
// with an older version get no push until the person consents again.
const ConsentVersion = 1

// Options configures New.
type Options struct {
	Store *store.Store
	// Key is the core key; the key that encrypts the VAPID key derives
	// from it.
	Key []byte
	// PublicURL is public_url, the "sub" of the VAPID tokens.
	PublicURL string
	// Client sends the pushes; nil means one that dials only public
	// addresses. Redirects are never followed and every request ends
	// after requestTimeout.
	Client *http.Client
	// LookupIP resolves the host of an endpoint when a device subscribes;
	// nil means the resolver of the system.
	LookupIP func(ctx context.Context, host string) ([]netip.Addr, error)
	// Now replaces time.Now; tests move the clock.
	Now    func() time.Time
	Logger *slog.Logger
}

// Service keeps the devices and sends the pushes. It is safe for
// concurrent use.
type Service struct {
	st     *store.Store
	db     *sql.DB
	key    *ecdsa.PrivateKey
	pub    []byte
	sub    string
	client *http.Client
	lookup func(ctx context.Context, host string) ([]netip.Addr, error)
	now    func() time.Time
	log    *slog.Logger
	// wake tells Run that pushes wait.
	wake chan struct{}
}

// New builds the service and loads the VAPID key, or creates it on the
// first start. If it does not decrypt (core.key was replaced), a new key
// replaces it and every device goes: their subscriptions belong to the
// old key.
func New(ctx context.Context, opts Options) (*Service, error) {
	if opts.Store == nil || opts.PublicURL == "" {
		return nil, errors.New("push: store and public URL are required")
	}
	s := &Service{st: opts.Store, db: opts.Store.DB(), sub: opts.PublicURL, lookup: opts.LookupIP, now: opts.Now, log: opts.Logger,
		wake: make(chan struct{}, 1)}
	if s.now == nil {
		s.now = time.Now
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	if s.lookup == nil {
		s.lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	client := opts.Client
	if client == nil {
		client = &http.Client{Transport: publicTransport()}
	}
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.Timeout = requestTimeout
	s.client = &c
	key, err := loadVAPID(ctx, s.st, opts.Key, s.now(), s.log)
	if err != nil {
		return nil, err
	}
	s.key = key
	if s.pub, err = key.PublicKey.Bytes(); err != nil {
		return nil, fmt.Errorf("push: vapid key: %w", err)
	}
	return s, nil
}

// newID returns a random UUIDv4.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseTime(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) }
