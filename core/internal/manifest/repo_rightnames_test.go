package manifest

import (
	"path/filepath"
	"testing"
)

// Every right the modules in the repository provide, guest rights
// included, has a name in de and en: the surface shows the name, never the
// ID (factory/entwurf-personen/entwurf.md, decision 2). For community
// modules names stay optional.
func TestRepoModulesNameTheirRights(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "modules", "*", "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no module.json under modules/")
	}
	for _, path := range paths {
		m, err := Load(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		rights := append(append([]string{}, m.Provides.Rights...), m.Provides.GuestRights...)
		for _, r := range rights {
			for _, lang := range []string{"de", "en"} {
				if m.Provides.RightNames[r][lang] == "" {
					t.Errorf("%s: right %s has no name in %q (provides.right_names)", path, r, lang)
				}
			}
		}
	}
}
