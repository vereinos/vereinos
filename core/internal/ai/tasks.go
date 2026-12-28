package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"vereinos.org/vereinos/core/internal/ai/pseudo"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/clubimport"
	"vereinos.org/vereinos/sdk/vostable"
)

// task is one thing the AI may be asked. known returns the values of the
// input the Pseudonymizer replaces wherever they occur (nil: none).
// prompt builds the request from the typed input and must pass every text
// from the input through the Pseudonymizer or reduce it to a shape; parse
// checks the answer strictly and maps placeholders back.
type task struct {
	id     string
	known  func(input any) []string
	prompt func(input any, p *pseudo.Pseudonymizer) (prompt, error)
	parse  func(content string, input any, p *pseudo.Pseudonymizer) (any, error)
}

// TaskImportMapping suggests which column of a member list goes to which
// target field of the import (clubimport.Fields).
const TaskImportMapping = "import.mapping"

// tasks are the tasks the administration can allow, in the order of help
// texts.
var tasks = []*task{
	{id: TaskImportMapping, known: mappingKnown, prompt: mappingPrompt, parse: mappingParse},
}

// TaskIDs returns the IDs of the tasks the administration can allow.
func TaskIDs() []string {
	out := make([]string, len(tasks))
	for i, t := range tasks {
		out[i] = t.id
	}
	return out
}

func taskByID(id string) *task {
	for _, t := range tasks {
		if t.id == id {
			return t
		}
	}
	return nil
}

// testTask is `vos-core ai test`: a fixed text without personal data. It
// cannot be allowed for callers.
var testTask = &task{
	id: "test",
	prompt: func(any, *pseudo.Pseudonymizer) (prompt, error) {
		return prompt{
			system: `Answer with one JSON object only.`,
			user:   `Reply with {"ok": true}.`,
		}, nil
	},
	parse: func(content string, _ any, _ *pseudo.Pseudonymizer) (any, error) {
		var v map[string]json.RawMessage
		if err := json.Unmarshal([]byte(content), &v); err != nil || v == nil {
			return nil, fmt.Errorf("%w: not a JSON object", ErrInvalidAnswer)
		}
		return nil, nil
	},
}

// MappingInput is the input of TaskImportMapping: the column headers of
// the file and some of its rows. Only the first SampleRows rows count, and
// of them only the shape of each value goes out, never the value. Known
// are values the caller knows to be personal (names of members, addresses);
// they go out as placeholders wherever they occur in a header.
// HeaderConfirmed tells that a person confirmed the first line holds
// column headers; without it every header Suggest does not know goes out
// as a placeholder.
type MappingInput struct {
	Header          []string
	Rows            [][]string
	Known           []string
	HeaderConfirmed bool
}

// SampleRows is how many rows of a MappingInput count.
const SampleRows = 5

// maxShape is the most characters of the shape of one value.
const maxShape = 32

// Shapes of whole values that say more than their characters.
const (
	ShapeEmail = "⟨EMAIL⟩"
	ShapeIBAN  = "⟨IBAN⟩"
)

