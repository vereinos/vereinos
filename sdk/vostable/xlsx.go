package vostable

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Codes of FileError for XLSX files.
const (
	CodeInvalidXLSX  = "invalid_xlsx"
	CodeXLSXTooLarge = "xlsx_too_large"
)

// Limits of an XLSX or ODS file against zip bombs. Sizes count the bytes
// really read, never what the zip headers claim.
const (
	// MaxXLSXEntries is the most entries of the archive.
	MaxXLSXEntries = 64
	// MaxXLSXPart is the most uncompressed bytes of one part read.
	MaxXLSXPart = 16 << 20
	// MaxXLSXTotal is the most uncompressed bytes of all parts read.
	MaxXLSXTotal = 32 << 20
	// MaxSharedStrings is the most entries of the shared string table.
	MaxSharedStrings = 200_000
	// MaxXMLDepth is the deepest nesting of XML elements.
	MaxXMLDepth = 32
	// MaxXLSXCell is the most bytes of one cell value.
	MaxXLSXCell = 32 << 10
	// MaxXLSXCells is the most bytes of all cell values of the sheet, as
	// much as a CSV file may have. Every cell referring to a shared string
	// (or repeated in ODS) counts its full length, so a short file cannot
	// repeat a long string into a large table.
	MaxXLSXCells = MaxFileSize
	// MaxSheets is the most sheets of a workbook.
	MaxSheets = 64
)

// Formats of a Table.
const (
	FormatCSV  = "csv"
	FormatXLSX = "xlsx"
	FormatODS  = "ods"
)

var (
	zipMagic = []byte("PK\x03\x04")
	// cfbMagic starts a Compound File: an .xls file or an encrypted
	// .xlsx, neither of which the import reads.
	cfbMagic = []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1")
)

// CodeInvalidSheet is the error of a request whose sheet the file does
// not have; fields.sheet holds the Code of the SheetError.
const CodeInvalidSheet = "invalid_sheet"

// SheetError is a sheet index the file does not have (HTTP 422 with
// fields.sheet): Code is CodeInvalid for an index that is no number,
// CodeUnknown for one beyond the sheets or any but 0 for a CSV file.
type SheetError struct {
	Code string
}

func (e *SheetError) Error() string { return "vostable: sheet: " + e.Code }

// ReadFile reads data as ODS if it is a zip archive whose first entry
// names the media type of an OpenDocument spreadsheet, as XLSX if it is
// another zip archive, else as CSV with sep (see ReadCSV). sheet is the
// index of the sheet to read (0 is the first); a CSV file has only sheet
// 0. sep does not apply to XLSX and ODS. A Compound File (.xls, encrypted
// .xlsx) is refused as invalid_xlsx instead of being read as text.
func ReadFile(data []byte, sep rune, sheet int) (*Table, error) {
	if sheet < 0 {
		return nil, &SheetError{Code: CodeInvalid}
	}
	switch {
	case bytes.HasPrefix(data, zipMagic) && isODS(data):
		return ReadODSSheet(data, sheet)
	case bytes.HasPrefix(data, zipMagic):
		return ReadXLSXSheet(data, sheet)
	case bytes.HasPrefix(data, cfbMagic):
		return nil, &FileError{Code: CodeInvalidXLSX}
	}
	if sheet != 0 {
		return nil, &SheetError{Code: CodeUnknown}
	}
	return ReadCSV(data, sep)
}

var (
	errArchiveInvalid  = errors.New("vostable: invalid archive")
	errArchiveTooLarge = errors.New("vostable: archive over a limit")
	// errTooDeep is XML nested deeper than MaxXMLDepth: over a limit for
	// XLSX, as before, an invalid file for ODS.
	errTooDeep = fmt.Errorf("%w: XML nested too deep", errArchiveTooLarge)
)

// ReadXLSX reads the first sheet of a workbook; see ReadXLSXSheet.
func ReadXLSX(data []byte) (*Table, error) {
	return ReadXLSXSheet(data, 0)
}

