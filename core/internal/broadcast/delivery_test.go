package broadcast

import (
	"context"
	"errors"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	vmail "github.com/vereinos/vereinos/core/internal/mail"
)

// threeMembers is a department "Alle" with three members with address,
// in the order of their IDs.
func (f *fixture) threeMembers() (dept string, ms []string) {
	f.t.Helper()
	dept = f.dept("Alle", "")
	for i, given := range []string{"Anna", "Ben", "Cleo"} {
		id := "00000000-0000-4000-8000-00000000000" + string(rune('1'+i))
		if _, err := f.st.DB().Exec(`INSERT INTO members (id, given_name, family_name, joined_on, email, created_at, updated_at)
			VALUES (?, ?, 'Muster', '2020-01-01', ?, '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`,
			id, given, strings.ToLower(given)+"@example.net"); err != nil {
			f.t.Fatal(err)
		}
		f.join(id, dept)
		ms = append(ms, id)
	}
	return dept, ms
}

func (f *fixture) queued(run, member string) (attempts int, notBefore string, ok bool) {
	f.t.Helper()
	var nb *string
	err := f.st.DB().QueryRow(`SELECT attempts, not_before FROM mail_broadcast_recipients WHERE broadcast_id = ? AND member_id = ?`, run, member).Scan(&attempts, &nb)
	if err != nil {
		return 0, "", false
	}
	if nb != nil {
		notBefore = *nb
	}
	return attempts, notBefore, true
}

// smtpError is an answer code of the server at RCPT, as mail.deliver
// gives it: 4xx temporary, 421 a failure of the server.
func smtpError(code int) error {
	return &vmail.SendError{Code: vmail.CodeRecipientRejected, Temporary: code >= 400 && code < 500, Server: code == 421}
}

// AC 2: a 451 at the 2nd member puts it back with attempts 1 and
// not_before one minute ahead; it delays only that member (no hold, a
// deviation from the spec, see build.md). Then it gets its mail exactly
// once and counts as sent.
func TestTemporaryFailureRetried(t *testing.T) {
	f := newFixture(t)
	dept, ms := f.threeMembers()
	id := f.create(everyone, Target{TargetDepartment, dept})
	fails := 0
	f.box.fail = func(m vmail.Message) error {
		if m.To == "ben@example.net" && fails == 0 {
			fails++
			return smtpError(451)
		}
		return nil
	}
	for range 2 {
		if _, err := f.svc.Step(f.ctx); err != nil {
			t.Fatal(err)
		}
	}
	failedAt := f.clock.now()
	attempts, nb, ok := f.queued(id, ms[1])
	if !ok || attempts != 1 || nb != failedAt.Add(time.Minute).UTC().Format(time.RFC3339) {
		t.Fatalf("queue after 451: %v %d %q (failed at %v)", ok, attempts, nb, failedAt)
	}
	r := f.run(id)
	if r.Sent != 1 || r.Failed != 0 || r.Status != StatusSending || !r.RetryAt.Equal(failedAt.Add(time.Minute).Truncate(time.Second)) {
		t.Fatalf("run after 451 = %+v", r)
	}
	// No hold: the 3rd member gets the mail after one gap of the pace.
	if _, err := f.svc.Step(f.ctx); err != nil {
		t.Fatal(err)
	}
	mails := f.box.mails()
	if len(mails) != 2 || mails[1].msg.To != "cleo@example.net" || !mails[1].at.Before(failedAt.Add(time.Minute)) {
		t.Fatalf("mails after the 451 = %+v", mails)
	}
	f.drain(f.svc)
	f.clock.advance(time.Minute)
	f.drain(f.svc)
	mails = f.box.mails()
	ben := 0
	for _, m := range mails {
		if m.msg.To == "ben@example.net" {
			ben++
		}
	}
	if r := f.run(id); ben != 1 || len(mails) != 3 || r.Status != StatusDone || r.Sent != 3 || r.Failed != 0 || !r.RetryAt.IsZero() {
		t.Fatalf("run = %+v, %d mails, %d to ben", r, len(mails), ben)
	}
}

