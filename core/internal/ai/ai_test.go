package ai

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/ai/pseudo"
	"vereinos.org/vereinos/core/internal/clubimport"
	"vereinos.org/vereinos/sdk/vostable"
)

// The sample of a member list: the values must never leave in plain text.
var (
	sampleHeader = []string{"Vorname", "Nachname", "E-Mail", "Eintritt", "Konto"}
	sampleRows   = [][]string{
		{"Quirinella", "Zwetschgenbaum", "quirinella.z@example.org", "01.02.2020", "DE89370400440532013000"},
		{"Bartholomäus", "Xylander", "bx@example.net", "15.03.2019", "DE89 3704 0044 0532 0130 00"},
	}
	sampleValues = []string{"Quirinella", "Zwetschgenbaum", "quirinella.z@example.org", "01.02.2020", "DE89370400440532013000",
		"Bartholomäus", "Xylander", "bx@example.net", "15.03.2019", "DE89 3704 0044 0532 0130 00", "3704"}
	sampleMapping = `{"given_name":"Vorname","family_name":"Nachname","joined_on":"Eintritt"}`
)

func sampleInput() MappingInput {
	return MappingInput{Header: sampleHeader, Rows: sampleRows, HeaderConfirmed: true}
}

// Criterion 1: without a setup Run is ErrDisabled and no connection is
// made; nor is anything audited.
func TestRunWithoutSetup(t *testing.T) {
	f := newFixture(t, Options{})
	for _, task := range []string{TaskImportMapping, "unknown.task"} {
		if _, err := f.svc.Run(context.Background(), testActor, task, sampleInput()); !errors.Is(err, ErrDisabled) {
			t.Fatalf("%s: err %v, want ErrDisabled", task, err)
		}
	}
	if _, err := f.svc.Test(context.Background(), testActor); !errors.Is(err, ErrDisabled) {
		t.Fatalf("test: err %v", err)
	}
	if n := f.dials.Load(); n != 0 {
		t.Fatalf("%d connections", n)
	}
	if recs := f.calls(); len(recs) != 0 {
		t.Fatalf("audit %+v", recs)
	}
}

