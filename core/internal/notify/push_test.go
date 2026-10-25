package notify

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

// fakePush records what notify hands on; fail makes Enqueue fail.
type fakePush struct {
	enqueued []string
	wakes    int
	fail     bool
}

func (p *fakePush) Enqueue(ctx context.Context, tx *sql.Tx, accountID string, seq int64, importance string) error {
	if p.fail {
		return errors.New("boom")
	}
	// The row is visible in the same transaction.
	var acc string
	if err := tx.QueryRowContext(ctx, `SELECT account_id FROM notifications WHERE seq = ?`, seq).Scan(&acc); err != nil {
		return err
	}
	if acc != accountID {
		return errors.New("seq of another account")
	}
	p.enqueued = append(p.enqueued, accountID+"/"+importance)
	return nil
}

func (p *fakePush) Wake() { p.wakes++ }

func TestDeliverHandsOnToPush(t *testing.T) {
	e := newEnv(t)
	p := &fakePush{}
	e.s.push = p
	a, _ := e.account(false)
	b, _ := e.account(false)
	muted, _ := e.account(false)
	e.role("vorstand", a, b, muted)
	e.mute(muted, "core.test", "*")
	n := note(Recipient{Role: "vorstand"}, "k1")
	n.Importance = High
	e.send(n)
	if len(p.enqueued) != 2 || p.enqueued[0] != a+"/high" || p.enqueued[1] != b+"/high" || p.wakes != 1 {
		t.Fatalf("enqueued %v, wakes %d", p.enqueued, p.wakes)
	}
	// A repeated key stores nothing and wakes nobody.
	e.send(n)
	if len(p.enqueued) != 2 || p.wakes != 1 {
		t.Fatalf("duplicate: enqueued %v, wakes %d", p.enqueued, p.wakes)
	}
	// Nobody reached: no wake.
	e.send(note(Recipient{AccountID: muted}, "k2"))
	if p.wakes != 1 {
		t.Fatalf("wakes %d", p.wakes)
	}
	// low goes to Push as well; push decides not to send it.
	low := note(Recipient{AccountID: a}, "k3")
	low.Importance = Low
	e.send(low)
	if p.enqueued[len(p.enqueued)-1] != a+"/low" {
		t.Fatalf("enqueued %v", p.enqueued)
	}
}

// A failing Enqueue rolls the notification back: both or neither.
func TestDeliverRollsBackWhenPushFails(t *testing.T) {
	e := newEnv(t)
	e.s.push = &fakePush{fail: true}
	a, _ := e.account(false)
	if err := e.s.Send(context.Background(), note(Recipient{AccountID: a}, "k1")); err == nil {
		t.Fatal("no error")
	}
	if e.count("") != 0 || e.keys() != 0 {
		t.Fatalf("stored %d notifications, %d keys", e.count(""), e.keys())
	}
}
