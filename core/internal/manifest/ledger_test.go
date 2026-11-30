package manifest

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const withLedger = `{
  "id": "xx",
  "version": "2026.12.0",
  "name": {"en": "X"},
  "image": "codeberg.org/oerm/vereinos-xx",
  "permissions": [],
  "provides": {
    "rights": ["xx.lesen"],
    "ledger": {"kinds": [
      {"kind": "fees.collection", "name": {"de": "Einzug", "en": "Collection"}, "personal": false},
      {"kind": "fees.return", "name": {"de": "Rückgabe", "en": "Return"}, "personal": true}
    ]}
  },
  "resources": {"memory_mb": 64, "cpu": 0.5}
}`

// ledgerCases change withLedger; wantErr is empty for a valid manifest.
// schema is false where the editor schema cannot see the problem.
var ledgerCases = []struct {
	name, from, to, wantErr string
	schema                  bool
}{
	{"valid", "", "", "", true},
	{"with the permission to read", `"permissions": []`, `"permissions": ["core.ledger.read"]`, "", true},
	{"one kind", `,
      {"kind": "fees.return", "name": {"de": "Rückgabe", "en": "Return"}, "personal": true}`, ``, "", true},
	{"single part", `"fees.collection"`, `"collection"`, "", true},
	{"dash", `"fees.collection"`, `"fees.sepa-collection"`, "", true},
	{"no kinds", `
      {"kind": "fees.collection", "name": {"de": "Einzug", "en": "Collection"}, "personal": false},
      {"kind": "fees.return", "name": {"de": "Rückgabe", "en": "Return"}, "personal": true}
    `, ``, "provides.ledger.kinds: 1–10 kinds, got 0", true},
	{"eleven kinds", `{"kind": "fees.return", "name": {"de": "Rückgabe", "en": "Return"}, "personal": true}`, elevenKinds(), "provides.ledger.kinds: 1–10 kinds, got 11", true},
	{"kind twice", `"fees.return"`, `"fees.collection"`, `kind "fees.collection" is listed twice`, false},
	{"uppercase kind", `"fees.collection"`, `"Fees.collection"`, `kind "Fees.collection": 1–64 characters`, true},
	{"kind with a digit first", `"fees.collection"`, `"1fees"`, `kind "1fees"`, true},
	{"empty part", `"fees.collection"`, `"fees..collection"`, `kind "fees..collection"`, true},
	{"underscore", `"fees.collection"`, `"fees_collection"`, `kind "fees_collection"`, true},
	{"long kind", `"fees.collection"`, `"` + strings.Repeat("a", 65) + `"`, "1–64 characters", true},
	{"without personal", `, "personal": true}`, `}`, `kind "fees.return": personal is required`, true},
	{"personal as text", `"personal": true`, `"personal": "yes"`, "manifest:", true},
	{"without a German name", `"de": "Rückgabe", `, ``, `kind "fees.return": the name in "de"`, true},
	{"another language", `"en": "Return"}`, `"en": "Return", "fr": "Retour"}`, `names in de and en only, not "fr"`, true},
	{"bidi override in a name", `"Rückgabe"`, `"R‮ckgabe"`, `kind "fees.return": the name in "de"`, true},
	{"zero width space in a name", `"Return"`, `"Re​turn"`, `kind "fees.return": the name in "en"`, true},
	{"blank name", `"Return"`, `"  "`, `kind "fees.return": the name in "en"`, true},
	{"unknown field", `, "personal": true}`, `, "personal": true, "right": "xx.lesen"}`, "manifest:", true},
}

func elevenKinds() string {
	var parts []string
	for _, k := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"} {
		parts = append(parts, `{"kind": "fees.`+k+`", "name": {"de": "A", "en": "A"}, "personal": false}`)
	}
	return strings.Join(append(parts, `{"kind": "fees.return", "name": {"de": "Rückgabe", "en": "Return"}, "personal": true}`), ",\n")
}

