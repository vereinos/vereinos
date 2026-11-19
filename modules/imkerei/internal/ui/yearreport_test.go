package ui

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// Every language has every text of the year report.
func TestYearCatalog(t *testing.T) {
	for _, lang := range Languages {
		tx, ok := yearCatalog[lang]
		if !ok {
			t.Fatalf("%s: no texts", lang)
		}
		v := reflect.ValueOf(tx)
		for i := range v.NumField() {
			if f := v.Field(i); f.Kind() == reflect.String && v.Type().Field(i).IsExported() && f.String() == "" {
				t.Errorf("%s: %s is empty", lang, v.Type().Field(i).Name)
			}
		}
	}
}

// The title names the bee year with both years, the page its period.
func TestYearPage(t *testing.T) {
	loc := time.UTC
	for _, tc := range []struct {
		basis, lang, title, period string
	}{
		{store.BasisCalendar, "de", "Jahresübersicht 2026", "Zeitraum 01.01.2026 bis 31.12.2026"},
		{store.BasisBeeYear, "de", "Jahresübersicht Bienenjahr 2026/27", "Zeitraum 01.08.2026 bis 31.07.2027"},
		{store.BasisBeeYear, "en", "Year report bee year 2026/27", "Period 2026-08-01 to 2027-07-31"},
	} {
		p, err := store.NewYearPeriod(tc.basis, 2026, time.Time{}, loc)
		if err != nil {
			t.Fatal(err)
		}
		page := YearReport{YearReport: store.YearReport{YearPeriod: p}, Location: loc}.page(tc.lang)
		if page.Title != tc.title || page.Period != tc.period || !strings.Contains(page.Cutoff, "2026") {
			t.Errorf("%s %s: %q, %q, %q", tc.basis, tc.lang, page.Title, page.Period, page.Cutoff)
		}
	}
}
