package oidc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/manifest"
)

func TestCheckRedirectURI(t *testing.T) {
	for _, tc := range []struct {
		uri string
		ok  bool
	}{
		{"https://imkerei.verein.example/callback", true},
		{"https://imkerei.verein.example:8443/cb?x=1", true},
		{"http://localhost:3000/cb", true},
		{"http://127.0.0.1:3000/cb", true},
		{"http://[::1]:3000/cb", true},
		{"http://imkerei-k7m2qx9a.localhost:8300/callback", true},
		{"http://IMKEREI.LocalHost:8300/callback", true},
		{"http://.localhost/cb", false},
		{"http://a.b.localhost/cb", true},
		{"http://a..localhost/cb", false},
		{"http://-.localhost/cb", false},
		{"http://a-.localhost/cb", false},
		{"http://a_b.localhost/cb", false},
		{"http://b%C3%BCcher.localhost/cb", false},
		{"http://xn--bcher-kva.localhost/cb", true},
		{"http://" + strings.Repeat("a", 64) + ".localhost/cb", false},
		{"http://evil.localhost.example/cb", false},
		{"http://imkerei.verein.example/cb", false},
		{"http://192.168.1.10/cb", false},
		{"http://localhost.evil.example/cb", false},
		{"https://imkerei.verein.example/cb#frag", false},
		{"https://imkerei.verein.example/cb#", false},
		{"https://user:pw@imkerei.verein.example/cb", false},
		{"/callback", false},
		{"imkerei.verein.example/cb", false},
		{"javascript:alert(1)", false},
		{"ftp://imkerei.verein.example/cb", false},
		{"", false},
		{"https://x.example/" + strings.Repeat("a", maxRedirectURILen), false},
	} {
		t.Run(tc.uri, func(t *testing.T) {
			err := CheckRedirectURI(tc.uri)
			if (err == nil) != tc.ok || (err != nil && !errors.Is(err, ErrInvalidRedirectURI)) {
				t.Fatalf("CheckRedirectURI = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

// set stores only the hash of a new secret, every time; remove takes codes
// and tokens with it.
func TestSetListRemoveClient(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	hash := func() []byte {
		var h []byte
		if err := e.st.DB().QueryRow(`SELECT secret_sha256 FROM oidc_clients WHERE id = 'imkerei'`).Scan(&h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	first := e.secrets["imkerei"]
	if sum := sha256.Sum256([]byte(first)); !bytes.Equal(hash(), sum[:]) || len(first) != 43 {
		t.Fatalf("stored %x for secret %q, want only its SHA-256", hash(), first)
	}
	var stored string
	if err := e.st.DB().QueryRow(`SELECT manifest || redirect_uris FROM oidc_clients WHERE id = 'imkerei'`).Scan(&stored); err != nil || strings.Contains(stored, first) {
		t.Fatalf("secret stored in plain text (%v)", err)
	}

	e.now = e.now.Add(time.Hour)
	e.setClient(testManifest("imkerei", "imkerei.staende.lesen"), imkereiRedirect, "http://localhost:3000/cb", imkereiRedirect)
	if e.secrets["imkerei"] == first {
		t.Fatal("set kept the secret")
	}
	if rec := e.postToken(tokenForm("imkerei", e.code(accMember, "imkerei")), "imkerei", first); rec.Code != 401 {
		t.Fatalf("old secret: %d, want 401", rec.Code)
	}
	clients, err := ListClients(ctx, e.st)
	if err != nil || len(clients) != 2 {
		t.Fatalf("clients = %+v (%v)", clients, err)
	}
	c := clients[0]
	if c.ID != "imkerei" || !slices.Equal(c.RedirectURIs, []string{"http://localhost:3000/cb", imkereiRedirect}) ||
		!c.UpdatedAt.Equal(e.now) || c.CreatedAt.Equal(e.now) || !slices.Equal(c.Manifest.Provides.Rights, []string{"imkerei.staende.lesen"}) {
		t.Fatalf("client = %+v", c)
	}

	e.code(accMember, "imkerei")
	e.exchange(accMember, "imkerei")
	e.exchange(accMember, "kasse")
	// The consent for an import list goes with an entry of its own.
	if _, err := e.st.DB().Exec(`INSERT INTO module_import_consents (module_id, kind, publisher, origin, shown_sha256, granted_at, granted_by)
		VALUES ('imkerei', 'dogs', 'acme', 'publisher', lower(hex(zeroblob(32))), '2026-12-29T08:00:00Z', 'a')`); err != nil {
		t.Fatal(err)
	}
	if err := RemoveClient(ctx, e.st, e.log, cliActor, "imkerei"); err != nil {
		t.Fatal(err)
	}
	if recs, err := e.log.List(ctx, audit.Filter{Action: importgate.ActionRevoked}); err != nil || len(recs) != 1 || recs[0].Target.ID != "imkerei" ||
		!maps.Equal(recs[0].Details, map[string]string{"kind": "dogs", "publisher": "acme", "reason": importgate.ReasonRemoved}) {
		t.Fatalf("revoked %+v (%v)", recs, err)
	}
	var n int
	if err := e.st.DB().QueryRow(`SELECT (SELECT COUNT(*) FROM oidc_codes WHERE client_id = 'imkerei') + (SELECT COUNT(*) FROM oidc_tokens WHERE client_id = 'imkerei')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d codes and tokens left (%v)", n, err)
	}
	if e.count("oidc_tokens") != 1 {
		t.Fatal("the token of the other client went as well")
	}
	if err := RemoveClient(ctx, e.st, e.log, cliActor, "imkerei"); !errors.Is(err, ErrUnknownClient) {
		t.Fatalf("second remove = %v", err)
	}

	for _, action := range []string{ActionClientSet, ActionClientRemove} {
		recs, err := e.log.List(ctx, audit.Filter{Action: action})
		if err != nil || len(recs) == 0 {
			t.Fatalf("%s: %v (%v)", action, recs, err)
		}
		for _, r := range recs {
			if r.Actor != cliActor || r.Target.Type != TargetClient {
				t.Fatalf("%s entry = %+v", action, r)
			}
			for _, v := range r.Details {
				if strings.Contains(v, "http") || strings.Contains(v, first) {
					t.Fatalf("%s details = %v", action, r.Details)
				}
			}
		}
	}
}

func TestSetClientRejects(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for name, uris := range map[string][]string{
		"no redirect URI":       nil,
		"http on a remote host": {"http://imkerei.verein.example/cb"},
		"one bad of two":        {imkereiRedirect, "https://x.example/#f"},
		"too many":              slices.Repeat([]string{imkereiRedirect}, maxRedirectURIs+1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := SetClient(ctx, e.st, e.log, cliActor, testManifest("neu"), uris, e.now); !errors.Is(err, ErrInvalidRedirectURI) {
				t.Fatalf("SetClient = %v", err)
			}
		})
	}
	bad := testManifest("neu", "kasse.buchen") // a right of another module
	if _, err := SetClient(ctx, e.st, e.log, cliActor, bad, []string{imkereiRedirect}, e.now); err == nil {
		t.Fatal("SetClient accepted a manifest with a foreign right")
	}
	twice := testManifest("neu")
	twice.Permissions = []string{manifest.MembersRead, manifest.MembersRead}
	if _, err := SetClient(ctx, e.st, e.log, cliActor, twice, []string{imkereiRedirect}, e.now); err == nil {
		t.Fatal("SetClient accepted a manifest with a permission listed twice")
	}
	if n := e.count("oidc_clients"); n != 2 {
		t.Fatalf("%d clients, want the two of the fixture", n)
	}
}

// A broken stored manifest leaves out only that client, with a warning.
func TestClientManifests(t *testing.T) {
	e := newEnv(t)
	if _, err := e.st.DB().Exec(`UPDATE oidc_clients SET manifest = '{"id":"kasse"}' WHERE id = 'kasse'`); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	ms, err := ClientManifests(context.Background(), e.st, slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil || len(ms) != 1 || ms[0].ID != "imkerei" {
		t.Fatalf("manifests = %v (%v)", ms, err)
	}
	if !strings.Contains(logs.String(), "client=kasse") {
		t.Fatalf("no warning: %s", logs.String())
	}
}

// The ID "core" is reserved: SetClient refuses it, and a client stored
// with it (before the reservation) neither stops the core nor signs in.
func TestReservedCoreClient(t *testing.T) {
	e := newEnv(t)
	if _, err := SetClient(context.Background(), e.st, e.log, cliActor, testManifest("core", "core.members.read"), []string{imkereiRedirect}, e.now); err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("SetClient(core) = %v, want reserved", err)
	}
	if _, err := e.st.DB().Exec(`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
		VALUES ('core', ?, '["https://imkerei.verein.example/cb"]', zeroblob(32), '2026-10-01T08:00:00Z', '2026-10-01T08:00:00Z')`,
		`{"id":"core","version":"2026.10.0","name":{"en":"x"},"image":"x","permissions":[],"provides":{"rights":["core.members.read","core.members.export"]},"resources":{"memory_mb":64,"cpu":0.5}}`); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	ms, err := ClientManifests(context.Background(), e.st, slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil || len(ms) != 2 || slices.ContainsFunc(ms, func(m *manifest.Manifest) bool { return m.ID == "core" }) {
		t.Fatalf("manifests = %v (%v)", ms, err)
	}
	if !strings.Contains(logs.String(), "client=core") {
		t.Fatalf("no warning: %s", logs.String())
	}
	clients, err := ListClients(context.Background(), e.st)
	if err != nil || len(clients) != 3 || clients[0].ID != "core" || clients[0].Manifest != nil {
		t.Fatalf("ListClients = %+v (%v)", clients, err)
	}
	q := authParams("imkerei")
	q.Set("client_id", "core")
	if rec := e.authorize(accMember, q); rec.Code != http.StatusBadRequest || decodeJSON(t, rec.Body)["error"] != "invalid_client" {
		t.Fatalf("authorize as core: %d", rec.Code)
	}
}

// SetClientTx takes the secret of the caller: the core hands it to the
// supervisor before the client is stored. Only a secret NewClientSecret
// could have made is accepted, and the audit entry does not hold it.
func TestSetClientTx(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	secret := NewClientSecret()
	if len(secret) != 43 {
		t.Fatalf("secret %q", secret)
	}
	for _, bad := range []string{"", "short", secret[1:], secret + "x", strings.Repeat("+", 43)} {
		err := e.st.Tx(ctx, func(tx *sql.Tx) error {
			return SetClientTx(ctx, tx, e.log, cliActor, testManifest("neu"), []string{imkereiRedirect}, bad, e.now)
		})
		if err == nil {
			t.Errorf("secret %q accepted", bad)
		}
	}
	if err := e.st.Tx(ctx, func(tx *sql.Tx) error {
		return SetClientTx(ctx, tx, e.log, cliActor, testManifest("neu"), []string{imkereiRedirect}, secret, e.now)
	}); err != nil {
		t.Fatal(err)
	}
	c, err := getClient(ctx, e.st.DB(), "neu")
	if sum := sha256.Sum256([]byte(secret)); err != nil || !bytes.Equal(c.secretHash, sum[:]) {
		t.Fatalf("client: %+v %v", c, err)
	}
	recs, err := e.log.List(ctx, audit.Filter{TargetID: "neu"})
	if err != nil || len(recs) != 1 {
		t.Fatalf("audit: %+v %v", recs, err)
	}
	for _, v := range recs[0].Details {
		if strings.Contains(v, secret) {
			t.Fatal("audit entry holds the secret")
		}
	}
	// RemoveClientWith records its details.
	if err := RemoveClientWith(ctx, e.st, e.log, cliActor, "neu", map[string]string{"requested_by": "a"}); err != nil {
		t.Fatal(err)
	}
	if recs, _ := e.log.List(ctx, audit.Filter{TargetID: "neu", Action: ActionClientRemove}); len(recs) != 1 || recs[0].Details["requested_by"] != "a" {
		t.Fatalf("remove entry: %+v", recs)
	}
}

// oidc.client_set names the granted core permissions: a later set overwrites
// the stored manifest, so the audit log is the record of when a module could
// read the member directory.
func TestClientSetPermissions(t *testing.T) {
	all := slices.Sorted(maps.Keys(manifest.CorePermissions))
	for _, tc := range []struct {
		name  string
		perms []string
		want  []string
	}{
		{"none", nil, nil},
		{"members", []string{manifest.MembersRead}, []string{manifest.MembersRead}},
		{"sorted", []string{manifest.TilesWrite, manifest.MembersRead}, []string{manifest.MembersRead, manifest.TilesWrite}},
		{"all", all, all},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			ctx := context.Background()
			m := testManifest("neu")
			m.Permissions = tc.perms
			if err := e.st.Tx(ctx, func(tx *sql.Tx) error {
				return SetClientTx(ctx, tx, e.log, cliActor, m, []string{imkereiRedirect}, NewClientSecret(), e.now)
			}); err != nil {
				t.Fatal(err)
			}
			recs, err := e.log.List(ctx, audit.Filter{TargetID: "neu", Action: ActionClientSet})
			if err != nil || len(recs) != 1 {
				t.Fatalf("audit: %+v %v", recs, err)
			}
			d := recs[0].Details
			if d["redirect_uris"] != "1" || d["rights"] != "0" {
				t.Fatalf("details = %v", d)
			}
			var got []string
			for i := 1; ; i++ {
				key := "permissions"
				if i > 1 {
					key += "_" + strconv.Itoa(i)
				}
				v, ok := d[key]
				if !ok {
					break
				}
				if i > 1 && v == "" {
					t.Fatalf("%s is empty: %v", key, d)
				}
				if v != "" {
					got = append(got, strings.Split(v, ",")...)
				}
			}
			if _, ok := d["permissions"]; !ok || !slices.Equal(got, tc.want) {
				t.Fatalf("permissions in %v = %q, want %q", d, got, tc.want)
			}
		})
	}
}

// A counter of the top bar belongs to one module (acceptance 2): once A
// provides "chat", B is refused with ErrCounterTaken, in the transaction
// and through SetClient; a new set of A keeps its stored numbers.
func TestSetClientCounterTaken(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	withChat := func(id string) *manifest.Manifest {
		m := testManifest(id)
		m.Permissions = []string{manifest.CountersWrite}
		m.Provides.Counters = []string{"chat"}
		return m
	}
	if _, err := SetClient(ctx, e.st, e.log, cliActor, withChat("chat"), []string{imkereiRedirect}, e.now); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.DB().Exec(`INSERT INTO module_counters (account_id, module_id, counter, unread, updated_at, expires_at)
		VALUES (?, 'chat', 'chat', 3, '2026-10-23T09:00:00Z', '2026-10-30T09:00:00Z')`, accMember); err != nil {
		t.Fatal(err)
	}
	_, err := SetClient(ctx, e.st, e.log, cliActor, withChat("anderer"), []string{imkereiRedirect}, e.now)
	if !errors.Is(err, ErrCounterTaken) || !strings.Contains(err.Error(), `"chat"`) {
		t.Fatalf("second provider: %v", err)
	}
	err = e.st.Tx(ctx, func(tx *sql.Tx) error {
		return SetClientTx(ctx, tx, e.log, cliActor, withChat("anderer"), []string{imkereiRedirect}, NewClientSecret(), e.now)
	})
	if !errors.Is(err, ErrCounterTaken) {
		t.Fatalf("second provider in tx: %v", err)
	}
	if _, err := getClient(ctx, e.st.DB(), "anderer"); !errors.Is(err, ErrUnknownClient) {
		t.Fatalf("refused client stored: %v", err)
	}
	// Without the key the other module registers; A again is an upsert.
	if _, err := SetClient(ctx, e.st, e.log, cliActor, testManifest("anderer"), []string{imkereiRedirect}, e.now); err != nil {
		t.Fatal(err)
	}
	if _, err := SetClient(ctx, e.st, e.log, cliActor, withChat("chat"), []string{imkereiRedirect}, e.now); err != nil {
		t.Fatalf("set of the provider again: %v", err)
	}
	var n int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM module_counters WHERE module_id = 'chat'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows after set again: %d (%v), want 1", n, err)
	}
	// Removing the client takes its numbers along (cascade).
	if err := RemoveClient(ctx, e.st, e.log, cliActor, "chat"); err != nil {
		t.Fatal(err)
	}
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM module_counters`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows after remove: %d (%v), want 0", n, err)
	}
}

// Acceptance 6: SetManifestTx swaps the manifest only; secret and
// redirect URIs stay, oidc.client_set is written. A counter another
// client provides refuses it, and nothing changes.
func TestSetManifestTx(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	updater := audit.Actor{Type: audit.ActorUser, ID: "update-asker"}
	secret := NewClientSecret()
	uris := []string{imkereiRedirect, "https://imkerei.verein.example/other"}
	if err := e.st.Tx(ctx, func(tx *sql.Tx) error {
		return SetClientTx(ctx, tx, e.log, cliActor, testManifest("neu"), uris, secret, e.now)
	}); err != nil {
		t.Fatal(err)
	}
	updated := testManifest("neu")
	updated.Version = "2026.11.0"
	updated.Permissions = []string{manifest.MembersRead}
	later := e.now.Add(time.Hour)
	if err := e.st.Tx(ctx, func(tx *sql.Tx) error {
		return SetManifestTx(ctx, tx, e.log, updater, updated, later)
	}); err != nil {
		t.Fatal(err)
	}
	c, err := getClient(ctx, e.st.DB(), "neu")
	sum := sha256.Sum256([]byte(secret))
	if err != nil || !bytes.Equal(c.secretHash, sum[:]) || !slices.Equal(c.RedirectURIs, slices.Sorted(slices.Values(uris))) {
		t.Fatalf("client: %+v %v", c, err)
	}
	if c.Manifest.Version != "2026.11.0" || !slices.Equal(c.Manifest.Permissions, []string{manifest.MembersRead}) || !c.UpdatedAt.Equal(later) {
		t.Fatalf("manifest %+v, updated %v", c.Manifest, c.UpdatedAt)
	}
	recs, err := e.log.List(ctx, audit.Filter{TargetID: "neu", Action: ActionClientSet})
	if err != nil || len(recs) != 2 {
		t.Fatalf("audit: %+v %v", recs, err)
	}
	want := map[string]string{"redirect_uris": "2", "rights": "0", "permissions": manifest.MembersRead}
	if got := recs[0].Details; !maps.Equal(got, want) || recs[0].Actor != updater {
		t.Fatalf("details %v by %+v, want %v", got, recs[0].Actor, want)
	}

	// Without a client: ErrUnknownClient, nothing stored.
	if err := e.st.Tx(ctx, func(tx *sql.Tx) error {
		return SetManifestTx(ctx, tx, e.log, updater, testManifest("fremd"), later)
	}); !errors.Is(err, ErrUnknownClient) {
		t.Fatalf("unknown client: %v", err)
	}

	// A counter of another client.
	chat := testManifest("chat")
	chat.Permissions = []string{manifest.CountersWrite}
	chat.Provides.Counters = []string{"chat"}
	if _, err := SetClient(ctx, e.st, e.log, cliActor, chat, []string{imkereiRedirect}, e.now); err != nil {
		t.Fatal(err)
	}
	taken := testManifest("neu")
	taken.Version = "2026.12.0"
	taken.Permissions = []string{manifest.CountersWrite}
	taken.Provides.Counters = []string{"chat"}
	err = e.st.Tx(ctx, func(tx *sql.Tx) error { return SetManifestTx(ctx, tx, e.log, updater, taken, later) })
	if !errors.Is(err, ErrCounterTaken) {
		t.Fatalf("counter taken: %v", err)
	}
	if c, err := getClient(ctx, e.st.DB(), "neu"); err != nil || c.Manifest.Version != "2026.11.0" {
		t.Fatalf("changed after refusal: %+v %v", c.Manifest, err)
	}
	if recs, _ := e.log.List(ctx, audit.Filter{TargetID: "neu", Action: ActionClientSet}); len(recs) != 2 {
		t.Fatalf("audit after refusal: %d entries", len(recs))
	}
	// An invalid manifest is refused as well.
	bad := testManifest("neu")
	bad.Version = "x"
	if err := e.st.Tx(ctx, func(tx *sql.Tx) error { return SetManifestTx(ctx, tx, e.log, updater, bad, later) }); err == nil {
		t.Fatal("invalid manifest accepted")
	}
}
