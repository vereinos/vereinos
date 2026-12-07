package supervisor

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The supervisor must not reach into the core: no database, sign-in or
// OIDC packages (docs/supervisor.md).
func TestNoCoreImports(t *testing.T) {
	const internal = "codeberg.org/oerm/vereinos/core/internal/"
	allowed := map[string]bool{internal + "manifest": true, internal + "supervisor": true,
		// Frames on pty.sock, shared with the core; standard library only.
		internal + "termframe": true,
		// Format and keys of backups; it imports neither store nor auth.
		internal + "backup": true, internal + "version": true,
		// SSH signatures, shared with the core and vos-upgrade; standard
		// library and x/crypto/ssh only.
		internal + "sshsig": true, internal + "sshsig/sshsigtest": true}
	// Only the test of the core against a real serve
	// (publisher_e2e_test.go) may use the module API of the core.
	testOnly := map[string]bool{internal + "modules": true, internal + "access": true, internal + "audit": true,
		internal + "store/storetest": true}
	for _, pattern := range []string{"*.go", "../../cmd/vos-supervisor/*.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %v", pattern, err)
		}
		for _, file := range files {
			f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range f.Imports {
				path, _ := strconv.Unquote(imp.Path.Value)
				if strings.HasPrefix(path, internal) && !allowed[path] && !(testOnly[path] && filepath.Base(file) == "publisher_e2e_test.go") {
					t.Errorf("%s imports %s", file, path)
				}
			}
		}
	}
}
