package vosconform

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/sdk/contracts"
)

const text = `{"de":"Text","en":"text"}`

func record(id string) string {
	return `{"id":"` + id + `","storage":"messages","purpose":` + text + `,"data_categories":` + text +
		`,"data_subjects":` + text + `,"legal_basis":` + text + `,"retention":` + text + `,"retention_days":30,"recipients":` + text + `}`
}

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

		{"erase", Erase, `{"contract":"vos-erase.v1","module":"imkerei","status":"erased","retained":[]}`, true},
		{"erase with retained", Erase, `{"contract":"vos-erase.v1","module":"imkerei","status":"erased","retained":["medicine_record_holds"]}`, true},
		{"erase without retained", Erase, `{"contract":"vos-erase.v1","module":"imkerei","status":"erased"}`, false},
		{"erase with status ok", Erase, `{"contract":"vos-erase.v1","module":"imkerei","status":"ok","retained":[]}`, false},
		{"erase with retained twice", Erase, `{"contract":"vos-erase.v1","module":"imkerei","status":"erased","retained":["a","a"]}`, false},
		{"erase without contract", Erase, `{"module":"imkerei","status":"erased","retained":[]}`, false},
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
}

// TestSchemas: every vos schema is JSON Schema 2020-12 with its $id under
// sdk/contracts/ and only keywords Validate applies.
func TestSchemas(t *testing.T) {
	for _, name := range []string{Export, Erase, Records, Error} {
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
		if s.Schema != "https://json-schema.org/draft/2020-12/schema" || s.ID != "https://codeberg.org/oerm/vereinos/sdk/contracts/"+name+".json" {
			t.Errorf("%s: $schema %q, $id %q", name, s.Schema, s.ID)
		}
		if _, err := load(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestImports: the package is part of the contract; modules import it, so
// it must not import the core or a module.
func TestImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no Go files: %v", err)
	}
	for _, f := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if strings.HasPrefix(path, "codeberg.org/oerm/vereinos/") && !strings.HasPrefix(path, "codeberg.org/oerm/vereinos/sdk/") {
				t.Errorf("%s imports %s", f, path)
			}
			// The core links this package: testing belongs in conformtest.
			if path == "testing" && !strings.HasSuffix(f, "_test.go") {
				t.Errorf("%s imports testing", f)
			}
		}
	}
}
