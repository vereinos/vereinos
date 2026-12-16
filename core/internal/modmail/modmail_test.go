package modmail

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/broadcast"
	"github.com/vereinos/vereinos/core/internal/mail"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// AC 6: every refusal stores nothing.
func TestRefused(t *testing.T) {
	f := newFixture(t)
	anna := f.member("Anna", "anna@example.net")
	valid := body(anna, "k1")
	withSubject := func(s string) map[string]any {
		b := body(anna, "k1")
		b["subject"] = map[string]string{"de": s, "en": "x"}
		return b
	}
	unknown := body(anna, "k1")
	unknown["to"] = map[string]string{"member": pseudonym("beitraege", "00000000-0000-4000-8000-000000000000")}
	foreign := body(anna, "k1")
	foreign["to"] = map[string]string{"member": pseudonym("chat", anna)}
	for _, tc := range []struct {
		name    string
		req     caller
		payload any
		status  int
		code    string
		field   string
	}{
		{"not over the back channel", caller{module: "beitraege", contentType: "application/json"}, valid, 404, "not_found", ""},
		{"without basic", caller{backchannel: true, contentType: "application/json"}, valid, 401, "invalid_client", ""},
		{"without core.mail.send", caller{module: "chat", backchannel: true, contentType: "application/json"}, valid, 403, "forbidden", ""},
		{"no json", caller{module: "beitraege", backchannel: true, contentType: "text/plain"}, valid, 415, "unsupported_media_type", ""},
		{"broken json", asModule, `{"to":`, 400, "invalid_body", ""},
		{"unknown field", asModule, `{"to":{"member":"x"},"bcc":"x@y.example"}`, 400, "invalid_body", ""},
		{"too large", asModule, `{"key":"` + strings.Repeat("x", 70<<10) + `"}`, 413, "too_large", ""},
		{"subject with a line break", asModule, withSubject("a\r\nBcc: x@y.example"), 400, "invalid", "subject"},
		{"subject too long", asModule, withSubject(strings.Repeat("ä", MaxSubjectLen+1)), 400, "invalid", "subject"},
		{"other language", asModule, map[string]any{"to": valid["to"], "subject": map[string]string{"fr": "s"}, "text": map[string]string{"fr": "t"}, "key": "k"}, 400, "invalid", "subject"},
		{"languages differ", asModule, map[string]any{"to": valid["to"], "subject": map[string]string{"de": "s"}, "text": map[string]string{"en": "t"}, "key": "k"}, 400, "invalid", "text"},
		{"no key", asModule, body(anna, ""), 400, "invalid", "key"},
		{"no recipient", asModule, map[string]any{"subject": valid["subject"], "text": valid["text"], "key": "k"}, 400, "invalid", "to"},
		{"unknown pseudonym", asModule, unknown, 400, "invalid", "to"},
		{"pseudonym of another module", asModule, foreign, 400, "invalid", "to"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, out := f.do(tc.req, "POST", ModulePath, tc.payload)
			if status != tc.status || out["error"] != tc.code {
				t.Fatalf("%d %v", status, out)
			}
			if tc.field != "" {
				if fields, _ := out["fields"].(map[string]any); fields[tc.field] == nil {
					t.Fatalf("fields = %v", out["fields"])
				}
			}
			if n := f.count(""); n != 0 {
				t.Fatalf("%d messages stored", n)
			}
		})
	}
	if _, out := f.do(asModule, "POST", ModulePath, unknown); out["fields"].(map[string]any)["to"] != "unknown" {
		t.Fatalf("unknown pseudonym: %v", out)
	}
	if status, _ := f.do(asModule, "GET", ModulePath, nil); status != 405 {
		t.Fatalf("GET of the collection: %d", status)
	}
}