// Criterion 2: a task the setup does not allow is ErrDisabled, without a
// connection.
func TestRunTaskNotAllowed(t *testing.T) {
	f := newFixture(t, Options{})
	fk := newFake(t, fixed(sampleMapping))
	f.set(fk.URL+"/v1", "")
	if _, err := f.st.DB().Exec(`UPDATE ai_settings SET tasks = '[]'`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SuggestMapping(context.Background(), testActor, sampleInput()); !errors.Is(err, ErrDisabled) {
		t.Fatalf("err %v, want ErrDisabled", err)
	}
	if f.dials.Load() != 0 || fk.requests.Load() != 0 {
		t.Fatalf("%d connections, %d requests", f.dials.Load(), fk.requests.Load())
	}
}

// The contact data of a member list leaves only as shapes: no name,
// address or number, and every target field has a meaning.
func TestImportMappingContacts(t *testing.T) {
	f := newFixture(t, Options{})
	fk := newFake(t, fixed(`{"given_name":"Vorname","family_name":"Nachname","email":"E-Mail","postal_code":"PLZ","street":"Wo"}`))
	f.set(fk.URL+"/v1", "")
	row := []string{"Quirinella", "Zwetschgenbaum", "quirinella.z@example.org", "+49 371 5550123", "Dahlienweg 17", "09119", "Dippoldiswalde", "Liechtenstein", "M-4711"}
	got, err := f.svc.SuggestMapping(context.Background(), testActor, MappingInput{
		Header: []string{"Vorname", "Nachname", "E-Mail", "Telefon", "Wo", "PLZ", "Ort", "Land", "Mitgliedsnummer"}, Rows: [][]string{row}, HeaderConfirmed: true})
	if err != nil || got["postal_code"] != "PLZ" || got["street"] != "Wo" {
		t.Fatalf("mapping %v, %v", got, err)
	}
	body := fk.lastBody()
	for _, v := range append(row, "5550123", "Dahlienweg", "example.org", "4711") {
		if strings.Contains(body, v) {
			t.Errorf("request contains %q", v)
		}
	}
	for _, field := range clubimport.Fields {
		if fieldMeanings[field] == "" || !strings.Contains(body, fieldMeanings[field]) {
			t.Errorf("request lacks the meaning of %s", field)
		}
	}
}

// Criterion 3 and 7: import.mapping against a fake gives the mapping;
// neither request nor audit entry carry a sample value, and the call
// writes exactly one audit entry.
func TestImportMapping(t *testing.T) {
	f := newFixture(t, Options{})
	fk := newFake(t, fixed(sampleMapping))
	f.set(fk.URL+"/v1", "")
	got, err := f.svc.SuggestMapping(context.Background(), testActor, sampleInput())
	if err != nil {
		t.Fatal(err)
	}
	want := clubimport.Mapping{"given_name": "Vorname", "family_name": "Nachname", "joined_on": "Eintritt"}
	if !maps.Equal(got, want) {
		t.Fatalf("mapping %v, want %v", got, want)
	}
	body := fk.lastBody()
	for _, v := range sampleValues {
		if strings.Contains(body, v) {
			t.Errorf("request contains %q", v)
		}
	}
	var req struct {
		Model          string            `json:"model"`
		Temperature    *float64          `json:"temperature"`
		ResponseFormat map[string]string `json:"response_format"`
		Messages       []struct{ Role, Content string }
	}
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatal(err)
	}
	if req.Model != "test-model" || req.Temperature == nil || *req.Temperature != 0 || req.ResponseFormat["type"] != "json_object" || len(req.Messages) != 2 {
		t.Fatalf("request %+v", req)
	}
	for _, s := range []string{`"Vorname"`, `"Eintritt"`, `"Aaaaaaaaaa"`, `"99.99.9999"`, `"⟨EMAIL⟩"`, `"⟨IBAN⟩"`, `"given_name"`} {
		if !strings.Contains(req.Messages[1].Content, s) {
			t.Errorf("user message lacks %s:\n%s", s, req.Messages[1].Content)
		}
	}
	if fk.lastAuth() != "" {
		t.Errorf("Authorization %q without a key", fk.lastAuth())
	}

	recs := f.calls()
	if len(recs) != 1 {
		t.Fatalf("%d audit entries", len(recs))
	}
	d := recs[0].Details
	if recs[0].Actor != testActor || d["task"] != TaskImportMapping || d["kind"] != KindOpenAI || d["outcome"] != OutcomeOK ||
		d["bytes_out"] != itoa(len(body)) || d["bytes_in"] == "0" || d["pseudonyms"] != "0" || d["duration_ms"] == "" {
		t.Fatalf("audit %+v", recs[0])
	}
	entry, _ := json.Marshal(recs[0])
	for _, v := range append(sampleValues, "Vorname", "Nachname", mappingSystem[:40], sampleMapping) {
		if strings.Contains(string(entry), v) {
			t.Errorf("audit entry contains %q", v)
		}
	}
	// The raw rows of the audit log as well.
	var raw string
	if err := f.st.DB().QueryRow(`SELECT group_concat(details, '') FROM audit_log WHERE action = ?`, ActionCall).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	for _, v := range sampleValues {
		if strings.Contains(raw, v) {
			t.Errorf("audit row contains %q", v)
		}
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// A header with an e-mail address goes out as a placeholder; the answer
// naming the placeholder maps back to the header.
func TestImportMappingPseudonymizesHeaders(t *testing.T) {
	f := newFixture(t, Options{})
	placeholder := regexp.MustCompile(`Status laut ⟨P[0-9]+⟩`)
	fk := newFake(t, func(body string) string {
		return `{"given_name":"Vorname","status":"` + placeholder.FindString(body) + `"}`
	})
	f.set(fk.URL+"/v1", "")
	header := []string{"Vorname", "Status laut kasse@verein.example"}
	got, err := f.svc.SuggestMapping(context.Background(), testActor, MappingInput{Header: header, Rows: [][]string{{"Anna", "aktiv"}}, HeaderConfirmed: true})
	if err != nil {
		t.Fatal(err)
	}
	if got["status"] != header[1] || got["given_name"] != "Vorname" {
		t.Fatalf("mapping %v", got)
	}
	if strings.Contains(fk.lastBody(), "kasse@verein.example") || strings.Contains(fk.lastBody(), "Anna") {
		t.Fatalf("request:\n%s", fk.lastBody())
	}
	if recs := f.calls(); len(recs) != 1 || recs[0].Details["pseudonyms"] != "1" {
		t.Fatalf("audit %+v", recs)
	}
}

// A list without a header line: its first record is taken as header. The
// headers that look like data go out as placeholders, never in plain
// text, and an answer naming them maps back.
func TestImportMappingHeaderlessList(t *testing.T) {
	f := newFixture(t, Options{})
	var tokens []string
	fk := newFake(t, func(body string) string {
		tokens = nil
		for _, tok := range regexp.MustCompile(`⟨P[0-9]+⟩`).FindAllString(body, -1) {
			if !slices.Contains(tokens, tok) {
				tokens = append(tokens, tok)
			}
		}
		if len(tokens) < 2 {
			return `{}`
		}
		return `{"given_name":"` + tokens[0] + `","family_name":"` + tokens[1] + `"}`
	})
	f.set(fk.URL+"/v1", "")
	in := MappingInput{
		Header: []string{"Anna", "Müller", "01.02.1980", "aktiv"},
		Rows: [][]string{
			{"Bernd", "Schulze", "15.03.1975", "ruhend"},
			{"Clara", "Özdemir", "30.11.2001", "aktiv"},
		},
	}
	got, err := f.svc.SuggestMapping(context.Background(), testActor, in)
	if err != nil {
		t.Fatal(err)
	}
	body := fk.lastBody()
	for _, v := range append(in.Header, "Bernd", "Schulze", "15.03.1975", "ruhend", "Clara", "Özdemir") {
		if strings.Contains(body, v) {
			t.Fatalf("%q in request:\n%s", v, body)
		}
	}
	if got["given_name"] != "Anna" || got["family_name"] != "Müller" {
		t.Fatalf("mapping %v", got)
	}
	if recs := f.calls(); len(recs) != 1 || recs[0].Details["pseudonyms"] != "4" {
		t.Fatalf("audit %+v", recs)
	}
}

// The first record of a list without a header line goes out without any
// name, also when the names have another shape than the sample values,
// when there are no sample rows or when a column has only empty samples;
// an answer naming the placeholders maps back.
func TestImportMappingFirstRecord(t *testing.T) {
	peter := []string{"Peter", "Schmidt", "03.04.1975", "aktiv"}
	for name, in := range map[string]MappingInput{
		"other shapes": {
			Header: []string{"Anna-Lena", "von Müller", "01.02.1980", "aktiv"},
			Rows:   [][]string{peter, peter, peter, peter, peter},
		},
		"one line":     {Header: []string{"Anna-Lena", "von Müller", "aktiv"}},
		"empty column": {Header: []string{"Anna-Lena", "von Müller", "aktiv"}, Rows: [][]string{{"Peter", "Schmidt", ""}, {"Paul", "Meier"}}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, Options{})
			fk := newFake(t, func(body string) string {
				var tokens []string
				for _, tok := range regexp.MustCompile(`⟨P[0-9]+⟩`).FindAllString(body, -1) {
					if !slices.Contains(tokens, tok) {
						tokens = append(tokens, tok)
					}
				}
				if len(tokens) < 2 {
					return `{}`
				}
				return `{"given_name":"` + tokens[0] + `","family_name":"` + tokens[1] + `"}`
			})
			f.set(fk.URL+"/v1", "")
			got, err := f.svc.SuggestMapping(context.Background(), testActor, in)
			if err != nil {
				t.Fatal(err)
			}
			body := fk.lastBody()
			for _, v := range []string{"Anna", "Lena", "Müller", "von", "1980", "Peter", "Schmidt", "Paul", "Meier"} {
				if strings.Contains(body, v) {
					t.Fatalf("%q in request:\n%s", v, body)
				}
			}
			if got["given_name"] != "Anna-Lena" || got["family_name"] != "von Müller" {
				t.Fatalf("mapping %v", got)
			}
		})
	}
}

