package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/importcsv"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/retention"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/session"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/store"
)

// The codes of the import beside those of importcsv: errors of a row,
// then warnings.
const (
	codeUnknownMemberNumber      = "unknown_member_number"
	codeAmbiguousMemberNumber    = "ambiguous_member_number"
	codeAmbiguousDonor           = "ambiguous_donor"
	codeIncompleteAddress        = "incomplete_address"
	codeAddressConflict          = "address_conflict"
	codeDonorBlocked             = "donor_blocked"
	codeMemberObligationExternal = "member_obligation_external"
	codeInFuture                 = "in_future"
	codeTooOld                   = "too_old"

	warnNameIgnored       = "name_ignored"
	warnAddressIgnored    = "address_ignored"
	warnNoAddress         = "no_address"
	warnPossibleDuplicate = "possible_duplicate"
)

// The matches of a donor of a row.
const (
	matchMember   = "member"
	matchExisting = "existing"
	matchNew      = "new"
)

// fieldAddress names the address of a row as a whole.
const fieldAddress = "address"

// maxListedErrors bounds the errors an answer lists; error_count has
// them all.
const maxListedErrors = 100

type lineError struct {
	Line  int    `json:"line"`
	Field string `json:"field"`
	Code  string `json:"code"`
}

type lineWarning struct {
	Line int    `json:"line"`
	Code string `json:"code"`
}

// importLine is a row with its donor: a member (pseudonym, and the donor
// if there is one), an external donor there is (donorID) or a new one
// (external).
type importLine struct {
	row      importcsv.Row
	member   bool
	match    string
	pseudo   string
	donorID  string
	external *store.ExternalDonor
}

// importPlan is a file matched against the register and the donors. It
// holds names and addresses of the file in memory only, for the request.
type importPlan struct {
	lines    []importLine
	errors   []lineError
	warnings []lineWarning
	// members, existing and created count donors: members, external
	// donors found and external donors to create.
	members, existing, created int
	// newMembers are the pseudonyms without a donor yet.
	newMembers                      []string
	unansweredCons, unansweredOblig int
}

func hasError(r importcsv.Row, fields ...string) bool {
	for _, e := range r.Errors {
		for _, f := range fields {
			if e.Field == f {
				return true
			}
		}
	}
	return false
}

// sameAddress compares as store does: no country is DE.
func sameAddress(a, b *store.Address) bool {
	if a == nil || b == nil {
		return a == b
	}
	country := func(a *store.Address) string {
		if a.Country == nil {
			return "DE"
		}
		return *a.Country
	}
	return a.Street == b.Street && a.Postcode == b.Postcode && a.City == b.City && country(a) == country(b)
}

