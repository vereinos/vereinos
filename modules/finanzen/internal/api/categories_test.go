package api

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

func category() map[string]any {
	return map[string]any{"key": "lottery", "name_de": "Tombola", "name_en": "Raffle", "direction": "IN", "default_area": "WGB",
		"taxable_turnover": true, "chart_account": "8200"}
}

func (e *env) createCategory(cookie *http.Cookie, body map[string]any) store.Category {
	e.t.Helper()
	w := e.do(cookie, "POST", "/api/categories", body)
	mustStatus(e.t, w, http.StatusCreated)
	return decodeBody[store.Category](e.t, w)
}

func (e *env) categories(cookie *http.Cookie, query string) []store.Category {
	e.t.Helper()
	w := e.do(cookie, "GET", "/api/categories"+query, nil)
	mustStatus(e.t, w, http.StatusOK)
	return decodeBody[[]store.Category](e.t, w)
}

func (e *env) audits(action string) int64 {
	e.t.Helper()
	return e.query(`SELECT count(*) FROM audit_log WHERE action = ?`, action).(int64)
}

// TestTemplate: SPORT on an empty database creates its 20 categories,
// again none; CULTURE adds only the missing ones and leaves renamed and
// inactive ones alone; settings.template follows; reading needs
// finanzen.lesen, applying finanzen.einrichten (AK 3, 7, 9).
func TestTemplate(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	reader := e.signIn("sub-read", RightRead)
	st := decodeBody[map[string]any](t, e.do(reader, "GET", "/api/settings", nil))
	if v, ok := st["template"]; !ok || v != nil {
		t.Fatalf("settings %v", st)
	}

	w := e.do(setup, "POST", "/api/categories/template", map[string]any{"template": "SPORT"})
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.TemplateResult](t, w); got != (store.TemplateResult{Template: "SPORT", Created: 20}) {
		t.Fatalf("%+v", got)
	}
	list := e.categories(reader, "")
	if len(list) != 20 || e.audits("TEMPLATE_APPLIED") != 1 || e.audits("CATEGORY_CHANGED") != 0 {
		t.Fatalf("%d categories, audit %d", len(list), e.audits("TEMPLATE_APPLIED"))
	}
	// IN first, then OUT, then BOTH, each by name_de.
	order := map[string]int{"IN": 0, "OUT": 1, "BOTH": 2}
	for i := 1; i < len(list); i++ {
		a, b := list[i-1], list[i]
		if order[a.Direction] > order[b.Direction] || (a.Direction == b.Direction && a.NameDe > b.NameDe) {
			t.Fatalf("order: %s before %s", a.Key, b.Key)
		}
	}
	byKey := map[string]store.Category{}
	for _, c := range list {
		byKey[c.Key] = c
	}
	if c := byKey["sport_admission"]; c.DefaultArea != "ZB" || !c.TaxableTurnover || !c.SportEvent || c.NameEn == nil || *c.NameEn != "Admission to sports events" {
		t.Fatalf("sport_admission %+v", c)
	}
	st = decodeBody[map[string]any](t, e.do(reader, "GET", "/api/settings", nil))
	if st["template"] != "SPORT" {
		t.Fatalf("settings %v", st)
	}

	w = e.do(setup, "POST", "/api/categories/template", map[string]any{"template": "SPORT"})
	if got := decodeBody[store.TemplateResult](t, w); got.Created != 0 || e.audits("TEMPLATE_APPLIED") != 1 {
		t.Fatalf("again: %+v, audit %d", got, e.audits("TEMPLATE_APPLIED"))
	}

	// Renamed and deactivated categories stay as they are.
	bar, advertising := byKey["bar_sales"], byKey["advertising"]
	mustStatus(t, e.do(setup, "PATCH", "/api/categories/"+bar.ID, map[string]any{"name_de": "Vereinsheim"}), http.StatusOK)
	mustStatus(t, e.do(setup, "PATCH", "/api/categories/"+advertising.ID, map[string]any{"active": false}), http.StatusOK)
	w = e.do(setup, "POST", "/api/categories/template", map[string]any{"template": "CULTURE"})
	if got := decodeBody[store.TemplateResult](t, w); got != (store.TemplateResult{Template: "CULTURE", Created: 4}) {
		t.Fatalf("culture %+v", got)
	}
	all := e.categories(reader, "?active=all")
	if len(all) != 24 || len(e.categories(reader, "")) != 23 {
		t.Fatalf("%d categories", len(all))
	}
	for _, c := range all {
		switch c.Key {
		case "bar_sales":
			if c.NameDe != "Vereinsheim" || !c.Active {
				t.Errorf("bar_sales %+v", c)
			}
		case "advertising":
			if c.Active {
				t.Errorf("advertising %+v", c)
			}
		}
	}
	if st = decodeBody[map[string]any](t, e.do(reader, "GET", "/api/settings", nil)); st["template"] != "CULTURE" {
		t.Fatalf("settings %v", st)
	}
	// EMPTY creates nothing but is a choice too; again it changes nothing.
	for i, want := range []int64{3, 3, 4} {
		tmpl := "EMPTY"
		if i == 2 {
			tmpl = "CULTURE"
		}
		w = e.do(setup, "POST", "/api/categories/template", map[string]any{"template": tmpl})
		if got := decodeBody[store.TemplateResult](t, w); got.Created != 0 || e.audits("TEMPLATE_APPLIED") != want {
			t.Fatalf("%s: %+v, audit %d", tmpl, got, e.audits("TEMPLATE_APPLIED"))
		}
	}
	if n := e.query(`SELECT count(*) FROM audit_log WHERE action = 'TEMPLATE_APPLIED' AND object_id = 'EMPTY' AND detail = 'CREATED'`); n != int64(1) {
		t.Fatalf("EMPTY rows %v", n)
	}

	for _, body := range []any{
		map[string]any{"template": "MUSIC"}, map[string]any{"template": "sport"}, map[string]any{}, map[string]any{"template": "SPORT", "x": 1}, "[]",
	} {
		wantError(t, e.do(setup, "POST", "/api/categories/template", body), http.StatusBadRequest, "invalid")
	}
	wantError(t, e.do(reader, "POST", "/api/categories/template", map[string]any{"template": "SUPPORT"}), http.StatusForbidden, "forbidden")
	wantError(t, e.do(setup, "GET", "/api/categories?active=yes", nil), http.StatusBadRequest, "invalid")
	wantError(t, e.do(e.signIn("sub-none"), "GET", "/api/categories", nil), http.StatusForbidden, "forbidden")
}