// AC 6: the 2 001st open message of a module is refused, the messages of
// another module still go; so are more than MaxPerDay a day.
func TestModuleLimits(t *testing.T) {
	f := newFixture(t)
	anna := f.member("Anna", "anna@example.net")
	fill := func(module, status string, n int) {
		tx, err := f.st.DB().Begin()
		if err != nil {
			t.Fatal(err)
		}
		for i := range n {
			finished := any(nil)
			if status != StatusQueued {
				finished = "2026-11-20T11:00:00Z"
			}
			if _, err := tx.Exec(`INSERT INTO mail_module_messages (id, module_id, member_id, key, lang, subject, text, status, created_at, finished_at)
				VALUES (?, ?, ?, ?, 'de', '', '', ?, '2026-11-20T11:00:00Z', ?)`, newID(), module, anna, status+"-"+itoa(i), status, finished); err != nil {
				t.Fatal(err)
			}
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	fill("beitraege", StatusQueued, MaxOpen)
	status, out := f.do(asModule, "POST", ModulePath, body(anna, "one more"))
	if fields, _ := out["fields"].(map[string]any); status != 429 || out["error"] != "rate_limited" || fields["limit"] != LimitOpen {
		t.Fatalf("2001st: %d %v", status, out)
	}
	if n := f.count(""); n != MaxOpen {
		t.Fatalf("%d messages after the refusal", n)
	}
	other := caller{module: "imkerei", backchannel: true, contentType: "application/json"}
	b := body(anna, "k")
	b["to"] = map[string]string{"member": pseudonym("imkerei", anna)}
	if status, out := f.do(other, "POST", ModulePath, b); status != 202 {
		t.Fatalf("another module: %d %v", status, out)
	}
	fill("imkerei", StatusSent, MaxPerDay)
	b["key"] = "k2"
	if status, out := f.do(other, "POST", ModulePath, b); status != 429 || out["fields"].(map[string]any)["limit"] != LimitPerDay {
		t.Fatalf("per day: %d %v", status, out)
	}
	f.clock.advance(24 * time.Hour)
	if status, out := f.do(other, "POST", ModulePath, b); status != 202 {
		t.Fatalf("a day later: %d %v", status, out)
	}
}

func itoa(i int) string {
	b, _ := json.Marshal(i)
	return string(b)
}

// AC 7: 202 with an ID, the same key gives the same ID; one mail to the
// address of the member with the footer of the module, despite an
// objection; without address no_address; the status only for the own
// module; content gone at the end, the row after 90 days and with the
// member.
func TestSend(t *testing.T) {
	f := newFixture(t)
	anna := f.member("Anna", "anna@example.net")
	carl := f.member("Carl", "")
	if _, err := f.st.DB().Exec(`INSERT INTO mail_objections (member_id, created_at, source) VALUES (?, '2026-11-01T00:00:00Z', 'link')`, anna); err != nil {
		t.Fatal(err)
	}
	status, out := f.do(asModule, "POST", ModulePath, body(anna, "sepa-2026-12/anna"))
	id, _ := out["id"].(string)
	if status != 202 || !idPattern.MatchString(id) || len(out) != 1 {
		t.Fatalf("send: %d %v", status, out)
	}
	if status, again := f.do(asModule, "POST", ModulePath, body(anna, "sepa-2026-12/anna")); status != 202 || again["id"] != id {
		t.Fatalf("same key: %d %v", status, again)
	}
	_, outCarl := f.do(asModule, "POST", ModulePath, body(carl, "sepa-2026-12/carl"))
	idCarl := outCarl["id"].(string)
	if n := f.count(""); n != 2 {
		t.Fatalf("%d messages", n)
	}
	if status, st := f.do(asModule, "GET", ModulePath+"/"+id, nil); status != 200 || st["status"] != StatusQueued || st["code"] != nil {
		t.Fatalf("status queued: %d %v", status, st)
	}
	f.drain(f.svc)
	mails := f.box.mails()
	if len(mails) != 1 || mails[0].msg.To != "anna@example.net" || mails[0].msg.Subject != "Vorabankündigung" || mails[0].msg.Unsubscribe != "" {
		t.Fatalf("mails = %+v", mails)
	}
	if !strings.HasSuffix(mails[0].msg.Text, "\n\n-- \nGesendet vom Modul Beiträge für TSV Musterstadt.\n") ||
		!strings.HasPrefix(mails[0].msg.Text, "Wir buchen am 1. Dezember") {
		t.Fatalf("text = %q", mails[0].msg.Text)
	}
	for _, tc := range []struct {
		id, status string
	}{{id, StatusSent}, {idCarl, StatusNoAddress}} {
		if code, st := f.do(asModule, "GET", ModulePath+"/"+tc.id, nil); code != 200 || st["status"] != tc.status || st["code"] != nil {
			t.Fatalf("status: %d %v", code, st)
		}
		if raw := statusBody(t, f, tc.id); raw == nil {
			t.Fatal("no status")
		}
	}
	other := caller{module: "imkerei", backchannel: true, contentType: "application/json"}
	for _, p := range []string{ModulePath + "/" + id, ModulePath + "/00000000-0000-4000-8000-000000000000", ModulePath + "/x"} {
		if status, _ := f.do(other, "GET", p, nil); status != 404 {
			t.Fatalf("GET %s by another module: %d", p, status)
		}
	}
	if n := f.count(`WHERE subject <> '' OR text <> ''`); n != 0 {
		t.Fatalf("%d messages keep their content", n)
	}
	es := f.entries(ActionSend)
	if len(es) != 2 {
		t.Fatalf("audit = %+v", es)
	}
	for _, e := range es {
		if e.Actor != (audit.Actor{Type: audit.ActorModule, ID: "beitraege"}) || e.Target.Type != "member" || e.Details["module"] != "beitraege" {
			t.Errorf("audit entry = %+v", e)
		}
	}
	// The same key after the drain still gives the same ID and no mail.
	if _, again := f.do(asModule, "POST", ModulePath, body(anna, "sepa-2026-12/anna")); again["id"] != id {
		t.Fatalf("same key later: %v", again)
	}
	f.drain(f.svc)
	if len(f.box.mails()) != 1 {
		t.Fatal("a second mail for the same key")
	}
	if n, err := f.svc.Purge(f.ctx); err != nil || n != 0 {
		t.Fatalf("purge now: %d %v", n, err)
	}
	f.clock.advance(Retention + time.Hour)
	if n, err := f.svc.Purge(f.ctx); err != nil || n != 2 {
		t.Fatalf("purge after 90 days: %d %v", n, err)
	}
	// After the retention the key is free again.
	if _, again := f.do(asModule, "POST", ModulePath, body(anna, "sepa-2026-12/anna")); again["id"] == id || again["id"] == nil {
		t.Fatalf("key after the retention: %v", again)
	}
	if _, err := f.st.DB().Exec(`DELETE FROM members WHERE id = ?`, anna); err != nil {
		t.Fatal(err)
	}
	if n := f.count(""); n != 0 {
		t.Fatalf("%d messages after the erasure", n)
	}
}

func statusBody(t *testing.T, f *fixture, id string) map[string]any {
	t.Helper()
	_, out := f.do(asModule, "GET", ModulePath+"/"+id, nil)
	b, _ := json.Marshal(out)
	if err := vosconform.Validate("mail-status.v1", b); err != nil {
		t.Fatalf("status against the contract: %v", err)
	}
	return out
}

// The body of a valid message passes the contract mail-message.v1.
func TestContract(t *testing.T) {
	b, err := json.Marshal(body("00000000-0000-4000-8000-000000000001", "k"))
	if err != nil {
		t.Fatal(err)
	}
	if err := vosconform.Validate("mail-message.v1", b); err != nil {
		t.Fatal(err)
	}
	withKind := body("00000000-0000-4000-8000-000000000001", "k")
	withKind["kind"] = "sepa.prenotification"
	if b, _ := json.Marshal(withKind); vosconform.Validate("mail-message.v1", b) != nil {
		t.Fatalf("refused with kind: %s", b)
	}
	for _, bad := range []string{
		`{"to":{"member":"` + strings.Repeat("a", 43) + `"},"subject":{"de":"s"},"text":{"de":"t"},"key":"k","kind":"Payment"}`,
		`{"to":{"member":"x"},"subject":{"de":"s"},"text":{"de":"t"},"key":"k"}`,
		`{"to":{"member":"` + strings.Repeat("a", 43) + `"},"subject":{"fr":"s"},"text":{"fr":"t"},"key":"k"}`,
		`{"to":{"member":"` + strings.Repeat("a", 43) + `"},"subject":{"de":"s"},"text":{"de":"t"}}`,
	} {
		if err := vosconform.Validate("mail-message.v1", []byte(bad)); err == nil {
			t.Errorf("accepted: %s", bad)
		}
	}
}

// The language of the member's account counts if the message has it,
// else German, else the one there is.
func TestLanguage(t *testing.T) {
	f := newFixture(t)
	anna := f.member("Anna", "anna@example.net")
	ben := f.member("Ben", "ben@example.net")
	if _, err := f.st.DB().Exec(`INSERT INTO accounts (id, display_name, member_id, language, created_at) VALUES
		('00000000-0000-4000-8000-0000000000aa', 'Anna', ?, 'en', '2026-01-01T00:00:00Z')`, anna); err != nil {
		t.Fatal(err)
	}
	only := func(member, key, lang string) map[string]any {
		b := body(member, key)
		b["subject"] = map[string]string{lang: "S-" + lang}
		b["text"] = map[string]string{lang: "T-" + lang}
		return b
	}
	for _, b := range []map[string]any{body(anna, "a"), body(ben, "b"), only(ben, "c", "en")} {
		if status, out := f.do(asModule, "POST", ModulePath, b); status != 202 {
			t.Fatalf("%d %v", status, out)
		}
	}
	f.drain(f.svc)
	got := map[string]string{}
	for _, m := range f.box.mails() {
		got[m.msg.To+" "+m.msg.Subject] = m.msg.Text[strings.LastIndex(m.msg.Text, "-- \n")+4:]
	}
	want := map[string]string{
		"anna@example.net Pre-notification": "Sent by the module Fees for TSV Musterstadt.\n",
		"ben@example.net Vorabankündigung":  "Gesendet vom Modul Beiträge für TSV Musterstadt.\n",
		"ben@example.net S-en":              "Sent by the module Fees for TSV Musterstadt.\n",
	}
	if len(got) != len(want) {
		t.Fatalf("mails = %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: footer %q, want %q", k, got[k], v)
		}
	}
}

// Temporary failures are tried again with the backoff, the fifth counts;
// a final one at once.
func TestRetry(t *testing.T) {
	f := newFixture(t)
	anna := f.member("Anna", "anna@example.net")
	ben := f.member("Ben", "ben@example.net")
	tries := map[string]int{}
	f.box.fail = func(m mail.Message) error {
		tries[m.To]++
		switch {
		case m.To == "anna@example.net" && tries[m.To] < 3:
			return &mail.SendError{Code: mail.CodeTimeout, Temporary: true}
		case m.To == "ben@example.net":
			return &mail.SendError{Code: mail.CodeRecipientRejected, Temporary: true}
		}
		return nil
	}
	_, a := f.do(asModule, "POST", ModulePath, body(anna, "a"))
	if _, err := f.svc.Step(f.ctx); err != nil {
		t.Fatal(err)
	}
	_, b := f.do(asModule, "POST", ModulePath, body(ben, "b"))
	var attempts int
	var notBefore, subject string
	if err := f.st.DB().QueryRow(`SELECT attempts, not_before, subject FROM mail_module_messages WHERE id = ?`, a["id"]).Scan(&attempts, &notBefore, &subject); err != nil {
		t.Fatal(err)
	}
	if attempts != 1 || notBefore != f.clock.now().Add(time.Minute).Format(time.RFC3339) || subject != "Vorabankündigung" {
		t.Fatalf("after a timeout: %d %q %q", attempts, notBefore, subject)
	}
	for range 10 {
		f.drain(f.svc)
		f.clock.advance(5 * time.Hour)
	}
	if st, _ := f.svc.StatusOf(f.ctx, "beitraege", a["id"].(string)); st.Status != StatusSent {
		t.Fatalf("anna: %+v after %d tries", st, tries["anna@example.net"])
	}
	if st, _ := f.svc.StatusOf(f.ctx, "beitraege", b["id"].(string)); st != (Status{StatusFailed, mail.CodeRecipientRejected}) || tries["ben@example.net"] != mail.MaxAttempts {
		t.Fatalf("ben: %+v after %d tries", st, tries["ben@example.net"])
	}
	f.box.fail = func(mail.Message) error { return &mail.SendError{Code: mail.CodeRecipientRejected} }
	_, c := f.do(asModule, "POST", ModulePath, body(anna, "c"))
	f.drain(f.svc)
	if code, st := f.do(asModule, "GET", ModulePath+"/"+c["id"].(string), nil); code != 200 || st["status"] != StatusFailed || st["code"] != mail.CodeRecipientRejected {
		t.Fatalf("final: %v", st)
	}
}

// A full mailbox of one member holds no other message; a failure of the
// server holds all of them, at most mail.MaxHold.
func TestHoldOnlyForTheServer(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		hold time.Duration
	}{
		{"452", &mail.SendError{Code: mail.CodeRecipientRejected, Temporary: true}, 0},
		{"timeout", &mail.SendError{Code: mail.CodeTimeout, Temporary: true, Server: true}, time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			anna := f.member("Anna", "anna@example.net")
			ben := f.member("Ben", "ben@example.net")
			f.box.fail = func(m mail.Message) error {
				if m.To == "anna@example.net" {
					return tc.err
				}
				return nil
			}
			f.do(asModule, "POST", ModulePath, body(anna, "a"))
			f.clock.advance(time.Second)
			f.do(asModule, "POST", ModulePath, body(ben, "b"))
			if _, err := f.svc.Step(f.ctx); err != nil {
				t.Fatal(err)
			}
			failedAt := f.clock.now()
			f.drain(f.svc)
			mails := f.box.mails()
			if len(mails) != 1 || mails[0].msg.To != "ben@example.net" {
				t.Fatalf("mails = %+v", mails)
			}
			if wait := mails[0].at.Sub(failedAt); wait < tc.hold || wait >= tc.hold+time.Minute {
				t.Fatalf("ben waited %v, want a hold of %v", wait, tc.hold)
			}
		})
	}
}

