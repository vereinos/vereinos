package dataexport

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/records"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// fileID is the pattern of a file id of vos-export.v1; checked again here
// because the id becomes part of a ZIP entry.
var fileID = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,63}$`)

// auditPage is how many audit entries one query reads.
const auditPage = 500

// CoreData is what the core stores about a person, without the audit log.
type CoreData struct {
	Member  *Member
	Account *Account
	Roles   []Role
}

// Member holds every column of the member.
type Member struct {
	ID         string `json:"id"`
	GivenName  string `json:"given_name"`
	FamilyName string `json:"family_name"`
	JoinedOn   string `json:"joined_on"`
	LeftOn     string `json:"left_on,omitempty"`
	// The optional fields (docs/mitglieder.md) are left out without a
	// value; a field the club turned off has none.
	MemberNumber string    `json:"member_number,omitempty"`
	Email        string    `json:"email,omitempty"`
	Phone        string    `json:"phone,omitempty"`
	Street       string    `json:"street,omitempty"`
	PostalCode   string    `json:"postal_code,omitempty"`
	City         string    `json:"city,omitempty"`
	Country      string    `json:"country,omitempty"`
	BirthDate    string    `json:"birth_date,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Account is the account without secrets.
type Account struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	// Language is the language the holder chose, left out while there is
	// none.
	Language  string    `json:"language,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	// Kind is "regular" or "guest" (docs/datenschutz/gaeste.md).
	Kind string `json:"kind"`
	// DisabledAt is set while the account is locked.
	DisabledAt *time.Time `json:"disabled_at,omitempty"`
	// DisabledReason member_left means "the member left" for a regular
	// account and "guest without host" for a guest.
	DisabledReason string          `json:"disabled_reason,omitempty"`
	MemberErased   bool            `json:"member_erased"`
	Passkeys       []Passkey       `json:"passkeys"`
	TOTP           bool            `json:"totp"`
	ExternalLogins []ExternalLogin `json:"external_logins"`
	Sessions       []Session       `json:"sessions"`
}

// Session is a valid sign-in session without its token.
type Session struct {
	// DeviceName is the coarse label of the device, "" when unknown.
	DeviceName string `json:"device_name,omitempty"`
	// Remember marks a session that stays signed in on the device.
	Remember   bool      `json:"remember"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
}