// TestTemplateLimit: a template may fill up to MaxCategories, not
// beyond; it then creates nothing.
func TestTemplateLimit(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", allRights...)
	for i := range store.MaxCategories - 12 {
		e.createCategory(setup, map[string]any{"key": fmt.Sprintf("c%03d", i), "name_de": "Kategorie", "direction": "OUT", "default_area": "IDEELL"})
	}
	if got := decodeBody[store.TemplateResult](t, e.do(setup, "POST", "/api/categories/template", map[string]any{"template": "SUPPORT"})); got.Created != 12 {
		t.Fatalf("%+v", got)
	}
	wantError(t, e.do(setup, "POST", "/api/categories", map[string]any{"key": "more", "name_de": "Mehr", "direction": "OUT", "default_area": "IDEELL"}),
		http.StatusConflict, "too_many_categories")
	wantError(t, e.do(setup, "POST", "/api/categories/template", map[string]any{"template": "SPORT"}), http.StatusConflict, "too_many_categories")
	if n := e.query(`SELECT count(*) FROM categories`); n != int64(store.MaxCategories) {
		t.Fatalf("%v categories", n)
	}
	// Nothing missing, nothing to create.
	mustStatus(t, e.do(setup, "POST", "/api/categories/template", map[string]any{"template": "SUPPORT"}), http.StatusOK)
}