// A module removed, or updated without core.mail.send, while its messages
// wait sends none of them: they fail with module_removed and lose their
// content.
func TestModuleRemoved(t *testing.T) {
	f := newFixture(t)
	anna := f.member("Anna", "anna@example.net")
	_, out := f.do(asModule, "POST", ModulePath, body(anna, "a"))
	f.removed["beitraege"] = true
	f.drain(f.svc)
	if len(f.box.mails()) != 0 {
		t.Fatal("a mail of a removed module")
	}
	if st, _ := f.svc.StatusOf(f.ctx, "beitraege", out["id"].(string)); st != (Status{StatusFailed, CodeModuleRemoved}) {
		t.Fatalf("status = %+v", st)
	}
	if n := f.count(`WHERE subject = '' AND text = ''`); n != 1 {
		t.Fatal("the content is still there")
	}
}

// A restart between taking a message and its mail sends nothing twice.
func TestRestartBetweenTakeAndSend(t *testing.T) {
	f := newFixture(t)
	anna := f.member("Anna", "anna@example.net")
	_, out := f.do(asModule, "POST", ModulePath, body(anna, "a"))
	if taken, err := f.svc.take(f.ctx, out["id"].(string)); err != nil || !taken {
		t.Fatalf("take: %v %v", taken, err)
	}
	f.drain(f.newService(nil))
	if len(f.box.mails()) != 0 {
		t.Fatal("a mail after the restart")
	}
	if st, _ := f.svc.StatusOf(f.ctx, "beitraege", out["id"].(string)); st.Status != StatusFailed {
		t.Fatalf("status = %+v", st)
	}
}