// A failure of the server (421, timeout, out of reach) holds all mail, at
// most mail.MaxHold even when the member itself waits an hour.
func TestServerFailureHolds(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"421", smtpError(421)},
		{"unreachable", &vmail.SendError{Code: vmail.CodeUnreachable, Temporary: true, Server: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			dept, ms := f.threeMembers()
			id := f.create(everyone, Target{TargetDepartment, dept})
			// Ben failed three times already; the 4th failure makes him wait 60 min.
			if _, err := f.st.DB().Exec(`UPDATE mail_broadcast_recipients SET attempts = 3 WHERE member_id = ?`, ms[1]); err != nil {
				t.Fatal(err)
			}
			f.box.fail = func(m vmail.Message) error {
				if m.To == "ben@example.net" {
					return tc.err
				}
				return nil
			}
			for range 2 {
				if _, err := f.svc.Step(f.ctx); err != nil {
					t.Fatal(err)
				}
			}
			failedAt := f.clock.now()
			if attempts, nb, _ := f.queued(id, ms[1]); attempts != 4 || nb != failedAt.Add(time.Hour).UTC().Format(time.RFC3339) {
				t.Fatalf("ben: %d %q", attempts, nb)
			}
			if _, err := f.svc.Step(f.ctx); err != nil {
				t.Fatal(err)
			}
			mails := f.box.mails()
			if len(mails) != 2 || mails[1].msg.To != "cleo@example.net" ||
				mails[1].at.Before(failedAt.Add(vmail.MaxHold)) || mails[1].at.After(failedAt.Add(vmail.MaxHold+time.Minute)) {
				t.Fatalf("mails after the hold = %+v (failed at %v)", mails, failedAt)
			}
		})
	}
}

// A member whose mailbox is full (452 at RCPT) holds neither the other
// members nor a mandatory notice.
func TestRecipientFailureHoldsNothing(t *testing.T) {
	f := newFixture(t)
	dept, _ := f.threeMembers()
	start := f.clock.now()
	run := f.create(everyone, Target{TargetDepartment, dept})
	notice, err := f.svc.Create(f.ctx, sender, everyone, access.Scope{}, NewRun{Target: Target{Kind: TargetClub}, Subject: "Einladung", Text: "Hallo", Lang: "de", Mandatory: true})
	if err != nil {
		t.Fatal(err)
	}
	f.box.fail = func(m vmail.Message) error {
		if m.To == "ben@example.net" {
			return smtpError(452)
		}
		return nil
	}
	f.drain(f.svc)
	if n := len(f.box.mails()); n != 4 {
		t.Fatalf("%d mails, want 4", n)
	}
	if f.clock.now().Sub(start) >= time.Minute {
		t.Fatalf("the others waited %v", f.clock.now().Sub(start))
	}
	for _, id := range []string{run, notice} {
		if r := f.run(id); r.Sent != 2 || r.Failed != 0 || r.Status != StatusSending || r.RetryAt.IsZero() {
			t.Fatalf("run = %+v", r)
		}
	}
}

// A stop of the core during a mail tries it again only if it surely ended
// before the end of the data; else the server may have taken it, and the
// member counts as failed as before, without a second mail.
func TestStopDuringSend(t *testing.T) {
	for _, tc := range []struct {
		name          string
		maybeAccepted bool
		again         bool
	}{
		{"before the end of the data", false, true},
		{"after the end of the data", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			dept, ms := f.threeMembers()
			id := f.create(everyone, Target{TargetDepartment, dept})
			ctx, cancel := context.WithCancel(f.ctx)
			defer cancel()
			f.box.fail = func(vmail.Message) error {
				cancel()
				return &vmail.SendError{Code: vmail.CodeTimeout, Temporary: true, Server: true, MaybeAccepted: tc.maybeAccepted}
			}
			if _, err := f.svc.Step(ctx); err != nil {
				t.Fatal(err)
			}
			_, _, queued := f.queued(id, ms[0])
			if r := f.run(id); queued != tc.again || (r.Failed == 1) == tc.again {
				t.Fatalf("queued %v, run = %+v", queued, r)
			}
		})
	}
}

