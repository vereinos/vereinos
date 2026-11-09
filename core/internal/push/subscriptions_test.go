package push

import (
	"context"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func subscribeBody(d *device, endpoint string) map[string]any {
	return map[string]any{
		"endpoint": endpoint,
		"keys": map[string]string{
			"p256dh": base64.RawURLEncoding.EncodeToString(d.priv.PublicKey().Bytes()),
			"auth":   base64.RawURLEncoding.EncodeToString(d.auth),
		},
		"lang": "de", "label": "Firefox auf Android", "consentVersion": ConsentVersion,
	}
}

func TestSubscribeRefusesEndpoints(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	d := e.newDevice("fcm.googleapis.com")
	for _, tc := range []struct {
		name, endpoint string
		addrs          []string
	}{
		{"http", "http://fcm.googleapis.com/fcm/send/x", nil},
		{"other port", "https://fcm.googleapis.com:8443/fcm/send/x", nil},
		{"foreign host", "https://push.example.org/x", nil},
		{"suffix without dot", "https://evilpush.apple.com/x", nil},
		{"lookalike", "https://fcm.googleapis.com.evil.example/x", nil},
		{"ip literal", "https://127.0.0.1/x", nil},
		{"user info", "https://u:p@fcm.googleapis.com/x", nil},
		{"empty", "", nil},
		{"resolves to loopback", "https://fcm.googleapis.com/fcm/send/x", []string{"127.0.0.1"}},
		{"resolves partly private", "https://web.push.apple.com/x", []string{"17.0.0.1", "10.0.0.5"}},
		{"resolves to link-local", "https://updates.push.services.mozilla.com/x", []string{"fe80::1"}},
		{"resolves to mapped loopback", "https://fcm.googleapis.com/x", []string{"::ffff:127.0.0.1"}},
		{"resolves to nothing", "https://fcm.googleapis.com/x", []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.addrs = []netip.Addr{netip.MustParseAddr("142.250.0.10")}
			if tc.addrs != nil {
				e.addrs = nil
				for _, a := range tc.addrs {
					e.addrs = append(e.addrs, netip.MustParseAddr(a))
				}
			}
			rec, body := e.do("POST", DevicesPath, acc, subscribeBody(d, tc.endpoint))
			fields, _ := body["fields"].(map[string]any)
			if rec.Code != http.StatusBadRequest || len(fields) != 1 || fields["endpoint"] != "invalid" {
				t.Fatalf("%d %v", rec.Code, body)
			}
		})
	}
	if n := e.count(`SELECT count(*) FROM push_subscriptions`); n != 0 {
		t.Fatalf("stored %d", n)
	}
	if strings.Contains(e.logs.String(), "fcm.googleapis.com/fcm") {
		t.Fatalf("endpoint logged: %s", e.logs)
	}
}

func TestSubscribeAcceptsPushServices(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	for _, host := range []string{"fcm.googleapis.com", "web.push.apple.com", "updates.push.services.mozilla.com", "wns2-par02p.notify.windows.com"} {
		d := e.newDevice(host)
		rec, body := e.do("POST", DevicesPath, acc, subscribeBody(d, d.endpoint))
		if rec.Code != http.StatusOK || len(body["id"].(string)) != 36 {
			t.Fatalf("%s: %d %v", host, rec.Code, body)
		}
	}
	d := e.newDevice("fcm.googleapis.com")
	if _, err := e.s.Subscribe(context.Background(), acc, d.sub("de", "")); err != nil {
		t.Fatalf("empty label: %v", err)
	}
	d.endpoint = "https://fcm.googleapis.com:443/fcm/send/p443"
	if _, err := e.s.Subscribe(context.Background(), acc, d.sub("de", "")); err != nil {
		t.Fatalf("port 443: %v", err)
	}
}

