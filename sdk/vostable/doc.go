// Package vostable reads the table a club uploads: a CSV, XLSX or ODS file
// with a header line, on the standard library only.
//
//   - ReadFile tells the formats apart by their first bytes and reads one
//     sheet into a Table; ReadCSV, ReadXLSXSheet and ReadODSSheet read one
//     format;
//   - Row.IsNumber tells whether a cell was a number in the spreadsheet:
//     there leading zeros (postal codes, phone numbers) are lost;
//   - a file that cannot be read is a FileError or SheetError with a code
//     and at most a line number, never content.
//
// The whole file stays in memory: nothing is unpacked to disk, and the
// limits below hold against zip bombs, since they count the bytes really
// read. The caller limits the upload itself to MaxFileSize. The first user
// is the member import of the core; the CSV readers of modules may follow.
package vostable

// Limits of a file.
const (
	// MaxFileSize is the most bytes of the file.
	MaxFileSize = 2 << 20
	// MaxRows is the most data rows.
	MaxRows = 5000
	// MaxColumns is the most cells of a row.
	MaxColumns = 50
	// MaxHeader is the most characters of a column header.
	MaxHeader = 100
)

// Codes of a SheetError.
const (
	CodeUnknown = "unknown"
	CodeInvalid = "invalid"
)

// RuneOffset returns the byte offset of the n-th character of s (counting
// from 0), or len(s) if s has no more than n characters. It reads at most
// n characters.
func RuneOffset(s string, n int) int {
	for i := range s {
		if n == 0 {
			return i
		}
		n--
	}
	return len(s)
}
