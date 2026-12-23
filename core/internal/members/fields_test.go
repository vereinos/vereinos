package members

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/store"
	"vereinos.org/vereinos/core/internal/store/storetest"
)

// enable turns on fields directly, without audit.
func enable(t *testing.T, svc *Service, fields ...string) {
	t.Helper()
	if _, err := svc.st.DB().Exec(`UPDATE member_field_config SET fields = ?`, strings.Join(fields, ",")); err != nil {
		t.Fatal(err)
	}
}

func TestOptionalFieldRules(t *testing.T) {
	const today = "2026-05-01"
	cases := []struct {
		field, in, want, code string
	}{
		{FieldMemberNumber, " 17 ", "17", ""},
		{FieldMemberNumber, "A-1/2026.b", "A-1/2026.b", ""},
		{FieldMemberNumber, strings.Repeat("9", 20), strings.Repeat("9", 20), ""},
		{FieldMemberNumber, strings.Repeat("9", 21), "", CodeTooLong},
		{FieldMemberNumber, "17 b", "", CodeInvalidChars},
		{FieldMemberNumber, "Nr#1", "", CodeInvalidChars},
		{FieldMemberNumber, "Ä1", "", CodeInvalidChars},
		{FieldEmail, "Erika.M@Example.ORG", "Erika.M@example.org", ""},
		{FieldEmail, "a@b", "a@b", ""},
		{FieldEmail, "erika@", "", CodeInvalid},
		{FieldEmail, "@example.org", "", CodeInvalid},
		{FieldEmail, "erika.example.org", "", CodeInvalid},
		{FieldEmail, "a@b@example.org", "", CodeInvalid},
		{FieldEmail, "erika m@example.org", "", CodeInvalidChars},
		{FieldEmail, "erika\x00@example.org", "", CodeInvalidChars},
		{FieldEmail, "erika @example.org", "", CodeInvalidChars},
		{FieldEmail, strings.Repeat("a", 243) + "@example.org", "", CodeTooLong},
		{FieldEmail, strings.Repeat("a", 242) + "@example.org", strings.Repeat("a", 242) + "@example.org", ""},
		{FieldPhone, "+49 (371) 123-45/6", "+49 (371) 123-45/6", ""},
		{FieldPhone, "0371 12345 ext", "", CodeInvalidChars},
		{FieldPhone, "+-/()", "", CodeInvalid},
		{FieldPhone, strings.Repeat("1", 31), "", CodeTooLong},
		{FieldStreet, "Lindenweg 1a", "Lindenweg 1a", ""},
		{FieldStreet, "12", "", CodeInvalidChars},
		{FieldStreet, "Weg\n1", "", CodeInvalidChars},
		{FieldStreet, strings.Repeat("ä", 101), "", CodeTooLong},
		{FieldCity, "Chemnitz", "Chemnitz", ""},
		{FieldCity, "Chem​nitz", "", CodeInvalidChars},
		{FieldPostalCode, "09111", "09111", ""},
		{FieldPostalCode, "SW1A 1AA", "SW1A 1AA", ""},
		{FieldPostalCode, "1234-567", "1234-567", ""},
		{FieldPostalCode, "09111/2", "", CodeInvalidChars},
		{FieldPostalCode, "12345678901", "", CodeTooLong},
		{FieldCountry, "de", "DE", ""},
		{FieldCountry, "AT", "AT", ""},
		{FieldCountry, "XX", "", CodeInvalid},
		{FieldCountry, "DEU", "", CodeInvalid},
		{FieldBirthDate, "1964-08-12", "1964-08-12", ""},
		{FieldBirthDate, today, today, ""},
		{FieldBirthDate, "2026-05-02", "", CodeInvalidDate},
		{FieldBirthDate, "1964-02-30", "", CodeInvalidDate},
		{FieldBirthDate, "12.08.1964", "", CodeInvalidDate},
		{FieldEmail, "   ", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.field+" "+tc.in, func(t *testing.T) {
			fields := map[string]string{}
			got := checkOptional(fields, tc.field, tc.in, today)
			if fields[tc.field] != tc.code {
				t.Fatalf("code %q, want %q", fields[tc.field], tc.code)
			}
			if tc.code == "" && got != tc.want {
				t.Fatalf("value %q, want %q", got, tc.want)
			}
		})
	}
}

