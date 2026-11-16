package dataexport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
)

// Section is one more part of the core data, beside core/person.json: the
// inbox, the notifications and so on. cmd/vos-core builds them from the
// core packages, so this package imports none of them.
type Section struct {
	// Name matches sectionName; the data goes to core/<name>.json, the
	// files to core/<name>/files/.
	Name string
	// AccountOnly: the section is about an account; a person without one
	// skips it.
	AccountOnly bool
	// Collect reads what the section stores about p, without side
	// effects. Data nil leaves the section out (nothing to say about p);
	// data that implements Counted shows its numbers in the report.
	Collect func(ctx context.Context, p Person) (any, []SectionFile, error)
}

// SectionFile is a file of a section, such as the PDF of a delivery.
type SectionFile struct {
	// ID matches sectionFileID (a UUID); it becomes the file name.
	ID string
	// Ext is the extension of the file in the ZIP, such as ".pdf".
	Ext string
	// Name is what the report shows for the file, escaped; never a path.
	Name string
	Size int64
	// Open reads the file; the caller closes it.
	Open func(ctx context.Context) (io.ReadCloser, error)
}

// Counted is section data that says how many items of each kind it holds.
// The keys name texts of the report ("count.<key>").
type Counted interface {
	Counts() map[string]int
}

var (
	sectionName   = regexp.MustCompile(`^[a-z]+(_[a-z]+)*$`)
	sectionFileID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	sectionExt    = regexp.MustCompile(`^\.[a-z0-9]{1,8}$`)
)

// checkSections refuses names that would not make a safe, unique entry.
func checkSections(sections []Section) error {
	seen := map[string]bool{}
	for _, s := range sections {
		if !sectionName.MatchString(s.Name) || s.Name == "person" || s.Name == "records" || seen[s.Name] || s.Collect == nil {
			return fmt.Errorf("dataexport: invalid section %q", s.Name)
		}
		seen[s.Name] = true
	}
	return nil
}

// sectionPart is what the report knows about one section.
type sectionPart struct {
	Name   string
	Status string
	Counts map[string]int
	// Path is the entry of the data in the ZIP, "" if missing.
	Path  string
	Files []fileResult
}

// rank orders the states of a section from best to worst.
var rank = map[string]int{PartOK: 0, PartFilesIncomplete: 1, PartTooLarge: 2, PartError: 3}

// worst is the state of the core: the worst of its sections.
func worst(parts []sectionPart) string {
	out := PartOK
	for _, p := range parts {
		if rank[p.Status] > rank[out] {
			out = p.Status
		}
	}
	return out
}

// collectSections adds the data and files of every section that applies
// to p. Only a failure of z is an error; every failure of a section ends
// up in its part.
func (m *Manager) collectSections(ctx context.Context, z *zipper, p Person) ([]sectionPart, error) {
	var out []sectionPart
	for _, s := range m.opts.Sections {
		if s.AccountOnly && p.AccountID == "" {
			continue
		}
		data, files, err := s.Collect(ctx, p)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			m.log.ErrorContext(ctx, "dataexport: reading a section failed", "section", s.Name, "err", err)
			out = append(out, sectionPart{Name: s.Name, Status: PartError})
			continue
		}
		if data == nil {
			continue
		}
		sp := sectionPart{Name: s.Name, Status: PartOK}
		if c, ok := data.(Counted); ok {
			sp.Counts = c.Counts()
		}
		body, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			m.log.ErrorContext(ctx, "dataexport: encoding a section failed", "section", s.Name, "err", err)
			sp.Status = PartError
			out = append(out, sp)
			continue
		}
		if !z.fits(int64(len(body))) {
			sp.Status = PartTooLarge
			out = append(out, sp)
			continue
		}
		sp.Path = "core/" + s.Name + ".json"
		if err := z.add(sp.Path, body); err != nil {
			return nil, err
		}
		if err := m.sectionFiles(ctx, z, &sp, files); err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, nil
}

// sectionFiles adds the files of a section that fit and arrive whole.
func (m *Manager) sectionFiles(ctx context.Context, z *zipper, sp *sectionPart, files []SectionFile) error {
	seen := map[string]bool{}
	for _, f := range files {
		fr := fileResult{ID: f.ID, Name: f.Name, Size: f.Size}
		switch {
		case !sectionFileID.MatchString(f.ID) || !sectionExt.MatchString(f.Ext) || seen[f.ID] || f.Open == nil:
			fr.Status = PartFilesIncomplete
		case f.Size < 0 || f.Size > m.maxFile || !z.fits(f.Size):
			fr.Status = PartTooLarge
		default:
			body, err := readFile(ctx, f)
			switch {
			case ctx.Err() != nil:
				return ctx.Err()
			case err != nil:
				m.log.WarnContext(ctx, "dataexport: a file of a section is missing", "section", sp.Name, "err", err)
				fr.Status = PartFilesIncomplete
			default:
				fr.Path = "core/" + sp.Name + "/files/" + f.ID + f.Ext
				if err := z.add(fr.Path, body); err != nil {
					return err
				}
				fr.Status = PartOK
			}
		}
		seen[f.ID] = true
		sp.Files = append(sp.Files, fr)
		if rank[fr.Status] > rank[sp.Status] {
			sp.Status = fr.Status
		}
	}
	return nil
}

// errFileSize means a file of a section did not have its announced size.
var errFileSize = errors.New("dataexport: file size differs")

// readFile reads f whole; a file is added only complete, since a ZIP entry
// cannot be taken back.
func readFile(ctx context.Context, f SectionFile) ([]byte, error) {
	rc, err := f.Open(ctx)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	body, err := io.ReadAll(io.LimitReader(rc, f.Size+1))
	if err != nil {
		return nil, fmt.Errorf("dataexport: read file: %w", err)
	}
	if int64(len(body)) != f.Size {
		return nil, errFileSize
	}
	return body, nil
}