func TestLedger(t *testing.T) {
	if !CorePermissions[LedgerRead] {
		t.Fatalf("CorePermissions[%s] = false", LedgerRead)
	}
	for _, tc := range ledgerCases {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(withLedger, tc.from, tc.to, 1)
			if tc.from != "" && src == withLedger {
				t.Fatalf("%q not found", tc.from)
			}
			m, err := Parse([]byte(src))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if tc.name == "valid" {
					if got := m.Provides.Ledger.KindNames(); !slices.Equal(got, []string{"fees.collection", "fees.return"}) {
						t.Fatalf("kinds = %v", got)
					}
					if k := m.Provides.Ledger.Kinds[1]; k.Personal == nil || !*k.Personal || k.Name["de"] != "Rückgabe" {
						t.Fatalf("second kind = %+v", k)
					}
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
	var none *Ledger
	if none.KindNames() != nil {
		t.Fatal("KindNames of no ledger")
	}
}

// ValidLedgerKinds judges the kinds of every case of ledgerCases like
// Parse, except an empty list, which stands for no provides.ledger in
// the catalog. Cases whose JSON does not decode are no list of kinds.
func TestValidLedgerKinds(t *testing.T) {
	for _, tc := range ledgerCases {
		t.Run(tc.name, func(t *testing.T) {
			var doc struct {
				Provides struct {
					Ledger json.RawMessage `json:"ledger"`
				} `json:"provides"`
			}
			if err := json.Unmarshal([]byte(strings.Replace(withLedger, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			dec := json.NewDecoder(bytes.NewReader(doc.Provides.Ledger))
			dec.DisallowUnknownFields()
			var l Ledger
			if err := dec.Decode(&l); err != nil {
				if !strings.HasPrefix(tc.wantErr, "manifest:") {
					t.Fatalf("decoding: %v", err)
				}
				return
			}
			kinds := l.Kinds
			want := tc.wantErr == "" || len(kinds) == 0
			if got := ValidLedgerKinds(kinds); got != want {
				t.Fatalf("ValidLedgerKinds = %v, want %v", got, want)
			}
		})
	}
	if !ValidLedgerKinds(nil) {
		t.Fatal("no kinds refused")
	}
}

// The editor schema accepts and refuses the same provides.ledger as the
// core, as far as a schema can tell.
func TestSchemaMatchesLedger(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, tc := range ledgerCases {
		if !tc.schema {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(withLedger, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != (tc.wantErr == "") {
				t.Fatalf("schema ok = %v, core ok = %v: %v", ok, tc.wantErr == "", problems)
			}
		})
	}
}

// The files in sdk/testdata/ledger are the same scripts/check runs vos
// module validate on.
func TestLedgerTestdata(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "sdk", "testdata", "ledger")
	for _, tc := range []struct{ file, wantErr string }{
		{filepath.Join("ok", "source.json"), ""},
		{filepath.Join("ok", "reader.json"), ""},
		{filepath.Join("refused", "duplicate-kind.json"), `kind "fees.collection" is listed twice`},
		{filepath.Join("refused", "eleven-kinds.json"), "provides.ledger.kinds: 1–10 kinds, got 11"},
		{filepath.Join("refused", "without-personal.json"), `kind "fees.return": personal is required`},
		{filepath.Join("refused", "format-in-name.json"), `kind "fees.return": the name in "de"`},
	} {
		t.Run(tc.file, func(t *testing.T) {
			m, err := Load(filepath.Join(dir, tc.file))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Load: %v", err)
				}
				if m.ID == "finanzen" && !slices.Equal(m.Permissions, []string{LedgerRead}) {
					t.Fatalf("permissions %v", m.Permissions)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Load = %v, want %q", err, tc.wantErr)
			}
		})
	}
	matches, err := filepath.Glob(filepath.Join(dir, "*", "*.json"))
	if err != nil || len(matches) != 6 {
		t.Fatalf("testdata %v: %v", matches, err)
	}
}
