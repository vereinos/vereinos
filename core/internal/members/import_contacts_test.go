package members

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/audit"
)

func TestCountryCode(t *testing.T) {
	for in, want := range map[string]string{
		"Deutschland": "DE", "Österreich": "AT", "Germany": "DE", "de": "DE", " DE ": "DE", "deutschland": "DE", "SCHWEIZ": "CH",
		"Czech  Republic": "CZ", "Türkei": "TR", "Vereinigtes Königreich": "GB", "USA": "US", "Niederlande": "NL",
		"": "", "XX": "", "Entenhausen": "", "D E": "",
	} {
		if got, ok := CountryCode(in); got != want || ok != (want != "") {
			t.Errorf("CountryCode(%q) = %q, %v, want %q", in, got, ok, want)
		}
	}
	names := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(countryNameList), "\n") {
		code := strings.Split(line, "|")[0]
		names[code] = true
		if !validCountry(code) {
			t.Errorf("%q is no country of countryCodes", code)
		}
	}
	for _, code := range strings.Fields(countryCodes) {
		if !names[code] {
			t.Errorf("%q has no name", code)
		}
	}
	for name, code := range countryByName {
		if !validCountry(code) {
			t.Errorf("%q names %q", name, code)
		}
	}
}

func TestCheckImportOptional(t *testing.T) {
	svc, _, _ := newService(t, 3, "2026-05-01")
	im, codes := svc.CheckImport(ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01",
		Details: Details{Email: " erika@example.org ", PostalCode: "01067", Country: "de"}})
	if codes != nil || im.Details.Email != "erika@example.org" || im.Details.Country != "DE" {
		t.Fatalf("CheckImport = %+v, %v", im, codes)
	}
	_, codes = svc.CheckImport(ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01",
		Details: Details{Email: "erika", BirthDate: "1990-01-01", Country: "Deutschland"}})
	if len(codes) != 3 || codes[FieldBirthDate] != CodeInvalid || codes[FieldEmail] == "" || codes[FieldCountry] == "" {
		t.Fatalf("codes = %v", codes)
	}
	if v, code := svc.CheckImportOptional(FieldEmail, " a@example.org "); v != "a@example.org" || code != "" {
		t.Fatalf("CheckImportOptional = %q, %q", v, code)
	}
	if _, code := svc.CheckImportOptional(FieldEmail, "a"); code == "" {
		t.Fatal("no code for a wrong email")
	}
}