var wholeEmail = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// Shape returns the form of a value without its content: upper-case
// letters become A, other letters a, digits 9, white space a space; ASCII
// punctuation stays, anything else becomes _. An e-mail address is
// ShapeEmail, an IBAN ShapeIBAN, an empty value "". Longer shapes are cut
// after maxShape characters with "…".
func Shape(v string) string {
	v = strings.TrimSpace(v)
	switch {
	case v == "":
		return ""
	case wholeEmail.MatchString(v):
		return ShapeEmail
	case pseudo.ValidIBAN(strings.ReplaceAll(v, " ", "")):
		return ShapeIBAN
	}
	var b strings.Builder
	n := 0
	for _, r := range v {
		if n == maxShape {
			b.WriteRune('…')
			break
		}
		n++
		switch {
		case unicode.IsUpper(r):
			b.WriteByte('A')
		case unicode.IsLetter(r):
			b.WriteByte('a')
		case unicode.IsDigit(r):
			b.WriteByte('9')
		case unicode.IsSpace(r):
			b.WriteByte(' ')
		case r < utf8.RuneSelf && unicode.IsPunct(r) || r < utf8.RuneSelf && unicode.IsSymbol(r):
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// fieldMeanings explain the target fields to the model.
var fieldMeanings = map[string]string{
	clubimport.FieldGivenName:    "given name (first name) of the member",
	clubimport.FieldFamilyName:   "family name (last name) of the member",
	clubimport.FieldJoinedOn:     "date the member joined the club",
	clubimport.FieldLeftOn:       "date the member left the club",
	clubimport.FieldStatus:       "membership status (for example active, passive, honorary)",
	clubimport.FieldDepartment:   "department (section) of the club the member belongs to",
	clubimport.FieldFeeType:      "fee type (rate) of the member in the department",
	clubimport.FieldMemberNumber: "membership number the club gave the member",
	clubimport.FieldEmail:        "e-mail address of the member",
	clubimport.FieldPhone:        "phone number of the member (landline or mobile)",
	clubimport.FieldStreet:       "street and house number of the member",
	clubimport.FieldPostalCode:   "postal code (ZIP) of the member",
	clubimport.FieldCity:         "city or town the member lives in",
	clubimport.FieldCountry:      "country the member lives in",
	clubimport.FieldID:           "id of the member in VereinOS (a UUID), from an export of VereinOS",
}

const mappingSystem = `You map the columns of a member list of a club to target fields.
You get the target fields and the columns, each with its header and the shapes of up to 5 example values: A is an upper-case letter, a a lower-case letter, 9 a digit, ` + ShapeEmail + ` an e-mail address, ` + ShapeIBAN + ` an IBAN, "" an empty value.
Answer with one JSON object only: each key is a target field, each value the exact header of the column for it.
Leave out target fields without a fitting column. Use every header at most once.
Headers like ⟨P1⟩ stand for removed values; copy them exactly.`

func mappingInput(input any) (MappingInput, error) {
	in, ok := input.(MappingInput)
	if !ok {
		return MappingInput{}, fmt.Errorf("%w: %s needs a MappingInput", ErrInvalidInput, TaskImportMapping)
	}
	if len(in.Header) == 0 || len(in.Header) > vostable.MaxColumns {
		return MappingInput{}, fmt.Errorf("%w: 1 to %d columns", ErrInvalidInput, vostable.MaxColumns)
	}
	for i, h := range in.Header {
		if !utf8.ValidString(h) || utf8.RuneCountInString(h) > vostable.MaxHeader {
			return MappingInput{}, fmt.Errorf("%w: header %d", ErrInvalidInput, i+1)
		}
		if h != "" && slices.Contains(in.Header[:i], h) {
			return MappingInput{}, fmt.Errorf("%w: header %d repeated", ErrInvalidInput, i+1)
		}
	}
	return in, nil
}

func mappingKnown(input any) []string {
	if in, ok := input.(MappingInput); ok {
		return in.Known
	}
	return nil
}

// squeeze joins runs of the same character of a shape: "Aaaa" and "Aaa"
// both become "Aa", "99.99.9999" becomes "9.9.9".
func squeeze(shape string) string {
	var b strings.Builder
	var last rune = -1
	for _, r := range shape {
		if r != last {
			b.WriteRune(r)
			last = r
		}
	}
	return b.String()
}

// headerIsData reports whether the header line may be a record, as in a
// file without a header line. It decides for the whole line, because one
// cell that looks like data (a date) makes the others (names) data too:
// there are no sample rows, a column has only empty samples, or a header
// Suggest does not know contains a digit or has the squeezed shape of a
// sample value of its column. In doubt it is data.
func headerIsData(header []string, rows [][]string) bool {
	if len(rows) == 0 {
		return true
	}
	for i, h := range header {
		if h == "" {
			continue
		}
		var shapes []string
		for _, r := range rows {
			if i < len(r) && strings.TrimSpace(r[i]) != "" {
				shapes = append(shapes, squeeze(Shape(r[i])))
			}
		}
		if len(shapes) == 0 {
			return true
		}
		if clubimport.KnownHeader(h) {
			continue
		}
		if strings.ContainsFunc(h, unicode.IsDigit) || slices.Contains(shapes, squeeze(Shape(h))) {
			return true
		}
	}
	return false
}

func mappingPrompt(input any, p *pseudo.Pseudonymizer) (prompt, error) {
	in, err := mappingInput(input)
	if err != nil {
		return prompt{}, err
	}
	type field struct {
		Field   string `json:"field"`
		Meaning string `json:"meaning"`
	}
	type column struct {
		Header   string   `json:"header"`
		Examples []string `json:"examples"`
	}
	var req struct {
		TargetFields []field  `json:"target_fields"`
		Columns      []column `json:"columns"`
	}
	for _, f := range clubimport.Fields {
		req.TargetFields = append(req.TargetFields, field{f, fieldMeanings[f]})
	}
	rows := in.Rows[:min(len(in.Rows), SampleRows)]
	// Even a confirmed header line is checked: a person may tick the box
	// for a file without one.
	data := !in.HeaderConfirmed || headerIsData(in.Header, rows)
	for i, h := range in.Header {
		if h == "" {
			continue
		}
		c := column{Examples: []string{}}
		if data && !clubimport.KnownHeader(h) {
			c.Header = p.Whole(h)
		} else {
			c.Header = p.Pseudonymize(h)
		}
		for _, r := range rows {
			v := ""
			if i < len(r) {
				v = r[i]
			}
			c.Examples = append(c.Examples, Shape(v))
		}
		req.Columns = append(req.Columns, c)
	}
	b, err := json.Marshal(req)
	if err != nil {
		return prompt{}, fmt.Errorf("ai: encode %s: %w", TaskImportMapping, err)
	}
	return prompt{system: mappingSystem, user: string(b)}, nil
}

// mappingParse accepts a JSON object of target fields to headers of the
// input. A field with null or "" has no column; an unknown field, a value
// of another type, a header not in the input or one header twice discard
// the whole answer.
func mappingParse(content string, input any, p *pseudo.Pseudonymizer) (any, error) {
	in, err := mappingInput(input)
	if err != nil {
		return nil, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(content), &raw); err != nil || raw == nil {
		return nil, fmt.Errorf("%w: not a JSON object", ErrInvalidAnswer)
	}
	m := clubimport.Mapping{}
	used := map[string]bool{}
	for f, v := range raw {
		if !slices.Contains(clubimport.Fields, f) {
			return nil, fmt.Errorf("%w: unknown target field", ErrInvalidAnswer)
		}
		var h *string
		if err := json.Unmarshal(v, &h); err != nil {
			return nil, fmt.Errorf("%w: value of %s is no string", ErrInvalidAnswer, f)
		}
		if h == nil || *h == "" {
			continue
		}
		header := p.Restore(*h)
		switch {
		case !slices.Contains(in.Header, header):
			return nil, fmt.Errorf("%w: header of %s not in the file", ErrInvalidAnswer, f)
		case used[header]:
			return nil, fmt.Errorf("%w: header used twice", ErrInvalidAnswer)
		}
		used[header] = true
		m[f] = header
	}
	return m, nil
}

// SuggestMapping runs TaskImportMapping: a suggestion which column goes to
// which target field. It is only a suggestion; nothing is stored.
func (s *Service) SuggestMapping(ctx context.Context, by audit.Actor, in MappingInput) (clubimport.Mapping, error) {
	out, err := s.Run(ctx, by, TaskImportMapping, in)
	if err != nil {
		return nil, err
	}
	return out.(clubimport.Mapping), nil
}
