package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

func (e *env) createCostCenter(cookie *http.Cookie, body map[string]any) store.CostCenter {
	e.t.Helper()
	w := e.do(cookie, "POST", "/api/cost-centers", body)
	mustStatus(e.t, w, http.StatusCreated)
	return decodeBody[store.CostCenter](e.t, w)
}

// TestCreateCostCenter: a project never asks the core; a department is
// known (201), unknown (422) or the core fails (503); one cost centre per
// department and per name regardless of case (AK 5, 7).
func TestCreateCostCenter(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	fest := e.createCostCenter(setup, map[string]any{"name": " Sommerfest "})
	if fest.Name != "Sommerfest" || fest.DepartmentID != nil || !fest.Active || len(fest.ID) != 36 || e.core.DepartmentCalls() != 0 {
		t.Fatalf("%+v, %d calls", fest, e.core.DepartmentCalls())
	}
	e.createCostCenter(setup, map[string]any{"name": "Jugendfreizeit", "department_id": nil, "active": false})
	if e.core.DepartmentCalls() != 0 {
		t.Fatal("a project asked the core")
	}
	ball := e.createCostCenter(setup, map[string]any{"name": "Fußball", "department_id": "dep-fussball"})
	if ball.DepartmentID == nil || *ball.DepartmentID != "dep-fussball" || e.core.DepartmentCalls() != 1 {
		t.Fatalf("%+v, %d calls", ball, e.core.DepartmentCalls())
	}
	wantError(t, e.do(setup, "POST", "/api/cost-centers", map[string]any{"name": "Tennis", "department_id": "dep-tennis"}),
		http.StatusUnprocessableEntity, "unknown_department")
	wantError(t, e.do(setup, "POST", "/api/cost-centers", map[string]any{"name": "Jugend Fußball", "department_id": "dep-fussball"}),
		http.StatusConflict, "department_taken")
	for _, name := range []string{"SOMMERFEST", "sommerfest", "FUSSBALL ", "fußball"} {
		w := e.do(setup, "POST", "/api/cost-centers", map[string]any{"name": name})
		if name == "FUSSBALL " {
			// ß is no case of SS.
			mustStatus(t, w, http.StatusCreated)
			continue
		}
		wantError(t, w, http.StatusConflict, "name_exists")
	}
	e.core.SetDepartmentsStatus(http.StatusInternalServerError)
	wantError(t, e.do(setup, "POST", "/api/cost-centers", map[string]any{"name": "Chor", "department_id": "dep-chor"}),
		http.StatusServiceUnavailable, "core_unavailable")
	// A project still works without the core.
	e.createCostCenter(setup, map[string]any{"name": "Vereinsheim"})
	e.core.SetDepartmentsStatus(0)
	e.createCostCenter(setup, map[string]any{"name": "Chor", "department_id": "dep-chor"})

	count := e.query(`SELECT count(*) FROM cost_centers`)
	for name, body := range map[string]map[string]any{
		"name empty":          {"name": ""},
		"name blank":          {"name": "  "},
		"name 61 characters":  {"name": strings.Repeat("ä", 61)},
		"name control":        {"name": "Fest\n2026"},
		"name format":         {"name": "Fest​2026"},
		"name missing":        {"department_id": "dep-chor"},
		"department empty":    {"name": "Neu", "department_id": ""},
		"department too long": {"name": "Neu", "department_id": strings.Repeat("d", 65)},
		"department space":    {"name": "Neu", "department_id": "dep chor"},
		"department number":   {"name": "Neu", "department_id": 7},
		"active string":       {"name": "Neu", "active": "no"},
		"unknown field":       {"name": "Neu", "budget": 100},
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do(setup, "POST", "/api/cost-centers", body), http.StatusBadRequest, "invalid")
		})
	}
	if n := e.query(`SELECT count(*) FROM cost_centers`); n != count {
		t.Fatalf("an invalid POST created a cost centre: %v", n)
	}
	wantError(t, e.do(e.signIn("sub-read", RightRead), "POST", "/api/cost-centers", map[string]any{"name": "Neu"}), http.StatusForbidden, "forbidden")
	if n := e.query(`SELECT count(*) FROM audit_log WHERE action = 'COST_CENTER_CHANGED' AND detail = 'CREATED'`); n != count {
		t.Fatalf("audit rows %v, cost centres %v", n, count)
	}

	// Sorted by name; ?active=all brings the inactive one.
	w := e.do(setup, "GET", "/api/cost-centers", nil)
	mustStatus(t, w, http.StatusOK)
	active := decodeBody[[]store.CostCenter](t, w)
	all := decodeBody[[]store.CostCenter](t, e.do(setup, "GET", "/api/cost-centers?active=all", nil))
	if len(all) != len(active)+1 {
		t.Fatalf("%d active, %d all", len(active), len(all))
	}
	for i := 1; i < len(all); i++ {
		if all[i-1].Name > all[i].Name {
			t.Fatalf("order %s, %s", all[i-1].Name, all[i].Name)
		}
	}
	wantError(t, e.do(setup, "GET", "/api/cost-centers?active=all&active=all", nil), http.StatusBadRequest, "invalid")
}

