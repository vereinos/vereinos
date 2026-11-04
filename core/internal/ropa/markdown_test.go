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
		GeneratedAt: testNow, Lang: lang, Controller: Controller{ClubName: "Imkerverein Musterstadt", Missing: []string{"address", "representation", "contact", "dpo"}}, Core: records.Core, TOMs: toms,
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
		{"de", "# Verzeichnis von Verarbeitungstätigkeiten (Art. 30 DSGVO)", "**Stand:** 2026-11-04 09:30 UTC", "Einige Angaben zum Verantwortlichen fehlen noch.", "## Technische und organisatorische Maßnahmen", "- Chat (`chat`): nicht erreichbar"},
		{"en", "# Record of processing activities (Art. 30 GDPR)", "**As of:** 2026-11-04 09:30 UTC", "Some details of the controller are still missing.", "## Technical and organisational measures", "- Chat (`chat`): not reachable"},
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

func TestMarkdownController(t *testing.T) {
	yes, no := true, false
	for _, c := range []struct {
		name, lang string
		ctrl       Controller
		want, not  []string
	}{
		{
			name: "nothing given", lang: "de",
			ctrl: Controller{Missing: []string{"club_name", "address", "representation", "contact", "dpo"}},
			want: []string{"- **Verantwortlicher:** " + blank + "\n", "- **Anschrift:** " + blank + "\n", "- **Vertretung (Vorstand nach § 26 BGB):** " + blank + "\n",
				"- **Kontakt:** " + blank + "\n", "- **Datenschutzbeauftragter:** " + blank + "\n", "Einige Angaben zum Verantwortlichen fehlen noch."},
		},
		{
			name: "all given, officer designated", lang: "de",
			ctrl: Controller{ClubName: "Imkerverein", Address: "Lindenweg 1\n09111 Chemnitz", Representation: "Erika Muster\nMax Muster", Contact: "vorstand@example.org",
				DPOAppointed: &yes, DPOContact: "Dr. Daten, dsb@example.org", Missing: []string{}},
			want: []string{"- **Verantwortlicher:** Imkerverein\n", "- **Anschrift:** Lindenweg 1\\\n  09111 Chemnitz\n", "- **Vertretung (Vorstand nach § 26 BGB):** Erika Muster\\\n  Max Muster\n",
				"- **Kontakt:** vorstand@example.org\n", "- **Datenschutzbeauftragter:** Dr. Daten, dsb@example.org\n"},
			not: []string{blank, "Einige Angaben"},
		},
		{
			name: "no officer, English", lang: "en",
			ctrl: Controller{ClubName: "Beekeepers", Address: "1 Lime Road", Representation: "Erika Muster", Contact: "board@example.org", DPOAppointed: &no, DPOContact: "ignored", Missing: []string{}},
			want: []string{"- **Controller:** Beekeepers\n", "- **Address:** 1 Lime Road\n", "- **Representation (board):** Erika Muster\n", "- **Contact:** board@example.org\n",
				"- **Data protection officer:** No data protection officer designated\n"},
			not: []string{blank, "ignored", "Some details"},
		},
		{
			name: "officer not said, German", lang: "de",
			ctrl: Controller{ClubName: "Imkerverein", Address: "Lindenweg 1", Representation: "Erika Muster", Contact: "x@example.org", Missing: []string{"dpo"}},
			want: []string{"- **Datenschutzbeauftragter:** " + blank + "\n", "Einige Angaben zum Verantwortlichen fehlen noch."},
		},
		{
			name: "no officer, German", lang: "de",
			ctrl: Controller{ClubName: "Imkerverein", DPOAppointed: &no, Missing: []string{"address", "representation", "contact"}},
			want: []string{"- **Datenschutzbeauftragter:** Kein Datenschutzbeauftragter benannt\n"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := testRegister(c.lang)
			r.Controller = c.ctrl
			md := string(Markdown(r))
			for _, w := range c.want {
				if !strings.Contains(md, w) {
					t.Errorf("missing %q in\n%s", w, md)
				}
			}
			for _, n := range c.not {
				if strings.Contains(md, n) {
					t.Errorf("unexpected %q in\n%s", n, md)
				}
			}
		})
	}
}

// A detail of the controller is free text: on its continuation lines it
// can neither start a list, quote, heading or rule nor leave its item.
func TestMarkdownEscapesControllerLines(t *testing.T) {
	r := testRegister("de")
	r.Controller.Address = "Lindenweg 1\r\n- Liste\n# Titel\n> Zitat\n1. Vorsitz\n---\n\n<b>x</b> | y\\"
	md := string(Markdown(r))
	want := "- **Anschrift:** Lindenweg 1\\\n  \\- Liste\\\n  \\# Titel\\\n  \\> Zitat\\\n  1\\. Vorsitz\\\n  \\---\\\n  \\<b>x\\</b> \\| y\\\\\n"
	if !strings.Contains(md, want) {
		t.Errorf("missing %q in\n%s", want, md)
	}
}

func TestEscapeBlockStart(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"plain", "plain"},
		{"- a", `\- a`},
		{"+ a", `\+ a`},
		{"* a", `\* a`},
		{"> a", `\> a`},
		{"===", `\===`},
		{"~~~", `\~~~`},
		{"___", `\___`},
		{"12. a", `12\. a`},
		{"3) a", `3\) a`},
		{"09111 Chemnitz", "09111 Chemnitz"},
		{"1234567890. a", "1234567890. a"},
	} {
		if got := escapeBlockStart(c.in); got != c.want {
			t.Errorf("escapeBlockStart(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
