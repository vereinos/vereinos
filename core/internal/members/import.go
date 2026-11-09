package members

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"codeberg.org/oerm/vereinos/core/internal/audit"
)

// Field error codes only an import returns.
const (
	// CodeRetentionExpired: the retention period after leaving has run
	// out, so the register must not hold the person any more.
	CodeRetentionExpired = "retention_expired"
	// CodeDuplicateInFile: the same person (ImportKey) is in the import
	// twice.
	CodeDuplicateInFile = "duplicate_in_file"
)

// DetailSource is the detail of member.create that tells where a member
// came from; SourceImport is its value for Import.
const (
	DetailSource = "source"
	SourceImport = "import"
)

// ImportMember is one member of an import. Dates are YYYY-MM-DD; LeftOn
// is "" while the member has not left.
type ImportMember struct {
	GivenName  string
	FamilyName string
	JoinedOn   string
	LeftOn     string
}

// ImportSummary returns the audit entry Import records after the
// members, in the same transaction, with the numbers it created and
// skipped.
type ImportSummary func(created, skipped int) audit.Entry

// CheckImport validates im with the rules of Create and Leave and, for a
// member that left, the retention period: one whose period has run out
// would be erased by the next purge and must not be created. It returns
// im with trimmed names and the codes per field, nil if it is valid.
func (s *Service) CheckImport(im ImportMember) (ImportMember, map[string]string) {
	fields := map[string]string{}
	im.GivenName = checkName(fields, "given_name", im.GivenName)
	im.FamilyName = checkName(fields, "family_name", im.FamilyName)
	checkDate(fields, "joined_on", im.JoinedOn)
	if im.LeftOn != "" {
		switch left, err := time.Parse(time.DateOnly, im.LeftOn); {
		case err != nil || left.Format(time.DateOnly) != im.LeftOn:
			fields["left_on"] = CodeInvalidDate
		case fields["joined_on"] == "" && im.LeftOn < im.JoinedOn:
			fields["left_on"] = CodeBeforeJoined
		case left.Year()+s.retention < s.now().Year():
			fields["left_on"] = CodeRetentionExpired
		}
	}
	if len(fields) == 0 {
		return im, nil
	}
	return im, fields
}

// ImportKey is what makes two members the same person for an import:
// given and family name with case folded and white space collapsed, and
// the joining date.
func ImportKey(givenName, familyName, joinedOn string) string {
	return foldName(givenName) + "\x00" + foldName(familyName) + "\x00" + joinedOn
}

// foldName collapses white space to single spaces and maps every rune to
// the smallest rune of its Unicode simple case folding orbit, so "MÜLLER"
// and "müller" fold alike.
func foldName(v string) string {
	var b strings.Builder
	for i, word := range strings.Fields(v) {
		if i > 0 {
			b.WriteByte(' ')
		}
		for _, r := range word {
			b.WriteRune(foldRune(r))
		}
	}
	return b.String()
}

func foldRune(r rune) rune {
	least := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		least = min(least, f)
	}
	return least
}

// ImportKeys returns the ImportKey of every member in the register.
func (s *Service) ImportKeys(ctx context.Context) (map[string]bool, error) {
	keys, err := importKeys(ctx, s.st.DB())
	if err != nil {
		return nil, fmt.Errorf("members: import keys: %w", err)
	}
	return keys, nil
}

// NamesIn returns the given and family names of all members, also of
// those who left, that occur in one of texts without regard to case
// (Unicode simple folding), each once. The list of all names lives only
// in memory; what it returns is no more than the texts hold. It never
// returns nil.
func (s *Service) NamesIn(ctx context.Context, texts []string) ([]string, error) {
	out := []string{}
	folded := make([]string, 0, len(texts))
	for _, t := range texts {
		if t = strings.Map(foldRune, t); t != "" {
			folded = append(folded, t)
		}
	}
	if len(folded) == 0 {
		return out, nil
	}
	rows, err := s.st.DB().QueryContext(ctx, `SELECT given_name, family_name FROM members`)
	if err != nil {
		return nil, fmt.Errorf("members: names: %w", err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var given, family string
		if err := rows.Scan(&given, &family); err != nil {
			return nil, fmt.Errorf("members: names: %w", err)
		}
		for _, name := range []string{given, family} {
			name = strings.TrimSpace(name)
			key := strings.Map(foldRune, name)
			if name == "" || seen[key] {
				continue
			}
			if slices.ContainsFunc(folded, func(t string) bool { return strings.Contains(t, key) }) {
				seen[key] = true
				out = append(out, name)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("members: names: %w", err)
	}
	return out, nil
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func importKeys(ctx context.Context, q querier) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT given_name, family_name, joined_on FROM members`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := map[string]bool{}
	for rows.Next() {
		var given, family, joined string
		if err := rows.Scan(&given, &family, &joined); err != nil {
			return nil, err
		}
		keys[ImportKey(given, family, joined)] = true
	}
	return keys, rows.Err()
}

// Import creates the members of ms that are not yet in the register, all
// or none: one transaction checks every member again with CheckImport,
// refuses two with the same ImportKey (CodeDuplicateInFile), skips those
// the register already has, inserts the others with their leaving date
// and records member.create with the detail source=import for each.
// summary, if not nil, gives the entry recorded last. Any error rolls
// everything back. A ValidationError names the fields as
// "<index>.<field>", never a value.
func (s *Service) Import(ctx context.Context, by audit.Actor, ms []ImportMember, summary ImportSummary) (created, skipped int, err error) {
	if err := checkActor(by); err != nil {
		return 0, 0, err
	}
	fields := map[string]string{}
	clean := make([]ImportMember, len(ms))
	seen := make(map[string]bool, len(ms))
	for i, m := range ms {
		var codes map[string]string
		clean[i], codes = s.CheckImport(m)
		for f, code := range codes {
			fields[fmt.Sprintf("%d.%s", i, f)] = code
		}
		key := ImportKey(clean[i].GivenName, clean[i].FamilyName, clean[i].JoinedOn)
		if seen[key] {
			fields[fmt.Sprintf("%d.member", i)] = CodeDuplicateInFile
		}
		seen[key] = true
	}
	if len(fields) > 0 {
		return 0, 0, &ValidationError{Fields: fields}
	}
	ts := s.timestamp()
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		created, skipped = 0, 0
		existing, err := importKeys(ctx, tx)
		if err != nil {
			return err
		}
		for _, m := range clean {
			if existing[ImportKey(m.GivenName, m.FamilyName, m.JoinedOn)] {
				skipped++
				continue
			}
			id := newID()
			var left any
			if m.LeftOn != "" {
				left = m.LeftOn
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				id, m.GivenName, m.FamilyName, m.JoinedOn, left, ts, ts); err != nil {
				return err
			}
			if err := s.record(ctx, tx, by, ActionCreate, id, map[string]string{DetailSource: SourceImport}); err != nil {
				return err
			}
			created++
		}
		if summary == nil {
			return nil
		}
		_, err = s.log.AppendTx(ctx, tx, summary(created, skipped))
		return err
	})
	if err != nil {
		return 0, 0, fmt.Errorf("members: import: %w", err)
	}
	return created, skipped, nil
}
