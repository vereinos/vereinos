package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// The tools of provides.tools in module.json, served by
// GET /vos/mcp-tool/{name} (vos-mcp-tool.v1, sdk/pflicht-endpunkte.md).
// All only read: no store method here writes, and none runs the overdue
// marking of Store.Inspections.
const (
	toolApiaries    = "list_apiaries"
	toolHives       = "list_hives"
	toolHiveSummary = "hive_summary"
)

// summaryInspections is the most inspections of hive_summary.
const summaryInspections = 5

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
// the input schema in module.json has it; required ones are in its
// required list.
type toolProperty struct {
	maxLength int
	enum      []string
	required  bool
}

// toolInputs are the input properties of each tool; the keys are the
// known tools.
var toolInputs = map[string]map[string]toolProperty{
	toolApiaries: {},
	toolHives: {
		"apiary_id": {maxLength: 64},
		"status":    {maxLength: 20, enum: store.Statuses},
	},
	toolHiveSummary: {
		"hive_id": {maxLength: 64, required: true},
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
// or hives out of reach give an empty answer.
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
	switch tool {
	case toolApiaries:
		result, err = s.toolApiaries(r, actor)
	case toolHives:
		result, err = s.toolHives(r, actor, input)
	default:
		result, err = s.toolHiveSummary(r, actor, input["hive_id"])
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
	for key, p := range props {
		if _, ok := out[key]; p.required && !ok {
			return nil, errToolInput
		}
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

type toolHiveRefJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ApiaryID string `json:"apiary_id"`
	Apiary   string `json:"apiary"`
	Status   string `json:"status"`
}

// toolObservationsJSON are the observations of an inspection as
// observationsOut has them, in snake_case and without free text.
type toolObservationsJSON struct {
	Strength            *float64 `json:"strength"`
	CappedBrood         *float64 `json:"capped_brood"`
	UncappedBrood       *float64 `json:"uncapped_brood"`
	HoneyStores         *float64 `json:"honey_stores"`
	PollenStores        *float64 `json:"pollen_stores"`
	QueenCells          *float64 `json:"queen_cells"`
	SwarmCells          *bool    `json:"swarm_cells"`
	SupersedureCells    *bool    `json:"supersedure_cells"`
	QueenSeen           *bool    `json:"queen_seen"`
	TotalFrames         *float64 `json:"total_frames"`
	EggsFrames          *float64 `json:"eggs_frames"`
	UncappedBroodFrames *float64 `json:"uncapped_brood_frames"`
	CappedBroodFrames   *float64 `json:"capped_brood_frames"`
	DroneBroodFrames    *float64 `json:"drone_brood_frames"`
	PollenFrames        *float64 `json:"pollen_frames"`
	NectarFrames        *float64 `json:"nectar_frames"`
	HoneyFrames         *float64 `json:"honey_frames"`
	EmptyFrames         *float64 `json:"empty_frames"`
	BroodPattern        *string  `json:"brood_pattern"`
	Additional          []string `json:"additional"`
	Reminders           []string `json:"reminders"`
}

type toolInspectionJSON struct {
	// Date is the day of the inspection in the time zone of the club.
	Date            string               `json:"date"`
	OverallScore    *float64             `json:"overall_score"`
	PopulationScore *float64             `json:"population_score"`
	StoresScore     *float64             `json:"stores_score"`
	QueenScore      *float64             `json:"queen_score"`
	Warnings        []string             `json:"warnings"`
	Observations    toolObservationsJSON `json:"observations"`
}

type toolSummaryJSON struct {
	Hive        *toolHiveRefJSON     `json:"hive"`
	Inspections []toolInspectionJSON `json:"inspections"`
	Truncated   bool                 `json:"truncated"`
}

// toolHiveSummary sums up the last completed inspections of hive id:
// scores as the surface shows them, observations without free text, no
// notes, weather, actions or authors. A hive out of reach gives the same
// answer as an unknown one.
func (s *server) toolHiveSummary(r *http.Request, actor store.Actor, id string) (any, error) {
	empty := toolSummaryJSON{Inspections: []toolInspectionJSON{}}
	if id == "" {
		return empty, nil
	}
	h, err := s.Store.Hive(r.Context(), actor, id)
	if errors.Is(err, store.ErrNotFound) {
		return empty, nil
	}
	if err != nil {
		return nil, err
	}
	list, err := s.Store.CompletedInspections(r.Context(), actor, id, summaryInspections+1)
	if err != nil {
		return nil, err
	}
	apiaries, err := s.Store.Apiaries(r.Context(), actor)
	if err != nil {
		return nil, err
	}
	out := toolSummaryJSON{
		Hive:        &toolHiveRefJSON{ID: h.ID, Name: h.Name, ApiaryID: h.ApiaryID, Status: h.Status},
		Inspections: []toolInspectionJSON{},
		Truncated:   len(list) > summaryInspections,
	}
	for _, a := range apiaries {
		if a.ID == h.ApiaryID {
			out.Hive.Apiary = a.Name
		}
	}
	loc := s.Store.Location()
	for _, in := range list[:min(len(list), summaryInspections)] {
		out.Inspections = append(out.Inspections, toolInspectionOut(in, loc))
	}
	return out, nil
}

// toolInspectionOut is an inspection for hive_summary. The scores are
// those of inspectionOut: stored before calculated with warnings at a
// data-driven apiary, only the stored ones at a subjective one.
func toolInspectionOut(in store.Inspection, loc *time.Location) toolInspectionJSON {
	o := observationsOut(in.Observations)
	out := toolInspectionJSON{
		Date:         in.Date.In(loc).Format("2006-01-02"),
		OverallScore: in.Scores.Overall, PopulationScore: in.Scores.Population, StoresScore: in.Scores.Stores, QueenScore: in.Scores.Queen,
		Warnings: []string{},
		Observations: toolObservationsJSON{
			Strength: o.Strength, CappedBrood: o.CappedBrood, UncappedBrood: o.UncappedBrood, HoneyStores: o.HoneyStores,
			PollenStores: o.PollenStores, QueenCells: o.QueenCells, SwarmCells: o.SwarmCells, SupersedureCells: o.SupersedureCells,
			QueenSeen: o.QueenSeen, TotalFrames: o.TotalFrames, EggsFrames: o.EggsFrames, UncappedBroodFrames: o.UncappedBroodFrames,
			CappedBroodFrames: o.CappedBroodFrames, DroneBroodFrames: o.DroneBroodFrames, PollenFrames: o.PollenFrames,
			NectarFrames: o.NectarFrames, HoneyFrames: o.HoneyFrames, EmptyFrames: o.EmptyFrames,
			Additional: o.AdditionalObservations, Reminders: o.ReminderObservations,
		},
	}
	// Old or imported data may hold any text here.
	if o.BroodPattern != nil && slices.Contains(broodPatterns, *o.BroodPattern) {
		out.Observations.BroodPattern = o.BroodPattern
	}
	if out.Observations.Additional == nil {
		out.Observations.Additional = []string{}
	}
	if out.Observations.Reminders == nil {
		out.Observations.Reminders = []string{}
	}
	if in.InspectionType != store.InspectionSubjective {
		r := effectiveScore(in.Scores, o.metrics())
		out.OverallScore, out.PopulationScore, out.StoresScore, out.QueenScore = r.Overall, r.Population, r.Stores, r.Queen
		if r.Warnings != nil {
			out.Warnings = r.Warnings
		}
	}
	return out
}