// TestPatchCostCenter: the core is asked only for a new department; the
// audit rows of each change (AK 5, 7).
func TestPatchCostCenter(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	fest := e.createCostCenter(setup, map[string]any{"name": "Sommerfest"})
	ball := e.createCostCenter(setup, map[string]any{"name": "Fußball", "department_id": "dep-fussball"})
	calls := e.core.DepartmentCalls()
	patch := func(id string, body any) store.CostCenter {
		t.Helper()
		w := e.do(setup, "PATCH", "/api/cost-centers/"+id, body)
		mustStatus(t, w, http.StatusOK)
		return decodeBody[store.CostCenter](t, w)
	}
	auditOf := func(id, detail string) int64 {
		return e.query(`SELECT count(*) FROM audit_log WHERE action = 'COST_CENTER_CHANGED' AND object_id = ? AND detail = ?`, id, detail).(int64)
	}
	// Name, the same department, active: no call of the core.
	if got := patch(ball.ID, map[string]any{"name": "Fußball Herren", "department_id": "dep-fussball"}); got.Name != "Fußball Herren" ||
		e.core.DepartmentCalls() != calls || auditOf(ball.ID, "UPDATED") != 1 {
		t.Fatalf("%+v", got)
	}
	patch(ball.ID, map[string]any{"name": "Fußball Herren", "active": true})
	if auditOf(ball.ID, "UPDATED") != 1 || e.query(`SELECT count(*) FROM audit_log WHERE action = 'COST_CENTER_CHANGED'`) != int64(3) {
		t.Fatal("a patch without effect wrote audit rows")
	}
	// Renaming in case only is no conflict with itself.
	patch(fest.ID, map[string]any{"name": "SOMMERFEST"})
	wantError(t, e.do(setup, "PATCH", "/api/cost-centers/"+fest.ID, map[string]any{"name": "fußball herren"}), http.StatusConflict, "name_exists")
	wantError(t, e.do(setup, "PATCH", "/api/cost-centers/"+fest.ID, map[string]any{"department_id": "dep-fussball"}), http.StatusConflict, "department_taken")
	wantError(t, e.do(setup, "PATCH", "/api/cost-centers/"+fest.ID, map[string]any{"department_id": "dep-tennis"}), http.StatusUnprocessableEntity, "unknown_department")
	e.core.SetDepartmentsStatus(http.StatusInternalServerError)
	wantError(t, e.do(setup, "PATCH", "/api/cost-centers/"+fest.ID, map[string]any{"department_id": "dep-chor"}), http.StatusServiceUnavailable, "core_unavailable")
	// Clearing the department never asks the core.
	before := e.core.DepartmentCalls()
	if got := patch(ball.ID, map[string]any{"department_id": nil}); got.DepartmentID != nil || e.core.DepartmentCalls() != before {
		t.Fatalf("%+v", got)
	}
	e.core.SetDepartmentsStatus(0)
	if got := patch(fest.ID, map[string]any{"department_id": "dep-fussball"}); *got.DepartmentID != "dep-fussball" {
		t.Fatalf("%+v", got)
	}
	if got := patch(fest.ID, map[string]any{"active": false}); got.Active || auditOf(fest.ID, "DEACTIVATED") != 1 {
		t.Fatalf("%+v", got)
	}
	if got := patch(fest.ID, map[string]any{"active": true}); !got.Active || auditOf(fest.ID, "REACTIVATED") != 1 {
		t.Fatalf("%+v", got)
	}
	for _, body := range []any{
		map[string]any{}, map[string]any{"id": ball.ID}, map[string]any{"name": nil}, map[string]any{"name": ""},
		map[string]any{"active": nil}, map[string]any{"department_id": ""}, map[string]any{"created_by_sub": "x"},
	} {
		wantError(t, e.do(setup, "PATCH", "/api/cost-centers/"+fest.ID, body), http.StatusBadRequest, "invalid")
	}
	wantError(t, e.do(setup, "PATCH", "/api/cost-centers/dddddddd-dddd-4ddd-8ddd-dddddddddddd", map[string]any{"department_id": "dep-chor"}),
		http.StatusNotFound, "not_found")
	wantError(t, e.do(setup, "PATCH", "/api/cost-centers/dddddddd-dddd-4ddd-8ddd-dddddddddddd", map[string]any{"name": "X"}), http.StatusNotFound, "not_found")
}

