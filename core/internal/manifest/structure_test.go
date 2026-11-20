package manifest

import (
	"path/filepath"
	"strings"
	"testing"
)

// The structure permissions can be asked for, the personal
// core.memberships.read and core.register.read as well since the erasure
// and the data export reach members without an account. The files in
// sdk/testdata/permissions are the same scripts/check runs vos module
// validate on.
func TestStructurePermissions(t *testing.T) {
	for _, p := range []string{DepartmentsRead, MembershipsRead, RegisterRead} {
		if !CorePermissions[p] {
			t.Errorf("CorePermissions[%s] = false", p)
		}
	}
	dir := filepath.Join("..", "..", "..", "sdk", "testdata", "permissions")
	for _, tc := range []struct {
		file, want, wantErr string
	}{
		{filepath.Join("ok", "departments.json"), DepartmentsRead, ""},
		{filepath.Join("ok", "memberships.json"), MembershipsRead, ""},
		{filepath.Join("ok", "register.json"), RegisterRead, ""},
		{filepath.Join("refused", "unknown.json"), "", `unknown core permission "core.members.erase"`},
	} {
		t.Run(tc.file, func(t *testing.T) {
			m, err := Load(filepath.Join(dir, tc.file))
			if tc.wantErr == "" {
				if err != nil || len(m.Permissions) != 1 || m.Permissions[0] != tc.want {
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
	if err != nil || len(matches) != 4 {
		t.Fatalf("testdata %v: %v", matches, err)
	}
}
