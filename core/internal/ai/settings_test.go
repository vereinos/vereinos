package ai

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/records"
)

func validInput() Input {
	return Input{BaseURL: "https://api.mistral.example/v1", Model: "mistral-small-latest", APIKey: testAPIKey,
		Tasks: []string{TaskImportMapping}, Country: "FR", Recipient: "Mistral AI SAS", ProcessorContract: true}
}

func TestSetValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		change      func(*Input)
		field, code string
	}{
		"no base url":         {func(in *Input) { in.BaseURL = "" }, "base_url", CodeRequired},
		"ftp":                 {func(in *Input) { in.BaseURL = "ftp://x.example" }, "base_url", CodeInvalid},
		"query":               {func(in *Input) { in.BaseURL = "https://x.example/v1?key=1" }, "base_url", CodeInvalid},
		"user in url":         {func(in *Input) { in.BaseURL = "https://u:p@x.example/v1" }, "base_url", CodeInvalid},
		"no host":             {func(in *Input) { in.BaseURL = "https:///v1" }, "base_url", CodeInvalid},
		"long url":            {func(in *Input) { in.BaseURL = "https://x.example/" + strings.Repeat("a", MaxBaseURLLen) }, "base_url", CodeTooLong},
		"http public ip":      {func(in *Input) { in.BaseURL = "http://203.0.113.7:8080/v1" }, "base_url", CodePlainHTTP},
		"http public name":    {func(in *Input) { in.BaseURL = "http://api.example.org/v1" }, "base_url", CodePlainHTTP},
		"http mixed name":     {func(in *Input) { in.BaseURL = "http://mixed.example/v1" }, "base_url", CodePlainHTTP},
		"http link-local":     {func(in *Input) { in.BaseURL = "http://169.254.169.254" }, "base_url", CodePlainHTTP},
		"unicode host":        {func(in *Input) { in.BaseURL = "https://api.opena\u0130.example/v1" }, "base_url", CodeInvalidChars},
		"escaped unicode":     {func(in *Input) { in.BaseURL = "https://b%C3%BCcher.example/v1" }, "base_url", CodeInvalidChars},
		"unknown kind":        {func(in *Input) { in.Kind = "anthropic" }, "kind", CodeUnknown},
		"no model":            {func(in *Input) { in.Model = " " }, "model", CodeRequired},
		"long model":          {func(in *Input) { in.Model = strings.Repeat("m", MaxModelLen+1) }, "model", CodeTooLong},
		"long key":            {func(in *Input) { in.APIKey = strings.Repeat("k", MaxAPIKeyLen+1) }, "api_key", CodeTooLong},
		"key with newline":    {func(in *Input) { in.APIKey = "a\nb" }, "api_key", CodeInvalidChars},
		"keep and new key":    {func(in *Input) { in.KeepAPIKey = true }, "api_key", CodeInvalid},
		"no task":             {func(in *Input) { in.Tasks = nil }, "tasks", CodeRequired},
		"unknown task":        {func(in *Input) { in.Tasks = []string{"dictation.structure"} }, "tasks", CodeUnknown},
		"test is no task":     {func(in *Input) { in.Tasks = []string{"test"} }, "tasks", CodeUnknown},
		"no country":          {func(in *Input) { in.Country = "" }, "country", CodeRequired},
		"bad country":         {func(in *Input) { in.Country = "USA" }, "country", CodeInvalid},
		"third country plain": {func(in *Input) { in.Country = "US" }, "safeguard", CodeNeedSafeguard},
		"safeguard in the eu": {func(in *Input) { in.Safeguard = SafeguardSCC }, "safeguard", CodeNoThirdCountry},
		"safeguard for local": {func(in *Input) {
			in.BaseURL, in.Country, in.Safeguard = "https://llm.lan/v1", CountryLocal, SafeguardAdequacy
		}, "safeguard", CodeNoThirdCountry},
		"unknown safeguard":  {func(in *Input) { in.Country, in.Safeguard = "US", "bcr" }, "safeguard", CodeInvalid},
		"long recipient":     {func(in *Input) { in.Recipient = strings.Repeat("r", MaxRecipientLen+1) }, "recipient", CodeTooLong},
		"local public https": {func(in *Input) { in.Country = CountryLocal }, "country", CodeLocalPublic},
		"local public ip":    {func(in *Input) { in.BaseURL, in.Country = "https://203.0.113.7/v1", CountryLocal }, "country", CodeLocalPublic},
		"local mixed name":   {func(in *Input) { in.BaseURL, in.Country = "https://mixed.example/v1", CountryLocal }, "country", CodeLocalPublic},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, Options{})
			in := validInput()
			tc.change(&in)
			_, err := f.svc.Set(context.Background(), testActor, in)
			var verr *ValidationError
			if !errors.As(err, &verr) || verr.Fields[tc.field] != tc.code {
				t.Fatalf("err %v, want %s=%s", err, tc.field, tc.code)
			}
			if strings.Contains(err.Error(), testAPIKey) {
				t.Fatal("error names the key")
			}
			if _, ok, _ := f.svc.Get(context.Background()); ok {
				t.Fatal("stored")
			}
		})
	}
}

