package stand

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

const digestA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// sorted is the file of unsorted() and of sample().
const sorted = `{
  "format": "vereinos-stand/2",
  "core": {
    "version": "2026.11.0",
    "schema": 42
  },
  "config": {
    "log_level": "info",
    "public_url": "https://verein.example"
  },
  "modules": [
    {
      "id": "imkerei",
      "version": "2026.10.0",
      "digest": "` + digestA + `"
    },
    {
      "id": "kasse",
      "version": "2026.10.1",
      "digest": ""
    }
  ],
  "roles": [
    {
      "id": "admin",
      "name": "Administration",
      "builtin": true,
      "rights": [
        "core.members.read",
        "core.system.read"
      ]
    },
    {
      "id": "kasse",
      "name": "Kasse & <Bank>",
      "builtin": false,
      "rights": []
    }
  ],
  "departments": [
    {
      "key": "fussball",
      "name": "Fußball",
      "parent": "",
      "fee_types": [
        {
          "key": "erwachsene",
          "name": "Erwachsene"
        },
        {
          "key": "jugend",
          "name": "Jugend"
        }
      ]
    },
    {
      "key": "fussball-a",
      "name": "A-Jugend",
      "parent": "fussball",
      "fee_types": []
    }
  ],
  "groups": [
    {
      "key": "helfer",
      "name": "Helfer",
      "kind": "manual",
      "rule": [],
      "roles": []
    },
    {
      "key": "jugend",
      "name": "Jugend <alle>",
      "kind": "rule",
      "rule": [
        {
          "department": "fussball",
          "subtree": false,
          "fee_type": "jugend"
        },
        {
          "department": "fussball-a",
          "subtree": true,
          "fee_type": ""
        }
      ],
      "roles": [
        "admin",
        "kasse"
      ]
    }
  ]
}
`

func sample() Stand {
	return Stand{
		Core:   Core{Version: "2026.11.0", Schema: 42},
		Config: map[string]string{"public_url": "https://verein.example", "log_level": "info"},
		Modules: []Module{
			{ID: "kasse", Version: "2026.10.1"},
			{ID: "imkerei", Version: "2026.10.0", Digest: digestA},
		},
		Roles: []Role{
			{ID: "kasse", Name: "Kasse & <Bank>"},
			{ID: "admin", Name: "Administration", Builtin: true, Rights: []string{"core.system.read", "core.members.read", "core.system.read"}},
		},
		Departments: []Department{
			{Key: "fussball-a", Name: "A-Jugend", Parent: "fussball"},
			{Key: "fussball", Name: "Fußball", FeeTypes: []FeeType{{Key: "jugend", Name: "Jugend"}, {Key: "erwachsene", Name: "Erwachsene"}}},
		},
		Groups: []Group{
			{Key: "jugend", Name: "Jugend <alle>", Kind: KindRule, Roles: []string{"kasse", "admin"},
				Rule: []RuleLine{{Department: "fussball-a", Subtree: true}, {Department: "fussball", FeeType: "jugend"}}},
			{Key: "helfer", Name: "Helfer", Kind: KindManual},
		},
	}
}

func TestEncode(t *testing.T) {
	sortedIn := sample()
	slices.Reverse(sortedIn.Modules)
	slices.Reverse(sortedIn.Roles)
	slices.Reverse(sortedIn.Departments)
	slices.Reverse(sortedIn.Groups)
	cases := []struct {
		name string
		in   Stand
		want string
	}{
		{"unsorted", sample(), sorted},
		{"sorted", sortedIn, sorted},
		{"no supervisor", Stand{Format: "other", Core: Core{Version: "dev"}}, `{
  "format": "vereinos-stand/2",
  "core": {
    "version": "dev",
    "schema": 0
  },
  "config": {},
  "modules": null,
  "roles": [],
  "departments": [],
  "groups": []
}
`},
		{"no modules", Stand{Modules: []Module{}}, `{
  "format": "vereinos-stand/2",
  "core": {
    "version": "",
    "schema": 0
  },
  "config": {},
  "modules": [],
  "roles": [],
  "departments": [],
  "groups": []
}
`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Encode(tc.in)
			if string(got) != tc.want {
				t.Fatalf("Encode:\n%s\nwant:\n%s", got, tc.want)
			}
			s, err := Decode(got)
			if err != nil {
				t.Fatal(err)
			}
			if again := Encode(s); !bytes.Equal(again, got) {
				t.Fatalf("Encode(Decode(Encode)) differs:\n%s", again)
			}
		})
	}
}