func TestHeaderIsData(t *testing.T) {
	rows := [][]string{{"Anna", "Müller", "a@b.example", "x"}, {"Bernd", "Schulze", "", "y"}}
	for name, tc := range map[string]struct {
		header []string
		rows   [][]string
		want   bool
	}{
		"header line":        {[]string{"Vorname", "Nachname", "E-Mail", "Bemerkung"}, rows, false},
		"empty header":       {[]string{"Vorname", "", "E-Mail", "Bemerkung"}, rows, false},
		"no rows":            {[]string{"Vorname", "Nachname"}, nil, true},
		"digit":              {[]string{"Vorname", "Nachname", "E-Mail", "Feld 4"}, rows, true},
		"shape of a sample":  {[]string{"Vorname", "Nachname", "E-Mail", "q"}, rows, true},
		"other shapes":       {[]string{"Anna-Lena", "von Müller", "E-Mail", "Bemerkung"}, rows, false},
		"empty column":       {[]string{"Vorname", "Nachname", "E-Mail", "Bemerkung"}, [][]string{{"Anna", "Müller", "", "x"}}, true},
		"short rows":         {[]string{"Vorname", "Nachname", "E-Mail", "Bemerkung"}, [][]string{{"Anna", "Müller", "a@b.example"}}, true},
		"known header shape": {[]string{"Status"}, [][]string{{"Aktiv"}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := headerIsData(tc.header, tc.rows); got != tc.want {
				t.Fatalf("headerIsData = %v, want %v", got, tc.want)
			}
		})
	}
}