func TestSubscribeRefusesKeysAndFields(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	d := e.newDevice("fcm.googleapis.com")
	good := d.sub("de", "Firefox")
	for _, tc := range []struct {
		name  string
		edit  func(s *Subscription)
		field string
	}{
		{"short key", func(s *Subscription) { s.P256dh = s.P256dh[:64] }, "keys.p256dh"},
		{"point off the curve", func(s *Subscription) { s.P256dh = append([]byte{4}, make([]byte, 64)...) }, "keys.p256dh"},
		{"short auth", func(s *Subscription) { s.Auth = s.Auth[:8] }, "keys.auth"},
		{"long label", func(s *Subscription) { s.Label = strings.Repeat("ä", 65) }, "label"},
		{"control in label", func(s *Subscription) { s.Label = "a\nb" }, "label"},
		{"bad language", func(s *Subscription) { s.Lang = "deutsch!" }, "lang"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := good
			s.P256dh, s.Auth = append([]byte(nil), good.P256dh...), append([]byte(nil), good.Auth...)
			tc.edit(&s)
			_, err := e.s.Subscribe(context.Background(), acc, s)
			var verr *ValidationError
			if !errors.As(err, &verr) || len(verr.Fields) != 1 || verr.Fields[tc.field] != "invalid" {
				t.Fatalf("%v", err)
			}
		})
	}
	s := good
	s.Label = strings.Repeat("ä", 64)
	if _, err := e.s.Subscribe(context.Background(), acc, s); err != nil {
		t.Fatalf("64 characters: %v", err)
	}
	rec, _ := e.do("POST", DevicesPath, acc, map[string]any{"endpoint": d.endpoint, "expirationTime": nil})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: %d", rec.Code)
	}
}

func TestEleventhDevicePushesOutOldest(t *testing.T) {
	e := newEnv(t)
	acc, other := e.account(), e.account()
	e.subscribe(other, "de")
	var devs []*device
	for range MaxDevices + 1 {
		devs = append(devs, e.subscribe(acc, "de"))
		e.now = e.now.Add(time.Minute)
	}
	list, err := e.s.Devices(context.Background(), acc)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != MaxDevices {
		t.Fatalf("%d devices", len(list))
	}
	for _, d := range list {
		if d.ID == devs[0].id {
			t.Fatal("the oldest device is still there")
		}
	}
	if list[0].ID != devs[MaxDevices].id {
		t.Fatal("the list is not newest first")
	}
	if n := e.count(`SELECT count(*) FROM push_subscriptions WHERE account_id = ?`, other); n != 1 {
		t.Fatalf("the other account lost its device: %d", n)
	}
	// Reporting an old device again does not make it new.
	if _, err := e.s.Subscribe(context.Background(), acc, devs[1].sub("de", "x")); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.s.Devices(context.Background(), acc); list[len(list)-1].ID != devs[1].id {
		t.Fatal("reporting again changed the order")
	}
}

func TestSameEndpointUpdates(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.account(), e.account()
	d := e.subscribe(alice, "de")
	e.send(alice, "normal", "k1")
	e.now = e.now.Add(time.Hour)
	// The app reports again: same device, new last_seen_at and keys.
	id, err := e.s.Subscribe(context.Background(), alice, d.sub("en", "Chrome"))
	if err != nil || id != d.id {
		t.Fatalf("again: %q %v", id, err)
	}
	var lang, label, seen string
	if err := e.st.DB().QueryRow(`SELECT lang, label, last_seen_at FROM push_subscriptions WHERE id = ?`, id).Scan(&lang, &label, &seen); err != nil {
		t.Fatal(err)
	}
	if lang != "en" || label != "Chrome" || seen != formatTime(e.now) {
		t.Fatalf("%s %s %s", lang, label, seen)
	}
	if e.queued() != 1 {
		t.Fatal("reporting again dropped the queue")
	}
	// Bob signs in on the same device: it is his now, Alice's push stays
	// off it.
	if id, err = e.s.Subscribe(context.Background(), bob, d.sub("de", "Chrome")); err != nil || id != d.id {
		t.Fatalf("bob: %q %v", id, err)
	}
	if e.queued() != 0 {
		t.Fatal("the push of the old account still waits for the device")
	}
	if list, _ := e.s.Devices(context.Background(), alice); len(list) != 0 {
		t.Fatalf("alice still sees %v", list)
	}
	if list, _ := e.s.Devices(context.Background(), bob); len(list) != 1 || list[0].CreatedAt != e.now {
		t.Fatalf("bob sees %v", list)
	}
}

