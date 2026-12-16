package ropa

import (
	"bytes"
	"cmp"
	"fmt"
	"regexp"
	"strings"

	"github.com/vereinos/vereinos/core/internal/i18n"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/records"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// blank is the line to fill in by hand on paper.
const blank = "________________________________"

// Markdown renders r in its language: a head with the controller, date
// and the modules whose part is missing, a table per processing and the
// measures. A detail not given is a blank line to fill in by hand. Every
// text from a module or the controller is escaped, so it can neither break
// a table nor start a heading.
func Markdown(r Register) []byte {
	lang := cmp.Or(Lang(r.Lang), Languages[0])
	var b bytes.Buffer
	fmt.Fprintf(&b, "# %s\n\n", l(lang, "title"))
	c := r.Controller
	var dpo string
	switch {
	case c.DPOAppointed == nil:
	case *c.DPOAppointed:
		dpo = c.DPOContact
	default:
		dpo = l(lang, "noDPO")
	}
	for _, row := range []struct{ key, v string }{
		{"controller", c.ClubName}, {"address", c.Address}, {"representation", c.Representation}, {"contact", c.Contact}, {"dpo", dpo},
	} {
		fmt.Fprintf(&b, "- **%s:** %s\n", l(lang, row.key), lines(row.v))
	}
	fmt.Fprintf(&b, "- **%s:** %s\n\n", l(lang, "generated"), r.GeneratedAt.UTC().Format("2006-01-02 15:04 UTC"))
	if len(c.Missing) > 0 {
		fmt.Fprintf(&b, "%s\n\n", l(lang, "fill"))
	}

	var missing []ModulePart
	for _, m := range r.Modules {
		if m.Status != StatusOK {
			missing = append(missing, m)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintf(&b, "%s\n\n", l(lang, "missing"))
		for _, m := range missing {
			fmt.Fprintf(&b, "- %s (%s): %s\n", escape(m.Name), code(m.ID), l(lang, "status."+m.Status))
		}
		b.WriteString("\n")
	}

	section(&b, lang, l(lang, "core"), ModulePart{Contract: r.Core.Contract, Records: r.Core.Records}, false)
	for _, m := range r.Modules {
		if m.Status == StatusOK {
			section(&b, lang, fmt.Sprintf("%s: %s (%s)", l(lang, "module"), escape(m.Name), code(m.ID)), m, true)
		}
	}

	fmt.Fprintf(&b, "## %s\n\n", l(lang, "toms_title"))
	for _, t := range r.TOMs {
		fmt.Fprintf(&b, "- %s\n", escape(t.In(lang)))
	}
	return b.Bytes()
}

// section renders the records of the core or of a module. A part in v2
// gets the rows of v2; a module in v2 also its measures, one in v1 a note
// that they are missing. The measures of the core follow at the end.
func section(b *bytes.Buffer, lang, title string, p ModulePart, module bool) {
	v2 := p.Contract == vosconform.RecordsV2
	fmt.Fprintf(b, "## %s\n\n", title)
	if module && p.Contract == vosconform.Records {
		fmt.Fprintf(b, "%s\n\n", l(lang, "v1"))
	}
	if len(p.Records) == 0 {
		fmt.Fprintf(b, "%s\n\n", l(lang, "none"))
	}
	for _, rec := range p.Records {
		fmt.Fprintf(b, "### %s\n\n", rec.ID)
		fmt.Fprintf(b, "| %s | %s |\n| --- | --- |\n", l(lang, "field"), l(lang, "value"))
		for _, row := range []struct {
			key string
			t   records.Text
		}{
			{"purpose", rec.Purpose}, {"subjects", rec.DataSubjects}, {"categories", rec.DataCategories},
			{"legal", rec.LegalBasis}, {"recipients", rec.Recipients}, {"retention", rec.Retention},
		} {
			fmt.Fprintf(b, "| %s | %s |\n", l(lang, row.key), escape(row.t.In(lang)))
			if row.key == "purpose" {
				// A table cell holds no list: one row per item below the purpose.
				for _, it := range rec.PurposeItems {
					fmt.Fprintf(b, "|  | • %s |\n", escape(it.In(lang)))
				}
			}
		}
		if v2 {
			fmt.Fprintf(b, "| %s | %s |\n", l(lang, "recipientCats"), categories(lang, rec.RecipientCategories))
			fmt.Fprintf(b, "| %s | %s |\n", l(lang, "transfers"), transfers(lang, rec.ThirdCountryTransfers))
		}
		fmt.Fprintf(b, "| %s | `%s` |\n\n", l(lang, "storage"), rec.Storage)
	}
	if module && v2 {
		fmt.Fprintf(b, "**%s**\n\n", l(lang, "moduleToms"))
		if len(p.TOMs) == 0 {
			fmt.Fprintf(b, "%s\n\n", l(lang, "moduleTomsNone"))
			return
		}
		for _, t := range p.TOMs {
			fmt.Fprintf(b, "- %s\n", escape(t.In(lang)))
		}
		b.WriteString("\n")
	}
}

// l is the fixed text key of the register in lang.
func l(lang, key string) string {
	return i18n.T(lang, "ropa."+key, nil)
}

// label is the text of a value of the enum kind (category, safeguard) of
// the contract; a value the locale files do not know (the schema allows
// none) is shown escaped.
func label(lang, kind, v string) string {
	if s, ok := i18n.Lookup(lang, "ropa.enum."+kind+"."+v); ok {
		return s
	}
	return escape(v)
}

// categories renders the categories of recipients for a table cell.
func categories(lang string, cats []string) string {
	if len(cats) == 0 {
		return l(lang, "nothing")
	}
	out := make([]string, len(cats))
	for i, c := range cats {
		out[i] = label(lang, "category", c)
	}
	return strings.Join(out, ", ")
}

// transfers renders the transfers to third countries for a table cell,
// numbered when there are several.
func transfers(lang string, ts []records.Transfer) string {
	if len(ts) == 0 {
		return l(lang, "nothing")
	}
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = fmt.Sprintf("%s: %s; %s: %s; %s: %s; %s: %s",
			l(lang, "country"), escape(t.Country), l(lang, "recipient"), escape(t.Recipient.In(lang)),
			l(lang, "safeguard"), label(lang, "safeguard", t.Safeguard), l(lang, "details"), escape(t.Details.In(lang)))
		if len(ts) > 1 {
			out[i] = fmt.Sprintf("(%d) %s", i+1, out[i])
		}
	}
	return strings.Join(out, " ")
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
