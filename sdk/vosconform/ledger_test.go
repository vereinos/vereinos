package vosconform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readLedgerExample(t *testing.T, dir, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "testdata", "vos-ledger", dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// The examples under sdk/testdata/vos-ledger: the valid ones pass the
// schema of their contract, each invalid one breaks one rule.
func TestLedgerExamples(t *testing.T) {
	for _, tc := range []struct {
		dir, file, contract, wantErr string
	}{
		{"valid", "feed.json", Ledger, ""},
		{"valid", "ids.json", LedgerIDs, ""},
		{"valid", "sources.json", LedgerSources, ""},
		{"invalid", "feed-unknown-field.json", Ledger, "$.entries[0]: a property not in the contract"},
		{"invalid", "feed-text-141.json", Ledger, "$.entries[1].text: longer than 140"},
		{"invalid", "feed-amount-zero.json", Ledger, "$.entries[1].amount_cents: below 1"},
		{"invalid", "feed-direction-in.json", Ledger, "$.entries[1].direction: not one of the allowed values"},
		{"invalid", "feed-without-epoch.json", Ledger, "$: epoch missing"},
		{"invalid", "ids-without-epoch.json", LedgerIDs, "$: epoch missing"},
		{"invalid", "ids-unknown-field.json", LedgerIDs, "$.ids[0]: a property not in the contract"},
		{"invalid", "sources-unknown-field.json", LedgerSources, "$.sources[0]: a property not in the contract"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			body := readLedgerExample(t, tc.dir, tc.file)
			err := Validate(tc.contract, body)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Validate = %v, want %q in it", err, tc.wantErr)
			}
			for _, v := range []string{"DE02", "xxxx", "unix:"} {
				if strings.Contains(err.Error(), v) {
					t.Fatalf("error holds a value: %v", err)
				}
			}
		})
	}
	files, err := filepath.Glob(filepath.Join("..", "testdata", "vos-ledger", "*", "*.json"))
	if err != nil || len(files) != 11 {
		t.Fatalf("examples %v: %v", files, err)
	}
}

// ledgerDoc is the valid example feed as a map a case changes.
func ledgerDoc(t *testing.T, name string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(readLedgerExample(t, "valid", name), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func entries(doc map[string]any, key string) []any { return doc[key].([]any) }

func item(doc map[string]any, key string, i int) map[string]any {
	return entries(doc, key)[i].(map[string]any)
}

var ledgerKinds = []string{"fees.collection", "fees.return"}

func TestValidateLedger(t *testing.T) {
	for _, tc := range []struct {
		name         string
		change       func(doc map[string]any)
		after, limit int
		raw          string
		wantErr      string
	}{
		{"valid", func(map[string]any) {}, 0, 200, "", ""},
		{"valid, exactly limit", func(map[string]any) {}, 0, 3, "", ""},
		{"valid after 1", func(d map[string]any) { d["entries"] = entries(d, "entries")[1:] }, 1, 200, "", ""},
		{"valid, empty after head", func(d map[string]any) { d["entries"] = []any{} }, 3, 200, "", ""},
		{"valid, empty after a lower head", func(d map[string]any) { d["entries"] = []any{} }, 9, 200, "", ""},
		{"valid reverses", func(d map[string]any) { item(d, "entries", 2)["reverses"] = item(d, "entries", 0)["id"] }, 0, 200, "", ""},
		{"too large", nil, 0, 200, `{"x":"` + strings.Repeat("a", MaxLedgerAnswer) + `"}`, "more than 262144 bytes"},
		{"not JSON", nil, 0, 200, `{"contract"`, "invalid JSON"},
		{"other module", func(d map[string]any) { d["module"] = "chat" }, 0, 200, "", "$.module: not the module asked"},
		{"falling seq", func(d map[string]any) { item(d, "entries", 2)["seq"] = 1.0 }, 0, 200, "", "$.entries[2].seq: not above the seq before"},
		{"seq twice", func(d map[string]any) { item(d, "entries", 1)["seq"] = 1.0 }, 0, 200, "", "$.entries[1].seq: not above the seq before"},
		{"seq at after", func(map[string]any) {}, 1, 200, "", "$.entries[0].seq: not above after"},
		{"seq above head", func(d map[string]any) { d["head"] = 2.0 }, 0, 200, "", "$.entries[2].seq: above head"},
		{"more than limit", func(map[string]any) {}, 0, 2, "", "$.entries: more than limit entries"},
		{"unknown kind", func(d map[string]any) { item(d, "entries", 1)["kind"] = "geheim.art" }, 0, 200, "", "$.entries[1].kind: not a kind of provides.ledger"},
		{"control character", func(d map[string]any) { item(d, "entries", 1)["text"] = "Geheim\u0007" }, 0, 200, "", "$.entries[1].text: control or format character"},
		{"line feed", func(d map[string]any) { item(d, "entries", 1)["text"] = "Geheim\nzwei" }, 0, 200, "", "$.entries[1].text: control or format character"},
		{"bidi override", func(d map[string]any) { item(d, "entries", 1)["text"] = "Geheim‮" }, 0, 200, "", "$.entries[1].text: control or format character"},
		{"zero width space", func(d map[string]any) { item(d, "entries", 1)["text"] = "Ge​heim" }, 0, 200, "", "$.entries[1].text: control or format character"},
		{"30 February", func(d map[string]any) { item(d, "entries", 1)["date"] = "2026-02-30" }, 0, 200, "", "$.entries[1].date: not a calendar date"},
		{"month 13", func(d map[string]any) { item(d, "entries", 1)["date"] = "2026-13-01" }, 0, 200, "", "$.entries[1].date: not a calendar date"},
		{"reverses itself", func(d map[string]any) { item(d, "entries", 0)["reverses"] = item(d, "entries", 0)["id"] }, 0, 200, "", "$.entries[0].reverses: the entry itself"},
		{"id and rev twice", func(d map[string]any) { item(d, "entries", 2)["rev"] = 1.0 }, 0, 200, "", "$.entries[2]: id and rev appear twice"},
		{"fraction", func(d map[string]any) { item(d, "entries", 0)["seq"] = 0.5 }, 0, 200, "", "$.entries[0].seq"},
		{"text of 141", func(d map[string]any) { item(d, "entries", 0)["text"] = strings.Repeat("G", 141) }, 0, 200, "", "$.entries[0].text: longer than 140"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(tc.raw)
			if tc.change != nil {
				doc := ledgerDoc(t, "feed.json")
				tc.change(doc)
				var err error
				if body, err = json.Marshal(doc); err != nil {
					t.Fatal(err)
				}
			}
			err := ValidateLedger(body, "beitraege", ledgerKinds, int64(tc.after), tc.limit)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateLedger = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("ValidateLedger = %v, want %q in it", err, tc.wantErr)
			}
			noValue(t, err)
		})
	}
}

