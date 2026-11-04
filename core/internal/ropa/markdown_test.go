package ropa

import (
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/records"
)

func testRegister(lang string) Register {
	rec := func(id, purpose string) records.Record {
		t := func(s string) records.Text { return records.Text{De: s + " (de)", En: s + " (en)"} }
		return records.Record{ID: id, Storage: "notes", Purpose: t(purpose), DataCategories: t("Notes"), DataSubjects: t("Members"),
			LegalBasis: t("Art. 6"), Retention: t("Until erased"), Recipients: t("None")}
	}
	return Register{
		GeneratedAt: testNow, Lang: lang, Controller: Controller{ClubName: "Imkerverein Musterstadt"}, Core: records.Core, TOMs: toms,
		Modules: []ModulePart{
			{ID: "alpha", Name: "Alpha", Status: StatusOK, Records: []records.Record{rec("notes", "Notizen")}},
			{ID: "chat", Name: "Chat", Status: StatusUnreachable, Records: []records.Record{}},
			{ID: "imkerei", Name: "Imkerei", Status: StatusInvalid, Records: []records.Record{}},
		},
	}
}

func TestMarkdown(t *testing.T) {
	for _, c := range []struct {
		lang                                      string
		title, generated, fill, toms, unreachable string
	}{
		{"de", "# Verzeichnis von Verarbeitungstätigkeiten (Art. 30 DSGVO)", "**Stand:** 2026-11-04 09:30 UTC", "kennt VereinOS noch nicht. Tragt sie von Hand in die leeren Zeilen", "## Technische und organisatorische Maßnahmen", "- Chat (`chat`): nicht erreichbar"},
		{"en", "# Record of processing activities (Art. 30 GDPR)", "**As of:** 2026-11-04 09:30 UTC", "does not know address, representation and data protection officer yet. Fill them in by hand", "## Technical and organisational measures", "- Chat (`chat`): not reachable"},
	} {
		t.Run(c.lang, func(t *testing.T) {
			md := string(Markdown(testRegister(c.lang)))
			for _, want := range []string{c.title, "Imkerverein Musterstadt", c.generated, c.fill, c.toms, c.unreachable, "(`imkerei`):", "### notes", "/hilfe/verarbeitungsverzeichnis"} {
				if !strings.Contains(md, want) {
					t.Errorf("missing %q in\n%s", want, md)
				}
			}
			for _, r := range records.Core.Records {
				if !strings.Contains(md, "### "+r.ID+"\n") {
					t.Errorf("record %s missing", r.ID)
				}
			}
			// One line per missing module, none for the module that answered.
			if n := strings.Count(md, "(`chat`)"); n != 1 {
				t.Errorf("chat named %d times", n)
			}
			other := map[string]string{"de": "(en)", "en": "(de)"}[c.lang]
			if strings.Contains(md, other) || !strings.Contains(md, "Notizen ("+c.lang+")") {
				t.Errorf("texts not in %s", c.lang)
			}
			if c.lang == "en" && strings.Contains(md, records.Core.Records[0].Purpose.De) {
				t.Error("German core text in the English file")
			}
		})
	}
}

func TestMarkdownEscapesModuleTexts(t *testing.T) {
	r := testRegister("de")
	evil := "a | b\n# heading\r\n<script>x</script> [link](javascript:x) `code` back\\slash"
	r.Modules[0].Name = "# Fake\nname"
	r.Modules[0].Records[0].Purpose.De = evil
	r.Modules[0].Records[0].Recipients.De = "## Kein Titel"
	md := string(Markdown(r))
	for _, bad := range []string{"\n# heading", "\n# Fake", "a | b", " <script>", " [link]", " `code`", "\n## Kein Titel"} {
		if strings.Contains(md, bad) {
			t.Errorf("unescaped %q in\n%s", bad, md)
		}
	}
	for _, want := range []string{`| Zweck | a \| b # heading \<script>x\</script> \[link](javascript:x) \` + "`code\\`" + ` back\\slash |`, `| Empfänger | \## Kein Titel |`, "## Modul: \\# Fake name (`alpha`)"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in\n%s", want, md)
		}
	}
}

func TestEscape(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"plain", "plain"},
		{"  # x ", `\# x`},
		{"a|b", `a\|b`},
		{"a\nb\r\nc\rd", "a b c d"},
		{`\|`, `\\\|`},
		{"<b>", `\<b>`},
	} {
		if got := escape(c.in); got != c.want {
			t.Errorf("escape(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := code("Bad ID`"); got != "Bad ID\\`" {
		t.Errorf("code of an invalid ID = %q", got)
	}
}
