package push

import (
	"context"
	"crypto/ecdh"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits of a subscription.
const (
	maxEndpointLen = 2048
	// MaxLabelLen is the length limit of the device name in characters.
	MaxLabelLen = 64
)

var (
	// ErrNotFound means the account has no device with that ID.
	ErrNotFound = errors.New("push: not found")
	// ErrConsentOutdated means the device consented to an older version
	// of the dialog than ConsentVersion; the app asks again.
	ErrConsentOutdated = errors.New("push: consent outdated")
	// errAddress means a push service resolved to an address that is not
	// public.
	errAddress = errors.New("push: address is not public")
)

// ValidationError lists the invalid fields of a subscription with a
// reason each.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return "push: invalid " + strings.Join(keys, ", ")
}

// Subscription is what the browser reports for a device.
type Subscription struct {
	// Endpoint is the push URL of the browser.
	Endpoint string
	// P256dh is the public key of the browser (uncompressed P-256 point),
	// Auth its auth secret (16 bytes).
	P256dh, Auth []byte
	// Lang is the language of the app on the device, e.g. "de".
	Lang string
	// Label names the device, e.g. "Firefox auf Android".
	Label string
	// ConsentVersion is the version of the dialog the person consented
	// to; Subscribe takes only ConsentVersion, Renew and Confirm ignore it.
	ConsentVersion int
}

// Device is a subscription as its account sees it: without the endpoint.
type Device struct {
	ID            string
	Label         string
	CreatedAt     time.Time
	LastSuccessAt *time.Time
	// ConsentAt is when the person consented on the device; ConsentCurrent
	// whether to the current ConsentVersion (otherwise it gets no push).
	ConsentAt      time.Time
	ConsentCurrent bool
}

// allowList are the push services of the browsers: exact hosts, and
// suffixes starting with a dot.
var allowList = []string{"fcm.googleapis.com", ".push.apple.com", "updates.push.services.mozilla.com", ".notify.windows.com"}

func allowedHost(host string) bool {
	for _, a := range allowList {
		if strings.HasPrefix(a, ".") {
			if strings.HasSuffix(host, a) && len(host) > len(a) {
				return true
			}
		} else if host == a {
			return true
		}
	}
	return false
}

// hostPattern: a DNS name in lowercase, no trailing dot.
var hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// checkEndpoint parses an endpoint: https, port 443, a host of allowList,
// no user info. It returns the URL and the origin, the "aud" of VAPID.
func checkEndpoint(raw string) (*url.URL, string, bool) {
	if raw == "" || len(raw) > maxEndpointLen {
		return nil, "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.Fragment != "" {
		return nil, "", false
	}
	if p := u.Port(); p != "" && p != "443" {
		return nil, "", false
	}
	host := u.Hostname()
	if !hostPattern.MatchString(host) || !allowedHost(host) {
		return nil, "", false
	}
	return u, "https://" + host, true
}

// publicAddr reports whether a push may go to ip: no loopback, private,
// link-local, shared (100.64/10), multicast or unspecified address.
func publicAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	return !netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}

// checkAddrs resolves host and refuses it if any address is not public.
func (s *Service) checkAddrs(ctx context.Context, host string) bool {
	addrs, err := s.lookup(ctx, host)
	if err != nil || len(addrs) == 0 {
		return false
	}
	for _, a := range addrs {
		if !publicAddr(a) {
			return false
		}
	}
	return true
}

// publicDialer dials only public addresses, checked after resolving, so
// a host that later resolves to an internal address gets nothing.
func publicDialer() *net.Dialer {
	return &net.Dialer{
		Timeout: requestTimeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !publicAddr(ap.Addr()) {
				return errAddress
			}
			return nil
		},
	}
}

var langPattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{1,8})*$`)

func validLabel(s string) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxLabelLen {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// check validates sub and fills in defaults; it returns the invalid
// fields. The endpoint is checked without resolving it.
func check(sub *Subscription) (*url.URL, map[string]string) {
	fields := map[string]string{}
	u, _, ok := checkEndpoint(sub.Endpoint)
	if !ok {
		fields["endpoint"] = "invalid"
	}
	if _, err := ecdh.P256().NewPublicKey(sub.P256dh); err != nil {
		fields["keys.p256dh"] = "invalid"
	}
	if len(sub.Auth) != authLen {
		fields["keys.auth"] = "invalid"
	}
	sub.Lang = strings.ToLower(sub.Lang)
	if sub.Lang == "" {
		sub.Lang = "de"
	}
	if len(sub.Lang) > 35 || !langPattern.MatchString(sub.Lang) {
		fields["lang"] = "invalid"
	}
	sub.Label = strings.TrimSpace(sub.Label)
	if !validLabel(sub.Label) {
		fields["label"] = "invalid"
	}
	return u, fields
}

// validate checks sub with check and resolves the push service; with
// consent it also requires the current ConsentVersion. It returns a
// *ValidationError for an invalid sub.
func (s *Service) validate(ctx context.Context, sub *Subscription, consent bool) error {
	u, fields := check(sub)
	if len(fields) == 0 && !s.checkAddrs(ctx, u.Hostname()) {
		fields["endpoint"] = "invalid"
	}
	if consent && sub.ConsentVersion != ConsentVersion {
		fields["consentVersion"] = "outdated"
	}
	if len(fields) > 0 {
		s.log.WarnContext(ctx, "push: subscription refused", "reason", "invalid", "fields", len(fields))
		return &ValidationError{Fields: fields}
	}
	return nil
}

// Confirm reports the device id of accountID again, with its current
// subscription sub (a renewed one may have a new endpoint). It never
// creates a device: for an ID the account does not have (signed off on
// another device, or another account signed in here) it returns
// ErrNotFound, and the app then ends the subscription in the browser.
// An empty label keeps the stored one. A device that consented to an
// older version than ConsentVersion stays as it is, last seen included:
// ErrConsentOutdated, and the app asks again.
func (s *Service) Confirm(ctx context.Context, accountID, id string, sub Subscription) error {
	_, err := s.refresh(ctx, accountID, `id`, id, sub, true)
	return err
}

// Renew replaces the subscription with oldEndpoint of accountID by sub,
// when the browser renewed it (pushsubscriptionchange), and returns the ID
// of the device. Like Confirm it never creates a device: ErrNotFound if
// the account has no device with oldEndpoint. The device keeps its
// consent, also an outdated one: the browser renews in the background.
// With an outdated consent last_seen_at stays, so the device still goes
// after DeviceRetention unless the person agrees again.
func (s *Service) Renew(ctx context.Context, accountID, oldEndpoint string, sub Subscription) (string, error) {
	return s.refresh(ctx, accountID, `endpoint`, oldEndpoint, sub, false)
}

// refresh updates the device of accountID whose column col (id or
// endpoint) is value with sub and returns its ID; its consent stays. With
// current it changes nothing for a device with an outdated consent and
// returns ErrConsentOutdated.
func (s *Service) refresh(ctx context.Context, accountID, col, value string, sub Subscription, current bool) (string, error) {
	if err := s.validate(ctx, &sub, false); err != nil {
		return "", err
	}
	ts := formatTime(s.now())
	var id string
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var version int
		// col is one of two constants of this file, never input.
		err := tx.QueryRowContext(ctx, `SELECT id, consent_version FROM push_subscriptions WHERE `+col+` = ? AND account_id = ?`, value, accountID).
			Scan(&id, &version)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if current && version < ConsentVersion {
			return ErrConsentOutdated
		}
		var other, owner string
		err = tx.QueryRowContext(ctx, `SELECT id, account_id FROM push_subscriptions WHERE endpoint = ? AND id != ?`, sub.Endpoint, id).Scan(&other, &owner)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		case owner != accountID:
			// The browser subscription belongs to another account now:
			// this device is not the account's any more.
			return ErrNotFound
		default:
			// The same browser reported twice (e.g. the service worker
			// after a renewal): one device stays.
			if _, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE id = ?`, other); err != nil {
				return err
			}
		}
		// Without the current consent a renewal does not count as seen:
		// the cleanup removes the device after DeviceRetention.
		_, err = tx.ExecContext(ctx, `UPDATE push_subscriptions SET endpoint = ?, p256dh = ?, auth = ?, lang = ?,
			label = CASE WHEN ? = '' THEN label ELSE ? END,
			last_seen_at = CASE WHEN consent_version >= ? THEN ? ELSE last_seen_at END WHERE id = ?`,
			sub.Endpoint, sub.P256dh, sub.Auth, sub.Lang, sub.Label, sub.Label, ConsentVersion, ts, id)
		return err
	})
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrConsentOutdated) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("push: refresh: %w", err)
	}
	return id, nil
}

