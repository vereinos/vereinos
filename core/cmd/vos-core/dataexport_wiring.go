package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"vereinos.org/vereinos/core/internal/auth"
	"vereinos.org/vereinos/core/internal/broadcast"
	"vereinos.org/vereinos/core/internal/calendar"
	"vereinos.org/vereinos/core/internal/club"
	"vereinos.org/vereinos/core/internal/clubexport"
	"vereinos.org/vereinos/core/internal/clubimport"
	"vereinos.org/vereinos/core/internal/counters"
	"vereinos.org/vereinos/core/internal/dataexport"
	"vereinos.org/vereinos/core/internal/departments"
	"vereinos.org/vereinos/core/internal/desk"
	"vereinos.org/vereinos/core/internal/erasure"
	"vereinos.org/vereinos/core/internal/groups"
	"vereinos.org/vereinos/core/internal/guests"
	"vereinos.org/vereinos/core/internal/inbox"
	"vereinos.org/vereinos/core/internal/ingress"
	"vereinos.org/vereinos/core/internal/mail"
	"vereinos.org/vereinos/core/internal/mcp"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/modcall"
	"vereinos.org/vereinos/core/internal/modmail"
	"vereinos.org/vereinos/core/internal/notify"
	"vereinos.org/vereinos/core/internal/oidc"
	"vereinos.org/vereinos/core/internal/push"
	"vereinos.org/vereinos/core/internal/roles"
	"vereinos.org/vereinos/core/internal/store"
	"vereinos.org/vereinos/core/internal/tiles"
)

// exportsDir is where the ZIPs of the access reports lie for 24 hours:
// <data_dir>/exports. The backup leaves it out (it only takes core.db,
// core.key and the inbox PDFs).
func exportsDir(dataDir string) string { return filepath.Join(dataDir, "exports") }

// newDataExport builds the access reports (docs/datenschutz/auskunft.md).
// It needs the signing key of the OIDC provider for the call tokens, so it
// comes after oidc.New. It touches no file; run calls Prepare.
func newDataExport(st *store.Store, cfg configView, key []byte, a *auth.Service, m *members.Service, r *roles.Service, cl *club.Service, ml *mail.Service, ib *inbox.Service, d *departments.Service, g *groups.Service, b *broadcast.Service, mm *modmail.Service, o *oidc.Provider, log dataexport.AuditLog) (*dataexport.Manager, error) {
	signer, err := oidc.NewCallSigner(context.Background(), st, oidc.CallSignerOptions{PublicURL: cfg.publicURL, Key: key})
	if err != nil {
		return nil, fmt.Errorf("access reports: %w", err)
	}
	return dataexport.New(dataexport.Options{
		Dir:           exportsDir(cfg.dataDir),
		Directory:     exportDirectory{a: a, m: m, r: r},
		Audit:         log,
		Modules:       func(ctx context.Context) ([]dataexport.Module, error) { return exportModules(ctx, st) },
		MemberModules: func(ctx context.Context) ([]string, error) { return erasure.ListMemberModules(ctx, st) },
		Caller:        modcall.New(signer, modcall.Options{Logger: slog.Default()}),
		Subjects:      o,
		Club:          func(ctx context.Context) (dataexport.Club, error) { return exportClub(ctx, cl, ml) },
		Sections:      append(exportSections(st, ib, d, g), scopedRolesSection(r, d), broadcastSection(b), modmailSection(mm)),
		Logger:        slog.Default(),
	})
}

