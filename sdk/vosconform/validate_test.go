package vosconform

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"vereinos.org/vereinos/sdk/contracts"
)

const text = `{"de":"Text","en":"text"}`

func record(id string) string {
	return `{"id":"` + id + `","storage":"messages","purpose":` + text + `,"data_categories":` + text +
		`,"data_subjects":` + text + `,"legal_basis":` + text + `,"retention":` + text + `,"retention_days":30,"recipients":` + text + `}`
}

// recordV2 is a record of vos-records.v2 with the given categories and
// transfers (JSON arrays).
func recordV2(id, categories, transfers string) string {
	return strings.TrimSuffix(record(id), "}") + `,"recipient_categories":` + categories + `,"third_country_transfers":` + transfers + `}`
}

// recordsV2 is a document of vos-records.v2 with the given toms and
// records.
func recordsV2(toms string, recs ...string) string {
	return `{"contract":"vos-records.v2","module":"imkerei","toms":` + toms + `,"records":[` + strings.Join(recs, ",") + `]}`
}

const transferGB = `{"country":"GB","recipient":` + text + `,"safeguard":"adequacy","details":` + text + `}`

func TestValidate(t *testing.T) {
	sha := strings.Repeat("ab", 32)
	tests := []struct {
		name, contract, body string
		valid                bool
	}{
		{"export", Export, `{"contract":"vos-export.v1","module":"chat","data":{"messages":[]}}`, true},
		{"export with files", Export, `{"contract":"vos-export.v1","module":"chat","data":{},"files":[{"id":"7","name":"a.pdf","type":"application/pdf","size":3,"sha256":"` + sha + `"}]}`, true},
		{"export without contract", Export, `{"module":"chat","data":{}}`, false},
		{"export of a wrong version", Export, `{"contract":"vos-export.v2","module":"chat","data":{}}`, false},
		{"export with another field in the envelope", Export, `{"contract":"vos-export.v1","module":"chat","data":{},"apiaries":[]}`, false},
		{"export with data not an object", Export, `{"contract":"vos-export.v1","module":"chat","data":[]}`, false},
		{"export with a file without hash", Export, `{"contract":"vos-export.v1","module":"chat","data":{},"files":[{"id":"7","name":"a","type":"t","size":3}]}`, false},
		{"export with a file id with dots inside", Export, `{"contract":"vos-export.v1","module":"chat","data":{},"files":[{"id":"a.b-1_c","name":"a","type":"t","size":3,"sha256":"` + sha + `"}]}`, true},
		{"export with a file id of one dot", Export, `{"contract":"vos-export.v1","module":"chat","data":{},"files":[{"id":".","name":"a","type":"t","size":3,"sha256":"` + sha + `"}]}`, false},
		{"export with a file id of two dots", Export, `{"contract":"vos-export.v1","module":"chat","data":{},"files":[{"id":"..","name":"a","type":"t","size":3,"sha256":"` + sha + `"}]}`, false},
		{"export with a file id with a leading dot", Export, `{"contract":"vos-export.v1","module":"chat","data":{},"files":[{"id":".hidden","name":"a","type":"t","size":3,"sha256":"` + sha + `"}]}`, false},
		{"export with a file id with a slash", Export, `{"contract":"vos-export.v1","module":"chat","data":{},"files":[{"id":"a/b","name":"a","type":"t","size":3,"sha256":"` + sha + `"}]}`, false},
		{"export with a file id as number", Export, `{"contract":"vos-export.v1","module":"chat","data":{},"files":[{"id":7,"name":"a","type":"t","size":3,"sha256":"` + sha + `"}]}`, false},
		{"export with an invalid module", Export, `{"contract":"vos-export.v1","module":"Chat","data":{}}`, false},
		{"export with two values", Export, `{"contract":"vos-export.v1","module":"chat","data":{}} {}`, false},
		{"export not JSON", Export, `{"contract"`, false},
		{"export for a member", Export, `{"contract":"vos-export.v1","module":"chat","subject_kind":"member","data":{}}`, true},
		{"export for an account", Export, `{"contract":"vos-export.v1","module":"chat","subject_kind":"account","data":{}}`, true},
		{"export with another subject_kind", Export, `{"contract":"vos-export.v1","module":"chat","subject_kind":"guest","data":{}}`, false},
		{"export with subject_kind not a string", Export, `{"contract":"vos-export.v1","module":"chat","subject_kind":null,"data":{}}`, false},

		{"erase", Erase, `{"contract":"vos-erase.v1","module":"imkerei","status":"erased","retained":[]}`, true},
		{"erase with retained", Erase, `{"contract":"vos-erase.v1","module":"imkerei","status":"erased","retained":["medicine_record_holds"]}`, true},
		{"erase without retained", Erase, `{"contract":"vos-erase.v1","module":"imkerei","status":"erased"}`, false},
		{"erase with status ok", Erase, `{"contract":"vos-erase.v1","module":"imkerei","status":"ok","retained":[]}`, false},
		{"erase with retained twice", Erase, `{"contract":"vos-erase.v1","module":"imkerei","status":"erased","retained":["a","a"]}`, false},
		{"erase without contract", Erase, `{"module":"imkerei","status":"erased","retained":[]}`, false},
		{"erase for a member", Erase, `{"contract":"vos-erase.v1","module":"imkerei","subject_kind":"member","status":"erased","retained":[]}`, true},
		{"erase for an account", Erase, `{"contract":"vos-erase.v1","module":"imkerei","subject_kind":"account","status":"erased","retained":[]}`, true},
		{"erase with another subject_kind", Erase, `{"contract":"vos-erase.v1","module":"imkerei","subject_kind":"Member","status":"erased","retained":[]}`, false},
		{"erase with another field", Erase, `{"contract":"vos-erase.v1","module":"imkerei","status":"erased","retained":[],"count":3}`, false},

		{"records", Records, `{"contract":"vos-records.v1","module":"chat","records":[` + record("messages") + `,` + record("files.content") + `]}`, true},
		{"records with retention_days null", Records, `{"contract":"vos-records.v1","module":"chat","records":[` + strings.Replace(record("a"), `"retention_days":30`, `"retention_days":null`, 1) + `]}`, true},
		{"records without contract", Records, `{"module":"chat","records":[]}`, false},
		{"records of a wrong version", Records, `{"contract":"vos-records.v0","module":"chat","records":[]}`, false},
		{"records with another field in the envelope", Records, `{"contract":"vos-records.v1","module":"chat","records":[],"purpose":` + text + `}`, false},
		{"records with de empty", Records, `{"contract":"vos-records.v1","module":"chat","records":[` + strings.Replace(record("a"), `"purpose":`+text, `"purpose":{"de":"","en":"text"}`, 1) + `]}`, false},
		{"records without en", Records, `{"contract":"vos-records.v1","module":"chat","records":[` + strings.Replace(record("a"), `"purpose":`+text, `"purpose":{"de":"Text"}`, 1) + `]}`, false},
		{"records with a record id twice", Records, `{"contract":"vos-records.v1","module":"chat","records":[` + record("a") + `,` + record("a") + `]}`, false},
		{"records with an invalid id", Records, `{"contract":"vos-records.v1","module":"chat","records":[` + record("A b") + `]}`, false},
		{"records with negative days", Records, `{"contract":"vos-records.v1","module":"chat","records":[` + strings.Replace(record("a"), `"retention_days":30`, `"retention_days":-1`, 1) + `]}`, false},
		{"records with days as fraction", Records, `{"contract":"vos-records.v1","module":"chat","records":[` + strings.Replace(record("a"), `"retention_days":30`, `"retention_days":1.5`, 1) + `]}`, false},
		{"records without retention_days", Records, `{"contract":"vos-records.v1","module":"chat","records":[` + strings.Replace(record("a"), `"retention_days":30,`, ``, 1) + `]}`, false},
		{"records with another field in a record", Records, `{"contract":"vos-records.v1","module":"chat","records":[` + strings.Replace(record("a"), `{"id"`, `{"name":"x","id"`, 1) + `]}`, false},

		{"records v2 with empty arrays", RecordsV2, recordsV2(`[]`, recordV2("a", `[]`, `[]`)), true},
		{"records v2 with filled arrays", RecordsV2, recordsV2(`[`+text+`,`+text+`]`,
			recordV2("map-tiles", `["third_party","internal"]`, `[`+transferGB+`,{"country":"US","recipient":`+text+`,"safeguard":"scc","details":`+text+`}]`),
			recordV2("b", `["internal","core","processor","third_party","authority"]`, `[]`)), true},
		{"records v2 without records", RecordsV2, recordsV2(`[]`), true},
		{"records v2 with an unknown category", RecordsV2, recordsV2(`[]`, recordV2("a", `["public"]`, `[]`)), false},
		{"records v2 with a category twice", RecordsV2, recordsV2(`[]`, recordV2("a", `["internal","internal"]`, `[]`)), false},
		{"records v2 with a country in lower case", RecordsV2, recordsV2(`[]`, recordV2("a", `[]`, `[`+strings.Replace(transferGB, `"GB"`, `"gb"`, 1)+`]`)), false},
		{"records v2 with a country of three letters", RecordsV2, recordsV2(`[]`, recordV2("a", `[]`, `[`+strings.Replace(transferGB, `"GB"`, `"GBR"`, 1)+`]`)), false},
		{"records v2 with an unknown safeguard", RecordsV2, recordsV2(`[]`, recordV2("a", `[]`, `[`+strings.Replace(transferGB, `"adequacy"`, `"consent"`, 1)+`]`)), false},
		{"records v2 with a transfer without details", RecordsV2, recordsV2(`[]`, recordV2("a", `[]`, `[`+strings.Replace(transferGB, `,"details":`+text, ``, 1)+`]`)), false},
		{"records v2 without toms", RecordsV2, `{"contract":"vos-records.v2","module":"imkerei","records":[]}`, false},
		{"records v2 with toms not in both languages", RecordsV2, recordsV2(`[{"de":"Text"}]`), false},
		{"records v2 without recipient_categories", RecordsV2, recordsV2(`[]`, strings.Replace(recordV2("a", `[]`, `[]`), `,"recipient_categories":[]`, ``, 1)), false},
		{"records v2 without third_country_transfers", RecordsV2, recordsV2(`[]`, strings.Replace(recordV2("a", `[]`, `[]`), `,"third_country_transfers":[]`, ``, 1)), false},
		{"records v2 with another field in a record", RecordsV2, recordsV2(`[]`, strings.Replace(recordV2("a", `[]`, `[]`), `{"id"`, `{"name":"x","id"`, 1)), false},
		{"records v2 with another field in the envelope", RecordsV2, strings.Replace(recordsV2(`[]`), `{"contract"`, `{"role":"processor","contract"`, 1), false},
		{"records v2 with a record id twice", RecordsV2, recordsV2(`[]`, recordV2("a", `[]`, `[]`), recordV2("a", `[]`, `[]`)), false},
		{"records v2 with six categories", RecordsV2, recordsV2(`[]`, recordV2("a", `["internal","core","processor","third_party","authority","internal"]`, `[]`)), false},
		{"records v2 named v1", Records, strings.Replace(recordsV2(`[]`, recordV2("a", `[]`, `[]`)), `vos-records.v2`, `vos-records.v1`, 1), false},
		{"records v1 named v2", RecordsV2, `{"contract":"vos-records.v2","module":"chat","records":[` + record("a") + `]}`, false},

		{"error", Error, `{"error":"subject_required"}`, true},
		{"error with a reason", Error, `{"error":"subject_required","message":"subject abc unknown"}`, false},
		{"error with an unknown code", Error, `{"error":"Not Found"}`, false},
		{"error of NestJS", Error, `{"statusCode":404,"message":"Not Found","error":"Not Found"}`, false},

		{"unknown contract", "vos-nothing.v1", `{}`, false},
		{"contract name with a path", "../go.mod", `{}`, false},
		// tile.v1 uses oneOf, which Validate does not know: it refuses
		// rather than pass the body unchecked.
		{"schema with an unsupported keyword", "tile.v1", `{"to":{"subject":"x"},"tile":null}`, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.contract, []byte(tc.body))
			if (err == nil) != tc.valid {
				t.Fatalf("Validate = %v, want valid %v", err, tc.valid)
			}
		})
	}
}

