package mcp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// Module is a registered module as the gateway knows it.
type Module struct {
	ID string
	// Name is the name of the module by language from its manifest.
	Name map[string]string
	// Upstream is where the core reaches the module, "" while it is not
	// active.
	Upstream string
	// Tools is provides.tools of its manifest.
	Tools []manifest.Tool
}

// Caller calls the endpoints /vos/* of a module (modcall.Client).
type Caller interface {
	Do(ctx context.Context, req modcall.Request) (*modcall.Response, error)
}

// Subjects returns the pairwise subject of an account for a module
// (oidc.Provider).
type Subjects interface {
	Subject(clientID, accountID string) string
}

// moduleCallTimeout bounds the call of a module tool, well within
// callTimeout of the whole request.
const moduleCallTimeout = 8 * time.Second

// maxInputError bounds the text of an invalid input the client gets back.
const maxInputError = 300

// moduleTool is a tool of an active module.
type moduleTool struct {
	module Module
	tool   manifest.Tool
}

func (mt moduleTool) name() string { return manifest.ToolID(mt.module.ID, mt.tool.Name) }

// moduleTools returns the tools of the active modules, sorted by module ID
// and in the order of each manifest; none without Options.Modules. A
// module or tool a stored manifest names wrongly is left out.
func (s *Service) moduleTools(ctx context.Context) ([]moduleTool, error) {
	if s.opts.Modules == nil {
		return nil, nil
	}
	mods, err := s.opts.Modules(ctx)
	if err != nil {
		return nil, err
	}
	mods = slices.Clone(mods)
	slices.SortStableFunc(mods, func(a, b Module) int { return cmp.Compare(a.ID, b.ID) })
	var out []moduleTool
	for _, m := range mods {
		if m.Upstream == "" || !manifest.ValidID(m.ID) {
			continue
		}
		for _, t := range m.Tools {
			if manifest.ValidToolName(t.Name) && t.Right != "" {
				out = append(out, moduleTool{module: m, tool: t})
			}
		}
	}
	return out, nil
}

// activeModuleTool finds the tool name of an active module now.
func (s *Service) activeModuleTool(ctx context.Context, name string) (moduleTool, bool, error) {
	if !strings.Contains(name, manifest.ToolSeparator) {
		return moduleTool{}, false, nil
	}
	tools, err := s.moduleTools(ctx)
	if err != nil {
		return moduleTool{}, false, err
	}
	i := slices.IndexFunc(tools, func(mt moduleTool) bool { return mt.name() == name })
	if i < 0 {
		return moduleTool{}, false, nil
	}
	return tools[i], true, nil
}

// errUnavailable is the error result of a module tool whose module could
// not be asked; why stays in the log of the core.
var errUnavailable = errors.New("module unavailable; please try again later")

// addModuleTool registers mt: title and description in English from the
// manifest, the input schema of the manifest and the annotations of the
// core, never of the module. The handler looks the tool up again, so that
// right, schema and upstream come from the same, current manifest, then
// checks the rights and the input before it asks the module.
func (s *Service) addModuleTool(srv *sdk.Server, c *caller, mt moduleTool) {
	schema, err := mt.tool.Input.Schema()
	if err != nil {
		s.logger.Error("mcp: module tool schema", "tool", mt.name(), "err", err)
		return
	}
	name := mt.name()
	srv.AddTool(&sdk.Tool{
		Name:        name,
		Title:       mt.tool.Title["en"],
		Description: mt.tool.Description["en"],
		InputSchema: schema,
		Annotations: &sdk.ToolAnnotations{Title: mt.tool.Title["en"], ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: new(false)},
	}, func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		module := mt.module.ID
		now, active, err := s.activeModuleTool(ctx, name)
		if err != nil || !active {
			s.logger.ErrorContext(ctx, "mcp: module tool", "tool", name, "module", module, "reason", "inactive", "err", err)
			s.recordCall(ctx, c, name, module, OutcomeError)
			return errorResult(errUnavailable), nil
		}
		ok, err := s.mayCall(ctx, c.account, access.Right(now.tool.Right))
		if err != nil {
			s.logger.ErrorContext(ctx, "mcp: tool: rights", "tool", name, "err", err)
			s.recordCall(ctx, c, name, module, OutcomeError)
			return errorResult(errFailed), nil
		}
		if !ok {
			s.recordCall(ctx, c, name, module, OutcomeDenied)
			return errorResult(errDenied), nil
		}
		var args json.RawMessage
		if req != nil && req.Params != nil {
			args = req.Params.Arguments
		}
		input, err := checkInput(now.tool.Input, args)
		if err != nil {
			s.recordCall(ctx, c, name, module, OutcomeError)
			return errorResult(err), nil
		}
		res, reason := s.callModuleTool(ctx, c, now, input)
		if reason != "" {
			s.logger.ErrorContext(ctx, "mcp: module tool", "tool", name, "module", module, "reason", reason)
			s.recordCall(ctx, c, name, module, OutcomeError)
			return errorResult(errUnavailable), nil
		}
		s.recordCall(ctx, c, name, module, OutcomeOK)
		return res, nil
	})
}

