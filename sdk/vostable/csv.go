package vostable

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Table is a read file: the header and the data rows, without empty
// rows.
type Table struct {
	// Format is FormatCSV, FormatXLSX or FormatODS.
	Format string
	// Sep is the separator of a CSV file, 0 for XLSX and ODS.
	Sep rune
	// Sheets are the names of the sheets of an XLSX or ODS file as
	// sheetName gives them (empty for CSV); Sheet is the index of the one
	// read.
	Sheets []string
	Sheet  int
	Header []string
	Rows   []Row
}

// Row is one data row. Line is the line of the file it starts on (the
// header is line 1), which is the row number a spreadsheet shows as long
// as no cell holds a line break.
type Row struct {
	Line  int
	Cells []string
	// numbers has bit i set if cell i was a number (MaxColumns < 64).
	numbers uint64
}

// IsNumber reports whether cell i was a number in an XLSX or ODS file (no
// date, no text). A CSV file has only text.
func (r Row) IsNumber(i int) bool {
	return i >= 0 && i < MaxColumns && r.numbers&(1<<i) != 0
}

// Cell returns cell i, "" if the row is shorter.
func (r Row) Cell(i int) string {
	if i < 0 || i >= len(r.Cells) {
		return ""
	}
	return r.Cells[i]
}

// FileError is a file that cannot be read as a whole (HTTP 422). It
// carries a code and at most a line number, never content.
type FileError struct {
	Code string
	Line int
}

func (e *FileError) Error() string {
	if e.Line > 0 {
		return "vostable: file: " + e.Code + " in line " + strconv.Itoa(e.Line)
	}
	return "vostable: file: " + e.Code
}

// Codes of FileError.
const (
	CodeEmptyFile       = "empty_file"
	CodeInvalidCSV      = "invalid_csv"
	CodeTooManyRows     = "too_many_rows"
	CodeTooManyColumns  = "too_many_columns"
	CodeHeaderTooLong   = "header_too_long"
	CodeDuplicateHeader = "duplicate_header"
)

var bom = []byte("\ufeff")

// ReadCSV reads data as CSV. The first row is the header. sep is ';', ','
// or '\t', or 0 to take the one of those the header holds most often (';'
// before ',' before tab on a tie, ';' if it holds none). Data is UTF-8
// with or without byte order mark; data that is no valid UTF-8 is read as
// Windows-1252, as Excel saves CSV in Germany. Rows whose cells are all
// empty are left out. Header cells are trimmed and must be unique unless
// empty.
func ReadCSV(data []byte, sep rune) (*Table, error) {
	data = bytes.TrimPrefix(data, bom)
	if !utf8.Valid(data) {
		data = decodeWindows1252(data)
	}
	if sep == 0 {
		sep = detectSep(data)
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = sep
	r.FieldsPerRecord = -1
	t := &Table{Format: FormatCSV, Sep: sep, Sheets: []string{}}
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
			return nil, &FileError{Code: CodeInvalidCSV, Line: line}
		}
		line, _ := r.FieldPos(0)
		if len(rec) > MaxColumns {
			return nil, &FileError{Code: CodeTooManyColumns, Line: line}
		}
		if t.Header == nil {
			if err := checkHeader(rec, line); err != nil {
				return nil, err
			}
			t.Header = rec
			continue
		}
		if blank(rec) {
			continue
		}
		if len(t.Rows) == MaxRows {
			return nil, &FileError{Code: CodeTooManyRows}
		}
		t.Rows = append(t.Rows, Row{Line: line, Cells: rec})
	}
	if t.Header == nil {
		return nil, &FileError{Code: CodeEmptyFile}
	}
	return t, nil
}

// checkHeader trims the header cells in place and checks their length
// and that none is there twice.
func checkHeader(rec []string, line int) error {
	seen := map[string]bool{}
	for i, h := range rec {
		h = strings.TrimSpace(h)
		rec[i] = h
		if utf8.RuneCountInString(h) > MaxHeader {
			return &FileError{Code: CodeHeaderTooLong, Line: line}
		}
		if h == "" {
			continue
		}
		if seen[h] {
			return &FileError{Code: CodeDuplicateHeader, Line: line}
		}
		seen[h] = true
	}
	return nil
}

func blank(rec []string) bool {
	for _, c := range rec {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// detectSep counts the candidates in the first line, outside quotes. All
// of them are ASCII, so it can count bytes.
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