// How headers go out: in a header line as they are, with Known values
// replaced; in a record every header but the known ones as a whole
// placeholder.
func TestImportMappingHeaders(t *testing.T) {
	for name, tc := range map[string]struct {
		header []string
		rows   [][]string
		known  []string
		want   []string // patterns of the headers as sent
	}{
		"header line": {[]string{"Vorname", "Status", "Notiz Hansen"}, [][]string{{"Anna", "aktiv", "x"}}, []string{"Hansen"},
			[]string{`^Vorname$`, `^Status$`, `^Notiz ⟨P[0-9]+⟩$`}},
		"record": {[]string{"Vorname", "Status", "Anna-Lena", "Feld 3"}, [][]string{{"Anna", "aktiv", "Peter", "x"}}, nil,
			[]string{`^Vorname$`, `^Status$`, `^⟨P[0-9]+⟩$`, `^⟨P[0-9]+⟩$`}},
	} {
		t.Run(name, func(t *testing.T) {
			p, err := mappingPrompt(MappingInput{Header: tc.header, Rows: tc.rows, HeaderConfirmed: true}, pseudo.New(tc.known...))
			if err != nil {
				t.Fatal(err)
			}
			var req struct{ Columns []struct{ Header string } }
			if err := json.Unmarshal([]byte(p.user), &req); err != nil {
				t.Fatal(err)
			}
			for i, want := range tc.want {
				if sent := req.Columns[i].Header; !regexp.MustCompile(want).MatchString(sent) {
					t.Fatalf("column %d sent %q, want %q", i, sent, want)
				}
			}
		})
	}
}

// Whether a person confirmed the header line: without, every unknown
// header goes out as a placeholder; with, only Known values and headers of
// a line that looks like data do.
func TestImportMappingHeaderConfirmed(t *testing.T) {
	peter := [][]string{{"Peter", "Schmidt"}, {"Paula", "Meier"}}
	for name, tc := range map[string]struct {
		in   MappingInput
		want []string // patterns of the headers as sent
	}{
		"not confirmed": {MappingInput{Header: []string{"Mitgliedsname", "Eintritt"}, Rows: [][]string{{"Anna Müller", "01.02.2020"}}},
			[]string{`^⟨P1⟩$`, `^Eintritt$`}},
		"confirmed": {MappingInput{Header: []string{"Mitgliedsname", "Eintritt"}, Rows: [][]string{{"Anna Müller", "01.02.2020"}}, HeaderConfirmed: true},
			[]string{`^Mitgliedsname$`, `^Eintritt$`}},
		"confirmed names, known": {MappingInput{Header: []string{"Anna-Lena", "von Müller"}, Rows: peter, Known: []string{"Anna-Lena", "von Müller"}, HeaderConfirmed: true},
			[]string{`^⟨P[0-9]+⟩$`, `^⟨P[0-9]+⟩$`}},
		// The documented limit: names in a confirmed header line that
		// the caller does not know go out as they are.
		"confirmed names, not known": {MappingInput{Header: []string{"Anna-Lena", "von Müller"}, Rows: peter, HeaderConfirmed: true},
			[]string{`^Anna-Lena$`, `^von Müller$`}},
		"not confirmed names": {MappingInput{Header: []string{"Anna-Lena", "von Müller"}, Rows: peter},
			[]string{`^⟨P[0-9]+⟩$`, `^⟨P[0-9]+⟩$`}},
		"confirmed with a date": {MappingInput{Header: []string{"Anna", "01.02.1980"}, Rows: [][]string{{"Peter", "03.04.1975"}}, HeaderConfirmed: true},
			[]string{`^⟨P[0-9]+⟩$`, `^⟨P[0-9]+⟩$`}},
	} {
		t.Run(name, func(t *testing.T) {
			p, err := mappingPrompt(tc.in, pseudo.New(tc.in.Known...))
			if err != nil {
				t.Fatal(err)
			}
			var req struct{ Columns []struct{ Header string } }
			if err := json.Unmarshal([]byte(p.user), &req); err != nil {
				t.Fatal(err)
			}
			if len(req.Columns) != len(tc.want) {
				t.Fatalf("%d columns, want %d", len(req.Columns), len(tc.want))
			}
			for i, want := range tc.want {
				if sent := req.Columns[i].Header; !regexp.MustCompile(want).MatchString(sent) {
					t.Fatalf("column %d sent %q, want %q", i, sent, want)
				}
			}
		})
	}
}

