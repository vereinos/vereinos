package roles

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
)

// imkerei loads the real manifest of the beekeeping module.
func imkerei(t testing.TB) *manifest.Manifest {
	t.Helper()
	m, err := manifest.Load(filepath.Join("..", "..", "..", "modules", "imkerei", "module.json"))
	if err != nil {
		t.Fatalf("load imkerei manifest: %v", err)
	}
	return m
}

func TestNewCatalogWithImkerei(t *testing.T) {
	c, err := NewCatalog(imkerei(t))
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	want := []access.Right{
		access.MembersRead, access.MembersWrite, access.RolesRead, access.RolesWrite, access.AccountsRead, access.AccountsInvite, access.AccountsManage, access.ClubWrite, access.SystemRead, access.InboxManage, access.ModulesManage, access.PrivacyManage, access.AIManage, access.TerminalUse, access.MCPUse, access.TransportApply, access.DepartmentsWrite, access.GuestsInvite, access.GroupsRead, access.GroupsWrite, access.CalendarManage, access.MembersBirthdate, access.MailBroadcast, access.MailMandatory,
		"imkerei.staende.lesen", "imkerei.staende.schreiben", "imkerei.nachweise.drucken", "imkerei.helfen", "imkerei.verkauf",
	}
	if got := c.Rights(); !slices.Equal(got, want) {
		t.Fatalf("Rights() = %v, want %v", got, want)
	}
	for _, r := range want {
		if !c.Has(r) {
			t.Errorf("Has(%q) = false", r)
		}
	}
	if c.Has("imkerei.unknown") || c.Has("") {
		t.Error("Has accepts a right outside the catalog")
	}
	got := c.Rights()
	got[0] = "changed"
	if c.Rights()[0] != access.MembersRead {
		t.Error("Rights returns a shared slice")
	}
}

func TestNewCatalogCoreOnly(t *testing.T) {
	c, err := NewCatalog()
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	if got := c.Rights(); !slices.Equal(got, access.CoreRights()) {
		t.Fatalf("Rights() = %v, want core rights", got)
	}
	for _, r := range []access.Right{access.AccountsRead, access.AccountsInvite, access.AccountsManage} {
		if !c.Has(r) {
			t.Errorf("catalog lacks %s", r)
		}
	}
}

func TestNewCatalogErrors(t *testing.T) {
	m := imkerei(t)
	invalid := *m
	invalid.Resources.MemoryMB = 0
	// Without other rights its export kinds, tools, right names and
	// suggested roles would name a missing right.
	long := *m
	long.Provides.Rights = []string{"imkerei." + strings.Repeat("a", maxRightLen)}
	long.Provides.Exports, long.Provides.Tools, long.Provides.RightNames, long.Provides.RoleHints, long.Provides.RightRequires, long.Provides.GuestRights = nil, nil, nil, nil, nil, nil
	dup := *m
	dup.Provides.Rights = []string{"imkerei.a", "imkerei.a"}
	dup.Provides.Exports, dup.Provides.Tools, dup.Provides.RightNames, dup.Provides.RoleHints, dup.Provides.RightRequires, dup.Provides.GuestRights = nil, nil, nil, nil, nil, nil

	tests := []struct {
		name string
		ms   []*manifest.Manifest
		want string
	}{
		{"same manifest twice", []*manifest.Manifest{m, m}, "twice"},
		{"duplicate within manifest", []*manifest.Manifest{&dup}, "twice"},
		{"nil manifest", []*manifest.Manifest{nil}, "nil"},
		{"invalid manifest", []*manifest.Manifest{&invalid}, "memory_mb"},
		{"right too long", []*manifest.Manifest{&long}, "characters"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := NewCatalog(tt.ms...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("NewCatalog error = %v, want one containing %q", err, tt.want)
			}
			if c.Rights() != nil {
				t.Fatalf("catalog on error = %v, want zero", c.Rights())
			}
		})
	}
}

func TestCatalogGroups(t *testing.T) {
	m := imkerei(t)
	empty := *m
	empty.ID = "leer"
	empty.Provides = manifest.Provides{}
	c, err := NewCatalog(m, &empty)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	groups := c.Groups()
	if len(groups) != 2 {
		t.Fatalf("groups = %+v, want core and imkerei (a module without rights has none)", groups)
	}
	core, bees := groups[0], groups[1]
	if core.Module != CoreGroup || core.Name != nil || len(core.Rights) != len(access.CoreRights()) {
		t.Fatalf("core group = %+v", core)
	}
	for i, r := range core.Rights {
		if r.ID != access.CoreRights()[i] || r.Name != nil {
			t.Errorf("core right %d = %+v", i, r)
		}
	}
	if bees.Module != "imkerei" || bees.Name["de"] != "Imkerei" || bees.Name["en"] != "Beekeeping" {
		t.Fatalf("module group = %+v", bees)
	}
	var ids []access.Right
	for _, r := range bees.Rights {
		ids = append(ids, r.ID)
		if r.Name["de"] == "" || r.Name["en"] == "" {
			t.Errorf("right %s without name: %v", r.ID, r.Name)
		}
	}
	if want := []access.Right{"imkerei.staende.lesen", "imkerei.staende.schreiben", "imkerei.nachweise.drucken", "imkerei.helfen", "imkerei.verkauf"}; !slices.Equal(ids, want) {
		t.Fatalf("module rights = %v, want %v", ids, want)
	}

	// Groups returns a copy.
	groups[1].Name["de"] = "changed"
	groups[1].Rights[0].Name["de"] = "changed"
	groups[1].Rights[0].ID = "changed"
	again := c.Groups()[1]
	if again.Name["de"] != "Imkerei" || again.Rights[0].Name["de"] == "changed" || again.Rights[0].ID != "imkerei.staende.lesen" {
		t.Fatalf("Groups returns shared data: %+v", again)
	}
	// So do the manifests: changing one later changes no catalog.
	m.Provides.RightNames["imkerei.staende.lesen"]["de"] = "changed"
	if c.Groups()[1].Rights[0].Name["de"] == "changed" {
		t.Fatal("catalog shares the names of the manifest")
	}
}

// A module whose stored name broke the label rules has the fallback name
// of manifest.ParseInstalled, its ID: the group shows it only once. A
// name with more than the English ID is a real name and stays.
func TestCatalogGroupFallbackName(t *testing.T) {
	tests := []struct {
		name string
		in   func(id string) map[string]string
		want map[string]string
	}{
		{"fallback of ParseInstalled", func(id string) map[string]string { return map[string]string{"en": id} }, nil},
		{"ID plus German name", func(id string) map[string]string { return map[string]string{"en": id, "de": "Imkerei"} },
			map[string]string{"en": "imkerei", "de": "Imkerei"}},
		{"real name", func(string) map[string]string { return map[string]string{"en": "Beekeeping"} }, map[string]string{"en": "Beekeeping"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := imkerei(t)
			m.Name = tt.in(m.ID)
			c, err := NewCatalog(m)
			if err != nil {
				t.Fatalf("NewCatalog: %v", err)
			}
			if g := c.Groups()[1]; g.Module != "imkerei" || !maps.Equal(g.Name, tt.want) || (tt.want == nil) != (g.Name == nil) {
				t.Fatalf("group = %+v, want name %v", g, tt.want)
			}
		})
	}
}