// TestTooManyCostCenters: cost centre 201 is 409, inactive ones count.
func TestTooManyCostCenters(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	for i := range store.MaxCostCenters {
		e.createCostCenter(setup, map[string]any{"name": fmt.Sprintf("Vorhaben %d", i), "active": i%2 == 0})
	}
	wantError(t, e.do(setup, "POST", "/api/cost-centers", map[string]any{"name": "Eins zu viel"}), http.StatusConflict, "too_many_cost_centers")
}

// TestCategoryExportErase: export names the categories (id, key) and cost
// centres (id) an account created, erase clears created_by_sub; the logs
// hold no names, keys, IDs or subjects (AK 8).
func TestCategoryExportErase(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	kasse := e.signIn("sub-kasse", allRights...)
	mustStatus(t, e.do(kasse, "POST", "/api/categories/template", map[string]any{"template": "SUPPORT"}), http.StatusOK)
	lottery := e.createCategory(kasse, category())
	fest := e.createCostCenter(kasse, map[string]any{"name": "Sommerfest"})
	ball := e.createCostCenter(kasse, map[string]any{"name": "Fußball", "department_id": "dep-fussball"})
	other := e.signIn("sub-other", allRights...)
	e.createCostCenter(other, map[string]any{"name": "Chor"})
	wantError(t, e.do(kasse, "POST", "/api/cost-centers", map[string]any{"name": "Tennis", "department_id": "dep-tennis"}), http.StatusUnprocessableEntity, "unknown_department")
	e.core.SetDepartmentsStatus(http.StatusBadGateway)
	wantError(t, e.do(kasse, "PATCH", "/api/cost-centers/"+fest.ID, map[string]any{"department_id": "dep-chor"}), http.StatusServiceUnavailable, "core_unavailable")

	w := e.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	d := decodeBody[exportDoc[store.AccountExport]](t, w).Data
	if len(d.CategoriesCreated) != 13 || len(d.CostCentersCreated) != 2 || len(d.AuditLog) != 4 {
		t.Fatalf("export %s", w.Body.String())
	}
	keys := map[string]string{}
	for _, c := range d.CategoriesCreated {
		keys[c.Key] = c.ID
	}
	if keys["lottery"] != lottery.ID || keys["forwarding"] == "" {
		t.Fatalf("categories %+v", d.CategoriesCreated)
	}
	ids := map[string]bool{d.CostCentersCreated[0].ID: true, d.CostCentersCreated[1].ID: true}
	if !ids[fest.ID] || !ids[ball.ID] {
		t.Fatalf("cost centres %+v", d.CostCentersCreated)
	}
	for _, s := range []string{"Tombola", "Sommerfest", "Fußball", "dep-fussball", "Chor"} {
		if strings.Contains(w.Body.String(), s) {
			t.Errorf("export holds %q", s)
		}
	}
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	for _, q := range []string{
		`SELECT count(*) FROM categories WHERE created_by_sub IS NOT NULL`,
		`SELECT count(*) FROM cost_centers WHERE created_by_sub = 'sub-kasse'`,
	} {
		if n := e.query(q); n != int64(0) {
			t.Errorf("%s: %v", q, n)
		}
	}
	if n := e.query(`SELECT count(*) FROM cost_centers WHERE created_by_sub = 'sub-other'`); n != int64(1) {
		t.Fatalf("other account %v", n)
	}
	after := decodeBody[exportDoc[store.AccountExport]](t, e.vosCall("GET", "/vos/export?subject=sub-kasse")).Data
	if len(after.CategoriesCreated)+len(after.CostCentersCreated) != 0 || len(after.AuditLog) != 4 {
		t.Fatalf("after erase %+v", after)
	}

	logs := e.logs.String()
	for _, want := range []string{`"route":"/api/categories/template"`, `"route":"/api/cost-centers/{id}"`, `"msg":"core unavailable"`} {
		if !strings.Contains(logs, want) {
			t.Errorf("log lacks %s", want)
		}
	}
	for _, secret := range []string{"sub-kasse", "sub-other", "Tombola", "Raffle", "lottery", "forwarding", "SUPPORT", "Sommerfest", "Fußball", "Chor",
		"dep-fussball", "dep-tennis", "dep-chor", "8200", lottery.ID, fest.ID, ball.ID} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// TestDepartments: GET /api/departments needs a session (401) and
// finanzen.einrichten (403); it hands on exactly id and name of each
// department of the core, a failing core is 503 core_unavailable, and the
// log names no department.
func TestDepartments(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	type dep struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	tests := []struct {
		name   string
		cookie *http.Cookie
		status int // of the departments at the core, 0 is normal
		want   int
		code   string
	}{
		{"no session", nil, 0, http.StatusUnauthorized, "unauthorized"},
		{"read only", e.signIn("sub-read", RightRead), 0, http.StatusForbidden, "forbidden"},
		{"book and close", e.signIn("sub-book", RightRead, RightBook, RightClose), 0, http.StatusForbidden, "forbidden"},
		{"setup", e.signIn("sub-setup", RightRead, RightSetup), 0, http.StatusOK, ""},
		{"core fails", e.signIn("sub-setup2", RightRead, RightSetup), http.StatusInternalServerError, http.StatusServiceUnavailable, "core_unavailable"},
		{"core refuses", e.signIn("sub-setup3", RightRead, RightSetup), http.StatusForbidden, http.StatusServiceUnavailable, "core_unavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e.core.SetDepartmentsStatus(tt.status)
			defer e.core.SetDepartmentsStatus(0)
			w := e.do(tt.cookie, "GET", "/api/departments", nil)
			if tt.want != http.StatusOK {
				wantError(t, w, tt.want, tt.code)
				return
			}
			mustStatus(t, w, http.StatusOK)
			var raw map[string][]map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil || len(raw) != 1 {
				t.Fatalf("%s: %v", w.Body.String(), err)
			}
			for _, d := range raw["departments"] {
				if len(d) != 2 {
					t.Fatalf("more than id and name: %v", d)
				}
			}
			got := decodeBody[struct{ Departments []dep }](t, w).Departments
			want := []dep{{"dep-chor", "Abteilung dep-chor"}, {"dep-fussball", "Abteilung dep-fussball"}}
			if !slices.Equal(got, want) {
				t.Fatalf("%v", got)
			}
		})
	}
	if n := e.query(`SELECT count(*) FROM audit_log`); n != int64(0) {
		t.Fatalf("listing the departments wrote %v audit lines", n)
	}
	logs := e.logs.String()
	for _, s := range []string{"Abteilung", "dep-chor", "dep-fussball", "Erwachsene"} {
		if strings.Contains(logs, s) {
			t.Errorf("log names %q: %s", s, logs)
		}
	}
	if !strings.Contains(logs, `"route":"/api/departments"`) {
		t.Errorf("no request line: %s", logs)
	}
}