func errorResult(err error) *sdk.CallToolResult {
	res := &sdk.CallToolResult{}
	res.SetError(err)
	return res
}

// Reasons a module tool failed, for the log; never a value of the call.
const (
	reasonUnreachable = "unreachable"
	reasonTooLarge    = "too_large"
	reasonStatus      = "status"
	reasonInvalid     = "invalid"
)

// callModuleTool asks the module of mt with the pairwise subject of the
// account and checks the answer. It returns the result for the client or
// why it has none.
func (s *Service) callModuleTool(ctx context.Context, c *caller, mt moduleTool, input []byte) (*sdk.CallToolResult, string) {
	ctx, cancel := context.WithTimeout(ctx, s.moduleTimeout)
	defer cancel()
	subject := s.opts.Subjects.Subject(mt.module.ID, c.account)
	resp, err := s.opts.Caller.Do(ctx, modcall.Request{
		Module: mt.module.ID, Upstream: mt.module.Upstream, Method: http.MethodGet,
		Target:  modcall.MCPToolTarget(mt.tool.Name, subject, input),
		MaxBody: modcall.MaxMCPToolAnswer,
	})
	switch {
	case errors.Is(err, modcall.ErrTooLarge):
		return nil, reasonTooLarge
	case err != nil:
		return nil, reasonUnreachable
	case resp.Status != http.StatusOK:
		return nil, reasonStatus
	}
	if err := vosconform.ValidateMCPTool(resp.Body, mt.module.ID, mt.tool.Name); err != nil {
		return nil, reasonInvalid
	}
	var a struct {
		Result  json.RawMessage `json:"result"`
		IsError bool            `json:"is_error"`
	}
	if err := json.Unmarshal(resp.Body, &a); err != nil {
		return nil, reasonInvalid
	}
	if a.IsError {
		var msg struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(a.Result, &msg)
		return &sdk.CallToolResult{IsError: true, Content: []sdk.Content{&sdk.TextContent{Text: msg.Message}}}, ""
	}
	return &sdk.CallToolResult{StructuredContent: a.Result, Content: []sdk.Content{&sdk.TextContent{Text: string(a.Result)}}}, ""
}

// errInvalidInput starts the error result of arguments that do not fit
// the schema of the tool; the module is not asked.
var errInvalidInput = errors.New("invalid input")

// checkInput checks the arguments of a call against the input schema of
// the manifest, plus what JSON Schema leaves open here (format date,
// integers JavaScript reads exactly), and returns them as canonical JSON
// of at most modcall.MaxMCPToolInput bytes. Missing arguments are {}.
func checkInput(in manifest.ToolInput, args json.RawMessage) ([]byte, error) {
	if len(bytes.TrimSpace(args)) == 0 || string(bytes.TrimSpace(args)) == "null" {
		args = json.RawMessage("{}")
	}
	var v any
	if err := json.Unmarshal(args, &v); err != nil {
		return nil, fmt.Errorf("%w: not JSON", errInvalidInput)
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: arguments must be an object", errInvalidInput)
	}
	raw, err := in.Schema()
	if err != nil {
		return nil, err
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(raw, &schema); err != nil {
		return nil, err
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return nil, err
	}
	if err := resolved.Validate(obj); err != nil {
		msg := err.Error()
		if len(msg) > maxInputError {
			msg = msg[:maxInputError] + "…"
		}
		return nil, fmt.Errorf("%w: %s", errInvalidInput, strings.ToValidUTF8(msg, ""))
	}
	// The schema allows no other keys, so each one has a property.
	for name, val := range obj {
		p := in.Properties[name]
		if f, ok := val.(float64); ok && p.Type == "integer" && (f > maxSafeInt || f < -maxSafeInt) {
			return nil, fmt.Errorf("%w: %s: integer out of range", errInvalidInput, name)
		}
		if s, ok := val.(string); ok && p.Format == "date" && !isDate(s) {
			return nil, fmt.Errorf("%w: %s: a date YYYY-MM-DD is required", errInvalidInput, name)
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(obj); err != nil {
		return nil, err
	}
	out := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	if len(out) > modcall.MaxMCPToolInput {
		return nil, fmt.Errorf("%w: at most %d bytes as JSON", errInvalidInput, modcall.MaxMCPToolInput)
	}
	return out, nil
}

// maxSafeInt (2^53 − 1) is the largest integer the input may carry.
const maxSafeInt = 1<<53 - 1

func isDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil && len(s) == len(time.DateOnly)
}

// moduleToolJSON is a module tool as the consent page shows it.
type moduleToolJSON struct {
	Name       string            `json:"name"`
	Module     string            `json:"module"`
	ModuleName map[string]string `json:"module_name"`
	Title      map[string]string `json:"title"`
	Personal   bool              `json:"personal"`
}
