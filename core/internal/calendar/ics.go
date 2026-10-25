package calendar

import (
	"bytes"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// maxLineOctets is where RFC 5545 (3.1) folds content lines.
const maxLineOctets = 75

// icsWriter writes an iCalendar object (RFC 5545): CRLF line ends, lines
// folded at 75 octets without splitting a UTF-8 sequence.
type icsWriter struct{ b bytes.Buffer }

// line writes one content line, name and value as given.
func (w *icsWriter) line(nameAndValue string) {
	s := nameAndValue
	limit := maxLineOctets
	for len(s) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		w.b.WriteString(s[:cut])
		w.b.WriteString("\r\n ")
		s = s[cut:]
		// The space of the continuation counts towards its 75 octets.
		limit = maxLineOctets - 1
	}
	w.b.WriteString(s)
	w.b.WriteString("\r\n")
}

// text writes a property of value type TEXT, escaped.
func (w *icsWriter) text(name, value string) { w.line(name + ":" + escapeText(value)) }

// escapeText escapes a TEXT value (RFC 5545 3.3.11): backslash, semicolon,
// comma and line breaks.
func escapeText(v string) string {
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		switch c := v[i]; c {
		case '\\', ';', ',':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\r':
			if i+1 < len(v) && v[i+1] == '\n' {
				i++
			}
			b.WriteString(`\n`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

const (
	icsTime = "20060102T150405Z"
	icsDate = "20060102"
)

// writeICS returns the events as a VCALENDAR with texts in lang (else
// another language). It holds no account, member or person data: the UID
// is the random event ID at the host of the core.
func (s *Service) writeICS(events []Event, lang string) []byte {
	var w icsWriter
	w.line("BEGIN:VCALENDAR")
	w.line("VERSION:2.0")
	w.line("PRODID:-//VereinOS//Kalender//DE")
	w.line("CALSCALE:GREGORIAN")
	w.line("METHOD:PUBLISH")
	for _, e := range events {
		w.line("BEGIN:VEVENT")
		w.line("UID:" + e.ID + "@" + s.host)
		w.line("DTSTAMP:" + e.UpdatedAt.UTC().Format(icsTime))
		if e.AllDay {
			w.line("DTSTART;VALUE=DATE:" + compactDate(e.StartDate))
			w.line("DTEND;VALUE=DATE:" + compactDate(e.EndDate))
		} else {
			w.line("DTSTART:" + e.Start.UTC().Format(icsTime))
			w.line("DTEND:" + e.End.UTC().Format(icsTime))
		}
		w.text("SUMMARY", inLang(e.Title, lang))
		if e.Text != nil {
			w.text("DESCRIPTION", inLang(e.Text, lang))
		}
		if e.Location != "" {
			w.text("LOCATION", e.Location)
		}
		if e.URL != "" {
			u := e.URL
			if strings.HasPrefix(u, "/") {
				u = s.publicURL + u
			}
			w.line("URL:" + u)
		}
		w.line("END:VEVENT")
	}
	w.line("END:VCALENDAR")
	return w.b.Bytes()
}

func compactDate(d string) string {
	t, err := time.Parse(dateLayout, d)
	if err != nil {
		return d
	}
	return t.Format(icsDate)
}

// inLang returns the text in lang, else in English, German or any
// language, in a stable order.
func inLang(t map[string]string, lang string) string {
	for _, l := range []string{lang, "en", "de"} {
		if v := t[l]; v != "" {
			return v
		}
	}
	keys := make([]string, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return ""
	}
	return t[slices.Min(keys)]
}
