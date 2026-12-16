package api_test

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
	"github.com/vereinos/vereinos/modules/imkerei/internal/directory"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
	"github.com/vereinos/vereinos/sdk/vosauth"
	"github.com/vereinos/vereinos/sdk/vosauth/vosauthtest"
	"github.com/vereinos/vereinos/sdk/vosconform"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

// manifestTool is a tool of provides.tools as the tests read it.
type manifestTool struct {
	Name        string            `json:"name"`
	Description map[string]string `json:"description"`
	Right       string            `json:"right"`
	Personal    bool              `json:"personal"`
	Input       struct {
		Properties map[string]struct {
			Type      string   `json:"type"`
			MaxLength int      `json:"maxLength"`
			Enum      []string `json:"enum"`
		} `json:"properties"`
		Required []string `json:"required"`
	} `json:"input"`
}

// TestManifestTools: the manifest announces the three reading tools with
// the read right, not personal, and the input the endpoint checks.
func TestManifestTools(t *testing.T) {
	b, err := os.ReadFile("../../module.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Version  string `json:"version"`
		Provides struct {
			Tools []manifestTool `json:"tools"`
		} `json:"provides"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m.Version != "2026.12.0" || len(m.Provides.Tools) != 3 {
		t.Fatalf("version %q, tools %+v", m.Version, m.Provides.Tools)
	}
	apiaries, hives, summary := m.Provides.Tools[0], m.Provides.Tools[1], m.Provides.Tools[2]
	if apiaries.Name != "list_apiaries" || hives.Name != "list_hives" || summary.Name != "hive_summary" {
		t.Fatalf("tools %q, %q, %q", apiaries.Name, hives.Name, summary.Name)
	}
	for _, tool := range m.Provides.Tools {
		required := []string{}
		if tool.Name == "hive_summary" {
			required = []string{"hive_id"}
		}
		if tool.Right != api.RightRead || tool.Personal || !slices.Equal(tool.Input.Required, required) {
			t.Errorf("%s: right %q, personal %v, required %v", tool.Name, tool.Right, tool.Personal, tool.Input.Required)
		}
	}
	if p := summary.Input.Properties; len(p) != 1 || p["hive_id"].Type != "string" || p["hive_id"].MaxLength != 64 || p["hive_id"].Enum != nil {
		t.Errorf("hive_summary: properties %+v", p)
	}
	for lang, d := range summary.Description {
		for _, word := range []string{"hive_id", "list_hives", "5", "truncated"} {
			if !strings.Contains(d, word) {
				t.Errorf("hive_summary: description (%s) does not name %s", lang, word)
			}
		}
	}
	if len(apiaries.Input.Properties) != 0 {
		t.Errorf("list_apiaries: properties %+v", apiaries.Input.Properties)
	}
	p := hives.Input.Properties
	if len(p) != 2 || p["apiary_id"].Type != "string" || p["apiary_id"].MaxLength != 64 || p["apiary_id"].Enum != nil ||
		p["status"].Type != "string" || p["status"].MaxLength != 20 || !slices.Equal(p["status"].Enum, store.Statuses) {
		t.Errorf("list_hives: properties %+v", p)
	}
	for lang, d := range hives.Description {
		if !strings.Contains(d, "apiary_id") {
			t.Errorf("list_hives: description (%s) does not name apiary_id", lang)
		}
	}
}

// toolTarget is the target of tool for subject with input as the core
// sends it.
func toolTarget(t *testing.T, tool, subject string, input any) string {
	t.Helper()
	b, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return conformtest.MCPToolTarget(tool, subject, b)
}

// tool calls tool for subject with input, checks the answer against
// vos-mcp-tool.v1 and decodes its result into out; it returns the body.
func (e *env) tool(tool, subject string, input, out any) string {
	e.t.Helper()
	w := e.vosCall("GET", toolTarget(e.t, tool, subject, input))
	mustStatus(e.t, w, http.StatusOK)
	if err := vosconform.ValidateMCPTool(w.Body.Bytes(), clientID, tool); err != nil {
		e.t.Fatalf("%v: %s", err, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		e.t.Errorf("headers %v", w.Header())
	}
	var a struct {
		Contract string          `json:"contract"`
		Result   json.RawMessage `json:"result"`
		IsError  bool            `json:"is_error"`
	}
	decodeBody(e.t, w, &a)
	if a.Contract != vosconform.MCPTool || a.IsError {
		e.t.Fatalf("answer %s", w.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(a.Result, out); err != nil {
			e.t.Fatal(err)
		}
	}
	return w.Body.String()
}

type toolApiary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Shared    bool   `json:"shared"`
	HiveCount int    `json:"hive_count"`
}

type toolApiaries struct {
	Apiaries  []toolApiary `json:"apiaries"`
	Truncated bool         `json:"truncated"`
}

type toolHive struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	ApiaryID       string   `json:"apiary_id"`
	Apiary         string   `json:"apiary"`
	Status         string   `json:"status"`
	LastInspection *string  `json:"last_inspection"`
	Strength       *float64 `json:"strength"`
	OverallScore   *float64 `json:"overall_score"`
}

type toolHives struct {
	Hives     []toolHive `json:"hives"`
	Truncated bool       `json:"truncated"`
}

func (r toolApiaries) names() []string {
	out := []string{}
	for _, a := range r.Apiaries {
		out = append(out, a.Name)
	}
	return out
}

func (r toolHives) names() []string {
	out := []string{}
	for _, h := range r.Hives {
		out = append(out, h.Apiary+"/"+h.Name)
	}
	return out
}

// toolEnv is clubExportEnv with a second apiary Heide of Anna's, shared
// with nobody, whose hive has notes.
type toolEnv struct {
	*shared
	heide, heideHive idJSON
}

func newToolEnv(t *testing.T) *toolEnv {
	t.Helper()
	s := &toolEnv{shared: clubExportEnv(t)}
	w := s.call(s.anna, "POST", "/api/apiaries", map[string]any{"name": "Heide", "location": "Am Hang 5", "latitude": 50.7, "longitude": 12.8})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &s.heide)
	w = s.call(s.anna, "POST", "/api/hives", map[string]any{"name": "Heidevolk", "apiaryId": s.heide.ID, "notes": "Notiz nur für Anna"})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &s.heideHive)
	return s
}

// TestMCPToolConformance puts every tool through the checks of
// vos-mcp-tool.v1.
func TestMCPToolConformance(t *testing.T) {
	s := newToolEnv(t)
	opts := s.conformOptions()
	for _, tc := range []struct {
		tool  string
		input map[string]any
	}{
		{"list_apiaries", map[string]any{}},
		{"list_hives", map[string]any{"status": "ACTIVE"}},
		{"hive_summary", map[string]any{"hive_id": s.h.ID}},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			conformtest.MCPTool(t, s.conformCall(), conformtest.MCPToolOptions{
				ModuleID: clientID, Tool: tc.tool, Input: tc.input,
				Subject: anna.sub, UnknownSubject: opts.UnknownSubject, Raw: opts.Raw,
			})
		})
	}
}

// TestMCPToolVisibility: every account sees in both tools what it sees in
// the surface; apiaries out of reach and unknown subjects give an empty
// list, shares count only while the directory is fresh.
func TestMCPToolVisibility(t *testing.T) {
	s := newToolEnv(t)
	for _, tc := range []struct {
		name, subject string
		apiaries      []toolApiary
		hives         []string
	}{
		{"own and shared", anna.sub, []toolApiary{
			{s.a.ID, "Garten am Bach", "OWNER", false, 2}, {s.heide.ID, "Heide", "OWNER", false, 1}, {s.b.ID, "Waldrand", "VIEWER", true, 1},
		}, []string{"Garten am Bach/Volk 1", "Heide/Heidevolk", "Waldrand/Waldvolk"}},
		{"editor of a share", bernd.sub, []toolApiary{{s.a.ID, "Garten am Bach", "EDITOR", true, 2}}, []string{"Garten am Bach/Volk 1"}},
		{"own only", dieter.sub, []toolApiary{{s.b.ID, "Waldrand", "OWNER", false, 1}}, []string{"Waldrand/Waldvolk"}},
		{"nothing", erika.sub, []toolApiary{}, []string{}},
		{"unknown subject", "never-seen", []toolApiary{}, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var a toolApiaries
			s.tool("list_apiaries", tc.subject, map[string]any{}, &a)
			if a.Truncated || !jsonEqual(a.Apiaries, tc.apiaries) {
				t.Errorf("list_apiaries %+v, want %+v", a, tc.apiaries)
			}
			var h toolHives
			s.tool("list_hives", tc.subject, map[string]any{}, &h)
			if h.Truncated || !slices.Equal(h.names(), tc.hives) {
				t.Errorf("list_hives %v, want %v", h.names(), tc.hives)
			}
		})
	}

	empty := `"result":{"hives":[],"truncated":false},"is_error":false}`
	for _, tc := range []struct {
		name, subject, apiary string
		want                  []string
	}{
		{"own apiary", anna.sub, s.heide.ID, []string{"Heide/Heidevolk"}},
		{"shared apiary", anna.sub, s.b.ID, []string{"Waldrand/Waldvolk"}},
		{"apiary not shared", bernd.sub, s.heide.ID, nil},
		{"apiary unknown", bernd.sub, "00000000-0000-4000-8000-999999999999", nil},
		{"not an id", bernd.sub, "Heide", nil},
		{"empty id", anna.sub, "", nil},
		{"unknown subject", "never-seen", s.heide.ID, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var h toolHives
			body := s.tool("list_hives", tc.subject, map[string]any{"apiary_id": tc.apiary}, &h)
			if tc.want == nil {
				if !strings.HasSuffix(strings.TrimSpace(body), empty) {
					t.Errorf("answer %s, want an empty list", body)
				}
				return
			}
			if !slices.Equal(h.names(), tc.want) {
				t.Errorf("hives %v, want %v", h.names(), tc.want)
			}
		})
	}

	// Without a fresh directory shares do not count (fail closed).
	s.dirStatus = http.StatusForbidden
	s.now = s.now.Add(directory.MaxAge + time.Minute)
	var a toolApiaries
	s.tool("list_apiaries", anna.sub, map[string]any{}, &a)
	if !slices.Equal(a.names(), []string{"Garten am Bach", "Heide"}) {
		t.Errorf("stale directory: apiaries %v", a.names())
	}
	var h toolHives
	s.tool("list_hives", anna.sub, map[string]any{}, &h)
	if !slices.Equal(h.names(), []string{"Garten am Bach/Volk 1", "Heide/Heidevolk"}) {
		t.Errorf("stale directory: hives %v", h.names())
	}
	if body := s.tool("list_hives", anna.sub, map[string]any{"apiary_id": s.b.ID}, nil); !strings.HasSuffix(strings.TrimSpace(body), empty) {
		t.Errorf("stale directory: shared apiary %s", body)
	}
	s.tool("list_apiaries", bernd.sub, map[string]any{}, &a)
	if len(a.Apiaries) != 0 {
		t.Errorf("stale directory: bernd sees %v", a.names())
	}
}

// TestMCPToolDataMinimal: the answers hold exactly the fields of the
// tools: no notes, places, coordinates, keepers or subjects.
func TestMCPToolDataMinimal(t *testing.T) {
	s := newToolEnv(t)
	apiaryKeys := []string{"hive_count", "id", "name", "role", "shared"}
	hiveKeys := []string{"apiary", "apiary_id", "id", "last_inspection", "name", "overall_score", "status", "strength"}
	for _, tc := range []struct {
		tool, list string
		input      map[string]any
		keys       []string
	}{
		{"list_apiaries", "apiaries", map[string]any{}, apiaryKeys},
		{"list_hives", "hives", map[string]any{}, hiveKeys},
		{"list_hives", "hives", map[string]any{"status": "ARCHIVED"}, hiveKeys},
		{"list_hives", "hives", map[string]any{"apiary_id": s.heide.ID}, hiveKeys},
	} {
		var result map[string]json.RawMessage
		body := s.tool(tc.tool, anna.sub, tc.input, &result)
		var entries []map[string]any
		if err := json.Unmarshal(result[tc.list], &entries); err != nil || len(entries) == 0 {
			t.Fatalf("%s %v: %v, %s", tc.tool, tc.input, err, body)
		}
		for _, entry := range entries {
			if got := slices.Sorted(maps.Keys(entry)); !slices.Equal(got, tc.keys) {
				t.Errorf("%s: keys %v, want %v", tc.tool, got, tc.keys)
			}
		}
		for _, word := range []string{"Notiz nur für Anna", "Königin von Erika", "Chemnitz", "Am Hang", "50.7", "12.8", "50.83",
			"location", "latitude", "owner", "notes", "position", "boxes", "warnings", anna.sub, dieter.sub, dieter.name, anna.name} {
			if strings.Contains(body, word) {
				t.Errorf("%s %v: %q in the answer: %s", tc.tool, tc.input, word, body)
			}
		}
	}
}

// TestMCPToolHives: the status filter, the date of the last inspection in
// the time zone of the club and strength and score as GET /api/hives has
// them, calculated at a data-driven apiary and stored at a subjective one.
func TestMCPToolHives(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	data := newScoreFixture(t, e, c, "data_driven")
	data.inspect(map[string]any{"date": "2026-10-20T23:30:00.000Z", "observations": scaleObservations})
	subjective := newScoreFixture(t, e, c, "subjective")
	subjective.inspect(map[string]any{"date": "2026-10-19T08:00:00.000Z", "observations": scaleObservations,
		"score": map[string]any{"overallScore": 8}})
	mustStatus(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Altes Volk", "apiaryId": data.apiary, "status": "ARCHIVED"}), http.StatusCreated)
	mustStatus(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Leer", "apiaryId": data.apiary, "status": "DEAD"}), http.StatusCreated)

	w := e.call(c, "GET", "/api/hives?includeInactive=true", nil)
	mustStatus(t, w, http.StatusOK)
	var surface []struct {
		ID       string   `json:"id"`
		Strength *float64 `json:"lastInspectionStrength"`
		Overall  *float64 `json:"lastInspectionOverallScore"`
	}
	decodeBody(t, w, &surface)
	want := map[string][2]*float64{}
	for _, h := range surface {
		want[h.ID] = [2]*float64{h.Strength, h.Overall}
	}

	for _, tc := range []struct {
		name   string
		input  map[string]any
		hives  []string
		status string
	}{
		{"without status", map[string]any{}, []string{"Stand data_driven/Leer", "Stand data_driven/Volk", "Stand subjective/Volk"}, ""},
		{"archived only", map[string]any{"status": "ARCHIVED"}, []string{"Stand data_driven/Altes Volk"}, "ARCHIVED"},
		{"active only", map[string]any{"status": "ACTIVE"}, []string{"Stand data_driven/Volk", "Stand subjective/Volk"}, "ACTIVE"},
		{"dead at one apiary", map[string]any{"status": "DEAD", "apiary_id": data.apiary}, []string{"Stand data_driven/Leer"}, "DEAD"},
		{"sold", map[string]any{"status": "SOLD"}, []string{}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var h toolHives
			e.tool("list_hives", anna.sub, tc.input, &h)
			if !slices.Equal(h.names(), tc.hives) || h.Truncated {
				t.Fatalf("hives %v, want %v", h.names(), tc.hives)
			}
			for _, x := range h.Hives {
				if tc.status != "" && x.Status != tc.status {
					t.Errorf("%s: status %s", x.Name, x.Status)
				}
			}
		})
	}

	var h toolHives
	e.tool("list_hives", anna.sub, map[string]any{"status": "ACTIVE"}, &h)
	day := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	for i, wantDay := range []string{"2026-10-21", "2026-10-19"} {
		x := h.Hives[i]
		if x.LastInspection == nil || !day.MatchString(*x.LastInspection) || *x.LastInspection != wantDay {
			t.Errorf("%s: last inspection %v, want %s", x.Apiary, x.LastInspection, wantDay)
		}
		if x.OverallScore == nil || !jsonEqual([2]*float64{x.Strength, x.OverallScore}, want[x.ID]) {
			t.Errorf("%s: strength %v, score %v, want %v of GET /api/hives", x.Apiary, x.Strength, x.OverallScore, want[x.ID])
		}
	}
	if *h.Hives[0].OverallScore != 6.78 || *h.Hives[1].OverallScore != 8 || *h.Hives[0].Strength != 8 {
		t.Errorf("scores %v, %v", *h.Hives[0].OverallScore, *h.Hives[1].OverallScore)
	}
	e.tool("list_hives", anna.sub, map[string]any{"status": "DEAD"}, &h)
	if x := h.Hives[0]; x.LastInspection != nil || x.Strength != nil || x.OverallScore != nil {
		t.Errorf("without inspection: %+v", x)
	}
}

// TestMCPToolInputErrors: an input that is broken or does not match the
// schema of the manifest is 400 invalid; an unknown tool 404.
func TestMCPToolInputErrors(t *testing.T) {
	e := newEnv(t)
	enc := base64.RawURLEncoding.EncodeToString
	path := func(tool string) string { return "/vos/mcp-tool/" + tool + "?subject=x" }
	for _, tc := range []struct {
		name, target string
		status       int
		body         string
	}{
		{"unknown key", toolTarget(t, "list_apiaries", "x", map[string]any{"apiary_id": "a"}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"unknown key of hives", toolTarget(t, "list_hives", "x", map[string]any{"name": "a"}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"apiary_id a number", toolTarget(t, "list_hives", "x", map[string]any{"apiary_id": 5}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"apiary_id null", toolTarget(t, "list_hives", "x", map[string]any{"apiary_id": nil}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"apiary_id a list", toolTarget(t, "list_hives", "x", map[string]any{"apiary_id": []string{"a"}}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"apiary_id too long", toolTarget(t, "list_hives", "x", map[string]any{"apiary_id": strings.Repeat("a", 65)}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"status not in the enum", toolTarget(t, "list_hives", "x", map[string]any{"status": "active"}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"status with a space", toolTarget(t, "list_hives", "x", map[string]any{"status": "ACTIVE "}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"status a boolean", toolTarget(t, "list_hives", "x", map[string]any{"status": true}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"input null", path("list_hives") + "&input=" + enc([]byte("null")), http.StatusBadRequest, `{"error":"invalid"}`},
		{"input a string", path("list_hives") + "&input=" + enc([]byte(`"{}"`)), http.StatusBadRequest, `{"error":"invalid"}`},
		{"input with trailing data", path("list_hives") + "&input=" + enc([]byte("{}{}")), http.StatusBadRequest, `{"error":"invalid"}`},
		{"input padded", path("list_hives") + "&input=e30%3D", http.StatusBadRequest, `{"error":"invalid"}`},
		{"input missing", path("list_hives"), http.StatusBadRequest, `{"error":"invalid"}`},
		{"input twice", path("list_hives") + "&input=e30&input=e30", http.StatusBadRequest, `{"error":"invalid"}`},
		{"input too long", path("list_hives") + "&input=" + enc([]byte(`{"status":"`+strings.Repeat(" ", 1100)+`"}`)), http.StatusBadRequest, `{"error":"invalid"}`},
		{"subject missing", "/vos/mcp-tool/list_hives?input=e30", http.StatusBadRequest, `{"error":"subject_required"}`},
		{"unknown tool", toolTarget(t, "count_hives", "x", map[string]any{}), http.StatusNotFound, `{"error":"not_found"}`},
		{"no tool", "/vos/mcp-tool/?subject=x&input=e30", http.StatusNotFound, `{"error":"not_found"}`},
		{"tool with the module", toolTarget(t, "imkerei__list_hives", "x", map[string]any{}), http.StatusNotFound, `{"error":"not_found"}`},
		{"hive_id missing", toolTarget(t, "hive_summary", "x", map[string]any{}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"hive_id a number", toolTarget(t, "hive_summary", "x", map[string]any{"hive_id": 5}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"hive_id null", toolTarget(t, "hive_summary", "x", map[string]any{"hive_id": nil}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"hive_id a list", toolTarget(t, "hive_summary", "x", map[string]any{"hive_id": []string{"a"}}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"hive_id too long", toolTarget(t, "hive_summary", "x", map[string]any{"hive_id": strings.Repeat("a", 65)}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"unknown key of the summary", toolTarget(t, "hive_summary", "x", map[string]any{"hive_id": "a", "limit": "9"}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"other key only", toolTarget(t, "hive_summary", "x", map[string]any{"apiary_id": "a"}), http.StatusBadRequest, `{"error":"invalid"}`},
		{"hive_id at list_hives", toolTarget(t, "list_hives", "x", map[string]any{"hive_id": "a"}), http.StatusBadRequest, `{"error":"invalid"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := e.vosCall("GET", tc.target)
			if w.Code != tc.status || w.Body.String() != tc.body+"\n" {
				t.Errorf("%s: %d %s", tc.target, w.Code, w.Body.String())
			}
		})
	}
	if w := e.vosCall("POST", toolTarget(t, "list_hives", "x", map[string]any{})); w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET" {
		t.Errorf("POST: %d %v", w.Code, w.Header())
	}

	// At the limits the input is fine.
	for _, input := range []map[string]any{
		{"apiary_id": strings.Repeat("ä", 64)},
		{"status": "UNKNOWN", "apiary_id": ""},
	} {
		e.tool("list_hives", "x", input, nil)
	}
	e.tool("hive_summary", "x", map[string]any{"hive_id": strings.Repeat("ä", 64)}, nil)

	_ = e.st.Close()
	if w := e.vosCall("GET", toolTarget(t, "list_apiaries", "sub-secret", map[string]any{})); w.Code != http.StatusInternalServerError || w.Body.String() != `{"error":"internal"}`+"\n" {
		t.Errorf("closed store: %d %s", w.Code, w.Body.String())
	}
	if w := e.vosCall("GET", toolTarget(t, "list_hives", "sub-secret", map[string]any{"status": "SOLD"})); w.Code != http.StatusInternalServerError {
		t.Errorf("closed store: %d %s", w.Code, w.Body.String())
	}
	if w := e.vosCall("GET", toolTarget(t, "hive_summary", "sub-secret", map[string]any{"hive_id": "hive-secret"})); w.Code != http.StatusInternalServerError {
		t.Errorf("closed store: %d %s", w.Code, w.Body.String())
	}
	for _, word := range []string{"sub-secret", "hive-secret", "subject=", "input=", "SOLD"} {
		if strings.Contains(e.logs.String(), word) {
			t.Errorf("%q in the log:\n%s", word, e.logs.String())
		}
	}
}

