package broadcast

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/mail"
)

// AC 1: a department with a sub-department; preview and run leave out the
// member without address, the one who objected and the one who left.
func TestDepartmentRun(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	target := Target{Kind: TargetDepartment, ID: c.top}
	got, err := f.svc.Preview(f.ctx, everyone, access.Scope{}, target, false)
	if err != nil {
		t.Fatal(err)
	}
	if got != (Counts{Recipients: 2, NoAddress: 1, Objected: 1}) {
		t.Fatalf("preview = %+v", got)
	}
	id := f.create(everyone, target)
	if r := f.run(id); r.Status != StatusQueued || r.Recipients != 2 {
		t.Fatalf("queued run = %+v", r)
	}
	f.drain(f.svc)
	r := f.run(id)
	if r.Status != StatusDone || r.Recipients != 2 || r.Sent != 2 || r.Failed != 0 || r.SkippedNoAddress != 1 || r.SkippedObjection != 1 || r.FinishedAt.IsZero() {
		t.Fatalf("run = %+v", r)
	}
	if r.TargetName != "Fußball" {
		t.Fatalf("target name = %q", r.TargetName)
	}
	mails := f.box.mails()
	if len(mails) != 2 {
		t.Fatalf("%d mails", len(mails))
	}
	var to []string
	for _, m := range mails {
		to = append(to, m.msg.To)
		if strings.Contains(m.msg.To, ",") || m.msg.Subject != "Training fällt aus" {
			t.Errorf("mail = %+v", m.msg)
		}
		for _, want := range []string{"heute kein Training.", "als Mitglied von TSV Musterstadt, Fußball.", publicURL + "/abmelden#"} {
			if !strings.Contains(m.msg.Text, want) {
				t.Errorf("text misses %q:\n%s", want, m.msg.Text)
			}
		}
		if !strings.HasPrefix(m.msg.Unsubscribe, publicURL+UnsubscribePath+"/") {
			t.Errorf("unsubscribe = %q", m.msg.Unsubscribe)
		}
	}
	slices.Sort(to)
	if !slices.Equal(to, []string{"anna@example.net", "ben@example.net"}) {
		t.Fatalf("to = %v", to)
	}
	if f.queue(id) != 0 {
		t.Fatal("queue not empty")
	}
}