func TestValidateLedgerIDs(t *testing.T) {
	for _, tc := range []struct {
		name         string
		change       func(doc map[string]any)
		year         int
		after, limit int
		raw          string
		wantErr      string
	}{
		{"valid", func(map[string]any) {}, 2026, 0, 2000, "", ""},
		{"valid, exactly limit", func(map[string]any) {}, 2026, 0, 3, "", ""},
		{"valid, empty", func(d map[string]any) { d["ids"] = []any{} }, 2026, 3, 2000, "", ""},
		{"too large", nil, 2026, 0, 2000, `{"x":"` + strings.Repeat("a", MaxLedgerAnswer) + `"}`, "more than 262144 bytes"},
		{"other module", func(d map[string]any) { d["module"] = "chat" }, 2026, 0, 2000, "", "$.module: not the module asked"},
		{"other year", func(map[string]any) {}, 2025, 0, 2000, "", "$.year: not the year asked"},
		{"year 1999", func(d map[string]any) { d["year"] = 1999.0 }, 1999, 0, 2000, "", "$.year: below 2000"},
		{"falling seq", func(d map[string]any) { item(d, "ids", 2)["seq"] = 1.0 }, 2026, 0, 2000, "", "$.ids[2].seq: not above the seq before"},
		{"seq twice", func(d map[string]any) { item(d, "ids", 1)["seq"] = 1.0 }, 2026, 0, 2000, "", "$.ids[1].seq: not above the seq before"},
		{"seq at after", func(map[string]any) {}, 2026, 1, 2000, "", "$.ids[0].seq: not above after"},
		{"more than limit", func(map[string]any) {}, 2026, 0, 2, "", "$.ids: more than limit IDs"},
		{"id and rev twice", func(d map[string]any) { item(d, "ids", 2)["rev"] = 1.0 }, 2026, 0, 2000, "", "$.ids[2]: id and rev appear twice"},
		{"unknown field", func(d map[string]any) { item(d, "ids", 0)["text"] = "Geheim" }, 2026, 0, 2000, "", "$.ids[0]: a property not in the contract"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(tc.raw)
			if tc.change != nil {
				doc := ledgerDoc(t, "ids.json")
				tc.change(doc)
				var err error
				if body, err = json.Marshal(doc); err != nil {
					t.Fatal(err)
				}
			}
			err := ValidateLedgerIDs(body, "beitraege", tc.year, int64(tc.after), tc.limit)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateLedgerIDs = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("ValidateLedgerIDs = %v, want %q in it", err, tc.wantErr)
			}
			noValue(t, err)
		})
	}
}

// noValue fails if err quotes a value the cases put into a body.
func noValue(t *testing.T, err error) {
	t.Helper()
	for _, v := range []string{"Geheim", "GGGG", "geheim", "chat", "2026-02-30", "2026-13", "0b6f6c8e", "6d1c2a94", "aaaa"} {
		if strings.Contains(err.Error(), v) {
			t.Fatalf("error holds a value: %v", err)
		}
	}
}
