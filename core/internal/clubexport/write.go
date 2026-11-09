package clubexport

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"codeberg.org/oerm/vereinos/core/internal/members"
)

// JSONFormat names the JSON form of the member list.
const JSONFormat = "vereinos.members-export.v1"

// maxLine is the most octets of a vCard line before folding (RFC 6350 3.2).
const maxLine = 75

// writer writes one format: begin once, member per member, end once.
type writer interface {
	begin() error
	member(m members.Member, status members.Status) error
	end() error
}

// Stages of writeMembers at which an error happened; logs name them
// instead of the error, which may name a member.
const (
	stageRead  = "read"
	stageWrite = "write"
)

// writeMembers reads the members of req page by page and writes them to
// out in the format of req; it never holds more than one page. It returns
// how many members it wrote and, with an error, the stage it failed at.
func (s *Service) writeMembers(ctx context.Context, out io.Writer, req Request, at time.Time) (int, string, error) {
	buf := bufio.NewWriter(out)
	wr := newWriter(buf, req, at)
	if err := wr.begin(); err != nil {
		return 0, stageWrite, err
	}
	n := 0
	for offset := 0; ; offset += s.pageSize {
		page, err := s.members.List(ctx, members.ListOptions{Status: req.Status, Limit: s.pageSize, Offset: offset})
		if err != nil {
			return n, stageRead, err
		}
		for _, m := range page {
			if err := wr.member(m, s.members.Status(m)); err != nil {
				return n, stageWrite, err
			}
			n++
		}
		if len(page) < s.pageSize {
			break
		}
	}
	if err := wr.end(); err != nil {
		return n, stageWrite, err
	}
	if err := buf.Flush(); err != nil {
		return n, stageWrite, err
	}
	return n, "", nil
}

func newWriter(w *bufio.Writer, req Request, at time.Time) writer {
	switch req.Format {
	case FormatJSON:
		return &jsonWriter{w: w, cols: req.Columns, at: at}
	case FormatVCard:
		return &vcardWriter{w: w, uid: slices.Contains(req.Columns, "id")}
	default:
		c := csv.NewWriter(w)
		c.Comma = req.Sep
		c.UseCRLF = true
		return &csvWriter{w: w, c: c, cols: req.Columns}
	}
}

// value is the text of column col for m; "" for left_on while m has not
// left.
func value(m members.Member, status members.Status, col string) string {
	switch col {
	case "given_name":
		return m.GivenName
	case "family_name":
		return m.FamilyName
	case "joined_on":
		return m.JoinedOn
	case "left_on":
		return m.LeftOn
	case "status":
		return string(status)
	case "id":
		return m.ID
	}
	return ""
}

// csvWriter writes UTF-8 with a byte order mark (Excel needs it to read
// UTF-8) and the column keys as header.
type csvWriter struct {
	w    *bufio.Writer
	c    *csv.Writer
	cols []string
}

func (c *csvWriter) begin() error {
	if _, err := c.w.WriteString("\ufeff"); err != nil {
		return err
	}
	return c.c.Write(c.cols)
}

func (c *csvWriter) member(m members.Member, status members.Status) error {
	rec := make([]string, len(c.cols))
	for i, col := range c.cols {
		rec[i] = defuse(value(m, status, col))
	}
	return c.c.Write(rec)
}

func (c *csvWriter) end() error {
	c.c.Flush()
	return c.c.Error()
}

// defuse keeps a spreadsheet from reading a cell as a formula (CSV
// injection): a cell that starts with =, +, -, @, tab or carriage return
// gets a leading apostrophe.
func defuse(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

// jsonWriter writes {"format":…,"exported_at":…,"columns":[…],"members":[…]}
// with only the chosen keys per member, in the order of the columns.
type jsonWriter struct {
	w     *bufio.Writer
	cols  []string
	at    time.Time
	count int
}

func (j *jsonWriter) begin() error {
	cols, err := json.Marshal(j.cols)
	if err != nil {
		return err
	}
	_, err = j.w.WriteString(`{"format":"` + JSONFormat + `","exported_at":"` + j.at.UTC().Format(time.RFC3339) + `","columns":` + string(cols) + `,"members":[`)
	return err
}

func (j *jsonWriter) member(m members.Member, status members.Status) error {
	if j.count > 0 {
		if err := j.w.WriteByte(','); err != nil {
			return err
		}
	}
	j.count++
	if _, err := j.w.WriteString("\n{"); err != nil {
		return err
	}
	for i, col := range j.cols {
		if i > 0 {
			if err := j.w.WriteByte(','); err != nil {
				return err
			}
		}
		v := value(m, status, col)
		var raw []byte
		if col == "left_on" && v == "" {
			raw = []byte("null")
		} else {
			raw, _ = json.Marshal(v) // a string always marshals
		}
		if _, err := j.w.WriteString(`"` + col + `":` + string(raw)); err != nil {
			return err
		}
	}
	return j.w.WriteByte('}')
}

func (j *jsonWriter) end() error {
	_, err := j.w.WriteString("\n]}\n")
	return err
}

// vcardWriter writes one vCard 4.0 (RFC 6350) per member with the name
// only: the core keeps no contact data. UID only if the column id is
// chosen.
type vcardWriter struct {
	w   *bufio.Writer
	uid bool
}

func (v *vcardWriter) begin() error { return nil }

func (v *vcardWriter) member(m members.Member, _ members.Status) error {
	lines := []string{
		"BEGIN:VCARD",
		"VERSION:4.0",
		"KIND:individual",
		"FN:" + vcardText(strings.TrimSpace(m.GivenName+" "+m.FamilyName)),
		"N:" + vcardText(m.FamilyName) + ";" + vcardText(m.GivenName) + ";;;",
	}
	if v.uid {
		lines = append(lines, "UID:urn:uuid:"+m.ID)
	}
	lines = append(lines, "END:VCARD")
	for _, l := range lines {
		if _, err := v.w.WriteString(fold(l)); err != nil {
			return err
		}
	}
	return nil
}

func (v *vcardWriter) end() error { return nil }

// vcardText escapes a text value (RFC 6350 3.4): backslash, comma,
// semicolon and line breaks.
var vcardEscaper = strings.NewReplacer(`\`, `\\`, `,`, `\,`, `;`, `\;`, "\r\n", `\n`, "\n", `\n`, "\r", `\n`)

func vcardText(s string) string { return vcardEscaper.Replace(s) }

// fold ends a content line with CRLF and folds it after at most maxLine
// octets (RFC 6350 3.2); a continuation line starts with a space, which
// counts toward its octets. A multi-octet character is never split.
func fold(line string) string {
	var b strings.Builder
	limit := maxLine
	for len(line) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(line[cut]) {
			cut--
		}
		b.WriteString(line[:cut])
		b.WriteString("\r\n ")
		line = line[cut:]
		limit = maxLine - 1
	}
	b.WriteString(line)
	b.WriteString("\r\n")
	return b.String()
}
