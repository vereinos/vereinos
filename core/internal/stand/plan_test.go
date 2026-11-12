package stand

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	digestB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// prodStand is a production stand; tests change normalized copies of
// it, where imkerei is Modules[0] and kasse Modules[1].
func prodStand() Stand {
	return Stand{
		Format: Format,
		Core:   Core{Version: "2026.10.3", Schema: 36},
		Config: map[string]string{"log_level": "info", "public_url": "https://verein.example", "member_retention_years": "3", "inbox_quota_mb": "1024"},
		Modules: []Module{
			{ID: "kasse", Version: "2026.10.1", Digest: ""},
			{ID: "imkerei", Version: "2026.10.0", Digest: digestA},
		},
		Roles: []Role{{ID: "admin", Name: "Administration", Builtin: true, Rights: []string{"core.system.read"}}},
	}
}

func clone(s Stand) Stand { return normalize(s) }

func TestPlan(t *testing.T) {
	same := func(*Stand) {}
	cases := []struct {
		name         string
		target, curr func(*Stand)
		steps        []Step
		blockers     []Blocker
		notes        []Note
	}{
		{name: "same", target: same, curr: same},
		{
			name: "only config and roles",
			target: func(s *Stand) {
				s.Config["log_level"] = "debug"
				s.Config["public_url"] = "https://test.verein.example"
				s.Roles[0].Rights = []string{"a.b", "c.d"}
				s.Roles = append(s.Roles, Role{ID: "kasse", Name: "Kasse"})
			},
			curr: same,
			steps: []Step{
				{Kind: StepRoleCreate, Role: "kasse", Name: "Kasse"},
				{Kind: StepVerify},
			},
			notes: []Note{
				{NoteConfig, "config.log_level"},
				{NoteConfig, "config.public_url"},
				{NoteRoleBuiltin, "roles.admin.rights"},
			},
		},
		{
			name: "role only in the target",
			target: func(s *Stand) {
				s.Roles = append(s.Roles, Role{ID: "kasse", Name: "Kasse", Rights: []string{"kasse.write", "core.members.read"}})
			},
			curr: same,
			steps: []Step{
				{Kind: StepRoleCreate, Role: "kasse", Name: "Kasse", Add: []string{"core.members.read", "kasse.write"}},
				{Kind: StepVerify},
			},
		},
		{
			name: "role name and rights differ",
			target: func(s *Stand) {
				s.Roles = append(s.Roles,
					Role{ID: "kasse", Name: "Kassenwart", Rights: []string{"kasse.read", "core.members.read", "b.b"}},
					Role{ID: "jugend", Name: "Jugend", Rights: []string{"a.a"}},
					Role{ID: "same", Name: "Gleich", Rights: []string{"a.a"}})
			},
			curr: func(s *Stand) {
				s.Roles = append(s.Roles,
					Role{ID: "kasse", Name: "Kasse", Rights: []string{"kasse.write", "core.members.read", "a.a"}},
					Role{ID: "jugend", Name: "Jugendwart", Rights: []string{"a.a"}},
					Role{ID: "same", Name: "Gleich", Rights: []string{"a.a"}})
			},
			steps: []Step{
				{Kind: StepRoleUpdate, Role: "jugend", Name: "Jugend"},
				{Kind: StepRoleUpdate, Role: "kasse", Name: "Kassenwart", Add: []string{"b.b", "kasse.read"}, Remove: []string{"a.a", "kasse.write"}},
				{Kind: StepVerify},
			},
		},
		{
			name:   "role only in production",
			target: same,
			curr: func(s *Stand) {
				s.Roles = append(s.Roles, Role{ID: "kasse", Name: "Kasse", Rights: []string{"a.a"}})
			},
			notes: []Note{{NoteRoleOnlyCurrent, "roles.kasse"}},
		},
		{
			name: "built-in roles only notes",
			target: func(s *Stand) {
				s.Roles[0].Name, s.Roles[0].Rights = "Admin", []string{"x.y"}
				s.Roles = append(s.Roles, Role{ID: "neu", Name: "Neu", Builtin: true}, Role{ID: "flag", Name: "Flag", Builtin: true}, Role{ID: "own", Name: "Own"})
			},
			curr: func(s *Stand) {
				s.Roles = append(s.Roles, Role{ID: "flag", Name: "Flag"}, Role{ID: "own", Name: "Own", Builtin: true, Rights: []string{"a.a"}})
			},
			notes: []Note{
				{NoteRoleBuiltin, "roles.admin.name"},
				{NoteRoleBuiltin, "roles.admin.rights"},
				{NoteRoleBuiltin, "roles.flag.builtin"},
				{NoteRoleBuiltin, "roles.neu"},
				{NoteRoleBuiltin, "roles.own.builtin"},
				{NoteRoleBuiltin, "roles.own.rights"},
			},
		},
		{
			name: "programs and roles",
			target: func(s *Stand) {
				s.Modules[1].Version = "2026.11.0"
				s.Roles = append(s.Roles, Role{ID: "b-role", Name: "B"}, Role{ID: "a-role", Name: "A"}, Role{ID: "upd", Name: "U2"})
			},
			curr: func(s *Stand) { s.Roles = append(s.Roles, Role{ID: "upd", Name: "U"}) },
			steps: []Step{
				{Kind: StepBackup},
				{Kind: StepModuleUpdate, Module: "kasse", From: "2026.10.1", To: "2026.11.0"},
				{Kind: StepRoleCreate, Role: "a-role", Name: "A"},
				{Kind: StepRoleCreate, Role: "b-role", Name: "B"},
				{Kind: StepRoleUpdate, Role: "upd", Name: "U2"},
				{Kind: StepVerify},
			},
		},
		{
			name: "invalid rights or new role ids",
			target: func(s *Stand) {
				s.Roles = append(s.Roles, Role{ID: "kasse", Name: "K", Rights: []string{"x y; rm"}}, Role{ID: "9neu", Name: "N"}, Role{ID: "rights", Name: "R"})
			},
			curr:     same,
			blockers: []Blocker{{Code: BlockInvalidID, Side: SideTarget}, {Code: BlockInvalidID}, {Code: BlockInvalidID, Side: SideTarget}},
		},
		{
			name: "full order",
			target: func(s *Stand) {
				s.Core = Core{Version: "2026.11.1", Schema: 37}
				s.Modules[0].Version, s.Modules[0].Digest = "2026.11.0", digestB
				s.Modules = append(s.Modules, Module{ID: "chat", Version: "2026.11.0"}, Module{ID: "aaa", Version: "2026.11.2"})
			},
			curr: same,
			steps: []Step{
				{Kind: StepBackup},
				{Kind: StepCoreUpdate, From: "2026.10.3", To: "2026.11.1"},
				{Kind: StepModuleUpdate, Module: "imkerei", From: "2026.10.0", To: "2026.11.0"},
				{Kind: StepModuleInstall, Module: "aaa", To: "2026.11.2"},
				{Kind: StepModuleInstall, Module: "chat", To: "2026.11.0"},
				{Kind: StepVerify},
			},
		},
		{
			name: "module updates only",
			target: func(s *Stand) {
				s.Modules[1].Version = "2026.11.0"
				s.Modules[0].Version = "2026.10.10"
			},
			curr: same,
			steps: []Step{
				{Kind: StepBackup},
				{Kind: StepModuleUpdate, Module: "imkerei", From: "2026.10.0", To: "2026.10.10"},
				{Kind: StepModuleUpdate, Module: "kasse", From: "2026.10.1", To: "2026.11.0"},
				{Kind: StepVerify},
			},
		},
		{
			name:   "module only in production",
			target: func(s *Stand) { s.Modules = s.Modules[:1] },
			curr:   same,
			notes:  []Note{{NoteOnlyCurrent, "modules.kasse"}},
		},
		{
			name:     "core downgrade",
			target:   func(s *Stand) { s.Core.Version = "2026.9.9" },
			curr:     same,
			blockers: []Blocker{{Code: BlockDowngrade, From: "2026.10.3", To: "2026.9.9"}},
		},
		{
			name:     "module downgrade",
			target:   func(s *Stand) { s.Modules[0].Version = "2026.9.0" },
			curr:     same,
			blockers: []Blocker{{Code: BlockDowngrade, Module: "imkerei", From: "2026.10.0", To: "2026.9.0"}},
		},
		{
			name:     "digest differs",
			target:   func(s *Stand) { s.Modules[0].Digest = digestB },
			curr:     same,
			blockers: []Blocker{{Code: BlockDigestDiffers, Module: "imkerei", From: "2026.10.0", To: "2026.10.0"}},
		},
		{
			name:   "one digest unknown",
			target: func(s *Stand) { s.Modules[0].Digest = "" },
			curr:   same,
		},
		{
			name:     "schema differs",
			target:   func(s *Stand) { s.Core.Schema = 37 },
			curr:     same,
			blockers: []Blocker{{Code: BlockSchemaDiffers, From: "2026.10.3", To: "2026.10.3"}},
		},
		{
			name:   "newer core with other schema",
			target: func(s *Stand) { s.Core = Core{Version: "2026.11.0", Schema: 40} },
			curr:   same,
			steps: []Step{
				{Kind: StepBackup},
				{Kind: StepCoreUpdate, From: "2026.10.3", To: "2026.11.0"},
				{Kind: StepVerify},
			},
		},
		{
			name:     "core not a release",
			target:   func(s *Stand) { s.Core.Version = "dev+abc" },
			curr:     same,
			blockers: []Blocker{{Code: BlockNotARelease, Side: SideTarget}},
		},
		{
			name:     "current module not a release",
			target:   func(s *Stand) { s.Modules[1].Version = "2026.11.0" },
			curr:     func(s *Stand) { s.Modules[1].Version = "dev+abc" },
			blockers: []Blocker{{Code: BlockNotARelease, Module: "kasse", Side: SideCurrent}},
		},
		{
			name: "shell characters in versions",
			target: func(s *Stand) {
				s.Core.Version = "2026.11.0; rm -rf /"
				s.Modules = append(s.Modules, Module{ID: "chat", Version: "2026.11.0$(id)"})
				s.Modules[0].Version = "2026.11.0\n sudo x"
			},
			curr: same,
			blockers: []Blocker{
				{Code: BlockNotARelease, Side: SideTarget},
				{Code: BlockNotARelease, Module: "chat", Side: SideTarget},
				{Code: BlockNotARelease, Module: "imkerei", Side: SideTarget},
			},
		},
		{
			name: "leading zeros and odd versions",
			target: func(s *Stand) {
				s.Core.Version = "2026.010.3"
				s.Modules[1].Version = "2026.13.0"
				s.Modules[0].Version = "v2026.11.0"
			},
			curr: same,
			blockers: []Blocker{
				{Code: BlockNotARelease, Side: SideTarget},
				{Code: BlockNotARelease, Module: "imkerei", Side: SideTarget},
				{Code: BlockNotARelease, Module: "kasse", Side: SideTarget},
			},
		},
		{
			name: "control characters in a role name",
			target: func(s *Stand) {
				s.Core.Version = "2026.11.0"
				s.Roles[0].Name = "Admin\u202e\x1b[2J`id`"
			},
			curr: same,
			steps: []Step{
				{Kind: StepBackup},
				{Kind: StepCoreUpdate, From: "2026.10.3", To: "2026.11.0"},
				{Kind: StepVerify},
			},
			notes: []Note{{NoteRoleBuiltin, "roles.admin.name"}},
		},
		{
			name:     "modules unknown in target",
			target:   func(s *Stand) { s.Modules = nil },
			curr:     same,
			blockers: []Blocker{{Code: BlockModulesUnknown, Side: SideTarget}},
		},
		{
			name:   "modules unknown on both sides",
			target: func(s *Stand) { s.Modules = nil },
			curr:   func(s *Stand) { s.Modules = nil },
			blockers: []Blocker{
				{Code: BlockModulesUnknown, Side: SideTarget},
				{Code: BlockModulesUnknown, Side: SideCurrent},
			},
		},
		{
			name:     "no modules is not unknown",
			target:   func(s *Stand) { s.Modules = []Module{} },
			curr:     func(s *Stand) { s.Modules = []Module{} },
			blockers: nil,
		},
		{
			name: "blockers hide steps, notes stay",
			target: func(s *Stand) {
				s.Core.Version = "2026.11.0"
				s.Modules[1].Version = "2026.9.0"
				s.Config["log_level"] = "debug"
			},
			curr:     func(s *Stand) { s.Modules = append(s.Modules, Module{ID: "chat", Version: "2026.1.0"}) },
			blockers: []Blocker{{Code: BlockDowngrade, Module: "kasse", From: "2026.10.1", To: "2026.9.0"}},
			notes:    []Note{{NoteConfig, "config.log_level"}, {NoteOnlyCurrent, "modules.chat"}},
		},
		{
			name: "transportable configuration",
			target: func(s *Stand) {
				s.Config["member_retention_years"] = "10"
				s.Config["inbox_quota_mb"] = "1048576"
				s.Modules[1].Version = "2026.11.0"
				s.Core.Version = "2026.11.0"
			},
			curr: same,
			steps: []Step{
				{Kind: StepBackup},
				{Kind: StepCoreUpdate, From: "2026.10.3", To: "2026.11.0"},
				{Kind: StepConfigSet, Key: "inbox_quota_mb", From: "1024", To: "1048576"},
				{Kind: StepConfigSet, Key: "member_retention_years", From: "3", To: "10"},
				{Kind: StepModuleUpdate, Module: "kasse", From: "2026.10.1", To: "2026.11.0"},
				{Kind: StepVerify},
			},
		},
		{
			name:   "shorter retention",
			target: func(s *Stand) { s.Config["member_retention_years"] = "0" },
			curr:   same,
			steps: []Step{
				{Kind: StepBackup},
				{Kind: StepConfigSet, Key: "member_retention_years", From: "3", To: "0"},
				{Kind: StepVerify},
			},
			notes: []Note{{NoteRetentionShorter, "config.member_retention_years"}},
		},
		{
			name: "smaller quota and roles",
			target: func(s *Stand) {
				s.Config["inbox_quota_mb"] = "1"
				s.Roles = append(s.Roles, Role{ID: "kasse", Name: "Kasse"})
			},
			curr: same,
			steps: []Step{
				{Kind: StepBackup},
				{Kind: StepConfigSet, Key: "inbox_quota_mb", From: "1024", To: "1"},
				{Kind: StepRoleCreate, Role: "kasse", Name: "Kasse"},
				{Kind: StepVerify},
			},
		},
		{
			name: "instance values stay notes",
			target: func(s *Stand) {
				s.Config["log_level"] = "debug"
				s.Config["public_url"] = "https://test.verein.example"
			},
			curr:  same,
			notes: []Note{{NoteConfig, "config.log_level"}, {NoteConfig, "config.public_url"}},
		},
		{
			name: "invalid configuration values",
			target: func(s *Stand) {
				s.Config["member_retention_years"] = "011"
				s.Config["inbox_quota_mb"] = "0"
			},
			curr: same,
			blockers: []Blocker{
				{Code: BlockInvalidConfigValue, Side: SideTarget, Key: "inbox_quota_mb"},
				{Code: BlockInvalidConfigValue, Side: SideTarget, Key: "member_retention_years"},
			},
		},
		{
			name:     "retention out of range",
			target:   func(s *Stand) { s.Config["member_retention_years"] = "11" },
			curr:     same,
			blockers: []Blocker{{Code: BlockInvalidConfigValue, Side: SideTarget, Key: "member_retention_years"}},
		},
		{
			name:     "not a number in production",
			target:   same,
			curr:     func(s *Stand) { s.Config["member_retention_years"] = "abc" },
			blockers: []Blocker{{Code: BlockInvalidConfigValue, Side: SideCurrent, Key: "member_retention_years"}},
		},
		{
			name:     "shell characters in a value",
			target:   func(s *Stand) { s.Config["member_retention_years"] = "2; rm -rf /" },
			curr:     same,
			blockers: []Blocker{{Code: BlockInvalidConfigValue, Side: SideTarget, Key: "member_retention_years"}},
		},
		{
			name:     "key missing on one side",
			target:   func(s *Stand) { delete(s.Config, "inbox_quota_mb") },
			curr:     same,
			blockers: []Blocker{{Code: BlockInvalidConfigValue, Side: SideTarget, Key: "inbox_quota_mb"}},
		},
		{
			name: "blocked plan keeps the warning",
			target: func(s *Stand) {
				s.Config["member_retention_years"] = "1"
				s.Modules[0].Version = "2026.9.0"
			},
			curr:     same,
			blockers: []Blocker{{Code: BlockDowngrade, Module: "imkerei", From: "2026.10.0", To: "2026.9.0"}},
			notes:    []Note{{NoteRetentionShorter, "config.member_retention_years"}},
		},
		{
			name: "invalid ids from elsewhere than Decode",
			target: func(s *Stand) {
				s.Modules = append(s.Modules, Module{ID: "x; rm -rf /", Version: "2026.11.0"})
				s.Config["Bad Key"] = "1"
			},
			curr: same,
			blockers: []Blocker{
				{Code: BlockInvalidID, Side: SideTarget},
				{Code: BlockInvalidID},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target, current := clone(prodStand()), clone(prodStand())
			tc.target(&target)
			tc.curr(&current)
			before := string(Encode(target)) + string(Encode(current))
			got := Plan(target, current)
			want := Result{Steps: tc.steps, Blockers: tc.blockers, Notes: tc.notes}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("Plan =\n%+v\nwant\n%+v", got, want)
			}
			if again := Plan(target, current); !reflect.DeepEqual(again, got) {
				t.Fatalf("not deterministic: %+v", again)
			}
			if after := string(Encode(target)) + string(Encode(current)); after != before {
				t.Fatal("Plan changed a stand")
			}
			for _, s := range got.Steps {
				for _, v := range []string{s.From, s.To} {
					if s.Kind == StepConfigSet {
						if _, ok := ConfigValue(s.Key, v); !ok {
							t.Errorf("step %+v: value %q", s, v)
						}
					} else if v != "" && !IsRelease(v) {
						t.Errorf("step %+v: version %q", s, v)
					}
				}
				if (s.Module != "" && !IsID(s.Module)) || (s.Role != "" && !IsID(s.Role)) {
					t.Errorf("step %+v: id", s)
				}
				for _, r := range append(slices.Clone(s.Add), s.Remove...) {
					if !IsRight(r) {
						t.Errorf("step %+v: right %q", s, r)
					}
				}
			}
			for _, n := range got.Notes {
				if strings.ContainsAny(n.Path, " \x1b\u202e`$;\n") {
					t.Errorf("note path %q", n.Path)
				}
			}
		})
	}
}

