package manifest

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The structure permissions can be asked for, the personal
// core.memberships.read and core.register.read as well since the erasure
// and the data export reach members without an account. The files in
// sdk/testdata/permissions are the same scripts/check runs vos module
// validate on. core.register.address goes only with core.register.read.
func TestStructurePermissions(t *testing.T) {
	for _, p := range []string{DepartmentsRead, MembershipsRead, RegisterRead, RegisterAddress} {
		if !CorePermissions[p] {
			t.Errorf("CorePermissions[%s] = false", p)
		}
	}
	dir := filepath.Join("..", "..", "..", "sdk", "testdata", "permissions")
	for _, tc := range []struct {
		file    string
		want    []string
		wantErr string
	}{
		{filepath.Join("ok", "departments.json"), []string{DepartmentsRead}, ""},
		{filepath.Join("ok", "memberships.json"), []string{MembershipsRead}, ""},
		{filepath.Join("ok", "register.json"), []string{RegisterRead}, ""},
		{filepath.Join("ok", "address.json"), []string{RegisterRead, RegisterAddress}, ""},
		{filepath.Join("refused", "unknown.json"), nil, `unknown core permission "core.members.erase"`},
		{filepath.Join("refused", "address-without-register.json"), nil, "permissions: core.register.address needs core.register.read"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			m, err := Load(filepath.Join(dir, tc.file))
			if tc.wantErr == "" {
				if err != nil || !slices.Equal(m.Permissions, tc.want) {
					t.Fatalf("Load: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Load = %v, want %q", err, tc.wantErr)
			}
		})
	}
	matches, err := filepath.Glob(filepath.Join(dir, "*", "*.json"))
	if err != nil || len(matches) != 6 {
		t.Fatalf("testdata %v: %v", matches, err)
	}
}