// AC 2: five temporary failures count as failed; a 550 at once, without
// another try; temporary failures do not abort the run.
func TestFinalFailures(t *testing.T) {
	t.Run("five temporary", func(t *testing.T) {
		f := newFixture(t)
		dept, _ := f.threeMembers()
		id := f.create(everyone, Target{TargetDepartment, dept})
		tries := 0
		f.box.fail = func(m vmail.Message) error {
			if m.To == "ben@example.net" {
				tries++
				return smtpError(421)
			}
			return nil
		}
		for range 20 {
			f.drain(f.svc)
			if f.run(id).Status != StatusSending {
				break
			}
			f.clock.advance(5 * time.Hour)
		}
		if r := f.run(id); tries != vmail.MaxAttempts || r.Status != StatusDone || r.Sent != 2 || r.Failed != 1 {
			t.Fatalf("run = %+v after %d tries", r, tries)
		}
	})
	t.Run("550", func(t *testing.T) {
		f := newFixture(t)
		dept, ms := f.threeMembers()
		id := f.create(everyone, Target{TargetDepartment, dept})
		tries := 0
		f.box.fail = func(m vmail.Message) error {
			if m.To == "ben@example.net" {
				tries++
				return smtpError(550)
			}
			return nil
		}
		f.drain(f.svc)
		if _, _, ok := f.queued(id, ms[1]); ok || tries != 1 {
			t.Fatalf("550 queued again or tried %d times", tries)
		}
		if r := f.run(id); r.Status != StatusDone || r.Sent != 2 || r.Failed != 1 {
			t.Fatalf("run = %+v", r)
		}
	})
	t.Run("server down for a while does not abort", func(t *testing.T) {
		f := newFixture(t)
		dept, _ := f.threeMembers()
		id := f.create(everyone, Target{TargetDepartment, dept})
		up := f.clock.now().Add(20 * time.Minute)
		tries := 0
		f.box.fail = func(vmail.Message) error {
			tries++
			if f.clock.now().Before(up) {
				return &vmail.SendError{Code: vmail.CodeUnreachable, Temporary: true, Server: true}
			}
			return nil
		}
		for range 60 {
			f.drain(f.svc)
			f.clock.advance(time.Minute)
		}
		if r := f.run(id); r.Status != StatusDone || r.Sent != 3 || r.Failed != 0 || tries <= 3 {
			t.Fatalf("run = %+v after %d tries", r, tries)
		}
	})
}