// TestCreateCategory: every rule of POST /api/categories (AK 4, 7).
func TestCreateCategory(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	c := e.createCategory(setup, category())
	if c.Key != "lottery" || c.NameDe != "Tombola" || *c.NameEn != "Raffle" || c.Direction != "IN" || c.DefaultArea != "WGB" || !c.TaxableTurnover ||
		c.SportEvent || *c.ChartAccount != "8200" || !c.Active || len(c.ID) != 36 || c.CreatedAt == "" {
		t.Fatalf("%+v", c)
	}
	if n := e.query(`SELECT count(*) FROM audit_log WHERE action = 'CATEGORY_CHANGED' AND detail = 'CREATED' AND object_id = ?`, c.ID); n != int64(1) {
		t.Fatalf("audit rows %v", n)
	}
	minimal := e.createCategory(setup, map[string]any{"key": "ab", "name_de": "  Kurz  ", "direction": "BOTH", "default_area": "VV"})
	if minimal.NameDe != "Kurz" || minimal.NameEn != nil || minimal.ChartAccount != nil || minimal.TaxableTurnover || minimal.SportEvent {
		t.Fatalf("%+v", minimal)
	}
	e.createCategory(setup, map[string]any{"key": "k" + strings.Repeat("_", 39), "name_de": strings.Repeat("ä", 60), "name_en": strings.Repeat("é", 60),
		"direction": "IN", "default_area": "ZB", "sport_event": true, "chart_account": "12345678"})
	count := e.query(`SELECT count(*) FROM categories`)
	for _, tc := range []struct {
		name  string
		field string
		value any
	}{
		{"key one character", "key", "a"},
		{"key 41 characters", "key", "k" + strings.Repeat("a", 40)},
		{"key upper case", "key", "Lottery"},
		{"key starts with digit", "key", "1lottery"},
		{"key starts with underscore", "key", "_lottery"},
		{"key with dash", "key", "lot-tery"},
		{"key missing", "key", "<delete>"},
		{"name_de empty", "name_de", ""},
		{"name_de blank", "name_de", "   "},
		{"name_de 61 characters", "name_de", strings.Repeat("ä", 61)},
		{"name_de control", "name_de", "Tom\nbola"},
		{"name_de bidi override", "name_de", "Tom‮bola"},
		{"name_de zero width", "name_de", "Tom​bola"},
		{"name_de missing", "name_de", "<delete>"},
		{"name_en empty", "name_en", ""},
		{"name_en 61 characters", "name_en", strings.Repeat("e", 61)},
		{"name_en format", "name_en", "Raf​fle"},
		{"direction unknown", "direction", "TRANSFER"},
		{"direction lower case", "direction", "in"},
		{"direction missing", "direction", "<delete>"},
		{"area unknown", "default_area", "SPORT"},
		{"area null", "default_area", nil},
		{"area missing", "default_area", "<delete>"},
		{"chart account three digits", "chart_account", "820"},
		{"chart account nine digits", "chart_account", "820000000"},
		{"chart account letters", "chart_account", "82A0"},
		{"chart account number", "chart_account", 8200},
		{"taxable turnover string", "taxable_turnover", "true"},
		{"active on create", "active", true},
		{"unknown field", "tax_rate", 19},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := maps.Clone(category())
			body["key"] = "new_one"
			if tc.value == "<delete>" {
				delete(body, tc.field)
			} else {
				body[tc.field] = tc.value
			}
			wantError(t, e.do(setup, "POST", "/api/categories", body), http.StatusBadRequest, "invalid")
		})
	}
	for _, dir := range []string{"OUT", "BOTH"} {
		for _, mark := range []string{"taxable_turnover", "sport_event"} {
			t.Run(dir+" with "+mark, func(t *testing.T) {
				body := map[string]any{"key": "new_one", "name_de": "Neu", "direction": dir, "default_area": "IDEELL", mark: true}
				wantError(t, e.do(setup, "POST", "/api/categories", body), http.StatusBadRequest, "invalid")
			})
		}
	}
	if n := e.query(`SELECT count(*) FROM categories`); n != count {
		t.Fatalf("an invalid POST created a category: %v", n)
	}
	wantError(t, e.do(setup, "POST", "/api/categories", category()), http.StatusConflict, "key_exists")
	wantError(t, e.do(e.signIn("sub-read", RightRead), "POST", "/api/categories", category()), http.StatusForbidden, "forbidden")
	wantError(t, e.doOrigin(setup, "https://evil.example", "POST", "/api/categories", category()), http.StatusForbidden, "forbidden")
	if n := e.audits("CATEGORY_CHANGED"); n != 3 {
		t.Fatalf("audit rows %d", n)
	}
}