// plan matches rows: the register once per call (members), the key and
// the donors (external donors), the donations there are (duplicates) and
// the rules of POST /api/donations. Errors of rows go into the plan; an
// error returned is one of the core, the key or the database.
func (s *server) plan(ctx context.Context, rows []importcsv.Row) (*importPlan, error) {
	hasMembers, hasExternals := false, false
	from := time.Time{}
	for _, r := range rows {
		if r.MemberNumber != "" || hasError(r, importcsv.FieldMemberNumber) {
			hasMembers = true
		} else {
			hasExternals = true
		}
		if !r.ReceivedOn.IsZero() && (from.IsZero() || r.ReceivedOn.Before(from)) {
			from = r.ReceivedOn
		}
	}
	byNumber := map[string][]string{}
	if hasMembers {
		if s.Directory == nil {
			return nil, errCoreUnavailable
		}
		cctx, cancel := context.WithTimeout(ctx, coreCheckLimit)
		list, err := s.Directory.Members(cctx)
		cancel()
		if err != nil {
			return nil, errCoreUnavailable
		}
		for _, m := range list {
			if m.MemberNumber != nil {
				byNumber[*m.MemberNumber] = append(byNumber[*m.MemberNumber], m.Member)
			}
		}
	}
	if hasExternals {
		if err := s.Store.CheckKey(); err != nil {
			return nil, err
		}
	}
	state, err := s.Store.ImportState(ctx, from)
	if err != nil {
		return nil, err
	}
	today := s.Store.Today()
	p := &importPlan{lines: make([]importLine, 0, len(rows))}
	found := map[string][]string{}
	groups := map[string]*store.Address{}
	members, existing := map[string]bool{}, map[string]bool{}
	seen := map[string]bool{}
	for _, r := range rows {
		l := importLine{row: r}
		fail := func(field, code string) {
			p.errors = append(p.errors, lineError{Line: r.Line, Field: field, Code: code})
		}
		warn := func(code string) { p.warnings = append(p.warnings, lineWarning{Line: r.Line, Code: code}) }
		for _, e := range r.Errors {
			fail(e.Field, e.Code)
		}
		// key names the donor within the file, for the duplicate hint.
		var key string
		if r.MemberNumber != "" || hasError(r, importcsv.FieldMemberNumber) {
			l.member = true
			if r.Name != "" || r.HasAddress() {
				warn(warnNameIgnored)
			}
			if r.MemberObligation == nil {
				p.unansweredOblig++
			}
			if r.MemberNumber != "" {
				switch ps := byNumber[r.MemberNumber]; len(ps) {
				case 0:
					fail(importcsv.FieldMemberNumber, codeUnknownMemberNumber)
				case 1:
					l.match, l.pseudo, l.donorID = matchMember, ps[0], state.MemberDonors[ps[0]]
					key = "m:" + l.pseudo
					if l.donorID != "" && state.Blocked[l.donorID] {
						fail(importcsv.FieldMemberNumber, codeDonorBlocked)
					}
					if !members[l.pseudo] {
						members[l.pseudo] = true
						if l.donorID == "" {
							p.newMembers = append(p.newMembers, l.pseudo)
						}
					}
				default:
					fail(importcsv.FieldMemberNumber, codeAmbiguousMemberNumber)
				}
			}
		} else {
			if r.MemberObligation != nil {
				fail(importcsv.FieldMemberObligation, codeMemberObligationExternal)
			}
			if r.Name == "" && !hasError(r, importcsv.FieldName) {
				fail(importcsv.FieldName, importcsv.CodeRequired)
			}
			var addr *store.Address
			addrOK := !hasError(r, importcsv.FieldStreet, importcsv.FieldPostcode, importcsv.FieldCity, importcsv.FieldCountry)
			if addrOK && r.HasAddress() {
				if r.Street == "" || r.Postcode == "" || r.City == "" {
					fail(fieldAddress, codeIncompleteAddress)
					addrOK = false
				} else {
					addr = &store.Address{Street: r.Street, Postcode: r.Postcode, City: r.City}
					if r.Country != "" {
						c := r.Country
						addr.Country = &c
					}
				}
			}
			if r.Name != "" && addrOK {
				g := store.NormalizeMatch(r.Name, r.Postcode)
				hits, ok := found[g]
				if !ok {
					if hits, err = s.Store.FindExternalDonors(ctx, r.Name, r.Postcode); err != nil {
						return nil, err
					}
					found[g] = hits
				}
				switch len(hits) {
				case 0:
					l.match, key = matchNew, "g:"+g
					l.external = &store.ExternalDonor{Name: r.Name, Address: addr, Group: g}
					if first, ok := groups[g]; !ok {
						groups[g] = addr
						p.created++
						if addr == nil {
							warn(warnNoAddress)
						}
					} else if !sameAddress(first, addr) {
						fail(fieldAddress, codeAddressConflict)
					}
				case 1:
					l.match, l.donorID, key = matchExisting, hits[0], "d:"+hits[0]
					if addr != nil {
						// Not compared: that would open the stored address.
						warn(warnAddressIgnored)
					}
					if state.Blocked[l.donorID] {
						fail(importcsv.FieldName, codeDonorBlocked)
					}
					if !existing[l.donorID] {
						existing[l.donorID] = true
						p.existing++
					}
				default:
					fail(importcsv.FieldName, codeAmbiguousDonor)
				}
			}
		}
		if r.Consideration == nil {
			p.unansweredCons++
		}
		dateOK := !r.ReceivedOn.IsZero()
		switch {
		case !dateOK:
		case r.ReceivedOn.After(today):
			fail(importcsv.FieldDate, codeInFuture)
			dateOK = false
		case r.ReceivedOn.Year() < today.Year()-retention.DonationYears:
			fail(importcsv.FieldDate, codeTooOld)
			dateOK = false
		}
		amountOK := r.AmountCents > 0
		if r.AmountCents > store.MaxAmountCents {
			fail(importcsv.FieldAmount, importcsv.CodeInvalidAmount)
			amountOK = false
		}
		if key != "" && dateOK && amountOK {
			day := r.ReceivedOn.Format(time.DateOnly)
			k := key + "|" + day + "|" + strconv.FormatInt(r.AmountCents, 10)
			dup := seen[k] || (l.donorID != "" && state.Donated[store.DonationKey{DonorID: l.donorID, ReceivedOn: day, AmountCents: r.AmountCents}])
			seen[k] = true
			if dup {
				warn(warnPossibleDuplicate)
			}
		}
		p.lines = append(p.lines, l)
	}
	p.members = len(members)
	return p, nil
}

