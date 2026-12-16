package broadcast

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// sentTo counts the mails to addr.
func sentTo(f *fixture, addr string) int {
	n := 0
	for _, m := range f.box.mails() {
		if m.msg.To == addr {
			n++
		}
	}
	return n
}

// AC 2: a paused run sends nothing more while another goes on; after
// resume the rest goes out exactly once.
func TestPauseAndResume(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	tennis := f.dept("Tennis", "")
	t1 := f.member("Tara", "tara@example.net", "")
	t2 := f.member("Tom", "tom@example.net", "")
	f.join(t1, tennis)
	f.join(t2, tennis)
	first := f.create(everyone, Target{TargetDepartment, c.top})
	// Runs created in the same second are ordered by their random IDs.
	f.clock.advance(time.Second)
	second := f.create(everyone, Target{TargetDepartment, tennis})

	// One mail of the first run, then pause it.
	if busy, err := f.svc.Step(f.ctx); err != nil || !busy {
		t.Fatalf("step: %v %v", busy, err)
	}
	before := len(f.box.mails())
	if err := f.svc.Pause(f.ctx, sender, everyone, first); err != nil {
		t.Fatal(err)
	}
	if r := f.run(first); r.PausedAt.IsZero() || r.Status != StatusSending {
		t.Fatalf("paused run = %+v", r)
	}
	// Pausing again changes nothing and writes no second entry.
	if err := f.svc.Pause(f.ctx, sender, everyone, first); err != nil {
		t.Fatal(err)
	}
	f.drain(f.svc)
	if sentTo(f, "tara@example.net") != 1 || sentTo(f, "tom@example.net") != 1 || f.run(second).Status != StatusDone {
		t.Fatalf("second run: %+v", f.run(second))
	}
	if got := len(f.box.mails()) - before; got != 2 {
		t.Fatalf("%d mails while paused, want only the 2 of the second run", got)
	}
	if r := f.run(first); r.Status != StatusSending || f.queue(first) == 0 {
		t.Fatalf("paused run moved on: %+v", r)
	}

	if err := f.svc.Resume(f.ctx, sender, everyone, first); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Resume(f.ctx, sender, everyone, first); err != nil {
		t.Fatal(err)
	}
	f.drain(f.svc)
	r := f.run(first)
	if r.Status != StatusDone || !r.PausedAt.IsZero() || r.Sent != 2 {
		t.Fatalf("resumed run = %+v", r)
	}
	for _, addr := range []string{"anna@example.net", "ben@example.net"} {
		if n := sentTo(f, addr); n != 1 {
			t.Fatalf("%s got %d mails", addr, n)
		}
	}
	if len(entries(t, f, ActionPause)) != 1 || len(entries(t, f, ActionResume)) != 1 {
		t.Fatalf("pause %v, resume %v", entries(t, f, ActionPause), entries(t, f, ActionResume))
	}
	if err := f.svc.Pause(f.ctx, sender, everyone, first); !errors.Is(err, ErrFinished) {
		t.Fatalf("pause after the end: %v", err)
	}
	if err := f.svc.Resume(f.ctx, sender, everyone, first); !errors.Is(err, ErrFinished) {
		t.Fatalf("resume after the end: %v", err)
	}
}

// A run paused while the worker waits for the pace sends nothing more.
func TestPauseDuringPaceWait(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	id := f.create(everyone, Target{TargetDepartment, c.top})
	f.svc.sleep = func(ctx context.Context, d time.Duration) error {
		if len(f.box.mails()) == 1 {
			if err := f.svc.Pause(ctx, sender, everyone, id); err != nil {
				return err
			}
		}
		return f.clock.sleep(ctx, d)
	}
	f.drain(f.svc)
	if r := f.run(id); len(f.box.mails()) != 1 || r.Status != StatusSending || f.queue(id) == 0 || r.Sent != 1 {
		t.Fatalf("run = %+v, %d mails, queue %d", r, len(f.box.mails()), f.queue(id))
	}
}

