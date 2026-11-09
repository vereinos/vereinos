package calendar

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// maxLineOctets is where RFC 5545 (3.1) folds content lines.
const maxLineOctets = 75

// icsWriter writes content lines of an iCalendar object (RFC 5545): CRLF
// line ends, lines folded at 75 octets without splitting a UTF-8
// sequence. The first write error sticks; later lines are dropped.
type icsWriter struct {
	w   io.Writer
	err error
}

func (w *icsWriter) write(s string) {
	if w.err == nil {
		_, w.err = io.WriteString(w.w, s)
	}
}

// line writes one content line, name and value as given.
func (w *icsWriter) line(nameAndValue string) {
	s := nameAndValue
	limit := maxLineOctets
	for len(s) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		w.write(s[:cut])
		w.write("\r\n ")
		s = s[cut:]
		// The space of the continuation counts towards its 75 octets.
		limit = maxLineOctets - 1
	}
	w.write(s)
	w.write("\r\n")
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

// ICSFields are the optional properties an event carries if it has a
// value for them.
type ICSFields struct {
	Description, Location, URL bool
}

// AllICSFields is what the feed writes.
var AllICSFields = ICSFields{Description: true, Location: true, URL: true}

// ICS streams one iCalendar object: Begin once, Event per event, End once.
// It holds no account, member or person data: the UID is the random event
// ID at the host of the core. Writes go straight to the underlying writer,
// so callers buffer.
type ICS struct {
	w         icsWriter
	host      string
	publicURL string
}

// NewICS returns a writer of an iCalendar object to w.
func (s *Service) NewICS(w io.Writer) *ICS {
	return &ICS{w: icsWriter{w: w}, host: s.host, publicURL: s.publicURL}
}

// Begin writes the head of the calendar.
func (c *ICS) Begin() error {
	c.w.line("BEGIN:VCALENDAR")
	c.w.line("VERSION:2.0")
	c.w.line("PRODID:-//VereinOS//Kalender//DE")
	c.w.line("CALSCALE:GREGORIAN")
	c.w.line("METHOD:PUBLISH")
	return c.w.err
}

// Event writes e with texts in lang (else another language, see InLang)
// and the optional properties of f. A URL that is a core path becomes
// absolute.
func (c *ICS) Event(e Event, lang string, f ICSFields) error {
	w := &c.w
	w.line("BEGIN:VEVENT")
	w.line("UID:" + e.ID + "@" + c.host)
	w.line("DTSTAMP:" + e.UpdatedAt.UTC().Format(icsTime))
	if e.AllDay {
		w.line("DTSTART;VALUE=DATE:" + compactDate(e.StartDate))
		w.line("DTEND;VALUE=DATE:" + compactDate(e.EndDate))
	} else {
		w.line("DTSTART:" + e.Start.UTC().Format(icsTime))
		w.line("DTEND:" + e.End.UTC().Format(icsTime))
	}
	w.text("SUMMARY", InLang(e.Title, lang))
	if f.Description && e.Text != nil {
		w.text("DESCRIPTION", InLang(e.Text, lang))
	}
	if f.Location && e.Location != "" {
		w.text("LOCATION", e.Location)
	}
	if f.URL && e.URL != "" {
		w.line("URL:" + c.absURL(e.URL))
	}
	w.line("END:VEVENT")
	return w.err
}

// End writes the end of the calendar.
func (c *ICS) End() error {
	c.w.line("END:VCALENDAR")
	return c.w.err
}

func (c *ICS) absURL(u string) string {
	if strings.HasPrefix(u, "/") {
		return c.publicURL + u
	}
	return u
}

// writeICS returns the events of the feed as a VCALENDAR with texts in
// lang.
func (s *Service) writeICS(events []Event, lang string) []byte {
	var b bytes.Buffer
	c := s.NewICS(&b)
	_ = c.Begin() // a bytes.Buffer does not fail
	for _, e := range events {
		_ = c.Event(e, lang, AllICSFields)
	}
	_ = c.End()
	return b.Bytes()
}

func compactDate(d string) string {
	t, err := time.Parse(dateLayout, d)
	if err != nil {
		return d
	}
	return t.Format(icsDate)
}

// InLang returns the text in lang, else in English, German or any
// language, in a stable order.
func InLang(t map[string]string, lang string) string {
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