// Without the confirmation no unknown header is in the body sent to the
// provider, and the answer maps back.
func TestImportMappingUnconfirmedBody(t *testing.T) {
	f := newFixture(t, Options{})
	fk := newFake(t, func(body string) string {
		return `{"family_name":"` + regexp.MustCompile(`⟨P[0-9]+⟩`).FindString(body) + `","joined_on":"Eintritt"}`
	})
	f.set(fk.URL+"/v1", "")
	in := MappingInput{Header: []string{"Mitgliedsname", "Eintritt", "Bemerkung"}, Rows: [][]string{{"Anna Müller", "01.02.2020", "x"}}}
	got, err := f.svc.SuggestMapping(context.Background(), testActor, in)
	if err != nil {
		t.Fatal(err)
	}
	body := fk.lastBody()
	for _, v := range []string{"Mitgliedsname", "Bemerkung", "Anna", "Müller"} {
		if strings.Contains(body, v) {
			t.Fatalf("%q in request:\n%s", v, body)
		}
	}
	if !strings.Contains(body, "Eintritt") {
		t.Fatalf("known header missing:\n%s", body)
	}
	if got["family_name"] != "Mitgliedsname" || got["joined_on"] != "Eintritt" {
		t.Fatalf("mapping %v", got)
	}
}

// Allowed tells whether a task would go out, without sending or auditing
// anything.
func TestAllowed(t *testing.T) {
	f := newFixture(t, Options{})
	fk := newFake(t, fixed(sampleMapping))
	ctx := context.Background()
	if f.svc.Allowed(ctx, TaskImportMapping) {
		t.Fatal("allowed without a setup")
	}
	f.set(fk.URL+"/v1", testAPIKey)
	if !f.svc.Allowed(ctx, TaskImportMapping) {
		t.Fatal("not allowed with a setup")
	}
	if f.svc.Allowed(ctx, "unknown.task") || f.svc.Allowed(ctx, testTask.id) {
		t.Fatal("unknown task allowed")
	}
	// Another core key cannot decrypt the API key.
	if other := f.service(Options{}, testKey(2)); other.Allowed(ctx, TaskImportMapping) {
		t.Fatal("allowed with an unreadable key")
	}
	if _, err := f.st.DB().Exec(`UPDATE ai_settings SET tasks = '[]'`); err != nil {
		t.Fatal(err)
	}
	if f.svc.Allowed(ctx, TaskImportMapping) {
		t.Fatal("allowed without the task")
	}
	if f.dials.Load() != 0 || fk.requests.Load() != 0 || len(f.calls()) != 0 {
		t.Fatalf("%d connections, %d requests, %d audit entries", f.dials.Load(), fk.requests.Load(), len(f.calls()))
	}
}

// Known values of the input reach the Pseudonymizer of the call.
func TestImportMappingKnown(t *testing.T) {
	f := newFixture(t, Options{})
	fk := newFake(t, fixed(`{}`))
	f.set(fk.URL+"/v1", "")
	in := MappingInput{Header: []string{"Vorname", "Beitrag Kowalczyk"}, Rows: [][]string{{"Anna", "12,00"}}, Known: []string{"Kowalczyk"}, HeaderConfirmed: true}
	if _, err := f.svc.SuggestMapping(context.Background(), testActor, in); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fk.lastBody(), "Kowalczyk") {
		t.Fatalf("request:\n%s", fk.lastBody())
	}
}