// Passkey is a passkey without key material.
type Passkey struct {
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

// ExternalLogin is a link with a provider, without the subject there.
type ExternalLogin struct {
	Provider   string     `json:"provider"`
	Name       string     `json:"name,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

// Role is a role of the account with where it comes from: "direct" or
// "group:<id>" for a role through a group of the member.
type Role struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Origins []string `json:"origins,omitempty"`
}

// auditEntry is an audit entry as the person gets it: without target ID
// and details (they may name others) and with the actor only if it is the
// person.
type auditEntry struct {
	At         time.Time `json:"at"`
	Action     string    `json:"action"`
	TargetType string    `json:"target_type,omitempty"`
	ActorType  string    `json:"actor_type"`
	ActorID    string    `json:"actor_id"`
}

// otherActor stands for every actor that is not the person.
const otherActor = "other"

// personJSON is core/person.json.
type personJSON struct {
	Member  *Member      `json:"member"`
	Account *Account     `json:"account"`
	Roles   []Role       `json:"roles"`
	Audit   []auditEntry `json:"audit"`
}

// fileResult is one file of a module export.
type fileResult struct {
	ID     string
	Name   string
	Size   int64
	Status string // PartOK, PartTooLarge or PartFilesIncomplete
	Path   string // entry in the ZIP when included
}

// modulePart is what the report knows about one part of a module: the
// data of the account, or of the member (Kind modcall.SubjectMember).
type modulePart struct {
	Module  Module
	Kind    string
	Status  string
	Error   string
	Records *records.Doc
	Files   []fileResult
	// ExportPath and RecordsPath are the entries in the ZIP, "" if missing.
	ExportPath, RecordsPath string
}

type exportDoc struct {
	Module      string `json:"module"`
	SubjectKind string `json:"subject_kind"`
	Files       []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Size   int64  `json:"size"`
		SHA256 string `json:"sha256"`
	} `json:"files"`
}

// build writes the ZIP of j and returns its path and the parts.
func (m *Manager) build(ctx context.Context, j *job, progress func(done, total int)) (string, []Part, error) {
	if err := m.ensureDir(); err != nil {
		return "", nil, err
	}
	tmp := filepath.Join(m.opts.Dir, j.id+".tmp")
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", nil, fmt.Errorf("dataexport: create ZIP: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			_ = os.Remove(tmp)
		}
	}()
	created := m.now().UTC()
	z := newZipper(f, created, m.maxTotal)

	club, err := m.opts.Club(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("dataexport: club: %w", err)
	}
	person, member, err := m.corePerson(ctx, j.person)
	if err != nil {
		return "", nil, err
	}
	if err := z.add("core/person.json", person); err != nil {
		return "", nil, err
	}
	if err := z.add("core/records.json", coreRecordsJSON); err != nil {
		return "", nil, err
	}
	sections, err := m.collectSections(ctx, z, j.person)
	if err != nil {
		return "", nil, err
	}
	calls, err := m.moduleCalls(ctx, j.person)
	if err != nil {
		return "", nil, err
	}
	total := 1 + len(calls)
	progress(1, total)

	// The deadline of the job ends the module calls only; a deleted job or a
	// stopping core still ends the whole build below.
	mctx, cancel := context.WithTimeout(ctx, m.jobTimeout)
	defer cancel()
	parts := make([]modulePart, 0, len(calls))
	for i, c := range calls {
		mp, err := m.collectModule(mctx, z, c.mod, c.kind, c.id)
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, mp)
		progress(2+i, total)
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}

	rep := reportData{Club: club, Person: j.person.DisplayName, Created: created, NoAccount: j.person.AccountID == "", Core: records.WithMemberFields(recordsOf(baseRecords), records.MemberFields(member.fields())),
		CoreStatus: worst(sections), Sections: sections, Modules: parts}
	for _, lang := range []string{"de", "en"} {
		var buf bytes.Buffer
		if err := renderReport(&buf, lang, rep); err != nil {
			return "", nil, err
		}
		if err := z.add(reportName[lang], buf.Bytes()); err != nil {
			return "", nil, err
		}
	}
	out := []Part{{Status: worst(sections)}}
	for _, mp := range parts {
		p := Part{Module: mp.Module.ID, Status: mp.Status, Error: mp.Error}
		if mp.Kind == modcall.SubjectMember {
			p.SubjectKind = mp.Kind
		}
		out = append(out, p)
	}
	man, err := manifestJSON(created, j.person.AccountID == "", out, sections, parts, z.entries)
	if err != nil {
		return "", nil, err
	}
	if err := z.addUncounted("manifest.json", man); err != nil {
		return "", nil, err
	}
	if err := z.close(); err != nil {
		return "", nil, err
	}
	if err := f.Sync(); err != nil {
		return "", nil, fmt.Errorf("dataexport: write ZIP: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", nil, fmt.Errorf("dataexport: write ZIP: %w", err)
	}
	final := filepath.Join(m.opts.Dir, j.id+".zip")
	if err := os.Rename(tmp, final); err != nil {
		return "", nil, fmt.Errorf("dataexport: write ZIP: %w", err)
	}
	ok = true
	return final, out, nil
}

var reportName = map[string]string{"de": "bericht.html", "en": "report.html"}

// moduleCall is one part of a module to ask: for the account or for the
// member of the person, id being the ID of that account or member.
type moduleCall struct {
	mod      Module
	kind, id string
}

// moduleCalls returns the parts of modules to ask about p, by module: every
// installed module about its account, and every installed module that may
// know members without an account (Options.MemberModules) about its member.
func (m *Manager) moduleCalls(ctx context.Context, p Person) ([]moduleCall, error) {
	if p.AccountID == "" && p.MemberID == "" {
		return nil, nil
	}
	mods, err := m.opts.Modules(ctx)
	if err != nil {
		return nil, fmt.Errorf("dataexport: modules: %w", err)
	}
	slices.SortFunc(mods, func(a, b Module) int { return strings.Compare(a.ID, b.ID) })
	var member []string
	if p.MemberID != "" {
		if member, err = m.opts.MemberModules(ctx); err != nil {
			return nil, fmt.Errorf("dataexport: member modules: %w", err)
		}
	}
	var out []moduleCall
	for _, mod := range mods {
		if p.AccountID != "" {
			out = append(out, moduleCall{mod: mod, kind: modcall.SubjectAccount, id: p.AccountID})
		}
		if slices.Contains(member, mod.ID) {
			out = append(out, moduleCall{mod: mod, kind: modcall.SubjectMember, id: p.MemberID})
		}
	}
	return out, nil
}

// corePerson returns core/person.json of p and the member in it, nil
// without one.
func (m *Manager) corePerson(ctx context.Context, p Person) ([]byte, *Member, error) {
	data, err := m.opts.Directory.CoreData(ctx, p)
	if err != nil {
		return nil, nil, fmt.Errorf("dataexport: core data: %w", err)
	}
	entries, err := m.auditOf(ctx, p)
	if err != nil {
		return nil, nil, err
	}
	doc := personJSON{Member: data.Member, Account: data.Account, Roles: data.Roles, Audit: entries}
	if doc.Roles == nil {
		doc.Roles = []Role{}
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	return b, data.Member, err
}

// fields returns the names of the optional fields of m with a value; none
// for a nil m.
func (m *Member) fields() []string {
	if m == nil {
		return nil
	}
	var out []string
	for name, v := range map[string]string{"member_number": m.MemberNumber, "email": m.Email, "phone": m.Phone, "street": m.Street,
		"postal_code": m.PostalCode, "city": m.City, "country": m.Country, "birth_date": m.BirthDate} {
		if v != "" {
			out = append(out, name)
		}
	}
	return out
}

// auditOf returns every audit entry in which account or member of p is
// actor or target, newest first, once each.
func (m *Manager) auditOf(ctx context.Context, p Person) ([]auditEntry, error) {
	self := map[string]bool{}
	var recs []audit.Record
	seen := map[int64]bool{}
	for _, id := range []string{p.AccountID, p.MemberID} {
		if id == "" {
			continue
		}
		self[id] = true
		var before int64
		for {
			page, err := m.opts.Audit.ListBySubject(ctx, id, before, auditPage)
			if err != nil {
				return nil, fmt.Errorf("dataexport: audit log: %w", err)
			}
			for _, r := range page {
				if !seen[r.Seq] {
					seen[r.Seq] = true
					recs = append(recs, r)
				}
			}
			if len(page) < auditPage {
				break
			}
			before = page[len(page)-1].Seq
		}
	}
	slices.SortFunc(recs, func(a, b audit.Record) int { return int(b.Seq - a.Seq) })
	out := make([]auditEntry, 0, len(recs))
	for _, r := range recs {
		actor := otherActor
		if self[r.Actor.ID] {
			actor = r.Actor.ID
		}
		out = append(out, auditEntry{At: r.At.UTC(), Action: r.Action, TargetType: r.Target.Type, ActorType: r.Actor.Type, ActorID: actor})
	}
	return out, nil
}

// collectModule asks one module for the export of the account or the
// member id (kind) and adds what it answers to z, below modules/<id>/ for
// an account and modules/<id>/member/ for a member, within the module's
// deadline. Only a failure of z itself is an error; every failure of the
// module ends up in the part.
func (m *Manager) collectModule(ctx context.Context, z *zipper, mod Module, kind, id string) (modulePart, error) {
	mp := modulePart{Module: mod, Kind: kind}
	if !manifest.ValidID(mod.ID) {
		mp.Status = PartInvalid
		return mp, nil
	}
	if mod.Upstream == "" || ctx.Err() != nil {
		mp.Status = PartUnreachable
		return mp, nil
	}
	ctx, cancel := context.WithTimeout(ctx, m.moduleTimeout)
	defer cancel()
	subject, prefix := "", "modules/"+mod.ID+"/"
	if kind == modcall.SubjectMember {
		subject, prefix = m.opts.Subjects.MemberPseudonym(mod.ID, id), prefix+"member/"
	} else {
		subject = m.opts.Subjects.Subject(mod.ID, id)
	}
	call := func(target string, max int64) (*modcall.Response, error) {
		return m.opts.Caller.Do(ctx, modcall.Request{Module: mod.ID, Upstream: mod.Upstream, Method: http.MethodGet, Target: target, MaxBody: max})
	}

	res, err := call(modcall.ExportTarget(subject, kind), modcall.MaxExportBody)
	var export []byte
	var doc exportDoc
	switch {
	case errors.Is(err, modcall.ErrTooLarge):
		mp.Status = PartTooLarge
	case err != nil:
		mp.Status = PartUnreachable
		m.log.WarnContext(ctx, "dataexport: module not reachable", "module", mod.ID, "err", err)
		return mp, nil
	default:
		mp.Status, mp.Error = classify(mod.ID, res, vosconform.Export, &doc)
		if mp.Status == PartOK && !modcall.KindReported(kind, doc.SubjectKind) {
			// A module that took the pseudonym for the subject of an account
			// would answer with nothing, as if it knew nothing.
			mp.Status, mp.Error = PartError, ErrSubjectKind
		}
		if mp.Status == PartOK {
			export = res.Body
		}
	}

	// The record of processing activities, also when the export failed.
	var recordsBody []byte
	if res, err := call(modcall.RecordsPath, modcall.MaxRecordsBody); err == nil {
		// The report shows the fields of v1 and, for an answer in v2, its
		// categories of recipients and transfers; records.json keeps all.
		contract, err := vosconform.RecordsContract(res.Body)
		if err != nil {
			contract = vosconform.Records
		}
		var rd records.Doc
		if st, _ := classify(mod.ID, res, contract, &rd); st == PartOK {
			mp.Records, recordsBody = &rd, res.Body
		}
	}

	if export != nil {
		if !z.fits(int64(len(export)) + int64(len(recordsBody))) {
			mp.Status = PartTooLarge
			return mp, nil
		}
		mp.ExportPath = prefix + "export.json"
		if err := z.add(mp.ExportPath, export); err != nil {
			return mp, err
		}
	}
	if recordsBody != nil && z.fits(int64(len(recordsBody))) {
		mp.RecordsPath = prefix + "records.json"
		if err := z.add(mp.RecordsPath, recordsBody); err != nil {
			return mp, err
		}
	}
	if export == nil {
		return mp, nil
	}

	var used int64
	seen := map[string]bool{}
	tooLarge, incomplete, gone := false, false, false
	for _, f := range doc.Files {
		fr := fileResult{ID: f.ID, Name: f.Name, Size: f.Size}
		switch {
		case !fileID.MatchString(f.ID) || seen[strings.ToLower(f.ID)]:
			fr.Status = PartFilesIncomplete
		case f.Size > m.maxFile || used+f.Size > m.maxModuleFiles || !z.fits(f.Size):
			fr.Status = PartTooLarge
		case gone:
			// One file did not come: the module is not asked for the rest.
			fr.Status = PartFilesIncomplete
		default:
			fr.Status, gone = m.fetchFile(ctx, z, call, prefix+"files/"+f.ID, modcall.ExportFileTarget(f.ID, subject, kind), f.Size, f.SHA256)
			if fr.Status == PartOK {
				fr.Path = prefix + "files/" + f.ID
				used += f.Size
			}
		}
		if fr.Status == "" {
			return mp, errors.New("dataexport: writing a file failed")
		}
		seen[strings.ToLower(f.ID)] = true
		tooLarge = tooLarge || fr.Status == PartTooLarge
		incomplete = incomplete || fr.Status == PartFilesIncomplete
		mp.Files = append(mp.Files, fr)
	}
	switch {
	case incomplete:
		mp.Status = PartFilesIncomplete
	case tooLarge:
		mp.Status = PartTooLarge
	}
	return mp, nil
}

// fetchFile loads one file from target and adds it to z as entry if size
// and hash match. It returns "" only when z fails, and unreachable when the
// module did not answer at all.
func (m *Manager) fetchFile(ctx context.Context, z *zipper, call func(string, int64) (*modcall.Response, error), entry, target string, size int64, sum string) (status string, unreachable bool) {
	res, err := call(target, size)
	if err != nil {
		return PartFilesIncomplete, !errors.Is(err, modcall.ErrTooLarge)
	}
	if res.Status != http.StatusOK || int64(len(res.Body)) != size {
		return PartFilesIncomplete, false
	}
	got := sha256.Sum256(res.Body)
	if hex.EncodeToString(got[:]) != sum {
		return PartFilesIncomplete, false
	}
	if err := z.add(entry, res.Body); err != nil {
		m.log.ErrorContext(ctx, "dataexport: writing the ZIP failed", "err", err)
		return "", false
	}
	return PartOK, false
}

// classify checks an answer of the module against contract and decodes it
// into v. It returns the status of the part and, for "error", the code.
func classify(moduleID string, res *modcall.Response, contract string, v any) (string, string) {
	if res.Status != http.StatusOK {
		if vosconform.Validate(vosconform.Error, res.Body) == nil {
			var e struct {
				Error string `json:"error"`
			}
			_ = json.Unmarshal(res.Body, &e)
			return PartError, e.Error
		}
		if res.Status == http.StatusUnauthorized {
			return PartError, "unauthorized"
		}
		return PartInvalid, ""
	}
	if vosconform.Validate(contract, res.Body) != nil {
		return PartInvalid, ""
	}
	var env struct {
		Module string `json:"module"`
	}
	if json.Unmarshal(res.Body, &env) != nil || env.Module != moduleID || json.Unmarshal(res.Body, v) != nil {
		return PartInvalid, ""
	}
	return PartOK, ""
}

// zipper writes the ZIP and keeps size and SHA-256 of every entry.
type zipper struct {
	w       *zip.Writer
	created time.Time
	max     int64
	total   int64
	entries []manifestEntry
}

type manifestEntry struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

func newZipper(w io.Writer, created time.Time, max int64) *zipper {
	return &zipper{w: zip.NewWriter(w), created: created, max: max}
}

func (z *zipper) fits(n int64) bool { return z.total+n <= z.max }

func (z *zipper) add(name string, data []byte) error {
	if err := z.addUncounted(name, data); err != nil {
		return err
	}
	z.total += int64(len(data))
	sum := sha256.Sum256(data)
	z.entries = append(z.entries, manifestEntry{Name: name, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])})
	return nil
}

func (z *zipper) addUncounted(name string, data []byte) error {
	w, err := z.w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: z.created})
	if err != nil {
		return fmt.Errorf("dataexport: ZIP entry: %w", err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("dataexport: ZIP entry: %w", err)
	}
	return nil
}

func (z *zipper) close() error {
	if err := z.w.Close(); err != nil {
		return fmt.Errorf("dataexport: close ZIP: %w", err)
	}
	return nil
}

type manifestPart struct {
	Part    string             `json:"part"`
	Status  string             `json:"status"`
	Error   string             `json:"error,omitempty"`
	Records *bool              `json:"records,omitempty"`
	Files   []manifestFilePart `json:"files,omitempty"`
}

type manifestFilePart struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Path   string `json:"path,omitempty"`
}

// manifestJSON is manifest.json: when, the state of every part and the
// SHA-256 of every other entry.
func manifestJSON(created time.Time, noAccount bool, parts []Part, sections []sectionPart, mods []modulePart, entries []manifestEntry) ([]byte, error) {
	doc := struct {
		CreatedAt time.Time       `json:"created_at"`
		NoAccount bool            `json:"no_account"`
		Parts     []manifestPart  `json:"parts"`
		Entries   []manifestEntry `json:"entries"`
	}{CreatedAt: created, NoAccount: noAccount, Entries: entries}
	doc.Parts = append(doc.Parts, manifestPart{Part: "core", Status: parts[0].Status})
	for _, sp := range sections {
		p := manifestPart{Part: "core/" + sp.Name, Status: sp.Status}
		for _, f := range sp.Files {
			p.Files = append(p.Files, manifestFilePart{ID: f.ID, Status: f.Status, Path: f.Path})
		}
		doc.Parts = append(doc.Parts, p)
	}
	for _, mp := range mods {
		has := mp.Records != nil
		p := manifestPart{Part: "modules/" + mp.Module.ID, Status: mp.Status, Error: mp.Error, Records: &has}
		if mp.Kind == modcall.SubjectMember {
			p.Part += "/member"
		}
		for _, f := range mp.Files {
			p.Files = append(p.Files, manifestFilePart{ID: f.ID, Status: f.Status, Path: f.Path})
		}
		doc.Parts = append(doc.Parts, p)
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("dataexport: manifest: %w", err)
	}
	return b, nil
}
