package vosconform

import (
	"strings"
	"testing"
)

func TestValidateSetup(t *testing.T) {
	const base = `{"contract":"vos-setup.v1","module":"testmod","state":"open"}`
	withSteps := func(state, steps string) string {
		return `{"contract":"vos-setup.v1","module":"testmod","state":"` + state + `","steps":` + steps + `}`
	}
	tests := []struct {
		name, body, wantErr string
	}{
		{"open", base, ""},
		{"later", strings.Replace(base, "open", "later", 1), ""},
		{"dismissed", strings.Replace(base, "open", "dismissed", 1), ""},
		{"done", strings.Replace(base, "open", "done", 1), ""},
		{"open with steps", withSteps("open", `{"done":0,"total":3}`), ""},
		{"later with steps", withSteps("later", `{"done":2,"total":3}`), ""},
		{"dismissed with steps", withSteps("dismissed", `{"done":1,"total":20}`), ""},
		{"done with steps", withSteps("done", `{"done":3,"total":3}`), ""},
		{"unknown state", strings.Replace(base, "open", "Geheim", 1), "$.state"},
		{"unknown field", strings.Replace(base, `}`, `,"url":"https://evil.example"}`, 1), "$: a property not in the contract"},
		{"title", strings.Replace(base, `}`, `,"title":"Geheim"}`, 1), "$: a property not in the contract"},
		{"wrong contract", strings.Replace(base, "vos-setup.v1", "vos-setup.v2", 1), "$.contract"},
		{"other module", strings.Replace(base, "testmod", "chat", 1), "$.module: not the module asked"},
		{"state missing", `{"contract":"vos-setup.v1","module":"testmod"}`, "state"},
		{"done over total", withSteps("open", `{"done":4,"total":3}`), "$.steps.done: more than $.steps.total"},
		{"total 0", withSteps("open", `{"done":0,"total":0}`), "$.steps.total"},
		{"total 21", withSteps("open", `{"done":0,"total":21}`), "$.steps.total"},
		{"done negative", withSteps("open", `{"done":-1,"total":3}`), "$.steps.done"},
		{"steps without total", withSteps("open", `{"done":1}`), "total"},
		{"steps extra field", withSteps("open", `{"done":1,"total":2,"name":"Geheim"}`), "$.steps: a property not in the contract"},
		{"fraction", withSteps("open", `{"done":1.5,"total":2}`), "$.steps.done"},
		{"too large", strings.Replace(base, `"open"`, `"open"`+strings.Repeat(" ", MaxSetupAnswer), 1), "more than 4096 bytes"},
		{"not JSON", `{"contract"`, "invalid JSON"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateSetup([]byte(tc.body), "testmod")
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateSetup = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("ValidateSetup = %v, want %q in it", err, tc.wantErr)
			}
			if strings.Contains(err.Error(), "Geheim") || strings.Contains(err.Error(), "evil") || strings.Contains(err.Error(), "chat") {
				t.Fatalf("error holds a value: %v", err)
			}
		})
	}
}
