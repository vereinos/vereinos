package ropa

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
	"codeberg.org/oerm/vereinos/core/internal/records"
)

// labels are the fixed texts of the Markdown per language.
var labels = map[string]map[string]string{
	"de": {
		"title":           "Verzeichnis von Verarbeitungstätigkeiten (Art. 30 DSGVO)",
		"controller":      "Verantwortlicher",
		"address":         "Anschrift",
		"representation":  "Vertretung (Vorstand nach § 26 BGB)",
		"contact":         "Kontakt",
		"dpo":             "Datenschutzbeauftragter",
		"noDPO":           "Kein Datenschutzbeauftragter benannt",
		"generated":       "Stand",
		"fill":            "Einige Angaben zum Verantwortlichen fehlen noch. Ergänzt sie in VereinOS unter Verwaltung → Verarbeitungsverzeichnis oder tragt sie von Hand in die leeren Zeilen oben ein.",
		"missing":         "Diese Module haben keinen gültigen Beitrag geliefert; ihre Verarbeitungen fehlen:",
		"core":            "Kern",
		"module":          "Modul",
		"none":            "Keine Verarbeitungen gemeldet.",
		"field":           "Angabe",
		"value":           "Inhalt",
		"purpose":         "Zweck",
		"subjects":        "Betroffene",
		"categories":      "Datenarten",
		"legal":           "Rechtsgrundlage",
		"recipients":      "Empfänger",
		"retention":       "Frist",
		"storage":         "Speicherort",
		"toms":            "Technische und organisatorische Maßnahmen (Art. 32 DSGVO)",
		StatusUnreachable: "nicht erreichbar",
		StatusInvalid:     "ungültige Antwort",
		StatusTooLarge:    "Antwort zu groß",
	},
	"en": {
		"title":           "Record of processing activities (Art. 30 GDPR)",
		"controller":      "Controller",
		"address":         "Address",
		"representation":  "Representation (board)",
		"contact":         "Contact",
		"dpo":             "Data protection officer",
		"noDPO":           "No data protection officer designated",
		"generated":       "As of",
		"fill":            "Some details of the controller are still missing. Add them in VereinOS under Administration → Record of processing, or fill them in by hand on the blank lines above.",
		"missing":         "These modules gave no valid part; their processings are missing:",
		"core":            "Core",
		"module":          "Module",
		"none":            "No processings reported.",
		"field":           "Item",
		"value":           "Content",
		"purpose":         "Purpose",
		"subjects":        "Data subjects",
		"categories":      "Data categories",
		"legal":           "Legal basis",
		"recipients":      "Recipients",
		"retention":       "Retention",
		"storage":         "Storage",
		"toms":            "Technical and organisational measures (Art. 32 GDPR)",
		StatusUnreachable: "not reachable",
		StatusInvalid:     "invalid answer",
		StatusTooLarge:    "answer too large",
	},
}

// blank is the line to fill in by hand on paper.
const blank = "________________________________"

