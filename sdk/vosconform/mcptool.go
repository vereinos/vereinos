package vosconform

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

// MCPTool is the contract of the answer of the optional endpoint
// GET /vos/mcp-tool/{name} of a module with provides.tools.
const MCPTool = "vos-mcp-tool.v1"

// Limits of vos-mcp-tool.v1 beyond its schema.
const (
	// MaxMCPToolAnswer is the most bytes of an answer.
	MaxMCPToolAnswer = 64 << 10
	// MaxMCPToolInput is the most bytes of the input as JSON before
	// base64url, so the call token stays below its 4096 characters.
	MaxMCPToolInput = 1 << 10
	// MaxMCPToolMessage is the most characters of the message of an
	// answer with is_error.
	MaxMCPToolMessage = 500
)

// ValidateMCPTool checks an answer of GET /vos/mcp-tool/{name}: at most
// MaxMCPToolAnswer bytes, the schema of MCPTool, module and tool as asked
// for and, with is_error, a result of only a message of 1–MaxMCPToolMessage
// characters. Like Validate, its errors never hold a value of body.
func ValidateMCPTool(body []byte, module, tool string) error {
	if len(body) > MaxMCPToolAnswer {
		return fmt.Errorf("%s: more than %d bytes", MCPTool, MaxMCPToolAnswer)
	}
	if err := Validate(MCPTool, body); err != nil {
		return err
	}
	var a struct {
		Module  string                     `json:"module"`
		Tool    string                     `json:"tool"`
		Result  map[string]json.RawMessage `json:"result"`
		IsError bool                       `json:"is_error"`
	}
	if err := json.Unmarshal(body, &a); err != nil {
		return fmt.Errorf("%s: %w", MCPTool, err)
	}
	switch {
	case a.Module != module:
		return fmt.Errorf("%s: $.module: not the module asked", MCPTool)
	case a.Tool != tool:
		return fmt.Errorf("%s: $.tool: not the tool asked", MCPTool)
	case !a.IsError:
		return nil
	}
	var msg string
	if raw, ok := a.Result["message"]; !ok || len(a.Result) != 1 || json.Unmarshal(raw, &msg) != nil {
		return fmt.Errorf("%s: $.result: with is_error only a message string", MCPTool)
	}
	if msg == "" || utf8.RuneCountInString(msg) > MaxMCPToolMessage {
		return fmt.Errorf("%s: $.result.message: 1–%d characters", MCPTool, MaxMCPToolMessage)
	}
	return nil
}
