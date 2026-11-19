package api_test

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

type moveOutJSON struct {
	ID             string  `json:"id"`
	HiveID         string  `json:"hiveId"`
	GroupID        string  `json:"groupId"`
	Date           string  `json:"date"`
	FromApiaryID   *string `json:"fromApiaryId"`
	FromApiaryName *string `json:"fromApiaryName"`
	ToApiaryID     *string `json:"toApiaryId"`
	ToApiaryName   *string `json:"toApiaryName"`
	Notes          *string `json:"notes"`
	Latest         bool    `json:"latest"`
}

// moves reads the moves of hive id as c.
func (e *env) moves(c *http.Cookie, id string) []moveOutJSON {
	e.t.Helper()
	w := e.call(c, "GET", "/api/hives/"+id+"/moves", nil)
	mustStatus(e.t, w, http.StatusOK)
	var list []moveOutJSON
	decodeBody(e.t, w, &list)
	return list
}

// TestMovesAPI: moving, its refusals, PATCH as a move of today, undo of
// the latest move only, and what a helper sees of apiaries not shared
// with it.
func TestMovesAPI(t *testing.T) {
	s := newShared(t)
	wiese := s.create(s.anna, "/api/apiaries", map[string]any{"name": "Wiese"})
	s.share(wiese, bernd, "EDITOR")
	body := func(to, date string) map[string]any {
		return map[string]any{"hiveIds": []string{s.h.ID}, "toApiaryId": to, "date": date, "notes": "Raps"}
	}
	for _, tc := range []struct {
		name   string
		body   any
		status int
	}{
		{"future", body(wiese, "2026-10-27"), http.StatusBadRequest},
		{"no hives", map[string]any{"hiveIds": []string{}, "toApiaryId": wiese}, http.StatusBadRequest},
		{"hive twice", map[string]any{"hiveIds": []string{s.h.ID, s.h.ID}, "toApiaryId": wiese}, http.StatusBadRequest},
		{"bad date", body(wiese, "27.10.2026"), http.StatusBadRequest},
		{"apiary of another keeper", body(s.b.ID, "2026-10-20"), http.StatusNotFound},
		{"same apiary", body(s.a.ID, "2026-10-20"), http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mustStatus(t, s.call(s.bernd, "POST", "/api/hives/moves", tc.body), tc.status)
		})
	}
	// A viewer of the hive may not move it.
	mustStatus(t, s.call(s.clara, "POST", "/api/hives/moves", body(wiese, "2026-10-20")), http.StatusForbidden)

	w := s.call(s.bernd, "POST", "/api/hives/moves", body(wiese, "2026-10-20"))
	mustStatus(t, w, http.StatusCreated)
	var created []moveOutJSON
	decodeBody(t, w, &created)
	if len(created) != 1 || *created[0].ToApiaryName != "Wiese" || *created[0].FromApiaryName != "Garten am Bach" ||
		created[0].Date != "2026-10-19T22:00:00.000Z" || *created[0].Notes != "Raps" {
		t.Fatalf("created: %+v", created)
	}
	mustStatus(t, s.call(s.bernd, "POST", "/api/hives/moves", body(s.a.ID, "2026-10-19")), http.StatusBadRequest)

	// An unfinished harvest at the apiary keeps the hive there.
	harvest := s.create(s.anna, "/api/harvests", harvestBody(wiese, map[string]int{s.h.ID: 2}))
	w = s.call(s.anna, "POST", "/api/hives/moves", body(s.a.ID, "2026-10-26"))
	mustStatus(t, w, http.StatusConflict)
	var conflict struct {
		Reason    string `json:"reason"`
		HarvestID string `json:"harvestId"`
	}
	decodeBody(t, w, &conflict)
	if conflict.Reason != "openHarvest" || conflict.HarvestID != harvest {
		t.Errorf("conflict of an open harvest: %+v", conflict)
	}
	mustStatus(t, s.call(s.anna, "PATCH", "/api/hives/"+s.h.ID, map[string]any{"apiaryId": s.a.ID}), http.StatusConflict)
	mustStatus(t, s.call(s.anna, "DELETE", "/api/harvests/"+harvest, nil), http.StatusOK)

	// PATCH is a move of today.
	mustStatus(t, s.call(s.anna, "PATCH", "/api/hives/"+s.h.ID, map[string]any{"apiaryId": s.a.ID}), http.StatusOK)
	list := s.moves(s.anna, s.h.ID)
	if len(list) != 2 || list[0].Date != "2026-10-25T23:00:00.000Z" || !list[0].Latest || list[1].Latest || list[0].Notes != nil ||
		*list[0].ToApiaryID != s.a.ID {
		t.Fatalf("moves after PATCH: %+v", list)
	}

	w = s.call(s.anna, "DELETE", "/api/hives/"+s.h.ID+"/moves/"+list[1].ID, nil)
	mustStatus(t, w, http.StatusConflict)
	conflict.Reason, conflict.HarvestID = "", ""
	decodeBody(t, w, &conflict)
	if conflict.Reason != "notLatest" || conflict.HarvestID != "" {
		t.Errorf("conflict of an older move: %+v", conflict)
	}
	mustStatus(t, s.call(s.anna, "DELETE", "/api/hives/"+s.h.ID+"/moves/nope", nil), http.StatusNotFound)
	mustStatus(t, s.call(s.clara, "DELETE", "/api/hives/"+s.h.ID+"/moves/"+list[0].ID, nil), http.StatusForbidden)
	w = s.call(s.bernd, "DELETE", "/api/hives/"+s.h.ID+"/moves/"+list[0].ID, nil)
	mustStatus(t, w, http.StatusOK)
	var h struct {
		ApiaryID string `json:"apiaryId"`
	}
	decodeBody(t, w, &h)
	if h.ApiaryID != wiese {
		t.Fatalf("hive after the undo stands at %s", h.ApiaryID)
	}

	// A helper of Wiese only sees "another apiary" for the garden.
	s.share(wiese, tom, "VIEWER")
	ct := s.signIn(tom)
	list = s.moves(ct, s.h.ID)
	if len(list) != 1 || list[0].FromApiaryName != nil || list[0].FromApiaryID != nil || *list[0].ToApiaryName != "Wiese" {
		t.Fatalf("moves seen by a helper: %+v", list)
	}
	if strings.Contains(s.call(ct, "GET", "/api/hives/"+s.h.ID+"/moves", nil).Body.String(), "Garten") {
		t.Error("the helper sees the name of the garden")
	}
	for _, p := range []string{"/api/reports/year?year=2026", "/api/reports/year/print?year=2026", "/api/reports/year/csv?year=2026"} {
		mustStatus(t, s.call(ct, "GET", p, nil), http.StatusForbidden)
	}

	// The keeper's export holds the move, the helper's the link.
	if b := s.vosExport(anna.sub).Body.String(); !strings.Contains(b, `"moves":[{"id":"`+list[0].ID) {
		t.Errorf("export of the keeper lacks the move: %s", b)
	}
	if b := s.vosExport(bernd.sub).Body.String(); !strings.Contains(b, `"authoredMoves":[{"id":"`+list[0].ID) {
		t.Errorf("export of the helper lacks the move: %s", b)
	}
}