// AC 2: groups only club-wide; outside the scope, a group and an unknown
// ID are not found.
func TestScope(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	other := f.dept("Tennis", "")
	g, err := f.groups.Create(f.ctx, sender, groups.NewGroup{Name: "Vorstand", Kind: groups.KindManual})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.groups.AddMember(f.ctx, sender, g.ID, c.a); err != nil {
		t.Fatal(err)
	}
	scoped := access.Scope{Departments: []string{c.top, c.sub}}
	for _, tc := range []struct {
		name string
		sc   access.Scope
		t    Target
		want int
		err  error
	}{
		{"own department", scoped, Target{TargetDepartment, c.top}, 2, nil},
		{"sub-department", scoped, Target{TargetDepartment, c.sub}, 1, nil},
		{"other department", scoped, Target{TargetDepartment, other}, 0, ErrNotFound},
		{"group with scope", scoped, Target{TargetGroup, g.ID}, 0, ErrNotFound},
		{"unknown", scoped, Target{TargetDepartment, "00000000-0000-4000-8000-000000000000"}, 0, ErrNotFound},
		{"group club-wide", everyone, Target{TargetGroup, g.ID}, 1, nil},
		{"unknown group club-wide", everyone, Target{TargetGroup, "00000000-0000-4000-8000-000000000000"}, 0, ErrNotFound},
		{"other department club-wide", everyone, Target{TargetDepartment, other}, 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := f.svc.Preview(f.ctx, tc.sc, access.Scope{}, tc.t, false)
			if !errors.Is(err, tc.err) || got.Recipients != tc.want {
				t.Fatalf("preview = %+v, %v", got, err)
			}
			if tc.err != nil {
				if _, err := f.svc.Create(f.ctx, sender, tc.sc, access.Scope{}, NewRun{Target: tc.t, Subject: "s", Text: "t", Lang: "de"}); !errors.Is(err, tc.err) {
					t.Fatalf("create: %v", err)
				}
			}
		})
	}
	depts, grps, err := f.svc.Targets(f.ctx, scoped, access.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if len(depts) != 2 || depts[0].Name != "Fußball" || depts[1].Name != "Fußball / Jugend" || len(grps) != 0 {
		t.Fatalf("targets with scope = %v, %v", depts, grps)
	}
	depts, grps, err = f.svc.Targets(f.ctx, everyone, access.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if len(depts) != 3 || len(grps) != 1 || grps[0].Name != "Vorstand" {
		t.Fatalf("targets club-wide = %v, %v", depts, grps)
	}
	if _, err := f.svc.Create(f.ctx, sender, everyone, access.Scope{}, NewRun{Target: Target{TargetDepartment, other}, Subject: "s", Text: "t", Lang: "de"}); !errors.Is(err, ErrNoRecipients) {
		t.Fatalf("create without recipients: %v", err)
	}
}

// AC 3: objection and address count when each mail goes out.
func TestCheckedAtSend(t *testing.T) {
	t.Run("objection during the run", func(t *testing.T) {
		f := newFixture(t)
		c := f.club()
		id := f.create(everyone, Target{TargetDepartment, c.top})
		// After the first mail both object; only the one still waiting counts.
		f.box.onSend = func(n int) {
			if n == 1 {
				for _, m := range []string{c.a, c.b} {
					if _, err := f.svc.Object(context.Background(), unsubscriber, m, SourceLink); err != nil {
						t.Error(err)
					}
				}
			}
		}
		f.drain(f.svc)
		if r := f.run(id); r.Sent != 1 || r.SkippedObjection != 2 || len(f.box.mails()) != 1 {
			t.Fatalf("run = %+v, %d mails", r, len(f.box.mails()))
		}
	})
	t.Run("field turned off during the run", func(t *testing.T) {
		f := newFixture(t)
		c := f.club()
		id := f.create(everyone, Target{TargetDepartment, c.top})
		f.box.onSend = func(n int) {
			if n == 1 {
				if _, err := f.members.SetFields(context.Background(), sender, []string{}, false, true); err != nil {
					t.Error(err)
				}
			}
		}
		f.drain(f.svc)
		if r := f.run(id); r.Sent != 1 || len(f.box.mails()) != 1 || r.SkippedNoAddress != 2 {
			t.Fatalf("run = %+v, %d mails", r, len(f.box.mails()))
		}
	})
}

// AC 4: at most mail.DefaultPerMinute mails a minute; after a restart a run in
// sending goes on without a second mail to anyone.
func TestPaceAndRestart(t *testing.T) {
	f := newFixture(t)
	top := f.dept("Alle", "")
	const n = 45
	for i := range n {
		m := f.member("M", "m"+string(rune('a'+i/26))+string(rune('a'+i%26))+"@example.net", "")
		f.join(m, top)
	}
	id := f.create(everyone, Target{TargetDepartment, top})
	ctx, cancel := context.WithCancel(f.ctx)
	f.box.onSend = func(k int) {
		if k == 30 {
			cancel()
		}
	}
	done := make(chan struct{})
	go func() { f.svc.Run(ctx); close(done) }()
	<-done
	if r := f.run(id); r.Status != StatusSending {
		t.Fatalf("after the stop: %+v", r)
	}
	// A new service, as after a restart.
	f.box.onSend = nil
	f.drain(f.newService())
	mails := f.box.mails()
	seen := map[string]bool{}
	for i, m := range mails {
		if seen[m.msg.To] {
			t.Errorf("%s got two mails", m.msg.To)
		}
		seen[m.msg.To] = true
		if i >= mail.DefaultPerMinute && m.at.Sub(mails[i-mail.DefaultPerMinute].at) < time.Minute {
			t.Errorf("mails %d to %d within %v", i-mail.DefaultPerMinute, i, m.at.Sub(mails[i-mail.DefaultPerMinute].at))
		}
	}
	if r := f.run(id); r.Status != StatusDone || r.Sent+r.Failed != n || len(seen) != r.Sent {
		t.Fatalf("run = %+v, %d mails", r, len(seen))
	}
}

// AC 5: no mailbox or five failures in a row abort the run, the rest
// counts as failed; cancel empties the queue.
func TestAbortAndCancel(t *testing.T) {
	for _, tc := range []struct {
		name string
		prep func(f *fixture)
		sent int
	}{
		{"not configured", func(f *fixture) { f.box.configured = false }, 0},
		{"auth failed", func(f *fixture) {
			f.box.fail = func(mail.Message) error { return &mail.SendError{Code: mail.CodeAuthFailed} }
		}, 0},
		{"five in a row", func(f *fixture) {
			tries := 0
			f.box.fail = func(mail.Message) error {
				if tries++; tries == 1 {
					return nil
				}
				return &mail.SendError{Code: mail.CodeRecipientRejected}
			}
		}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			top := f.dept("Alle", "")
			for i := range 8 {
				m := f.member("M", "m0"+string(rune('0'+i))+"@example.net", "")
				f.join(m, top)
			}
			id := f.create(everyone, Target{TargetDepartment, top})
			tc.prep(f)
			f.drain(f.svc)
			r := f.run(id)
			if r.Status != StatusAborted || r.Sent != tc.sent || r.Sent+r.Failed != 8 || f.queue(id) != 0 {
				t.Fatalf("run = %+v, queue %d", r, f.queue(id))
			}
		})
	}
	t.Run("cancel", func(t *testing.T) {
		f := newFixture(t)
		c := f.club()
		id := f.create(everyone, Target{TargetDepartment, c.top})
		if _, err := f.svc.Step(f.ctx); err != nil {
			t.Fatal(err)
		}
		other := audit.Actor{Type: audit.ActorUser, ID: "acc-other"}
		if err := f.svc.Cancel(f.ctx, other, access.Scope{Departments: []string{c.top}}, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("cancel by another with a scope: %v", err)
		}
		if err := f.svc.Cancel(f.ctx, sender, access.Scope{Departments: []string{c.top}}, id); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.Cancel(f.ctx, sender, everyone, id); !errors.Is(err, ErrFinished) {
			t.Fatalf("second cancel: %v", err)
		}
		f.drain(f.svc)
		if r := f.run(id); r.Status != StatusCancelled || f.queue(id) != 0 || len(f.box.mails()) > 1 {
			t.Fatalf("run = %+v, %d mails", r, len(f.box.mails()))
		}
		if es := entries(t, f, ActionCancel); len(es) != 1 || es[0].Target.ID != id {
			t.Fatalf("audit = %+v", es)
		}
	})
}

