package inbox

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
)

// insertDeliveries stores n documents delivered to member straight in the
// database, faster than n uploads.
func (e *env) insertDeliveries(member string, n int) {
	e.t.Helper()
	err := e.st.Tx(context.Background(), func(tx *sql.Tx) error {
		for i := range n {
			doc, del := e.id(), e.id()
			if _, err := tx.Exec(`INSERT INTO inbox_documents (id, sha256, size, source, kind, title, filename, print_after_days, created_at, retain_until, mac)
				VALUES (?, ?, 100, 'verwaltung', 'invoice', '{"de":"Rechnung"}', 'r.pdf', 7, '2026-01-01T00:00:00Z', '2029-12-31', ?)`,
				doc, fmt.Sprintf("%064x", i+1), strings.Repeat("0", 64)); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO inbox_deliveries (id, document_id, member_id, way, reason, delivered_at)
				VALUES (?, ?, ?, 'print', 'no_account', ?)`, del, doc, member, fmt.Sprintf("2026-01-01T00:%02d:%02dZ", i/60%60, i%60)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		e.t.Fatal(err)
	}
}

func TestExportOf(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, e *env)
	}{
		{"only the deliveries, consent and prompt of the person", func(t *testing.T, e *env) {
			anna, annaAcc := e.person(true)
			_, bertAcc := e.person(true)
			doc := e.deliver(nil, pdf("Einladung"))
			if _, err := e.s.SetPrompt(t.Context(), annaAcc, PromptLater); err != nil {
				t.Fatal(err)
			}
			if _, err := e.s.SetPrompt(t.Context(), bertAcc, PromptDismissed); err != nil {
				t.Fatal(err)
			}
			if _, err := e.s.SendHints(t.Context()); err != nil {
				t.Fatal(err)
			}
			got, err := e.s.ExportOf(t.Context(), anna, annaAcc)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Deliveries) != 1 || got.Deliveries[0].ID != e.deliveryOf(doc, anna) || got.Deliveries[0].Title["de"] != "Einladung zur Mitgliederversammlung" ||
				got.Deliveries[0].Filename != "Einladung MV 2027.pdf" || got.Deliveries[0].Way != WayDigital || got.Deliveries[0].HintAt == nil ||
				got.Deliveries[0].RetainUntil == "" || got.Deliveries[0].Source != "verwaltung" {
				t.Fatalf("deliveries = %+v", got.Deliveries)
			}
			var events []string
			for _, s := range got.Deliveries[0].Steps {
				events = append(events, s.Event)
			}
			if strings.Join(events, ",") != "delivered,hint_sent" || got.Deliveries[0].Steps[0].Details["way"] != WayDigital {
				t.Fatalf("steps = %+v", got.Deliveries[0].Steps)
			}
			if got.Consent == nil || got.Consent.RecordedBy != RecordedAdmin || len(got.ConsentEvents) != 1 || got.ConsentEvents[0].Event != EventConsentGiven ||
				got.ConsentEvents[0].Details["by"] != RecordedAdmin {
				t.Fatalf("consent = %+v %+v", got.Consent, got.ConsentEvents)
			}
			if got.Prompt == nil || got.Prompt.State != PromptLater {
				t.Fatalf("prompt = %+v", got.Prompt)
			}
			if c := got.Counts(); c["deliveries"] != 1 || c["consent_events"] != 1 {
				t.Fatalf("counts = %v", c)
			}
		}},
		{"member without account: no prompt, consent with its events", func(t *testing.T, e *env) {
			m := e.member("")
			e.consent(m)
			if _, err := e.s.SetMemberConsent(t.Context(), audit.Actor{Type: audit.ActorUser, ID: "acc-admin"}, m, false); err != nil {
				t.Fatal(err)
			}
			doc := e.deliver(nil, pdf("Brief"))
			got, err := e.s.ExportOf(t.Context(), m, "")
			if err != nil {
				t.Fatal(err)
			}
			if got.Prompt != nil || got.Consent != nil || len(got.ConsentEvents) != 2 || got.ConsentEvents[1].Event != EventConsentWithdrawn {
				t.Fatalf("export = %+v", got)
			}
			if len(got.Deliveries) != 1 || got.Deliveries[0].ID != e.deliveryOf(doc, m) || got.Deliveries[0].Way != WayPrint ||
				got.Deliveries[0].Reason != ReasonNoAccount {
				t.Fatalf("deliveries = %+v", got.Deliveries)
			}
		}},
		{"more than MaxList deliveries", func(t *testing.T, e *env) {
			m, other := e.member(""), e.member("")
			e.insertDeliveries(m, MaxList+3)
			e.insertDeliveries(other, 2)
			got, err := e.s.ExportOf(t.Context(), m, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Deliveries) != MaxList+3 {
				t.Fatalf("%d deliveries, want %d", len(got.Deliveries), MaxList+3)
			}
		}},
		{"details keep only way, reason and by", func(t *testing.T, e *env) {
			m := e.member("")
			doc := e.deliver(nil, pdf("x"))
			d := e.deliveryOf(doc, m)
			if err := e.st.Tx(t.Context(), func(tx *sql.Tx) error {
				return e.s.appendEvent(t.Context(), tx, newEvent{event: EventPrintListed, documentID: doc, deliveryID: d, memberID: m,
					details: map[string]string{"reason": ReasonUnopened, "target": "mem-other", "note": "frei"}, retain: "2029-12-31"})
			}); err != nil {
				t.Fatal(err)
			}
			got, err := e.s.ExportOf(t.Context(), m, "")
			if err != nil {
				t.Fatal(err)
			}
			steps := got.Deliveries[0].Steps
			last := steps[len(steps)-1]
			if len(last.Details) != 1 || last.Details["reason"] != ReasonUnopened {
				t.Fatalf("details = %v", last.Details)
			}
		}},
		{"account without member: only the prompt", func(t *testing.T, e *env) {
			acc := e.account("")
			if _, err := e.s.SetPrompt(t.Context(), acc, PromptDismissed); err != nil {
				t.Fatal(err)
			}
			got, err := e.s.ExportOf(t.Context(), "", acc)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Deliveries) != 0 || got.Consent != nil || got.Prompt == nil || got.Prompt.State != PromptDismissed {
				t.Fatalf("export = %+v", got)
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { tc.run(t, newEnv(t)) })
	}
}

// Acceptance 2: reading for the report changes no proof.
func TestOpenForExportChangesNothing(t *testing.T) {
	e := newEnv(t)
	member, _ := e.person(true)
	content := pdf("Einladung")
	d := e.deliveryOf(e.deliver(nil, content), member)
	events := e.count(`SELECT count(*) FROM inbox_events`)
	audits, err := e.log.List(t.Context(), audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}

	f, err := e.s.OpenForExport(t.Context(), d)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(f)
	f.Close()
	if err != nil || string(got) != string(content) {
		t.Fatalf("content = %q, %v", got, err)
	}
	if e.count(`SELECT count(*) FROM inbox_deliveries WHERE id = ? AND opened_at IS NULL`, d) != 1 {
		t.Fatal("opened_at was set")
	}
	if e.count(`SELECT count(*) FROM inbox_events`) != events {
		t.Fatal("an event was written")
	}
	if after, _ := e.log.List(t.Context(), audit.Filter{Limit: audit.MaxLimit}); len(after) != len(audits) {
		t.Fatal("an audit entry was written")
	}

	tamper(t, e)
	if _, err := e.s.OpenForExport(t.Context(), d); !errors.Is(err, ErrFileCorrupt) {
		t.Fatalf("tampered file = %v, want ErrFileCorrupt", err)
	}
	if _, err := e.s.OpenForExport(t.Context(), e.id()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown delivery = %v, want ErrNotFound", err)
	}
}
