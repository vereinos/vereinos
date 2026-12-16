package ropa

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/i18n"
	"github.com/vereinos/vereinos/core/internal/records"
	"github.com/vereinos/vereinos/sdk/contracts"
	"github.com/vereinos/vereinos/sdk/vosconform"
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

// registerV1AndV2 has a module in v1 and one in v2 with a transfer to GB
// on its first record and nothing on its second.
func registerV1AndV2(lang string) Register {
	r := testRegister(lang)
	t := func(s string) records.Text { return records.Text{De: s + " (de)", En: s + " (en)"} }
	tiles := r.Modules[0].Records[0]
	tiles.ID, tiles.RecipientCategories = "map-tiles", []string{"third_party", "internal"}
	tiles.ThirdCountryTransfers = []records.Transfer{{Country: "GB", Recipient: t("OpenStreetMap Foundation"), Safeguard: "adequacy", Details: t("Standard-Host")}}
	quiet := r.Modules[0].Records[0]
	quiet.ID, quiet.RecipientCategories, quiet.ThirdCountryTransfers = "quiet", []string{}, []records.Transfer{}
	r.Modules = []ModulePart{
		{ID: "alpha", Name: "Alpha", Status: StatusOK, Contract: "vos-records.v1", TOMs: []records.Text{}, Records: r.Modules[0].Records},
		{ID: "imkerei", Name: "Imkerei", Status: StatusOK, Contract: "vos-records.v2", TOMs: []records.Text{t("Karte nur nach Klick")}, Records: []records.Record{tiles, quiet}},
	}
	return r
}

func TestMarkdownV1AndV2(t *testing.T) {
	for _, c := range []struct {
		lang string
		want []string
	}{
		{"de", []string{
			"## Modul: Alpha (`alpha`)\n\nAngaben zu Empfängerkategorien, Drittlandübermittlung und Maßnahmen fehlen (Modul nutzt vos-records.v1).\n\n### notes",
			"| Empfängerkategorien | Dritte in eigener Verantwortung, Berechtigte Personen im Verein |\n",
			"| Drittlandübermittlung | Land: GB; Empfänger: OpenStreetMap Foundation (de); Garantie: Angemessenheitsbeschluss (Art. 45 DSGVO); Details: Standard-Host (de) |\n",
			"### quiet\n\n| Angabe | Inhalt |\n| --- | --- |\n",
			"| Empfängerkategorien | Keine |\n| Drittlandübermittlung | Keine |\n| Speicherort | `notes` |\n",
			"**Maßnahmen des Moduls**\n\n- Karte nur nach Klick (de)\n\n## Technische",
		}},
		{"en", []string{
			"## Module: Alpha (`alpha`)\n\nCategories of recipients, transfers to third countries and measures are missing (module uses vos-records.v1).\n\n### notes",
			"| Categories of recipients | Third parties acting as controllers, Authorised persons in the club |\n",
			"| Transfers to third countries | Country: GB; Recipient: OpenStreetMap Foundation (en); Safeguard: Adequacy decision (Art. 45 GDPR); Details: Standard-Host (en) |\n",
			"| Categories of recipients | None |\n| Transfers to third countries | None |\n",
			"**Measures of the module**\n\n- Karte nur nach Klick (en)\n\n## Technical",
		}},
	} {
		t.Run(c.lang, func(t *testing.T) {
			md := string(Markdown(registerV1AndV2(c.lang)))
			for _, w := range c.want {
				if !strings.Contains(md, w) {
					t.Errorf("missing %q in\n%s", w, md)
				}
			}
			// The v1 module has none of the rows of v2; the core (v2) has
			// them for each record.
			label := l(c.lang, "recipientCats")
			if n, want := strings.Count(md, "| "+label+" |"), 2+len(records.Core.Records); n != want {
				t.Errorf("%d rows %q, want %d (the records of the core and of the v2 module)", n, label, want)
			}
			if n := strings.Count(md, l(c.lang, "v1")); n != 1 {
				t.Errorf("note on v1 %d times", n)
			}
		})
	}
}

