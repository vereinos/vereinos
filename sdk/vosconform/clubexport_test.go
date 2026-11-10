package vosconform

import (
	"strings"
	"testing"
)

func page(rows, next string) string {
	return `{"contract":"vos-club-export.v1","module":"imkerei","kind":"hives","total":2,"rows":` + rows + `,"next":` + next + `}`
}

func TestValidateClubExport(t *testing.T) {
	tests := []struct {
		name, body string
		valid      bool
	}{
		{"page", page(`[["Stand 1","Anna",3,true],["Stand 2",null,1.5,false]]`, `"c2.x~_-"`), true},
		{"last page", page(`[["a","b",1,true]]`, `null`), true},
		{"no rows", page(`[]`, `null`), true},
		{"wrong contract", strings.Replace(page(`[]`, `null`), "vos-club-export.v1", "vos-club-export.v2", 1), false},
		{"other module", strings.Replace(page(`[]`, `null`), `"imkerei"`, `"chat"`, 1), false},
		{"other kind", strings.Replace(page(`[]`, `null`), `"hives"`, `"treatments"`, 1), false},
		{"too few cells", page(`[["a","b",1]]`, `null`), false},
		{"too many cells", page(`[["a","b",1,true,"x"]]`, `null`), false},
		{"object as cell", page(`[["a",{"x":1},1,true]]`, `null`), false},
		{"array as cell", page(`[["a",["x"],1,true]]`, `null`), false},
		{"row not an array", page(`[{"apiary":"a"}]`, `null`), false},
		{"string of 4096 characters", page(`[["`+strings.Repeat("ä", 4096)+`","b",1,true]]`, `null`), true},
		{"string too long", page(`[["`+strings.Repeat("a", 4097)+`","b",1,true]]`, `null`), false},
		{"invalid next", page(`[]`, `"a/b"`), false},
		{"empty next", page(`[]`, `""`), false},
		{"next too long", page(`[]`, `"`+strings.Repeat("a", 257)+`"`), false},
		{"next missing", `{"contract":"vos-club-export.v1","module":"imkerei","kind":"hives","total":0,"rows":[]}`, false},
		{"negative total", strings.Replace(page(`[]`, `null`), `"total":2`, `"total":-1`, 1), false},
		{"fractional total", strings.Replace(page(`[]`, `null`), `"total":2`, `"total":2.5`, 1), false},
		{"extra field", strings.Replace(page(`[]`, `null`), `"total"`, `"subject":"x","total"`, 1), false},
		{"1001 rows", page(`[`+strings.TrimSuffix(strings.Repeat(`["a","b",1,true],`, 1001), ",")+`]`, `null`), false},
		{"not JSON", `{"contract"`, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateClubExport([]byte(tc.body), "imkerei", "hives", 4)
			if (err == nil) != tc.valid {
				t.Fatalf("ValidateClubExport = %v, want valid %v", err, tc.valid)
			}
			if err != nil && (strings.Contains(err.Error(), "Anna") || strings.Contains(err.Error(), "Stand")) {
				t.Fatalf("error holds a value: %v", err)
			}
		})
	}
	big := []byte(page(`[["`+strings.Repeat("a", MaxClubExportPage)+`","b",1,true]]`, `null`))
	if err := ValidateClubExport(big, "imkerei", "hives", 4); err == nil || !strings.Contains(err.Error(), "bytes") {
		t.Fatalf("page over 4 MiB: %v", err)
	}
}
