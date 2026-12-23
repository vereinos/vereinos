package vostable

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Codes of FileError for ODS files.
const (
	CodeInvalidODS  = "invalid_ods"
	CodeODSTooLarge = "ods_too_large"
)

// odsMediaType is the content of the entry mimetype of an OpenDocument
// spreadsheet.
const odsMediaType = "application/vnd.oasis.opendocument.spreadsheet"

// Namespaces of OpenDocument (ODF 1.2/1.3) and of the LibreOffice
// extension that marks error cells.
const (
	nsOffice   = "urn:oasis:names:tc:opendocument:xmlns:office:1.0"
	nsTable    = "urn:oasis:names:tc:opendocument:xmlns:table:1.0"
	nsText     = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"
	nsCalcExt  = "urn:org:documentfoundation:names:experimental:calc:xmlns:calcext:1.0"
	nsManifest = "urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"
)

const (
	odsContentPart  = "content.xml"
	odsManifestPart = "META-INF/manifest.xml"
	odsMimetypePart = "mimetype"
)

// maxODSRepeat bounds a repetition count and the row and column numbers
// they add up to: the largest sheet of LibreOffice has 2^24 rows.
const maxODSRepeat = 1 << 24

// isODS tells whether data is a zip archive whose first entry is mimetype
// with the media type of an OpenDocument spreadsheet.
func isODS(data []byte) bool {
	var a archive
	if err := a.load(data); err != nil || a.first != odsMimetypePart {
		return false
	}
	ok, err := a.hasMediaType()
	return err == nil && ok
}

// hasMediaType reads at most one byte more than the media type from the
// entry mimetype.
func (a *archive) hasMediaType() (bool, error) {
	f, ok := a.files[odsMimetypePart]
	if !ok {
		return false, nil
	}
	rc, err := f.Open()
	if err != nil {
		return false, errArchiveInvalid
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, int64(len(odsMediaType))+1))
	if err != nil {
		return false, errArchiveInvalid
	}
	a.left -= int64(len(b))
	a.readBytes += int64(len(b))
	return bytes.Equal(b, []byte(odsMediaType)), nil
}

// ReadODS reads the first sheet of an OpenDocument spreadsheet; see
// ReadODSSheet.
func ReadODS(data []byte) (*Table, error) {
	return ReadODSSheet(data, 0)
}

// ReadODSSheet reads sheet index (0 is the first table of content.xml) of
// an OpenDocument spreadsheet (ODF 1.2/1.3, .ods) into a Table with Sep 0
// and the sheet's row numbers as lines. Numbers, percentages and
// currencies are read from office:value in their shortest decimal form,
// dates as YYYY-MM-DD, truth values as TRUE or FALSE, everything else as
// the text of its paragraphs (joined with a line break); of a formula only
// the stored result counts, error cells, comments and covered cells are
// empty. Repeated rows and cells are unrolled only while they are not
// empty, so the empty rest of a sheet costs nothing. The limits of XLSX
// apply, an encrypted file is invalid_ods. Only the chosen sheet is read
// into the table, nothing is unpacked to disk.
func ReadODSSheet(data []byte, index int) (*Table, error) {
	t, _, err := readODS(data, index)
	return t, err
}

// readODS is ReadODSSheet that also returns how many uncompressed bytes it
// read, for the tests of the limits.
func readODS(data []byte, index int) (*Table, int64, error) {
	o := &odsReader{archive: archive{left: MaxXLSXTotal}}
	t, err := o.read(data, index)
	if errors.Is(err, errTooDeep) {
		err = errArchiveInvalid
	}
	return t, o.readBytes, fileError(err, CodeInvalidODS, CodeODSTooLarge)
}

type odsReader struct {
	archive
	// cellBytes counts the bytes of all cell values of the sheet, every
	// repetition of a non-empty one in full.
	cellBytes int
}

