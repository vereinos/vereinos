package manifest

import (
	"errors"
	"strings"
	"testing"
)

func TestContract(t *testing.T) {
	withContract := func(field string) string {
		return strings.Replace(valid, `"egress": false`, `"egress": false, `+field, 1)
	}
	cases := []struct {
		name, raw string
		want      int
		tooNew    bool
		invalid   bool
	}{
		{name: "absent", raw: valid, want: 1},
		{name: "1", raw: withContract(`"contract": 1`), want: 1},
		{name: "1 with spaces", raw: withContract(`"contract" :  1 `), want: 1},
		{name: "2", raw: withContract(`"contract": 2`), want: 2},
		{name: "2 with capabilities", raw: withContract(`"contract": 2, "capabilities": ["offline"]`), want: 2},
		{name: "3", raw: withContract(`"contract": 3`), want: 3},
		{name: "4", raw: withContract(`"contract": 4`), tooNew: true},
		{name: "99", raw: withContract(`"contract": 99`), tooNew: true},
		{name: "beyond int", raw: withContract(`"contract": 99999999999999999999999`), tooNew: true},
		{name: "99 with unknown field", raw: withContract(`"contract": 99, "connections": [{"kind": "http"}]`), tooNew: true},
		{name: "99 with unknown permission", raw: strings.Replace(withContract(`"contract": 99`), `"core.members.read"`, `"core.connections.manage"`, 1), tooNew: true},
		{name: "0", raw: withContract(`"contract": 0`), invalid: true},
		{name: "-1", raw: withContract(`"contract": -1`), invalid: true},
		{name: "string", raw: withContract(`"contract": "1"`), invalid: true},
		{name: "fraction", raw: withContract(`"contract": 1.5`), invalid: true},
		{name: "exponent", raw: withContract(`"contract": 1e0`), invalid: true},
		{name: "null", raw: withContract(`"contract": null`), invalid: true},
		{name: "1 with unknown field", raw: withContract(`"contract": 1, "connections": []`), invalid: true},
		{name: "1 with capabilities", raw: withContract(`"contract": 1, "capabilities": ["offline"]`), invalid: true},
		{name: "absent with capabilities", raw: withContract(`"capabilities": ["offline"]`), invalid: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, parse := range []struct {
				name string
				f    func([]byte) (*Manifest, error)
			}{
				{"Parse", Parse},
				{"ParseInstalled", func(b []byte) (*Manifest, error) { m, _, err := ParseInstalled(b); return m, err }},
			} {
				m, err := parse.f([]byte(tc.raw))
				switch {
				case tc.tooNew:
					if !errors.Is(err, ErrContractTooNew) || strings.Contains(err.Error(), "unknown field") {
						t.Fatalf("%s: want ErrContractTooNew, got %v", parse.name, err)
					}
					if !strings.Contains(err.Error(), "needs a newer VereinOS (contract ") || !strings.Contains(err.Error(), "this core knows 3)") {
						t.Fatalf("%s: message %q", parse.name, err)
					}
				case tc.invalid:
					if err == nil || errors.Is(err, ErrContractTooNew) {
						t.Fatalf("%s: want invalid, got %v", parse.name, err)
					}
				default:
					if err != nil || m.ContractNumber() != tc.want {
						t.Fatalf("%s: got %v, %v", parse.name, m, err)
					}
				}
			}
		})
	}
}
