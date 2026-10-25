package inbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tamper changes the content of the only PDF.
func tamper(t *testing.T, e *env) {
	t.Helper()
	files := e.files()
	if len(files) != 1 {
		t.Fatalf("files = %v", files)
	}
	path := filepath.Join(e.dir, files[0])
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-2] ^= 1
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// chainEnv delivers one document to three members, sends the hints and
// opens one, so every kind of row is there.
func chainEnv(t *testing.T) (*env, string, string) {
	t.Helper()
	e := newEnv(t)
	member, account := e.person(true)
	e.person(false)
	e.member("")
	doc := e.deliver(nil, pdf("Einladung"))
	if _, err := e.s.SendHints(t.Context()); err != nil {
		t.Fatal(err)
	}
	d := e.deliveryOf(doc, member)
	e.get(Prefix+"/"+d+"/file", account)
	return e, doc, d
}

// Acceptance 7: verify reports an intact chain, and where and why after a
// change of event, document row or file; UPDATE fails at the trigger.
func TestVerify(t *testing.T) {
	e, doc, d := chainEnv(t)
	rep := e.verify()
	if rep.Break != nil || rep.Documents != 1 || rep.Files != 1 || rep.Deliveries != 3 || rep.Events != 8 {
		t.Fatalf("intact: %+v %+v", rep, rep.Break)
	}

	// The triggers refuse changes and early deletes.
	for _, q := range []string{
		`UPDATE inbox_events SET details = '{}' WHERE seq = 1`,
		`DELETE FROM inbox_events WHERE seq = 1`,
		`UPDATE inbox_documents SET title = '{"de":"x"}'`,
		`DELETE FROM inbox_documents`,
		`UPDATE inbox_deliveries SET member_id = 'x'`,
		`UPDATE inbox_deliveries SET way = 'print', reason = 'no_consent' WHERE id = '` + d + `'`,
		`UPDATE inbox_deliveries SET opened_at = '2030-01-01T00:00:00Z' WHERE id = '` + d + `'`,
		`DELETE FROM inbox_deliveries`,
		`INSERT OR REPLACE INTO inbox_events (seq, prev, at, event, retain_until, mac) VALUES (1, '` + genesis + `', '2026-01-01T00:00:00Z', 'purge', '9999-12-31', '` + genesis + `')`,
	} {
		if _, err := e.st.DB().Exec(q); err == nil {
			t.Errorf("%s: no error", q)
		}
	}

	for _, tc := range []struct {
		name   string
		sql    []string
		where  string
		reason string
	}{
		{"event changed", []string{`DROP TRIGGER inbox_events_no_update`, `UPDATE inbox_events SET at = '2026-10-24T08:00:00Z' WHERE seq = 3`},
			"event 3", ReasonMACMismatch},
		{"event removed", []string{`DROP TRIGGER inbox_events_no_early_delete`, `DELETE FROM inbox_events WHERE seq = 2`},
			"event 3", ReasonGap},
		{"document row changed", []string{`DROP TRIGGER inbox_documents_no_update`, `UPDATE inbox_documents SET title = '{"de":"Andere"}'`},
			"document " + doc, ReasonDocumentMAC},
		{"delivery changed", []string{`DROP TRIGGER inbox_deliveries_set_once`, `UPDATE inbox_deliveries SET member_id = 'x' WHERE id = '` + d + `'`},
			"delivery " + d, ReasonDelivery},
		{"opened removed", []string{`DROP TRIGGER inbox_deliveries_set_once`, `UPDATE inbox_deliveries SET opened_at = NULL WHERE id = '` + d + `'`},
			"delivery " + d, ReasonDelivery},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, doc2, d2 := chainEnv(t)
			for _, q := range tc.sql {
				e.exec(strings.NewReplacer(doc, doc2, d, d2).Replace(q))
			}
			rep := e.verify()
			want := strings.NewReplacer(doc, doc2, d, d2).Replace(tc.where)
			if rep.Break == nil || rep.Break.Where != want || rep.Break.Reason != tc.reason {
				t.Fatalf("break = %+v, want %s %s", rep.Break, want, tc.reason)
			}
		})
	}

	t.Run("file changed", func(t *testing.T) {
		e, _, _ := chainEnv(t)
		tamper(t, e)
		rep := e.verify()
		if rep.Break == nil || !strings.HasPrefix(rep.Break.Where, "file ") || rep.Break.Reason != ReasonFileMismatch {
			t.Fatalf("break = %+v", rep.Break)
		}
	})
	t.Run("file missing", func(t *testing.T) {
		e, _, _ := chainEnv(t)
		if err := removeFile(filepath.Join(e.dir, e.files()[0])); err != nil {
			t.Fatal(err)
		}
		if rep := e.verify(); rep.Break == nil || rep.Break.Reason != ReasonFileMissing {
			t.Fatalf("break = %+v", rep.Break)
		}
	})
	t.Run("event inserted", func(t *testing.T) {
		e, _, _ := chainEnv(t)
		e.exec(`DROP TRIGGER inbox_events_seq_in_order`)
		e.exec(`DROP TRIGGER inbox_events_no_update`)
		e.exec(`DROP TRIGGER inbox_events_no_early_delete`)
		// Move the last event up by one and put a forged one in its place.
		e.exec(`INSERT INTO inbox_events (seq, prev, at, event, document_id, delivery_id, member_id, details, retain_until, mac)
			SELECT seq + 1, prev, at, event, document_id, delivery_id, member_id, details, retain_until, mac FROM inbox_events WHERE seq = 8`)
		e.exec(`UPDATE inbox_events SET mac = '` + strings.Repeat("a", 64) + `', event = 'purge' WHERE seq = 8`)
		if rep := e.verify(); rep.Break == nil || rep.Break.Where != "event 8" || rep.Break.Reason != ReasonMACMismatch {
			t.Fatalf("break = %+v", rep.Break)
		}
	})
	t.Run("wrong key", func(t *testing.T) {
		e, _, _ := chainEnv(t)
		other := make([]byte, KeySize)
		rep, err := Verify(t.Context(), e.st.DB(), other, e.dir)
		if err != nil || rep.Break == nil {
			t.Fatalf("verify with another key: %+v, %v", rep.Break, err)
		}
	})
}

func TestRanges(t *testing.T) {
	if got := formatRanges([]int64{1, 2, 3, 5, 7, 8}); got != "1-3,5,7-8" {
		t.Fatalf("formatRanges = %s", got)
	}
	ivs, ok := parseRanges("1-3,5,7-8", 9)
	if !ok || len(ivs) != 3 {
		t.Fatalf("parseRanges = %v %v", ivs, ok)
	}
	m := merge(append(ivs, interval{4, 4}))
	if len(m) != 2 || !covered(m, 1, 5) || covered(m, 5, 7) || !covered(m, 7, 8) || covered(m, 9, 9) {
		t.Fatalf("merged = %v", m)
	}
	for _, bad := range []string{"0", "3-1", "x", "1-", "9", "1-9"} {
		if _, ok := parseRanges(bad, 9); ok {
			t.Errorf("parseRanges(%q) accepted", bad)
		}
	}
}