// ReadXLSXSheet reads sheet index (0 is the first worksheet in the order
// of the workbook; chart sheets do not count) of a workbook (ECMA-376
// transitional) into a Table with Sep 0 and the sheet's row numbers as
// lines. Shared and inline strings are read as text, numbers in their
// shortest decimal form, numbers with a date format as YYYY-MM-DD, truth
// values as TRUE or FALSE, error cells as empty; of a formula only the
// stored result counts. The first row with a non-empty cell is the header;
// the rules of ReadCSV for header, empty rows and limits apply. Only the
// chosen sheet is read, nothing is unpacked to disk.
func ReadXLSXSheet(data []byte, index int) (*Table, error) {
	t, _, err := readXLSX(data, index)
	return t, err
}

// readXLSX is ReadXLSXSheet that also returns how many uncompressed bytes
// it read, for the tests of the limits.
func readXLSX(data []byte, index int) (*Table, int64, error) {
	x := &xlsxReader{archive: archive{left: MaxXLSXTotal}}
	t, err := x.read(data, index)
	return t, x.readBytes, fileError(err, CodeInvalidXLSX, CodeXLSXTooLarge)
}

// fileError turns an error of a reader into a FileError with the codes of
// its format; FileError and SheetError pass as they are.
func fileError(err error, invalid, tooLarge string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errArchiveTooLarge):
		return &FileError{Code: tooLarge}
	case errors.As(err, new(*FileError)), errors.As(err, new(*SheetError)):
		return err
	default:
		return &FileError{Code: invalid}
	}
}

// archive is a zip archive read within the limits.
type archive struct {
	files map[string]*zip.File
	// first is the name of the first entry.
	first string
	// left is what the parts read next may still have; readBytes counts
	// all bytes read.
	left      int64
	readBytes int64
}

// load reads the directory of the archive.
func (a *archive) load(data []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return errArchiveInvalid
	}
	if len(zr.File) > MaxXLSXEntries {
		return errArchiveTooLarge
	}
	a.files = make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		if _, ok := a.files[f.Name]; ok {
			return errArchiveInvalid
		}
		a.files[f.Name] = f
	}
	if len(zr.File) > 0 {
		a.first = zr.File[0].Name
	}
	return nil
}

// open returns a decoder on part, or nil if the archive has no such part.
// The decoder reads at most what is left of the limits.
func (a *archive) open(part string) (*xmlReader, func(), error) {
	f, ok := a.files[part]
	if !ok {
		return nil, nil, nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil, nil, errArchiveInvalid
	}
	lr := &limitedReader{r: rc, left: min(int64(MaxXLSXPart), a.left) + 1}
	done := func() {
		_ = rc.Close()
		a.left -= lr.n
		a.readBytes += lr.n
	}
	d := xml.NewDecoder(lr)
	d.Strict = true
	return &xmlReader{d: d}, done, nil
}

type xlsxReader struct {
	archive
	// cellBytes counts the bytes of all cell values of the sheet.
	cellBytes int

	date1904 bool
	strings  []string
	// dateStyles tells per cell style (attribute s) whether its number
	// format is a date.
	dateStyles []bool
}

const (
	workbookPart     = "xl/workbook.xml"
	workbookRelsPart = "xl/_rels/workbook.xml.rels"
	relTypePrefix    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
)

func (x *xlsxReader) read(data []byte, index int) (*Table, error) {
	if index < 0 {
		return nil, &SheetError{Code: CodeInvalid}
	}
	if err := x.load(data); err != nil {
		return nil, err
	}
	sheets, err := x.readWorkbook()
	if err != nil {
		return nil, err
	}
	rels, err := x.readRels()
	if err != nil {
		return nil, err
	}
	stylesPart, stringsPart := "xl/styles.xml", "xl/sharedStrings.xml"
	byID := make(map[string]relationship, len(rels))
	for _, r := range rels {
		byID[r.id] = r
		target, ok := resolveTarget(r.target)
		switch {
		case ok && r.typ == relTypePrefix+"styles":
			stylesPart = target
		case ok && r.typ == relTypePrefix+"sharedStrings":
			stringsPart = target
		}
	}
	// The worksheets in the order of the workbook; chart and dialog sheets
	// have another relationship type and are left out.
	var names, parts []string
	for _, s := range sheets {
		r, ok := byID[s.id]
		if !ok {
			return nil, errArchiveInvalid
		}
		if r.typ != relTypePrefix+"worksheet" {
			continue
		}
		target, ok := resolveTarget(r.target)
		if !ok {
			return nil, errArchiveInvalid
		}
		names = append(names, sheetName(s.name))
		parts = append(parts, target)
	}
	if len(parts) == 0 {
		return nil, errArchiveInvalid
	}
	if index >= len(parts) {
		return nil, &SheetError{Code: CodeUnknown}
	}
	if err := x.readStyles(stylesPart); err != nil {
		return nil, err
	}
	if err := x.readSharedStrings(stringsPart); err != nil {
		return nil, err
	}
	t, err := x.readSheet(parts[index])
	if err != nil {
		return nil, err
	}
	t.Format, t.Sheets, t.Sheet = FormatXLSX, names, index
	return t, nil
}