// AC 6: content is gone once the run ends (CHECK), runs older than a
// year go, and so does the objection of an erased member.
func TestStorage(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	id := f.create(everyone, Target{TargetDepartment, c.top})
	cancelled := f.create(everyone, Target{TargetDepartment, c.sub})
	if err := f.svc.Cancel(f.ctx, sender, everyone, cancelled); err != nil {
		t.Fatal(err)
	}
	f.drain(f.svc)
	for _, run := range []string{id, cancelled} {
		var subject, text string
		if err := f.st.DB().QueryRow(`SELECT subject, text FROM mail_broadcasts WHERE id = ?`, run).Scan(&subject, &text); err != nil {
			t.Fatal(err)
		}
		if subject != "" || text != "" {
			t.Fatalf("content kept: %q %q", subject, text)
		}
	}
	for _, status := range []string{StatusDone, StatusCancelled, StatusAborted} {
		if _, err := f.st.DB().Exec(`UPDATE mail_broadcasts SET status = ?, subject = 'x' WHERE id = ?`, status, id); err == nil {
			t.Fatalf("%s with a subject", status)
		}
	}
	if _, err := f.st.DB().Exec(`UPDATE mail_broadcasts SET status = 'done', finished_at = NULL WHERE id = ?`, id); err == nil {
		t.Fatal("done without finished_at")
	}
	if n, err := f.svc.Purge(f.ctx); err != nil || n != 0 {
		t.Fatalf("purge now = %d, %v", n, err)
	}
	f.clock.advance(Retention + time.Hour)
	if n, err := f.svc.Purge(f.ctx); err != nil || n != 2 {
		t.Fatalf("purge after a year = %d, %v", n, err)
	}
	if _, err := f.st.DB().Exec(`DELETE FROM members WHERE id = ?`, c.objected); err != nil {
		t.Fatal(err)
	}
	if o, err := f.svc.ObjectionOf(f.ctx, c.objected); err != nil || o != nil {
		t.Fatalf("objection after erasure = %v, %v", o, err)
	}
}

