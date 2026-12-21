package manifest

import (
	"errors"
	"strings"
	"testing"
)

func TestCapabilities(t *testing.T) {
	with := func(fields string) string {
		return strings.Replace(valid, `"egress": false`, `"egress": false, `+fields, 1)
	}
	cases := []struct {
		name, raw string
		want      []string
		wantErr   string
	}{
		{name: "absent", raw: valid},
		{name: "offline", raw: with(`"contract": 2, "capabilities": ["offline"]`), want: []string{"offline"}},
		{name: "both", raw: with(`"contract": 2, "capabilities": ["wasm", "offline"]`), want: []string{"wasm", "offline"}},
		{name: "contract 1", raw: with(`"contract": 1, "capabilities": ["offline"]`), wantErr: `needs "contract": 2`},
		{name: "no contract", raw: with(`"capabilities": ["wasm"]`), wantErr: `needs "contract": 2`},
		{name: "empty", raw: with(`"contract": 2, "capabilities": []`), wantErr: "empty list"},
		{name: "unknown", raw: with(`"contract": 2, "capabilities": ["camera"]`), wantErr: `unknown capability "camera"`},
		{name: "upper case", raw: with(`"contract": 2, "capabilities": ["Offline"]`), wantErr: "unknown capability"},
		{name: "twice", raw: with(`"contract": 2, "capabilities": ["offline", "offline"]`), wantErr: "listed twice"},
		{name: "not a list", raw: with(`"contract": 2, "capabilities": "offline"`), wantErr: "capabilities"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := Parse([]byte(tc.raw))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || errors.Is(err, ErrContractTooNew) {
					t.Fatalf("err %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(m.Capabilities, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("capabilities %q, want %q", m.Capabilities, tc.want)
			}
		})
	}
}
