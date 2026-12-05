package notify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Acceptance 1: a member with an account gets one row; a member without an
// account, a locked and a muted account get none, without an error.
func TestSendToMember(t *testing.T) {
	e := newEnv(t)
	withAcc, member := e.account(true)
	e.send(note(Recipient{MemberID: member}, "k1"))
	if n := e.count(withAcc); n != 1 {
		t.Fatalf("member with account: %d rows, want 1", n)
	}

	e.send(note(Recipient{MemberID: e.member()}, "k2"))
	locked, lockedMember := e.account(true)
	e.lock(locked)
	e.send(note(Recipient{MemberID: lockedMember}, "k3"))
	e.send(note(Recipient{AccountID: locked}, "k4"))
	muted, mutedMember := e.account(true)
	e.mute(muted, "core.test", "*")
	e.send(note(Recipient{MemberID: mutedMember}, "k5"))
	e.send(note(Recipient{MemberID: "00000000-0000-4000-8000-999999999999"}, "k6"))
	if n := e.count(""); n != 1 {
		t.Fatalf("%d rows in total, want only the first", n)
	}

	it, _, err := e.s.List(context.Background(), withAcc, "", 10)
	if err != nil || len(it) != 1 {
		t.Fatalf("list: %v, %v", it, err)
	}
	got := it[0]
	if got.Source != "core.test" || got.Kind != "hint" || got.Importance != Normal || got.Title["de"] != "Hallo" || got.Text != nil ||
		got.URL != "" || got.Read || !got.CreatedAt.Equal(e.now) || len(got.ID) != 36 {
		t.Fatalf("stored = %+v", got)
	}
	// No content in the logs.
	if strings.Contains(e.logs.String(), "Hallo") || strings.Contains(e.logs.String(), withAcc) {
		t.Fatalf("logs carry content:\n%s", e.logs)
	}
}

// Acceptance 2: a role with three accounts, one of them locked, gives two
// rows; an account that gets the role later does not see them.
func TestSendToRole(t *testing.T) {
	e := newEnv(t)
	a, _ := e.account(false)
	b, _ := e.account(true)
	c, _ := e.account(false)
	e.role("imker", a, b, c)
	e.lock(c)
	e.send(note(Recipient{Role: "imker"}, "k1"))
	if e.count(a) != 1 || e.count(b) != 1 || e.count(c) != 0 {
		t.Fatalf("rows: %d %d %d", e.count(a), e.count(b), e.count(c))
	}
	later, _ := e.account(false)
	e.role("imker", later)
	if items, _, err := e.s.List(context.Background(), later, "", 50); err != nil || len(items) != 0 {
		t.Fatalf("later member of the role sees %v (%v)", items, err)
	}
	// An unknown role reaches nobody, without an error.
	e.send(note(Recipient{Role: "gibt-es-nicht"}, "k2"))
	if e.count("") != 2 {
		t.Fatalf("unknown role stored rows: %d", e.count(""))
	}
}

