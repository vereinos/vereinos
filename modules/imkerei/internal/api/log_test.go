package api_test

import (
	"bytes"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/directory"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

var durations = regexp.MustCompile(`duration_ms=\d+`)

// TestLogsHoldNoPersonalData runs a whole flow (sign-in, CRUD, boxes,
// inspections, batch inspections, quick checks, the round, splits, shares, the
// member directory and its reconciliation, the place search, export, erase, refused calls) and checks the log: method, route, status
// and duration only, no subject, name, token, member ID, credentials,
// coordinates, notes, observed values, scores, warnings, tags or names of
// apiaries and batch inspections.
func TestLogsHoldNoPersonalData(t *testing.T) {
	// Lines written to the default logger by mistake land here too.
	var fallback bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&fallback, logOptions)))
	t.Cleanup(func() { slog.SetDefault(old) })

	e := newEnv(t)
	c := e.signIn(anna)
	secretWords := []string{
		anna.sub, anna.name, "Anna", "Imkerin", c.Value, secret, tom.sub, tom.name, gina.sub, gina.name,
		"Lindenhof", "50.8312", "12.9255", "aggressiv", "Ostvolk", "Königin",
		"Weiselnäpfchen", "bestiftet", "23.75", "Nieselregen", "913", "scattered", "Lindgrün", "#abcdef",
		"Futterkranz", "Zuckerwasser", "Drohnenrahmen", "Rapshonig", "4711",
		"456.5", "304.58", "0.75", "4.75", "no_brood", "swarm_preparation", "supersedure",
		"Frühjahrsrunde", "Honigraum", "requires_treatment", "Wespennest", "Kirschblütenableger", "Weiselzelle verschult",
		"Varroa-Geheimmittel", "CH-31337", "Imkerhof Sonnenschein", "Rechnung-0815", "Siebentagekur", "6543.21", "Kellerregal",
		"Geheimsirup", "SCHLEIM", "1.987", "71.23",
		"Wilhelmine", "Wabenreich", "Honigstraße", "Bienenstadt", "01234", "DE-REG-98765", "medicine-records/2026", "medicine-records/1999", "/1999",
		bernd.sub, bernd.name, "Bernd", "Bienenfreund", clara.sub, "Clara", "sub-nobody-Lq8",
		url.QueryEscape(secret), base64.StdEncoding.EncodeToString([]byte(clientID + ":" + url.QueryEscape(secret))),
	}
	var a idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Lindenhof", "location": "Lindenhof", "latitude": 50.8312, "longitude": 12.9255}), &a)
	var h idJSON
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Ostvolk", "apiaryId": a.ID, "notes": "aggressiv, Königin unbegattet"}), &h)
	e.call(c, "GET", "/api/apiaries", nil)
	// The place search: the query hints at where an apiary is.
	e.call(c, "GET", "/api/places?q=Lindenhof", nil)
	e.call(c, "GET", "/api/places?q=L", nil)
	e.call(c, "GET", "/api/apiaries/"+a.ID, nil)
	e.call(c, "PATCH", "/api/apiaries/"+a.ID, map[string]any{"location": "Lindenhof Süd"})
	e.call(c, "GET", "/api/hives", nil)
	e.call(c, "GET", "/api/hives/"+h.ID, nil)
	e.call(c, "PATCH", "/api/hives/"+h.ID, map[string]any{"notes": "aggressiv"})
	e.call(c, "POST", "/api/hives", map[string]any{"name": "Ostvolk", "apiaryId": a.ID, "notes": "aggressiv", "oops": 1})
	// Boxes and inspections: notes, temperature, weather and observations
	// are markers that must not reach the log, nor in a refused request.
	e.call(c, "GET", "/api/frame-sizes", nil)
	e.call(c, "PUT", "/api/hives/"+h.ID+"/boxes", map[string]any{"boxes": []any{
		map[string]any{"position": 0, "frameCount": 10, "hasExcluder": false, "type": "BROOD", "color": "#abcdef"}}})
	e.call(c, "PUT", "/api/hives/"+h.ID+"/boxes", map[string]any{"boxes": []any{
		map[string]any{"position": 0, "frameCount": 10, "hasExcluder": false, "type": "BROOD", "color": "Lindgrün"}}})
	w := e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z",
		"notes": "Weiselnäpfchen bestiftet", "temperature": 23.75, "weatherConditions": "Nieselregen",
		"observations": map[string]any{"strength": 913, "broodPattern": "scattered"}})
	mustStatus(t, w, http.StatusCreated)
	var in idJSON
	decodeBody(t, w, &in)
	e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z",
		"notes": "Weiselnäpfchen bestiftet", "temperature": 23.75, "observations": map[string]any{"strength": 9131}})
	e.call(c, "GET", "/api/inspections", nil)
	e.call(c, "GET", "/api/inspections/"+in.ID, nil)
	e.call(c, "PATCH", "/api/inspections/"+in.ID, map[string]any{"notes": "Weiselnäpfchen bestiftet", "temperature": 23.75})
	// Scores: neither calculated nor stored values nor warnings.
	e.call(c, "PATCH", "/api/inspections/"+in.ID, map[string]any{"observations": map[string]any{"strength": 913, "queenCells": 7,
		"swarmCells": true, "supersedureCells": true, "cappedBrood": 0, "uncappedBrood": 0}})
	w = e.call(c, "GET", "/api/inspections/"+in.ID, nil)
	for _, v := range []string{"456.5", "304.58", "0.75", "no_brood", "swarm_preparation", "supersedure"} {
		if !strings.Contains(w.Body.String(), v) {
			t.Fatalf("the score lacks %s: %s", v, w.Body.String())
		}
	}
	e.call(c, "PATCH", "/api/inspections/"+in.ID, map[string]any{"score": map[string]any{"overallScore": 4.75}})
	e.call(c, "GET", "/api/inspections", nil)
	e.call(c, "GET", "/api/hives", nil)
	if w = e.call(c, "GET", "/api/hives/"+h.ID, nil); !strings.Contains(w.Body.String(), "4.75") {
		t.Fatalf("the hive lacks its score: %s", w.Body.String())
	}
	// Actions: notes, feedType, the content of a NOTE and values, also in
	// refused requests.
	e.call(c, "PATCH", "/api/inspections/"+in.ID, map[string]any{"actions": []any{
		map[string]any{"type": "NOTE", "details": map[string]any{"type": "NOTE", "content": "Drohnenrahmen geschnitten"}},
		map[string]any{"type": "FRAME", "details": map[string]any{"type": "FRAME", "quantity": 4711}}}})
	w = e.call(c, "POST", "/api/actions", map[string]any{"hiveId": h.ID, "type": "FEEDING", "notes": "Futterkranz",
		"details": map[string]any{"type": "FEEDING", "feedType": "Zuckerwasser", "amount": 2, "unit": "l"}})
	mustStatus(t, w, http.StatusCreated)
	var x idJSON
	decodeBody(t, w, &x)
	e.call(c, "POST", "/api/actions", map[string]any{"hiveId": h.ID, "type": "FEEDING", "notes": "Futterkranz",
		"details": map[string]any{"type": "FEEDING", "feedType": "Rapshonig", "amount": 4711, "unit": "kg", "density": 3}})
	e.call(c, "GET", "/api/actions", nil)
	e.call(c, "PUT", "/api/actions/"+x.ID, map[string]any{"notes": "Futterkranz", "details": map[string]any{"type": "FEEDING",
		"feedType": "Rapshonig", "amount": 1, "unit": "kg"}})
	e.call(c, "PUT", "/api/actions/"+x.ID, map[string]any{"type": "NOTE", "details": map[string]any{"type": "NOTE", "content": "Drohnenrahmen"}})
	e.call(c, "DELETE", "/api/actions/"+x.ID, nil)
	var in2 idJSON
	decodeBody(t, e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-21T10:00:00.000Z",
		"actions": []any{map[string]any{"type": "FRAME", "details": map[string]any{"type": "FRAME", "quantity": 3}}}}), &in2)
	mustStatus(t, e.call(c, "DELETE", "/api/inspections/"+in2.ID+"?revertFrames=true", nil), http.StatusOK)
	// A delete from the offline queue, its repeat and a refused one: the
	// command id stays out of the log.
	const deleteCommand = "d1e2f3a4-b5c6-4d7e-8f9a-0b1c2d3e4f5a"
	secretWords = append(secretWords, deleteCommand)
	var in3 idJSON
	decodeBody(t, e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-22T10:00:00.000Z"}), &in3)
	base := e.inspectionState(c, in3.ID).UpdatedAt
	for range 2 {
		mustStatus(t, e.call(c, "DELETE", "/api/inspections/"+in3.ID+"?ifUpdatedAt="+base+"&commandId="+deleteCommand, nil), http.StatusOK)
	}
	mustStatus(t, e.call(c, "DELETE", "/api/inspections/"+in3.ID+"?commandId=Nieselregen", nil), http.StatusBadRequest)
	// Batch inspections, quick checks and the round: the name of a batch,
	// notes and tags, also in refused requests.
	var bi idJSON
	decodeBody(t, e.call(c, "POST", "/api/batch-inspections", map[string]any{"name": "Frühjahrsrunde", "apiaryId": a.ID,
		"hiveIds": []string{h.ID}}), &bi)
	e.call(c, "POST", "/api/batch-inspections", map[string]any{"name": "Frühjahrsrunde", "apiaryId": a.ID, "hiveIds": []string{h.ID, h.ID}})
	e.call(c, "PATCH", "/api/batch-inspections/"+bi.ID, map[string]any{"name": "Frühjahrsrunde"})
	e.call(c, "PATCH", "/api/batch-inspections/"+bi.ID+"/reorder", map[string]any{"hiveOrders": []any{map[string]any{"hiveId": h.ID, "order": 4711}}})
	mustStatus(t, e.call(c, "POST", "/api/batch-inspections/"+bi.ID+"/start", nil), http.StatusCreated)
	e.call(c, "GET", "/api/batch-inspections/"+bi.ID+"/current", nil)
	e.call(c, "POST", "/api/batch-inspections/"+bi.ID+"/skip", nil)
	// The action id of a skip, its repeat and a refused one.
	const skipAction = "e1f2a3b4-c5d6-4e7f-8a9b-0c1d2e3f4a5b"
	secretWords = append(secretWords, skipAction)
	mustStatus(t, e.call(c, "POST", "/api/batch-inspections/"+bi.ID+"/skip", map[string]any{"hiveId": h.ID, "actionId": skipAction}),
		http.StatusCreated)
	mustStatus(t, e.call(c, "POST", "/api/batch-inspections/"+bi.ID+"/skip", map[string]any{"hiveId": h.ID, "actionId": skipAction}),
		http.StatusOK)
	e.call(c, "POST", "/api/batch-inspections/"+bi.ID+"/skip", map[string]any{"hiveId": a.ID, "actionId": skipAction})
	e.call(c, "POST", "/api/batch-inspections/"+bi.ID+"/inspect", map[string]any{"hiveId": h.ID, "date": "2026-10-26T10:00:00.000Z",
		"notes": "Weiselnäpfchen bestiftet", "observations": map[string]any{"strength": 9131}})
	mustStatus(t, e.call(c, "POST", "/api/batch-inspections/"+bi.ID+"/inspect", map[string]any{"hiveId": h.ID, "date": "2026-10-26T10:00:00.000Z",
		"notes": "Weiselnäpfchen bestiftet", "observations": map[string]any{"strength": 913}}), http.StatusCreated)
	e.call(c, "GET", "/api/batch-inspections", nil)
	e.call(c, "GET", "/api/batch-inspections/"+bi.ID, nil)
	var qc idJSON
	decodeBody(t, e.call(c, "POST", "/api/quick-checks", map[string]any{"apiaryId": a.ID, "hiveId": h.ID, "note": "Honigraum aufsetzen",
		"tags": []string{"requires_treatment"}}), &qc)
	e.call(c, "POST", "/api/quick-checks", map[string]any{"apiaryId": a.ID, "note": "Honigraum aufsetzen", "tags": []string{"Wespennest"}})
	e.call(c, "GET", "/api/quick-checks", nil)
	e.call(c, "GET", "/api/quick-checks/"+qc.ID, nil)
	e.call(c, "GET", "/api/today/round/"+a.ID, nil)
	e.call(c, "DELETE", "/api/quick-checks/"+qc.ID, nil)
	e.call(c, "DELETE", "/api/batch-inspections/"+bi.ID, nil)
	// A split, refused and done, its SPLIT actions and the undo: the name
	// of the daughter and the notes.
	e.call(c, "PUT", "/api/hives/"+h.ID+"/boxes", map[string]any{"boxes": []any{
		map[string]any{"position": 0, "frameCount": 10, "hasExcluder": false, "type": "BROOD"}}})
	var hb struct {
		Boxes []struct {
			ID string `json:"id"`
		} `json:"boxes"`
	}
	decodeBody(t, e.call(c, "GET", "/api/hives/"+h.ID, nil), &hb)
	splitBody := func(count any) map[string]any {
		return map[string]any{"date": "2026-10-24T10:00:00.000Z", "newHiveName": "Kirschblütenableger", "notes": "Weiselzelle verschult",
			"queenDisposition": "STAYED_WITH_SOURCE", "framesMoved": []any{map[string]any{"boxId": hb.Boxes[0].ID, "count": count}}}
	}
	e.call(c, "POST", "/api/hives/"+h.ID+"/split", splitBody(4711))
	e.call(c, "POST", "/api/hives/"+h.ID+"/split", splitBody(11))
	w = e.call(c, "POST", "/api/hives/"+h.ID+"/split", splitBody(2))
	mustStatus(t, w, http.StatusCreated)
	var sp struct {
		SplitID   string `json:"splitId"`
		NewHiveID string `json:"newHiveId"`
	}
	decodeBody(t, w, &sp)
	e.call(c, "GET", "/api/hives/"+sp.NewHiveID, nil)
	e.call(c, "GET", "/api/actions?type=SPLIT", nil)
	e.call(c, "POST", "/api/actions", map[string]any{"hiveId": sp.NewHiveID, "type": "STATUS_CHANGE", "notes": "Weiselzelle verschult",
		"details": map[string]any{"type": "STATUS_CHANGE", "toStatus": "Kirschblütenableger"}})
	e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": sp.NewHiveID, "date": "2026-10-25T10:00:00.000Z"})
	e.call(c, "DELETE", "/api/hives/"+h.ID+"/splits/"+sp.SplitID, nil)
	mustStatus(t, e.call(c, "DELETE", "/api/hives/"+h.ID+"/splits/"+sp.SplitID+"?force=true", nil), http.StatusOK)
	e.call(c, "GET", "/api/inspections/status/overdue", nil)
	e.call(c, "GET", "/api/inspections/status/due-today", nil)
	e.call(c, "GET", "/api/hives/"+h.ID, nil)
	// Treatments, products and stock: names of products, lots, suppliers,
	// notes and quantities, also in refused requests.
	cr := e.signIn(withRecords(anna))
	var tp, item idJSON
	decodeBody(t, e.call(c, "POST", "/api/treatment-products", map[string]any{"name": "Varroa-Geheimmittel", "physicalForm": "LIQUID"}), &tp)
	e.call(c, "POST", "/api/treatment-products", map[string]any{"name": "Varroa-Geheimmittel", "physicalForm": "LIQUID"})
	e.call(c, "POST", "/api/treatment-products", map[string]any{"name": "Varroa-Geheimmittel", "physicalForm": "Kellerregal"})
	e.call(c, "PUT", "/api/treatment-products/"+tp.ID, map[string]any{"name": "Varroa-Geheimmittel", "density": 6543.21})
	e.call(c, "GET", "/api/treatment-products?apiaryId="+a.ID, nil)
	e.call(c, "GET", "/api/veterinary-medicines", nil)
	decodeBody(t, e.call(c, "POST", "/api/inventory/items", map[string]any{"name": "Varroa-Geheimmittel", "category": "TREATMENT", "unit": "ml",
		"treatmentProductId": tp.ID, "notes": "Kellerregal"}), &item)
	e.call(c, "POST", "/api/inventory/items", map[string]any{"name": "Varroa-Geheimmittel", "category": "TREATMENT", "unit": "ml"})
	e.call(c, "PATCH", "/api/inventory/items/"+item.ID, map[string]any{"notes": "Kellerregal", "minQuantity": 6543.21})
	moves := "/api/inventory/items/" + item.ID + "/movements"
	mustStatus(t, e.call(c, "POST", moves, map[string]any{"type": "PURCHASE", "quantity": 6543.21, "date": "2026-09-01T10:00:00.000Z",
		"supplier": "Imkerhof Sonnenschein", "lotNumber": "CH-31337", "note": "Rechnung-0815"}), http.StatusCreated)
	e.call(c, "POST", moves, map[string]any{"type": "PURCHASE", "quantity": 6543.21, "date": "2026-09-01T10:00:00.000Z",
		"supplier": "Imkerhof Sonnenschein", "note": "Rechnung-0815"})
	e.call(c, "GET", moves, nil)
	e.call(c, "GET", "/api/inventory/items/"+item.ID+"/lots", nil)
	e.call(c, "GET", "/api/inventory/items", nil)
	e.call(c, "DELETE", "/api/inventory/items/"+item.ID, nil)
	w = e.call(c, "POST", "/api/actions", map[string]any{"hiveId": h.ID, "type": "TREATMENT", "notes": "Futterkranz", "details": map[string]any{
		"type": "TREATMENT", "product": "Varroa-Geheimmittel", "productId": tp.ID, "quantity": 6543.21, "unit": "ml", "lotNumber": "CH-31337",
		"duration": "Siebentagekur"}})
	mustStatus(t, w, http.StatusCreated)
	var tx idJSON
	decodeBody(t, w, &tx)
	e.call(c, "POST", "/api/actions", map[string]any{"hiveId": h.ID, "type": "TREATMENT", "details": map[string]any{
		"type": "TREATMENT", "product": "Varroa-Geheimmittel", "quantity": 6543.21, "unit": "Kellerregal", "lotNumber": "CH-31337"}})
	e.call(c, "PUT", "/api/actions/"+tx.ID, map[string]any{"details": map[string]any{"type": "TREATMENT", "product": "Varroa-Geheimmittel",
		"productId": store.NewUUID(), "unit": "ml", "lotNumber": "CH-31337", "duration": "Siebentagekur"}})
	e.call(cr, "GET", "/api/inventory/medicine-records?from=2026-01-01T00:00:00.000Z&to=2026-12-31T23:59:59.999Z", nil)
	e.call(c, "GET", "/api/inventory/medicine-records?from=2026-01-01T00:00:00.000Z&to=2026-12-31T23:59:59.999Z", nil)
	// Keeper data, the printed record and its CSV: name, address,
	// registration number and the year of the path are markers, also in
	// refused requests.
	keeper := "/api/users/keeper-profile"
	e.call(cr, "PUT", keeper, map[string]any{"name": "Wilhelmine Wabenreich", "address": "Honigstraße 99\n01234 Bienenstadt",
		"registrationNumber": "DE-REG-98765"})
	e.call(cr, "PUT", keeper, map[string]any{"name": "Wilhelmine Wabenreich\t", "address": "Honigstraße 99"})
	e.call(cr, "PUT", keeper, map[string]any{"name": "Wilhelmine Wabenreich", "postcode": "01234"})
	e.call(cr, "GET", keeper, nil)
	e.call(c, "GET", keeper, nil)
	e.call(cr, "GET", "/api/inventory/medicine-records/2026/print", nil)
	e.call(cr, "GET", "/api/inventory/medicine-records/2026/csv", nil)
	e.call(cr, "GET", "/api/inventory/medicine-records/1999/print", nil)
	e.call(c, "GET", "/api/inventory/medicine-records/2026/csv", nil)
	// Feed types: label, form, density and sugar content are markers, also
	// in refused requests and in feedings that name them.
	var ft idJSON
	decodeBody(t, e.call(c, "POST", "/api/users/feed-types", map[string]any{"label": "Geheimsirup", "form": "INVERT_SYRUP", "density": 1.987,
		"sugarContent": 71.23}), &ft)
	e.call(c, "POST", "/api/users/feed-types", map[string]any{"label": "Geheimsirup", "form": "SYRUP", "sugarContent": 71.23})
	e.call(c, "POST", "/api/users/feed-types", map[string]any{"label": "Geheimsirup", "form": "SCHLEIM", "sugarContent": 71.23})
	e.call(c, "PUT", "/api/users/feed-types/"+ft.ID, map[string]any{"label": "Geheimsirup", "density": 1.987, "sugarContent": 71.23, "archived": true})
	e.call(c, "PUT", "/api/users/feed-types/"+ft.ID, map[string]any{"label": "Geheimsirup", "density": 1.987, "sugarContent": 171.23})
	e.call(c, "GET", "/api/users/feed-types", nil)
	e.call(c, "GET", "/api/users/feed-types?apiaryId="+a.ID, nil)
	e.call(c, "POST", "/api/actions", map[string]any{"hiveId": h.ID, "type": "FEEDING", "details": map[string]any{
		"type": "FEEDING", "feedType": "Geheimsirup", "feedTypeId": ft.ID, "amount": 1.987, "unit": "l"}})
	e.call(c, "POST", "/api/actions", map[string]any{"hiveId": h.ID, "type": "FEEDING", "details": map[string]any{
		"type": "FEEDING", "feedType": "Geheimsirup", "feedTypeId": store.NewUUID(), "amount": 1.987, "unit": "l"}})
	e.call(c, "DELETE", "/api/users/feed-types/"+ft.ID, nil)
	e.call(c, "DELETE", "/api/hives/"+h.ID, nil)
	// Shares: add, list, change, the directory, a helper who goes
	// missing and comes back, a failing directory, leaving.
	cb := e.signIn(bernd)
	var m idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), &m)
	e.call(c, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": "sub-nobody-Lq8", "role": "VIEWER"})
	e.call(c, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": bernd.sub, "role": "VIEWER"})
	e.call(c, "GET", "/api/apiaries/"+a.ID+"/members", nil)
	e.call(c, "PATCH", "/api/apiaries/"+a.ID+"/members/"+m.ID, map[string]any{"role": "VIEWER"})
	e.call(c, "GET", "/api/directory", nil)
	e.call(cb, "GET", "/api/apiaries", nil)
	e.call(cb, "PATCH", "/api/hives/"+h.ID, map[string]any{"notes": "aggressiv"})
	e.setDirectory(anna, clara)
	e.now = e.now.Add(directory.RefreshEvery)
	mustStatus(t, e.call(cb, "GET", "/api/apiaries/"+a.ID, nil), http.StatusNotFound)
	e.setDirectory(anna, bernd, clara)
	e.now = e.now.Add(directory.RefreshEvery)
	mustStatus(t, e.call(cb, "GET", "/api/apiaries/"+a.ID, nil), http.StatusOK)
	e.setDirStatus(http.StatusForbidden)
	e.now = e.now.Add(directory.RefreshEvery)
	e.call(cb, "GET", "/api/apiaries/"+a.ID, nil)
	e.setDirStatus(0)
	e.now = e.now.Add(directory.RefreshEvery)
	mustStatus(t, e.call(cb, "DELETE", "/api/apiaries/"+a.ID+"/members/me", nil), http.StatusNoContent)
	e.vosCall("GET", "/vos/export?subject="+bernd.sub)
	e.call(cb, "GET", "/api/inspections/"+in.ID, nil)
	e.vosCall("POST", "/vos/erase?subject="+bernd.sub)
	e.vosCall("GET", "/vos/export?subject="+anna.sub)
	e.vosCall("GET", "/vos/records")
	e.vosCall("GET", "/vos/health")
	// A refused call token and a failed sign-in.
	r := httptest.NewRequest("GET", "/vos/export?subject="+anna.sub, nil)
	r.Header.Set("Authorization", "Bearer "+e.key.CallToken(t, issuer, clientID, "GET", "/vos/export?subject=other", e.now))
	mustStatus(t, e.do(r), http.StatusUnauthorized)
	loc, login := e.startLogin()
	e.callback(login, e.authorize(loc, anna), "forged", issuer)
	e.call(c, "DELETE", "/api/apiaries/"+a.ID, nil)
	e.vosCall("POST", "/vos/erase?subject="+anna.sub)
	// Erase ended the session.
	mustStatus(t, e.call(c, "GET", "/api/apiaries", nil), http.StatusUnauthorized)
	r = httptest.NewRequest("POST", "/logout", nil)
	r.AddCookie(c)
	r.Header.Set("Origin", moduleURL)
	e.do(r)
	secretWords = append(secretWords, e.issued...)
	secretWords = append(secretWords, m.ID, cb.Value, cr.Value)
	secretWords = append(secretWords, loc.Query().Get("state"), loc.Query().Get("nonce"), login.Value)

	// A slow request could take as many milliseconds as a marker says.
	logs := durations.ReplaceAllString(e.logs.String()+fallback.String(), "duration_ms=")
	for _, word := range secretWords {
		if word != "" && strings.Contains(logs, word) {
			t.Errorf("log holds %q", word)
		}
	}
	if strings.Contains(logs, "status=500") {
		t.Error("a request of the flow failed")
	}
	// IDs are no personal data, but the log keeps to route patterns.
	if strings.Contains(logs, a.ID) || strings.Contains(logs, "subject=") {
		t.Error("log holds a path instead of its pattern")
	}
	for _, want := range []string{
		"route=/api/apiaries", "route=/api/hives/{id}", "route=/vos/export", "status=401", "route=/callback",
		"route=/api/apiaries/{id}/members/{memberId}", "route=/api/directory", "route=/api/apiaries/{id}/members/me",
		"shares reconciled", "missing=1", "back=1", "fetching the directory failed", "403",
		"route=/api/hives/{id}/boxes", "route=/api/inspections", "route=/api/inspections/{id}", "route=/api/inspections/status/overdue",
		"route=/api/inspections/status/due-today", "route=/api/frame-sizes", "route=/api/actions", "route=/api/actions/{id}",
		"route=/api/batch-inspections", "route=/api/batch-inspections/{id}/inspect", "route=/api/batch-inspections/{id}/skip",
		"route=/api/quick-checks", "route=/api/quick-checks/{id}", "route=/api/today/round/{apiaryId}",
		"route=/api/hives/{id}/split", "route=/api/hives/{id}/splits/{splitId}", "status=409",
		"route=/api/treatment-products", "route=/api/treatment-products/{id}", "route=/api/veterinary-medicines",
		"route=/api/users/feed-types", "route=/api/users/feed-types/{id}",
		"route=/api/inventory/items", "route=/api/inventory/items/{id}", "route=/api/inventory/items/{id}/movements",
		"route=/api/inventory/items/{id}/lots", "route=/api/inventory/medicine-records", "route=/api/users/keeper-profile",
		"route=/api/inventory/medicine-records/{year}/print", "route=/api/inventory/medicine-records/{year}/csv",
	} {
		if !strings.Contains(logs, want) {
			t.Errorf("log lacks %q", want)
		}
	}
	if t.Failed() {
		t.Logf("log:\n%s", logs)
	}
}
