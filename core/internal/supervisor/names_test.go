package supervisor

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/manifest"
)

// moduleNames returns every name module id uses, by namespace: Docker
// keeps networks, volumes and containers apart, the state directory holds
// the files.
func moduleNames(dir, id string) map[string][]string {
	return map[string][]string{
		"project": {Project(id)},
		"network": {Network(id), DBNetwork(id), RelayNetwork(id)},
		"volume":  {Volume(id), DBVolume(id)},
		// Compose names the module container <project>-<service>-1; the db
		// container has its own name.
		"container": {Project(id) + "-" + id + "-1", DBContainer(id), Project(id) + "-" + relayService + "-1"},
		"path": {
			moduleDir(dir, id), moduleSecretsDir(dir, id), downStubPath(dir, id), moduleIngressDir(filepath.Join(dir, "ingress"), id),
		},
	}
}

// collisions returns the names a and b share within a namespace.
func collisions(dir, a, b string) []string {
	na, nb := moduleNames(dir, a), moduleNames(dir, b)
	var out []string
	for ns, names := range na {
		for _, x := range names {
			for _, y := range nb[ns] {
				if x == y {
					out = append(out, ns+" "+x)
				}
			}
		}
	}
	return out
}

func TestDockerNamesDisjoint(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	// Pairs where one ID is the other plus a suffix or prefix the names use.
	pairs := [][2]string{
		{"foo", "foo-db"},
		{"foo", "foo-data"},
		{"foo", "foo-pg"},
		{"foo", "foo-postgres"},
		{"foo", "foo-1"},
		{"foo", "mod-foo"},
		{"foo", "db-foo"},
		{"foo-db", "foo-db-db"},
		{"c-db", "c-db-c"}, // vos-c-db-c-db-1 with Compose's container names
		{"db", "db-1"},     // vos-db-db-1
		{"db-foo", "db-foo-postgres"},
		{"mod-foo", "mod-foo-data"},
		{"imkerei", "imkerei-db"},
		{"foo", "relay-foo"},
		{"relay", "relay-db"},
	}
	for _, p := range pairs {
		if c := collisions(dir, p[0], p[1]); len(c) > 0 {
			t.Errorf("%s and %s share %v", p[0], p[1], c)
		}
	}

	// Every ID made of up to three of these parts, against every other.
	parts := []string{"foo", "db", "data", "pg", "mod", "postgres", "1", "c", "relay"}
	var ids []string
	var build func(prefix string, n int)
	build = func(prefix string, n int) {
		for _, p := range parts {
			id := p
			if prefix != "" {
				id = prefix + "-" + p
			}
			if manifest.ValidID(id) {
				ids = append(ids, id)
			}
			if n > 1 {
				build(id, n-1)
			}
		}
	}
	build("", 3)
	for i, a := range ids {
		for _, b := range ids[i+1:] {
			if c := collisions(dir, a, b); len(c) > 0 {
				t.Fatalf("%s and %s share %v", a, b, c)
			}
		}
	}

	// Within one module, too, the names of one kind differ.
	for _, id := range ids {
		for ns, names := range moduleNames(dir, id) {
			if len(slices.Compact(slices.Sorted(slices.Values(names)))) != len(names) {
				t.Errorf("%s: %s %v twice", id, ns, names)
			}
		}
	}
	// No module ID is the relay's service name, so no module service
	// replaces it.
	if manifest.ValidID(relayService) {
		t.Fatalf("%s is a module ID", relayService)
	}
}

// The database objects have a prefix of their own, so neither the ingress
// (which joins the vos-mod-* networks) nor a module's purge can mistake them
// for those of a module.
func TestDBNamesOwnPrefix(t *testing.T) {
	for _, id := range []string{"foo", "foo-db", "mod-x"} {
		for _, n := range []string{DBNetwork(id), DBVolume(id), DBContainer(id)} {
			if !strings.HasPrefix(n, "vos-db-") {
				t.Errorf("%s: %s", id, n)
			}
		}
		for _, n := range []string{Network(id), Volume(id)} {
			if !strings.HasPrefix(n, "vos-mod-") {
				t.Errorf("%s: %s", id, n)
			}
		}
	}
	// Names of the modules installed before PostgreSQL stay as they were.
	if Network("imkerei") != "vos-mod-imkerei" || Volume("imkerei") != "vos-mod-imkerei-data" || Project("imkerei") != "vos-imkerei" {
		t.Fatal("names of existing modules changed")
	}
}

// The hint for a foreign volume must not send the admin to delete data
// first: Docker cannot rename volumes, so it points to copying instead.
func TestOwnershipHint(t *testing.T) {
	vol := ownershipHint(dockerObject{kindVolume, "vos-db-foo"})
	for _, want := range []string{"cannot rename", "Fremdes Volume", "docker volume rm -- vos-db-foo"} {
		if !strings.Contains(vol, want) {
			t.Errorf("volume hint %q lacks %q", vol, want)
		}
	}
	if strings.Contains(strings.ToLower(vol), "rename that") {
		t.Errorf("volume hint suggests renaming: %q", vol)
	}
	net := ownershipHint(dockerObject{kindNetwork, "vos-db-foo"})
	if !strings.Contains(net, "docker network rm -- vos-db-foo") {
		t.Errorf("network hint %q lacks the rm command", net)
	}
}
