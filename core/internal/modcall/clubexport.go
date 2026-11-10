package modcall

import (
	"net/url"
	"strings"
)

const (
	// ClubExportPath is the start of the optional endpoint
	// GET /vos/club-export/{kind} of a module with provides.exports.
	ClubExportPath = "/vos/club-export/"
	// MaxClubExportPage is the largest page of a club export.
	MaxClubExportPage = 4 << 20
)

// ClubExportTarget returns the request target of one page of the club
// export kind of subject with columns, in their order, and the cursor of
// a previous page ("" for the first): kind escaped as one path segment,
// the others as query values. Like every target it carries the subject,
// so it never reaches a log.
func ClubExportTarget(kind, subject string, columns []string, cursor string) string {
	cols := make([]string, len(columns))
	for i, c := range columns {
		cols[i] = url.QueryEscape(c)
	}
	t := ClubExportPath + url.PathEscape(kind) + "?subject=" + url.QueryEscape(subject) + "&columns=" + strings.Join(cols, ",")
	if cursor != "" {
		t += "&cursor=" + url.QueryEscape(cursor)
	}
	return t
}