func TestSetAccepts(t *testing.T) {
	for name, change := range map[string]func(*Input){
		"eu":                func(*Input) {},
		"punycode host":     func(in *Input) { in.BaseURL = "https://xn--bcher-kva.example/v1" },
		"capital scheme":    func(in *Input) { in.BaseURL = "HTTPS://api.mistral.example/v1" },
		"http loopback":     func(in *Input) { in.BaseURL, in.Country, in.APIKey = "http://127.0.0.1:8080/v1", CountryLocal, "" },
		"http localhost":    func(in *Input) { in.BaseURL, in.Country = "http://localhost:11434/v1/", CountryLocal },
		"http private name": func(in *Input) { in.BaseURL, in.Country = "http://llm.lan:8080/v1", CountryLocal },
		"http ipv6 private": func(in *Input) { in.BaseURL, in.Country = "http://[fd00::5]:8080", CountryLocal },
		"https public ip":   func(in *Input) { in.BaseURL = "https://203.0.113.7/v1" },
		"https local":       func(in *Input) { in.BaseURL, in.Country = "https://llm.lan/v1", CountryLocal },
		"us with scc":       func(in *Input) { in.Country, in.Safeguard = "us", SafeguardSCC },
		"ch with adequacy":  func(in *Input) { in.Country, in.Safeguard = "CH", SafeguardAdequacy },
		"eea":               func(in *Input) { in.Country = "NO" },
		"task twice":        func(in *Input) { in.Tasks = []string{TaskImportMapping, " import.mapping"} },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, Options{})
			in := validInput()
			change(&in)
			out, err := f.svc.Set(context.Background(), testActor, in)
			if err != nil {
				t.Fatal(err)
			}
			got, ok, err := f.svc.Get(context.Background())
			if err != nil || !ok || got.BaseURL != out.BaseURL || strings.HasSuffix(got.BaseURL, "/") || !slices.Equal(got.Tasks, []string{TaskImportMapping}) ||
				got.Country != strings.ToUpper(got.Country) && got.Country != CountryLocal || got.APIKeySet != (in.APIKey != "") {
				t.Fatalf("get %+v (%v, %v)", got, ok, err)
			}
		})
	}
}

