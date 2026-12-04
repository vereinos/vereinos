// Package importcsv reads a cash book saved from Excel as CSV for the
// import of old records (F1c) and turns its rows, by a mapping the
// caller sends, into bookings: encoding, separator, limits, formats of
// dates and amounts, targets and pairs of transfers. It holds pure
// functions only; accounts, categories and balances are the caller's.
// Reading is copied from modules/spenden/internal/importcsv (modules do
// not import each other).
package importcsv

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The limits of a file, checked while it is read, before any cell is
// interpreted.
const (
	// MaxBytes bounds the raw file.
	MaxBytes = 1 << 20
	// MaxRows bounds the data rows after the header that are not blank.
	MaxRows = 5000
	// MaxColumns bounds the cells of any row.
	MaxColumns = 30
	// MaxCell is the most characters of a cell.
	MaxCell = 200
)

// Codes of FileError.
const (
	CodeFileEmpty       = "file_empty"
	CodeFileTooLarge    = "file_too_large"
	CodeTooManyRows     = "too_many_rows"
	CodeTooManyColumns  = "too_many_columns"
	CodeCellTooLong     = "cell_too_long"
	CodeBadQuotes       = "bad_quotes"
	CodeHeaderMissing   = "header_missing"
	CodeColumnMissing   = "column_missing"
	CodeColumnDuplicate = "column_duplicate"
)

// FileError is a file that cannot be read as a whole. It carries a code,
// at most a line number and, for a column, the field of the mapping
// whose column is missing or twice in the header; never content.
type FileError struct {
	Code  string
	Line  int
	Field string
}

func (e *FileError) Error() string {
	s := "importcsv: " + e.Code
	if e.Field != "" {
		s += " (" + e.Field + ")"
	}
	if e.Line > 0 {
		s += " in line " + strconv.Itoa(e.Line)
	}
	return s
}

// Record is a row of the file: the line it starts on (the first line of
// the file is 1) and its cells.
type Record struct {
	Line  int
	Cells []string
}

// Table is a file read: the cells of the header (trimmed) and the rows
// after it that are not blank.
type Table struct {
	Header []string
	Rows   []Record
}

var bom = []byte{0xef, 0xbb, 0xbf}

// Read reads data with the header on the line headerLine (from 1); rows
// above it (a title) are only checked against the limits. It decodes
// UTF-8 with or without BOM, anything else as Windows-1252, and takes
// the separator ';', ',' or tab that occurs most often in the header
// line. A file that breaks a limit or has no header fails with a
// *FileError.
func Read(data []byte, headerLine int) (Table, error) {
	if len(data) > MaxBytes {
		return Table{}, &FileError{Code: CodeFileTooLarge}
	}
	data = bytes.TrimPrefix(data, bom)
	if len(bytes.TrimSpace(data)) == 0 {
		return Table{}, &FileError{Code: CodeFileEmpty}
	}
	if !utf8.Valid(data) {
		data = decodeWindows1252(data)
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = detectSep(data, headerLine)
	r.FieldsPerRecord = -1
	var t Table
	found := false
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
			return Table{}, &FileError{Code: CodeBadQuotes, Line: line}
		}
		line, _ := r.FieldPos(0)
		if len(rec) > MaxColumns {
			return Table{}, &FileError{Code: CodeTooManyColumns, Line: line}
		}
		for _, c := range rec {
			if utf8.RuneCountInString(c) > MaxCell {
				return Table{}, &FileError{Code: CodeCellTooLong, Line: line}
			}
		}
		switch {
		case line < headerLine:
			continue
		case !found:
			if line != headerLine || blank(rec) {
				return Table{}, &FileError{Code: CodeHeaderMissing, Line: headerLine}
			}
			found = true
			t.Header = make([]string, len(rec))
			for i, h := range rec {
				t.Header[i] = strings.TrimSpace(h)
			}
			continue
		case blank(rec):
			continue
		}
		if len(t.Rows) == MaxRows {
			return Table{}, &FileError{Code: CodeTooManyRows, Line: line}
		}
		t.Rows = append(t.Rows, Record{Line: line, Cells: rec})
	}
	if !found {
		return Table{}, &FileError{Code: CodeHeaderMissing, Line: headerLine}
	}
	return t, nil
}

func blank(rec []string) bool {
	for _, c := range rec {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// detectSep counts ';', ',' and tab outside quotes on the line
// headerLine and takes the most frequent (';' on a tie or when there is
// none). A line break inside quotes counts as a line, as encoding/csv
// counts them.
func detectSep(data []byte, headerLine int) rune {
	counts := map[byte]int{}
	quoted := false
	line := 1
	for i, c := range data {
		if c == '"' {
			quoted = !quoted
			continue
		}
		if c == '\n' || (c == '\r' && (i+1 == len(data) || data[i+1] != '\n')) {
			line++
			if line > headerLine {
				break
			}
			continue
		}
		if line == headerLine && !quoted {
			counts[c]++
		}
	}
	best := byte(';')
	for _, c := range []byte{',', '\t'} {
		if counts[c] > counts[best] {
			best = c
		}
	}
	return rune(best)
}

// decodeWindows1252 maps every byte to its rune in Windows-1252; the five
// bytes the code page leaves undefined become U+FFFD (and so an invalid
// text). A table of 32 runes instead of golang.org/x/text: no dependency
// for one code page.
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