// Criterion 5: answers the task cannot take are discarded with the
// fitting error, and audited with their outcome.
func TestImportMappingRejectsAnswers(t *testing.T) {
	big := `{"given_name":"` + strings.Repeat("x", MaxResponse) + `"}`
	for name, tc := range map[string]struct {
		content string
		want    error
		outcome string
	}{
		"unknown field":    {`{"given_name":"Vorname","shoe_size":"Nachname"}`, ErrInvalidAnswer, OutcomeInvalid},
		"invented header":  {`{"given_name":"First name"}`, ErrInvalidAnswer, OutcomeInvalid},
		"header twice":     {`{"given_name":"Vorname","family_name":"Vorname"}`, ErrInvalidAnswer, OutcomeInvalid},
		"no JSON":          {`Sure! Here is the mapping: given_name = Vorname`, ErrInvalidAnswer, OutcomeInvalid},
		"JSON array":       {`["Vorname"]`, ErrInvalidAnswer, OutcomeInvalid},
		"JSON null":        {`null`, ErrInvalidAnswer, OutcomeInvalid},
		"trailing text":    {sampleMapping + ` done`, ErrInvalidAnswer, OutcomeInvalid},
		"number as header": {`{"given_name":1}`, ErrInvalidAnswer, OutcomeInvalid},
		"over 64 KiB":      {big, ErrTooLarge, OutcomeTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, Options{})
			fk := newFake(t, fixed(tc.content))
			f.set(fk.URL+"/v1", "")
			got, err := f.svc.SuggestMapping(context.Background(), testActor, sampleInput())
			if !errors.Is(err, tc.want) || got != nil {
				t.Fatalf("mapping %v, err %v, want %v", got, err, tc.want)
			}
			if recs := f.calls(); len(recs) != 1 || recs[0].Details["outcome"] != tc.outcome {
				t.Fatalf("audit %+v", recs)
			}
		})
	}
}

// Fields without a column may come as null or "".
func TestImportMappingEmptyFields(t *testing.T) {
	f := newFixture(t, Options{})
	fk := newFake(t, fixed(`{"given_name":"Vorname","left_on":null,"status":""}`))
	f.set(fk.URL+"/v1", "")
	got, err := f.svc.SuggestMapping(context.Background(), testActor, sampleInput())
	if err != nil || !maps.Equal(got, clubimport.Mapping{"given_name": "Vorname"}) {
		t.Fatalf("mapping %v, err %v", got, err)
	}
}

// Errors of the provider pass on the status only, never its message.
func TestProviderErrorStatus(t *testing.T) {
	f := newFixture(t, Options{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "quota exceeded for Quirinella", http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)
	f.set(srv.URL, "")
	_, err := f.svc.SuggestMapping(context.Background(), testActor, sampleInput())
	if !errors.Is(err, ErrProvider) || !strings.Contains(err.Error(), "429") || strings.Contains(err.Error(), "quota") {
		t.Fatalf("err %v", err)
	}
	if recs := f.calls(); len(recs) != 1 || recs[0].Details["outcome"] != OutcomeProviderError {
		t.Fatalf("audit %+v", recs)
	}
}

// Criterion 6: a provider slower than the time limit is a timeout.
func TestTimeout(t *testing.T) {
	f := newFixture(t, Options{Timeout: 100 * time.Millisecond})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(release); srv.Close() })
	f.set(srv.URL, "")
	start := time.Now()
	_, err := f.svc.SuggestMapping(context.Background(), testActor, sampleInput())
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err %v, want ErrTimeout", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v", d)
	}
	if recs := f.calls(); len(recs) != 1 || recs[0].Details["outcome"] != OutcomeTimeout {
		t.Fatalf("audit %+v", recs)
	}
}

// Criterion 6: a redirect is not followed.
func TestRedirectNotFollowed(t *testing.T) {
	f := newFixture(t, Options{})
	fk := newFake(t, fixed(sampleMapping))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, fk.URL+"/v1/chat/completions", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	f.set(srv.URL, "")
	if _, err := f.svc.SuggestMapping(context.Background(), testActor, sampleInput()); !errors.Is(err, ErrProvider) || !strings.Contains(err.Error(), "302") {
		t.Fatalf("err %v", err)
	}
	if n := fk.requests.Load(); n != 0 {
		t.Fatalf("redirect followed: %d requests", n)
	}
}

// Criterion 6: plain http to a public address is refused when connecting,
// even if the row got past Set (as after DNS rebinding).
func TestDialRefusesPublicPlainHTTP(t *testing.T) {
	f := newFixture(t, Options{})
	f.set("http://127.0.0.1:9", "")
	if _, err := f.st.DB().Exec(`UPDATE ai_settings SET base_url = 'http://203.0.113.7:9'`); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.SuggestMapping(context.Background(), testActor, sampleInput())
	if !errors.Is(err, ErrProvider) || !errors.Is(err, ErrAddressRefused) {
		t.Fatalf("err %v, want ErrAddressRefused", err)
	}
}

