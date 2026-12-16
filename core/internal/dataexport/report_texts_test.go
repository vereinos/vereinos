package dataexport

import (
	"bytes"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/i18n"
	"github.com/vereinos/vereinos/core/internal/records"
)

// countKeys are the keys of Counted in the core's sections.
var countKeys = []string{"deliveries", "consent_events", "notifications", "mutes", "devices", "push_queued",
	"events", "feeds", "desk_tiles", "module_tiles", "counters", "mcp_connections", "department_memberships", "groups"}

// TestReportTextsExist checks every key the report uses in German and
// English, also those built with printf from the known values.
func TestReportTextsExist(t *testing.T) {
	src, err := os.ReadFile("report.go")
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, m := range regexp.MustCompile(`\{\{(?:t|tv) \S+ "([^"]+)"`).FindAllSubmatch(src, -1) {
		keys = append(keys, string(m[1]))
	}
	if len(keys) < 40 {
		t.Fatalf("found only %d literal keys in report.go", len(keys))
	}
	add := func(prefix string, values ...string) {
		for _, v := range values {
			keys = append(keys, prefix+v)
		}
	}
	add("section.", slices.Collect(maps.Keys(sectionRecords))...)
	add("sstatus.", slices.Collect(maps.Keys(rank))...)
	add("status.", PartOK, PartUnreachable, PartError, PartInvalid, PartTooLarge, PartFilesIncomplete)
	add("file.", PartTooLarge, PartFilesIncomplete)
	add("count.", countKeys...)
	add("", "memberPart")
	add("cat.", "internal", "core", "processor", "third_party", "authority")
	add("sg.", "adequacy", "scc", "bcr", "derogation")
	for _, k := range keys {
		for _, lang := range []string{"de", "en"} {
			if !i18n.Has(lang, textPrefix+k) {
				t.Errorf("%s.json misses %s%s", lang, textPrefix, k)
			}
		}
	}
}

// TestReportEscapesPlaceholders: the translator returns raw text, so the
// values of placeholders are escaped by html/template only.
func TestReportEscapesPlaceholders(t *testing.T) {
	for _, lang := range []string{"de", "en"} {
		var buf bytes.Buffer
		d := reportData{Club: Club{Name: `<script>x</script>`, Contact: `<a href="y">z</a>`}, Core: &records.Doc{}}
		if err := renderReport(&buf, lang, d); err != nil {
			t.Fatal(err)
		}
		html := buf.String()
		if strings.Contains(html, "<script>") || strings.Contains(html, "<a ") {
			t.Fatalf("%s: placeholder value not escaped", lang)
		}
		if !strings.Contains(html, "&lt;script&gt;x&lt;/script&gt;") || !strings.Contains(html, "&lt;a href=&#34;y&#34;&gt;z&lt;/a&gt;") {
			t.Fatalf("%s: placeholder value missing", lang)
		}
	}
}
