package modcall

import (
	"encoding/base64"
	"net/url"
)

const (
	// MCPToolPath is the start of the optional endpoint
	// GET /vos/mcp-tool/{name} of a module with provides.tools.
	MCPToolPath = "/vos/mcp-tool/"
	// MaxMCPToolAnswer is the largest answer of a tool.
	MaxMCPToolAnswer = 64 << 10
	// MaxMCPToolInput is the largest input of a tool as JSON; with it the
	// call token stays below MaxTokenLen.
	MaxMCPToolInput = 1 << 10
)

// MCPToolTarget returns the request target of the tool name of subject
// with input, a JSON object: name escaped as one path segment, subject as
// a query value, input as base64url without padding. The call token binds
// the whole target, so also the input. Like every target it carries the
// subject, so it never reaches a log.
func MCPToolTarget(name, subject string, input []byte) string {
	return MCPToolPath + url.PathEscape(name) + "?subject=" + url.QueryEscape(subject) + "&input=" + base64.RawURLEncoding.EncodeToString(input)
}