func TestSendValidates(t *testing.T) {
	e := newEnv(t)
	acc, _ := e.account(false)
	to := Recipient{AccountID: acc}
	for _, tc := range []struct {
		name  string
		edit  func(*Notification)
		field string
	}{
		{"no recipient", func(n *Notification) { n.To = Recipient{} }, "to"},
		{"two recipients", func(n *Notification) { n.To.Role = "imker" }, "to"},
		{"bad source", func(n *Notification) { n.Source = "Core" }, "source"},
		{"no kind", func(n *Notification) { n.Kind = "" }, "kind"},
		{"bad kind", func(n *Notification) { n.Kind = "A b" }, "kind"},
		{"bad importance", func(n *Notification) { n.Importance = "urgent" }, "importance"},
		{"no title", func(n *Notification) { n.Title = nil }, "title"},
		{"too long title", func(n *Notification) { n.Title = map[string]string{"de": strings.Repeat("x", 121)} }, "title"},
		{"control character", func(n *Notification) { n.Title = map[string]string{"de": "a\u0007b"} }, "title"},
		{"bad language", func(n *Notification) { n.Title = map[string]string{"Deutsch": "x"} }, "title"},
		{"empty title text", func(n *Notification) { n.Title = map[string]string{"de": ""} }, "title"},
		{"too long text", func(n *Notification) { n.Text = map[string]string{"en": strings.Repeat("x", 301)} }, "text"},
		{"javascript link", func(n *Notification) { n.URL = "javascript:alert(1)" }, "url"},
		{"protocol-relative link", func(n *Notification) { n.URL = "//evil.example/" }, "url"},
		{"no key", func(n *Notification) { n.Key = "" }, "key"},
		{"too long key", func(n *Notification) { n.Key = strings.Repeat("k", 129) }, "key"},
		{"key with umlaut", func(n *Notification) { n.Key = "schlüssel" }, "key"},
		{"key with newline", func(n *Notification) { n.Key = "a\nb" }, "key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := note(to, "k")
			tc.edit(&n)
			err := e.s.Send(context.Background(), n)
			var verr *ValidationError
			if !errors.As(err, &verr) || verr.Fields[tc.field] == "" {
				t.Fatalf("err = %v, want field %s", err, tc.field)
			}
		})
	}
	if e.count("") != 0 || e.keys() != 0 {
		t.Fatalf("invalid sends stored %d rows and %d keys", e.count(""), e.keys())
	}
	// Exactly at the limits, with a link to another host (the core may).
	n := note(to, strings.Repeat("~", 128))
	n.Title = map[string]string{"de": strings.Repeat("ä", 120)}
	n.Text = map[string]string{"de": strings.Repeat("ö", 300), "pt-BR": "x"}
	n.URL, n.Importance = "https://anderswo.example/x", High
	e.send(n)
	if e.count(acc) != 1 {
		t.Fatal("valid notification at the limits not stored")
	}
}

// A module source may link only to a core path or its own address.
func TestModuleURL(t *testing.T) {
	e := newEnv(t)
	for raw, ok := range map[string]bool{
		"/mitglieder":           true,
		moduleURL + "staende/1": true,
		"HTTPS://Imkerei-K7M2QX9A.verein.example:443/x": false, // the raw text must start with the scheme in lowercase (desk)
		"https://imkerei-k7m2qx9a.verein.example:443/x": true,
		"https://imkerei-k7m2qx9a.verein.example.:443/": true,
		"http://imkerei-k7m2qx9a.verein.example/":       false,
		"https://imkerei-k7m2qx9a.verein.example:8443/": false,
		"https://evil.example/":                         false,
		"https://verein.example/":                       false,
	} {
		if got := e.s.validURL("imkerei", raw); got != ok {
			t.Errorf("imkerei %q: %v, want %v", raw, got, ok)
		}
	}
	// A module without an address may link only to the core.
	if e.s.validURL("brett", "https://brett.verein.example/") || !e.s.validURL("brett", "/") {
		t.Error("brett without address")
	}
	// An address that is no URL lets the module link only to the core.
	s, err := New(Options{Store: e.st, Rights: e.rights, ModuleURLs: func() map[string]string { return map[string]string{"x": "kaputt"} }})
	if err != nil {
		t.Fatal(err)
	}
	if s.validURL("x", "https://kaputt/") || s.validURL("x", "kaputt") || !s.validURL("x", "/") {
		t.Error("invalid module address taken as one")
	}
}

// Acceptance 4: the same key twice stores one row per account; after 7
// days it counts as new.
func TestIdempotency(t *testing.T) {
	e := newEnv(t)
	a, _ := e.account(false)
	b, _ := e.account(false)
	e.role("vorstand", a, b)
	n := note(Recipient{Role: "vorstand"}, "termin-42")
	e.send(n)
	e.now = e.now.Add(KeyTTL - time.Second)
	e.send(n)
	if e.count(a) != 1 || e.count(b) != 1 {
		t.Fatalf("after repeat: %d %d", e.count(a), e.count(b))
	}
	// Another source may use the same key.
	other := n
	other.Source = "core.other"
	e.send(other)
	if e.count(a) != 2 {
		t.Fatalf("other source: %d", e.count(a))
	}
	e.now = e.now.Add(time.Second)
	e.send(n)
	if e.count(a) != 3 || e.count(b) != 3 {
		t.Fatalf("after 7 days: %d %d, want new rows", e.count(a), e.count(b))
	}
}