// listed is errs bounded to maxListedErrors.
func listed(errs []lineError) []lineError {
	if errs == nil {
		return []lineError{}
	}
	return errs[:min(len(errs), maxListedErrors)]
}

// fileError answers a *importcsv.FileError: 422 with its code and line.
func fileError(w http.ResponseWriter, fe *importcsv.FileError) {
	writeJSON(w, http.StatusUnprocessableEntity, struct {
		Error string `json:"error"`
		Code  string `json:"code"`
		Line  int    `json:"line,omitempty"`
	}{"invalid_file", fe.Code, fe.Line})
}

// importInvalid answers 422 import_invalid with the errors of the rows.
func importInvalid(w http.ResponseWriter, errs []lineError) {
	writeJSON(w, http.StatusUnprocessableEntity, struct {
		Error      string      `json:"error"`
		Errors     []lineError `json:"errors"`
		ErrorCount int         `json:"error_count"`
	}{"import_invalid", listed(errs), len(errs)})
}

// readImport decodes the file of a request and plans it; on false the
// answer is written.
func (s *server) readImport(w http.ResponseWriter, r *http.Request, file []byte) (*importPlan, bool) {
	rows, err := importcsv.Parse(file)
	var fe *importcsv.FileError
	if errors.As(err, &fe) {
		fileError(w, fe)
		return nil, false
	}
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	p, err := s.plan(r.Context(), rows)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	return p, true
}

type previewItem struct {
	Line        int     `json:"line"`
	DonorKind   string  `json:"donor_kind"`
	DonorMatch  *string `json:"donor_match"`
	DonorID     *string `json:"donor_id"`
	ReceivedOn  *string `json:"received_on"`
	AmountCents *int64  `json:"amount_cents"`
	Method      *string `json:"method"`
}

type unanswered struct {
	Consideration    int `json:"consideration"`
	MemberObligation int `json:"member_obligation"`
}

type preview struct {
	Digest            string        `json:"digest"`
	Rows              int           `json:"rows"`
	Members           int           `json:"members"`
	ExistingExternals int           `json:"existing_externals"`
	NewExternals      int           `json:"new_externals"`
	Unanswered        unanswered    `json:"unanswered"`
	Items             []previewItem `json:"items"`
	Errors            []lineError   `json:"errors"`
	ErrorCount        int           `json:"error_count"`
	Warnings          []lineWarning `json:"warnings"`
}