// sheetName is the name of a sheet as the preview shows it: without
// control and format characters, trimmed and cut to MaxHeader characters.
func sheetName(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s))
	return s[:RuneOffset(s, MaxHeader)]
}

// resolveTarget turns the target of a relationship of the workbook into
// the name of a zip entry: relative to xl/ or absolute from the root.
func resolveTarget(target string) (string, bool) {
	if target == "" {
		return "", false
	}
	var p string
	if strings.HasPrefix(target, "/") {
		p = path.Clean(target)[1:]
	} else {
		p = path.Join("xl", target)
	}
	if p == "" || p == "." || strings.HasPrefix(p, "../") || p == ".." {
		return "", false
	}
	return p, true
}

// limitedReader returns errArchiveTooLarge as soon as it has read left bytes,
// which is one more than allowed; n counts what it read.
type limitedReader struct {
	r    io.Reader
	left int64
	n    int64
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if l.left <= 0 {
		return 0, errArchiveTooLarge
	}
	if int64(len(p)) > l.left {
		p = p[:l.left]
	}
	n, err := l.r.Read(p)
	l.n += int64(n)
	l.left -= int64(n)
	if l.left <= 0 {
		return n, errArchiveTooLarge
	}
	return n, err
}

// xmlReader hands out the tokens of a part and refuses directives (so no
// DOCTYPE and no entities) and nesting deeper than MaxXMLDepth.
type xmlReader struct {
	d     *xml.Decoder
	depth int
}

// next returns the next token, nil at the end of the part.
func (r *xmlReader) next() (xml.Token, error) {
	tok, err := r.d.Token()
	if errors.Is(err, io.EOF) {
		if r.depth != 0 {
			return nil, errArchiveInvalid
		}
		return nil, nil
	}
	if err != nil {
		if errors.Is(err, errArchiveTooLarge) {
			return nil, err
		}
		return nil, errArchiveInvalid
	}
	switch tok.(type) {
	case xml.StartElement:
		r.depth++
		if r.depth > MaxXMLDepth {
			return nil, errTooDeep
		}
	case xml.EndElement:
		r.depth--
	case xml.Directive:
		return nil, errArchiveInvalid
	}
	return tok, nil
}

// text reads the character data up to the end of the element just
// started; it fails on nested elements.
func (r *xmlReader) text() (string, error) {
	var b strings.Builder
	for {
		tok, err := r.next()
		if err != nil {
			return "", err
		}
		switch tok := tok.(type) {
		case nil, xml.StartElement:
			return "", errArchiveInvalid
		case xml.CharData:
			b.Write(tok)
		case xml.EndElement:
			return b.String(), nil
		}
	}
}

