package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/sdk/vosconform"
)

const withGuestRights = `{
  "id": "xx",
  "version": "2026.11.0",
  "name": {"en": "X"},
  "image": "ghcr.io/vereinos/vereinos-xx",
  "permissions": ["core.helpers.read"],
  "provides": {
    "rights": ["xx.lesen", "xx.helfen"],
    "guest_rights": ["xx.helfen"]
  },
  "resources": {"memory_mb": 64, "cpu": 0.5}
}`

// guestRightCases change withGuestRights; wantErr is empty for a valid
// manifest. schema is false where the editor schema cannot see the
// problem (the core checks it).
var guestRightCases = []struct {
	name, from, to, wantErr string
	schema                  bool
}{
	{"valid", "", "", "", true},
	{"without", `,
    "guest_rights": ["xx.helfen"]`, ``, "", true},
	{"not in rights", `"guest_rights": ["xx.helfen"]`, `"guest_rights": ["xx.schreiben"]`, `"xx.schreiben" is not in provides.rights`, false},
	{"core right", `"guest_rights": ["xx.helfen"]`, `"guest_rights": ["core.members.read"]`, `"core.members.read" is not in provides.rights`, false},
	{"twice", `"guest_rights": ["xx.helfen"]`, `"guest_rights": ["xx.helfen", "xx.helfen"]`, `"xx.helfen" is listed twice`, true},
	{"all rights", `"guest_rights": ["xx.helfen"]`, `"guest_rights": ["xx.helfen", "xx.lesen"]`, "at least one right of provides.rights must stay outside", false},
	{"empty", `"guest_rights": ["xx.helfen"]`, `"guest_rights": []`, "1–8 rights, got 0", true},
	{"too many", `"rights": ["xx.lesen", "xx.helfen"],
    "guest_rights": ["xx.helfen"]`, `"rights": ["xx.lesen", "xx.a1", "xx.a2", "xx.a3", "xx.a4", "xx.a5", "xx.a6", "xx.a7", "xx.a8", "xx.a9"],
    "guest_rights": ["xx.a1", "xx.a2", "xx.a3", "xx.a4", "xx.a5", "xx.a6", "xx.a7", "xx.a8", "xx.a9"]`, "1–8 rights, got 9", true},
	{"no rights", `"rights": ["xx.lesen", "xx.helfen"],`, ``, `"xx.helfen" is not in provides.rights`, false},
}

func TestGuestRights(t *testing.T) {
	for _, tc := range guestRightCases {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(withGuestRights, tc.from, tc.to, 1)
			if tc.from != "" && src == withGuestRights {
				t.Fatalf("%q not found", tc.from)
			}
			m, err := Parse([]byte(src))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if tc.name == "valid" && (!m.IsGuestRight("xx.helfen") || m.IsGuestRight("xx.lesen")) {
					t.Fatalf("guest rights = %v", m.Provides.GuestRights)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestHelpersReadPermission(t *testing.T) {
	if !CorePermissions[HelpersRead] || HelpersRead != "core.helpers.read" {
		t.Fatal("core.helpers.read is no core permission")
	}
}

// The editor schema accepts and refuses the same guest rights as the
// core, as far as a schema can tell.
func TestSchemaMatchesGuestRights(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, tc := range guestRightCases {
		if !tc.schema {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(withGuestRights, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != (tc.wantErr == "") {
				t.Fatalf("schema ok = %v, core ok = %v: %v", ok, tc.wantErr == "", problems)
			}
		})
	}
}

// ParseInstalled leaves out guest rights that break a rule and names them
// in ignored; the rest of the manifest stays (acceptance 2).
func TestParseInstalledGuestRights(t *testing.T) {
	for _, tc := range guestRightCases {
		if tc.from == "" {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			m, ignored, err := ParseInstalled([]byte(strings.Replace(withGuestRights, tc.from, tc.to, 1)))
			if err != nil {
				t.Fatalf("ParseInstalled: %v", err)
			}
			if tc.wantErr == "" {
				if len(ignored) != 0 {
					t.Fatalf("ignored = %v", ignored)
				}
				return
			}
			if m.Provides.GuestRights != nil || !slices.Equal(ignored, []string{"provides.guest_rights"}) {
				t.Fatalf("guest rights = %v, ignored = %v", m.Provides.GuestRights, ignored)
			}
			if len(m.Provides.Rights) == 0 && tc.name != "no rights" {
				t.Fatalf("rights = %v", m.Provides.Rights)
			}
			if err := m.Validate(); err != nil {
				t.Fatalf("the result does not validate: %v", err)
			}
		})
	}
}

func TestValidGuestRights(t *testing.T) {
	for _, tc := range []struct {
		name  string
		guest []string
		want  bool
	}{
		{"none", nil, true},
		{"one", []string{"xx.helfen"}, true},
		{"other module", []string{"yy.helfen"}, false},
		{"core", []string{"core.members.read"}, false},
		{"twice", []string{"xx.helfen", "xx.helfen"}, false},
		{"pattern", []string{"xx.Helfen"}, false},
		{"nine", []string{"xx.a", "xx.b", "xx.c", "xx.d", "xx.e", "xx.f", "xx.g", "xx.h", "xx.i"}, false},
	} {
		if got := ValidGuestRights("xx", tc.guest); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestValidRightName(t *testing.T) {
	for _, tc := range []struct {
		name  string
		names map[string]string
		want  bool
	}{
		{"de and en", map[string]string{"de": "Helfen", "en": "Help"}, true},
		{"without en", map[string]string{"de": "Helfen"}, false},
		{"other language", map[string]string{"de": "Helfen", "fr": "Aider"}, false},
		{"three languages", map[string]string{"de": "Helfen", "en": "Help", "fr": "Aider"}, false},
		{"bidi", map[string]string{"de": "Hel‮fen", "en": "Help"}, false},
		{"empty", map[string]string{"de": "", "en": "Help"}, false},
	} {
		if got := ValidRightName(tc.names); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// The core (validateGuestRights) and the SDK (vosconform.CheckGuestRights,
// for modules that test without the core) judge every case of the shared
// table alike.
func TestGuestRightsCoreAndSDKAgree(t *testing.T) {
	for _, tc := range guestRightCases {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte(strings.Replace(withGuestRights, tc.from, tc.to, 1))
			var m Manifest
			if err := json.Unmarshal(src, &m); err != nil {
				t.Fatal(err)
			}
			var core []string
			m.validateGuestRights(func(format string, args ...any) { core = append(core, fmt.Sprintf(format, args...)) })
			sdk := vosconform.CheckGuestRights(src)
			if (len(core) == 0) != (sdk == nil) || (len(core) == 0) != (tc.wantErr == "") {
				t.Fatalf("core %q, sdk %v, want error %q", core, sdk, tc.wantErr)
			}
			if tc.wantErr != "" && !strings.Contains(sdk.Error(), tc.wantErr) {
				t.Fatalf("sdk error %v, want %q", sdk, tc.wantErr)
			}
		})
	}
}

// MaxGuestRights is maxItems of provides.guest_rights in the editor schema.
func TestMaxGuestRightsMatchesSchema(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Provides struct {
				Properties struct {
					GuestRights struct {
						MaxItems *int `json:"maxItems"`
					} `json:"guest_rights"`
				} `json:"properties"`
			} `json:"provides"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	if got := schema.Properties.Provides.Properties.GuestRights.MaxItems; got == nil || *got != MaxGuestRights {
		t.Fatalf("schema maxItems %v, MaxGuestRights %d", got, MaxGuestRights)
	}
}