// Country local promises no third party: over https, too, a connection
// to a public address is refused when connecting (as after DNS rebinding).
func TestDialRefusesPublicLocal(t *testing.T) {
	f := newFixture(t, Options{})
	f.set("https://127.0.0.1:9", "")
	if _, err := f.st.DB().Exec(`UPDATE ai_settings SET base_url = 'https://203.0.113.7:9'`); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.SuggestMapping(context.Background(), testActor, sampleInput())
	if !errors.Is(err, ErrProvider) || !errors.Is(err, ErrAddressRefused) {
		t.Fatalf("err %v, want ErrAddressRefused", err)
	}
}

func TestPrivateOnly(t *testing.T) {
	for _, tc := range []struct {
		baseURL, country string
		want             bool
	}{
		{"http://llm.lan/v1", CountryLocal, true},
		{"https://llm.lan/v1", CountryLocal, true},
		{"http://llm.lan/v1", "DE", true},
		{"HTTP://llm.lan/v1", "DE", true},
		{"https://api.example/v1", "DE", false},
		{"HTTPS://api.example/v1", "US", false},
	} {
		r := stored{Settings: Settings{BaseURL: tc.baseURL, Country: tc.country}}
		if got := privateOnly(r); got != tc.want {
			t.Errorf("privateOnly(%s, %s) = %v, want %v", tc.baseURL, tc.country, got, tc.want)
		}
	}
}

func TestAllowedAddr(t *testing.T) {
	for _, c := range []struct {
		addr         string
		plain, tlsOK bool
	}{
		{"127.0.0.1", true, true},
		{"::1", true, true},
		{"10.1.2.3", true, true},
		{"172.16.0.1", true, true},
		{"192.168.1.20", true, true},
		{"fd00::1", true, true},
		{"::ffff:192.168.1.20", true, true},
		{"203.0.113.7", false, true},
		{"8.8.8.8", false, true},
		{"2001:db8::1", false, true},
		{"169.254.169.254", false, false},
		{"fe80::1", false, false},
		{"0.0.0.0", false, false},
		{"224.0.0.1", false, false},
	} {
		a := netip.MustParseAddr(c.addr)
		if got := allowedAddr(a, true); got != c.plain {
			t.Errorf("http %s: %v, want %v", c.addr, got, c.plain)
		}
		if got := allowedAddr(a, false); got != c.tlsOK {
			t.Errorf("https %s: %v, want %v", c.addr, got, c.tlsOK)
		}
	}
}

// Criterion 8: the key goes out as bearer token and lies in the database
// only sealed. With another core.key the AI is off, with a warning and
// without a connection.
func TestAPIKey(t *testing.T) {
	f := newFixture(t, Options{})
	fk := newFake(t, fixed(sampleMapping))
	f.set(fk.URL+"/v1", testAPIKey)
	var row []byte
	if err := f.st.DB().QueryRow(`SELECT CAST(api_key_enc AS BLOB) || CAST(base_url AS BLOB) || CAST(tasks AS BLOB) FROM ai_settings`).Scan(&row); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(row), testAPIKey) {
		t.Fatal("key in plain text in the row")
	}
	if _, err := f.svc.SuggestMapping(context.Background(), testActor, sampleInput()); err != nil {
		t.Fatal(err)
	}
	if fk.lastAuth() != "Bearer "+testAPIKey {
		t.Fatalf("Authorization %q", fk.lastAuth())
	}
	st, ok, err := f.svc.Get(context.Background())
	if err != nil || !ok || !st.APIKeySet || st.KeyUnreadable {
		t.Fatalf("get %+v %v %v", st, ok, err)
	}

	other := f.service(Options{}, testKey(2))
	dials := f.dials.Load()
	if _, err := other.SuggestMapping(context.Background(), testActor, sampleInput()); !errors.Is(err, ErrDisabled) {
		t.Fatalf("other key: err %v", err)
	}
	if f.dials.Load() != dials {
		t.Fatal("connection with an unreadable key")
	}
	if !strings.Contains(f.logs.String(), "cannot be decrypted") || strings.Contains(f.logs.String(), testAPIKey) {
		t.Fatalf("logs:\n%s", f.logs.String())
	}
	if st, _, _ := other.Get(context.Background()); !st.APIKeySet || !st.KeyUnreadable {
		t.Fatalf("get with other key %+v", st)
	}
}