func (o *odsReader) read(data []byte, index int) (*Table, error) {
	if index < 0 {
		return nil, &SheetError{Code: CodeInvalid}
	}
	if err := o.load(data); err != nil {
		return nil, err
	}
	if ok, err := o.hasMediaType(); err != nil || !ok {
		return nil, errArchiveInvalid
	}
	if err := o.checkManifest(); err != nil {
		return nil, err
	}
	r, done, err := o.open(odsContentPart)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, errArchiveInvalid
	}
	defer done()
	var names []string
	var t *Table
	for {
		tok, err := r.next()
		if err != nil {
			return nil, err
		}
		if tok == nil {
			break
		}
		e, ok := tok.(xml.StartElement)
		if !ok || !is(e, nsTable, "table") {
			continue
		}
		if len(names) == MaxSheets {
			return nil, errArchiveTooLarge
		}
		name, _ := attrNS(e, nsTable, "name")
		names = append(names, sheetName(name))
		if len(names)-1 == index {
			t, err = o.readTable(r)
		} else {
			err = r.skip()
		}
		if err != nil {
			return nil, err
		}
	}
	if len(names) == 0 {
		return nil, errArchiveInvalid
	}
	if t == nil {
		return nil, &SheetError{Code: CodeUnknown}
	}
	t.Format, t.Sheets, t.Sheet = FormatODS, names, index
	return t, nil
}

// checkManifest refuses an encrypted file: its manifest has
// encryption-data. A file without manifest is read.
func (o *odsReader) checkManifest() error {
	r, done, err := o.open(odsManifestPart)
	if err != nil || r == nil {
		return err
	}
	defer done()
	for {
		tok, err := r.next()
		if err != nil {
			return err
		}
		if tok == nil {
			return nil
		}
		if e, ok := tok.(xml.StartElement); ok && is(e, nsManifest, "encryption-data") {
			return errArchiveInvalid
		}
	}
}

func is(e xml.StartElement, space, local string) bool {
	return e.Name.Space == space && e.Name.Local == local
}

func attrNS(e xml.StartElement, space, local string) (string, bool) {
	for _, a := range e.Attr {
		if a.Name.Space == space && a.Name.Local == local {
			return a.Value, true
		}
	}
	return "", false
}