// skip reads up to the end of the element just started.
func (r *xmlReader) skip() error {
	for depth := 1; depth > 0; {
		tok, err := r.next()
		if err != nil {
			return err
		}
		switch tok.(type) {
		case nil:
			return errArchiveInvalid
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return nil
}

func attr(e xml.StartElement, local string) (string, bool) {
	for _, a := range e.Attr {
		if a.Name.Local == local {
			return a.Value, true
		}
	}
	return "", false
}

// workbookSheet is a sheet as the workbook lists it: its name and the id
// of its relationship.
type workbookSheet struct{ name, id string }

// readWorkbook reads date1904 and the sheets in their order, at most
// MaxSheets.
func (x *xlsxReader) readWorkbook() ([]workbookSheet, error) {
	r, done, err := x.open(workbookPart)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, errArchiveInvalid
	}
	defer done()
	var sheets []workbookSheet
	for {
		tok, err := r.next()
		if err != nil {
			return nil, err
		}
		if tok == nil {
			break
		}
		e, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch e.Name.Local {
		case "workbookPr":
			v, _ := attr(e, "date1904")
			x.date1904 = v == "1" || v == "true"
		case "sheet":
			// r:id; the attribute sheetId has another local name.
			id, _ := attr(e, "id")
			if id == "" {
				return nil, errArchiveInvalid
			}
			if len(sheets) == MaxSheets {
				return nil, errArchiveTooLarge
			}
			sheets = append(sheets, workbookSheet{name: attrValue(e, "name"), id: id})
		}
	}
	if len(sheets) == 0 {
		return nil, errArchiveInvalid
	}
	return sheets, nil
}

type relationship struct{ id, typ, target string }

// readRels reads the relationships of the workbook; external targets are
// left out, so nothing outside the archive is ever followed.
func (x *xlsxReader) readRels() ([]relationship, error) {
	r, done, err := x.open(workbookRelsPart)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, errArchiveInvalid
	}
	defer done()
	var out []relationship
	for {
		tok, err := r.next()
		if err != nil {
			return nil, err
		}
		if tok == nil {
			return out, nil
		}
		e, ok := tok.(xml.StartElement)
		if !ok || e.Name.Local != "Relationship" {
			continue
		}
		if mode, _ := attr(e, "TargetMode"); mode == "External" {
			continue
		}
		var rel relationship
		rel.id, _ = attr(e, "Id")
		rel.typ, _ = attr(e, "Type")
		rel.target, _ = attr(e, "Target")
		// A workbook relates to its parts, which are entries of the archive.
		if len(out) == MaxXLSXEntries {
			return nil, errArchiveTooLarge
		}
		out = append(out, rel)
	}
}

// readStyles reads which cell styles have a date format. Without the part
// every number stays a number.
func (x *xlsxReader) readStyles(part string) error {
	r, done, err := x.open(part)
	if err != nil || r == nil {
		return err
	}
	defer done()
	custom := map[int]bool{}
	var xfs []int
	inXfs := false
	for {
		tok, err := r.next()
		if err != nil {
			return err
		}
		if tok == nil {
			break
		}
		switch e := tok.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "numFmt":
				id, err := strconv.Atoi(attrValue(e, "numFmtId"))
				if err != nil {
					return errArchiveInvalid
				}
				custom[id] = isDateFormat(attrValue(e, "formatCode"))
			case "cellXfs":
				inXfs = true
			case "xf":
				if inXfs {
					id := 0
					if v, ok := attr(e, "numFmtId"); ok {
						if id, err = strconv.Atoi(v); err != nil {
							return errArchiveInvalid
						}
					}
					if len(xfs) == maxCellStyles {
						return errArchiveTooLarge
					}
					xfs = append(xfs, id)
				}
			}
		case xml.EndElement:
			if e.Name.Local == "cellXfs" {
				inXfs = false
			}
		}
	}
	x.dateStyles = make([]bool, len(xfs))
	for i, id := range xfs {
		if date, ok := custom[id]; ok {
			x.dateStyles[i] = date
		} else {
			x.dateStyles[i] = (id >= 14 && id <= 22) || (id >= 45 && id <= 47)
		}
	}
	return nil
}

func attrValue(e xml.StartElement, local string) string {
	v, _ := attr(e, local)
	return v
}

// isDateFormat tells whether a number format shows a day, month or year:
// d, m or y outside of quoted text, [...] and escaped characters.
func isDateFormat(code string) bool {
	quoted, bracket := false, false
	for i := 0; i < len(code); i++ {
		c := code[i]
		switch {
		case quoted:
			quoted = c != '"'
		case bracket:
			bracket = c != ']'
		case c == '"':
			quoted = true
		case c == '[':
			bracket = true
		case c == '\\' || c == '_' || c == '*':
			i++
		case strings.IndexByte("dDmMyY", c) >= 0:
			return true
		}
	}
	return false
}