// The CHECKs of migration 0045 refuse what the service never writes.
func TestOptionalFieldChecks(t *testing.T) {
	svc, _, st := newService(t, 3, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Muster", "2020-01-01")
	for _, set := range []string{
		`member_number = ''`,
		`member_number = '` + strings.Repeat("1", 21) + `'`,
		`member_number = '1 2'`,
		`email = 'erika'`,
		`email = '@example.org'`,
		`email = 'erika@'`,
		`email = 'a@b@c'`,
		`email = 'a b@c'`,
		`email = 'a' || char(10) || '@c'`,
		`email = 'erika@Example.org'`,
		`phone = 'abc'`,
		`phone = '+-'`,
		`phone = '` + strings.Repeat("1", 31) + `'`,
		`street = ''`,
		`city = '` + strings.Repeat("x", 101) + `'`,
		`postal_code = '0911#'`,
		`postal_code = '12345678901'`,
		`country = 'de'`,
		`country = 'DEU'`,
		`birth_date = '1964-8-12'`,
		`birth_date = '2020-01-02'`,
	} {
		if _, err := st.DB().Exec(`UPDATE members SET `+set+` WHERE id = ?`, m.ID); err == nil {
			t.Errorf("CHECK did not refuse: %s", set)
		}
	}
	if _, err := st.DB().Exec(`UPDATE members SET member_number = 'A-1', email = 'Erika@example.org', phone = '0371 1', street = 'Weg 1',
		postal_code = '09111', city = 'Chemnitz', country = 'DE', birth_date = '2020-01-01' WHERE id = ?`, m.ID); err != nil {
		t.Fatalf("valid values refused: %v", err)
	}
	m2 := mustCreate(t, svc, "Max", "Muster", "2020-01-01")
	if _, err := st.DB().Exec(`UPDATE members SET member_number = 'a-1' WHERE id = ?`, m2.ID); err == nil {
		t.Error("unique index did not refuse a-1 next to A-1")
	}
	for _, set := range []string{`fields = 'Email'`, `wizard = 'maybe'`, `id = 2`} {
		if _, err := st.DB().Exec(`UPDATE member_field_config SET ` + set); err == nil {
			t.Errorf("CHECK did not refuse: %s", set)
		}
	}
}

func TestOptionalFieldsDisabledByDefault(t *testing.T) {
	a := newAPI(t)
	m := mustCreate(t, a.svc, "Erika", "Mustermann", "2020-01-01")
	cfg, err := a.svc.Fields(t.Context())
	if err != nil || len(cfg.Enabled) != 0 {
		t.Fatalf("fields = %v, %v", cfg.Enabled, err)
	}
	// The answer has the same keys as before migration 0045.
	got := decodeBody[map[string]any](t, a.want(a.do("GET", Prefix+"/"+m.ID, ""), 200))
	keys := []string{}
	for k := range got {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if want := []string{"family_name", "given_name", "id", "joined_on", "left_on", "status"}; !slices.Equal(keys, want) {
		t.Fatalf("keys %v, want %v", keys, want)
	}
	for _, f := range OptionalFields {
		rec := a.do("PATCH", Prefix+"/"+m.ID, fmt.Sprintf(`{%q: null}`, f))
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"`+f+`":"disabled"`) {
			t.Errorf("PATCH %s: %d %s", f, rec.Code, rec.Body)
		}
	}
	rec := a.do("POST", Prefix, `{"given_name":"Max","family_name":"Muster","joined_on":"2020-01-01","email":"max@example.org"}`)
	if rec.Code != 400 || strings.TrimSpace(rec.Body.String()) != `{"error":"invalid","fields":{"email":"disabled"}}` {
		t.Fatalf("POST with a disabled field: %d %s", rec.Code, rec.Body)
	}
	wantRecords(t, a.svc, "user/test-admin member.create member/"+m.ID+" map[]")
}

// want checks the status of rec and returns it.
func (a *apiTest) want(rec *httptest.ResponseRecorder, status int) *httptest.ResponseRecorder {
	a.t.Helper()
	if rec.Code != status {
		a.t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body)
	}
	return rec
}

func TestOptionalFieldsAPI(t *testing.T) {
	a := newAPI(t)
	enable(t, a.svc, FieldEmail, FieldMemberNumber, FieldCountry)
	m := mustCreate(t, a.svc, "Erika", "Mustermann", "2020-01-01")

	got := decodeBody[map[string]any](t, a.want(a.do("GET", Prefix+"/"+m.ID, ""), 200))
	for _, f := range []string{FieldEmail, FieldMemberNumber, FieldCountry} {
		if v, ok := got[f]; !ok || v != nil {
			t.Errorf("%s = %v, %v; want null", f, v, ok)
		}
	}
	for _, f := range []string{FieldPhone, FieldBirthDate, FieldStreet} {
		if _, ok := got[f]; ok {
			t.Errorf("%s shown though off", f)
		}
	}

	got = decodeBody[map[string]any](t, a.want(a.do("PATCH", Prefix+"/"+m.ID, `{"email":"Erika@Example.org","member_number":"17","country":"de"}`), 200))
	if got["email"] != "Erika@example.org" || got["member_number"] != "17" || got["country"] != "DE" {
		t.Fatalf("after PATCH: %v", got)
	}
	// PATCH with a field that is off.
	rec := a.do("PATCH", Prefix+"/"+m.ID, `{"phone":"0371 1"}`)
	if rec.Code != 400 || strings.TrimSpace(rec.Body.String()) != `{"error":"invalid","fields":{"phone":"disabled"}}` {
		t.Fatalf("PATCH phone: %d %s", rec.Code, rec.Body)
	}
	// Invalid values: the answer never repeats them.
	rec = a.do("PATCH", Prefix+"/"+m.ID, `{"email":"erika at example","member_number":"17 b","country":"XX"}`)
	if rec.Code != 400 || strings.Contains(rec.Body.String(), "erika at") || strings.Contains(rec.Body.String(), "17 b") || strings.Contains(rec.Body.String(), "XX") {
		t.Fatalf("invalid PATCH: %d %s", rec.Code, rec.Body)
	}
	// null and "" erase.
	got = decodeBody[map[string]any](t, a.want(a.do("PATCH", Prefix+"/"+m.ID, `{"email":null,"country":""}`), 200))
	if got["email"] != nil || got["country"] != nil || got["member_number"] != "17" {
		t.Fatalf("after erasing: %v", got)
	}
	stored, _ := a.svc.Get(t.Context(), m.ID)
	if stored.Details != (Details{MemberNumber: "17"}) {
		t.Fatalf("stored %+v", stored.Details)
	}
	// Duplicate numbers, ignoring case.
	other := decodeBody[map[string]any](t, a.want(a.do("POST", Prefix, `{"given_name":"Max","family_name":"Muster","joined_on":"2020-01-01","member_number":"A-1"}`), 201))
	for _, body := range []string{
		`{"given_name":"Ida","family_name":"Muster","joined_on":"2020-01-01","member_number":"17"}`,
		`{"given_name":"Ida","family_name":"Muster","joined_on":"2020-01-01","member_number":"a-1"}`,
	} {
		rec := a.do("POST", Prefix, body)
		if rec.Code != 400 || strings.TrimSpace(rec.Body.String()) != `{"error":"invalid","fields":{"member_number":"taken"}}` {
			t.Errorf("POST %s: %d %s", body, rec.Code, rec.Body)
		}
	}
	rec = a.do("PATCH", Prefix+"/"+other["id"].(string), `{"member_number":"17"}`)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"member_number":"taken"`) {
		t.Fatalf("PATCH to a taken number: %d %s", rec.Code, rec.Body)
	}
	// The list shows the fields too.
	list := decodeBody[struct{ Members []map[string]any }](t, a.want(a.do("GET", Prefix, ""), 200))
	if len(list.Members) != 2 || list.Members[0]["member_number"] != "A-1" || list.Members[1]["member_number"] != "17" {
		t.Fatalf("list: %+v", list.Members)
	}
	if _, ok := list.Members[0]["phone"]; ok {
		t.Fatalf("list shows phone: %+v", list.Members[0])
	}
}

func TestNextNumber(t *testing.T) {
	cases := []struct {
		numbers []string
		want    string
	}{
		{nil, "1"},
		{[]string{"3", "10", "A-1"}, "11"},
		{[]string{"A-1", "B/2"}, "1"},
		{[]string{"007"}, "8"},
		{[]string{"99999999999999999999"}, ""},
		{[]string{"18446744073709551616"}, "18446744073709551617"},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprint(tc.numbers), func(t *testing.T) {
			a := newAPI(t)
			enable(t, a.svc, FieldMemberNumber)
			for i, n := range tc.numbers {
				if _, err := a.svc.Create(t.Context(), testActor, NewMember{GivenName: "E", FamilyName: fmt.Sprint("M", i), JoinedOn: "2020-01-01",
					Optional: map[string]string{FieldMemberNumber: n}}); err != nil {
					t.Fatal(err)
				}
			}
			a.auth.rights = nil
			got := decodeBody[map[string]string](t, a.want(a.do("GET", Prefix+"/next-number", ""), 200))
			if got["number"] != tc.want {
				t.Fatalf("number %q, want %q", got["number"], tc.want)
			}
			if !slices.Equal(a.auth.rights, []access.Right{access.MembersWrite, access.MembersWrite}) {
				t.Fatalf("rights asked %v", a.auth.rights)
			}
		})
	}
}

func TestSetFields(t *testing.T) {
	a := newAPI(t)
	enable(t, a.svc, FieldEmail, FieldPhone, FieldCity)
	for i, d := range []map[string]string{
		{FieldEmail: "a@example.org", FieldPhone: "1"},
		{FieldPhone: "2", FieldCity: "Chemnitz"},
		{FieldCity: "Zwickau"},
		nil,
	} {
		if _, err := a.svc.Create(t.Context(), testActor, NewMember{GivenName: "E", FamilyName: fmt.Sprint("M", i), JoinedOn: "2020-01-01", Optional: d}); err != nil {
			t.Fatal(err)
		}
	}
	before := len(records(t, a.svc))

	// Dry run: email and phone off would erase the values of two members.
	got := decodeBody[map[string]any](t, a.want(a.do("PUT", Prefix+"/fields", `{"fields":["city","birth_date"],"dry_run":true}`), 200))
	if got["affected"] != float64(2) || fmt.Sprint(got["disabled"]) != "[email phone]" || fmt.Sprint(got["enabled"]) != "[birth_date]" {
		t.Fatalf("dry run: %v", got)
	}
	// Turning off without a fresh session.
	rec := a.do("PUT", Prefix+"/fields", `{"fields":["city","birth_date"]}`)
	if rec.Code != 403 || strings.TrimSpace(rec.Body.String()) != `{"error":"reauth_required"}` {
		t.Fatalf("not fresh: %d %s", rec.Code, rec.Body)
	}
	if n := len(records(t, a.svc)); n != before {
		t.Fatalf("dry run or refusal recorded something: %d entries, was %d", n, before)
	}
	// Turning on alone needs no fresh session.
	got = decodeBody[map[string]any](t, a.want(a.do("PUT", Prefix+"/fields", `{"fields":["email","phone","city","country"]}`), 200))
	if fmt.Sprint(got["fields"]) != "[email phone city country]" || got["affected"] != float64(0) {
		t.Fatalf("enable: %v", got)
	}
	a.auth.principal.Fresh = true
	got = decodeBody[map[string]any](t, a.want(a.do("PUT", Prefix+"/fields", `{"fields":["city","birth_date"]}`), 200))
	if got["affected"] != float64(2) || fmt.Sprint(got["fields"]) != "[city birth_date]" {
		t.Fatalf("disable: %v", got)
	}
	var left int
	if err := a.svc.st.DB().QueryRow(`SELECT count(*) FROM members WHERE email IS NOT NULL OR phone IS NOT NULL OR country IS NOT NULL`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("values left: %d, %v", left, err)
	}
	var cities int
	_ = a.svc.st.DB().QueryRow(`SELECT count(*) FROM members WHERE city IS NOT NULL`).Scan(&cities)
	if cities != 2 {
		t.Fatalf("cities = %d, want 2 (still on)", cities)
	}
	recs := records(t, a.svc)[before:]
	want := []string{
		"user/p1 member.fields_set club/member_fields map[disabled: enabled:country erased:0]",
		"user/p1 member.fields_set club/member_fields map[disabled:email,phone,country enabled:birth_date erased:2]",
	}
	if fmt.Sprint(recs) != fmt.Sprint(want) {
		t.Fatalf("audit:\n got %q\nwant %q", recs, want)
	}
	// The same set again changes and records nothing.
	a.want(a.do("PUT", Prefix+"/fields", `{"fields":["birth_date","city"]}`), 200)
	if n := len(records(t, a.svc)); n != before+2 {
		t.Fatalf("no-op recorded: %d", n)
	}
	// Setting the fields finishes the hint.
	if st, _ := a.svc.FieldsWizardState(t.Context()); st != FieldsWizardDone {
		t.Fatalf("wizard %q", st)
	}
	for _, body := range []string{`{"fields":["nickname"]}`, `{}`, `{"fields":"email"}`} {
		if rec := a.do("PUT", Prefix+"/fields", body); rec.Code != 400 {
			t.Errorf("PUT %s: %d %s", body, rec.Code, rec.Body)
		}
	}
}

func TestFieldsRights(t *testing.T) {
	cases := []struct {
		method, path, body string
		want               []access.Right
	}{
		{"GET", Prefix + "/fields", "", []access.Right{access.MembersRead, access.MembersBirthdate}},
		{"PUT", Prefix + "/fields", `{"fields":[]}`, []access.Right{access.ClubWrite, access.ClubWrite}},
		{"POST", Prefix + "/fields/enable", `{"fields":["email"]}`, []access.Right{access.ClubWrite, access.ClubWrite}},
		{"GET", Prefix + "/fields/wizard", "", []access.Right{access.ClubWrite, access.ClubWrite}},
		{"PUT", Prefix + "/fields/wizard", `{"state":"later"}`, []access.Right{access.ClubWrite, access.ClubWrite}},
		{"GET", Prefix + "/next-number", "", []access.Right{access.MembersWrite, access.MembersWrite}},
	}
	for _, tc := range cases {
		a := newAPI(t)
		a.do(tc.method, tc.path, tc.body)
		if !slices.Equal(a.auth.rights, tc.want) {
			t.Errorf("%s %s: asked %v, want %v", tc.method, tc.path, a.auth.rights, tc.want)
		}
		a = newAPI(t)
		a.auth.err = access.ErrForbidden
		if rec := a.do(tc.method, tc.path, tc.body); rec.Code != 403 {
			t.Errorf("%s %s without right: %d", tc.method, tc.path, rec.Code)
		}
	}
}

// The settings page reads the fields with core.club.write alone.
func TestFieldsReadWithClubWrite(t *testing.T) {
	svc, _, _ := newService(t, 3, "2026-05-01")
	enable(t, svc, FieldEmail)
	for _, tc := range []struct {
		rights []access.Right
		status int
		body   string
	}{
		{[]access.Right{access.ClubWrite}, 200, `{"fields":["email"],"birth_date_allowed":false}`},
		{[]access.Right{access.MembersRead}, 200, `{"fields":["email"],"birth_date_allowed":false}`},
		{nil, 403, `{"error":"forbidden","rights":["core.club.write","core.members.read"],"any":true}`},
	} {
		h, err := NewHandler(svc, rightsAuth{tc.rights})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", Prefix+"/fields", nil))
		if rec.Code != tc.status || strings.TrimSpace(rec.Body.String()) != tc.body {
			t.Errorf("%v: %d %s", tc.rights, rec.Code, rec.Body)
		}
	}
	// Only that path: the list still needs members.read.
	h, _ := NewHandler(svc, rightsAuth{[]access.Right{access.ClubWrite}})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", Prefix, nil))
	if rec.Code != 403 {
		t.Fatalf("list with club.write: %d", rec.Code)
	}
}

func TestFieldsWizard(t *testing.T) {
	a := newAPI(t)
	got := decodeBody[map[string]string](t, a.want(a.do("GET", Prefix+"/fields/wizard", ""), 200))
	if got["state"] != "open" {
		t.Fatalf("state %v", got)
	}
	for _, st := range []string{"later", "dismissed", "done", "open"} {
		a.want(a.do("PUT", Prefix+"/fields/wizard", `{"state":"`+st+`"}`), 200)
		if got, _ := a.svc.FieldsWizardState(t.Context()); string(got) != st {
			t.Fatalf("state %q, want %q", got, st)
		}
	}
	if rec := a.do("PUT", Prefix+"/fields/wizard", `{"state":"maybe"}`); rec.Code != 400 {
		t.Fatalf("invalid state: %d", rec.Code)
	}
	// Dismissed stays dismissed when fields are set later.
	a.want(a.do("PUT", Prefix+"/fields/wizard", `{"state":"dismissed"}`), 200)
	a.want(a.do("PUT", Prefix+"/fields", `{"fields":["email"]}`), 200)
	if got, _ := a.svc.FieldsWizardState(t.Context()); got != FieldsWizardDismissed {
		t.Fatalf("state %q after setting fields", got)
	}
	if fields := decodeBody[fieldsJSON](t, a.want(a.do("GET", Prefix+"/fields", ""), 200)); !slices.Equal(fields.Fields, []string{"email"}) || !fields.BirthDate {
		t.Fatalf("fields %+v", fields)
	}
}

func TestBirthDateRight(t *testing.T) {
	a := newAPI(t)
	enable(t, a.svc, FieldBirthDate, FieldCity)
	m := mustCreate(t, a.svc, "Erika", "Mustermann", "2020-01-01")
	if _, err := a.svc.Update(t.Context(), testActor, m.ID, Changes{Optional: map[string]string{FieldBirthDate: "1964-08-12"}}); err != nil {
		t.Fatal(err)
	}
	// With the right (admin).
	got := decodeBody[map[string]any](t, a.want(a.do("GET", Prefix+"/"+m.ID, ""), 200))
	if got["birth_date"] != "1964-08-12" {
		t.Fatalf("with right: %v", got)
	}
	a.want(a.do("PATCH", Prefix+"/"+m.ID, `{"birth_date":"1965-01-01"}`), 200)

	a.auth.lacking = access.MembersBirthdate
	got = decodeBody[map[string]any](t, a.want(a.do("GET", Prefix+"/"+m.ID, ""), 200))
	if _, ok := got["birth_date"]; ok {
		t.Fatalf("without right, single: %v", got)
	}
	if _, ok := got["city"]; !ok {
		t.Fatalf("city missing: %v", got)
	}
	list := a.want(a.do("GET", Prefix, ""), 200)
	if strings.Contains(list.Body.String(), "birth_date") || strings.Contains(list.Body.String(), "1965") {
		t.Fatalf("without right, list: %s", list.Body)
	}
	for _, req := range []struct{ method, path, body string }{
		{"PATCH", Prefix + "/" + m.ID, `{"birth_date":null}`},
		{"POST", Prefix, `{"given_name":"Max","family_name":"Muster","joined_on":"2020-01-01","birth_date":"1990-01-01"}`},
	} {
		rec := a.do(req.method, req.path, req.body)
		if rec.Code != 403 || strings.TrimSpace(rec.Body.String()) != `{"error":"forbidden","rights":["core.members.birthdate"]}` {
			t.Errorf("%s without right: %d %s", req.method, rec.Code, rec.Body)
		}
	}
	if stored, _ := a.svc.Get(t.Context(), m.ID); stored.Details.BirthDate != "1965-01-01" {
		t.Fatalf("birth date %q", stored.Details.BirthDate)
	}
	// A PATCH without the date still works and does not show it.
	got = decodeBody[map[string]any](t, a.want(a.do("PATCH", Prefix+"/"+m.ID, `{"city":"Chemnitz"}`), 200))
	if _, ok := got["birth_date"]; ok || got["city"] != "Chemnitz" {
		t.Fatalf("PATCH without right: %v", got)
	}
	if fields := decodeBody[fieldsJSON](t, a.want(a.do("GET", Prefix+"/fields", ""), 200)); fields.BirthDate {
		t.Fatalf("fields says allowed: %+v", fields)
	}
}

// Without the right, joined_on is no oracle for the date of birth: an
// earlier joining date is refused alike, before or after the stored date
// of birth and without any; a later one stays allowed.
func TestBirthDateJoinedOnOracle(t *testing.T) {
	a := newAPI(t)
	enable(t, a.svc, FieldBirthDate)
	withDate := mustCreate(t, a.svc, "Erika", "Mustermann", "2020-01-01")
	if _, err := a.svc.Update(t.Context(), testActor, withDate.ID, Changes{Optional: map[string]string{FieldBirthDate: "2010-06-15"}}); err != nil {
		t.Fatal(err)
	}
	without := mustCreate(t, a.svc, "Max", "Muster", "2020-01-01")
	a.auth.lacking = access.MembersBirthdate

	const forbidden = `{"error":"forbidden","rights":["core.members.birthdate"]}`
	var answers []string
	for _, tc := range []struct{ id, joined string }{
		{withDate.ID, "2010-01-01"}, // before the date of birth
		{withDate.ID, "2015-01-01"}, // after it
		{without.ID, "2010-01-01"},
		{without.ID, "2015-01-01"},
	} {
		rec := a.do("PATCH", Prefix+"/"+tc.id, `{"joined_on":"`+tc.joined+`"}`)
		answers = append(answers, fmt.Sprint(rec.Code, " ", strings.TrimSpace(rec.Body.String())))
	}
	for i, got := range answers {
		if got != "403 "+forbidden {
			t.Errorf("answer %d = %s", i, got)
		}
	}
	for _, id := range []string{withDate.ID, without.ID} {
		if m, _ := a.svc.Get(t.Context(), id); m.JoinedOn != "2020-01-01" {
			t.Errorf("joined_on of %s = %s", id, m.JoinedOn)
		}
	}

	// Later and unchanged joining dates stay allowed.
	for _, joined := range []string{"2021-03-01", "2021-03-01"} {
		got := decodeBody[map[string]any](t, a.want(a.do("PATCH", Prefix+"/"+withDate.ID, `{"joined_on":"`+joined+`"}`), 200))
		if _, ok := got["birth_date"]; ok || got["joined_on"] != joined {
			t.Fatalf("later joining: %v", got)
		}
	}

	// Creating without the right: no stored date to tell, so any joining
	// date works, and the answer has no date of birth.
	got := decodeBody[map[string]any](t, a.want(a.do("POST", Prefix, `{"given_name":"Lea","family_name":"Neu","joined_on":"1990-01-01"}`), 201))
	if _, ok := got["birth_date"]; ok {
		t.Fatalf("create without right: %v", got)
	}

	// With the field off (which erased the dates), the right does not matter.
	a.auth.lacking = ""
	if _, err := a.svc.SetFields(t.Context(), testActor, nil, false, true); err != nil {
		t.Fatal(err)
	}
	a.auth.lacking = access.MembersBirthdate
	a.want(a.do("PATCH", Prefix+"/"+withDate.ID, `{"joined_on":"2005-01-01"}`), 200)

	// With the right, an earlier date is checked against the stored one.
	a.auth.lacking = ""
	enable(t, a.svc, FieldBirthDate)
	if _, err := a.svc.Update(t.Context(), testActor, without.ID, Changes{Optional: map[string]string{FieldBirthDate: "2010-06-15"}}); err != nil {
		t.Fatal(err)
	}
	a.want(a.do("PATCH", Prefix+"/"+without.ID, `{"joined_on":"2015-01-01"}`), 200)
	if rec := a.do("PATCH", Prefix+"/"+without.ID, `{"joined_on":"2010-01-01"}`); rec.Code != 400 || !strings.Contains(rec.Body.String(), CodeAfterJoined) {
		t.Fatalf("with right: %d %s", rec.Code, rec.Body)
	}
}

func TestBirthDateAfterJoined(t *testing.T) {
	svc, _, _ := newService(t, 3, "2026-05-01")
	enable(t, svc, FieldBirthDate)
	_, err := svc.Create(t.Context(), testActor, NewMember{GivenName: "E", FamilyName: "M", JoinedOn: "2020-01-01", Optional: map[string]string{FieldBirthDate: "2020-01-02"}})
	var verr *ValidationError
	if !errors.As(err, &verr) || verr.Fields[FieldBirthDate] != CodeAfterJoined {
		t.Fatalf("create: %v", err)
	}
	m, err := svc.Create(t.Context(), testActor, NewMember{GivenName: "E", FamilyName: "M", JoinedOn: "2020-01-01", Optional: map[string]string{FieldBirthDate: "2010-01-01"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(t.Context(), testActor, m.ID, Changes{JoinedOn: ptr("2009-12-31")})
	if !errors.As(err, &verr) || verr.Fields[FieldBirthDate] != CodeAfterJoined {
		t.Fatalf("earlier joining: %v", err)
	}
}

// The audit log and the logs name fields, never values (acceptance 7).
// Not parallel: it replaces the default logger.
func TestOptionalFieldsNotLogged(t *testing.T) {
	logs := captureLogs(t)
	ctx := context.Background()
	st, err := store.Open(ctx, storetest.Migrated(t, filepath.Join(t.TempDir(), "core.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc := newServiceOn(t, st, 3)
	enable(t, svc, FieldEmail, FieldPhone, FieldBirthDate)
	a := &apiTest{t: t, svc: svc, auth: &fakeAuth{principal: access.Principal{ID: "p1", Fresh: true}}}
	if a.h, err = NewHandler(svc, a.auth); err != nil {
		t.Fatal(err)
	}
	created := decodeBody[map[string]any](t, a.want(a.do("POST", Prefix, `{"given_name":"Erika","family_name":"Muster","joined_on":"2020-01-01","email":"erika@example.org","phone":"0371 4711"}`), 201))
	id := created["id"].(string)
	a.want(a.do("PATCH", Prefix+"/"+id, `{"email":"erika.m@example.org","phone":"0371 0815","birth_date":"1964-08-12"}`), 200)
	a.want(a.do("PATCH", Prefix+"/"+id, `{"email":"kaputt"}`), 400)
	a.want(a.do("PUT", Prefix+"/fields", `{"fields":[]}`), 200)
	recs := records(t, svc)
	want := []string{
		"user/p1 member.create member/" + id + " map[fields:email,phone]",
		"user/p1 member.update member/" + id + " map[fields:birth_date,email,phone]",
		"user/p1 member.fields_set club/member_fields map[disabled:email,phone,birth_date enabled: erased:1]",
	}
	if fmt.Sprint(recs) != fmt.Sprint(want) {
		t.Fatalf("audit:\n got %q\nwant %q", recs, want)
	}
	// The random ID of the member (checked above) could hold a marker's digits.
	said := strings.ToLower(strings.ReplaceAll(fmt.Sprint(recs)+logs.String(), id, "<member>"))
	for _, v := range []string{"erika", "4711", "0815", "1964", "kaputt"} {
		if strings.Contains(said, v) {
			t.Errorf("%q in audit log or logs", v)
		}
	}
}

// Turning a field off leaves its values neither in the database file nor
// in the WAL.
func TestSetFieldsLeavesNoTraceOnDisk(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "core.db")
	st, err := store.Open(ctx, storetest.Migrated(t, path))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc := newServiceOn(t, st, 3)
	enable(t, svc, FieldEmail, FieldPhone)
	const marker = "zebulon-quirinius-fieldtest"
	if _, err := svc.Create(ctx, testActor, NewMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01",
		Optional: map[string]string{FieldEmail: marker + "@example.org", FieldPhone: "0371 1"}}); err != nil {
		t.Fatal(err)
	}
	ch, err := svc.SetFields(ctx, testActor, []string{FieldPhone}, false, true)
	if err != nil || ch.Affected != 1 || !slices.Equal(ch.Disabled, []string{FieldEmail}) {
		t.Fatalf("SetFields = %+v, %v", ch, err)
	}
	for _, f := range []string{path, path + "-wal"} {
		b, err := os.ReadFile(f)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte(marker)) {
			t.Errorf("%s still holds the erased e-mail address", filepath.Base(f))
		}
	}
}
