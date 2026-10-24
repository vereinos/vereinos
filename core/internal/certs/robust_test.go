package certs

import (
	"context"
	"strings"
	"testing"
	"time"
)

// failWrites makes every write of kind ("INSERT" or "UPDATE") to table
// fail, like a full disk; the returned func lifts it.
func (f *fixture) failWrites(kind, table string) func() {
	f.t.Helper()
	name := "fail_" + strings.ToLower(kind) + "_" + table
	if _, err := f.st.DB().Exec(`CREATE TRIGGER ` + name + ` BEFORE ` + kind + ` ON ` + table + ` BEGIN SELECT RAISE(ABORT, 'disk full'); END`); err != nil {
		f.t.Fatal(err)
	}
	return func() {
		if _, err := f.st.DB().Exec(`DROP TRIGGER ` + name); err != nil {
			f.t.Fatal(err)
		}
	}
}

// The CA issued, but core.db cannot keep the certificate: the host waits
// at least an hour, the certificate is served from memory, and nothing is
// ordered again while it is valid.
func TestCertNotStoredAfterIssue(t *testing.T) {
	f := newFixture(t, fixtureOpts{noStaging: true})
	lift := f.failWrites("INSERT", "tls_certs")
	f.tick()
	s := f.status(coreHost)
	if f.prod.Issued() != 1 || s.Reason != ReasonStoreFailed || s.State != statePending || s.NextAttempt.Before(f.clock.Now().Add(time.Hour)) {
		t.Fatalf("after the failed store: %+v, %d issued", s, f.prod.Issued())
	}
	handshake(t, f, coreHost)
	for range 3 {
		f.clock.Add(time.Minute)
		f.tick()
	}
	f.clock.Add(time.Hour)
	f.tick()
	if f.prod.Orders() != 1 {
		t.Fatalf("ordered again: %d orders", f.prod.Orders())
	}
	if s := f.status(coreHost); s.State != stateValid || s.Reason != ReasonOK {
		t.Fatalf("row did not catch up: %+v", s)
	}
	lift()
}

// The CA registered the account, but core.db cannot keep it: the host
// waits, and the next attempt uses the same account instead of a new one.
func TestAccountNotStoredAfterRegister(t *testing.T) {
	f := newFixture(t, fixtureOpts{noStaging: true})
	f.failWrites("INSERT", "acme_accounts")
	f.tick()
	s := f.status(coreHost)
	if f.prod.Accounts() != 1 || f.prod.Orders() != 0 || s.Reason != ReasonStoreFailed || s.NextAttempt.Before(f.clock.Now().Add(time.Hour)) {
		t.Fatalf("after the failed store: %+v, %d accounts, %d orders", s, f.prod.Accounts(), f.prod.Orders())
	}
	f.clock.Add(time.Minute)
	f.tick()
	if f.prod.Accounts() != 1 || f.prod.Orders() != 0 {
		t.Fatalf("tried again within the hour: %d accounts, %d orders", f.prod.Accounts(), f.prod.Orders())
	}
	f.clock.Add(time.Hour)
	f.tick()
	if s := f.status(coreHost); f.prod.Accounts() != 1 || s.State != stateValid {
		t.Fatalf("after the wait: %+v, %d accounts", s, f.prod.Accounts())
	}
}

// Registering accounts counts in the budget: at most 3 in 3 hours.
func TestAccountBudget(t *testing.T) {
	f := newFixture(t, fixtureOpts{noStaging: true})
	now := f.clock.Now()
	for i := range accountBudget {
		if _, err := f.st.DB().Exec(`INSERT INTO acme_orders (directory_url, kind, at) VALUES (?, 'account', ?)`,
			f.prod.DirectoryURL(), formatTime(now.Add(-time.Duration(i+1)*time.Minute))); err != nil {
			t.Fatal(err)
		}
	}
	f.tick()
	s := f.status(coreHost)
	if s.Reason != ReasonBudget || f.prod.Accounts() != 0 {
		t.Fatalf("status = %+v, %d accounts", s, f.prod.Accounts())
	}
	if want := now.Add(-time.Duration(accountBudget) * time.Minute).Add(accountBudgetWindow + time.Second); !s.NextAttempt.Equal(want) {
		t.Fatalf("next attempt %v, want %v", s.NextAttempt, want)
	}
	f.clock.Add(accountBudgetWindow)
	f.tick()
	if s := f.status(coreHost); f.prod.Accounts() != 1 || s.State != stateValid {
		t.Fatalf("after the window: %+v, %d accounts", s, f.prod.Accounts())
	}
}

// If the row of a host cannot be saved after a failure at the CA, the
// host is held in memory instead of being tried every minute.
func TestHoldWhenRowNotSaved(t *testing.T) {
	f := newFixture(t, fixtureOpts{noStaging: true})
	f.prod.SetFailValidation(true)
	lift := f.failWrites("UPDATE", "tls_hosts")
	f.tick()
	if f.prod.Orders() != 1 || !strings.Contains(f.logs.String(), "tls: attempts failed") {
		t.Fatalf("%d orders; logs:\n%s", f.prod.Orders(), f.logs.String())
	}
	for range 59 {
		f.clock.Add(time.Minute)
		f.tick()
	}
	if f.prod.Orders() != 1 {
		t.Fatalf("tried again within the hour: %d orders", f.prod.Orders())
	}
	lift()
	f.clock.Add(time.Minute)
	f.tick()
	if s := f.status(coreHost); f.prod.Orders() != 2 || s.Reason != ReasonACMEFailed {
		t.Fatalf("after the hold: %+v, %d orders", s, f.prod.Orders())
	}
}

// After the first Sync the stored certificates are not decrypted again:
// memory is kept up to date by the manager.
func TestSyncKeepsCertsInMemory(t *testing.T) {
	f := newFixture(t, fixtureOpts{noStaging: true})
	f.tick()
	if _, err := f.st.DB().Exec(`UPDATE tls_certs SET key_enc = X'00'`); err != nil {
		t.Fatal(err)
	}
	if err := f.manager().Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.logs.String(), "does not decrypt") || f.rows("tls_certs", coreHost) != 1 {
		t.Fatalf("stored certificate was read again:\n%s", f.logs.String())
	}
	handshake(t, f, coreHost)
	// A new manager (restart) reads it and finds the damage.
	f.restart(fixtureOpts{noStaging: true})
	f.tick()
	if !strings.Contains(f.logs.String(), "does not decrypt") || f.prod.Issued() != 2 {
		t.Fatalf("restart: %d issued; logs:\n%s", f.prod.Issued(), f.logs.String())
	}
}

// Every reason code a host can show has a hint.
func TestHintsCoverReasons(t *testing.T) {
	for _, r := range []string{ReasonDNSMissing, ReasonDNSOtherHost, ReasonPort80Unreachable, ReasonTimeout,
		ReasonStagingFailed, ReasonACMEFailed, ReasonStoreFailed, ReasonBudget, ReasonNotPublic} {
		if strings.TrimSpace(Hints[r]) == "" {
			t.Errorf("no hint for %s", r)
		}
	}
	if _, ok := Hints[ReasonOK]; ok {
		t.Error("ok needs no hint")
	}
}