// exportSections are the further parts of the core data: what the inbox,
// notifications, push, calendar, desk, counters, the MCP gateway, the
// department memberships, the groups and helpers and hosts (core/helpers.json) store
// about the person.
// E-mail keeps no sending log per person; the objection to club mail is
// a section of its own (broadcastSection).
func exportSections(st *store.Store, ib *inbox.Service, d *departments.Service, g *groups.Service) []dataexport.Section {
	return []dataexport.Section{
		{Name: "inbox", Collect: func(ctx context.Context, p dataexport.Person) (any, []dataexport.SectionFile, error) {
			// Not AccountOnly: deliveries go to members, so a member without an
			// account still has an inbox, while an account without a member has none.
			if p.MemberID == "" {
				return nil, nil, nil
			}
			e, err := ib.ExportOf(ctx, p.MemberID, p.AccountID)
			if err != nil {
				return nil, nil, err
			}
			files := make([]dataexport.SectionFile, 0, len(e.Deliveries))
			for _, d := range e.Deliveries {
				files = append(files, dataexport.SectionFile{ID: d.ID, Ext: ".pdf", Name: documentTitle(d.Title, d.Filename), Size: d.Size,
					Open: func(ctx context.Context) (io.ReadCloser, error) { return ib.OpenForExport(ctx, d.ID) }})
			}
			return e, files, nil
		}},
		accountSection("notifications", func(ctx context.Context, id string) (any, error) { return notify.ExportOf(ctx, st, id) }),
		accountSection("push", func(ctx context.Context, id string) (any, error) { return push.ExportOf(ctx, st, id) }),
		accountSection("calendar", func(ctx context.Context, id string) (any, error) { return calendar.ExportOf(ctx, st, id) }),
		accountSection("desk", func(ctx context.Context, id string) (any, error) {
			d, err := desk.ExportOf(ctx, st, id)
			if err != nil {
				return nil, err
			}
			t, err := tiles.ExportOf(ctx, st, id)
			if err != nil {
				return nil, err
			}
			w, err := clubexport.ExportOf(ctx, st, id)
			if err != nil {
				return nil, err
			}
			iw, err := clubimport.ExportOf(ctx, st, id)
			if err != nil {
				return nil, err
			}
			il, err := clubimport.ExportListsOf(ctx, st, id)
			if err != nil {
				return nil, err
			}
			return deskExport{Desk: d, Tiles: t, ExportWizard: w, ImportWizard: iw, ImportListWizards: il}, nil
		}),
		accountSection("counters", func(ctx context.Context, id string) (any, error) { return counters.ExportOf(ctx, st, id) }),
		accountSection("mcp", func(ctx context.Context, id string) (any, error) { return mcp.ExportOf(ctx, st, id) }),
		departmentsSection(d),
		groupsSection(g),
		{Name: "helpers", Collect: func(ctx context.Context, p dataexport.Person) (any, []dataexport.SectionFile, error) {
			// Not AccountOnly: a member is host, an account helper.
			e, err := guests.ExportOf(ctx, st, p.MemberID, p.AccountID)
			if err != nil || e == nil {
				return nil, nil, err
			}
			return e, nil, nil
		}},
	}
}

// accountSection is a section about the account alone.
func accountSection(name string, read func(ctx context.Context, accountID string) (any, error)) dataexport.Section {
	return dataexport.Section{Name: name, AccountOnly: true, Collect: func(ctx context.Context, p dataexport.Person) (any, []dataexport.SectionFile, error) {
		data, err := read(ctx, p.AccountID)
		return data, nil, err
	}}
}

// deskExport is core/desk.json: the layout of the desk, the tile data of
// the modules and the states of the export and import wizards the desk
// reminds of.
type deskExport struct {
	Desk         []desk.ExportTile        `json:"desk"`
	Tiles        []tiles.ExportTile       `json:"tiles"`
	ExportWizard *clubexport.ExportWizard `json:"export_wizard"`
	ImportWizard *clubimport.ImportWizard `json:"import_wizard"`
	// ImportListWizards are those for lists of modules.
	ImportListWizards []clubimport.ListWizardExport `json:"import_list_wizards"`
}

func (d deskExport) Counts() map[string]int {
	return map[string]int{"desk_tiles": len(d.Desk), "module_tiles": len(d.Tiles)}
}

// documentTitle is what the report lists for a PDF: the German title,
// else the English one, else the file name.
func documentTitle(title map[string]string, filename string) string {
	for _, lang := range []string{"de", "en"} {
		if t := title[lang]; t != "" {
			return t
		}
	}
	return filename
}

// configView is the part of the configuration newDataExport needs.
type configView struct{ publicURL, dataDir string }

// exportModules lists every module the core knows (the OIDC clients, also
// stopped ones) with its upstream, "" without one.
func exportModules(ctx context.Context, st *store.Store) ([]dataexport.Module, error) {
	clients, err := oidc.ListClients(ctx, st)
	if err != nil {
		return nil, err
	}
	routes, err := ingress.List(ctx, st)
	if err != nil {
		return nil, err
	}
	up := map[string]string{}
	for _, r := range routes {
		up[r.ModuleID] = r.Upstream
	}
	out := make([]dataexport.Module, 0, len(clients))
	for _, c := range clients {
		m := dataexport.Module{ID: c.ID, Upstream: up[c.ID]}
		if c.Manifest != nil {
			m.Name = c.Manifest.Name
		}
		out = append(out, m)
	}
	return out, nil
}

// exportClub is the name of the club and, as contact, the sender address
// of its mailbox if one is set.
func exportClub(ctx context.Context, cl *club.Service, ml *mail.Service) (dataexport.Club, error) {
	c, err := cl.Get(ctx)
	if err != nil {
		return dataexport.Club{}, err
	}
	out := dataexport.Club{Name: c.Name}
	s, err := ml.Get(ctx)
	switch {
	case errors.Is(err, mail.ErrNotConfigured):
	case err != nil:
		return dataexport.Club{}, err
	default:
		out.Contact = s.SenderAddress
	}
	return out, nil
}

// exportDirectory reads the core data of a person for the access report.
type exportDirectory struct {
	a *auth.Service
	m *members.Service
	r *roles.Service
}