// TestPatchCategory: what may change, what never does, and the audit
// rows (AK 4, 7).
func TestPatchCategory(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	c := e.createCategory(setup, category())
	out := e.createCategory(setup, map[string]any{"key": "rent", "name_de": "Miete", "direction": "OUT", "default_area": "IDEELL"})
	patch := func(id string, body any) store.Category {
		t.Helper()
		w := e.do(setup, "PATCH", "/api/categories/"+id, body)
		mustStatus(t, w, http.StatusOK)
		return decodeBody[store.Category](t, w)
	}
	got := patch(c.ID, map[string]any{"name_de": " Losverkauf ", "name_en": nil, "default_area": "ZB", "taxable_turnover": false, "sport_event": true, "chart_account": nil})
	if got.NameDe != "Losverkauf" || got.NameEn != nil || got.DefaultArea != "ZB" || got.TaxableTurnover || !got.SportEvent || got.ChartAccount != nil ||
		got.Key != "lottery" || got.Direction != "IN" || !got.Active {
		t.Fatalf("%+v", got)
	}
	auditOf := func(id, detail string) int64 {
		return e.query(`SELECT count(*) FROM audit_log WHERE action = 'CATEGORY_CHANGED' AND object_id = ? AND detail = ?`, id, detail).(int64)
	}
	if auditOf(c.ID, "UPDATED") != 1 {
		t.Fatal("no UPDATED")
	}
	// The same values again change nothing and write nothing.
	patch(c.ID, map[string]any{"name_de": "Losverkauf", "default_area": "ZB", "sport_event": true})
	patch(c.ID, map[string]any{"active": true})
	if n := e.audits("CATEGORY_CHANGED"); n != 3 {
		t.Fatalf("audit rows %d", n)
	}
	if got := patch(c.ID, map[string]any{"active": false}); got.Active || auditOf(c.ID, "DEACTIVATED") != 1 {
		t.Fatalf("%+v", got)
	}
	if got := patch(c.ID, map[string]any{"active": true}); !got.Active || auditOf(c.ID, "REACTIVATED") != 1 {
		t.Fatalf("%+v", got)
	}
	if got := patch(out.ID, map[string]any{"name_en": "Rent", "chart_account": "4210"}); *got.NameEn != "Rent" || *got.ChartAccount != "4210" {
		t.Fatalf("%+v", got)
	}
	for _, tc := range []struct {
		name string
		id   string
		body any
	}{
		{"key", c.ID, map[string]any{"key": "raffle"}},
		{"direction", c.ID, map[string]any{"direction": "BOTH"}},
		{"key unchanged", c.ID, map[string]any{"key": "lottery"}},
		{"id", c.ID, map[string]any{"id": out.ID}},
		{"empty patch", c.ID, map[string]any{}},
		{"name_de null", c.ID, map[string]any{"name_de": nil}},
		{"name_de empty", c.ID, map[string]any{"name_de": ""}},
		{"name_en 61", c.ID, map[string]any{"name_en": strings.Repeat("x", 61)}},
		{"area null", c.ID, map[string]any{"default_area": nil}},
		{"area unknown", c.ID, map[string]any{"default_area": "SPORT"}},
		{"turnover null", c.ID, map[string]any{"taxable_turnover": nil}},
		{"active null", c.ID, map[string]any{"active": nil}},
		{"chart account short", c.ID, map[string]any{"chart_account": "12"}},
		{"turnover on expense", out.ID, map[string]any{"taxable_turnover": true}},
		{"sport event on expense", out.ID, map[string]any{"sport_event": true}},
		{"not json", c.ID, "{"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantError(t, e.do(setup, "PATCH", "/api/categories/"+tc.id, tc.body), http.StatusBadRequest, "invalid")
		})
	}
	wantError(t, e.do(setup, "PATCH", "/api/categories/dddddddd-dddd-4ddd-8ddd-dddddddddddd", map[string]any{"active": false}), http.StatusNotFound, "not_found")
	wantError(t, e.do(e.signIn("sub-read", RightRead), "PATCH", "/api/categories/"+c.ID, map[string]any{"active": false}), http.StatusForbidden, "forbidden")
	if n := e.audits("CATEGORY_CHANGED"); n != 6 {
		t.Fatalf("audit rows %d", n)
	}
	// detail holds no names.
	if n := e.query(`SELECT count(*) FROM audit_log WHERE detail NOT IN ('CREATED', 'UPDATED', 'DEACTIVATED', 'REACTIVATED')`); n != int64(0) {
		t.Fatalf("details %v", n)
	}
}
