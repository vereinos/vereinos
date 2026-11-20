package manifest

import (
	"path/filepath"
	"strings"
	"testing"
)

// Acceptance 9 (V1-1): core.departments.read can be asked for; the
// personal core.memberships.read and core.register.read cannot until
// V1-2 brings the erasure for members without an account. The files in
// sdk/testdata/permissions are the same scripts/check runs vos module
// validate on.
func TestStructurePermissions(t *testing.T) {
	if !CorePermissions[DepartmentsRead] || CorePermissions[MembershipsRead] || CorePermissions[RegisterRead] {
		t.Fatalf("CorePermissions: departments %v, memberships %v, register %v",
			CorePermissions[DepartmentsRead], CorePermissions[MembershipsRead], CorePermissions[RegisterRead])
	}
	dir := filepath.Join("..", "..", "..", "sdk", "testdata", "permissions")
	for _, tc := range []struct {
		file, wantErr string
	}{
		{filepath.Join("ok", "departments.json"), ""},
		{filepath.Join("refused", "memberships.json"), `unknown core permission "core.memberships.read"`},
		{filepath.Join("refused", "register.json"), `unknown core permission "core.register.read"`},
	} {
		t.Run(tc.file, func(t *testing.T) {
			m, err := Load(filepath.Join(dir, tc.file))
			if tc.wantErr == "" {
				if err != nil || len(m.Permissions) != 1 || m.Permissions[0] != DepartmentsRead {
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
	if err != nil || len(matches) != 3 {
		t.Fatalf("testdata %v: %v", matches, err)
	}
}