// A send that reaches nobody does not remember its key (review-security-1,
// finding 1): no row in notification_keys, and the same key delivers later
// once there is a recipient.
func TestNoRecipientNoKey(t *testing.T) {
	e := newEnv(t)
	locked, lockedMember := e.account(true)
	e.lock(locked)
	muted, _ := e.account(false)
	e.mute(muted, "core.test", "*")
	for _, to := range []Recipient{
		{Role: "gibt-es-nicht"},
		{MemberID: e.member()},
		{MemberID: lockedMember},
		{AccountID: locked},
		{AccountID: muted},
		{AccountID: "00000000-0000-4000-8000-999999999999"},
	} {
		e.send(note(to, "spaeter"))
	}
	if e.count("") != 0 || e.keys() != 0 {
		t.Fatalf("send without recipients stored %d rows and %d keys", e.count(""), e.keys())
	}
	// An expired key that is reused when its recipient reaches nobody any
	// more goes as well.
	a, _ := e.account(false)
	e.role("vorstand", a)
	e.send(note(Recipient{Role: "vorstand"}, "alt"))
	e.now = e.now.Add(KeyTTL)
	e.exec(`DELETE FROM role_assignments WHERE role_id = 'vorstand'`)
	e.send(note(Recipient{Role: "vorstand"}, "alt"))
	if e.keys() != 0 {
		t.Fatalf("%d keys after a reused key reached nobody", e.keys())
	}
	e.role("leer", a)
	e.send(note(Recipient{Role: "leer"}, "spaeter"))
	if e.count(a) != 2 || e.keys() != 1 {
		t.Fatalf("later send with the same key: %d rows, %d keys", e.count(a), e.keys())
	}
}

// A key counts per recipient: whether a first send with key K reached
// anybody changes nothing for a send with K to another recipient, and the
// same key to the same recipient still stores nothing for 7 days.
func TestKeyPerRecipient(t *testing.T) {
	e := newEnv(t)
	a, memberA := e.account(true)
	b, _ := e.account(false)
	e.role("vorstand", a)
	for _, first := range []Recipient{
		{AccountID: "00000000-0000-4000-8000-999999999999"},
		{Role: "vorstand"},
	} {
		key := "termin-" + first.Role
		e.send(note(first, key))
		before := e.count(b)
		e.send(note(Recipient{AccountID: b}, key))
		if e.count(b) != before+1 {
			t.Fatalf("after a first send to %+v: %d rows for b, want %d", first, e.count(b), before+1)
		}
	}
	// The member and its account are two recipients, each once.
	for range 2 {
		e.send(note(Recipient{MemberID: memberA}, "termin-vorstand"))
		e.send(note(Recipient{AccountID: a}, "termin-vorstand"))
	}
	if e.count(a) != 3 {
		t.Fatalf("%d rows for a, want 3 (role, member, account)", e.count(a))
	}
}