// Markdown renders r in its language: a head with the controller, date
// and the modules whose part is missing, a table per processing and the
// measures. A detail not given is a blank line to fill in by hand. Every
// text from a module or the controller is escaped, so it can neither break
// a table nor start a heading.
func Markdown(r Register) []byte {
	l := labels[r.Lang]
	if l == nil {
		l = labels[Languages[0]]
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "# %s\n\n", l["title"])
	c := r.Controller
	var dpo string
	switch {
	case c.DPOAppointed == nil:
	case *c.DPOAppointed:
		dpo = c.DPOContact
	default:
		dpo = l["noDPO"]
	}
	for _, row := range []struct{ key, v string }{
		{"controller", c.ClubName}, {"address", c.Address}, {"representation", c.Representation}, {"contact", c.Contact}, {"dpo", dpo},
	} {
		fmt.Fprintf(&b, "- **%s:** %s\n", l[row.key], lines(row.v))
	}
	fmt.Fprintf(&b, "- **%s:** %s\n\n", l["generated"], r.GeneratedAt.UTC().Format("2006-01-02 15:04 UTC"))
	if len(c.Missing) > 0 {
		fmt.Fprintf(&b, "%s\n\n", l["fill"])
	}

	var missing []ModulePart
	for _, m := range r.Modules {
		if m.Status != StatusOK {
			missing = append(missing, m)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintf(&b, "%s\n\n", l["missing"])
		for _, m := range missing {
			fmt.Fprintf(&b, "- %s (%s): %s\n", escape(m.Name), code(m.ID), l[m.Status])
		}
		b.WriteString("\n")
	}

	section(&b, l, r.Lang, l["core"], r.Core.Records)
	for _, m := range r.Modules {
		if m.Status == StatusOK {
			section(&b, l, r.Lang, fmt.Sprintf("%s: %s (%s)", l["module"], escape(m.Name), code(m.ID)), m.Records)
		}
	}

	fmt.Fprintf(&b, "## %s\n\n", l["toms"])
	for _, t := range r.TOMs {
		fmt.Fprintf(&b, "- %s\n", escape(t.In(r.Lang)))
	}
	return b.Bytes()
}

func section(b *bytes.Buffer, l map[string]string, lang, title string, recs []records.Record) {
	fmt.Fprintf(b, "## %s\n\n", title)
	if len(recs) == 0 {
		fmt.Fprintf(b, "%s\n\n", l["none"])
		return
	}
	for _, rec := range recs {
		fmt.Fprintf(b, "### %s\n\n", rec.ID)
		fmt.Fprintf(b, "| %s | %s |\n| --- | --- |\n", l["field"], l["value"])
		for _, row := range []struct {
			key string
			t   records.Text
		}{
			{"purpose", rec.Purpose}, {"subjects", rec.DataSubjects}, {"categories", rec.DataCategories},
			{"legal", rec.LegalBasis}, {"recipients", rec.Recipients}, {"retention", rec.Retention},
		} {
			fmt.Fprintf(b, "| %s | %s |\n", l[row.key], escape(row.t.In(lang)))
		}
		fmt.Fprintf(b, "| %s | `%s` |\n\n", l["storage"], rec.Storage)
	}
}

// escaper keeps a text on one line and inside its table cell: backslash
// first, so an escape of the text cannot undo ours; <, [ and ` so no HTML
// tag, link or code span starts.
var escaper = strings.NewReplacer(`\`, `\\`, "|", `\|`, "<", `\<`, "[", `\[`, "`", "\\`", "\r\n", " ", "\n", " ", "\r", " ")

// escape makes s safe for one line of Markdown: no line breaks, no cell
// borders, no heading at its start.
func escape(s string) string {
	s = strings.TrimSpace(escaper.Replace(s))
	if strings.HasPrefix(s, "#") {
		s = `\` + s
	}
	return s
}

// lines renders a text of the controller in a list item: each line
// escaped, joined by hard line breaks and indented under the item; a text
// not given is the blank line.
func lines(s string) string {
	var out []string
	for line := range strings.Lines(s) {
		if line = escapeBlockStart(escape(line)); line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return blank
	}
	return strings.Join(out, "\\\n  ")
}

// blockStart matches what would start a list, quote, thematic break,
// setext underline or fence on a continuation line, with a number of an
// ordered list in group 1.
var blockStart = regexp.MustCompile(`^(?:[-+*>=~_]|(\d{1,9})[.)])`)

// escapeBlockStart masks the start of a line that would otherwise begin a
// block; a number stays and its delimiter is masked.
func escapeBlockStart(s string) string {
	m := blockStart.FindStringSubmatchIndex(s)
	switch {
	case m == nil:
		return s
	case m[2] >= 0:
		return s[:m[3]] + `\` + s[m[3]:]
	default:
		return `\` + s
	}
}

// code shows a module ID as code; an ID outside the pattern of the
// manifest (status invalid) only escaped.
func code(id string) string {
	if manifest.ValidID(id) {
		return "`" + id + "`"
	}
	return escape(id)
}
