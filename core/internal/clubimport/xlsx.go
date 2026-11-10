package clubimport

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
	"time"
)

// Codes of FileError for XLSX files.
const (
	CodeInvalidXLSX  = "invalid_xlsx"
	CodeXLSXTooLarge = "xlsx_too_large"
)

// Limits of an XLSX file against zip bombs. Sizes count the bytes really
// read, never what the zip headers claim.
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
	// counts its full length, so a short file cannot repeat a long string
	// into a large table.
	MaxXLSXCells = MaxFileSize
)

var (
	zipMagic = []byte("PK\x03\x04")
	// cfbMagic starts a Compound File: an .xls file or an encrypted
	// .xlsx, neither of which the import reads.
	cfbMagic = []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1")
)

// ReadFile reads data as XLSX if it starts like a zip archive, else as
// CSV with sep (see ReadCSV). sep does not apply to XLSX. A Compound File
// (.xls, encrypted .xlsx) is refused as invalid_xlsx instead of being
// read as text.
func ReadFile(data []byte, sep rune) (*Table, error) {
	switch {
	case bytes.HasPrefix(data, zipMagic):
		return ReadXLSX(data)
	case bytes.HasPrefix(data, cfbMagic):
		return nil, &FileError{Code: CodeInvalidXLSX}
	}
	return ReadCSV(data, sep)
}

var (
	errXLSXInvalid  = errors.New("clubimport: invalid xlsx")
	errXLSXTooLarge = errors.New("clubimport: xlsx over a limit")
)

// ReadXLSX reads the first sheet of a workbook (ECMA-376 transitional) into
// a Table with Sep 0 and the sheet's row numbers as lines. Shared and
// inline strings are read as text, numbers in their shortest decimal form,
// numbers with a date format as YYYY-MM-DD, truth values as TRUE or FALSE,
// error cells as empty; of a formula only the stored result counts. The
// first row with a non-empty cell is the header; the rules of ReadCSV for
// header, empty rows and limits apply. Nothing is unpacked to disk.
func ReadXLSX(data []byte) (*Table, error) {
	t, _, err := readXLSX(data)
	return t, err
}

// readXLSX is ReadXLSX that also returns how many uncompressed bytes it
// read, for the tests of the limits.
func readXLSX(data []byte) (*Table, int64, error) {
	x := &xlsxReader{left: MaxXLSXTotal}
	t, err := x.read(data)
	switch {
	case err == nil:
		return t, x.readBytes, nil
	case errors.Is(err, errXLSXTooLarge):
		return nil, x.readBytes, &FileError{Code: CodeXLSXTooLarge}
	case errors.As(err, new(*FileError)):
		return nil, x.readBytes, err
	default:
		return nil, x.readBytes, &FileError{Code: CodeInvalidXLSX}
	}
}

type xlsxReader struct {
	files map[string]*zip.File
	// left is what the parts read next may still have; readBytes counts
	// all bytes read.
	left      int64
	readBytes int64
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

func (x *xlsxReader) read(data []byte) (*Table, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errXLSXInvalid
	}
	if len(zr.File) > MaxXLSXEntries {
		return nil, errXLSXTooLarge
	}
	x.files = make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		if _, ok := x.files[f.Name]; ok {
			return nil, errXLSXInvalid
		}
		x.files[f.Name] = f
	}
	sheetID, err := x.readWorkbook()
	if err != nil {
		return nil, err
	}
	rels, err := x.readRels()
	if err != nil {
		return nil, err
	}
	sheet := ""
	stylesPart, stringsPart := "xl/styles.xml", "xl/sharedStrings.xml"
	for _, r := range rels {
		target, ok := resolveTarget(r.target)
		switch {
		case r.id == sheetID:
			if !ok || r.typ != relTypePrefix+"worksheet" {
				return nil, errXLSXInvalid
			}
			sheet = target
		case ok && r.typ == relTypePrefix+"styles":
			stylesPart = target
		case ok && r.typ == relTypePrefix+"sharedStrings":
			stringsPart = target
		}
	}
	if sheet == "" {
		return nil, errXLSXInvalid
	}
	if err := x.readStyles(stylesPart); err != nil {
		return nil, err
	}
	if err := x.readSharedStrings(stringsPart); err != nil {
		return nil, err
	}
	return x.readSheet(sheet)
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

// open returns a decoder on part, or nil if the archive has no such part.
// The decoder reads at most what is left of the limits.
func (x *xlsxReader) open(part string) (*xmlReader, func(), error) {
	f, ok := x.files[part]
	if !ok {
		return nil, nil, nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil, nil, errXLSXInvalid
	}
	lr := &limitedReader{r: rc, left: min(int64(MaxXLSXPart), x.left) + 1}
	done := func() {
		_ = rc.Close()
		x.left -= lr.n
		x.readBytes += lr.n
	}
	d := xml.NewDecoder(lr)
	d.Strict = true
	return &xmlReader{d: d}, done, nil
}