// readSharedStrings reads the shared string table: per si the text of its
// t elements, in rich text of its runs, without phonetic hints (rPh).
func (x *xlsxReader) readSharedStrings(part string) error {
	r, done, err := x.open(part)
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
		e, ok := tok.(xml.StartElement)
		if !ok || e.Name.Local != "si" {
			continue
		}
		if len(x.strings) == MaxSharedStrings {
			return errArchiveTooLarge
		}
		s, err := r.richText()
		if err != nil {
			return err
		}
		x.strings = append(x.strings, s)
	}
}

// richText reads the text of the element just started (si or is): its t
// elements, also inside runs r, but not those of phonetic hints rPh.
func (r *xmlReader) richText() (string, error) {
	var b strings.Builder
	for depth := 1; depth > 0; {
		tok, err := r.next()
		if err != nil {
			return "", err
		}
		switch e := tok.(type) {
		case nil:
			return "", errArchiveInvalid
		case xml.StartElement:
			switch e.Name.Local {
			case "t":
				s, err := r.text()
				if err != nil {
					return "", err
				}
				b.WriteString(s)
			case "rPh":
				if err := r.skip(); err != nil {
					return "", err
				}
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return b.String(), nil
}

// cell is a cell of the sheet as read, before its value is turned into
// text.
type cell struct {
	typ, style string
	value      string
	inline     string
	hasInline  bool
}

// readSheet reads the rows of the sheet into a table.
func (x *xlsxReader) readSheet(part string) (*Table, error) {
	r, done, err := x.open(part)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, errArchiveInvalid
	}
	defer done()
	t := &Table{}
	lastRow := 0
	for {
		tok, err := r.next()
		if err != nil {
			return nil, err
		}
		if tok == nil {
			break
		}
		e, ok := tok.(xml.StartElement)
		if !ok || e.Name.Local != "row" {
			continue
		}
		line := lastRow + 1
		if v, ok := attr(e, "r"); ok {
			if line, err = strconv.Atoi(v); err != nil || line <= lastRow || line > maxSheetRows {
				return nil, errArchiveInvalid
			}
		}
		lastRow = line
		cells, numbers, err := x.readRow(r, line)
		if err != nil {
			return nil, err
		}
		if t.Header == nil {
			if blank(cells) {
				continue
			}
			if err := checkHeader(cells, line); err != nil {
				return nil, err
			}
			t.Header = cells
			continue
		}
		if blank(cells) {
			continue
		}
		if len(t.Rows) == MaxRows {
			return nil, &FileError{Code: CodeTooManyRows}
		}
		t.Rows = append(t.Rows, Row{Line: line, Cells: cells, numbers: numbers})
	}
	if t.Header == nil {
		return nil, &FileError{Code: CodeEmptyFile}
	}
	return t, nil
}

// Sizes the format allows: rows and columns of a sheet, cell styles.
const (
	maxSheetRows    = 1 << 20
	maxSheetColumns = 1 << 14
	maxCellStyles   = 65_536
)

// readRow reads the cells of the row element just started up to its last
// non-empty one. A non-empty cell beyond MaxColumns is an error, empty
// ones there are left out. The second result has a bit per number cell
// (Row.numbers).
func (x *xlsxReader) readRow(r *xmlReader, line int) ([]string, uint64, error) {
	var cells []string
	var numbers uint64
	col := -1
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
			if e.Name.Local != "c" {
				if err := r.skip(); err != nil {
					return nil, 0, err
				}
				continue
			}
			col++
			if ref, ok := attr(e, "r"); ok {
				c, row, ok := parseRef(ref)
				if !ok || row != line {
					return nil, 0, errArchiveInvalid
				}
				col = c
			}
			if col >= maxSheetColumns {
				return nil, 0, errArchiveInvalid
			}
			c := cell{typ: attrValue(e, "t"), style: attrValue(e, "s")}
			if err := r.readCell(&c); err != nil {
				return nil, 0, err
			}
			v, number, err := x.value(c)
			if err != nil {
				return nil, 0, err
			}
			x.cellBytes += len(v)
			if len(v) > MaxXLSXCell || x.cellBytes > MaxXLSXCells {
				return nil, 0, errArchiveTooLarge
			}
			if v == "" {
				continue
			}
			if col >= MaxColumns {
				return nil, 0, &FileError{Code: CodeTooManyColumns, Line: line}
			}
			if col >= len(cells) {
				cells = append(cells, make([]string, col+1-len(cells))...)
			}
			cells[col] = v
			if number {
				numbers |= 1 << col
			}
		}
	}
}