// AC 3: club mail and module mail together keep to 5 a minute and 12 an
// hour.
func TestSharedPace(t *testing.T) {
	f := newFixture(t)
	pacer := mail.NewPacer(func(context.Context) mail.Limits { return mail.Limits{PerMinute: 5, PerHour: 12} }, f.clock.now)
	mod := f.newService(pacer)
	bc, err := broadcast.New(f.st, f.log, broadcast.Options{Addresses: f.members, Mailbox: broadcastBox{f.box},
		ClubName: func(context.Context) (string, error) { return "TSV", nil }, Key: make([]byte, mail.KeySize),
		PublicURL: "https://verein.example", Now: f.clock.now, Sleep: f.clock.sleep, Pacer: pacer})
	if err != nil {
		t.Fatal(err)
	}
	var ms []string
	for i := range 15 {
		ms = append(ms, f.member("M", "m"+itoa(i)+"@example.net"))
	}
	dept, err := f.st.DB().Exec(`INSERT INTO departments (id, key, name, created_at, updated_at)
		VALUES ('00000000-0000-4000-8000-0000000000dd', 'alle', 'Alle', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`)
	if err != nil || dept == nil {
		t.Fatal(err)
	}
	for i, m := range ms {
		if _, err := f.st.DB().Exec(`INSERT INTO department_memberships (id, member_id, department_id, started_on, created_at, updated_at)
			VALUES (?, ?, '00000000-0000-4000-8000-0000000000dd', '2020-01-01', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, "dm-"+itoa(i), m); err != nil {
			t.Fatal(err)
		}
		if status, out := f.do(asModule, "POST", ModulePath, body(m, "k"+itoa(i))); status != 202 {
			t.Fatalf("%d %v", status, out)
		}
	}
	if _, err := bc.Create(f.ctx, audit.Actor{Type: audit.ActorUser, ID: "acc"}, access.Scope{All: true}, access.Scope{},
		broadcast.NewRun{Target: broadcast.Target{Kind: broadcast.TargetDepartment, ID: "00000000-0000-4000-8000-0000000000dd"}, Subject: "s", Text: "t", Lang: "de"}); err != nil {
		t.Fatal(err)
	}
	for range 200 {
		b1, err := bc.Step(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		b2, err := mod.Step(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !b1 && !b2 {
			break
		}
	}
	mails := f.box.mails()
	if len(mails) != 30 {
		t.Fatalf("%d mails", len(mails))
	}
	modules := 0
	for i, m := range mails {
		if strings.Contains(m.msg.Text, "Beiträge") {
			modules++
		}
		if i >= 5 && m.at.Sub(mails[i-5].at) < time.Minute {
			t.Fatalf("mails %d to %d within %v", i-5, i, m.at.Sub(mails[i-5].at))
		}
		if i >= 12 && m.at.Sub(mails[i-12].at) < time.Hour {
			t.Fatalf("mails %d to %d within %v", i-12, i, m.at.Sub(mails[i-12].at))
		}
	}
	if modules != 15 {
		t.Fatalf("%d module mails", modules)
	}
}

// broadcastBox is the fake mailbox as the mailbox of club mail.
type broadcastBox struct{ *mailbox }

func (broadcastBox) Get(context.Context) (mail.Settings, error) {
	return mail.Settings{Host: "smtp.example", SenderAddress: "verein@verein.example"}, nil
}

// AC 8: neither log, audit log nor the status holds address, subject or
// text; the access report lists module, kind, time and status only.
func TestNoContentLeaks(t *testing.T) {
	f := newFixture(t)
	anna := f.member("Anna", "anna@example.net")
	carl := f.member("Carl", "")
	tries := 0
	f.box.fail = func(mail.Message) error {
		if tries++; tries == 1 {
			return &mail.SendError{Code: mail.CodeTimeout, Temporary: true}
		}
		return nil
	}
	b := body(anna, "geheim-key")
	b["subject"] = map[string]string{"de": "Geheimer Betreff"}
	b["text"] = map[string]string{"de": "Geheimer Text"}
	_, out := f.do(asModule, "POST", ModulePath, b)
	_, _ = f.do(asModule, "POST", ModulePath, body(carl, "c"))
	_, _ = f.do(asModule, "POST", ModulePath, `{"to":{"member":"`+pseudonym("beitraege", "x")+`"},"subject":{"de":"Geheimer Betreff"},"text":{"de":"Geheimer Text"},"key":"k"}`)
	for range 3 {
		f.drain(f.svc)
		f.clock.advance(time.Hour)
	}
	_, st := f.do(asModule, "GET", ModulePath+"/"+out["id"].(string), nil)
	if st["status"] != StatusSent {
		t.Fatalf("status = %v", st)
	}
	stJSON, _ := json.Marshal(st)
	rs, err := f.log.List(f.ctx, audit.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	auditJSON, _ := json.Marshal(rs)
	exp, err := f.svc.ExportOf(f.ctx, anna)
	if err != nil || len(exp) != 1 || exp[0].Module != "beitraege" || exp[0].Status != StatusSent || exp[0].FinishedAt == nil {
		t.Fatalf("export = %+v, %v", exp, err)
	}
	expJSON, _ := json.Marshal(exp)
	if !strings.Contains(f.logs.String(), "code=timeout") {
		t.Fatalf("nothing logged: %s", f.logs.String())
	}
	secrets := []string{"anna@example.net", "Geheimer", "geheim-key", pseudonym("beitraege", anna), pseudonym("beitraege", carl)}
	for name, s := range map[string]string{"log": f.logs.String(), "audit": string(auditJSON), "status": string(stJSON), "export": string(expJSON)} {
		if leak := contains(s, secrets...); leak != "" {
			t.Errorf("%s holds %q", name, leak)
		}
	}
}

// AC 7: a kind is optional; if given it must be one of provides.mail of
// the module, else nothing is stored. The same key with another kind
// gives the same id.
func TestKind(t *testing.T) {
	f := newFixture(t)
	anna := f.member("Anna", "anna@example.net")
	withKind := func(module, key, kind string) map[string]any {
		b := body(anna, key)
		b["to"] = map[string]string{"member": pseudonym(module, anna)}
		b["kind"] = kind
		return b
	}
	imkerei := caller{module: "imkerei", backchannel: true, contentType: "application/json"}
	for _, tc := range []struct {
		name    string
		req     caller
		payload map[string]any
		code    string
	}{
		{"not declared", asModule, withKind("beitraege", "k1", "newsletter"), "unknown"},
		{"module without kinds", imkerei, withKind("imkerei", "k1", "sepa.prenotification"), "unknown"},
		{"invalid", asModule, withKind("beitraege", "k1", "Payment Reminder"), "invalid"},
		{"too long", asModule, withKind("beitraege", "k1", strings.Repeat("a", 65)), "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, out := f.do(tc.req, "POST", ModulePath, tc.payload)
			fields, _ := out["fields"].(map[string]any)
			if status != 400 || out["error"] != "invalid" || fields["kind"] != tc.code {
				t.Fatalf("%d %v", status, out)
			}
			if n := f.count(""); n != 0 {
				t.Fatalf("%d messages stored", n)
			}
		})
	}
	// Other fields are reported along with an unknown kind.
	bad := withKind("beitraege", "", "newsletter")
	if _, out := f.do(asModule, "POST", ModulePath, bad); out["fields"].(map[string]any)["key"] != "required" || out["fields"].(map[string]any)["kind"] != "unknown" {
		t.Fatalf("fields = %v", out["fields"])
	}

	status, out := f.do(asModule, "POST", ModulePath, withKind("beitraege", "k1", "sepa.prenotification"))
	if status != 202 {
		t.Fatalf("%d %v", status, out)
	}
	if n := f.count(`WHERE id = ? AND kind = 'sepa.prenotification'`, out["id"]); n != 1 {
		t.Fatalf("kind not stored")
	}
	_, again := f.do(asModule, "POST", ModulePath, withKind("beitraege", "k1", "payment-reminder"))
	if again["id"] != out["id"] || f.count("") != 1 || f.count(`WHERE kind = 'sepa.prenotification'`) != 1 {
		t.Fatalf("same key, other kind: %v, %d rows", again, f.count(""))
	}
	// Without a kind, as modules of 2026.11.13 send.
	if status, _ := f.do(asModule, "POST", ModulePath, body(anna, "k2")); status != 202 || f.count(`WHERE key = 'k2' AND kind IS NULL`) != 1 {
		t.Fatalf("without kind: %d", status)
	}
	if status, _ := f.do(imkerei, "POST", ModulePath, withKind("imkerei", "k3", "")); status != 202 {
		t.Fatalf("empty kind of a module without kinds: %d", status)
	}
}

// AC 9: the access report names the kind with the name from the manifest,
// its key once the manifest no longer lists it, and a general text for a
// message without a kind.
func TestExportKind(t *testing.T) {
	f := newFixture(t)
	anna := f.member("Anna", "anna@example.net")
	b := body(anna, "k1")
	b["kind"] = "payment-reminder"
	if status, _ := f.do(asModule, "POST", ModulePath, b); status != 202 {
		t.Fatal(status)
	}
	f.clock.advance(time.Second)
	if status, _ := f.do(asModule, "POST", ModulePath, body(anna, "k2")); status != 202 {
		t.Fatal(status)
	}
	exp, err := f.svc.ExportOf(f.ctx, anna)
	if err != nil || len(exp) != 2 {
		t.Fatalf("export = %+v, %v", exp, err)
	}
	if exp[0].Kind == nil || *exp[0].Kind != "payment-reminder" || exp[0].KindName.De != "Zahlungserinnerung" || exp[0].KindName.En != "Payment reminder" {
		t.Errorf("with kind: %+v", exp[0])
	}
	if exp[1].Kind != nil || exp[1].KindName != NoKindName {
		t.Errorf("without kind: %+v", exp[1])
	}
	raw, _ := json.Marshal(exp[1])
	if !strings.Contains(string(raw), `"kind":null`) {
		t.Errorf("JSON without kind: %s", raw)
	}
	f.noManifests = true
	exp, err = f.svc.ExportOf(f.ctx, anna)
	if err != nil || exp[0].KindName.De != "payment-reminder" || exp[0].KindName.En != "payment-reminder" {
		t.Fatalf("without manifest: %+v, %v", exp, err)
	}
}