// limitedReader returns errXLSXTooLarge as soon as it has read left bytes,
// which is one more than allowed; n counts what it read.
type limitedReader struct {
	r    io.Reader
	left int64
	n    int64
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if l.left <= 0 {
		return 0, errXLSXTooLarge
	}
	if int64(len(p)) > l.left {
		p = p[:l.left]
	}
	n, err := l.r.Read(p)
	l.n += int64(n)
	l.left -= int64(n)
	if l.left <= 0 {
		return n, errXLSXTooLarge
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
			return nil, errXLSXInvalid
		}
		return nil, nil
	}
	if err != nil {
		if errors.Is(err, errXLSXTooLarge) {
			return nil, err
		}
		return nil, errXLSXInvalid
	}
	switch tok.(type) {
	case xml.StartElement:
		r.depth++
		if r.depth > MaxXMLDepth {
			return nil, errXLSXTooLarge
		}
	case xml.EndElement:
		r.depth--
	case xml.Directive:
		return nil, errXLSXInvalid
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
			return "", errXLSXInvalid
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
			return errXLSXInvalid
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

// readWorkbook reads date1904 and the relationship id of the first sheet.
func (x *xlsxReader) readWorkbook() (string, error) {
	r, done, err := x.open(workbookPart)
	if err != nil {
		return "", err
	}
	if r == nil {
		return "", errXLSXInvalid
	}
	defer done()
	id := ""
	for {
		tok, err := r.next()
		if err != nil {
			return "", err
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
			if id == "" {
				// r:id; the attribute sheetId has another local name.
				id, _ = attr(e, "id")
				if id == "" {
					return "", errXLSXInvalid
				}
			}
		}
	}
	if id == "" {
		return "", errXLSXInvalid
	}
	return id, nil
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
		return nil, errXLSXInvalid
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
			return nil, errXLSXTooLarge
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
					return errXLSXInvalid
				}
				custom[id] = isDateFormat(attrValue(e, "formatCode"))
			case "cellXfs":
				inXfs = true
			case "xf":
				if inXfs {
					id := 0
					if v, ok := attr(e, "numFmtId"); ok {
						if id, err = strconv.Atoi(v); err != nil {
							return errXLSXInvalid
						}
					}
					if len(xfs) == maxCellStyles {
						return errXLSXTooLarge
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
			return errXLSXTooLarge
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
			return "", errXLSXInvalid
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
		return nil, errXLSXInvalid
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
				return nil, errXLSXInvalid
			}
		}
		lastRow = line
		cells, err := x.readRow(r, line)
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
		t.Rows = append(t.Rows, Row{Line: line, Cells: cells})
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
// ones there are left out.
func (x *xlsxReader) readRow(r *xmlReader, line int) ([]string, error) {
	var cells []string
	col := -1
	for {
		tok, err := r.next()
		if err != nil {
			return nil, err
		}
		switch e := tok.(type) {
		case nil:
			return nil, errXLSXInvalid
		case xml.EndElement:
			return cells, nil
		case xml.StartElement:
			if e.Name.Local != "c" {
				if err := r.skip(); err != nil {
					return nil, err
				}
				continue
			}
			col++
			if ref, ok := attr(e, "r"); ok {
				c, row, ok := parseRef(ref)
				if !ok || row != line {
					return nil, errXLSXInvalid
				}
				col = c
			}
			if col >= maxSheetColumns {
				return nil, errXLSXInvalid
			}
			c := cell{typ: attrValue(e, "t"), style: attrValue(e, "s")}
			if err := r.readCell(&c); err != nil {
				return nil, err
			}
			v, err := x.value(c)
			if err != nil {
				return nil, err
			}
			x.cellBytes += len(v)
			if len(v) > MaxXLSXCell || x.cellBytes > MaxXLSXCells {
				return nil, errXLSXTooLarge
			}
			if v == "" {
				continue
			}
			if col >= MaxColumns {
				return nil, &FileError{Code: CodeTooManyColumns, Line: line}
			}
			if col >= len(cells) {
				cells = append(cells, make([]string, col+1-len(cells))...)
			}
			cells[col] = v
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
			return errXLSXInvalid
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

// value turns a cell into its text.
func (x *xlsxReader) value(c cell) (string, error) {
	switch c.typ {
	case "s":
		i, err := strconv.Atoi(strings.TrimSpace(c.value))
		if err != nil || i < 0 || i >= len(x.strings) {
			return "", errXLSXInvalid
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
		return "", errXLSXInvalid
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
	case "", "n":
		return x.number(c)
	}
	return "", errXLSXInvalid
}

// Days from the epoch of serial number 0 to the last day the format knows
// (9999-12-31) with the 1900 date system.
const maxSerial = 2958465

func (x *xlsxReader) number(c cell) (string, error) {
	v := strings.TrimSpace(c.value)
	if v == "" {
		return "", nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return "", errXLSXInvalid
	}
	if c.style != "" {
		s, err := strconv.Atoi(c.style)
		if err != nil || s < 0 {
			return "", errXLSXInvalid
		}
		if s < len(x.dateStyles) && x.dateStyles[s] && f >= 0 && f <= maxSerial {
			epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
			if x.date1904 {
				epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
			}
			return epoch.AddDate(0, 0, int(math.Floor(f))).Format(time.DateOnly), nil
		}
	}
	return strconv.FormatFloat(f, 'f', -1, 64), nil
}