func TestDevicesAPI(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.account(), e.account()
	d := e.subscribe(alice, "de")
	b := e.subscribe(bob, "de")
	e.exec(`UPDATE push_subscriptions SET last_success_at = '2026-10-25T07:00:00Z' WHERE id = ?`, d.id)

	rec, body := e.do("GET", DevicesPath, alice, nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	devs, _ := body["devices"].([]any)
	if len(devs) != 1 {
		t.Fatalf("%v", body)
	}
	got := devs[0].(map[string]any)
	if got["id"] != d.id || got["label"] != "Firefox auf Android" || got["createdAt"] != "2026-10-25T08:00:00Z" ||
		got["lastSuccessAt"] != "2026-10-25T07:00:00Z" || got["consentAt"] != "2026-10-25T08:00:00Z" || got["consentCurrent"] != true || len(got) != 6 {
		t.Fatalf("%v", got)
	}
	if strings.Contains(rec.Body.String(), "fcm.googleapis.com") {
		t.Fatal("the list shows the endpoint")
	}

	rec, body = e.do("GET", KeyPath, alice, nil)
	if rec.Code != http.StatusOK || body["key"] != e.s.PublicKey() {
		t.Fatalf("key: %d %v", rec.Code, body)
	}

	// Bob's device is not Alice's to delete.
	if rec, _ := e.do("DELETE", DevicesPath+"/"+b.id, alice, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("foreign delete: %d", rec.Code)
	}
	if rec, _ := e.do("DELETE", DevicesPath+"/nope", alice, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown delete: %d", rec.Code)
	}
	e.send(alice, "normal", "k1")
	if rec, _ := e.do("DELETE", DevicesPath+"/"+d.id, alice, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	if e.queued() != 0 {
		t.Fatal("queue of the deleted device left")
	}
	if n := e.count(`SELECT count(*) FROM push_subscriptions`); n != 1 {
		t.Fatalf("devices: %d", n)
	}

	for _, r := range []struct{ method, path string }{{"GET", KeyPath}, {"GET", DevicesPath}, {"POST", DevicesPath}, {"DELETE", DevicesPath + "/" + b.id}} {
		if rec, _ := e.do(r.method, r.path, "", map[string]any{}); rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s without session: %d", r.method, r.path, rec.Code)
		}
	}
}

// Deleting an account deletes its devices and their queue (foreign keys).
func TestAccountDeletionCascades(t *testing.T) {
	e := newEnv(t)
	acc, other := e.account(), e.account()
	e.subscribe(acc, "de")
	e.subscribe(other, "de")
	e.send(acc, "normal", "k1")
	e.send(other, "normal", "k2")
	e.exec(`DELETE FROM accounts WHERE id = ?`, acc)
	if n := e.count(`SELECT count(*) FROM push_subscriptions`); n != 1 {
		t.Fatalf("devices: %d", n)
	}
	if e.queued() != 1 {
		t.Fatalf("queue: %d", e.queued())
	}
}

func TestPurge(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	old := e.subscribe(acc, "de")
	e.send(acc, "normal", "k1")
	e.now = e.now.Add(DeviceRetention - time.Hour)
	fresh := e.subscribe(acc, "de")
	e.send(acc, "normal", "k2")
	e.now = e.now.Add(2 * time.Hour)
	n, err := e.s.Purge(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// The old device goes, its pushes with it; the push of k2 for fresh is
	// two hours old and stays.
	if n != 1 {
		t.Fatalf("purged %d", n)
	}
	if e.count(`SELECT count(*) FROM push_subscriptions WHERE id = ?`, old.id) != 0 || e.count(`SELECT count(*) FROM push_subscriptions WHERE id = ?`, fresh.id) != 1 {
		t.Fatal("wrong device purged")
	}
	if e.queued() != 1 {
		t.Fatalf("queue: %d", e.queued())
	}
	e.now = e.now.Add(QueueTTL)
	if n, _ := e.s.Purge(context.Background()); n != 1 || e.queued() != 0 {
		t.Fatalf("queue older than a day: purged %d, left %d", n, e.queued())
	}
}

func TestPublicAddr(t *testing.T) {
	for addr, want := range map[string]bool{
		"142.250.0.10": true, "2a00:1450::1": true,
		"127.0.0.1": false, "::1": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false,
		"169.254.1.1": false, "fe80::1": false, "fc00::1": false, "0.0.0.0": false, "::": false,
		"224.0.0.1": false, "100.64.0.1": false, "::ffff:127.0.0.1": false, "::ffff:192.168.0.1": false,
	} {
		if got := publicAddr(netip.MustParseAddr(addr)); got != want {
			t.Errorf("publicAddr(%s) = %v, want %v", addr, got, want)
		}
	}
}

// The default dialer refuses internal addresses after resolving.
func TestPublicDialerRefusesLoopback(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	conn, err := publicDialer().DialContext(context.Background(), "tcp", ln.Addr().String())
	if err == nil {
		conn.Close()
		t.Fatal("dialed loopback")
	}
	if !errors.Is(err, errAddress) {
		t.Fatalf("err = %v", err)
	}
}

// PUT …/devices/{id} confirms only a device the account still has; it
// never creates one.
func TestConfirmNeverCreates(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.account(), e.account()
	d := e.subscribe(alice, "de")
	e.now = e.now.Add(time.Hour)

	rec, _ := e.do("PUT", DevicesPath+"/"+d.id, alice, subscribeBody(d, d.endpoint))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("confirm: %d", rec.Code)
	}
	if n := e.count(`SELECT count(*) FROM push_subscriptions WHERE id = ? AND last_seen_at = ?`, d.id, formatTime(e.now)); n != 1 {
		t.Fatal("last_seen_at not updated")
	}

	// Another account with the ID stored on this device: 404, nothing
	// changes hands.
	if rec, _ := e.do("PUT", DevicesPath+"/"+d.id, bob, subscribeBody(d, d.endpoint)); rec.Code != http.StatusNotFound {
		t.Fatalf("bob: %d", rec.Code)
	}
	if list, _ := e.s.Devices(context.Background(), bob); len(list) != 0 {
		t.Fatalf("bob got %v", list)
	}

	// Signed off on another device: it stays off.
	if rec, _ := e.do("DELETE", DevicesPath+"/"+d.id, alice, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec, _ := e.do("PUT", DevicesPath+"/"+d.id, alice, subscribeBody(d, d.endpoint)); rec.Code != http.StatusNotFound {
		t.Fatalf("confirm after sign-off: %d", rec.Code)
	}
	if n := e.count(`SELECT count(*) FROM push_subscriptions`); n != 0 {
		t.Fatalf("%d devices", n)
	}

	body := subscribeBody(d, d.endpoint)
	body["replaces"] = d.endpoint
	if rec, _ := e.do("PUT", DevicesPath+"/x", alice, body); rec.Code != http.StatusBadRequest {
		t.Fatalf("replaces on PUT: %d", rec.Code)
	}
	if rec, _ := e.do("PUT", DevicesPath+"/x", "", body); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without session: %d", rec.Code)
	}
}

// A confirm with a new endpoint (the browser renewed it) moves the device
// there; a second row of the same browser goes.
func TestConfirmNewEndpointMergesDuplicate(t *testing.T) {
	e := newEnv(t)
	alice := e.account()
	d := e.subscribe(alice, "de")
	renewed := e.subscribe(alice, "de") // what the service worker reported
	if rec, _ := e.do("PUT", DevicesPath+"/"+d.id, alice, subscribeBody(renewed, renewed.endpoint)); rec.Code != http.StatusNoContent {
		t.Fatalf("confirm: %d", rec.Code)
	}
	var endpoint string
	if err := e.st.DB().QueryRow(`SELECT endpoint FROM push_subscriptions WHERE id = ?`, d.id).Scan(&endpoint); err != nil {
		t.Fatal(err)
	}
	if endpoint != renewed.endpoint || e.count(`SELECT count(*) FROM push_subscriptions`) != 1 {
		t.Fatalf("endpoint %s, %d devices", endpoint, e.count(`SELECT count(*) FROM push_subscriptions`))
	}

	// The endpoint of another account's device: not this account's.
	bob := e.account()
	b := e.subscribe(bob, "de")
	if rec, _ := e.do("PUT", DevicesPath+"/"+d.id, alice, subscribeBody(b, b.endpoint)); rec.Code != http.StatusNotFound {
		t.Fatalf("foreign endpoint: %d", rec.Code)
	}
}

// The service worker renews by the old endpoint; an unknown one creates
// nothing, the stored label stays.
func TestRenewByOldEndpoint(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.account(), e.account()
	d := e.subscribe(alice, "de")
	n := e.newDevice("fcm.googleapis.com")
	body := subscribeBody(n, n.endpoint)
	body["replaces"] = d.endpoint
	body["label"] = ""
	rec, out := e.do("POST", DevicesPath, alice, body)
	if rec.Code != http.StatusOK || out["id"] != d.id {
		t.Fatalf("renew: %d %v", rec.Code, out)
	}
	var endpoint, label string
	if err := e.st.DB().QueryRow(`SELECT endpoint, label FROM push_subscriptions WHERE id = ?`, d.id).Scan(&endpoint, &label); err != nil {
		t.Fatal(err)
	}
	if endpoint != n.endpoint || label != "Firefox auf Android" {
		t.Fatalf("%s %q", endpoint, label)
	}
	// Bob cannot renew Alice's device, nor anyone an unknown one.
	body["replaces"] = n.endpoint
	if rec, _ := e.do("POST", DevicesPath, bob, body); rec.Code != http.StatusNotFound {
		t.Fatalf("bob: %d", rec.Code)
	}
	body["replaces"] = "https://fcm.googleapis.com/fcm/send/unknown"
	if rec, _ := e.do("POST", DevicesPath, alice, body); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown: %d", rec.Code)
	}
	if n := e.count(`SELECT count(*) FROM push_subscriptions`); n != 1 {
		t.Fatalf("%d devices", n)
	}
}