// contacts reads the optional fields of the members by given name.
func contacts(t *testing.T, svc *Service) string {
	t.Helper()
	all, err := svc.List(context.Background(), ListOptions{Status: StatusAll})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range all {
		s := m.GivenName
		for _, f := range m.Details.Set() {
			s += " " + f + "=" + m.Details.Get(f)
		}
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}

// New members get their optional fields, recognized ones the changed ones,
// and an empty value never removes one; the audit log names the fields.
func TestImportContacts(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	enable(t, svc, FieldEmail, FieldCity, FieldCountry, FieldMemberNumber)
	erika, err := svc.Create(ctx, testActor, NewMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01",
		Optional: map[string]string{FieldEmail: "alt@example.org", FieldCity: "Görlitz", FieldCountry: "AT"}})
	if err != nil {
		t.Fatal(err)
	}
	before := len(records(t, svc))
	row := ImportMember{Details: Details{Email: "neu@example.org", MemberNumber: "A-1"}}
	u, changed, codes := svc.DiffImport(erika, row, []string{FieldEmail, FieldCity, FieldPostalCode, FieldMemberNumber}, FieldConfig{Enabled: []string{FieldEmail, FieldCity, FieldCountry, FieldMemberNumber}}, false)
	if codes != nil || fmt.Sprint(changed) != "[member_number email]" {
		t.Fatalf("DiffImport: %v %v", changed, codes)
	}
	if fmt.Sprint(u.Expect.Optional) != "map[city:Görlitz country:AT email:alt@example.org member_number: postal_code:]" {
		t.Fatalf("expect: %v", u.Expect.Optional)
	}
	max := ImportMember{GivenName: "Max", FamilyName: "Muster", JoinedOn: "2021-01-01", Details: Details{Email: "max@example.org", City: "Chemnitz"}}
	if _, err := svc.Import(ctx, testActor, []ImportMember{max}, []ImportUpdate{u}, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := contacts(t, svc), "Erika member_number=A-1 email=neu@example.org city=Görlitz country=AT; Max email=max@example.org city=Chemnitz"; got != want {
		t.Fatalf("members:\n%s\nwant\n%s", got, want)
	}
	recs := strings.Join(records(t, svc)[before:], "\n")
	if !strings.Contains(recs, "map[fields:email,city source:import]") || !strings.Contains(recs, "map[fields:email,member_number source:import]") {
		t.Fatalf("records: %s", recs)
	}
	if strings.Contains(recs, "example.org") || strings.Contains(recs, "A-1") || strings.Contains(recs, "Chemnitz") {
		t.Fatalf("records hold a value: %s", recs)
	}

	// Stale: the register has another value than the preview saw.
	if _, err := svc.Import(ctx, testActor, nil, []ImportUpdate{u}, nil); !errors.Is(err, ErrImportStale) {
		t.Fatalf("stale: %v", err)
	}
}

// AddressFromScope is right after an import, as after an edit by hand of
// an account with club-wide rights (acceptance 15).
func TestImportAddressFromScope(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	enable(t, svc, FieldEmail)
	m := mustCreate(t, svc, "Erika", "Muster", "2020-01-01")
	if _, err := svc.log.Append(ctx, audit.Entry{Actor: testActor, Action: ActionUpdate, Target: audit.Target{Type: TargetType, ID: m.ID},
		Details: map[string]string{"fields": "email", DetailScope: ScopeDepartment}}); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.AddressFromScope(ctx, m.ID); err != nil || !got {
		t.Fatalf("before: %v %v", got, err)
	}
	if _, err := svc.Import(ctx, testActor, nil, []ImportUpdate{{ID: m.ID, Changes: Changes{Optional: map[string]string{FieldEmail: "e@example.org"}}}}, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.AddressFromScope(ctx, m.ID); err != nil || got {
		t.Fatalf("after the import: %v %v", got, err)
	}
}

func TestImportContactsRefused(t *testing.T) {
	ctx := context.Background()
	type opt = map[string]string
	for _, tt := range []struct {
		name string
		ms   []Details
		us   []opt // of Erika (A-1) and Max (B-2)
		want map[string]string
	}{
		{"field off", []Details{{Phone: "0371"}}, nil, opt{"0.phone": CodeDisabled}},
		{"field off, update", nil, []opt{{FieldPhone: "0371"}}, opt{"update.0.phone": CodeDisabled}},
		{"erase", nil, []opt{{FieldEmail: ""}}, opt{"update.0.email": CodeRequired}},
		{"birth date", nil, []opt{{FieldBirthDate: "1990-01-01"}}, opt{"update.0.birth_date": CodeInvalid}},
		{"number of a member", []Details{{MemberNumber: "a-1"}}, nil, opt{"0.member_number": CodeTaken}},
		{"number twice in the file", []Details{{MemberNumber: "C-3"}, {MemberNumber: "c-3"}}, nil, opt{"0.member_number": CodeTaken, "1.member_number": CodeTaken}},
		{"number of the other member", nil, []opt{{FieldMemberNumber: "b-2"}}, opt{"update.0.member_number": CodeTaken}},
		{"swap", nil, []opt{{FieldMemberNumber: "B-2"}, {FieldMemberNumber: "A-1"}}, nil},
		{"freed number", []Details{{MemberNumber: "A-1"}}, []opt{{FieldMemberNumber: "C-3"}}, nil},
		{"own number in other case", nil, []opt{{FieldMemberNumber: "a-1"}}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, _, st := newService(t, 3, "2026-05-01")
			enable(t, svc, FieldEmail, FieldMemberNumber)
			var ids []string
			for i, n := range []string{"A-1", "B-2"} {
				m, err := svc.Create(ctx, testActor, NewMember{GivenName: []string{"Erika", "Max"}[i], FamilyName: "Muster", JoinedOn: "2020-01-01", Optional: opt{FieldMemberNumber: n}})
				if err != nil {
					t.Fatal(err)
				}
				ids = append(ids, m.ID)
			}
			var ms []ImportMember
			for i, d := range tt.ms {
				ms = append(ms, ImportMember{GivenName: fmt.Sprint("Neu", i), FamilyName: "Muster", JoinedOn: "2020-01-01", Details: d})
			}
			var us []ImportUpdate
			for i, o := range tt.us {
				us = append(us, ImportUpdate{ID: ids[i], Changes: Changes{Optional: o}})
			}
			before := snapshot(t, st)
			_, err := svc.Import(ctx, testActor, ms, us, nil)
			if tt.want == nil {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			wantFields(t, err, tt.want)
			if snapshot(t, st) != before {
				t.Fatal("refused import changed the register")
			}
		})
	}
}

// An import turns fields on in its transaction and only adds: a field
// somebody else turned on meanwhile stays on. If it fails, they stay off.
func TestImportEnablesFields(t *testing.T) {
	a := newAPI(t)
	enable(t, a.svc, FieldEmail)
	before := len(records(t, a.svc))
	row := ImportMember{GivenName: "E", FamilyName: "M", JoinedOn: "2020-01-01", Details: Details{Phone: "0371", City: "Zwönitz"}}
	fail := errors.New("fail")
	add := []string{FieldPhone, FieldCity, FieldEmail}
	_, err := a.svc.ImportWith(t.Context(), testActor, []ImportMember{row}, nil, add, nil, func(context.Context, *sql.Tx, []string) error { return fail })
	if !errors.Is(err, fail) || len(records(t, a.svc)) != before || contacts(t, a.svc) != "" {
		t.Fatalf("failed import: %v", err)
	}
	if cfg, _ := a.svc.Fields(t.Context()); fmt.Sprint(cfg.Enabled) != "[email]" {
		t.Fatalf("after a failed import: %v", cfg.Enabled)
	}
	if _, err := a.svc.ImportWith(t.Context(), testActor, nil, nil, []string{"nickname"}, nil, nil); err == nil {
		t.Fatal("unknown field accepted")
	}
	if _, err := a.svc.ImportWith(t.Context(), testActor, []ImportMember{row}, nil, add, nil, nil); err != nil {
		t.Fatal(err)
	}
	if cfg, _ := a.svc.Fields(t.Context()); fmt.Sprint(cfg.Enabled) != "[email phone city]" {
		t.Fatalf("after the import: %v", cfg.Enabled)
	}
	if got := contacts(t, a.svc); got != "E phone=0371 city=Zwönitz" {
		t.Fatalf("members: %s", got)
	}
	if rec := records(t, a.svc)[before]; rec != "user/test-admin member.fields_set club/member_fields map[disabled: enabled:phone,city erased:0]" {
		t.Fatalf("audit: %q", rec)
	}
	if st, _ := a.svc.FieldsWizardState(t.Context()); st != FieldsWizardDone {
		t.Fatalf("wizard %q", st)
	}
}
