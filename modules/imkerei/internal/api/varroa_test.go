package api_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
)

// varroaCountT is what the tests read of a varroa count.
type varroaCountT struct {
	ID                string   `json:"id"`
	HiveID            string   `json:"hiveId"`
	ApiaryID          string   `json:"apiaryId"`
	Method            string   `json:"method"`
	Date              string   `json:"date"`
	Days              *int     `json:"days"`
	Value             *float64 `json:"value"`
	CreatedByUserName *string  `json:"createdByUserName"`
	CanDelete         bool     `json:"canDelete"`
}

type varroaStatusT struct {
	HiveID          string   `json:"hiveId"`
	CountID         string   `json:"countId"`
	Value           float64  `json:"value"`
	Threshold       *float64 `json:"threshold"`
	TreatmentNeeded bool     `json:"treatmentNeeded"`
}

// varroaFixture: Anna keeps "Garten" with a hive, Bernd helps there as
// EDITOR with the help right alone, Dieter looks as VIEWER; Clara keeps
// "Wald".
type varroaFixture struct {
	*env
	ca, helper, viewer, cc *http.Cookie
	apiary, hive, wald     string
	waldHive               string
}

func newVarroaFixture(t *testing.T) *varroaFixture {
	t.Helper()
	e := newEnv(t)
	e.now = time.Date(2026, 7, 20, 10, 0, 0, 0, time.UTC)
	f := &varroaFixture{env: e, ca: e.signIn(anna), cc: e.signIn(clara)}
	create := func(c *http.Cookie, path string, body map[string]any) string {
		t.Helper()
		w := e.call(c, "POST", path, body)
		mustStatus(t, w, http.StatusCreated)
		var out idJSON
		decodeBody(t, w, &out)
		return out.ID
	}
	f.apiary = create(f.ca, "/api/apiaries", map[string]any{"name": "Garten"})
	f.hive = create(f.ca, "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": f.apiary})
	f.wald = create(f.cc, "/api/apiaries", map[string]any{"name": "Wald"})
	f.waldHive = create(f.cc, "/api/hives", map[string]any{"name": "Waldvolk", "apiaryId": f.wald})
	mustStatus(t, e.call(f.ca, "POST", "/api/apiaries/"+f.apiary+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), http.StatusCreated)
	mustStatus(t, e.call(f.ca, "POST", "/api/apiaries/"+f.apiary+"/members", map[string]any{"userId": dieter.sub, "role": "VIEWER"}), http.StatusCreated)
	f.helper = e.signIn(user{bernd.sub, bernd.name, []string{api.RightHelp}})
	f.viewer = e.signIn(dieter)
	return f
}

func fallBody(id, hive, date, board string, mites int) map[string]any {
	b := map[string]any{"hiveId": hive, "method": "NATURAL_FALL", "date": date, "boardInsertedAt": board, "mites": mites}
	if id != "" {
		b["id"] = id
	}
	return b
}

const countID = "6a1f0e2d-3c4b-4a59-8b7c-2d1e0f9a8b7c"