// AC 2: a restart between taking a member from the queue and its mail
// sends nothing to it a second time; it counts as failed.
func TestRestartBetweenTakeAndSend(t *testing.T) {
	f := newFixture(t)
	dept, ms := f.threeMembers()
	id := f.create(everyone, Target{TargetDepartment, dept})
	if _, err := f.st.DB().Exec(`UPDATE mail_broadcasts SET status = 'sending' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	// The worker took Anna and stopped before her mail went out.
	if taken, _, err := f.svc.take(f.ctx, id, ms[0], "failed"); err != nil || !taken {
		t.Fatalf("take: %v %v", taken, err)
	}
	f.drain(f.newService())
	for _, m := range f.box.mails() {
		if m.msg.To == "anna@example.net" {
			t.Fatal("anna got a mail after the restart")
		}
	}
	if r := f.run(id); r.Sent != 2 || r.Failed != 1 || r.Status != StatusDone {
		t.Fatalf("run = %+v", r)
	}
}

// A run cancelled while a member waits empties the queue, and a member
// erased while it waits is gone from it.
func TestRetryAfterCancel(t *testing.T) {
	f := newFixture(t)
	dept, ms := f.threeMembers()
	id := f.create(everyone, Target{TargetDepartment, dept})
	f.box.fail = func(m vmail.Message) error {
		if m.To == "anna@example.net" {
			return smtpError(450)
		}
		return nil
	}
	if _, err := f.svc.Step(f.ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := f.queued(id, ms[0]); !ok {
		t.Fatal("anna not back in the queue")
	}
	if _, err := f.st.DB().Exec(`DELETE FROM members WHERE id = ?`, ms[0]); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Cancel(f.ctx, sender, everyone, id); err != nil {
		t.Fatal(err)
	}
	if f.queue(id) != 0 {
		t.Fatal("queue not empty")
	}
}

// AC 5: a mandatory notice to the club reaches the member who objected,
// without unsubscribe link; with a scope it is refused, and the club
// without mandatory is invalid.
func TestMandatory(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	club := Target{Kind: TargetClub}
	got, err := f.svc.Preview(f.ctx, everyone, access.Scope{}, club, true)
	// Anna, Ben and Dora (objection) with address, Carl without; Emil left.
	if err != nil || got != (Counts{Recipients: 3, NoAddress: 1, Objected: 1}) {
		t.Fatalf("preview = %+v, %v", got, err)
	}
	if _, err := f.svc.Preview(f.ctx, everyone, access.Scope{}, club, false); !isInvalid(err, "target") {
		t.Fatalf("club without mandatory: %v", err)
	}
	scoped := access.Scope{Departments: []string{c.top, c.sub}}
	if _, err := f.svc.Preview(f.ctx, scoped, access.Scope{}, Target{TargetDepartment, c.top}, true); !errors.Is(err, ErrMandatoryScoped) {
		t.Fatalf("scoped preview: %v", err)
	}
	if _, err := f.svc.Create(f.ctx, sender, scoped, access.Scope{}, NewRun{Target: Target{TargetDepartment, c.top}, Subject: "s", Text: "t", Lang: "de", Mandatory: true}); !errors.Is(err, ErrMandatoryScoped) {
		t.Fatalf("scoped create: %v", err)
	}
	id, err := f.svc.Create(f.ctx, sender, everyone, access.Scope{}, NewRun{Target: club, Subject: "Einladung zur Mitgliederversammlung", Text: "Hallo", Lang: "de", Mandatory: true})
	if err != nil {
		t.Fatal(err)
	}
	f.drain(f.svc)
	r := f.run(id)
	if r.Status != StatusDone || r.Sent != 3 || r.SkippedObjection != 0 || r.SkippedNoAddress != 1 || !r.Mandatory || r.Target != club {
		t.Fatalf("run = %+v", r)
	}
	dora := false
	for _, m := range f.box.mails() {
		dora = dora || m.msg.To == "dora@example.net"
		if m.msg.Unsubscribe != "" || strings.Contains(m.msg.Text, "/abmelden") || !strings.Contains(m.msg.Text, "nach der Satzung") {
			t.Errorf("mail = %+v", m.msg)
		}
	}
	if !dora {
		t.Fatal("the member who objected got no mandatory notice")
	}
	es := entries(t, f, ActionBroadcast)
	if len(es) != 1 || es[0].Details["mandatory"] != "true" || es[0].Details["target_kind"] != TargetClub {
		t.Fatalf("audit = %+v", es)
	}
	// An ordinary run still leaves Dora out.
	f.clock.advance(time.Hour)
	id = f.create(everyone, Target{TargetDepartment, c.top})
	f.drain(f.svc)
	if r := f.run(id); r.Mandatory || r.SkippedObjection != 1 {
		t.Fatalf("ordinary run = %+v", r)
	}
}

func isInvalid(err error, field string) bool {
	var verr *ValidationError
	return errors.As(err, &verr) && verr.Fields[field] != ""
}

// The footer of a mandatory notice names the rules it rests on: to a
// department the statutes or the department rules, else the statutes.
func TestMandatoryFooterByTarget(t *testing.T) {
	tests := []struct {
		lang, club, kind, want string
	}{
		{"de", "TSV", TargetClub, "Diese Mitteilung bekommst du als Mitglied von TSV nach der Satzung, auch wenn du Rundmails abbestellt hast."},
		{"de", "TSV", TargetGroup, "Diese Mitteilung bekommst du als Mitglied von TSV nach der Satzung, auch wenn du Rundmails abbestellt hast."},
		{"de", "TSV", TargetDepartment, "Diese Mitteilung bekommst du als Mitglied von TSV nach Satzung oder Abteilungsordnung, auch wenn du Rundmails abbestellt hast."},
		{"de", "", TargetDepartment, "Diese Mitteilung bekommst du als Mitglied nach Satzung oder Abteilungsordnung, auch wenn du Rundmails abbestellt hast."},
		{"en", "TSV", TargetDepartment, "You get this notice as a member of TSV under the statutes or the department rules, even if you unsubscribed from club mails."},
		{"en", "", TargetClub, "You get this notice as a member under the statutes, even if you unsubscribed from club mails."},
	}
	for _, tt := range tests {
		t.Run(tt.lang+"/"+tt.kind+"/"+tt.club, func(t *testing.T) {
			m := ComposeMandatory(tt.lang, tt.club, tt.kind, "Einladung", "Hallo")
			if want := "Hallo\n\n-- \n" + tt.want + "\n"; m.Text != want {
				t.Errorf("text = %q, want %q", m.Text, want)
			}
		})
	}
}

// AC 5: the mandatory notice byte for byte in German and English, without
// List-Unsubscribe.
func TestMandatoryGolden(t *testing.T) {
	for _, lang := range []string{"de", "en"} {
		t.Run(lang, func(t *testing.T) {
			m := ComposeMandatory(lang, "TSV Musterstadt", TargetClub, "Einladung zur Mitgliederversammlung", "Hallo,\n\ndie Versammlung beginnt um 19 Uhr.\n")
			m.To = "anna@example.net"
			b, err := vmail.Format(mail.Address{Name: "TSV Musterstadt", Address: "verein@verein.example"}, m, time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC))
			if err != nil {
				t.Fatal(err)
			}
			got := strings.ReplaceAll(messageID.ReplaceAllString(string(b), "Message-ID: <00000000000000000000000000000000@"), "\r\n", "\n")
			if strings.Contains(got, "List-Unsubscribe") {
				t.Error("mandatory notice with List-Unsubscribe")
			}
			path := filepath.Join("testdata", "mandatory-"+lang+".golden.eml")
			if *update {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("mail differs from %s:\n%s", path, got)
			}
		})
	}
}

// AC 5 over HTTP: 403 with a scope, 400 for the club without mandatory,
// the list names mandatory and retry_at; a 429 names its limit as number.
func TestHTTPMandatory(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	scoped := access.Scope{Departments: []string{c.top, c.sub}}
	// core.mail.broadcast within the scope, core.mail.mandatory nowhere.
	broadcastOnly := auth{p: access.Principal{ID: sender.ID, Fresh: true}, per: map[access.Right]access.Scope{access.MailBroadcast: scoped}}
	clubRun := map[string]any{"target": map[string]string{"kind": "club"}, "subject": "s", "text": "t", "lang": "de", "mandatory": true}
	if status, body := f.api(fresh(sender.ID, scoped)).do("POST", Prefix, clubRun); status != 403 || body["error"] != "forbidden" {
		t.Fatalf("scoped mandatory: %d %v", status, body)
	}
	if status, body := f.api(broadcastOnly).do("POST", Prefix+"/preview",
		map[string]any{"target": map[string]string{"kind": "department", "id": c.top}, "mandatory": true}); status != 403 {
		t.Fatalf("scoped preview: %d %v", status, body)
	}
	noMandatory := map[string]any{"target": map[string]string{"kind": "club"}, "subject": "s", "text": "t", "lang": "de"}
	if status, body := f.api(fresh(sender.ID, everyone)).do("POST", Prefix, noMandatory); status != 400 || body["error"] != "invalid" {
		t.Fatalf("club without mandatory: %d %v", status, body)
	}
	status, body := f.api(fresh(sender.ID, everyone)).do("POST", Prefix+"/preview", map[string]any{"target": map[string]string{"kind": "club"}, "mandatory": true})
	if status != 200 || body["recipients"] != 3.0 || body["objected"] != 1.0 {
		t.Fatalf("preview: %d %v", status, body)
	}
	if status, body := f.api(fresh(sender.ID, everyone)).do("POST", Prefix, clubRun); status != 202 {
		t.Fatalf("mandatory: %d %v", status, body)
	}
	_, body = f.api(fresh(sender.ID, everyone)).do("GET", Prefix, nil)
	run := body["runs"].([]any)[0].(map[string]any)
	if run["mandatory"] != true || run["retry_at"] != nil || run["target"].(map[string]any)["kind"] != "club" {
		t.Fatalf("run = %v", run)
	}
	for range MaxQueued - 1 {
		f.create(everyone, Target{TargetDepartment, c.top})
	}
	status, body = f.api(fresh(sender.ID, everyone)).do("POST", Prefix, clubRun)
	fields, _ := body["fields"].(map[string]any)
	if status != 429 || fields["limit"] != LimitQueued || fields["max"] != float64(MaxQueued) {
		t.Fatalf("limit: %d %v", status, body)
	}
}

// AC 9: the member sets and withdraws its objection itself; an account
// without member gets 404; the register shows it within the scope only.
func TestHTTPObjections(t *testing.T) {
	const annaAcc, noneAcc = "00000000-0000-4000-8000-0000000000aa", "00000000-0000-4000-8000-0000000000bb"
	f := newFixture(t)
	c := f.club()
	other := f.dept("Tennis", "")
	outside := f.member("Olga", "olga@example.net", "")
	f.join(outside, other)
	for _, q := range []string{
		`INSERT INTO accounts (id, display_name, member_id, created_at) VALUES ('00000000-0000-4000-8000-0000000000aa', 'Anna', '` + c.a + `', '2026-01-01T00:00:00Z')`,
		`INSERT INTO accounts (id, display_name, created_at) VALUES ('00000000-0000-4000-8000-0000000000bb', 'Niemand', '2026-01-01T00:00:00Z')`,
	} {
		if _, err := f.st.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	anna := f.api(auth{p: access.Principal{ID: annaAcc}})
	if status, body := anna.do("GET", MyObjectionPath, nil); status != 200 || body != nil {
		t.Fatalf("GET without objection: %d %v", status, body)
	}
	status, body := anna.do("PUT", MyObjectionPath, nil)
	if status != 200 || body["source"] != SourceSelf || body["since"] == nil {
		t.Fatalf("PUT: %d %v", status, body)
	}
	if status, body := anna.do("PUT", MyObjectionPath, nil); status != 200 || body["source"] != SourceSelf {
		t.Fatalf("PUT again: %d %v", status, body)
	}
	if es := entries(t, f, ActionObjection); len(es) != 2 || es[0].Actor != (audit.Actor{Type: audit.ActorUser, ID: annaAcc}) {
		// Dora's objection of the fixture and Anna's.
		t.Fatalf("audit = %+v", es)
	}
	reader := func(sc access.Scope) api { return f.api(auth{p: access.Principal{ID: "acc-reader"}, sc: sc}) }
	if status, body := reader(everyone).do("GET", ObjectionsPrefix+"/"+c.a, nil); status != 200 || body["objection"].(map[string]any)["source"] != SourceSelf {
		t.Fatalf("register: %d %v", status, body)
	}
	scoped := access.Scope{Departments: []string{c.top, c.sub}}
	if status, _ := reader(scoped).do("GET", ObjectionsPrefix+"/"+c.a, nil); status != 200 {
		t.Fatalf("within the scope: %d", status)
	}
	if status, body := reader(scoped).do("GET", ObjectionsPrefix+"/"+outside, nil); status != 404 {
		t.Fatalf("outside the scope: %d %v", status, body)
	}
	if status, body := reader(everyone).do("GET", ObjectionsPrefix+"/"+outside, nil); status != 200 || body["objection"] != nil {
		t.Fatalf("without objection: %d %v", status, body)
	}
	if status, _ := reader(everyone).do("GET", ObjectionsPrefix+"/00000000-0000-4000-8000-000000000000", nil); status != 404 {
		t.Fatalf("unknown member: %d", status)
	}
	if status, _ := f.api(auth{err: access.Forbidden(access.MembersRead)}).do("GET", ObjectionsPrefix+"/"+c.a, nil); status != 403 {
		t.Fatalf("without the right: %d", status)
	}
	if status, _ := anna.do("DELETE", MyObjectionPath, nil); status != 204 {
		t.Fatalf("DELETE: %d", status)
	}
	if o, err := f.svc.ObjectionOf(f.ctx, c.a); err != nil || o != nil {
		t.Fatalf("after DELETE: %v %v", o, err)
	}
	if es := entries(t, f, ActionObjectionWithdrawn); len(es) != 1 || es[0].Target != (audit.Target{Type: "member", ID: c.a}) {
		t.Fatalf("audit = %+v", es)
	}
	if status, _ := anna.do("DELETE", MyObjectionPath, nil); status != 204 || len(entries(t, f, ActionObjectionWithdrawn)) != 1 {
		t.Fatalf("DELETE again: %d", status)
	}
	none := f.api(auth{p: access.Principal{ID: noneAcc}})
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		if status, _ := none.do(m, MyObjectionPath, nil); status != 404 {
			t.Fatalf("%s without member: %d", m, status)
		}
	}
	if status, _ := f.api(auth{err: access.ErrUnauthenticated}).do("GET", MyObjectionPath, nil); status != 401 {
		t.Fatalf("signed out: %d", status)
	}
	if _, err := f.svc.Withdraw(context.Background(), sender, c.objected); err != nil {
		t.Fatal(err)
	}
}