// TestMarkdownCore: the core is in v2, so its section has the rows of v2
// with the transfer of push, but neither measures of a module nor the
// note on v1; its measures are those at the end.
func TestMarkdownCore(t *testing.T) {
	for _, c := range []struct {
		lang string
		want []string
	}{
		{"de", []string{"| Drittlandübermittlung | (1) Land: US; Empfänger: Push-Dienste von Google LLC (Firebase Cloud Messaging) und Microsoft Corp. (Windows Push Notification Services); Garantie: Angemessenheitsbeschluss (Art. 45 DSGVO); Details: Angemessenheitsbeschluss zum EU-US Data Privacy Framework vom 10. Juli 2023, beide Unternehmen zertifiziert (Stand 2026-11).", "(2) Land: US; Empfänger: Push-Dienste von Apple Inc. (Safari) und Mozilla Corporation (Firefox); Garantie: Ausnahme für bestimmte Fälle (Art. 49 DSGVO); Details: Kein Angemessenheitsbeschluss:", "Standardvertragsklauseln mit dem Verein gibt es nicht.", "ausdrücklicher Einwilligung der Person beim Einschalten von Push"}},
		{"en", []string{"| Transfers to third countries | (1) Country: US; Recipient: Push services of Google LLC (Firebase Cloud Messaging) and Microsoft Corp. (Windows Push Notification Services); Safeguard: Adequacy decision (Art. 45 GDPR); Details: Adequacy decision on the EU-US Data Privacy Framework of 10 July 2023, both companies certified (as of 2026-11).", "(2) Country: US; Recipient: Push services of Apple Inc. (Safari) and Mozilla Corporation (Firefox); Safeguard: Derogation for specific situations (Art. 49 GDPR); Details: No adequacy decision:", "The association has no standard contractual clauses with them.", "explicit consent of the person when turning on push"}},
	} {
		t.Run(c.lang, func(t *testing.T) {
			md := string(Markdown(testRegister(c.lang)))
			lbl := func(key string) string { return l(c.lang, key) }
			start := strings.Index(md, "## "+lbl("core")+"\n")
			end := strings.Index(md, "## "+lbl("module")+": ")
			if start < 0 || end < start {
				t.Fatalf("no core section in\n%s", md)
			}
			core := md[start:end]
			push, _, _ := strings.Cut(core[strings.Index(core, "### push_subscriptions\n\n"):], "\n\n### ")
			for _, want := range c.want {
				if !strings.Contains(push, want) {
					t.Errorf("push_subscriptions without %q:\n%s", want, push)
				}
			}
			if !strings.Contains(push, "| "+lbl("recipientCats")+" | "+label(c.lang, "category", "third_party")+" |") {
				t.Errorf("push_subscriptions without its category:\n%s", push)
			}
			for _, bad := range []string{lbl("moduleToms"), lbl("v1")} {
				if strings.Contains(core, bad) {
					t.Errorf("core section has %q", bad)
				}
			}
			if n := strings.Count(core, "| "+lbl("transfers")+" | "+lbl("nothing")+" |"); n != len(records.Core.Records)-2 {
				t.Errorf("%d records without transfer, want %d", n, len(records.Core.Records)-2)
			}
		})
	}
}

func TestMarkdownV2Details(t *testing.T) {
	t.Run("no measures of its own", func(t *testing.T) {
		r := registerV1AndV2("de")
		r.Modules[1].TOMs = []records.Text{}
		md := string(Markdown(r))
		if !strings.Contains(md, "**Maßnahmen des Moduls**\n\nKeine eigenen; es gelten die Maßnahmen des Kerns (unten).\n\n") {
			t.Errorf("no note on measures in\n%s", md)
		}
	})
	t.Run("no records", func(t *testing.T) {
		r := registerV1AndV2("en")
		r.Modules[1].Records = []records.Record{}
		md := string(Markdown(r))
		if !strings.Contains(md, "No processings reported.\n\n**Measures of the module**\n\n- Karte nur nach Klick (en)\n") {
			t.Errorf("measures missing without records in\n%s", md)
		}
	})
	t.Run("several transfers", func(t *testing.T) {
		r := registerV1AndV2("de")
		tr := &r.Modules[1].Records[0].ThirdCountryTransfers
		*tr = append(*tr, records.Transfer{Country: "US", Recipient: records.Text{De: "Anbieter", En: "Provider"}, Safeguard: "scc", Details: records.Text{De: "DPF", En: "DPF"}})
		md := string(Markdown(r))
		if !strings.Contains(md, "| Drittlandübermittlung | (1) Land: GB; ") || !strings.Contains(md, " (2) Land: US; Empfänger: Anbieter; Garantie: Standardvertragsklauseln (Art. 46 Abs. 2 lit. c DSGVO); Details: DPF |") {
			t.Errorf("transfers not numbered in\n%s", md)
		}
	})
	t.Run("escaped", func(t *testing.T) {
		r := registerV1AndV2("de")
		rec := &r.Modules[1].Records[0]
		rec.ThirdCountryTransfers[0].Details.De = "# Titel | Spalte\n## Zweiter"
		rec.ThirdCountryTransfers[0].Recipient.De = "<b>x</b> [link](javascript:x)"
		r.Modules[1].TOMs[0].De = "# Maßnahme | mit `code`"
		md := string(Markdown(r))
		for _, bad := range []string{"\n# Titel", "Titel | Spalte", "\n## Zweiter", " <b>", " [link]", "\n- # Maßnahme", "Maßnahme | mit"} {
			if strings.Contains(md, bad) {
				t.Errorf("unescaped %q in\n%s", bad, md)
			}
		}
		for _, want := range []string{`Empfänger: \<b>x\</b> \[link](javascript:x);`, `Details: \# Titel \| Spalte ## Zweiter |`, "- \\# Maßnahme \\| mit \\`code\\`\n"} {
			if !strings.Contains(md, want) {
				t.Errorf("missing %q in\n%s", want, md)
			}
		}
	})
}