// TestVarroaCountRights: a helper with the help right as EDITOR counts,
// a VIEWER gets 403, an apiary of others 404; a repeat of the same id is
// the same count; a helper deletes only its own count.
func TestVarroaCountRights(t *testing.T) {
	f := newVarroaFixture(t)
	w := f.call(f.helper, "POST", "/api/varroa-counts", fallBody(countID, f.hive, "2026-07-18", "2026-07-15", 21))
	mustStatus(t, w, http.StatusCreated)
	var c varroaCountT
	decodeBody(t, w, &c)
	if c.ID != countID || c.ApiaryID != f.apiary || c.Days == nil || *c.Days != 3 || c.Value == nil || *c.Value != 7 || !c.CanDelete ||
		c.CreatedByUserName == nil || *c.CreatedByUserName != bernd.name {
		t.Fatalf("created %+v", c)
	}
	w = f.call(f.helper, "POST", "/api/varroa-counts", fallBody(countID, f.hive, "2026-07-18", "2026-07-15", 21))
	mustStatus(t, w, http.StatusOK)
	if n := f.count("varroa_counts", "1 = 1"); n != 1 {
		t.Fatalf("%d counts after the repeat", n)
	}
	mustStatus(t, f.call(f.ca, "POST", "/api/varroa-counts", fallBody(countID, f.hive, "2026-07-18", "2026-07-15", 21)), http.StatusConflict)
	mustStatus(t, f.call(f.viewer, "POST", "/api/varroa-counts", fallBody("", f.hive, "2026-07-18", "2026-07-15", 3)), http.StatusForbidden)
	mustStatus(t, f.call(f.helper, "POST", "/api/varroa-counts", fallBody("", f.waldHive, "2026-07-18", "2026-07-15", 3)), http.StatusNotFound)
	mustStatus(t, f.call(f.helper, "GET", "/api/varroa-counts?hiveId="+f.waldHive, nil), http.StatusOK)

	w = f.call(f.ca, "POST", "/api/varroa-counts", map[string]any{"hiveId": f.hive, "method": "SUGAR_ROLL", "date": "2026-07-19", "beeGrams": 50, "mites": 6})
	mustStatus(t, w, http.StatusCreated)
	var keeper varroaCountT
	decodeBody(t, w, &keeper)
	if keeper.Value == nil || *keeper.Value != 1.2 || keeper.Days != nil {
		t.Fatalf("sample %+v", keeper)
	}

	w = f.call(f.viewer, "GET", "/api/varroa-counts?hiveId="+f.hive, nil)
	mustStatus(t, w, http.StatusOK)
	var list []varroaCountT
	decodeBody(t, w, &list)
	if len(list) != 2 || list[0].ID != keeper.ID || list[0].CanDelete || list[1].CanDelete {
		t.Fatalf("viewer's list %+v", list)
	}
	w = f.call(f.helper, "GET", "/api/varroa-counts?hiveId="+f.hive+"&startDate=2026-07-19&endDate=2026-07-19", nil)
	mustStatus(t, w, http.StatusOK)
	decodeBody(t, w, &list)
	if len(list) != 1 || list[0].ID != keeper.ID || list[0].CanDelete {
		t.Fatalf("helper's list %+v", list)
	}

	mustStatus(t, f.call(f.helper, "DELETE", "/api/varroa-counts/"+keeper.ID, nil), http.StatusForbidden)
	mustStatus(t, f.call(f.viewer, "DELETE", "/api/varroa-counts/"+countID, nil), http.StatusForbidden)
	mustStatus(t, f.call(f.cc, "DELETE", "/api/varroa-counts/"+countID, nil), http.StatusNotFound)
	mustStatus(t, f.call(f.helper, "DELETE", "/api/varroa-counts/"+countID, nil), http.StatusNoContent)
	mustStatus(t, f.call(f.ca, "DELETE", "/api/varroa-counts/"+keeper.ID, nil), http.StatusNoContent)
	mustStatus(t, f.call(f.ca, "GET", "/api/varroa-counts/"+keeper.ID, nil), http.StatusNotFound)
}