// AC 2: cancel of a paused run deletes the content; after MaxPause the
// purge cancels a paused run as the system.
func TestPausedCancelAndPurge(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	a := f.create(everyone, Target{TargetDepartment, c.top})
	b := f.create(everyone, Target{TargetDepartment, c.top})
	for _, id := range []string{a, b} {
		if err := f.svc.Pause(f.ctx, sender, everyone, id); err != nil {
			t.Fatal(err)
		}
	}
	// Paused runs still count as waiting.
	f.create(everyone, Target{TargetDepartment, c.top})
	if _, err := f.svc.Create(f.ctx, sender, everyone, access.Scope{}, NewRun{Target: Target{TargetDepartment, c.top}, Subject: "s", Text: "t", Lang: "de"}); err == nil {
		t.Fatal("a fourth waiting run")
	}

	if err := f.svc.Cancel(f.ctx, sender, everyone, a); err != nil {
		t.Fatal(err)
	}
	var subject, text string
	var paused bool
	if err := f.st.DB().QueryRow(`SELECT subject, text, paused_at IS NOT NULL FROM mail_broadcasts WHERE id = ?`, a).Scan(&subject, &text, &paused); err != nil {
		t.Fatal(err)
	}
	if subject != "" || text != "" || paused || f.run(a).Status != StatusCancelled || f.queue(a) != 0 {
		t.Fatalf("cancelled paused run: %q %q %v %+v", subject, text, paused, f.run(a))
	}

	f.clock.advance(MaxPause - time.Hour)
	if _, err := f.svc.Purge(f.ctx); err != nil {
		t.Fatal(err)
	}
	if f.run(b).Status != StatusSending && f.run(b).Status != StatusQueued {
		t.Fatalf("purged too early: %+v", f.run(b))
	}
	f.clock.advance(2 * time.Hour)
	if _, err := f.svc.Purge(f.ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.st.DB().QueryRow(`SELECT subject, text FROM mail_broadcasts WHERE id = ?`, b).Scan(&subject, &text); err != nil {
		t.Fatal(err)
	}
	if r := f.run(b); r.Status != StatusCancelled || subject != "" || text != "" || f.queue(b) != 0 {
		t.Fatalf("after 30 days paused: %+v", r)
	}
	es := entries(t, f, ActionCancel)
	if len(es) != 2 || es[0].Actor != (audit.Actor{Type: audit.ActorSystem, ID: "mail.broadcast"}) || es[0].Target.ID != b {
		t.Fatalf("cancel entries %+v", es)
	}
}

// AC 3 over HTTP: 404 for the run of another within a scope, 409 after
// the end, audit entries, paused_at in the list.
func TestHTTPPause(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	scoped := access.Scope{Departments: []string{c.top, c.sub}}
	id := f.create(scoped, Target{TargetDepartment, c.top})
	own, other, admin := f.api(fresh(sender.ID, scoped)), f.api(fresh("acc-other", scoped)), f.api(fresh("acc-admin", everyone))

	for _, action := range []string{"pause", "resume"} {
		if status, body := other.do("POST", Prefix+"/"+id+"/"+action, nil); status != 404 || body["error"] != "not_found" {
			t.Fatalf("%s by another: %d %v", action, status, body)
		}
	}
	if status, _ := own.do("POST", Prefix+"/"+id+"/pause", nil); status != 204 {
		t.Fatalf("pause: %d", status)
	}
	_, body := own.do("GET", Prefix, nil)
	run := body["runs"].([]any)[0].(map[string]any)
	if p, _ := run["paused_at"].(string); !strings.HasPrefix(p, "2026-11-20T") {
		t.Fatalf("paused_at = %v", run["paused_at"])
	}
	if status, _ := admin.do("POST", Prefix+"/"+id+"/resume", nil); status != 204 {
		t.Fatalf("resume club-wide: %d", status)
	}
	_, body = own.do("GET", Prefix, nil)
	if run := body["runs"].([]any)[0].(map[string]any); run["paused_at"] != nil {
		t.Fatalf("paused_at after resume = %v", run["paused_at"])
	}
	if status, _ := own.do("POST", Prefix+"/"+id+"/pause", nil); status != 204 {
		t.Fatalf("pause again: %d", status)
	}
	if status, _ := own.do("POST", Prefix+"/"+id+"/cancel", nil); status != 204 {
		t.Fatalf("cancel paused: %d", status)
	}
	for _, action := range []string{"pause", "resume"} {
		if status, body := own.do("POST", Prefix+"/"+id+"/"+action, nil); status != 409 || body["error"] != "finished" {
			t.Fatalf("%s after the end: %d %v", action, status, body)
		}
	}
	if status, _ := f.api(auth{err: access.Forbidden(access.MailBroadcast)}).do("POST", Prefix+"/"+id+"/pause", nil); status != 403 {
		t.Fatalf("without the right: %d", status)
	}
	p, r := entries(t, f, ActionPause), entries(t, f, ActionResume)
	if len(p) != 2 || len(r) != 1 || p[0].Target != runTarget(id) || r[0].Actor != (audit.Actor{Type: audit.ActorUser, ID: "acc-admin"}) {
		t.Fatalf("pause %+v, resume %+v", p, r)
	}
}
