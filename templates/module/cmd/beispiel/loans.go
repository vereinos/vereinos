package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	beispiel "example.org/vereinos-beispiel"
	"vereinos.org/vereinos/sdk/vosconform"
)

// loansFile is the file of the loans in the data directory.
const loansFile = "loans.json"

// The list of provides.imports in module.json and its fields.
const (
	loansKind     = "loans"
	fieldItemNo   = "item_no"
	fieldItem     = "item"
	fieldBorrower = "borrower"
	fieldLentOn   = "lent_on"
)

// The limits of module.json; TestLoanLimits holds them together.
const (
	maxItemNoLen = 30
	maxItemLen   = 100
)

// itemNoPattern is what an inventory number may look like.
var itemNoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9./-]*$`)

// errForbidden: the importing account lacks the right of the list.
var errForbidden = errors.New("the right of the list is missing")

// loan is one entry. The module knows the member only by its pseudonym,
// never by name or number; who imported it is not kept.
type loan struct {
	Item   string `json:"item"`
	Member string `json:"member"`
	LentOn string `json:"lent_on,omitempty"`
}

// loanStore keeps the loans by inventory number, so the key of the map
// makes the unique field unique. One mutex and one file that is replaced
// as a whole are its transaction: a change is there completely or not at
// all. With a database, use a transaction and a unique index instead.
type loanStore struct {
	path string
	list vosconform.ImportList

	mu    sync.Mutex
	loans map[string]loan
}

// openLoans reads the loans in dir; a missing file is an empty list.
func openLoans(dir string) (*loanStore, error) {
	_, list, err := vosconform.ParseImportList(beispiel.Manifest, loansKind)
	if err != nil {
		return nil, err
	}
	s := &loanStore{path: filepath.Join(dir, loansFile), list: list, loans: map[string]loan{}}
	if err := load(s.path, &s.loans); err != nil {
		return nil, err
	}
	return s, nil
}

// Check says what a save of req would do and stores nothing.
func (s *loanStore) Check(req *vosconform.ImportRequest, now time.Time) (vosconform.ImportCheckAnswer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, _, err := s.examineLocked(req, now)
	return a, err
}

// Save stores the new rows of req, all or none. It examines the request
// again under the lock that also covers the change: what was true at the
// check need not be true now. Nothing is stored once ctx is done, because
// the core then no longer waits and may already erase a member of the rows.
func (s *loanStore) Save(ctx context.Context, req *vosconform.ImportRequest, now time.Time) (vosconform.ImportSaveAnswer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := vosconform.ImportSaveAnswer{Contract: vosconform.ImportSave, Kind: req.Kind, Status: vosconform.ImportChanged}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	a, created, err := s.examineLocked(req, now)
	if err != nil {
		return out, err
	}
	if a.State == nil || *a.State != req.State {
		return out, nil
	}
	if len(created) > 0 {
		next := maps.Clone(s.loans)
		maps.Copy(next, created)
		if err := s.commitLocked(ctx, next); err != nil {
			return out, err
		}
	}
	out.Status, out.Created, out.Existing = vosconform.ImportSaved, a.New, len(a.Existing)
	return out, nil
}

// examineLocked is the part Check and Save share: the right, every row,
// and the state, a fingerprint of the rows and of what the store has for
// them. created are the new entries.
func (s *loanStore) examineLocked(req *vosconform.ImportRequest, now time.Time) (a vosconform.ImportCheckAnswer, created map[string]loan, err error) {
	a = vosconform.ImportCheckAnswer{Contract: vosconform.ImportCheck, Kind: req.Kind, Existing: []int{}, Errors: []vosconform.ImportRowError{}}
	if !slices.Contains(req.Rights, s.list.Right) {
		return a, nil, errForbidden
	}
	created = map[string]loan{}
	seen := make(map[string]bool, len(req.Rows))
	hash := sha256.New()
	enc := json.NewEncoder(hash)
	for _, row := range req.Rows {
		no, l, problems := readLoan(req.Columns, row, now)
		if no != "" {
			if seen[no] {
				problems = append(problems, problem{fieldItemNo, text{
					De: "Diese Inventarnummer steht schon in einer früheren Zeile. Bitte jede Nummer nur einmal angeben.",
					En: "This inventory number is already in an earlier row. Please give each number only once.",
				}})
			}
			seen[no] = true
		}
		_, exists := s.loans[no]
		if err := enc.Encode([]any{row.Row, no, l, exists}); err != nil {
			return a, nil, fmt.Errorf("fingerprint: %w", err)
		}
		switch {
		case len(problems) > 0:
			a.Failed++
			for _, p := range problems {
				if len(a.Errors) < vosconform.MaxImportErrors {
					a.Errors = append(a.Errors, vosconform.ImportRowError{Row: row.Row, Column: &p.field, Message: map[string]string{"de": p.message.De, "en": p.message.En}})
				}
			}
		case exists:
			// The entry stays as it is, whatever the other cells say.
			a.Existing = append(a.Existing, row.Row)
		default:
			a.New++
			created[no] = l
		}
	}
	if a.Failed == 0 {
		state := base64.RawURLEncoding.EncodeToString(hash.Sum(nil))
		a.State = &state
	}
	return a, created, nil
}

// problem is one error of a row, in words for the person with the table.
// It never quotes the pseudonym of a member.
type problem struct {
	field   string
	message text
}

// readLoan reads one row; a wrong value is an error of the row.
func readLoan(columns []string, row vosconform.ImportRow, now time.Time) (no string, l loan, problems []problem) {
	cells := make(map[string]string, len(columns))
	for i, c := range row.Cells {
		if c != nil {
			cells[columns[i]] = *c
		}
	}
	no = cells[fieldItemNo]
	l = loan{Item: cells[fieldItem], Member: cells[fieldBorrower], LentOn: cells[fieldLentOn]}
	fail := func(field, de, en string) { problems = append(problems, problem{field, text{De: de, En: en}}) }

	switch {
	case strings.TrimSpace(no) == "":
		fail(fieldItemNo, "Die Inventarnummer fehlt. Bitte in der Tabelle ergänzen.", "The inventory number is missing. Please add it to the table.")
	case utf8.RuneCountInString(no) > maxItemNoLen:
		fail(fieldItemNo, fmt.Sprintf("Die Inventarnummer ist zu lang. Bitte auf %d Zeichen kürzen.", maxItemNoLen),
			fmt.Sprintf("The inventory number is too long. Please shorten it to %d characters.", maxItemNoLen))
	case !itemNoPattern.MatchString(no):
		fail(fieldItemNo, "Die Inventarnummer darf nur Buchstaben ohne Umlaute, Ziffern, Punkt, Schrägstrich und Bindestrich enthalten, keine Leerzeichen, und beginnt mit einem Buchstaben oder einer Ziffer.",
			"The inventory number may only have the letters A to Z, digits, dots, slashes and hyphens, no spaces, and starts with a letter or digit.")
	}
	switch {
	case strings.TrimSpace(l.Item) == "":
		fail(fieldItem, "Der Gegenstand fehlt. Bitte in der Tabelle ergänzen.", "The item is missing. Please add it to the table.")
	case utf8.RuneCountInString(l.Item) > maxItemLen:
		fail(fieldItem, fmt.Sprintf("Der Gegenstand ist zu lang. Bitte auf %d Zeichen kürzen.", maxItemLen),
			fmt.Sprintf("The item is too long. Please shorten it to %d characters.", maxItemLen))
	}
	if l.Member == "" || len(l.Member) > maxSubjectLen {
		fail(fieldBorrower, "Unter „Ausgeliehen an“ fehlt das Mitglied. Bitte in der Tabelle ergänzen.", "The member under “Lent to” is missing. Please add it to the table.")
	}
	if l.LentOn != "" {
		// The latest day it is anywhere on earth: the module does not know
		// the time zone of the club, and today must never count as future.
		latest := now.UTC().Add(14 * time.Hour).Format(time.DateOnly)
		if _, err := time.Parse(time.DateOnly, l.LentOn); err != nil {
			fail(fieldLentOn, "Unter „Ausgeliehen am“ steht kein gültiges Datum. Bitte als Tag.Monat.Jahr angeben.", "“Lent on” is not a valid date. Please give it as day.month.year.")
		} else if l.LentOn > latest {
			fail(fieldLentOn, "Das Datum unter „Ausgeliehen am“ liegt in der Zukunft. Bitte in der Tabelle berichtigen.", "The date under “Lent on” is in the future. Please correct it in the table.")
		}
	}
	return no, l, problems
}

// memberLoan is one loan in the export of its member.
type memberLoan struct {
	ItemNo string  `json:"item_no"`
	Item   string  `json:"item"`
	LentOn *string `json:"lent_on"`
}

// Of returns the loans of member, by inventory number, never nil.
func (s *loanStore) Of(member string) []memberLoan {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []memberLoan{}
	for _, no := range slices.Sorted(maps.Keys(s.loans)) {
		if l := s.loans[no]; l.Member == member {
			m := memberLoan{ItemNo: no, Item: l.Item}
			if l.LentOn != "" {
				m.LentOn = &l.LentOn
			}
			out = append(out, m)
		}
	}
	return out
}

// EraseMember removes every loan of member as a whole; an unknown member
// is no error.
func (s *loanStore) EraseMember(member string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := maps.Clone(s.loans)
	maps.DeleteFunc(next, func(_ string, l loan) bool { return l.Member == member })
	if len(next) == len(s.loans) {
		return nil
	}
	return s.commitLocked(context.Background(), next)
}

// commitLocked saves next and only then takes it over (store.commitLocked).
func (s *loanStore) commitLocked(ctx context.Context, next map[string]loan) error {
	if err := save(ctx, s.path, next); err != nil {
		return err
	}
	s.loans = next
	return nil
}