func TestEncodeKeepsInput(t *testing.T) {
	in := sample()
	Encode(in)
	if in.Modules[0].ID != "kasse" || in.Roles[1].Rights[0] != "core.system.read" || in.Format != "" ||
		in.Groups[0].Rule[0].Department != "fussball-a" || in.Departments[1].FeeTypes[0].Key != "jugend" {
		t.Fatalf("Encode changed its input: %+v", in)
	}
}

func TestDecodeRefuses(t *testing.T) {
	valid := Encode(sample())
	cases := []struct {
		name string
		data string
		want error
	}{
		{"other format", strings.Replace(string(valid), Format, "vereinos-stand/3", 1), ErrFormat},
		{"format 1 with structure", strings.Replace(string(valid), Format, FormatV1, 1), nil},
		{"no format", `{"core": {"version": "x", "schema": 1}}`, ErrFormat},
		{"too large", string(valid) + strings.Repeat(" ", MaxSize), ErrTooLarge},
		{"unknown field", strings.Replace(string(valid), `"schema": 42`, `"schema": 42, "host": "srv1"`, 1), nil},
		{"unknown top field", strings.Replace(string(valid), `"core": {`, `"generated_at": "now", "core": {`, 1), nil},
		{"trailing data", string(valid) + "{}", nil},
		{"not JSON", "format: vereinos-stand/1", nil},
		{"duplicate module", strings.Replace(string(valid), `"id": "kasse",
      "version"`, `"id": "imkerei",
      "version"`, 1), nil},
		{"duplicate role", strings.Replace(string(valid), `"id": "kasse",
      "name"`, `"id": "admin",
      "name"`, 1), nil},
		{"role without id", strings.Replace(string(valid), `"id": "kasse",
      "name"`, `"id": "",
      "name"`, 1), nil},
		{"id with a dot", strings.Replace(string(valid), `"id": "kasse",
      "name"`, `"id": "kas.se",
      "name"`, 1), nil},
		{"id with escape", strings.Replace(string(valid), `"id": "kasse",
      "version"`, `"id": "\u001b[2Jkasse",
      "version"`, 1), nil},
		{"config key", strings.Replace(string(valid), `"log_level"`, `"Log Level"`, 1), nil},
		{"wrong type", strings.Replace(string(valid), `"schema": 42`, `"schema": "42"`, 1), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.data == string(valid) {
				t.Fatal("the case changed nothing")
			}
			_, err := Decode([]byte(tc.data))
			if err == nil {
				t.Fatal("Decode accepted it")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("err %v, want %v", err, tc.want)
			}
		})
	}
	if _, err := Decode(valid); err != nil {
		t.Fatalf("valid file: %v", err)
	}
}

// C1 controls, DEL, bidi and other format characters could steer the
// terminal that shows a stand or a diff; encoding/json lets them through.
func TestEncodeEscapesControls(t *testing.T) {
	in := sample()
	in.Roles[0].Name = "\u009b2K\u202eevil\u007f\u2069\U000e0041"
	in.Config["log_level"] = "\u0085info"
	data := Encode(in)
	for _, r := range string(data) {
		if r >= 0x7f && (r <= 0x9f || r == 0x202e || r == 0x2069 || r == 0xe0041) {
			t.Fatalf("raw %U in\n%s", r, data)
		}
	}
	for _, want := range []string{`"name": "\u009b2K\u202eevil\u007f\u2069\udb40\udc41"`, `"log_level": "\u0085info"`} {
		if !bytes.Contains(data, []byte(want)) {
			t.Fatalf("no %s in\n%s", want, data)
		}
	}
	out, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if out.Roles[1].Name != in.Roles[0].Name || !bytes.Equal(Encode(out), data) {
		t.Fatalf("round trip: %q\n%s", out.Roles[1].Name, Encode(out))
	}
}