// TestMCPToolLimits: at most 100 entries, and with the longest names the
// answer stays within the 64 KiB of the contract; both tell truncated.
func TestMCPToolLimits(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a idJSON
	w := e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Groß"})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &a)
	for i := range 150 {
		mustStatus(t, e.call(c, "POST", "/api/hives", map[string]any{"name": fmt.Sprintf("Volk %03d", i+1), "apiaryId": a.ID}), http.StatusCreated)
	}
	var h toolHives
	e.tool("list_hives", anna.sub, map[string]any{}, &h)
	if len(h.Hives) != 100 || !h.Truncated || h.Hives[0].Name != "Volk 001" || h.Hives[99].Name != "Volk 100" {
		t.Fatalf("%d hives, truncated %v", len(h.Hives), h.Truncated)
	}
	var ap toolApiaries
	e.tool("list_apiaries", anna.sub, map[string]any{}, &ap)
	if len(ap.Apiaries) != 1 || ap.Truncated || ap.Apiaries[0].HiveCount != 150 {
		t.Fatalf("apiaries %+v", ap)
	}

	// Control characters take six bytes each in JSON.
	long := strings.Repeat("\u0001", 200)
	ts := toolStore{failingStore: failingStore{t: t}}
	for i := range 150 {
		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
		ts.apiaries = append(ts.apiaries, store.Apiary{ID: id, Name: long, Role: store.RoleOwner, HiveCount: 1})
		ts.hives = append(ts.hives, store.Hive{ID: id, ApiaryID: id, Name: long, Status: store.StatusActive})
	}
	keys, err := vosauth.ParseJWKS(vosauthtest.JWKS(e.key))
	if err != nil {
		t.Fatal(err)
	}
	handler := api.New(api.Config{
		Store: ts, ModuleID: clientID, Version: "x",
		Calls: vosauth.CallGuard{Keys: keys, Issuer: issuer, ModuleID: clientID, Now: func() time.Time { return e.now }},
	})
	for _, tc := range []struct {
		tool string
		out  interface{ count() (int, bool) }
	}{
		{"list_apiaries", &toolApiaries{}},
		{"list_hives", &toolHives{}},
	} {
		target := toolTarget(t, tc.tool, anna.sub, map[string]any{})
		r := httptest.NewRequest("GET", target, nil)
		r.Header.Set("Authorization", "Bearer "+e.key.CallToken(t, issuer, clientID, "GET", target, e.now))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		mustStatus(t, w, http.StatusOK)
		if err := vosconform.ValidateMCPTool(w.Body.Bytes(), clientID, tc.tool); err != nil {
			t.Fatalf("%s: %v (%d bytes)", tc.tool, err, w.Body.Len())
		}
		var a struct {
			Result json.RawMessage `json:"result"`
		}
		decodeBody(t, w, &a)
		if err := json.Unmarshal(a.Result, tc.out); err != nil {
			t.Fatal(err)
		}
		if n, truncated := tc.out.count(); n == 0 || n >= 100 || !truncated {
			t.Errorf("%s: %d entries, truncated %v", tc.tool, n, truncated)
		}
	}
}