func TestVarroaCountValidation(t *testing.T) {
	f := newVarroaFixture(t)
	const secret = "Geheimnotiz"
	sample := func(over map[string]any) map[string]any {
		b := map[string]any{"hiveId": f.hive, "method": "ALCOHOL_WASH", "date": "2026-07-18", "beeGrams": 50, "mites": 3}
		for k, v := range over {
			if v == "-" {
				delete(b, k)
				continue
			}
			b[k] = v
		}
		return b
	}
	for _, tc := range []struct {
		name string
		body map[string]any
		want string
	}{
		{"no hive", sample(map[string]any{"hiveId": "-"}), "hiveId is required"},
		{"method", sample(map[string]any{"method": "GUESS"}), "method must be one of NATURAL_FALL, SUGAR_ROLL, ALCOHOL_WASH"},
		{"no date", sample(map[string]any{"date": "-"}), "date is required"},
		{"date with time", sample(map[string]any{"date": "2026-07-18T10:00:00.000Z"}), "date must be a day as YYYY-MM-DD"},
		{"future", sample(map[string]any{"date": "2026-07-22"}), "date must not be in the future"},
		{"no mites", sample(map[string]any{"mites": "-"}), "mites is required"},
		{"too many mites", sample(map[string]any{"mites": 100001}), "mites must be 0 to 100000"},
		{"no grams", sample(map[string]any{"beeGrams": "-"}), "a sample needs beeGrams and no boardInsertedAt"},
		{"sample with board", sample(map[string]any{"boardInsertedAt": "2026-07-15"}), "a sample needs beeGrams and no boardInsertedAt"},
		{"too heavy", sample(map[string]any{"beeGrams": 501}), "beeGrams must be 1 to 500"},
		{"fall with grams", sample(map[string]any{"method": "NATURAL_FALL", "boardInsertedAt": "2026-07-15"}),
			"a natural fall needs boardInsertedAt and no beeGrams"},
		{"fall over 0 days", sample(map[string]any{"method": "NATURAL_FALL", "beeGrams": "-", "boardInsertedAt": "2026-07-18"}),
			"boardInsertedAt must be 1 to 30 days before date"},
		{"fall over 31 days", sample(map[string]any{"method": "NATURAL_FALL", "beeGrams": "-", "boardInsertedAt": "2026-06-17"}),
			"boardInsertedAt must be 1 to 30 days before date"},
		{"note too long", sample(map[string]any{"note": secret + strings.Repeat("x", 1000)}), "note is too long"},
		{"unknown field", sample(map[string]any{"photo": secret}), `invalid JSON: json: unknown field "photo"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := f.call(f.ca, "POST", "/api/varroa-counts", tc.body)
			mustFail(t, w, http.StatusBadRequest, tc.want)
			if strings.Contains(w.Body.String(), secret) {
				t.Errorf("the answer names the value: %s", w.Body.String())
			}
		})
	}
	if n := f.count("varroa_counts", "1 = 1"); n != 0 {
		t.Fatalf("%d counts stored", n)
	}
	mustStatus(t, f.call(f.ca, "POST", "/api/varroa-counts", fallBody("", f.hive, "2026-07-18", "2026-06-18", 30)), http.StatusCreated)
	mustStatus(t, f.call(f.ca, "GET", "/api/varroa-counts?startDate=gestern", nil), http.StatusBadRequest)
}

// TestVarroaStatusAPI: the hint "treatment needed" for keeper and
// helpers, gone after a TREATMENT, with the keeper's own threshold.
func TestVarroaStatusAPI(t *testing.T) {
	f := newVarroaFixture(t)
	status := func(c *http.Cookie, query string) []varroaStatusT {
		t.Helper()
		w := f.call(c, "GET", "/api/varroa/status"+query, nil)
		mustStatus(t, w, http.StatusOK)
		var list []varroaStatusT
		decodeBody(t, w, &list)
		return list
	}
	mustStatus(t, f.call(f.helper, "POST", "/api/varroa-counts", fallBody(countID, f.hive, "2026-07-18", "2026-07-17", 9)), http.StatusCreated)
	mustStatus(t, f.call(f.cc, "POST", "/api/varroa-counts", fallBody("", f.waldHive, "2026-07-18", "2026-07-17", 90)), http.StatusCreated)
	if l := status(f.helper, ""); len(l) != 1 || l[0].TreatmentNeeded || *l[0].Threshold != 10 || l[0].Value != 9 {
		t.Fatalf("below the default: %+v", l)
	}
	months := make([]map[string]any, 0, 12)
	for m := 1; m <= 12; m++ {
		months = append(months, map[string]any{"month": m, "fallPerDay": 8, "per10g": nil})
	}
	mustStatus(t, f.call(f.helper, "PUT", "/api/varroa/thresholds", map[string]any{"months": months}), http.StatusForbidden)
	mustStatus(t, f.call(f.ca, "PUT", "/api/varroa/thresholds", map[string]any{"months": months}), http.StatusOK)
	for _, c := range []*http.Cookie{f.ca, f.helper, f.viewer} {
		if l := status(c, "?apiaryId="+f.apiary); len(l) != 1 || !l[0].TreatmentNeeded || *l[0].Threshold != 8 || l[0].CountID != countID {
			t.Errorf("own threshold 8: %+v", l)
		}
	}
	if l := status(f.cc, "?apiaryId="+f.wald); len(l) != 1 || !l[0].TreatmentNeeded || l[0].HiveID != f.waldHive {
		t.Errorf("Clara: %+v", l)
	}
	mustStatus(t, f.call(f.cc, "GET", "/api/varroa/status?apiaryId="+f.apiary, nil), http.StatusNotFound)
	mustStatus(t, f.call(f.ca, "POST", "/api/actions", action("TREATMENT", map[string]any{"product": "Ameisensäure", "unit": "ml"},
		map[string]any{"hiveId": f.hive, "date": "2026-07-19T08:00:00.000Z"})), http.StatusCreated)
	if l := status(f.helper, ""); len(l) != 1 || l[0].TreatmentNeeded {
		t.Errorf("after the treatment: %+v", l)
	}
}

type thresholdsT struct {
	Months []struct {
		Month             int      `json:"month"`
		FallPerDay        *float64 `json:"fallPerDay"`
		Per10g            *float64 `json:"per10g"`
		DefaultFallPerDay *float64 `json:"defaultFallPerDay"`
		Custom            bool     `json:"custom"`
	} `json:"months"`
	ConfirmedAt *string `json:"confirmedAt"`
}

// TestVarroaThresholdsAPI: defaults to check, saved, reset; a helper
// reads the keeper's values at the apiary only.
func TestVarroaThresholdsAPI(t *testing.T) {
	f := newVarroaFixture(t)
	get := func(c *http.Cookie, query string) thresholdsT {
		t.Helper()
		w := f.call(c, "GET", "/api/varroa/thresholds"+query, nil)
		mustStatus(t, w, http.StatusOK)
		var out thresholdsT
		decodeBody(t, w, &out)
		return out
	}
	th := get(f.ca, "")
	if len(th.Months) != 12 || th.ConfirmedAt != nil || *th.Months[6].FallPerDay != 10 || th.Months[3].FallPerDay != nil || th.Months[0].Custom {
		t.Fatalf("defaults %+v", th)
	}
	months := make([]map[string]any, 0, 12)
	for m := 1; m <= 12; m++ {
		months = append(months, map[string]any{"month": m, "fallPerDay": nil, "per10g": nil})
	}
	months[6]["fallPerDay"] = 7.5
	mustStatus(t, f.call(f.ca, "PUT", "/api/varroa/thresholds", map[string]any{"months": months}), http.StatusOK)
	th = get(f.ca, "")
	if th.ConfirmedAt == nil || *th.Months[6].FallPerDay != 7.5 || *th.Months[6].DefaultFallPerDay != 10 || !th.Months[6].Custom {
		t.Fatalf("saved %+v", th)
	}
	if h := get(f.helper, "?apiaryId="+f.apiary); h.ConfirmedAt != nil || *h.Months[6].FallPerDay != 7.5 {
		t.Fatalf("helper %+v", h)
	}
	mustStatus(t, f.call(f.helper, "GET", "/api/varroa/thresholds", nil), http.StatusForbidden)
	mustStatus(t, f.call(f.cc, "GET", "/api/varroa/thresholds?apiaryId="+f.apiary, nil), http.StatusNotFound)
	for _, tc := range []struct {
		name string
		body any
		want string
	}{
		{"eleven months", map[string]any{"months": months[:11]}, "months must hold the twelve months"},
		{"a month twice", map[string]any{"months": append(append([]map[string]any{}, months[:11]...), months[0])},
			"months must hold each month 1 to 12 once"},
		{"negative", map[string]any{"months": append(append([]map[string]any{}, months[:11]...),
			map[string]any{"month": 12, "fallPerDay": -1, "per10g": nil})}, "a threshold must be 0 to 1000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mustFail(t, f.call(f.ca, "PUT", "/api/varroa/thresholds", tc.body), http.StatusBadRequest, tc.want)
		})
	}
	mustStatus(t, f.call(f.helper, "POST", "/api/varroa/thresholds/reset", nil), http.StatusForbidden)
	w := f.call(f.ca, "POST", "/api/varroa/thresholds/reset", nil)
	mustStatus(t, w, http.StatusOK)
	th = get(f.ca, "")
	if th.ConfirmedAt != nil || *th.Months[6].FallPerDay != 10 || th.Months[6].Custom {
		t.Fatalf("reset %+v", th)
	}
}

// TestVarroaExportErase: the counts in the hive and the own thresholds in
// the export; erase of the helper unlinks its count, that of the keeper
// takes everything.
func TestVarroaExportErase(t *testing.T) {
	f := newVarroaFixture(t)
	mustStatus(t, f.call(f.helper, "POST", "/api/varroa-counts", fallBody(countID, f.hive, "2026-07-18", "2026-07-17", 9)), http.StatusCreated)
	months := make([]map[string]any, 0, 12)
	for m := 1; m <= 12; m++ {
		months = append(months, map[string]any{"month": m, "fallPerDay": 4, "per10g": 2})
	}
	mustStatus(t, f.call(f.ca, "PUT", "/api/varroa/thresholds", map[string]any{"months": months}), http.StatusOK)
	var export struct {
		Apiaries []struct {
			Hives []struct {
				VarroaCounts []struct {
					ID               string `json:"id"`
					CreatedBySubject bool   `json:"createdBySubject"`
				} `json:"varroaCounts"`
			} `json:"hives"`
		} `json:"apiaries"`
		AuthoredVarroaCounts []struct {
			ID, HiveID string
		} `json:"authoredVarroaCounts"`
		VarroaThresholds *thresholdsT `json:"varroaThresholds"`
	}
	w := f.vosExport(anna.sub)
	mustStatus(t, w, http.StatusOK)
	decodeBody(t, w, &export)
	if c := export.Apiaries[0].Hives[0].VarroaCounts; len(c) != 1 || c[0].ID != countID || c[0].CreatedBySubject {
		t.Fatalf("keeper's export: %+v", export.Apiaries)
	}
	if th := export.VarroaThresholds; th == nil || th.ConfirmedAt == nil || *th.Months[0].FallPerDay != 4 {
		t.Fatalf("thresholds: %+v", th)
	}
	w = f.vosExport(bernd.sub)
	mustStatus(t, w, http.StatusOK)
	export.VarroaThresholds = nil
	decodeBody(t, w, &export)
	if a := export.AuthoredVarroaCounts; len(a) != 1 || a[0].ID != countID || a[0].HiveID != f.hive || export.VarroaThresholds != nil {
		t.Fatalf("helper's export: %+v", export)
	}
	mustStatus(t, f.vosCall("POST", "/vos/erase?subject="+bernd.sub), http.StatusOK)
	if n := f.count("varroa_counts", "created_by_sub IS NULL"); n != 1 {
		t.Fatalf("%d unlinked counts", n)
	}
	mustStatus(t, f.vosCall("POST", "/vos/erase?subject="+anna.sub), http.StatusOK)
	for _, table := range []string{"varroa_counts", "varroa_thresholds", "varroa_threshold_reviews"} {
		if n := f.count(table, "1 = 1"); n != 0 {
			t.Errorf("%s: %d rows", table, n)
		}
	}
}