// repeated reads a repetition attribute of the table namespace: 1 without
// it, else a number from 1 to maxODSRepeat.
func repeated(e xml.StartElement, local string) (int, error) {
	v, ok := attrNS(e, nsTable, local)
	if !ok {
		return 1, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > maxODSRepeat {
		return 0, errArchiveInvalid
	}
	return n, nil
}

// readTable reads the rows of the table element just started, also those
// in row groups and header rows; columns, shapes and the like are
// skipped.
func (o *odsReader) readTable(r *xmlReader) (*Table, error) {
	t := &Table{}
	line := 0
	for depth := 1; depth > 0; {
		tok, err := r.next()
		if err != nil {
			return nil, err
		}
		switch e := tok.(type) {
		case nil:
			return nil, errArchiveInvalid
		case xml.EndElement:
			depth--
		case xml.StartElement:
			switch {
			case is(e, nsTable, "table-row"):
				n, err := repeated(e, "number-rows-repeated")
				if err != nil {
					return nil, err
				}
				cells, numbers, err := o.readRow(r, line+1)
				if err != nil {
					return nil, err
				}
				if err := o.addRows(t, cells, numbers, line, n); err != nil {
					return nil, err
				}
				if line += n; line > maxODSRepeat {
					return nil, errArchiveTooLarge
				}
			case is(e, nsTable, "table-row-group"), is(e, nsTable, "table-header-rows"), is(e, nsTable, "table-rows"):
				depth++
			default:
				if err := r.skip(); err != nil {
					return nil, err
				}
			}
		}
	}
	if t.Header == nil {
		return nil, &FileError{Code: CodeEmptyFile}
	}
	return t, nil
}

// addRows adds a row read after line n times: the first non-empty row is
// the header, the others are data rows. An empty row adds nothing however
// often it is repeated; the copies of a non-empty one count in full
// against MaxRows and MaxXLSXCells, which only repetition can exceed with
// ods_too_large.
func (o *odsReader) addRows(t *Table, cells []string, numbers uint64, line, n int) error {
	if blank(cells) {
		return nil
	}
	size := 0
	for _, c := range cells {
		size += len(c)
	}
	for k := range n {
		line++
		row := cells
		if k > 0 {
			// readRow counted the first copy.
			if o.cellBytes += size; o.cellBytes > MaxXLSXCells {
				return errArchiveTooLarge
			}
			row = slices.Clone(cells)
		}
		if t.Header == nil {
			if err := checkHeader(row, line); err != nil {
				return err
			}
			t.Header = row
			continue
		}
		if len(t.Rows) == MaxRows {
			if k > 0 {
				return errArchiveTooLarge
			}
			return &FileError{Code: CodeTooManyRows}
		}
		t.Rows = append(t.Rows, Row{Line: line, Cells: row, numbers: numbers})
	}
	return nil
}

// readRow reads the cells of the row element just started up to its last
// non-empty one. Empty cells only move the column, however often they are
// repeated. A non-empty cell beyond MaxColumns is too_many_columns, a
// repeated copy of one there ods_too_large. The second result has a bit
// per number cell (Row.numbers).
func (o *odsReader) readRow(r *xmlReader, line int) ([]string, uint64, error) {
	var cells []string
	var numbers uint64
	col := 0
	for {
		tok, err := r.next()
		if err != nil {
			return nil, 0, err
		}
		switch e := tok.(type) {
		case nil:
			return nil, 0, errArchiveInvalid
		case xml.EndElement:
			return cells, numbers, nil
		case xml.StartElement:
			cell, covered := is(e, nsTable, "table-cell"), is(e, nsTable, "covered-table-cell")
			if !cell && !covered {
				if err := r.skip(); err != nil {
					return nil, 0, err
				}
				continue
			}
			n, err := repeated(e, "number-columns-repeated")
			if err != nil {
				return nil, 0, err
			}
			v, number := "", false
			if cell {
				v, number, err = o.readCell(r, e)
			} else {
				err = r.skip()
			}
			if err != nil {
				return nil, 0, err
			}
			if v == "" {
				if col += n; col > maxODSRepeat {
					return nil, 0, errArchiveTooLarge
				}
				continue
			}
			for k := range n {
				if k > 0 {
					// readCell counted the first copy.
					if o.cellBytes += len(v); o.cellBytes > MaxXLSXCells {
						return nil, 0, errArchiveTooLarge
					}
				}
				if col >= MaxColumns {
					if k > 0 {
						return nil, 0, errArchiveTooLarge
					}
					return nil, 0, &FileError{Code: CodeTooManyColumns, Line: line}
				}
				if col >= len(cells) {
					cells = append(cells, make([]string, col+1-len(cells))...)
				}
				cells[col] = v
				if number {
					numbers |= 1 << col
				}
				col++
			}
		}
	}
}

// readCell reads the value of the table-cell element e just started and
// counts it against the limits; it tells whether it is a number.
func (o *odsReader) readCell(r *xmlReader, e xml.StartElement) (string, bool, error) {
	text, err := readCellText(r)
	if err != nil {
		return "", false, err
	}
	v, number, err := odsValue(e, text)
	if err != nil {
		return "", false, err
	}
	o.cellBytes += len(v)
	if len(v) > MaxXLSXCell || o.cellBytes > MaxXLSXCells {
		return "", false, errArchiveTooLarge
	}
	return v, number, nil
}

// odsValue is the value of a cell by its office:value-type; text is what
// its paragraphs say. The second result tells whether it is a number.
func odsValue(e xml.StartElement, text string) (string, bool, error) {
	if t, _ := attrNS(e, nsCalcExt, "value-type"); t == "error" {
		return "", false, nil
	}
	typ, _ := attrNS(e, nsOffice, "value-type")
	switch typ {
	case "float", "percentage", "currency":
		v, _ := attrNS(e, nsOffice, "value")
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return "", false, errArchiveInvalid
		}
		return strconv.FormatFloat(f, 'f', -1, 64), true, nil
	case "date":
		// A date, or a date and time: the date part.
		v, _ := attrNS(e, nsOffice, "date-value")
		v = strings.TrimSpace(v)
		if len(v) >= len(time.DateOnly) {
			if _, err := time.Parse(time.DateOnly, v[:len(time.DateOnly)]); err == nil {
				return v[:len(time.DateOnly)], false, nil
			}
		}
		return "", false, errArchiveInvalid
	case "boolean":
		v, _ := attrNS(e, nsOffice, "boolean-value")
		switch strings.TrimSpace(v) {
		case "true", "1":
			return "TRUE", false, nil
		case "false", "0":
			return "FALSE", false, nil
		}
		return "", false, errArchiveInvalid
	case "string":
		if v, ok := attrNS(e, nsOffice, "string-value"); ok {
			return v, false, nil
		}
	}
	return text, false, nil
}