func TestRecordsContract(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"v1", `{"contract":"vos-records.v1","module":"chat","records":[]}`, Records},
		{"v2", recordsV2(`[]`), RecordsV2},
		{"v2 with a broken record", `{"contract":"vos-records.v2","records":[{}]}`, RecordsV2},
		{"v3", `{"contract":"vos-records.v3","module":"chat","records":[]}`, ""},
		{"export", `{"contract":"vos-export.v1"}`, ""},
		{"without contract", `{"module":"chat","records":[]}`, ""},
		{"contract as number", `{"contract":2}`, ""},
		{"array", `[]`, ""},
		{"not JSON", `{"contract":"vos-records.v2"`, ""},
		{"empty", ``, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RecordsContract([]byte(tc.body))
			if got != tc.want || (err == nil) != (tc.want != "") {
				t.Fatalf("RecordsContract = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
	_, err := RecordsContract([]byte(`{"contract":"secret-Xk2 Max Mustermann"}`))
	if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "Mustermann") {
		t.Fatalf("RecordsContract = %v", err)
	}
	_, err = RecordsContract([]byte(`{"secret-Xk2": Mustermann}`))
	if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "Mustermann") {
		t.Fatalf("RecordsContract = %v", err)
	}
}

// TestErrorsHoldNoValues: an error names place and rule, not the value.
func TestErrorsHoldNoValues(t *testing.T) {
	err := Validate(Error, []byte(`{"error":"subject pairwise-secret-Xk2 unknown"}`))
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("Validate = %v", err)
	}
	// An extra key in the envelope must not reach the message: the module
	// chooses it and the core may log the error.
	err = Validate(Export, []byte(`{"contract":"vos-export.v1","module":"chat","data":{},"secret-Xk2 Max Mustermann":1}`))
	if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "Mustermann") {
		t.Fatalf("Validate = %v", err)
	}
	// Neither an unknown category nor a country reaches the message.
	err = Validate(RecordsV2, []byte(recordsV2(`[]`, recordV2("a", `["secret-Xk2"]`, `[]`))))
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("Validate = %v", err)
	}
	err = Validate(RecordsV2, []byte(recordsV2(`[]`, recordV2("a", `[]`, `[`+strings.Replace(transferGB, `"GB"`, `"Mustermann"`, 1)+`]`))))
	if err == nil || strings.Contains(err.Error(), "Mustermann") {
		t.Fatalf("Validate = %v", err)
	}
}

