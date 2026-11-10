package vosconform

import (
	"strings"
	"testing"
)

func toolAnswer(result, isError string) string {
	return `{"contract":"vos-mcp-tool.v1","module":"testmod","tool":"count_items","result":` + result + `,"is_error":` + isError + `}`
}

func TestValidateMCPTool(t *testing.T) {
	tests := []struct {
		name, body string
		valid      bool
	}{
		{"result", toolAnswer(`{"open":3,"done":1,"apiary":"Stand Anna"}`, `false`), true},
		{"empty result", toolAnswer(`{}`, `false`), true},
		{"nested result", toolAnswer(`{"items":[{"name":"Anna","notes":null}]}`, `false`), true},
		{"error of the matter", toolAnswer(`{"message":"Stand nicht gefunden"}`, `true`), true},
		{"message of 500", toolAnswer(`{"message":"`+strings.Repeat("ä", 500)+`"}`, `true`), true},
		{"wrong contract", strings.Replace(toolAnswer(`{}`, `false`), "vos-mcp-tool.v1", "vos-mcp-tool.v2", 1), false},
		{"other module", strings.Replace(toolAnswer(`{}`, `false`), `"testmod"`, `"chat"`, 1), false},
		{"other tool", strings.Replace(toolAnswer(`{}`, `false`), `"count_items"`, `"list_items"`, 1), false},
		{"tool with module", strings.Replace(toolAnswer(`{}`, `false`), `"count_items"`, `"testmod__count_items"`, 1), false},
		{"result an array", toolAnswer(`[1,2]`, `false`), false},
		{"result a string", toolAnswer(`"Anna"`, `false`), false},
		{"result null", toolAnswer(`null`, `false`), false},
		{"is_error without message", toolAnswer(`{}`, `true`), false},
		{"is_error with more", toolAnswer(`{"message":"x","data":"Anna"}`, `true`), false},
		{"message not a string", toolAnswer(`{"message":3}`, `true`), false},
		{"empty message", toolAnswer(`{"message":""}`, `true`), false},
		{"message too long", toolAnswer(`{"message":"`+strings.Repeat("a", 501)+`"}`, `true`), false},
		{"is_error missing", `{"contract":"vos-mcp-tool.v1","module":"testmod","tool":"count_items","result":{}}`, false},
		{"is_error a string", toolAnswer(`{}`, `"false"`), false},
		{"extra field", strings.Replace(toolAnswer(`{}`, `false`), `"result"`, `"subject":"Anna","result"`, 1), false},
		{"not JSON", `{"contract"`, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateMCPTool([]byte(tc.body), "testmod", "count_items")
			if (err == nil) != tc.valid {
				t.Fatalf("ValidateMCPTool = %v, want valid %v", err, tc.valid)
			}
			if err != nil && (strings.Contains(err.Error(), "Anna") || strings.Contains(err.Error(), "Stand")) {
				t.Fatalf("error holds a value: %v", err)
			}
		})
	}
	big := []byte(toolAnswer(`{"x":"`+strings.Repeat("a", MaxMCPToolAnswer)+`"}`, `false`))
	if err := ValidateMCPTool(big, "testmod", "count_items"); err == nil || !strings.Contains(err.Error(), "bytes") {
		t.Fatalf("answer over 64 KiB: %v", err)
	}
	fits := toolAnswer(`{"x":"`+strings.Repeat("a", MaxMCPToolAnswer-200)+`"}`, `false`)
	if err := ValidateMCPTool([]byte(fits), "testmod", "count_items"); err != nil {
		t.Fatalf("answer below 64 KiB: %v", err)
	}
}