var _ dataexport.Directory = exportDirectory{}

func (d exportDirectory) OfAccount(ctx context.Context, id string) (dataexport.Person, error) {
	acc, err := d.a.Account(ctx, id)
	if errors.Is(err, auth.ErrNotFound) {
		return dataexport.Person{}, dataexport.ErrNotFound
	}
	if err != nil {
		return dataexport.Person{}, err
	}
	return dataexport.Person{AccountID: acc.ID, MemberID: acc.MemberID, DisplayName: acc.DisplayName}, nil
}

func (d exportDirectory) OfMember(ctx context.Context, id string) (dataexport.Person, error) {
	mem, err := d.m.Get(ctx, id)
	if errors.Is(err, members.ErrNotFound) {
		return dataexport.Person{}, dataexport.ErrNotFound
	}
	if err != nil {
		return dataexport.Person{}, err
	}
	p := dataexport.Person{MemberID: mem.ID, DisplayName: strings.TrimSpace(mem.GivenName + " " + mem.FamilyName)}
	acc, err := d.a.AccountOfMember(ctx, id)
	switch {
	case errors.Is(err, auth.ErrNotFound):
	case err != nil:
		return dataexport.Person{}, err
	default:
		p.AccountID, p.DisplayName = acc.ID, acc.DisplayName
	}
	return p, nil
}

func (d exportDirectory) CoreData(ctx context.Context, p dataexport.Person) (dataexport.CoreData, error) {
	var out dataexport.CoreData
	if p.MemberID != "" {
		mem, err := d.m.Get(ctx, p.MemberID)
		switch {
		case errors.Is(err, members.ErrNotFound):
		case err != nil:
			return out, err
		default:
			d := mem.Details
			out.Member = &dataexport.Member{ID: mem.ID, GivenName: mem.GivenName, FamilyName: mem.FamilyName, JoinedOn: mem.JoinedOn, LeftOn: mem.LeftOn,
				MemberNumber: d.MemberNumber, Email: d.Email, Phone: d.Phone, Street: d.Street, PostalCode: d.PostalCode, City: d.City, Country: d.Country, BirthDate: d.BirthDate,
				CreatedAt: mem.CreatedAt.UTC(), UpdatedAt: mem.UpdatedAt.UTC()}
		}
	}
	if p.AccountID == "" {
		return out, nil
	}
	acc, err := d.a.Account(ctx, p.AccountID)
	if err != nil {
		return out, err
	}
	a := &dataexport.Account{ID: acc.ID, DisplayName: acc.DisplayName, Language: acc.Language, CreatedAt: acc.CreatedAt.UTC(), Kind: acc.Kind, DisabledReason: acc.DisabledReason, MemberErased: acc.MemberErased(),
		Passkeys: []dataexport.Passkey{}, ExternalLogins: []dataexport.ExternalLogin{}, Sessions: []dataexport.Session{}}
	if !acc.DisabledAt.IsZero() {
		a.DisabledAt = utc(acc.DisabledAt)
	}
	keys, err := d.a.ListPasskeys(ctx, acc.ID)
	if err != nil {
		return out, err
	}
	for _, k := range keys {
		pk := dataexport.Passkey{Name: k.Name, CreatedAt: k.CreatedAt.UTC()}
		if !k.LastUsedAt.IsZero() {
			pk.LastUsedAt = utc(k.LastUsedAt)
		}
		a.Passkeys = append(a.Passkeys, pk)
	}
	f, err := d.a.Factors(ctx, acc.ID)
	if err != nil {
		return out, err
	}
	a.TOTP = f.TOTP
	links, err := d.a.ExternalIdentities(ctx, acc.ID)
	if err != nil {
		return out, err
	}
	for _, l := range links {
		el := dataexport.ExternalLogin{Provider: l.Provider, Name: l.Name, CreatedAt: l.CreatedAt.UTC()}
		if !l.LastUsedAt.IsZero() {
			el.LastUsedAt = utc(l.LastUsedAt)
		}
		a.ExternalLogins = append(a.ExternalLogins, el)
	}
	sessions, err := d.a.ListSessions(ctx, acc.ID)
	if err != nil {
		return out, err
	}
	for _, s := range sessions {
		a.Sessions = append(a.Sessions, dataexport.Session{DeviceName: s.DeviceName, Remember: s.Remember, CreatedAt: s.CreatedAt.UTC(), LastSeenAt: s.LastSeenAt.UTC()})
	}
	out.Account = a
	rs, err := d.r.RolesWithOrigins(ctx, acc.ID)
	if err != nil {
		return out, err
	}
	for _, r := range rs {
		out.Roles = append(out.Roles, dataexport.Role{ID: r.ID, Name: r.Name, Origins: r.Origins})
	}
	return out, nil
}

func utc(t time.Time) *time.Time {
	u := t.UTC()
	return &u
}
