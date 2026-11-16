package roles

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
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
		access.MembersRead, access.MembersWrite, access.RolesRead, access.RolesWrite, access.AccountsRead, access.AccountsInvite, access.AccountsManage, access.ClubWrite, access.SystemRead, access.InboxManage, access.ModulesManage, access.PrivacyManage, access.AIManage, access.TerminalUse, access.MCPUse, access.TransportApply, access.DepartmentsWrite, access.GuestsInvite,
		"imkerei.staende.lesen", "imkerei.staende.schreiben", "imkerei.nachweise.drucken",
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
	// Without other rights its export kinds and tools would name a
	// missing right.
	long := *m
	long.Provides.Rights = []string{"imkerei." + strings.Repeat("a", maxRightLen)}
	long.Provides.Exports, long.Provides.Tools = nil, nil
	dup := *m
	dup.Provides.Rights = []string{"imkerei.a", "imkerei.a"}
	dup.Provides.Exports, dup.Provides.Tools = nil, nil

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