// TestSchemas: every vos schema is JSON Schema 2020-12 with its $id under
// sdk/contracts/ and only keywords Validate applies.
func TestSchemas(t *testing.T) {
	for _, name := range []string{Export, Erase, Records, RecordsV2, Error, ClubExport, MCPTool, Helpers, "vos-departments.v1", "vos-memberships.v1", ImportRows, ImportCheck, ImportSave, "vos-register.v1", "vos-address.v1", "vos-club.v1", "mail-message.v1", "mail-status.v1"} {
		raw, err := contracts.FS.ReadFile(name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var s struct {
			Schema string `json:"$schema"`
			ID     string `json:"$id"`
		}
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if s.Schema != "https://json-schema.org/draft/2020-12/schema" || s.ID != "https://vereinos.org/vereinos/sdk/contracts/"+name+".json" {
			t.Errorf("%s: $schema %q, $id %q", name, s.Schema, s.ID)
		}
		if _, err := load(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestImports: the package and conformtest are part of the contract;
// modules import them, so they must not import the core or a module.
func TestImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no Go files: %v", err)
	}
	sub, err := filepath.Glob(filepath.Join("conformtest", "*.go"))
	if err != nil || len(sub) == 0 {
		t.Fatalf("no Go files in conformtest: %v", err)
	}
	files = append(files, sub...)
	for _, f := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if strings.HasPrefix(path, "vereinos.org/vereinos/") && !strings.HasPrefix(path, "vereinos.org/vereinos/sdk/") {
				t.Errorf("%s imports %s", f, path)
			}
			// The core links this package: testing belongs in conformtest.
			if path == "testing" && !strings.HasSuffix(f, "_test.go") && filepath.Dir(f) == "." {
				t.Errorf("%s imports testing", f)
			}
		}
	}
}

// TestRecordsV2KeepsV1: vos-records.v2 has every property of v1 with the
// same schema, so a module moves up by adding fields only.
func TestRecordsV2KeepsV1(t *testing.T) {
	v1, err := load(Records)
	if err != nil {
		t.Fatal(err)
	}
	v2, err := load(RecordsV2)
	if err != nil {
		t.Fatal(err)
	}
	recordProps := func(root map[string]any) map[string]any {
		items := root["properties"].(map[string]any)["records"].(map[string]any)["items"].(map[string]any)
		return items["properties"].(map[string]any)
	}
	p1, p2 := recordProps(v1), recordProps(v2)
	for name, s1 := range p1 {
		s2, ok := p2[name].(map[string]any)
		if !ok {
			t.Errorf("record property %s missing in v2", name)
			continue
		}
		delete(s2, "description")
		s1 := s1.(map[string]any)
		delete(s1, "description")
		if !reflect.DeepEqual(s1, s2) {
			t.Errorf("record property %s differs: %v, %v", name, s1, s2)
		}
	}
	if !reflect.DeepEqual(v1["$defs"].(map[string]any)["text"], v2["$defs"].(map[string]any)["text"]) {
		t.Error("$defs/text differs")
	}
}