// More than MaxParallel calls at once: the extra one is ErrBusy at once.
func TestBusy(t *testing.T) {
	f := newFixture(t, Options{MaxParallel: 1})
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	fk := newFake(t, func(string) string {
		once.Do(func() { close(entered) })
		<-release
		return sampleMapping
	})
	f.set(fk.URL+"/v1", "")
	done := make(chan error)
	go func() {
		_, err := f.svc.SuggestMapping(context.Background(), testActor, sampleInput())
		done <- err
	}()
	<-entered
	if _, err := f.svc.SuggestMapping(context.Background(), testActor, sampleInput()); !errors.Is(err, ErrBusy) {
		t.Fatalf("second call: %v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	outcomes := map[string]int{}
	for _, r := range f.calls() {
		outcomes[r.Details["outcome"]]++
	}
	if outcomes[OutcomeBusy] != 1 || outcomes[OutcomeOK] != 1 || len(outcomes) != 2 {
		t.Fatalf("outcomes %v", outcomes)
	}
}

// A request over the limit is not sent.
func TestRequestTooLarge(t *testing.T) {
	f := newFixture(t, Options{MaxRequest: 200})
	fk := newFake(t, fixed(sampleMapping))
	f.set(fk.URL+"/v1", "")
	if _, err := f.svc.SuggestMapping(context.Background(), testActor, sampleInput()); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err %v", err)
	}
	if fk.requests.Load() != 0 {
		t.Fatal("request sent")
	}
	if recs := f.calls(); len(recs) != 1 || recs[0].Details["outcome"] != OutcomeTooLarge || recs[0].Details["bytes_out"] != "0" {
		t.Fatalf("audit %+v", recs)
	}
}

// Inputs the task cannot take are refused before anything is sent or
// audited.
func TestImportMappingInvalidInput(t *testing.T) {
	f := newFixture(t, Options{})
	fk := newFake(t, fixed(sampleMapping))
	f.set(fk.URL+"/v1", "")
	many := make([]string, vostable.MaxColumns+1)
	for i := range many {
		many[i] = "c" + itoa(i)
	}
	for name, in := range map[string]any{
		"wrong type":      "Vorname;Nachname",
		"no header":       MappingInput{},
		"too many":        MappingInput{Header: many},
		"repeated header": MappingInput{Header: []string{"Name", "Name"}},
		"long header":     MappingInput{Header: []string{strings.Repeat("x", vostable.MaxHeader+1)}},
	} {
		if _, err := f.svc.Run(context.Background(), testActor, TaskImportMapping, in); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: err %v", name, err)
		}
	}
	if fk.requests.Load() != 0 || len(f.calls()) != 0 {
		t.Fatalf("%d requests, %d audit entries", fk.requests.Load(), len(f.calls()))
	}
}

func TestTest(t *testing.T) {
	f := newFixture(t, Options{})
	fk := newFake(t, fixed(`{"ok": true}`))
	f.set(fk.URL+"/v1", "")
	// Test needs no allowed task.
	if _, err := f.st.DB().Exec(`UPDATE ai_settings SET tasks = '[]'`); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.Test(context.Background(), testActor)
	if err != nil || res.Model != "fake-model-1" || res.Duration <= 0 {
		t.Fatalf("result %+v, err %v", res, err)
	}
	if recs := f.calls(); len(recs) != 1 || recs[0].Details["task"] != "test" || recs[0].Details["outcome"] != OutcomeOK {
		t.Fatalf("audit %+v", recs)
	}
}

func TestShape(t *testing.T) {
	for in, want := range map[string]string{
		"":                            "",
		"   ":                         "",
		"Anna Maria":                  "Aaaa Aaaaa",
		"01.02.2020":                  "99.99.9999",
		"2020-02-01":                  "9999-99-99",
		"Bartholomäus":                "Aaaaaaaaaaaa",
		"anna@example.org":            ShapeEmail,
		"DE89 3704 0044 0532 0130 00": ShapeIBAN,
		"DE89370400440532013001":      "AA99999999999999999999",
		"+49 371 1234567":             "+99 999 9999999",
		"Straße 1/2 (Hof)":            "Aaaaaa 9/9 (Aaa)",
		"ok ✓":                        "aa _",
		strings.Repeat("x", 40):       strings.Repeat("a", maxShape) + "…",
	} {
		if got := Shape(in); got != want {
			t.Errorf("Shape(%q) = %q, want %q", in, got, want)
		}
	}
}
