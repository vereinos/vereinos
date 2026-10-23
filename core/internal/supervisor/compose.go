package supervisor

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// moduleUser is the unprivileged user every module runs as (the "nonroot"
// user of distroless images).
const moduleUser = "65532:65532"

var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// Project is the Compose project name of a module.
func Project(id string) string { return "vos-" + id }

// Network is the name of the module's own network.
func Network(id string) string { return "vos-mod-" + id }

// Volume is the name of the module's data volume (database "sqlite").
func Volume(id string) string { return "vos-mod-" + id + "-data" }

type composeFile struct {
	Name     string                    `json:"name"`
	Services map[string]composeService `json:"services"`
	Networks map[string]composeNetwork `json:"networks"`
	Volumes  map[string]composeVolume  `json:"volumes,omitempty"`
}

type composeService struct {
	Image        string            `json:"image"`
	User         string            `json:"user"`
	ReadOnly     bool              `json:"read_only"`
	CapDrop      []string          `json:"cap_drop"`
	SecurityOpt  []string          `json:"security_opt"`
	PidsLimit    int               `json:"pids_limit"`
	Init         bool              `json:"init"`
	MemLimit     int64             `json:"mem_limit"`
	MemswapLimit int64             `json:"memswap_limit"`
	CPUs         float64           `json:"cpus"`
	Tmpfs        []string          `json:"tmpfs"`
	Networks     []string          `json:"networks"`
	Volumes      []composeMount    `json:"volumes,omitempty"`
	Restart      string            `json:"restart"`
	Logging      composeLogging    `json:"logging"`
	Labels       map[string]string `json:"labels"`
	Environment  map[string]string `json:"environment"`
}

type composeMount struct {
	Type   string `json:"type"`
	Source string `json:"source"`
	Target string `json:"target"`
}

type composeLogging struct {
	Driver  string            `json:"driver"`
	Options map[string]string `json:"options"`
}

type composeNetwork struct {
	Name     string `json:"name"`
	Internal bool   `json:"internal"`
}

type composeVolume struct {
	Name string `json:"name"`
}

// Compose returns the hardened Compose file (JSON) for a module whose image
// is pinned to image, a reference with a digest ("repo@sha256:…") or an
// image ID ("sha256:…"). It refuses a database the supervisor cannot set up
// yet and an image reference without a digest.
func Compose(m *manifest.Manifest, image string) ([]byte, error) {
	if err := checkDatabase(m); err != nil {
		return nil, err
	}
	if !pinned(image) {
		return nil, fmt.Errorf("image %q is not pinned to a digest", image)
	}
	mem := int64(m.Resources.MemoryMB) * 1024 * 1024
	svc := composeService{
		Image:        image,
		User:         moduleUser,
		ReadOnly:     true,
		CapDrop:      []string{"ALL"},
		SecurityOpt:  []string{"no-new-privileges:true"},
		PidsLimit:    256,
		Init:         true,
		MemLimit:     mem,
		MemswapLimit: mem,
		CPUs:         m.Resources.CPU,
		Tmpfs:        []string{"/tmp:size=16m,noexec,nosuid,nodev"},
		Networks:     []string{Network(m.ID)},
		Restart:      "unless-stopped",
		Logging: composeLogging{
			Driver:  "json-file",
			Options: map[string]string{"max-size": "10m", "max-file": "3"},
		},
		Labels: map[string]string{
			"org.vereinos.module":  m.ID,
			"org.vereinos.version": m.Version,
		},
		Environment: map[string]string{
			"VOS_MODULE_ID":      m.ID,
			"VOS_MODULE_VERSION": m.Version,
		},
	}
	f := composeFile{
		Name:     Project(m.ID),
		Services: map[string]composeService{m.ID: svc},
		Networks: map[string]composeNetwork{
			Network(m.ID): {Name: Network(m.ID), Internal: !m.Egress},
		},
	}
	if m.Database == "sqlite" {
		svc.Volumes = []composeMount{{Type: "volume", Source: "data", Target: "/data"}}
		f.Services[m.ID] = svc
		f.Volumes = map[string]composeVolume{"data": {Name: Volume(m.ID)}}
	}
	out, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// pinned reports whether ref names an image by digest or by image ID.
func pinned(ref string) bool {
	if digestPattern.MatchString(ref) {
		return true
	}
	i := strings.LastIndex(ref, "@")
	return i > 0 && digestPattern.MatchString(ref[i+1:])
}

// checkDatabase refuses a database the supervisor cannot set up yet.
func checkDatabase(m *manifest.Manifest) error {
	if m.Database == "postgres" {
		return usagef("module %s: database \"postgres\" is not supported by the supervisor yet; use \"sqlite\" or none", m.ID)
	}
	return nil
}

// downStub returns the Compose file (JSON) remove passes with -f when the
// module's compose.json is gone. Compose then never looks for a compose
// file or .env elsewhere: `down --remove-orphans` finds the containers by
// the project label and removes the module network. Compose removes only
// networks a service uses, hence the service; it has scale 0 and is never
// created, its image is never pulled.
func downStub(id string) ([]byte, error) {
	out, err := json.MarshalIndent(map[string]any{
		"name": Project(id),
		"services": map[string]any{
			"down": map[string]any{"image": "vos-supervisor-down", "scale": 0, "networks": []string{Network(id)}},
		},
		"networks": map[string]any{Network(id): map[string]any{"name": Network(id)}},
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}