// previewImport is POST /api/imports/preview: the file matched, without
// names or addresses, and nothing written.
func (s *server) previewImport(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	var in struct {
		File *[]byte `json:"file"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.File == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	p, ok := s.readImport(w, r, *in.File)
	if !ok {
		return
	}
	out := preview{Digest: importcsv.Digest(*in.File), Rows: len(p.lines), Members: p.members, ExistingExternals: p.existing,
		NewExternals: p.created, Unanswered: unanswered{p.unansweredCons, p.unansweredOblig},
		Items: make([]previewItem, 0, len(p.lines)), Errors: listed(p.errors), ErrorCount: len(p.errors), Warnings: p.warnings}
	if out.Warnings == nil {
		out.Warnings = []lineWarning{}
	}
	opt := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	for _, l := range p.lines {
		it := previewItem{Line: l.row.Line, DonorKind: store.DonorExternal, DonorMatch: opt(l.match), DonorID: opt(l.donorID),
			Method: opt(l.row.Method)}
		if l.member {
			it.DonorKind = store.DonorMember
		}
		if !l.row.ReceivedOn.IsZero() {
			it.ReceivedOn = opt(l.row.ReceivedOn.Format(time.DateOnly))
		}
		if l.row.AmountCents > 0 {
			a := l.row.AmountCents
			it.AmountCents = &a
		}
		out.Items = append(out.Items, it)
	}
	writeJSON(w, http.StatusOK, out)
}

// importAnswers are the answers of Prüfpunkt R11 for every row without
// its own.
type importAnswers struct {
	Consideration    *bool `json:"consideration"`
	MemberObligation *bool `json:"member_obligation"`
}

// rowErrorCodes maps the errors of store.RowError to the codes of a row.
var rowErrorCodes = []struct {
	err  error
	code string
}{
	{store.ErrQuestionUnanswered, "question_unanswered"},
	{store.ErrNotFound, "not_found"},
	{store.ErrDonorBlocked, codeDonorBlocked},
	{store.ErrAddressConflict, codeAddressConflict},
	{store.ErrInvalid, importcsv.CodeInvalid},
}

// importDonations is POST /api/imports: the file planned afresh and
// saved all or nothing, once per file.
func (s *server) importDonations(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		File    *[]byte        `json:"file"`
		Digest  string         `json:"digest"`
		Answers *importAnswers `json:"answers"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.File == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	digest := importcsv.Digest(*in.File)
	if in.Digest != digest {
		apiError(w, http.StatusConflict, "preview_stale")
		return
	}
	if err := s.Store.FindImport(r.Context(), digest); err != nil {
		s.importFail(w, r, nil, err)
		return
	}
	p, ok := s.readImport(w, r, *in.File)
	if !ok {
		return
	}
	if len(p.errors) > 0 {
		importInvalid(w, p.errors)
		return
	}
	answers := importAnswers{}
	if in.Answers != nil {
		answers = *in.Answers
	}
	if (p.unansweredCons > 0 && answers.Consideration == nil) || (p.unansweredOblig > 0 && answers.MemberObligation == nil) {
		apiError(w, http.StatusBadRequest, "question_unanswered")
		return
	}
	rows := make([]store.NewDonation, len(p.lines))
	for i, l := range p.lines {
		d := store.NewDonation{ReceivedOn: l.row.ReceivedOn, AmountCents: l.row.AmountCents, Method: l.row.Method,
			Consideration: l.row.Consideration}
		if d.Consideration == nil {
			d.Consideration = answers.Consideration
		}
		if l.row.Earmark != "" {
			e := l.row.Earmark
			d.Earmark = &e
		}
		switch {
		case l.member:
			d.Donor.Member = l.pseudo
			if d.MemberObligation = l.row.MemberObligation; d.MemberObligation == nil {
				d.MemberObligation = answers.MemberObligation
			}
		case l.donorID != "":
			d.Donor.ID = l.donorID
		default:
			d.Donor.External = l.external
		}
		rows[i] = d
	}
	res, err := s.Store.ImportDonations(r.Context(), store.Import{FileSHA256: digest}, rows, sess.Sub)
	if err != nil {
		s.importFail(w, r, p, err)
		return
	}
	s.recheckMembers(r.Context(), p.newMembers)
	writeJSON(w, http.StatusCreated, struct {
		ImportID      string `json:"import_id"`
		Donations     int    `json:"donations"`
		DonorsCreated int    `json:"donors_created"`
	}{res.ID, res.Donations, res.DonorsCreated})
}

// importFail answers an error of FindImport or ImportDonations: the
// import of the same file, an error of a row on its line, or as fail.
func (s *server) importFail(w http.ResponseWriter, r *http.Request, p *importPlan, err error) {
	var already *store.AlreadyImportedError
	if errors.As(err, &already) {
		writeJSON(w, http.StatusConflict, struct {
			Error     string `json:"error"`
			ImportID  string `json:"import_id"`
			CreatedAt string `json:"created_at"`
		}{"already_imported", already.ID, already.CreatedAt})
		return
	}
	var re *store.RowError
	if p != nil && errors.As(err, &re) && re.Index >= 0 && re.Index < len(p.lines) {
		code := importcsv.CodeInvalid
		for _, c := range rowErrorCodes {
			if errors.Is(re.Err, c.err) {
				code = c.code
				break
			}
		}
		importInvalid(w, []lineError{{Line: p.lines[re.Index].row.Line, Field: re.Field, Code: code}})
		return
	}
	s.fail(w, r, err)
}

// recheckMembers asks the register again for the members the import
// created a donor for: one erased between the check and the entry is
// erased here (blocked, as its donations are kept). Only a clear "not a
// member" counts.
func (s *server) recheckMembers(ctx context.Context, members []string) {
	if s.Directory == nil {
		return
	}
	for _, m := range members {
		if !s.erasedMeanwhile(ctx, m) {
			continue
		}
		if _, err := s.Store.EraseMember(ctx, m); err != nil {
			s.log.ErrorContext(ctx, "spenden: erasing a member after the import failed", "err", err)
		}
	}
}