// TestHarvestOriginAfterMove: a harvest at the garden, then the move to
// the meadow: the harvest still names the garden, the HARVEST action
// shows it, and the year report counts the honey there.
func TestHarvestOriginAfterMove(t *testing.T) {
	s := newShared(t)
	wiese := s.create(s.anna, "/api/apiaries", map[string]any{"name": "Wiese"})
	id := s.create(s.anna, "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 3}))
	mustStatus(t, s.call(s.anna, "PUT", "/api/harvests/"+id+"/weight", map[string]any{"totalWeight": 12.5}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "POST", "/api/harvests/"+id+"/finalize", nil), http.StatusOK)
	mustStatus(t, s.call(s.anna, "POST", "/api/hives/moves", map[string]any{"hiveIds": []string{s.h.ID}, "toApiaryId": wiese, "date": "2026-10-01"}),
		http.StatusCreated)
	if h := s.harvest(s.anna, id); h.ApiaryID != s.a.ID {
		t.Fatalf("harvest after the move at %s", h.ApiaryID)
	}
	w := s.call(s.anna, "GET", "/api/actions?type=HARVEST&hiveId="+s.h.ID, nil)
	mustStatus(t, w, http.StatusOK)
	var actions []struct {
		HarvestApiary *struct {
			ID   *string `json:"id"`
			Name *string `json:"name"`
		} `json:"harvestApiary"`
	}
	decodeBody(t, w, &actions)
	if len(actions) != 1 || actions[0].HarvestApiary == nil || *actions[0].HarvestApiary.ID != s.a.ID ||
		*actions[0].HarvestApiary.Name != "Garten am Bach" {
		t.Fatalf("HARVEST actions: %s", w.Body.String())
	}
	w = s.call(s.anna, "GET", "/api/reports/year?basis=calendar&year=2026", nil)
	mustStatus(t, w, http.StatusOK)
	var rep struct {
		Total struct {
			HoneyKg float64 `json:"honeyKg"`
		} `json:"total"`
		HoneyByApiary []struct {
			Name string  `json:"name"`
			Kg   float64 `json:"kg"`
		} `json:"honeyByApiary"`
		Hives []struct {
			Name       string  `json:"name"`
			ApiaryName string  `json:"apiaryName"`
			HoneyKg    float64 `json:"honeyKg"`
		} `json:"hives"`
	}
	decodeBody(t, w, &rep)
	if rep.Total.HoneyKg != 12.5 || len(rep.HoneyByApiary) != 1 || rep.HoneyByApiary[0].Name != "Garten am Bach" || rep.HoneyByApiary[0].Kg != 12.5 ||
		len(rep.Hives) != 1 || rep.Hives[0].ApiaryName != "Wiese" || rep.Hives[0].HoneyKg != 12.5 {
		t.Fatalf("year report: %s", w.Body.String())
	}
}

// TestYearReportAPI: parameters, the page to print under its CSP and the
// CSV with points and guarded names.
func TestYearReportAPI(t *testing.T) {
	s := newShared(t)
	mustStatus(t, s.call(s.anna, "PATCH", "/api/hives/"+s.h.ID, map[string]any{"name": "=SUM(A1)"}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "PATCH", "/api/apiaries/"+s.a.ID, map[string]any{"name": "@Stand <Bach>"}), http.StatusOK)
	id := s.create(s.anna, "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 3}))
	mustStatus(t, s.call(s.anna, "PUT", "/api/harvests/"+id+"/weight", map[string]any{"totalWeight": 20.5}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "POST", "/api/harvests/"+id+"/finalize", nil), http.StatusOK)

	for _, q := range []string{"year=1999", "year=2027", "year=26", "basis=week&year=2026", "year=2026&cutoff=2026-13-01",
		"year=2026&cutoff=2026-10-01T00:00:00.000Z", ""} {
		mustStatus(t, s.call(s.anna, "GET", "/api/reports/year?"+q, nil), http.StatusBadRequest)
	}
	mustStatus(t, s.call(s.anna, "GET", "/api/reports/year?basis=beeyear&year=2026&cutoff=2026-10-01", nil), http.StatusOK)

	style := regexp.MustCompile(`(?s)<style>(.*?)</style>`)
	for _, lang := range []string{"de", "en"} {
		w := s.getLang(s.anna, "/api/reports/year/print?year=2026", lang)
		mustStatus(t, w, http.StatusOK)
		m := style.FindAllSubmatch(w.Body.Bytes(), -1)
		if len(m) != 1 {
			t.Fatalf("%d style elements", len(m))
		}
		sum := sha256.Sum256(m[0][1])
		csp := "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		h := w.Header()
		if h.Get("Content-Security-Policy") != csp || h.Get("Cache-Control") != "no-store" || h.Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("%s: print headers %v", lang, h)
		}
		body := w.Body.String()
		for _, bad := range []string{"<script", "<img", "url(", "unsafe-inline", "<link", "Varroa-Windel"} {
			if strings.Contains(body, bad) {
				t.Errorf("%s: the page holds %q", lang, bad)
			}
		}
		if !strings.Contains(body, "@Stand &lt;Bach&gt;") {
			t.Errorf("%s: apiary not escaped", lang)
		}

		w = s.getLang(s.anna, "/api/reports/year/csv?year=2026", lang)
		mustStatus(t, w, http.StatusOK)
		h = w.Header()
		file := map[string]string{"de": "jahresbilanz-2026.csv", "en": "year-report-2026.csv"}[lang]
		if h.Get("Content-Type") != "text/csv; charset=utf-8" || h.Get("Content-Disposition") != `attachment; filename="`+file+`"` ||
			h.Get("Cache-Control") != "no-store" || h.Get("Content-Security-Policy") != "default-src 'none'" {
			t.Errorf("%s: CSV headers %v", lang, h)
		}
		csv := strings.TrimPrefix(w.Body.String(), "\ufeff")
		lines := strings.Split(strings.TrimSuffix(csv, "\r\n"), "\r\n")
		sep := map[string]string{"de": ";", "en": ","}[lang]
		head := map[string]string{"de": "Art;Volk;Stand;Honig (kg)", "en": "Type,Hive,Apiary,Honey (kg)"}[lang]
		if !strings.HasPrefix(lines[0], head) {
			t.Errorf("%s: head %q", lang, lines[0])
		}
		if !strings.Contains(csv, "'=SUM(A1)"+sep) || !strings.Contains(csv, "'@Stand <Bach>"+sep+"20.5"+sep) {
			t.Errorf("%s: CSV\n%s", lang, csv)
		}
		if strings.Contains(csv, "20,5") {
			t.Errorf("%s: decimal comma in\n%s", lang, csv)
		}
	}
}