// UnsubscribeAll deletes every device of accountID, and what waits for
// them; "sign out everywhere" calls it. It returns how many went.
func (s *Service) UnsubscribeAll(ctx context.Context, accountID string) (int, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE account_id = ?`, accountID)
	if err != nil {
		return 0, fmt.Errorf("push: unsubscribe all: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("push: unsubscribe all: %w", err)
	}
	return int(n), nil
}

// Subscribe stores the device of accountID after the person consented
// and returns its ID; the consent (sub.ConsentVersion, now) is stored with
// it. The same endpoint again updates it (and last_seen_at); on an account
// change the device goes to accountID, with what was waiting for the old
// account dropped. Beyond MaxDevices the oldest device of the account
// goes. It returns a *ValidationError for an invalid sub, also for a push
// service that resolves to an address that is not public and for a
// version other than ConsentVersion.
func (s *Service) Subscribe(ctx context.Context, accountID string, sub Subscription) (string, error) {
	if err := s.validate(ctx, &sub, true); err != nil {
		return "", err
	}
	ts := formatTime(s.now())
	var id string
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var owner string
		err := tx.QueryRowContext(ctx, `SELECT id, account_id FROM push_subscriptions WHERE endpoint = ?`, sub.Endpoint).Scan(&id, &owner)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			id = newID()
			if _, err := tx.ExecContext(ctx, `INSERT INTO push_subscriptions (id, account_id, endpoint, p256dh, auth, lang, label, created_at, last_seen_at,
				consent_version, consent_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				id, accountID, sub.Endpoint, sub.P256dh, sub.Auth, sub.Lang, sub.Label, ts, ts, sub.ConsentVersion, ts); err != nil {
				return err
			}
		case err != nil:
			return err
		case owner != accountID:
			// Another account signed in on this device: nothing of the
			// old one may reach it any more.
			if _, err := tx.ExecContext(ctx, `DELETE FROM push_queue WHERE subscription_id = ?`, id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE push_subscriptions SET account_id = ?, p256dh = ?, auth = ?, lang = ?, label = ?,
				created_at = ?, last_seen_at = ?, last_success_at = NULL, consent_version = ?, consent_at = ? WHERE id = ?`,
				accountID, sub.P256dh, sub.Auth, sub.Lang, sub.Label, ts, ts, sub.ConsentVersion, ts, id); err != nil {
				return err
			}
		default:
			if _, err := tx.ExecContext(ctx, `UPDATE push_subscriptions SET p256dh = ?, auth = ?, lang = ?, label = ?, last_seen_at = ?,
				consent_version = ?, consent_at = ? WHERE id = ?`,
				sub.P256dh, sub.Auth, sub.Lang, sub.Label, ts, sub.ConsentVersion, ts, id); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE id IN (
			SELECT id FROM push_subscriptions WHERE account_id = ? ORDER BY created_at DESC, rowid DESC LIMIT -1 OFFSET ?)`, accountID, MaxDevices)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("push: subscribe: %w", err)
	}
	return id, nil
}

// Devices returns the devices of accountID, newest first.
func (s *Service) Devices(ctx context.Context, accountID string) ([]Device, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, label, created_at, last_success_at, consent_at, consent_version = ? AS consent_current FROM push_subscriptions
		WHERE account_id = ? ORDER BY created_at DESC, rowid DESC`, ConsentVersion, accountID)
	if err != nil {
		return nil, fmt.Errorf("push: devices: %w", err)
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		var d Device
		var created, consent string
		var success sql.NullString
		if err := rows.Scan(&d.ID, &d.Label, &created, &success, &consent, &d.ConsentCurrent); err != nil {
			return nil, fmt.Errorf("push: devices: %w", err)
		}
		if d.CreatedAt, err = parseTime(created); err != nil {
			return nil, fmt.Errorf("push: devices: %w", err)
		}
		if d.ConsentAt, err = parseTime(consent); err != nil {
			return nil, fmt.Errorf("push: devices: %w", err)
		}
		if success.Valid {
			t, err := parseTime(success.String)
			if err != nil {
				return nil, fmt.Errorf("push: devices: %w", err)
			}
			d.LastSuccessAt = &t
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("push: devices: %w", err)
	}
	return out, nil
}

// Unsubscribe deletes the device id of accountID, and what waits for it.
// It returns ErrNotFound for a device of another account or none.
func (s *Service) Unsubscribe(ctx context.Context, accountID, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE id = ? AND account_id = ?`, id, accountID)
	if err != nil {
		return fmt.Errorf("push: unsubscribe: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("push: unsubscribe: %w", err)
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Purge deletes devices not reported for DeviceRetention and pushes older
// than QueueTTL. It returns how many rows went.
func (s *Service) Purge(ctx context.Context) (int, error) {
	now := s.now()
	var total int64
	for _, q := range []struct {
		sql string
		arg string
	}{
		{`DELETE FROM push_subscriptions WHERE last_seen_at < ?`, formatTime(now.Add(-DeviceRetention))},
		{`DELETE FROM push_queue WHERE created_at < ?`, formatTime(now.Add(-QueueTTL))},
	} {
		res, err := s.db.ExecContext(ctx, q.sql, q.arg)
		if err != nil {
			return int(total), fmt.Errorf("push: purge: %w", err)
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return int(total), nil
}
