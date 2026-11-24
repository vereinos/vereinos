// Package importcsv reads the CSV file of the import of money donations
// (S1c): encoding, separator, limits, the fixed columns and the formats of
// their cells. It holds pure functions only; finding the donors is the
// caller's. Reading follows core/internal/clubimport (copied, since a
// module must not import the core).
package importcsv

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The limits of a file, checked before any cell is interpreted.
const (
	MaxBytes   = 1 << 20
	MaxRows    = 5000
	MaxColumns = 30
	// MaxCell is the most characters of a cell.
	MaxCell = 200
)

// FileError is a file that cannot be read as a whole. It carries a code
// and at most a line number, never content.
type FileError struct {
	Code string
	Line int
}

func (e *FileError) Error() string {
	if e.Line > 0 {
		return "importcsv: " + e.Code + " in line " + strconv.Itoa(e.Line)
	}
	return "importcsv: " + e.Code
}

// Codes of FileError.
const (
	CodeFileTooLarge    = "file_too_large"
	CodeEmptyFile       = "empty_file"
	CodeNoRows          = "no_rows"
	CodeInvalidCSV      = "invalid_csv"
	CodeTooManyRows     = "too_many_rows"
	CodeTooManyColumns  = "too_many_columns"
	CodeCellTooLong     = "cell_too_long"
	CodeUnknownColumn   = "unknown_column"
	CodeDuplicateColumn = "duplicate_column"
	CodeMissingColumn   = "missing_column"
)

// The fields of a row: the English column names, which errors name.
const (
	FieldMemberNumber     = "member_number"
	FieldName             = "name"
	FieldStreet           = "street"
	FieldPostcode         = "postcode"
	FieldCity             = "city"
	FieldCountry          = "country"
	FieldDate             = "date"
	FieldAmount           = "amount"
	FieldMethod           = "method"
	FieldEarmark          = "earmark"
	FieldConsideration    = "consideration"
	FieldMemberObligation = "member_obligation"
)

// Codes of the errors of a cell.
const (
	CodeRequired        = "required"
	CodeInvalid         = "invalid"
	CodeTooLong         = "too_long"
	CodeFormula         = "formula"
	CodeInvalidAmount   = "invalid_amount"
	CodeAmbiguousAmount = "ambiguous_amount"
)

// columns maps a header in lower case (German or English) to its field.
var columns = map[string]string{
	"mitgliedsnummer": FieldMemberNumber, "member_number": FieldMemberNumber,
	"name":   FieldName,
	"straße": FieldStreet, "strasse": FieldStreet, "street": FieldStreet,
	"plz": FieldPostcode, "postcode": FieldPostcode,
	"ort": FieldCity, "city": FieldCity,
	"land": FieldCountry, "country": FieldCountry,
	"datum": FieldDate, "date": FieldDate,
	"betrag": FieldAmount, "amount": FieldAmount,
	"zahlart": FieldMethod, "method": FieldMethod,
	"zweck": FieldEarmark, "earmark": FieldEarmark,
	"gegenleistung": FieldConsideration, "consideration": FieldConsideration,
	"pflichtzahlung": FieldMemberObligation, "member_obligation": FieldMemberObligation,
}

// required are the columns a file must have.
var required = []string{FieldDate, FieldAmount, FieldMethod}

// textLimits are the most characters of the text fields, as the store
// takes them.
var textLimits = map[string]int{
	FieldMemberNumber: MaxCell, FieldName: 100, FieldStreet: 100, FieldPostcode: 10, FieldCity: 100,
	FieldCountry: 2, FieldEarmark: 100,
}

// CellError is an error of a cell: the field and a code, no content.
type CellError struct {
	Field string
	Code  string
}

// Row is a data row read. Line is the line of the file it starts on (the
// header is line 1). Text fields are trimmed, "" when empty or invalid;
// ReceivedOn is zero, AmountCents 0 and Method "" when missing or
// invalid. Consideration and MemberObligation are nil when unanswered.
type Row struct {
	Line             int
	MemberNumber     string
	Name             string
	Street           string
	Postcode         string
	City             string
	Country          string
	ReceivedOn       time.Time
	AmountCents      int64
	Method           string
	Earmark          string
	Consideration    *bool
	MemberObligation *bool
	Errors           []CellError
}