// readCell reads v and is of the cell element just started; f (the
// formula) and everything else is skipped.
func (r *xmlReader) readCell(c *cell) error {
	for {
		tok, err := r.next()
		if err != nil {
			return err
		}
		switch e := tok.(type) {
		case nil:
			return errArchiveInvalid
		case xml.EndElement:
			return nil
		case xml.StartElement:
			switch e.Name.Local {
			case "v":
				if c.value, err = r.text(); err != nil {
					return err
				}
			case "is":
				if c.inline, err = r.richText(); err != nil {
					return err
				}
				c.hasInline = true
			default:
				if err := r.skip(); err != nil {
					return err
				}
			}
		}
	}
}

// parseRef reads a cell reference such as C7 into the column index (A = 0)
// and the row number.
func parseRef(ref string) (col, row int, ok bool) {
	i := 0
	for i < len(ref) && i < 3 && ref[i] >= 'A' && ref[i] <= 'Z' {
		col = col*26 + int(ref[i]-'A'+1)
		i++
	}
	if i == 0 || i == len(ref) || ref[i] < '1' || ref[i] > '9' {
		return 0, 0, false
	}
	row, err := strconv.Atoi(ref[i:])
	if err != nil || row > maxSheetRows {
		return 0, 0, false
	}
	return col - 1, row, true
}

// value turns a cell into its text and tells whether it is a number.
func (x *xlsxReader) value(c cell) (string, bool, error) {
	if c.typ == "" || c.typ == "n" {
		return x.number(c)
	}
	v, err := x.nonNumber(c)
	return v, false, err
}

func (x *xlsxReader) nonNumber(c cell) (string, error) {
	switch c.typ {
	case "s":
		i, err := strconv.Atoi(strings.TrimSpace(c.value))
		if err != nil || i < 0 || i >= len(x.strings) {
			return "", errArchiveInvalid
		}
		return x.strings[i], nil
	case "inlineStr":
		if c.hasInline {
			return c.inline, nil
		}
		return c.value, nil
	case "str":
		return c.value, nil
	case "b":
		switch strings.TrimSpace(c.value) {
		case "1":
			return "TRUE", nil
		case "0":
			return "FALSE", nil
		case "":
			return "", nil
		}
		return "", errArchiveInvalid
	case "e":
		return "", nil
	case "d":
		// An ISO 8601 date (and time) cell: the date part.
		v := strings.TrimSpace(c.value)
		if len(v) >= len(time.DateOnly) {
			if _, err := time.Parse(time.DateOnly, v[:len(time.DateOnly)]); err == nil {
				return v[:len(time.DateOnly)], nil
			}
		}
		return v, nil
	}
	return "", errArchiveInvalid
}

// Days from the epoch of serial number 0 to the last day the format knows
// (9999-12-31) with the 1900 date system.
const maxSerial = 2958465

// number is the value of a number cell; one with a date format is a date,
// no number.
func (x *xlsxReader) number(c cell) (string, bool, error) {
	v := strings.TrimSpace(c.value)
	if v == "" {
		return "", false, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return "", false, errArchiveInvalid
	}
	if c.style != "" {
		s, err := strconv.Atoi(c.style)
		if err != nil || s < 0 {
			return "", false, errArchiveInvalid
		}
		if s < len(x.dateStyles) && x.dateStyles[s] && f >= 0 && f <= maxSerial {
			epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
			if x.date1904 {
				epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
			}
			return epoch.AddDate(0, 0, int(math.Floor(f))).Format(time.DateOnly), false, nil
		}
	}
	return strconv.FormatFloat(f, 'f', -1, 64), true, nil
}