// TestLabelsInBothLanguages: every fixed text Markdown asks for, each
// status of a missing module and each measure of the core exists in German
// and English itself, without fallback.
func TestLabelsInBothLanguages(t *testing.T) {
	src, err := os.ReadFile("markdown.go")
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, m := range regexp.MustCompile(`l\(lang, "([^"]+)"\)|\{"(\w+)", (?:c|rec|dpo)\b`).FindAllStringSubmatch(string(src), -1) {
		keys = append(keys, m[1]+m[2])
	}
	if len(keys) < 30 {
		t.Fatalf("only %d keys found in markdown.go: %v", len(keys), keys)
	}
	for _, s := range []string{StatusUnreachable, StatusInvalid, StatusTooLarge} {
		keys = append(keys, "status."+s)
	}
	for _, k := range tomKeys {
		keys = append(keys, "core_toms."+k)
	}
	for _, lang := range Languages {
		for _, k := range keys {
			if !i18n.Has(lang, "ropa."+k) {
				t.Errorf("%s: no text for ropa.%s", lang, k)
			}
		}
	}
}

// TestTOMs: the measures of the core have their placeholder filled; the
// last names the help page.
func TestTOMs(t *testing.T) {
	if len(toms) != len(tomKeys) {
		t.Fatalf("%d measures, want %d", len(toms), len(tomKeys))
	}
	for i, m := range toms {
		for _, lang := range Languages {
			if s := m.In(lang); s == "" || strings.Contains(s, "{{") {
				t.Errorf("measure %s in %s: %q", tomKeys[i], lang, s)
			}
		}
	}
	last := toms[len(toms)-1]
	if !strings.Contains(last.De, HelpPath) || !strings.Contains(last.En, HelpPath) {
		t.Errorf("last measure without %s: %+v", HelpPath, last)
	}
}

// TestLabelsOfTheEnums: every value of the enums of vos-records.v2 has a
// label, so a new one cannot reach the Markdown raw.
func TestLabelsOfTheEnums(t *testing.T) {
	raw, err := contracts.FS.ReadFile(vosconform.RecordsV2 + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Properties struct {
			Records struct {
				Items struct {
					Properties struct {
						Categories struct {
							Items struct {
								Enum []string `json:"enum"`
							} `json:"items"`
						} `json:"recipient_categories"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"records"`
		} `json:"properties"`
		Defs struct {
			Transfer struct {
				Properties struct {
					Safeguard struct {
						Enum []string `json:"enum"`
					} `json:"safeguard"`
				} `json:"properties"`
			} `json:"transfer"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	cats, guards := s.Properties.Records.Items.Properties.Categories.Items.Enum, s.Defs.Transfer.Properties.Safeguard.Enum
	if len(cats) != 5 || len(guards) != 4 {
		t.Fatalf("enums %v %v", cats, guards)
	}
	for _, lang := range Languages {
		for _, c := range cats {
			if !i18n.Has(lang, "ropa.enum.category."+c) {
				t.Errorf("%s: no label for category %s", lang, c)
			}
		}
		for _, g := range guards {
			if !i18n.Has(lang, "ropa.enum.safeguard."+g) {
				t.Errorf("%s: no label for safeguard %s", lang, g)
			}
		}
	}
}