// HasAddress reports whether any part of the address is set.
func (r Row) HasAddress() bool {
	return r.Street != "" || r.Postcode != "" || r.City != "" || r.Country != ""
}

// Digest is the SHA-256 of the raw bytes of a file, in hex.
func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

var bom = []byte("\ufeff")

// Parse reads data: limits, header and every row. A file that cannot be
// read as a whole fails with a *FileError; errors of cells are in the
// rows.
func Parse(data []byte) ([]Row, error) {
	if len(data) > MaxBytes {
		return nil, &FileError{Code: CodeFileTooLarge}
	}
	header, records, err := read(data)
	if err != nil {
		return nil, err
	}
	fields, err := mapHeader(header)
	if err != nil {
		return nil, err
	}
	for _, rec := range records {
		for i, c := range rec.cells {
			if strings.TrimSpace(c) != "" && (i >= len(fields) || fields[i] == "") {
				return nil, &FileError{Code: CodeUnknownColumn, Line: rec.line}
			}
		}
	}
	rows := make([]Row, 0, len(records))
	for _, rec := range records {
		rows = append(rows, parseRow(rec, fields))
	}
	return rows, nil
}

type record struct {
	line  int
	cells []string
}

// read splits data into header and data rows without empty ones and
// checks the limits.
func read(data []byte) ([]string, []record, error) {
	data = bytes.TrimPrefix(data, bom)
	if !utf8.Valid(data) {
		data = decodeWindows1252(data)
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = detectSep(data)
	r.FieldsPerRecord = -1
	var header []string
	var out []record
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			line := 0
			if perr := (*csv.ParseError)(nil); errors.As(err, &perr) {
				line = perr.Line
			}
			return nil, nil, &FileError{Code: CodeInvalidCSV, Line: line}
		}
		line, _ := r.FieldPos(0)
		if len(rec) > MaxColumns {
			return nil, nil, &FileError{Code: CodeTooManyColumns, Line: line}
		}
		for _, c := range rec {
			if utf8.RuneCountInString(c) > MaxCell {
				return nil, nil, &FileError{Code: CodeCellTooLong, Line: line}
			}
		}
		if header == nil {
			if blank(rec) {
				continue
			}
			header = rec
			continue
		}
		if blank(rec) {
			continue
		}
		if len(out) == MaxRows {
			return nil, nil, &FileError{Code: CodeTooManyRows, Line: line}
		}
		out = append(out, record{line: line, cells: rec})
	}
	switch {
	case header == nil:
		return nil, nil, &FileError{Code: CodeEmptyFile}
	case len(out) == 0:
		return nil, nil, &FileError{Code: CodeNoRows}
	}
	return header, out, nil
}

// mapHeader returns the field of every column, "" for an empty header
// cell (its cells must stay empty).
func mapHeader(header []string) ([]string, error) {
	fields := make([]string, len(header))
	seen := map[string]bool{}
	for i, h := range header {
		h = strings.ToLower(strings.TrimSpace(h))
		if h == "" {
			continue
		}
		f, ok := columns[h]
		switch {
		case !ok:
			return nil, &FileError{Code: CodeUnknownColumn, Line: 1}
		case seen[f]:
			return nil, &FileError{Code: CodeDuplicateColumn, Line: 1}
		}
		seen[f] = true
		fields[i] = f
	}
	for _, f := range required {
		if !seen[f] {
			return nil, &FileError{Code: CodeMissingColumn, Line: 1}
		}
	}
	return fields, nil
}