// readCellText reads the paragraphs (text:p, text:h) of the cell element
// just started, joined with a line break; comments (office:annotation) and
// everything else in the cell are skipped.
func readCellText(r *xmlReader) (string, error) {
	var b odsText
	paragraphs := 0
	for {
		tok, err := r.next()
		if err != nil {
			return "", err
		}
		switch e := tok.(type) {
		case nil:
			return "", errArchiveInvalid
		case xml.EndElement:
			return b.String(), nil
		case xml.StartElement:
			if !is(e, nsText, "p") && !is(e, nsText, "h") {
				if err := r.skip(); err != nil {
					return "", err
				}
				continue
			}
			if paragraphs > 0 {
				if err := b.raw("\n"); err != nil {
					return "", err
				}
			}
			paragraphs++
			b.pending = false
			b.started = false
			if err := readParagraph(r, &b); err != nil {
				return "", err
			}
		}
	}
}

// readParagraph reads the text of the paragraph element just started:
// its character data, text:s, text:tab and text:line-break, also inside
// spans, links and other inline elements; notes and comments are left
// out.
func readParagraph(r *xmlReader, b *odsText) error {
	for depth := 1; depth > 0; {
		tok, err := r.next()
		if err != nil {
			return err
		}
		switch e := tok.(type) {
		case nil:
			return errArchiveInvalid
		case xml.CharData:
			if err := b.chars(e); err != nil {
				return err
			}
		case xml.EndElement:
			depth--
		case xml.StartElement:
			switch {
			case is(e, nsText, "s"):
				n := 1
				if v, ok := attrNS(e, nsText, "c"); ok {
					if n, err = strconv.Atoi(v); err != nil || n < 1 {
						return errArchiveInvalid
					}
				}
				if n > MaxXLSXCell {
					return errArchiveTooLarge
				}
				err = b.raw(strings.Repeat(" ", n))
			case is(e, nsText, "tab"):
				err = b.raw("\t")
			case is(e, nsText, "line-break"):
				err = b.raw("\n")
			case is(e, nsText, "note"), is(e, nsOffice, "annotation"):
			default:
				depth++
				continue
			}
			if err != nil {
				return err
			}
			if err := r.skip(); err != nil {
				return err
			}
		}
	}
	return nil
}

// odsText builds the text of a cell with the white space rule of ODF: in
// character data a run of spaces, tabs and line breaks is one space, none
// at the start or end of a paragraph; text:s, text:tab and text:line-break
// write theirs as they are. It refuses more than MaxXLSXCell bytes.
type odsText struct {
	b strings.Builder
	// started: the paragraph has text; pending: a space is due before
	// the next text.
	started, pending bool
}

func (t *odsText) chars(data []byte) error {
	for len(data) > 0 {
		c, size := utf8.DecodeRune(data)
		data = data[size:]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			t.pending = t.started
			continue
		}
		if t.pending {
			t.b.WriteByte(' ')
			t.pending = false
		}
		t.b.WriteRune(c)
		t.started = true
		if t.b.Len() > MaxXLSXCell {
			return errArchiveTooLarge
		}
	}
	return nil
}

func (t *odsText) raw(s string) error {
	if t.pending {
		t.b.WriteByte(' ')
		t.pending = false
	}
	t.b.WriteString(s)
	t.started = true
	if t.b.Len() > MaxXLSXCell {
		return errArchiveTooLarge
	}
	return nil
}

func (t *odsText) String() string { return t.b.String() }