// Set and Remove write one audit entry each, with kind, host, model,
// country, tasks and whether a key is set, never the key.
func TestSetRemoveAudit(t *testing.T) {
	f := newFixture(t, Options{})
	if _, err := f.svc.Set(context.Background(), testActor, validInput()); err != nil {
		t.Fatal(err)
	}
	ok, err := f.svc.Remove(context.Background(), testActor)
	if err != nil || !ok {
		t.Fatalf("remove %v %v", ok, err)
	}
	if ok, err := f.svc.Remove(context.Background(), testActor); err != nil || ok {
		t.Fatalf("second remove %v %v", ok, err)
	}
	if _, ok, _ := f.svc.Get(context.Background()); ok {
		t.Fatal("still set up")
	}
	for _, action := range []string{ActionSettingsSet, ActionSettingsRemove} {
		recs, err := f.log.List(context.Background(), audit.Filter{Action: action})
		if err != nil || len(recs) != 1 {
			t.Fatalf("%s: %d entries (%v)", action, len(recs), err)
		}
		want := map[string]string{"kind": KindOpenAI, "host": "api.mistral.example", "model": "mistral-small-latest", "country": "FR", "tasks": TaskImportMapping, "api_key": "yes"}
		for k, v := range want {
			if recs[0].Details[k] != v {
				t.Errorf("%s: %s = %q, want %q", action, k, recs[0].Details[k], v)
			}
		}
		for _, v := range recs[0].Details {
			if strings.Contains(v, testAPIKey) {
				t.Errorf("%s names the key", action)
			}
		}
	}
}

func TestRecord(t *testing.T) {
	f := newFixture(t, Options{})
	if _, ok, err := f.svc.Record(context.Background()); ok || err != nil {
		t.Fatalf("without setup: %v %v", ok, err)
	}
	for name, tc := range map[string]struct {
		change     func(*Input)
		categories []string
		transfer   string
	}{
		"eu":    {func(*Input) {}, []string{records.CategoryProcessor}, ""},
		"local": {func(in *Input) { in.BaseURL, in.Country = "http://127.0.0.1:8080/v1", CountryLocal }, []string{records.CategoryInternal}, ""},
		"us":    {func(in *Input) { in.Country, in.Safeguard = "US", SafeguardSCC }, []string{records.CategoryProcessor}, "US/scc"},
		"gb":    {func(in *Input) { in.Country, in.Safeguard = "GB", SafeguardAdequacy }, []string{records.CategoryProcessor}, "GB/adequacy"},
	} {
		t.Run(name, func(t *testing.T) {
			in := validInput()
			tc.change(&in)
			if _, err := f.svc.Set(context.Background(), testActor, in); err != nil {
				t.Fatal(err)
			}
			r, ok, err := f.svc.Record(context.Background())
			if err != nil || !ok || r.ID != records.AIRecordID {
				t.Fatalf("record %+v %v %v", r, ok, err)
			}
			if !slices.Equal(r.RecipientCategories, tc.categories) {
				t.Errorf("categories %v, want %v", r.RecipientCategories, tc.categories)
			}
			var transfer string
			for _, tr := range r.ThirdCountryTransfers {
				transfer += tr.Country + "/" + tr.Safeguard
			}
			if transfer != tc.transfer || r.ThirdCountryTransfers == nil {
				t.Errorf("transfers %+v, want %s", r.ThirdCountryTransfers, tc.transfer)
			}
			if !strings.Contains(r.Recipients.De, in.Model) || !strings.Contains(r.Recipients.En, in.Model) {
				t.Errorf("recipients %+v", r.Recipients)
			}
		})
	}
	// The shared record stays as it was.
	for _, r := range records.Core.Records {
		if r.ID == records.AIRecordID && (len(r.ThirdCountryTransfers) != 0 || len(r.RecipientCategories) != 0 || !strings.Contains(r.Recipients.De, "nicht eingerichtet")) {
			t.Fatalf("records.Core changed: %+v", r)
		}
	}
}

func TestThirdCountry(t *testing.T) {
	for c, want := range map[string]bool{"DE": false, "FR": false, "GR": false, "NO": false, "IS": false, "LI": false, CountryLocal: false, "US": true, "GB": true, "CH": true, "EL": true} {
		if got := ThirdCountry(c); got != want {
			t.Errorf("ThirdCountry(%s) = %v", c, got)
		}
	}
}