func TestConfigValue(t *testing.T) {
	cases := []struct {
		key, v string
		n      int
		ok     bool
	}{
		{"member_retention_years", "0", 0, true},
		{"member_retention_years", "10", 10, true},
		{"member_retention_years", "11", 0, false},
		{"member_retention_years", "011", 0, false},
		{"member_retention_years", "-1", 0, false},
		{"member_retention_years", "+2", 0, false},
		{"member_retention_years", " 2", 0, false},
		{"member_retention_years", "2.0", 0, false},
		{"member_retention_years", "abc", 0, false},
		{"member_retention_years", "", 0, false},
		{"inbox_quota_mb", "0", 0, false},
		{"inbox_quota_mb", "1", 1, true},
		{"inbox_quota_mb", "1048576", 1 << 20, true},
		{"inbox_quota_mb", "1048577", 0, false},
		{"inbox_quota_mb", "99999999999", 0, false},
		{"log_level", "1", 0, false},
	}
	for _, tc := range cases {
		if n, ok := ConfigValue(tc.key, tc.v); n != tc.n || ok != tc.ok {
			t.Errorf("ConfigValue(%q, %q) = %d, %v", tc.key, tc.v, n, ok)
		}
	}
	keys := TransportableConfig()
	if len(keys) != 2 || keys[0].Key != "inbox_quota_mb" || keys[1].Key != "member_retention_years" {
		t.Fatalf("TransportableConfig = %+v", keys)
	}
	keys[0].Max = 0
	if TransportableConfig()[0].Max != MaxInboxQuotaMB {
		t.Fatal("TransportableConfig shares its list")
	}
}

func TestIsRelease(t *testing.T) {
	cases := map[string]bool{
		"2026.1.0":          true,
		"2026.12.15":        true,
		"2099.10.123":       true,
		"2026.0.1":          false,
		"2026.13.1":         false,
		"2026.01.1":         false,
		"2026.1.01":         false,
		"1999.1.0":          false,
		"2026.1":            false,
		"2026.1.0.1":        false,
		"dev+abc":           false,
		"2026.1.0-rc1":      false,
		"2026.1.0 ":         false,
		"":                  false,
		"2026.1.1234567890": false,
	}
	for v, want := range cases {
		if got := IsRelease(v); got != want {
			t.Errorf("IsRelease(%q) = %v", v, got)
		}
	}
}