// DELETE …/devices signs off every device of the account, only of it.
func TestUnsubscribeAll(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.account(), e.account()
	e.subscribe(alice, "de")
	e.subscribe(alice, "de")
	e.subscribe(bob, "de")
	e.send(alice, "normal", "k1")
	if rec, _ := e.do("DELETE", DevicesPath, alice, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete all: %d", rec.Code)
	}
	if list, _ := e.s.Devices(context.Background(), alice); len(list) != 0 {
		t.Fatalf("alice keeps %v", list)
	}
	if list, _ := e.s.Devices(context.Background(), bob); len(list) != 1 {
		t.Fatalf("bob has %v", list)
	}
	if e.queued() != 0 {
		t.Fatal("queue left")
	}
	if rec, _ := e.do("DELETE", DevicesPath, "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without session: %d", rec.Code)
	}
}

// POST takes only the current consent version and stores it with the
// time; reporting again and an account change renew both.
func TestSubscribeConsent(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.account(), e.account()
	d := e.newDevice("fcm.googleapis.com")
	for _, tc := range []struct {
		name    string
		version any
	}{
		{"missing", nil},
		{"zero", 0},
		{"older", ConsentVersion - 1},
		{"newer", ConsentVersion + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := subscribeBody(d, d.endpoint)
			delete(body, "consentVersion")
			if tc.version != nil {
				body["consentVersion"] = tc.version
			}
			rec, out := e.do("POST", DevicesPath, alice, body)
			fields, _ := out["fields"].(map[string]any)
			if rec.Code != http.StatusBadRequest || len(fields) != 1 || fields["consentVersion"] != "outdated" {
				t.Fatalf("%d %v", rec.Code, out)
			}
		})
	}
	if n := e.count(`SELECT count(*) FROM push_subscriptions`); n != 0 {
		t.Fatalf("stored %d", n)
	}

	consent := func(id string) (int, string) {
		t.Helper()
		var v int
		var at string
		if err := e.st.DB().QueryRow(`SELECT consent_version, consent_at FROM push_subscriptions WHERE id = ?`, id).Scan(&v, &at); err != nil {
			t.Fatal(err)
		}
		return v, at
	}
	rec, out := e.do("POST", DevicesPath, alice, subscribeBody(d, d.endpoint))
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %v", rec.Code, out)
	}
	id := out["id"].(string)
	if v, at := consent(id); v != ConsentVersion || at != formatTime(e.now) {
		t.Fatalf("consent = (%d, %s), want (%d, %s)", v, at, ConsentVersion, formatTime(e.now))
	}
	for _, acc := range []string{alice, bob} {
		e.exec(`UPDATE push_subscriptions SET consent_version = 0, consent_at = '2026-01-01T00:00:00Z' WHERE id = ?`, id)
		e.now = e.now.Add(time.Hour)
		if rec, out := e.do("POST", DevicesPath, acc, subscribeBody(d, d.endpoint)); rec.Code != http.StatusOK || out["id"] != id {
			t.Fatalf("again: %d %v", rec.Code, out)
		}
		if v, at := consent(id); v != ConsentVersion || at != formatTime(e.now) {
			t.Fatalf("consent again = (%d, %s)", v, at)
		}
	}
}

