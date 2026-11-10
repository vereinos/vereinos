package manifest

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
)

// Tool is a reading tool for AI applications in provides.tools. The MCP
// gateway of the core lists it as <module>__<name> to accounts holding
// Right and calls GET /vos/mcp-tool/{name} of the module (docs/mcp.md).
// No field makes a tool writing: every module tool only reads.
type Tool struct {
	Name        string            `json:"name"`
	Title       map[string]string `json:"title"`
	Description map[string]string `json:"description"`
	Right       string            `json:"right"`
	// Personal marks a tool whose result holds personal data; the consent
	// page points it out.
	Personal bool      `json:"personal"`
	Input    ToolInput `json:"input"`
}

// ToolInput is the input schema of a tool: a restricted JSON Schema of a
// flat object, without $ref or nesting.
type ToolInput struct {
	Type                 string                  `json:"type"`
	AdditionalProperties *bool                   `json:"additionalProperties"`
	Properties           map[string]ToolProperty `json:"properties"`
	Required             []string                `json:"required,omitempty"`
}

// ToolProperty is one property of a tool input.
type ToolProperty struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	MaxLength   *int     `json:"maxLength,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Format      string   `json:"format,omitempty"`
	Minimum     *int64   `json:"minimum,omitempty"`
	Maximum     *int64   `json:"maximum,omitempty"`
}

// Limits of provides.tools.
const (
	MaxTools = 10
	// MaxToolNameLen keeps <module>__<name> within the 64 characters
	// common clients allow for a tool name.
	MaxToolNameLen        = 30
	maxToolTitleLen       = 60
	maxToolDescriptionLen = 1024
	MaxToolProperties     = 8
	maxPropertyDescLen    = 200
	// MaxToolStringLen is the highest maxLength of a string property.
	MaxToolStringLen = 200
	MaxToolEnum      = 20
	// MaxToolInputSchema is the most bytes of an input schema as JSON.
	MaxToolInputSchema = 4 << 10
	// maxSafeInt (2^53 − 1) bounds minimum and maximum, so JavaScript
	// reads them exactly.
	maxSafeInt = 1<<53 - 1
)

// ToolSeparator joins module ID and tool name to the name outside. Module
// IDs have no "_" and tool names no "__", so the joined name is unique.
const ToolSeparator = "__"

var (
	// ToolNamePattern is the pattern of a tool name: no "__" and no "_" at
	// either end.
	ToolNamePattern     = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	toolPropertyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
)

// ValidToolName reports whether name can be the name of a tool.
func ValidToolName(name string) bool {
	return len(name) <= MaxToolNameLen && ToolNamePattern.MatchString(name)
}

// ToolID is the name of tool name of module outside: <module>__<name>.
func ToolID(module, name string) string { return module + ToolSeparator + name }

// Schema is the input schema as JSON, always with properties, as the core
// shows it in tools/list and checks arguments against it.
func (in ToolInput) Schema() (json.RawMessage, error) {
	if in.Properties == nil {
		in.Properties = map[string]ToolProperty{}
	}
	return json.Marshal(in)
}

// validateTools checks provides.tools: 1–MaxTools tools, each name once,
// texts in de and en, a right of provides.rights and the restricted input
// schema.
func (m *Manifest) validateTools(fail func(format string, args ...any)) {
	tools := m.Provides.Tools
	if tools == nil {
		return
	}
	if len(tools) == 0 || len(tools) > MaxTools {
		fail("provides.tools: 1–%d tools, got %d", MaxTools, len(tools))
	}
	seen := make(map[string]bool, len(tools))
	for _, t := range tools {
		switch {
		case !ValidToolName(t.Name):
			fail("provides.tools: name %q: 1–%d characters, lowercase letters, digits and single underscores between them, starting with a letter", t.Name, MaxToolNameLen)
		case seen[t.Name]:
			fail("provides.tools: name %q is listed twice", t.Name)
		}
		seen[t.Name] = true
		at := fmt.Sprintf("provides.tools: tool %q", t.Name)
		validateTexts(fail, at, "title", t.Title, maxToolTitleLen)
		validateTexts(fail, at, "description", t.Description, maxToolDescriptionLen)
		if !slices.Contains(m.Provides.Rights, t.Right) {
			fail("%s: right %q is not in provides.rights", at, t.Right)
		}
		validateToolInput(fail, at+": input", t.Input)
	}
}

func validateToolInput(fail func(format string, args ...any), at string, in ToolInput) {
	if in.Type != "object" {
		fail("%s: type must be \"object\"", at)
	}
	if in.AdditionalProperties == nil || *in.AdditionalProperties {
		fail("%s: additionalProperties must be false", at)
	}
	if len(in.Properties) > MaxToolProperties {
		fail("%s: at most %d properties, got %d", at, MaxToolProperties, len(in.Properties))
	}
	for _, name := range slices.Sorted(maps.Keys(in.Properties)) {
		p := in.Properties[name]
		pat := fmt.Sprintf("%s: property %q", at, name)
		if !toolPropertyPattern.MatchString(name) {
			fail("%s: 1–32 characters, lowercase letters, digits and underscores, starting with a letter", pat)
		}
		validateToolProperty(fail, pat, p)
	}
	listed := make(map[string]bool, len(in.Required))
	for _, r := range in.Required {
		switch _, ok := in.Properties[r]; {
		case !ok:
			fail("%s: required %q is not a property", at, r)
		case listed[r]:
			fail("%s: required %q is listed twice", at, r)
		}
		listed[r] = true
	}
	if raw, err := in.Schema(); err == nil && len(raw) > MaxToolInputSchema {
		fail("%s: at most %d bytes as JSON, got %d", at, MaxToolInputSchema, len(raw))
	}
}

func validateToolProperty(fail func(format string, args ...any), at string, p ToolProperty) {
	if p.Description == "" || !validName(p.Description, maxPropertyDescLen) {
		fail("%s: description of 1–%d characters without control characters required", at, maxPropertyDescLen)
	}
	str := p.Type == "string"
	switch p.Type {
	case "string":
		if p.MaxLength == nil || *p.MaxLength < 1 || *p.MaxLength > MaxToolStringLen {
			fail("%s: a string needs maxLength 1–%d", at, MaxToolStringLen)
		}
	case "integer":
		for _, v := range []*int64{p.Minimum, p.Maximum} {
			if v != nil && (*v > maxSafeInt || *v < -maxSafeInt) {
				fail("%s: minimum and maximum must lie within ±%d", at, int64(maxSafeInt))
			}
		}
		if p.Minimum != nil && p.Maximum != nil && *p.Minimum > *p.Maximum {
			fail("%s: minimum is greater than maximum", at)
		}
	case "boolean":
	default:
		fail("%s: type must be \"string\", \"integer\" or \"boolean\"", at)
	}
	if !str && (p.MaxLength != nil || p.Enum != nil || p.Format != "") {
		fail("%s: maxLength, enum and format are only for strings", at)
	}
	if p.Type != "integer" && (p.Minimum != nil || p.Maximum != nil) {
		fail("%s: minimum and maximum are only for integers", at)
	}
	switch {
	case p.Format != "" && p.Format != "date":
		fail("%s: format must be \"date\"", at)
	case p.Format != "" && p.Enum != nil:
		fail("%s: either enum or format", at)
	}
	if p.Enum == nil {
		return
	}
	if len(p.Enum) == 0 || len(p.Enum) > MaxToolEnum {
		fail("%s: enum needs 1–%d values, got %d", at, MaxToolEnum, len(p.Enum))
	}
	limit := MaxToolStringLen
	if p.MaxLength != nil {
		limit = *p.MaxLength
	}
	for i, v := range p.Enum {
		switch {
		case v == "" || !validName(v, limit):
			fail("%s: enum value %d must have 1–%d characters and no control characters", at, i, limit)
		case slices.Contains(p.Enum[:i], v):
			fail("%s: enum value %d is listed twice", at, i)
		}
	}
}

// validateTexts wants text in de and en of 1–maxLen characters each and no
// other language.
func validateTexts(fail func(format string, args ...any), at, field string, texts map[string]string, maxLen int) {
	for _, lang := range []string{"de", "en"} {
		if texts[lang] == "" {
			fail("%s: a %s in %q is required", at, field, lang)
		}
	}
	for _, lang := range slices.Sorted(maps.Keys(texts)) {
		switch n := texts[lang]; {
		case lang != "de" && lang != "en":
			fail("%s: %s in %q: only de and en", at, field, lang)
		case n != "" && !validName(n, maxLen):
			fail("%s: the %s in %q must have at most %d characters and no control characters", at, field, lang, maxLen)
		}
	}
}
