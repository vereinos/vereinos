package clubimport

import (
	"fmt"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/members"
)

// Numbers with a + and values that look like a formula survive the export
// and the import again, in CSV and XLSX (acceptance 18): into the same
// register as nothing to do, into an empty one with the same values.
func TestContactsRoundTrip(t *testing.T) {
	src := newEnv(t)
	src.enable()
	src.addWith("Erika", "Muster", "2020-01-01", map[string]string{FieldPhone: "+49 371 5550", FieldEmail: "erika@example.org", FieldPostalCode: "01067", FieldMemberNumber: "007", FieldCountry: "DE"})
	src.addWith("Max", "Muster", "2020-01-01", map[string]string{FieldPhone: "+43 1 5550", FieldPostalCode: "1010", FieldCity: "=Wien", FieldStreet: "-Gasse 1", FieldCountry: "AT"})
	src.addWith("Ida", "Muster", "2020-01-01", map[string]string{FieldPhone: "371 5550", FieldPostalCode: "1067"})
	for _, format := range []string{"csv&sep=%3B", "xlsx"} {
		t.Run(format, func(t *testing.T) {
			file := src.export(format)
			p := src.full(form{file: file})
			if p.Unchanged != 3 || p.Rows != 3 || p.Questions != (Questions{}) || p.NumberHint || len(p.CheckPhones) != 0 {
				t.Fatalf("again: %+v", p)
			}
			src.run(form{file: file}, 0, 0, 3)

			dst := newEnv(t)
			dst.enable()
			f := with(file, `{"fill_postal":true}`)
			dst.run(f, 3, 0, 0)
			want := strings.Replace(src.contacts(), "postal_code=1067", "postal_code=01067", 1)
			if got := dst.contacts(); got != want {
				t.Fatalf("register:\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// Acceptance 20: 200 invented rows from a spreadsheet that dropped the
// leading zeros run through at once; the export of them imports again
// without a change or a question.
func TestAcceptance200Rows(t *testing.T) {
	e := newEnv(t)
	e.enable()
	var rows strings.Builder
	rows.WriteString(xlsxRow("Mitgliedsnummer", "Vorname", "Nachname", "Straße", "PLZ", "Ort", "E-Mail", "Telefon"))
	for i := range 200 {
		// Every fourth postal code has no leading zero, two people share a
		// name.
		postal := num(fmt.Sprint(1067 + i))
		if i%4 == 0 {
			postal = num(fmt.Sprint(10115 + i))
		}
		name := i
		if i == 199 {
			name = 0
		}
		rows.WriteString(xlsxRow(num(fmt.Sprint(i+1)), fmt.Sprintf("Vorname%d", name), "Muster", fmt.Sprintf("Musterweg %d", i+1), postal, "Musterstadt",
			fmt.Sprintf("person%d@example.org", i), num(fmt.Sprint(3715550000+i))))
	}
	file := xlsxFile(t, sheet{"Mitglieder", rows.String()})

	p := e.full(form{file: file})
	if question(p.Questions.JoinedOn) != "200" || !strings.HasPrefix(question(p.Questions.PostalCode), "150 1068>01068") || !strings.HasPrefix(question(p.Questions.Phone), "200 3715550000>03715550000") || !p.NumberHint {
		t.Fatalf("questions: %+v", p.Questions)
	}
	answers := `{"joined_on":"2020-01-01","fill_postal":true,"fill_phone":true`
	if p = e.full(with(file, answers+`}`)); len(p.Duplicates) != 2 || p.Invalid != 1 {
		t.Fatalf("duplicates: %+v, %s", p.Duplicates, rowErrors(p))
	}
	e.run(with(file, answers+`,"rows":{"201":{"joined_on":"2021-01-01"}}}`), 200, 0, 0)
	if got := e.contacts(); !strings.Contains(got, "member_number=2 email=person1@example.org phone=03715550001 street=Musterweg 2 postal_code=01068 city=Musterstadt") {
		t.Fatalf("register: %s", got)
	}

	for _, format := range []string{"xlsx", "csv&sep=%3B"} {
		file := e.export(format)
		p := e.full(form{file: file})
		if p.New != 0 || p.Updated != 0 || p.Unchanged != 200 || p.Questions != (Questions{}) || len(p.Duplicates)+len(p.CheckPhones)+len(p.NameWarnings)+len(p.Disabled)+p.WithoutContacts != 0 || p.NumberHint {
			t.Fatalf("%s again: %+v", format, p)
		}
		e.run(form{file: file}, 0, 0, 200)
	}
	if n := len(e.entries(members.ActionUpdate)); n != 0 {
		t.Fatalf("%d members changed", n)
	}
}
