package clubimport

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"vereinos.org/vereinos/sdk/vostable"
)

func TestSuggest(t *testing.T) {
	tests := []struct {
		name   string
		header []string
		want   string
	}{
		{"German", []string{"Vorname", "Nachname", "Eintritt"}, "map[family_name:Nachname given_name:Vorname joined_on:Eintritt]"},
		{"own export", []string{"given_name", "family_name", "joined_on", "left_on", "status", "id"},
			"map[family_name:family_name given_name:given_name id:id joined_on:joined_on left_on:left_on status:status]"},
		{"member id", []string{"Mitglieds-ID", "Vorname", "Name", "Eintritt"}, "map[family_name:Name given_name:Vorname id:Mitglieds-ID joined_on:Eintritt]"},
		{"spelling and unknown columns", []string{"Nr.", "VOR-NAME", "Name", "Mitglied seit", "Austrittsdatum", "Bemerkung", "Beruf"},
			"map[family_name:Name given_name:VOR-NAME joined_on:Mitglied seit left_on:Austrittsdatum]"},
		{"first of two candidates", []string{"Familienname", "Name", "First Name", "Vorname"},
			"map[family_name:Familienname given_name:First Name]"},
		{"English", []string{"First name", "Last name", "Joined", "Left", "Status"},
			"map[family_name:Last name given_name:First name joined_on:Joined left_on:Left status:Status]"},
		{"nothing known", []string{"a", "b", ""}, "map[]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fmt.Sprint(Suggest(MemberTargets, tt.header)); got != tt.want {
				t.Fatalf("Suggest(%q) = %s, want %s", tt.header, got, tt.want)
			}
		})
	}
}

func TestKnownHeader(t *testing.T) {
	for h, want := range map[string]bool{
		"Vorname": true, "VOR-NAME": true, "Mitglied seit": true, "status": true,
		"E-Mail": true, "PLZ": true, "Straße": true, "Anna": false, "Beruf": false, "": false, "01.02.1980": false,
	} {
		if got := KnownHeader(h); got != want {
			t.Errorf("KnownHeader(%q) = %v, want %v", h, got, want)
		}
	}
}