// Decode names the value it refuses, so a hand-edited file is quick to fix.
func TestDecodeNamesTheValue(t *testing.T) {
	valid := string(Encode(sample()))
	for bad, want := range map[string]string{
		strings.Replace(valid, `"log_level"`, `"Log Level"`, 1): `configuration key "Log Level"`,
		strings.Replace(valid, `"id": "kasse",
      "name"`, `"id": "kas.se",
      "name"`, 1): `role id "kas.se"`,
	} {
		if _, err := Decode([]byte(bad)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v, want %s", err, want)
		}
	}
}

func TestDiff(t *testing.T) {
	cases := []struct {
		name   string
		change func(*Stand)
		want   []string
	}{
		{"same", func(*Stand) {}, nil},
		{"same, other order", func(s *Stand) { slices.Reverse(s.Modules); slices.Reverse(s.Roles[1].Rights) }, nil},
		{"core version", func(s *Stand) { s.Core.Version = "2026.12.0" }, []string{`~ core.version: "2026.11.0" -> "2026.12.0"`}},
		{"schema", func(s *Stand) { s.Core.Schema = 43 }, []string{`~ core.schema: 42 -> 43`}},
		{"config value", func(s *Stand) { s.Config["public_url"] = "https://prod.example" },
			[]string{`~ config.public_url: "https://verein.example" -> "https://prod.example"`}},
		{"config key only in a", func(s *Stand) { delete(s.Config, "log_level") }, []string{`- config.log_level: "info"`}},
		{"config key only in b", func(s *Stand) { s.Config["tls"] = "acme" }, []string{`+ config.tls: "acme"`}},
		{"module only in a", func(s *Stand) { s.Modules = s.Modules[1:] },
			[]string{`- modules.kasse: {"version":"2026.10.1","digest":""}`}},
		{"module only in b", func(s *Stand) { s.Modules = append(s.Modules, Module{ID: "chat", Version: "2026.11.0"}) },
			[]string{`+ modules.chat: {"version":"2026.11.0","digest":""}`}},
		{"module version", func(s *Stand) { s.Modules[0].Version = "2026.11.0" },
			[]string{`~ modules.kasse.version: "2026.10.1" -> "2026.11.0"`}},
		{"module digest", func(s *Stand) { s.Modules[1].Digest = "sha256:bb" },
			[]string{`~ modules.imkerei.digest: "` + digestA + `" -> "sha256:bb"`}},
		{"no supervisor in b", func(s *Stand) { s.Modules = nil }, []string{
			`~ modules: ["imkerei","kasse"] -> null`,
			`- modules.imkerei: {"version":"2026.10.0","digest":"` + digestA + `"}`,
			`- modules.kasse: {"version":"2026.10.1","digest":""}`,
		}},
		{"role only in a", func(s *Stand) { s.Roles = s.Roles[1:] },
			[]string{`- roles.kasse: {"name":"Kasse & <Bank>","builtin":false,"rights":[]}`}},
		{"role only in b", func(s *Stand) {
			s.Roles = append(s.Roles, Role{ID: "vorstand", Name: "Vorstand", Rights: []string{"core.club.write"}})
		},
			[]string{`+ roles.vorstand: {"name":"Vorstand","builtin":false,"rights":["core.club.write"]}`}},
		{"role name and builtin", func(s *Stand) { s.Roles[0].Name = "Kasse"; s.Roles[0].Builtin = true }, []string{
			`~ roles.kasse.builtin: false -> true`,
			`~ roles.kasse.name: "Kasse & <Bank>" -> "Kasse"`,
		}},
		{"control and format characters", func(s *Stand) {
			s.Roles[0].Name = "\u009b2K\u202eevil\u007f\u00ad\U000e0041"
			s.Roles[1].Rights = append(s.Roles[1].Rights, "core.roles.write\u2066")
		}, []string{
			`+ roles.admin.rights: "core.roles.write\u2066"`,
			`~ roles.kasse.name: "Kasse & <Bank>" -> "\u009b2K\u202eevil\u007f\u00ad\udb40\udc41"`,
		}},
		{"rights added and removed", func(s *Stand) { s.Roles[1].Rights = []string{"core.system.read", "core.roles.read", "core.ai.manage"} }, []string{
			`- roles.admin.rights: "core.members.read"`,
			`+ roles.admin.rights: "core.ai.manage"`,
			`+ roles.admin.rights: "core.roles.read"`,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := sample()
			tc.change(&b)
			var got []string
			for _, c := range Diff(sample(), b) {
				got = append(got, c.String())
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("Diff:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}
