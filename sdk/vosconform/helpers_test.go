package vosconform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The example answer under sdk/testdata passes; changes to it fail.
func TestValidateHelpers(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "testdata", "vos-helpers", "answer.json"))
	if err != nil {
		t.Fatal(err)
	}
	example := strings.TrimSpace(string(raw))
	for _, tc := range []struct {
		name, from, to string
		valid          bool
	}{
		{"example", "", "", true},
		{"empty", example, `{"helpers":[]}`, true},
		{"without guest", `,"guest":false}`, `}`, false},
		{"with note", `"guest":false}`, `"guest":false,"note":"Schwager"}`, false},
		{"with account id", `"guest":false}`, `"guest":false,"account_id":"x"}`, false},
		{"guest as string", `"guest":false`, `"guest":"no"`, false},
		{"empty sub", `"sub":"b7Q-Ef"`, `"sub":""`, false},
		{"other envelope", `{"helpers":`, `{"members":`, false},
		{"twice", `{"host":"Yt5-Gh","sub":"Zk9-Cd"`, `{"host":"3q2-Ab","sub":"b7Q-Ef"`, false},
		{"unsorted", `"host":"Yt5-Gh"`, `"host":"00-first"`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := example
			if tc.from != "" {
				body = strings.Replace(example, tc.from, tc.to, 1)
				if body == example {
					t.Fatalf("%q not found", tc.from)
				}
			}
			err := ValidateHelpers([]byte(body))
			if (err == nil) != tc.valid {
				t.Fatalf("err = %v, want valid %v", err, tc.valid)
			}
			if err != nil && (strings.Contains(err.Error(), "Tom") || strings.Contains(err.Error(), "Zk9")) {
				t.Fatalf("error holds a value: %v", err)
			}
		})
	}
}

func TestCheckGuestRights(t *testing.T) {
	for _, tc := range []struct {
		name, provides, wantErr string
	}{
		{"none", `{"rights":["x.lesen"]}`, ""},
		{"one", `{"rights":["x.lesen","x.helfen"],"guest_rights":["x.helfen"]}`, ""},
		{"not in rights", `{"rights":["x.lesen"],"guest_rights":["x.helfen"]}`, `"x.helfen" is not in provides.rights`},
		{"twice", `{"rights":["x.lesen","x.helfen"],"guest_rights":["x.helfen","x.helfen"]}`, "listed twice"},
		{"all", `{"rights":["x.lesen","x.helfen"],"guest_rights":["x.helfen","x.lesen"]}`, "must stay outside"},
		{"empty", `{"rights":["x.lesen"],"guest_rights":[]}`, "1–8 rights, got 0"},
		{"nine", `{"rights":["x.a","x.b","x.c","x.d","x.e","x.f","x.g","x.h","x.i","x.j"],"guest_rights":["x.a","x.b","x.c","x.d","x.e","x.f","x.g","x.h","x.i"]}`, "1–8 rights, got 9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckGuestRights([]byte(`{"id":"x","provides":` + tc.provides + `}`))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
	if err := CheckGuestRights([]byte(`{`)); err == nil {
		t.Fatal("broken manifest passed")
	}
}