func (r *toolApiaries) count() (int, bool) { return len(r.Apiaries), r.Truncated }
func (r *toolHives) count() (int, bool)    { return len(r.Hives), r.Truncated }

// toolStore answers the reads of the tools with fixed lists.
type toolStore struct {
	failingStore
	apiaries []store.Apiary
	hives    []store.Hive
}

func (s toolStore) Apiaries(context.Context, store.Actor) ([]store.Apiary, error) {
	return s.apiaries, nil
}
func (s toolStore) Hives(context.Context, store.Actor, store.HiveFilter) ([]store.Hive, error) {
	return s.hives, nil
}
func (s toolStore) Location() *time.Location { return time.UTC }

// dump is every row of every table of the database as text.
func (e *env) dump() string {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.dbPath)
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name`)
	if err != nil {
		e.t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			e.t.Fatal(err)
		}
		tables = append(tables, name)
	}
	rows.Close()
	var b strings.Builder
	for _, table := range tables {
		rows, err := db.Query(`SELECT * FROM "` + table + `"`)
		if err != nil {
			e.t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			values := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range values {
				ptrs[i] = &values[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				e.t.Fatal(err)
			}
			fmt.Fprintf(&b, "%s %v\n", table, values)
		}
		rows.Close()
	}
	return b.String()
}

// TestMCPToolReadOnly: a call of any tool changes nothing, not even an
// overdue inspection of the hive summed up that a list of inspections
// would mark.
func TestMCPToolReadOnly(t *testing.T) {
	s := newToolEnv(t)
	w := s.call(s.anna, "POST", "/api/inspections", map[string]any{"hiveId": s.heideHive.ID, "date": "2026-10-28T10:00:00.000Z", "status": "SCHEDULED"})
	mustStatus(t, w, http.StatusCreated)
	var planned idJSON
	decodeBody(t, w, &planned)
	s.now = s.now.Add(72 * time.Hour)
	calls := []struct {
		tool  string
		input map[string]any
	}{
		{"list_apiaries", map[string]any{}},
		{"list_hives", map[string]any{}},
		{"list_hives", map[string]any{"status": "ARCHIVED"}},
		{"list_hives", map[string]any{"apiary_id": s.heide.ID}},
		{"list_hives", map[string]any{"apiary_id": s.b.ID}},
		{"hive_summary", map[string]any{"hive_id": s.heideHive.ID}},
		{"hive_summary", map[string]any{"hive_id": s.h.ID}},
		{"hive_summary", map[string]any{"hive_id": s.hb.ID}},
	}
	// The first call fetches the directory, which may reconcile shares.
	s.tool("list_apiaries", anna.sub, map[string]any{}, nil)
	var sum toolSummary
	s.tool("hive_summary", anna.sub, map[string]any{"hive_id": s.heideHive.ID}, &sum)
	if sum.Hive == nil || sum.Hive.Name != "Heidevolk" || len(sum.Inspections) != 0 {
		t.Fatalf("summary of the planned hive %+v", sum)
	}
	before := s.dump()
	for _, sub := range []string{anna.sub, bernd.sub, dieter.sub} {
		for _, c := range calls {
			s.tool(c.tool, sub, c.input, nil)
		}
	}
	if after := s.dump(); after != before {
		t.Errorf("the database changed:\nbefore\n%s\nafter\n%s", before, after)
	}
	if s.count("inspections", "id = ? AND status = 'SCHEDULED'", planned.ID) != 1 {
		t.Error("the overdue inspection was marked")
	}
	// The list of the surface marks it, so the test above can tell.
	mustStatus(t, s.call(s.signIn(anna), "GET", "/api/inspections", nil), http.StatusOK)
	if s.count("inspections", "id = ? AND status = 'OVERDUE'", planned.ID) != 1 {
		t.Error("the inspection is not overdue")
	}
}