// PUT for a device with an outdated consent changes nothing and answers
// 409; with the current one it is confirmed as before.
func TestConfirmConsentOutdated(t *testing.T) {
	e := newEnv(t)
	alice := e.account()
	d := e.subscribe(alice, "de")
	seen := func() string {
		t.Helper()
		var s string
		if err := e.st.DB().QueryRow(`SELECT last_seen_at FROM push_subscriptions WHERE id = ?`, d.id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	e.exec(`UPDATE push_subscriptions SET consent_version = 0 WHERE id = ?`, d.id)
	before := seen()
	e.now = e.now.Add(24 * time.Hour)
	renewed := e.newDevice("fcm.googleapis.com")
	rec, body := e.do("PUT", DevicesPath+"/"+d.id, alice, subscribeBody(renewed, renewed.endpoint))
	if rec.Code != http.StatusConflict || body["error"] != "consent_outdated" {
		t.Fatalf("%d %v", rec.Code, body)
	}
	if seen() != before || e.count(`SELECT count(*) FROM push_subscriptions WHERE endpoint = ?`, d.endpoint) != 1 {
		t.Fatal("an outdated device was changed")
	}
	if list, _ := e.s.Devices(context.Background(), alice); len(list) != 1 || list[0].ConsentCurrent {
		t.Fatalf("devices = %+v, want one without current consent", list)
	}

	e.exec(`UPDATE push_subscriptions SET consent_version = ? WHERE id = ?`, ConsentVersion, d.id)
	if rec, _ := e.do("PUT", DevicesPath+"/"+d.id, alice, subscribeBody(d, d.endpoint)); rec.Code != http.StatusNoContent {
		t.Fatalf("current: %d", rec.Code)
	}
	if seen() != formatTime(e.now) {
		t.Fatal("last_seen_at not updated")
	}
}

// A renewal by the service worker keeps the stored consent, also an
// outdated one: it carries no consent version.
func TestRenewKeepsConsent(t *testing.T) {
	e := newEnv(t)
	alice := e.account()
	for _, version := range []int{0, ConsentVersion} {
		d := e.subscribe(alice, "de")
		e.exec(`UPDATE push_subscriptions SET consent_version = ?, consent_at = '2026-10-01T08:00:00Z' WHERE id = ?`, version, d.id)
		e.now = e.now.Add(time.Hour)
		n := e.newDevice("fcm.googleapis.com")
		body := subscribeBody(n, n.endpoint)
		delete(body, "consentVersion")
		body["replaces"] = d.endpoint
		if rec, out := e.do("POST", DevicesPath, alice, body); rec.Code != http.StatusOK || out["id"] != d.id {
			t.Fatalf("version %d: %d %v", version, rec.Code, out)
		}
		var v int
		var at, seen string
		if err := e.st.DB().QueryRow(`SELECT consent_version, consent_at, last_seen_at FROM push_subscriptions WHERE id = ?`, d.id).Scan(&v, &at, &seen); err != nil {
			t.Fatal(err)
		}
		if v != version || at != "2026-10-01T08:00:00Z" {
			t.Fatalf("consent = (%d, %s), want (%d, 2026-10-01T08:00:00Z)", v, at, version)
		}
		// Only a device with the current consent counts as seen: an
		// outdated one still goes after DeviceRetention.
		want := formatTime(e.now)
		if version < ConsentVersion {
			want = formatTime(e.now.Add(-time.Hour))
		}
		if seen != want {
			t.Fatalf("version %d: last_seen_at = %s, want %s", version, seen, want)
		}
	}
}