func TestParseDate(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"", "", true},
		{"2024-02-29", "2024-02-29", true},
		{"01.02.2024", "2024-02-01", true},
		{"1.2.2024", "2024-02-01", true},
		{"31.02.2024", "2024-02-31", true}, // members refuses the day
		{"2024/02/01", "2024/02/01", false},
		{"01.02.24", "01.02.24", false},
		{"Februar 2024", "Februar 2024", false},
	}
	for _, tt := range tests {
		if got, ok := parseDate(tt.in); got != tt.want || ok != tt.ok {
			t.Errorf("parseDate(%q) = %q, %v, want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestUndefuse(t *testing.T) {
	for in, want := range map[string]string{"'=1+1": "=1+1", "'-Anna": "-Anna", "'@x": "@x", "O'Brien": "O'Brien", "'Anna": "'Anna", "'": "'"} {
		if got := undefuse(in); got != want {
			t.Errorf("undefuse(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCut(t *testing.T) {
	long := strings.Repeat("ä", MaxCell)
	for _, tt := range []struct{ in, want string }{
		{"", ""},
		{"Anna", "Anna"},
		{long, long},
		{long + "ö", long + "…"},
		{long + strings.Repeat("ö", 1<<20), long + "…"},
	} {
		if got := cut([]string{tt.in})[0]; got != tt.want {
			t.Errorf("cut(%d bytes) = %d bytes, want %d", len(tt.in), len(got), len(tt.want))
		}
	}
}

// The rows of one file, each with what the preview says about it.
func TestAnalyze(t *testing.T) {
	e := newEnv(t)
	e.add("Erika", "Muster", "2020-01-01", "")
	left, expired, future := year(-1)+"-06-30", year(-4)+"-12-31", year(1)+"-01-31"
	long := strings.Repeat("x", MaxCell+1)
	file := strings.Join([]string{
		"Vorname;Nachname;Eintritt;Austritt;Status;Bemerkung",
		"Erika;MUSTER;01.01.2020;;aktiv;schon da",         // 2 existing
		"Max;Muster;2021-03-04;" + left + ";ausgetreten;", // 3 new
		"Anna;Beispiel;31.02.2024;;;",                     // 4 invalid date
		"Otto;Beispiel;2010-01-01;" + expired + ";left;",  // 5 retention
		"Ida;Beispiel;2020-01-01;;left;",                  // 6 status without date
		"Ida;Beispiel;2020-01-01;" + future + ";active;",  // 7 the person of line 6 again
		"max ; muster;04.03.2021;" + left + ";;",          // 8 twice in the file
		";Beispiel;2020-01-01;;offen;" + long,             // 9 two errors; long unmapped cell is fine
		long + ";Beispiel;2020-01-01;;;",                  // 10 cell too long
		"Eva;Beispiel;2020-01-01;2019-01-01;;",            // 11 left before joined
		"Paul;Beispiel;2020-01-01;" + left + ";active;",   // 12 status contradicts the date
	}, "\n")
	tab, err := vostable.ReadCSV([]byte(file), 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.s.Analyze(context.Background(), tab, Input{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Rows != 11 || p.New != 1 || p.Existing != 1 || p.Invalid != 9 || len(p.Missing) != 0 {
		t.Fatalf("rows %d new %d existing %d invalid %d missing %v", p.Rows, p.New, p.Existing, p.Invalid, p.Missing)
	}
	var got []string
	for _, re := range p.Errors {
		got = append(got, fmt.Sprintf("%d %s %s", re.Line, re.Field, re.Code))
	}
	want := []string{
		"4 joined_on invalid_date",
		"5 left_on retention_expired",
		"6 status status_conflict",
		"7  duplicate_in_file",
		"8  duplicate_in_file",
		"9 given_name required",
		"9 status invalid_status",
		"10 given_name cell_too_long",
		"11 left_on before_joined",
		"12 status status_conflict",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("errors:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if cells := p.Errors[7].Cells; len([]rune(cells[0])) != MaxCell+1 || !strings.HasSuffix(cells[0], "…") {
		t.Fatalf("long cell not cut: %d characters", len([]rune(cells[0])))
	}
	if len(p.Sample) != SampleRows || p.Sample[0][0] != "Erika" {
		t.Fatalf("sample = %q", p.Sample)
	}

	// A digest depends on mapping and mapped values, not on other columns.
	again := strings.Replace(file, "schon da", "anders", 1)
	tab2, _ := vostable.ReadCSV([]byte(again), 0)
	p2, _ := e.s.Analyze(context.Background(), tab2, Input{})
	changed := strings.Replace(file, "Anna", "Anne", 1)
	tab3, _ := vostable.ReadCSV([]byte(changed), 0)
	p3, _ := e.s.Analyze(context.Background(), tab3, Input{})
	noStatus := Suggest(MemberTargets, tab.Header)
	delete(noStatus, FieldStatus)
	p4, _ := e.s.Analyze(context.Background(), tab, Input{Mapping: noStatus})
	if p2.Digest != p.Digest || p3.Digest == p.Digest || p4.Digest == p.Digest || len(p.Digest) != 64 {
		t.Fatalf("digests %s %s %s %s", p.Digest, p2.Digest, p3.Digest, p4.Digest)
	}
}

func TestAnalyzeMapping(t *testing.T) {
	e := newEnv(t)
	tab, err := vostable.ReadCSV([]byte("A;B;C\nErika;Muster;2020-01-01\n"), 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.s.Analyze(context.Background(), tab, Input{})
	if err != nil || fmt.Sprint(p.Missing) != "[given_name family_name]" || p.New != 0 || p.Invalid != 0 {
		t.Fatalf("without mapping: %+v %v", p, err)
	}
	p, err = e.s.Analyze(context.Background(), tab, Input{Mapping: Mapping{"given_name": "A", "family_name": "B", "joined_on": "C"}})
	if err != nil || len(p.Missing) != 0 || p.New != 1 {
		t.Fatalf("with mapping: %+v %v", p, err)
	}
	for _, tt := range []struct {
		m    Mapping
		want string
	}{
		{Mapping{"birth_date": "A"}, "map[mapping:unknown]"},
		{Mapping{"given_name": "X"}, "map[given_name:unknown]"},
		{Mapping{"given_name": "A", "family_name": "A"}, "map[family_name:repeated given_name:repeated]"},
		{Mapping{"given_name": strings.Repeat("a", vostable.MaxHeader+1)}, "map[given_name:invalid]"},
	} {
		_, err := e.s.Analyze(context.Background(), tab, Input{Mapping: tt.m})
		var verr *ValidationError
		if !errors.As(err, &verr) || fmt.Sprint(verr.Fields) != tt.want {
			t.Errorf("Analyze(%v) = %v, want %s", tt.m, err, tt.want)
		}
	}
}

// At most MaxErrors errors are listed; the count covers all rows.
func TestAnalyzeCapsErrors(t *testing.T) {
	e := newEnv(t)
	tab, err := vostable.ReadCSV([]byte("Vorname;Nachname;Eintritt\n"+strings.Repeat("Erika;Muster;gestern\n", MaxErrors+5)), 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.s.Analyze(context.Background(), tab, Input{})
	if err != nil || p.Invalid != MaxErrors+5 || len(p.Errors) != MaxErrors || !p.ErrorsTruncated {
		t.Fatalf("invalid %d, %d errors, truncated %v, %v", p.Invalid, len(p.Errors), p.ErrorsTruncated, err)
	}
}