// notification_keys holds a hex SHA-256 per source, key and recipient:
// neither the key nor an account, member or role in clear text.
func TestStoredKeyIsHash(t *testing.T) {
	e := newEnv(t)
	a, memberA := e.account(true)
	e.role("kasse-vorstand", a)
	for _, to := range []Recipient{{AccountID: a}, {MemberID: memberA}, {Role: "kasse-vorstand"}} {
		e.send(note(to, "invite-expiring-42"))
	}
	rows, err := e.st.DB().Query(`SELECT key FROM notification_keys`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		if len(k) != 64 || strings.Trim(k, "0123456789abcdef") != "" {
			t.Errorf("stored key %q is not 64 hex characters", k)
		}
		for _, clear := range []string{"invite-expiring-42", a, memberA, "kasse-vorstand"} {
			if strings.Contains(k, clear) {
				t.Errorf("stored key %q contains %q", k, clear)
			}
		}
		seen[k] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 3 || !seen[StoredKey("invite-expiring-42", Recipient{Role: "kasse-vorstand"})] {
		t.Fatalf("stored keys %v", seen)
	}
	// The kind of recipient counts: a role and an account of the same name
	// are two recipients.
	if StoredKey("k", Recipient{Role: a}) == StoredKey("k", Recipient{AccountID: a}) {
		t.Fatal("role and account share a stored key")
	}
	// The log names source, kind and count only.
	logs := e.logs.String()
	for _, clear := range []string{"invite-expiring-42", a, memberA, "kasse-vorstand", StoredKey("invite-expiring-42", Recipient{AccountID: a})} {
		if strings.Contains(logs, clear) {
			t.Errorf("logs contain %q:\n%s", clear, logs)
		}
	}
	if !strings.Contains(logs, "source=core.test kind=hint count=1") {
		t.Errorf("logs without source, kind and count:\n%s", logs)
	}
}

// Acceptance 8: muting a source or a kind stops new rows for that account;
// other accounts keep getting them.
func TestMutes(t *testing.T) {
	e := newEnv(t)
	all, _ := e.account(false)
	kind, _ := e.account(false)
	other, _ := e.account(false)
	e.role("alle", all, kind, other)
	e.mute(all, "core.test", "*")
	e.mute(kind, "core.test", "hint")
	e.mute(other, "core.else", "*")
	e.send(note(Recipient{Role: "alle"}, "1"))
	if e.count(all) != 0 || e.count(kind) != 0 || e.count(other) != 1 {
		t.Fatalf("rows: %d %d %d", e.count(all), e.count(kind), e.count(other))
	}
	n := note(Recipient{Role: "alle"}, "2")
	n.Kind = "other"
	e.send(n)
	if e.count(all) != 0 || e.count(kind) != 1 || e.count(other) != 2 {
		t.Fatalf("rows for another kind: %d %d %d", e.count(all), e.count(kind), e.count(other))
	}
}

func TestTooManyRecipients(t *testing.T) {
	e := newEnv(t)
	e.exec(`INSERT INTO roles (id, name, created_at, updated_at) VALUES ('alle', 'Alle', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	insert := func(from, to int) {
		tx, err := e.st.DB().Begin()
		if err != nil {
			t.Fatal(err)
		}
		for i := from; i < to; i++ {
			id := fmt.Sprintf("10000000-0000-4000-8000-%012d", i)
			if _, err := tx.Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'A', '2026-01-01T00:00:00Z')`, id); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'alle', '2026-01-01T00:00:00Z')`, id); err != nil {
				t.Fatal(err)
			}
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	insert(0, MaxRecipients)
	e.send(note(Recipient{Role: "alle"}, "a"))
	if e.count("") != MaxRecipients {
		t.Fatalf("%d rows, want %d", e.count(""), MaxRecipients)
	}
	insert(MaxRecipients, MaxRecipients+1)
	if err := e.s.Send(context.Background(), note(Recipient{Role: "alle"}, "b")); !errors.Is(err, ErrTooManyRecipients) {
		t.Fatalf("err = %v", err)
	}
	if e.count("") != MaxRecipients || e.keys() != 1 {
		t.Fatalf("refused send stored %d rows, %d keys", e.count("")-MaxRecipients, e.keys())
	}
}

// Every account keeps at most MaxPerAccount notifications; the oldest go.
func TestLimitPerAccount(t *testing.T) {
	e := newEnv(t)
	a, _ := e.account(false)
	for i := range MaxPerAccount + 2 {
		n := note(Recipient{AccountID: a}, fmt.Sprint(i))
		n.Title = map[string]string{"de": fmt.Sprint("n", i)}
		e.send(n)
	}
	if e.count(a) != MaxPerAccount {
		t.Fatalf("%d rows, want %d", e.count(a), MaxPerAccount)
	}
	var oldest string
	if err := e.st.DB().QueryRow(`SELECT json_extract(title, '$.de') FROM notifications ORDER BY seq LIMIT 1`).Scan(&oldest); err != nil || oldest != "n2" {
		t.Fatalf("oldest left = %q (%v), want n2", oldest, err)
	}
}

// Acceptance 9: the purge deletes notifications older than 90 days, keys
// older than 7 days and the oldest beyond 500 per account.
func TestPurge(t *testing.T) {
	e := newEnv(t)
	a, _ := e.account(false)
	b, _ := e.account(false)
	start := e.now
	e.send(note(Recipient{AccountID: a}, "old"))
	e.now = start.Add(Retention - KeyTTL)
	e.send(note(Recipient{AccountID: a}, "kept"))
	// More than 500 rows for b, written past the limit of Send (as if the
	// limit had been different).
	for i := range MaxPerAccount + 3 {
		e.exec(`INSERT INTO notifications (id, account_id, source, kind, importance, title, url, created_at)
			VALUES (?, ?, 'core.test', 'hint', 'normal', '{"de":"x"}', '', ?)`, fmt.Sprintf("20000000-0000-4000-8000-%012d", i), b, formatTime(e.now))
	}
	e.now = start.Add(Retention + time.Second)
	n, err := e.s.Purge(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if e.count(a) != 1 || e.count(b) != MaxPerAccount {
		t.Fatalf("after purge: a %d, b %d", e.count(a), e.count(b))
	}
	if e.keys() != 0 {
		t.Fatalf("keys left: %d", e.keys())
	}
	if n != 1+2+3 {
		t.Fatalf("purge removed %d rows, want 6", n)
	}
	var first string
	if err := e.st.DB().QueryRow(`SELECT id FROM notifications WHERE account_id = ? ORDER BY seq LIMIT 1`, b).Scan(&first); err != nil || first != fmt.Sprintf("20000000-0000-4000-8000-%012d", 3) {
		t.Fatalf("oldest of b = %s (%v)", first, err)
	}
	// A key exactly 7 days old goes as well, a younger one stays.
	e.send(note(Recipient{AccountID: a}, "fresh"))
	e.now = e.now.Add(KeyTTL - time.Second)
	if _, err := e.s.Purge(context.Background()); err != nil || e.keys() != 1 {
		t.Fatalf("young key: %d (%v)", e.keys(), err)
	}
	e.now = e.now.Add(time.Second)
	if _, err := e.s.Purge(context.Background()); err != nil || e.keys() != 0 {
		t.Fatalf("7 day old key: %d (%v)", e.keys(), err)
	}
}

func TestListAndRead(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	a, _ := e.account(false)
	b, _ := e.account(false)
	for i := range 5 {
		n := note(Recipient{AccountID: a}, fmt.Sprint(i))
		n.Title = map[string]string{"de": fmt.Sprint("n", i)}
		e.send(n)
		e.now = e.now.Add(time.Minute)
	}
	e.send(note(Recipient{AccountID: b}, "b"))
	titles := func(items []Item) string {
		var out []string
		for _, it := range items {
			out = append(out, it.Title["de"])
		}
		return strings.Join(out, ",")
	}
	page, more, err := e.s.List(ctx, a, "", 2)
	if err != nil || titles(page) != "n4,n3" || !more {
		t.Fatalf("page 1: %s %v %v", titles(page), more, err)
	}
	page, more, err = e.s.List(ctx, a, page[1].ID, 2)
	if err != nil || titles(page) != "n2,n1" || !more {
		t.Fatalf("page 2: %s %v %v", titles(page), more, err)
	}
	page, more, err = e.s.List(ctx, a, page[1].ID, 2)
	if err != nil || titles(page) != "n0" || more {
		t.Fatalf("page 3: %s %v %v", titles(page), more, err)
	}
	bItems, _, _ := e.s.List(ctx, b, "", 10)
	if _, _, err := e.s.List(ctx, a, bItems[0].ID, 2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign cursor: %v", err)
	}

	if err := e.s.MarkRead(ctx, a, bItems[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign read: %v", err)
	}
	if err := e.s.MarkRead(ctx, a, "gibt-es-nicht"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown read: %v", err)
	}
	first, _, _ := e.s.List(ctx, a, "", 1)
	if err := e.s.MarkRead(ctx, a, first[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := e.s.MarkRead(ctx, a, first[0].ID); err != nil {
		t.Fatalf("second read: %v", err)
	}
	if n, _ := e.s.UnreadCount(ctx, a); n != 4 {
		t.Fatalf("unread = %d", n)
	}
	if u, _ := e.s.Unread(ctx, a, 2); titles(u) != "n3,n2" {
		t.Fatalf("newest unread = %s", titles(u))
	}
	if err := e.s.MarkAllRead(ctx, a); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.s.UnreadCount(ctx, a); n != 0 {
		t.Fatalf("unread after read-all = %d", n)
	}
	if n, _ := e.s.UnreadCount(ctx, b); n != 1 {
		t.Fatalf("read-all touched b: unread %d", n)
	}
}

// Deleting an account deletes its notifications and mutes.
func TestAccountCascade(t *testing.T) {
	e := newEnv(t)
	a, _ := e.account(false)
	e.send(note(Recipient{AccountID: a}, "1"))
	e.mute(a, "imkerei", "*")
	e.exec(`DELETE FROM accounts WHERE id = ?`, a)
	var mutes int
	if err := e.st.DB().QueryRow(`SELECT count(*) FROM notification_mutes`).Scan(&mutes); err != nil || e.count("") != 0 || mutes != 0 {
		t.Fatalf("left: %d rows, %d mutes (%v)", e.count(""), mutes, err)
	}
}
