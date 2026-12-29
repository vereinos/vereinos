package importgate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/store"
	"vereinos.org/vereinos/core/internal/store/storetest"
)

var by = audit.Actor{Type: audit.ActorUser, ID: "acc"}

type fakeLog struct {
	err     error
	entries []audit.Entry
}

func (l *fakeLog) AppendTx(_ context.Context, _ *sql.Tx, e audit.Entry) (int64, error) {
	if l.err != nil {
		return 0, l.err
	}
	l.entries = append(l.entries, e)
	return int64(len(l.entries)), nil
}

func label(s string) map[string]string { return map[string]string{"de": s, "en": s} }

func dogs() manifest.ImportKind {
	return manifest.ImportKind{Kind: "dogs", Name: label("Hunde"), Right: "hunde.pflegen", Unique: []string{"chip"}, Fields: []manifest.ImportField{
		{Key: "chip", Name: label("Chip"), Type: manifest.ImportText, Required: true},
		{Key: "holder", Name: label("Halter"), Type: manifest.ImportMember},
	}}
}

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st := storetest.New(t)
	if _, err := st.DB().Exec(`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
		VALUES ('hunde', '{}', '["https://hunde.verein.example/callback"]', zeroblob(32), '2026-12-29T08:00:00Z', '2026-12-29T08:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	return st
}

// Every change of what the text names needs a new consent; what it does
// not name does not.
func TestShownSHA256(t *testing.T) {
	base := ShownSHA256(dogs())
	for _, tc := range []struct {
		name   string
		change func(k *manifest.ImportKind)
		same   bool
	}{
		{"nothing", func(*manifest.ImportKind) {}, true},
		{"order of the fields", func(k *manifest.ImportKind) { k.Fields[0], k.Fields[1] = k.Fields[1], k.Fields[0] }, true},
		{"help texts and column names", func(k *manifest.ImportKind) {
			k.Description, k.Fields[0].Description, k.Fields[1].Headers = label("Hilfe"), label("Hilfe"), []string{"Besitzer"}
		}, true},
		{"required", func(k *manifest.ImportKind) { k.Fields[1].Required = true }, true},
		{"name of the list", func(k *manifest.ImportKind) { k.Name = label("Tiere") }, false},
		{"right", func(k *manifest.ImportKind) { k.Right = "hunde.lesen" }, false},
		{"name of a field", func(k *manifest.ImportKind) { k.Fields[0].Name = label("Nummer") }, false},
		{"translation of a field", func(k *manifest.ImportKind) { k.Fields[0].Name = map[string]string{"de": "Chip", "en": "Tag"} }, false},
		{"type of a field", func(k *manifest.ImportKind) { k.Fields[0].Type = manifest.ImportDate }, false},
		{"key of a field", func(k *manifest.ImportKind) { k.Fields[0].Key = "tag" }, false},
		{"new field", func(k *manifest.ImportKind) {
			k.Fields = append(k.Fields, manifest.ImportField{Key: "born", Name: label("Geboren"), Type: manifest.ImportDate})
		}, false},
	} {
		k := dogs()
		tc.change(&k)
		if got := ShownSHA256(k) == base; got != tc.same {
			t.Errorf("%s: same hash %v, want %v", tc.name, got, tc.same)
		}
	}
}

func TestConsent(t *testing.T) {
	ctx := context.Background()
	st, log, k := newStore(t), &fakeLog{}, dogs()
	from := Source{"acme", "publisher"}
	state := func() string {
		t.Helper()
		s, _, err := Read(ctx, st.DB(), "hunde", k, from)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	allow := func(publisher string) error {
		return st.Tx(ctx, func(tx *sql.Tx) error {
			return AllowTx(ctx, tx, log, by, Consent{Module: "hunde", Kind: "dogs", Publisher: publisher, Origin: "publisher", ShownSHA256: ShownSHA256(k), GrantedAt: "2026-12-29T09:00:00Z", GrantedBy: "acc"})
		})
	}
	if s := state(); s != StateMissing {
		t.Fatalf("without consent %q", s)
	}
	log.err = errors.New("disk full")
	if err := allow("acme"); err == nil || state() != StateMissing {
		t.Fatalf("consent without audit entry: %v, %q", err, state())
	}
	log.err = nil
	for range 2 {
		if err := allow("acme"); err != nil || state() != StateGiven {
			t.Fatalf("allow: %v, %q", err, state())
		}
	}
	if len(log.entries) != 1 || log.entries[0].Action != ActionAllowed || log.entries[0].Details["publisher"] != "acme" || log.entries[0].Details["kind"] != "dogs" {
		t.Fatalf("entries %+v, want one", log.entries)
	}

	// Only the publisher the supervisor confirms now counts.
	for _, from = range []Source{{"other", "publisher"}, {"", "unknown"}, {}} {
		if s := state(); s != StateMissing {
			t.Fatalf("from %+v: %q", from, s)
		}
	}
	from = Source{"acme", "publisher"}

	// While an update is not settled, only one that keeps publisher and
	// list leaves the consent as it is.
	pending := func(publisher string, change func(*manifest.ImportKind)) {
		t.Helper()
		next := dogs()
		change(&next)
		raw, err := json.Marshal(map[string]any{"id": "hunde", "contract": 3, "version": "2026.11.0", "name": label("Hunde"), "image": "ghcr.io/vereinos/vereinos-hunde",
			"ingress": map[string]any{"port": 3000, "path": "/"}, "permissions": []string{}, "database": "sqlite", "egress": false,
			"resources": map[string]any{"memory_mb": 64, "cpu": 0.5},
			"provides":  map[string]any{"rights": []string{"hunde.pflegen"}, "imports": []manifest.ImportKind{next}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.DB().Exec(`DELETE FROM module_update_consents`); err != nil {
			t.Fatal(err)
		}
		if _, err := st.DB().Exec(`INSERT INTO module_update_consents (module_id, version, manifest_sha256, from_version, manifest, changes, account_id, job_id, created_at, publisher)
			VALUES ('hunde', '2026.11.0', lower(hex(zeroblob(32))), '2026.10.0', CAST(? AS BLOB), '', 'acc', '', '2026-12-29T09:00:00Z', ?)`, string(raw), publisher); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, publisher string
		change          func(*manifest.ImportKind)
		want            string
	}{
		{"same", "acme", func(*manifest.ImportKind) {}, StateGiven},
		{"other publisher", "other", func(*manifest.ImportKind) {}, StateChanged},
		{"other list", "acme", func(k *manifest.ImportKind) { k.Name = label("Tiere") }, StateChanged},
		{"list gone", "acme", func(k *manifest.ImportKind) { k.Kind = "cats" }, StateChanged},
	} {
		pending(tc.publisher, tc.change)
		if s := state(); s != tc.want {
			t.Errorf("pending update, %s: %q, want %q", tc.name, s, tc.want)
		}
	}
	if _, err := st.DB().Exec(`DELETE FROM module_update_consents`); err != nil {
		t.Fatal(err)
	}

	k.Fields[0].Name = label("Nummer")
	if s := state(); s != StateChanged {
		t.Fatalf("after a changed field %q", s)
	}
	k = dogs()
	// Another publisher takes the old consent back first.
	if err := allow("other"); err != nil {
		t.Fatal(err)
	}
	from.Publisher = "other"
	if n := len(log.entries); n != 3 || log.entries[1].Action != ActionRevoked || log.entries[1].Details["reason"] != ReasonPublisherChanged || log.entries[2].Details["publisher"] != "other" {
		t.Fatalf("entries %+v", log.entries)
	}
	revoke := func() error {
		return st.Tx(ctx, func(tx *sql.Tx) error {
			return RevokeTx(ctx, tx, log, by, ReasonWithdrawn, `module_id = ?`, "hunde")
		})
	}
	log.err = errors.New("disk full")
	if err := revoke(); err == nil || state() != StateGiven {
		t.Fatalf("revoked without audit entry: %v", err)
	}
	log.err = nil
	if err := revoke(); err != nil || state() != StateMissing {
		t.Fatalf("revoke: %v, %q", err, state())
	}

	if _, err := st.DB().Exec(`DROP TABLE module_import_consents`); err != nil {
		t.Fatal(err)
	}
	if s, _, err := Read(ctx, st.DB(), "hunde", k, from); err == nil || s == StateGiven {
		t.Fatalf("unreadable consent: %q, %v", s, err)
	}
}

// A module installed by hand reports the publisher of the project as well:
// it never takes over the consent for the module of the catalog. The other
// way round the person agreed to less certainty than there is now.
func TestConsentOrigin(t *testing.T) {
	ctx := context.Background()
	k := dogs()
	for _, tc := range []struct{ given, now, want, reason string }{
		{"project", "project", StateGiven, ""},
		{"project", "manual", StateMissing, ReasonOriginChanged},
		{"project", "unknown", StateMissing, ReasonOriginChanged},
		{"project", "", StateMissing, ReasonOriginChanged},
		{"unknown", "manual", StateMissing, ReasonOriginChanged},
		{"manual", "unknown", StateMissing, ReasonOriginChanged},
		{"manual", "manual", StateGiven, ""},
		{"manual", "project", StateGiven, ""},
		{"publisher", "unknown", StateMissing, ReasonOriginChanged},
	} {
		st, log := newStore(t), &fakeLog{}
		allow := func(origin string) {
			t.Helper()
			if err := st.Tx(ctx, func(tx *sql.Tx) error {
				return AllowTx(ctx, tx, log, by, Consent{Module: "hunde", Kind: "dogs", Publisher: "vereinos", Origin: origin, ShownSHA256: ShownSHA256(k), GrantedAt: "2026-12-29T09:00:00Z", GrantedBy: "acc"})
			}); err != nil {
				t.Fatal(err)
			}
		}
		allow(tc.given)
		now := Source{"vereinos", tc.now}
		if s, _, err := Read(ctx, st.DB(), "hunde", k, now); err != nil || s != tc.want {
			t.Errorf("%s, now %q: %q, want %q (%v)", tc.given, tc.now, s, tc.want, err)
		}
		if tc.now == "" {
			continue
		}
		// Agreeing again takes back what does not count first.
		allow(tc.now)
		if s, _, err := Read(ctx, st.DB(), "hunde", k, now); err != nil || s != StateGiven {
			t.Errorf("%s, agreed again as %s: %q (%v)", tc.given, tc.now, s, err)
		}
		if tc.reason == "" {
			if len(log.entries) != 1 {
				t.Errorf("%s, now %s: entries %+v, want one", tc.given, tc.now, log.entries)
			}
		} else if len(log.entries) != 3 || log.entries[1].Action != ActionRevoked || log.entries[1].Details["reason"] != tc.reason {
			t.Errorf("%s, now %s: entries %+v", tc.given, tc.now, log.entries)
		}
	}
}
