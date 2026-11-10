package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"unicode/utf8"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// The tools of provides.tools in module.json, served by
// GET /vos/mcp-tool/{name} (vos-mcp-tool.v1, sdk/pflicht-endpunkte.md).
// Both only read: no store method here writes, and none runs the
// overdue marking of Store.Inspections.
const (
	toolApiaries = "list_apiaries"
	toolHives    = "list_hives"
)

// mcpToolEntries is the most entries of a result; mcpToolBytes is about
// the most bytes of them, so that the answer stays below the 64 KiB of
// the contract even with the longest names.
const (
	mcpToolEntries = 100
	mcpToolBytes   = 56 << 10
	// mcpToolInputBytes is the most bytes of the input as JSON the core
	// sends (vosconform.MaxMCPToolInput).
	mcpToolInputBytes = 1 << 10
)

// toolProperty is a string property of the input of a tool, checked as
// the input schema in module.json has it.
type toolProperty struct {
	maxLength int
	enum      []string
}

// toolInputs are the input properties of each tool; the keys are the
// known tools.
var toolInputs = map[string]map[string]toolProperty{
	toolApiaries: {},
	toolHives: {
		"apiary_id": {maxLength: 64},
		"status":    {maxLength: 20, enum: store.Statuses},
	},
}

// errToolInput is an input that does not match the schema of its tool.
var errToolInput = errors.New("input does not match the schema")

type mcpToolJSON struct {
	Contract string `json:"contract"`
	Module   string `json:"module"`
	Tool     string `json:"tool"`
	Result   any    `json:"result"`
	IsError  bool   `json:"is_error"`
}

type toolApiaryJSON struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Shared    bool   `json:"shared"`
	HiveCount int    `json:"hive_count"`
}

type toolHiveJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ApiaryID string `json:"apiary_id"`
	Apiary   string `json:"apiary"`
	Status   string `json:"status"`
	// LastInspection is the day of the last completed inspection in the
	// time zone of the club.
	LastInspection *string  `json:"last_inspection"`
	Strength       *float64 `json:"strength"`
	OverallScore   *float64 `json:"overall_score"`
}

// mcpTool answers a tool of provides.tools for the account behind
// subject: what it sees in the surface, its own apiaries and, while the
// directory is fresh, those shared with it. Unknown subjects and apiaries
// out of reach give an empty list.
func (s *server) mcpTool(w http.ResponseWriter, r *http.Request) {
	tool := r.PathValue("name")
	props, ok := toolInputs[tool]
	if !ok {
		vosError(w, http.StatusNotFound, "not_found")
		return
	}
	sub, ok := subject(w, r)
	if !ok {
		return
	}
	input, err := toolInput(r, props)
	if err != nil {
		vosError(w, http.StatusBadRequest, "invalid")
		return
	}
	_, fresh := s.Directory.Current(r.Context())
	actor := store.Actor{Sub: sub, Shares: fresh}
	var result any
	if tool == toolApiaries {
		result, err = s.toolApiaries(r, actor)
	} else {
		result, err = s.toolHives(r, actor, input)
	}
	if err != nil {
		s.vosFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mcpToolJSON{Contract: "vos-mcp-tool.v1", Module: s.ModuleID, Tool: tool, Result: result})
}

// toolInput decodes the one query parameter input, base64url without
// padding, into a JSON object of strings and checks it against props.
func toolInput(r *http.Request, props map[string]toolProperty) (map[string]string, error) {
	values := r.URL.Query()["input"]
	if len(values) != 1 || base64.RawURLEncoding.DecodedLen(len(values[0])) > mcpToolInputBytes {
		return nil, errToolInput
	}
	raw, err := base64.RawURLEncoding.DecodeString(values[0])
	if err != nil {
		return nil, errToolInput
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, errToolInput
	}
	out := make(map[string]string, len(fields))
	for key, value := range fields {
		p, ok := props[key]
		var v *string
		if !ok || json.Unmarshal(value, &v) != nil || v == nil {
			return nil, errToolInput
		}
		if utf8.RuneCountInString(*v) > p.maxLength || (p.enum != nil && !slices.Contains(p.enum, *v)) {
			return nil, errToolInput
		}
		out[key] = *v
	}
	return out, nil
}

// toolEntries returns the first entries up to mcpToolEntries and about
// mcpToolBytes, as clubExport measures rows; truncated tells whether
// entries were left out.
func toolEntries[T any](entries []T) (out []T, truncated bool, err error) {
	out = []T{}
	size := 0
	for i, e := range entries {
		b, mErr := json.Marshal(e)
		if mErr != nil {
			return nil, false, mErr
		}
		if size += len(b) + 1; i >= mcpToolEntries || size > mcpToolBytes {
			return out, true, nil
		}
		out = append(out, e)
	}
	return out, false, nil
}

// toolApiaries lists the apiaries of actor without place, coordinates,
// keeper and settings.
func (s *server) toolApiaries(r *http.Request, actor store.Actor) (any, error) {
	list, err := s.Store.Apiaries(r.Context(), actor)
	if err != nil {
		return nil, err
	}
	all := make([]toolApiaryJSON, len(list))
	for i, a := range list {
		all[i] = toolApiaryJSON{ID: a.ID, Name: a.Name, Role: string(a.Role), Shared: a.Role != store.RoleOwner, HiveCount: a.HiveCount}
	}
	out, truncated, err := toolEntries(all)
	if err != nil {
		return nil, err
	}
	return struct {
		Apiaries  []toolApiaryJSON `json:"apiaries"`
		Truncated bool             `json:"truncated"`
	}{out, truncated}, nil
}

// toolHives lists the hives of actor, of one apiary with apiary_id and of
// one status with status, else without ARCHIVED ones, as the surface;
// without notes, position, boxes, lineage and warnings.
func (s *server) toolHives(r *http.Request, actor store.Actor, input map[string]string) (any, error) {
	type answer struct {
		Hives     []toolHiveJSON `json:"hives"`
		Truncated bool           `json:"truncated"`
	}
	f := store.HiveFilter{Status: input["status"], ExcludeArchived: input["status"] == ""}
	if id, ok := input["apiary_id"]; ok {
		if id == "" {
			return answer{Hives: []toolHiveJSON{}}, nil
		}
		f.ApiaryID = id
	}
	hives, err := s.Store.Hives(r.Context(), actor, f)
	if errors.Is(err, store.ErrNotFound) {
		// The same answer as for an apiary without hives: nothing tells
		// whether it exists.
		return answer{Hives: []toolHiveJSON{}}, nil
	}
	if err != nil {
		return nil, err
	}
	if len(hives) == 0 {
		return answer{Hives: []toolHiveJSON{}}, nil
	}
	apiaries, err := s.Store.Apiaries(r.Context(), actor)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(apiaries))
	for _, a := range apiaries {
		names[a.ID] = a.Name
	}
	loc := s.Store.Location()
	all := make([]toolHiveJSON, len(hives))
	for i, h := range hives {
		// hiveOut has the strength and overall score of GET /api/hives.
		j := hiveOut(h)
		all[i] = toolHiveJSON{
			ID: h.ID, Name: h.Name, ApiaryID: h.ApiaryID, Apiary: names[h.ApiaryID], Status: h.Status,
			Strength: j.LastInspectionStrength, OverallScore: j.LastInspectionOverallScore,
		}
		if h.Last.Date != nil {
			d := h.Last.Date.In(loc).Format("2006-01-02")
			all[i].LastInspection = &d
		}
	}
	out, truncated, err := toolEntries(all)
	if err != nil {
		return nil, err
	}
	return answer{out, truncated}, nil
}
