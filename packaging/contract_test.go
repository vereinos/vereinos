package packaging

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Every module of the repository names its contract (docs/architektur.md,
// section 4), so a module never relies on the default by accident: 1, or 2
// for a module with capabilities (docs/modul-faehigkeiten.md).
func TestRepoModulesNameContract(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "modules", "*", "module.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no modules/*/module.json: %v", err)
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Contract json.RawMessage `json:"contract"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if !bytes.Equal(m.Contract, []byte("1")) && !bytes.Equal(m.Contract, []byte("2")) {
			t.Errorf(`%s: "contract": 1 or 2 expected, got %s`, path, m.Contract)
		}
	}
}