// AC 10: limits of recipients, runs per day and waiting runs; input.
func TestLimits(t *testing.T) {
	t.Run("recipients", func(t *testing.T) {
		f := newFixture(t)
		top := f.dept("Alle", "")
		tx, err := f.st.DB().Begin()
		if err != nil {
			t.Fatal(err)
		}
		for i := range MaxRecipients + 1 {
			id := "00000000-0000-4000-8000-" + strings.Repeat("0", 12-len(itoa(i))) + itoa(i)
			if _, err := tx.Exec(`INSERT INTO members (id, given_name, family_name, joined_on, email, created_at, updated_at)
				VALUES (?, 'M', 'M', '2020-01-01', ?, '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, id, "m"+itoa(i)+"@example.net"); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(`INSERT INTO department_memberships (id, member_id, department_id, started_on, created_at, updated_at)
				VALUES (?, ?, ?, '2020-01-01', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, "m-"+itoa(i), id, top); err != nil {
				t.Fatal(err)
			}
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.Create(f.ctx, sender, everyone, access.Scope{}, NewRun{Target: Target{TargetDepartment, top}, Subject: "s", Text: "t", Lang: "de"}); !isLimit(err, LimitRecipients) {
			t.Fatalf("2001 recipients: %v", err)
		}
	})
	t.Run("runs", func(t *testing.T) {
		f := newFixture(t)
		c := f.club()
		target := Target{TargetDepartment, c.top}
		for range MaxQueued {
			f.create(everyone, target)
		}
		if _, err := f.svc.Create(f.ctx, sender, everyone, access.Scope{}, NewRun{Target: target, Subject: "s", Text: "t", Lang: "de"}); !isLimit(err, LimitQueued) {
			t.Fatalf("4th waiting run: %v", err)
		}
		f.drain(f.svc)
		for range MaxPerDay - MaxQueued {
			f.create(everyone, target)
		}
		f.drain(f.svc)
		if _, err := f.svc.Create(f.ctx, sender, everyone, access.Scope{}, NewRun{Target: target, Subject: "s", Text: "t", Lang: "de"}); !isLimit(err, LimitPerDay) {
			t.Fatalf("6th run of the day: %v", err)
		}
		other := audit.Actor{Type: audit.ActorUser, ID: "acc-other"}
		if _, err := f.svc.Create(f.ctx, other, everyone, access.Scope{}, NewRun{Target: target, Subject: "s", Text: "t", Lang: "de"}); err != nil {
			t.Fatalf("run of another account: %v", err)
		}
		f.clock.advance(25 * time.Hour)
		f.drain(f.svc)
		f.create(everyone, target)
	})
	t.Run("input", func(t *testing.T) {
		target := Target{TargetDepartment, "d"}
		for _, tc := range []struct {
			name  string
			in    NewRun
			field string
			code  string
		}{
			{"subject with a line break", NewRun{target, "a\nb", "t", "de", false, ""}, "subject", CodeInvalidChars},
			{"subject too long", NewRun{target, strings.Repeat("ä", MaxSubjectLen+1), "t", "de", false, ""}, "subject", CodeTooLong},
			{"no subject", NewRun{target, " ", "t", "de", false, ""}, "subject", CodeRequired},
			{"text too long", NewRun{target, "s", strings.Repeat("ä", MaxTextLen+1), "de", false, ""}, "text", CodeTooLong},
			{"text with control characters", NewRun{target, "s", "a\x00b", "de", false, ""}, "text", CodeInvalidChars},
			{"language", NewRun{target, "s", "t", "fr", false, ""}, "lang", CodeInvalid},
			{"target kind", NewRun{Target{"member", "x"}, "s", "t", "de", false, ""}, "target", CodeInvalid},
			{"club without mandatory", NewRun{Target{TargetClub, ""}, "s", "t", "de", false, ""}, "target", CodeInvalid},
			{"club with an id", NewRun{Target{TargetClub, "x"}, "s", "t", "de", true, ""}, "target", CodeInvalid},
			{"basis with a line break", NewRun{target, "s", "t", "de", true, "§ 9\nBcc: x"}, "basis", CodeInvalidChars},
			{"basis too long", NewRun{target, "s", "t", "de", true, strings.Repeat("§", MaxBasisLen+1)}, "basis", CodeTooLong},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var verr *ValidationError
				if err := Validate(tc.in); !errors.As(err, &verr) || verr.Fields[tc.field] != tc.code {
					t.Fatalf("err = %v", err)
				}
			})
		}
		ok := NewRun{target, strings.Repeat("ä", MaxSubjectLen), "Zeile 1\r\nZeile 2\n\tEnde " + strings.Repeat("x", MaxTextLen-30), "en", false, ""}
		if err := Validate(ok); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("mailbox", func(t *testing.T) {
		f := newFixture(t)
		c := f.club()
		f.box.configured = false
		if _, err := f.svc.Create(f.ctx, sender, everyone, access.Scope{}, NewRun{Target: Target{TargetDepartment, c.top}, Subject: "s", Text: "t", Lang: "de"}); !errors.Is(err, mail.ErrNotConfigured) {
			t.Fatalf("without mailbox: %v", err)
		}
	})
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for ; i > 0; i /= 10 {
		b = append([]byte{byte('0' + i%10)}, b...)
	}
	return string(b)
}

func entries(t *testing.T, f *fixture, action string) []audit.Record {
	t.Helper()
	rs, err := f.log.List(f.ctx, audit.Filter{Action: action})
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// Objections: once per member, unknown members change nothing.
func TestObject(t *testing.T) {
	f := newFixture(t)
	m := f.member("A", "a@example.net", "")
	for i, want := range []bool{true, false} {
		added, err := f.svc.Object(f.ctx, unsubscriber, m, SourceLink)
		if err != nil || added != want {
			t.Fatalf("call %d: %v, %v", i, added, err)
		}
	}
	if added, err := f.svc.Object(f.ctx, unsubscriber, "00000000-0000-4000-8000-000000000000", SourceLink); err != nil || added {
		t.Fatalf("unknown member: %v, %v", added, err)
	}
	o, err := f.svc.ObjectionOf(f.ctx, m)
	if err != nil || o == nil || o.Source != SourceLink {
		t.Fatalf("objection = %+v, %v", o, err)
	}
	if es := entries(t, f, ActionObjection); len(es) != 1 || es[0].Target != (audit.Target{Type: "member", ID: m}) || es[0].Details["source"] != SourceLink {
		t.Fatalf("audit = %+v", es)
	}
}

func TestLimiterFull(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	for _, tc := range []struct {
		name     string
		openFull bool
		want     bool
	}{
		{"closed", false, false},
		{"open", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLimiter(1, clock, tc.openFull)
			l.maxKeys = 1
			if ok, _ := l.allow("a"); !ok {
				t.Fatal("first key refused")
			}
			if ok, _ := l.allow("b"); ok != tc.want {
				t.Fatalf("new key when full = %v, want %v", ok, tc.want)
			}
			if ok, _ := l.allow("a"); ok {
				t.Fatal("known key over its limit passed")
			}
		})
	}
}

// Skipped members do not wait for the pace; an objection that comes in
// during the wait still counts.
func TestPaceSkipsAndRechecks(t *testing.T) {
	setup := func(t *testing.T) (*fixture, string, []string) {
		f := newFixture(t)
		top := f.dept("Alle", "")
		var mailed []string
		for i := range 12 {
			email := ""
			if i < 2 {
				email = "m" + string(rune('a'+i)) + "@example.net"
			}
			m := f.member("M", email, "")
			f.join(m, top)
			switch {
			case i < 2:
				mailed = append(mailed, m)
			case i%2 == 0:
				f.object(m)
			}
		}
		return f, f.create(everyone, Target{TargetDepartment, top}), mailed
	}
	t.Run("no wait for skipped", func(t *testing.T) {
		f, id, _ := setup(t)
		start := f.clock.now()
		f.drain(f.svc)
		// After a start the first mail waits a full gap, too.
		if d := f.clock.now().Sub(start); d != 2*gap {
			t.Fatalf("waited %v for 2 mails, want %v", d, 2*gap)
		}
		if r := f.run(id); r.Sent != 2 || r.SkippedObjection != 5 || r.SkippedNoAddress != 5 {
			t.Fatalf("run = %+v", r)
		}
	})
	t.Run("objection during the wait", func(t *testing.T) {
		f, id, mailed := setup(t)
		f.svc.sleep = func(ctx context.Context, d time.Duration) error {
			if len(f.box.mails()) == 1 {
				for _, m := range mailed {
					f.object(m)
				}
			}
			return f.clock.sleep(ctx, d)
		}
		f.drain(f.svc)
		if r := f.run(id); r.Sent != 1 || r.SkippedObjection != 6 || len(f.box.mails()) != 1 {
			t.Fatalf("run = %+v, %d mails", r, len(f.box.mails()))
		}
	})
}

func isLimit(err error, limit string) bool {
	var rerr *RateLimitError
	return errors.Is(err, ErrRateLimited) && errors.As(err, &rerr) && rerr.Limit == limit
}
