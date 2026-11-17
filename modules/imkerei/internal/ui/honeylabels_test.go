package ui

import (
	"crypto/sha256"
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
)

func TestLabelSheets(t *testing.T) {
	for _, tc := range []struct {
		count, skip, per int
		want             string
	}{
		{0, 0, 4, ""},
		{3, 0, 4, "xxx"},
		{4, 0, 4, "xxxx"},
		{5, 0, 4, "xxxx|x"},
		{2, 3, 4, "...x|x"},
		{0, 2, 4, ".."},
		{8, 1, 4, ".xxx|xxxx|x"},
	} {
		var sheets []string
		for _, s := range LabelSheets(tc.count, tc.skip, tc.per) {
			var b strings.Builder
			for _, used := range s {
				if used {
					b.WriteByte('x')
				} else {
					b.WriteByte('.')
				}
			}
			sheets = append(sheets, b.String())
		}
		if got := strings.Join(sheets, "|"); got != tc.want {
			t.Errorf("LabelSheets(%d, %d, %d) = %q, want %q", tc.count, tc.skip, tc.per, got, tc.want)
		}
	}
}

// The formats of Stockkarte, each with its measures in the style.
func TestLabelFormats(t *testing.T) {
	want := map[string]int{"70x37": 24, "70x42": 21, "63x38": 21, "105x74": 8}
	if len(LabelFormats) != len(want) || LabelFormats[0].ID != "70x37" {
		t.Fatalf("formats %+v", LabelFormats)
	}
	for id, per := range want {
		f, ok := FindLabelFormat(id)
		if !ok || f.PerSheet() != per {
			t.Errorf("%s: %+v", id, f)
		}
		if !strings.Contains(labelsCSS, ".f"+id+" {") {
			t.Errorf("no style for %s", id)
		}
	}
	if _, ok := FindLabelFormat("70X37"); ok {
		t.Errorf("format of another case")
	}
}

func TestFillWeightClass(t *testing.T) {
	for g, want := range map[int]string{10: "w2", 50: "w2", 51: "w3", 200: "w3", 250: "w4", 500: "w4", 1000: "w4", 1001: "w6", 5000: "w6"} {
		if got := fillWeightClass(g); got != want {
			t.Errorf("fillWeightClass(%d) = %s, want %s", g, got, want)
		}
		if !strings.Contains(labelsCSS, "."+want+" {") {
			t.Errorf("no style for %s", want)
		}
	}
}

// Every language has every text, for labels and the trace.
func TestHoneyCatalogs(t *testing.T) {
	for name, catalog := range map[string]any{"labels": labelCatalog, "trace": traceCatalog} {
		m := reflect.ValueOf(catalog)
		if m.Len() != len(Languages) {
			t.Errorf("%s: %d languages", name, m.Len())
		}
		for _, lang := range Languages {
			v := m.MapIndex(reflect.ValueOf(lang))
			if !v.IsValid() {
				t.Fatalf("%s %s: no texts", name, lang)
			}
			for i := range v.NumField() {
				if f := v.Field(i); f.Kind() == reflect.String && f.String() == "" {
					t.Errorf("%s %s: %s is empty", name, lang, v.Type().Field(i).Name)
				}
			}
		}
	}
}

// The styles hide the hints in print, print labels edge to edge and take
// nothing from outside; the CSPs name their hashes.
func TestHoneyCSS(t *testing.T) {
	for _, tc := range []struct {
		name, css, csp string
		want           []string
	}{
		{"labels", labelsCSS, labelsCSP, []string{"@page { size: A4 portrait; margin: 0; }", "break-after: page", ".hint { display: none; }"}},
		{"trace", traceCSS, traceCSP, []string{"@page { size: A4 landscape; margin: 12mm; }", ".hint { display: none; }", "color: black"}},
	} {
		for _, want := range tc.want {
			if !strings.Contains(tc.css, want) {
				t.Errorf("%s lacks %q", tc.name, want)
			}
		}
		for _, bad := range []string{"url(", "@import", "@font-face", "expression("} {
			if strings.Contains(tc.css, bad) {
				t.Errorf("%s holds %q", tc.name, bad)
			}
		}
		sum := sha256.Sum256([]byte(tc.css))
		if want := "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"; tc.csp != want {
			t.Errorf("%s CSP %q", tc.name, tc.csp)
		}
	}
}

func TestFileSafe(t *testing.T) {
	for in, want := range map[string]string{"2026-FT-01": "2026-FT-01", "A/1 b": "A-1-b", "Ä.1_x": "-.1_x"} {
		if got := fileSafe(in); got != want {
			t.Errorf("fileSafe(%q) = %q, want %q", in, got, want)
		}
	}
}
