package supervisor

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

const testDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// imkerei returns the manifest of modules/imkerei with database set to sqlite.
func imkerei(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../../modules/imkerei/module.json")
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Replace(string(raw), `"database": "postgres"`, `"database": "sqlite"`, 1)
	if out == string(raw) {
		t.Fatal("imkerei manifest: database field not found")
	}
	return []byte(out)
}

func TestComposeHardening(t *testing.T) {
	egress := strings.Replace(strings.Replace(string(imkerei(t)), `"egress": false`, `"egress": true`, 1),
		`"database": "sqlite"`, `"database": ""`, 1)
	cases := []struct {
		name         string
		manifest     string
		wantInternal bool
		wantVolume   bool
	}{
		{"imkerei sqlite", string(imkerei(t)), true, true},
		{"egress without database", egress, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := manifest.Parse([]byte(tc.manifest))
			if err != nil {
				t.Fatal(err)
			}
			image := m.Image + "@" + testDigest
			out, err := Compose(m, image)
			if err != nil {
				t.Fatal(err)
			}
			var f map[string]any
			if err := json.Unmarshal(out, &f); err != nil {
				t.Fatal(err)
			}
			svc := f["services"].(map[string]any)["imkerei"].(map[string]any)
			want := map[string]any{
				"image":         "codeberg.org/oerm/vereinos-imkerei@" + testDigest,
				"user":          "65532:65532",
				"read_only":     true,
				"cap_drop":      []any{"ALL"},
				"security_opt":  []any{"no-new-privileges:true"},
				"pids_limit":    float64(256),
				"init":          true,
				"mem_limit":     float64(384 * 1024 * 1024),
				"memswap_limit": float64(384 * 1024 * 1024),
				"cpus":          float64(1),
				"tmpfs":         []any{"/tmp:size=16m,noexec,nosuid,nodev"},
				"networks":      []any{"vos-mod-imkerei"},
				"restart":       "unless-stopped",
				"logging": map[string]any{"driver": "json-file",
					"options": map[string]any{"max-size": "10m", "max-file": "3"}},
				"labels":      map[string]any{"org.vereinos.module": "imkerei", "org.vereinos.version": "2026.10.0"},
				"environment": map[string]any{"VOS_MODULE_ID": "imkerei", "VOS_MODULE_VERSION": "2026.10.0"},
			}
			if tc.wantVolume {
				want["volumes"] = []any{map[string]any{"type": "volume", "source": "data", "target": "/data"}}
			}
			// Exactly these keys: in particular no ports, privileged, devices or extra volumes.
			if !reflect.DeepEqual(svc, want) {
				gotJSON, _ := json.MarshalIndent(svc, "", " ")
				t.Fatalf("service:\n%s", gotJSON)
			}
			nets := f["networks"].(map[string]any)
			wantNets := map[string]any{"vos-mod-imkerei": map[string]any{"name": "vos-mod-imkerei", "internal": tc.wantInternal}}
			if !reflect.DeepEqual(nets, wantNets) {
				t.Fatalf("networks: %v", nets)
			}
			vols, hasVols := f["volumes"]
			if hasVols != tc.wantVolume {
				t.Fatalf("volumes: %v", vols)
			}
			if tc.wantVolume && !reflect.DeepEqual(vols, map[string]any{"data": map[string]any{"name": "vos-mod-imkerei-data"}}) {
				t.Fatalf("volumes: %v", vols)
			}
			if f["name"] != "vos-imkerei" {
				t.Fatalf("name: %v", f["name"])
			}
		})
	}
}

func TestComposeRefuses(t *testing.T) {
	m, err := manifest.Parse(imkerei(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, image := range []string{"codeberg.org/oerm/vereinos-imkerei", "codeberg.org/oerm/vereinos-imkerei:2026.10.0", "x@sha256:abc"} {
		if _, err := Compose(m, image); err == nil {
			t.Errorf("Compose(%q): want error for an image without digest", image)
		}
	}
	if _, err := Compose(m, testDigest); err != nil {
		t.Errorf("image ID: %v", err)
	}
	m.Database = "postgres"
	if _, err := Compose(m, "x@"+testDigest); err == nil {
		t.Error("postgres: want error")
	}
}