func parseRow(rec record, fields []string) Row {
	row := Row{Line: rec.line}
	fail := func(field, code string) { row.Errors = append(row.Errors, CellError{Field: field, Code: code}) }
	cell := map[string]string{}
	for i, f := range fields {
		if f != "" && i < len(rec.cells) {
			cell[f] = rec.cells[i]
		}
	}
	for field, to := range map[string]*string{
		FieldMemberNumber: &row.MemberNumber, FieldName: &row.Name, FieldStreet: &row.Street, FieldPostcode: &row.Postcode,
		FieldCity: &row.City, FieldCountry: &row.Country, FieldEarmark: &row.Earmark,
	} {
		v, code := Text(cell[field], textLimits[field])
		if code != "" {
			fail(field, code)
			continue
		}
		*to = v
	}
	if row.Country != "" {
		if c := strings.ToUpper(row.Country); isCountry(c) {
			row.Country = c
		} else {
			row.Country = ""
			fail(FieldCountry, CodeInvalid)
		}
	}
	var code string
	if row.ReceivedOn, code = ParseDate(cell[FieldDate]); code != "" {
		fail(FieldDate, code)
	}
	if row.AmountCents, code = ParseAmount(cell[FieldAmount]); code != "" {
		fail(FieldAmount, code)
	}
	if row.Method, code = ParseMethod(cell[FieldMethod]); code != "" {
		fail(FieldMethod, code)
	}
	if row.Consideration, code = ParseYesNo(cell[FieldConsideration]); code != "" {
		fail(FieldConsideration, code)
	}
	if row.MemberObligation, code = ParseYesNo(cell[FieldMemberObligation]); code != "" {
		fail(FieldMemberObligation, code)
	}
	sortErrors(row.Errors)
	return row
}

// fieldOrder is the order of the columns in the README; errors of a row
// follow it.
var fieldOrder = map[string]int{
	FieldMemberNumber: 0, FieldName: 1, FieldStreet: 2, FieldPostcode: 3, FieldCity: 4, FieldCountry: 5, FieldDate: 6,
	FieldAmount: 7, FieldMethod: 8, FieldEarmark: 9, FieldConsideration: 10, FieldMemberObligation: 11,
}

func sortErrors(errs []CellError) {
	for i := 1; i < len(errs); i++ {
		for j := i; j > 0 && fieldOrder[errs[j].Field] < fieldOrder[errs[j-1].Field]; j-- {
			errs[j], errs[j-1] = errs[j-1], errs[j]
		}
	}
}

func isCountry(s string) bool {
	return len(s) == 2 && s[0] >= 'A' && s[0] <= 'Z' && s[1] >= 'A' && s[1] <= 'Z'
}

// Text checks a text cell: one that starts, after spaces, with tab or CR,
// or after any white space (Unicode, as the trimming below) with = + - @,
// is a formula; control and format characters (such as bidi controls)
// are invalid. It returns the cell trimmed, "" when empty.
func Text(s string, max int) (string, string) {
	if t := strings.TrimLeft(s, " "); t != "" && (t[0] == '\t' || t[0] == '\r') {
		return "", CodeFormula
	}
	if t := strings.TrimLeftFunc(s, unicode.IsSpace); t != "" && strings.ContainsRune("=+-@", rune(t[0])) {
		return "", CodeFormula
	}
	s = strings.TrimSpace(s)
	if strings.IndexFunc(s, unsafeRune) >= 0 {
		return "", CodeInvalid
	}
	if utf8.RuneCountInString(s) > max {
		return "", CodeTooLong
	}
	return s, ""
}

func unsafeRune(r rune) bool {
	return r == utf8.RuneError || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
}

func blank(rec []string) bool {
	for _, c := range rec {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// detectSep counts ';', ',' and tab in the first line, outside quotes,
// and takes the most frequent (';' on a tie or when there is none).
func detectSep(data []byte) rune {
	counts := map[rune]int{}
	quoted := false
	for _, c := range data {
		if c == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		if c == '\n' || c == '\r' {
			break
		}
		counts[rune(c)]++
	}
	best := ';'
	for _, c := range []rune{',', '\t'} {
		if counts[c] > counts[best] {
			best = c
		}
	}
	return best
}

// decodeWindows1252 maps every byte to its rune in Windows-1252; the five
// bytes the code page leaves undefined become U+FFFD.
func decodeWindows1252(data []byte) []byte {
	var b bytes.Buffer
	b.Grow(len(data) + len(data)/8)
	for _, c := range data {
		switch {
		case c < 0x80 || c >= 0xa0:
			b.WriteRune(rune(c))
		default:
			b.WriteRune(cp1252[c-0x80])
		}
	}
	return b.Bytes()
}

// cp1252 holds the runes of the bytes 0x80 to 0x9f.
var cp1252 = [32]rune{
	'€', utf8.RuneError, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', utf8.RuneError, 'Ž', utf8.RuneError,
	utf8.RuneError, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', utf8.RuneError, 'ž', 'Ÿ',
}
