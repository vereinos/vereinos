package api_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/api"
)

var update = flag.Bool("update", false, "write the golden files in testdata")

// golden compares the body of w with testdata/name.json.
func golden(t *testing.T, name string, w *httptest.ResponseRecorder) {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Indent(&buf, w.Body.Bytes(), "", "  "); err != nil {
		t.Fatalf("%s: %v in %q", name, err, w.Body.String())
	}
	got := buf.Bytes()
	path := filepath.Join("testdata", name+".json")
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.TrimSpace(got), bytes.TrimSpace(want)) {
		t.Errorf("%s differs from %s:\n%s", name, path, got)
	}
}

type idJSON struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func TestGolden(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	w := e.call(c, "POST", "/api/apiaries", map[string]any{
		"name": "Garten am Bach", "location": "Chemnitz", "latitude": 50.8333, "longitude": 12.9167,
		"settings": map[string]any{"inspectionType": "subjective"},
	})
	mustStatus(t, w, http.StatusCreated)
	golden(t, "apiary-create", w)
	var a idJSON
	decodeBody(t, w, &a)

	w = e.call(c, "POST", "/api/hives", map[string]any{
		"name": "Volk 1", "apiaryId": a.ID, "notes": "sanftmütig", "installationDate": "2026-04-15T00:00:00.000Z",
		"positionRow": 0, "positionCol": 2,
	})
	mustStatus(t, w, http.StatusCreated)
	golden(t, "hive-create", w)
	var h idJSON
	decodeBody(t, w, &h)

	e.now = e.now.Add(30 * time.Minute)
	w = e.call(c, "GET", "/api/apiaries", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "apiary-list", w)
	w = e.call(c, "GET", "/api/apiaries/"+a.ID, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "apiary-get", w)
	w = e.call(c, "GET", "/api/hives", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "hive-list", w)
	w = e.call(c, "GET", "/api/hives/"+h.ID, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "hive-get", w)
	w = e.call(c, "PATCH", "/api/hives/"+h.ID, map[string]any{
		"id": h.ID, "notes": nil, "settings": map[string]any{"autumnFeeding": map[string]any{"amountKg": 15}},
	})
	mustStatus(t, w, http.StatusOK)
	golden(t, "hive-update", w)
	mustStatus(t, e.call(c, "POST", "/api/actions", map[string]any{"hiveId": h.ID, "date": "2026-10-20T17:00:00.000Z", "type": "FEEDING",
		"notes": "abends", "details": map[string]any{"type": "FEEDING", "feedType": "Syrup 1:1", "amount": 0.5, "unit": "L"}}), http.StatusCreated)
	var b idJSON
	decodeBody(t, e.call(c, "POST", "/api/batch-inspections", map[string]any{"name": "Herbstrunde", "apiaryId": a.ID, "hiveIds": []string{h.ID}}), &b)
	mustStatus(t, e.call(c, "POST", "/api/batch-inspections/"+b.ID+"/start", nil), http.StatusCreated)
	mustStatus(t, e.call(c, "POST", "/api/batch-inspections/"+b.ID+"/skip", nil), http.StatusCreated)
	mustStatus(t, e.call(c, "POST", "/api/quick-checks", map[string]any{"apiaryId": a.ID, "hiveId": h.ID, "date": "2026-10-26T11:00:00.000Z",
		"note": "braucht Honigraum", "tags": []string{"calm", "needs_super"}}), http.StatusCreated)
	mustStatus(t, e.call(c, "POST", "/api/users/feed-types", map[string]any{"label": "Mein Sirup", "form": "INVERT_SYRUP", "density": 1.3,
		"sugarContent": 70}), http.StatusCreated)
	w = e.vosCall("GET", "/vos/export?subject="+anna.sub)
	mustStatus(t, w, http.StatusOK)
	golden(t, "vos-export", w)
}

func TestValidation(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	var h idJSON
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
	cases := []struct {
		name, method, path string
		body               any
	}{
		{"unknown field", "POST", "/api/apiaries", map[string]any{"name": "x", "owner": "y"}},
		{"unknown nested field", "POST", "/api/apiaries", map[string]any{"name": "x", "settings": map[string]any{"color": 1}}},
		{"unknown field in patch", "PATCH", "/api/hives/" + h.ID, map[string]any{"queen": "x"}},
		{"unknown settings field", "PATCH", "/api/hives/" + h.ID, map[string]any{"settings": map[string]any{"inspection": map[string]any{"every": 3}}}},
		{"no name", "POST", "/api/apiaries", map[string]any{"location": "x"}},
		{"empty name", "POST", "/api/apiaries", map[string]any{"name": "  "}},
		{"name too long", "POST", "/api/apiaries", map[string]any{"name": strings.Repeat("ä", 201)}},
		{"latitude too large", "POST", "/api/apiaries", map[string]any{"name": "x", "latitude": 90.5}},
		{"longitude too small", "PATCH", "/api/apiaries/" + a.ID, map[string]any{"longitude": -181}},
		{"inspection type", "PATCH", "/api/apiaries/" + a.ID, map[string]any{"settings": map[string]any{"inspectionType": "x"}}},
		{"photo", "POST", "/api/apiaries", map[string]any{"name": "x", "featurePhotoId": "00000000-0000-4000-8000-000000000001"}},
		{"name null", "PATCH", "/api/apiaries/" + a.ID, map[string]any{"name": nil}},
		{"hive without apiary", "POST", "/api/hives", map[string]any{"name": "x"}},
		{"apiaryId no UUID", "POST", "/api/hives", map[string]any{"name": "x", "apiaryId": "abc"}},
		{"status", "POST", "/api/hives", map[string]any{"name": "x", "apiaryId": a.ID, "status": "HAPPY"}},
		{"month 13", "PATCH", "/api/hives/" + h.ID, map[string]any{"settings": map[string]any{"autumnFeeding": map[string]any{"startMonth": 13}}}},
		{"month 0", "PATCH", "/api/hives/" + h.ID, map[string]any{"settings": map[string]any{"autumnFeeding": map[string]any{"endMonth": 0}}}},
		{"amount", "PATCH", "/api/hives/" + h.ID, map[string]any{"settings": map[string]any{"autumnFeeding": map[string]any{"amountKg": -1}}}},
		{"frequency", "PATCH", "/api/hives/" + h.ID, map[string]any{"settings": map[string]any{"inspection": map[string]any{"frequencyDays": 0}}}},
		{"settings null", "PATCH", "/api/hives/" + h.ID, map[string]any{"settings": nil}},
		{"position", "PATCH", "/api/hives/" + h.ID, map[string]any{"positionRow": -1}},
		{"position fraction", "PATCH", "/api/hives/" + h.ID, map[string]any{"positionCol": 1.5}},
		{"date", "PATCH", "/api/hives/" + h.ID, map[string]any{"installationDate": "15.04.2026"}},
		{"id mismatch", "PATCH", "/api/hives/" + h.ID, map[string]any{"id": a.ID}},
		{"boxes", "POST", "/api/hives", map[string]any{"name": "x", "apiaryId": a.ID, "boxes": []any{map[string]any{"position": 0}}}},
		{"two values", "POST", "/api/apiaries", `{"name":"x"} {"name":"y"}`},
		{"not JSON", "POST", "/api/apiaries", `name=x`},
		{"bad includeInactive", "GET", "/api/hives?includeInactive=yes", nil},
		{"bad includeArchived", "GET", "/api/hives?includeInactive=true&includeArchived=x", nil},
		{"bad status filter", "GET", "/api/hives?status=HAPPY", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := e.call(c, tc.method, tc.path, tc.body)
			mustStatus(t, w, http.StatusBadRequest)
			var body struct {
				StatusCode int    `json:"statusCode"`
				Message    string `json:"message"`
				Error      string `json:"error"`
			}
			decodeBody(t, w, &body)
			if body.StatusCode != 400 || body.Message == "" || body.Error != "Bad Request" {
				t.Fatalf("error body: %s", w.Body.String())
			}
		})
	}
	// Nothing of that was stored.
	var list struct {
		Apiaries []struct {
			Name      string `json:"name"`
			HiveCount int    `json:"hiveCount"`
		} `json:"apiaries"`
	}
	decodeBody(t, e.call(c, "GET", "/api/apiaries", nil), &list)
	if len(list.Apiaries) != 1 || list.Apiaries[0].Name != "Garten" || list.Apiaries[0].HiveCount != 1 {
		t.Fatalf("apiaries: %+v", list)
	}
	// A body larger than 64 KiB is refused.
	big := `{"name":"x","location":"` + strings.Repeat("a", api.MaxBody) + `"}`
	mustStatus(t, e.call(c, "POST", "/api/apiaries", big), http.StatusRequestEntityTooLarge)
}

func TestRights(t *testing.T) {
	e := newEnv(t)
	owner := e.signIn(anna)
	var a idJSON
	decodeBody(t, e.call(owner, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	var h idJSON
	decodeBody(t, e.call(owner, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)

	gets := []string{"/api/me", "/api/apiaries", "/api/apiaries/" + a.ID, "/api/hives", "/api/hives/" + h.ID}
	writes := []struct {
		method, path string
		body         any
	}{
		{"POST", "/api/apiaries", map[string]any{"name": "x"}},
		{"PATCH", "/api/apiaries/" + a.ID, map[string]any{"name": "x"}},
		{"DELETE", "/api/apiaries/" + a.ID, nil},
		{"POST", "/api/hives", map[string]any{"name": "x", "apiaryId": a.ID}},
		{"PATCH", "/api/hives/" + h.ID, map[string]any{"name": "x"}},
		{"DELETE", "/api/hives/" + h.ID, nil},
		{"DELETE", "/api/hives/" + h.ID + "/permanent", nil},
	}
	// Without a session: 401 everywhere.
	for _, p := range gets {
		mustStatus(t, e.call(nil, "GET", p, nil), http.StatusUnauthorized)
	}
	for _, wr := range writes {
		mustStatus(t, e.call(nil, wr.method, wr.path, wr.body), http.StatusUnauthorized)
	}
	// Without the read right every GET is 403; the sub is Anna's, so only
	// the right is missing.
	noRead := e.signIn(user{anna.sub, anna.name, []string{api.RightWrite}})
	for _, p := range gets {
		mustStatus(t, e.call(noRead, "GET", p, nil), http.StatusForbidden)
	}
	// Without the write right every write is 403.
	readOnly := e.signIn(user{anna.sub, anna.name, []string{api.RightRead}})
	for _, wr := range writes {
		t.Run(wr.method+" "+wr.path, func(t *testing.T) {
			mustStatus(t, e.call(readOnly, wr.method, wr.path, wr.body), http.StatusForbidden)
		})
	}
	for _, p := range gets {
		mustStatus(t, e.call(readOnly, "GET", p, nil), http.StatusOK)
	}
}

func TestOwnership(t *testing.T) {
	e := newEnv(t)
	ca, cb := e.signIn(anna), e.signIn(bernd)
	var a, b idJSON
	decodeBody(t, e.call(ca, "POST", "/api/apiaries", map[string]any{"name": "Garten A"}), &a)
	decodeBody(t, e.call(cb, "POST", "/api/apiaries", map[string]any{"name": "Garten B"}), &b)
	var h idJSON
	decodeBody(t, e.call(ca, "POST", "/api/hives", map[string]any{"name": "Volk A", "apiaryId": a.ID}), &h)

	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/apiaries/" + a.ID, nil},
		{"PATCH", "/api/apiaries/" + a.ID, map[string]any{"name": "mein"}},
		{"DELETE", "/api/apiaries/" + a.ID, nil},
		{"GET", "/api/hives/" + h.ID, nil},
		{"PATCH", "/api/hives/" + h.ID, map[string]any{"name": "mein"}},
		{"DELETE", "/api/hives/" + h.ID, nil},
		{"DELETE", "/api/hives/" + h.ID + "/permanent", nil},
		{"GET", "/api/hives?apiaryId=" + a.ID, nil},
		{"POST", "/api/hives", map[string]any{"name": "Kuckuck", "apiaryId": a.ID}},
		{"GET", "/api/apiaries/00000000-0000-4000-8000-999999999999", nil},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			mustStatus(t, e.call(cb, tc.method, tc.path, tc.body), http.StatusNotFound)
		})
	}
	var hb idJSON
	decodeBody(t, e.call(cb, "POST", "/api/hives", map[string]any{"name": "Volk B", "apiaryId": b.ID}), &hb)
	mustStatus(t, e.call(cb, "PATCH", "/api/hives/"+hb.ID, map[string]any{"apiaryId": a.ID}), http.StatusNotFound)
	r := httptest.NewRequest("GET", "/api/hives", nil)
	r.AddCookie(cb)
	r.Header.Set("X-Apiary-Id", a.ID)
	mustStatus(t, e.do(r), http.StatusNotFound)

	// Bernd's lists hold nothing of Anna's, and Anna's data is unchanged.
	var list []idJSON
	decodeBody(t, e.call(cb, "GET", "/api/hives?includeInactive=true", nil), &list)
	if len(list) != 1 || list[0].ID != hb.ID {
		t.Fatalf("Bernd's hives: %+v", list)
	}
	var hive struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	decodeBody(t, e.call(ca, "GET", "/api/hives/"+h.ID, nil), &hive)
	if hive.Name != "Volk A" || hive.Status != "ACTIVE" {
		t.Fatalf("Anna's hive: %+v", hive)
	}
}

func TestHiveLifecycle(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a1, a2 idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Eins"}), &a1)
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Zwei"}), &a2)
	var h1, h2, h3 idJSON
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "A", "apiaryId": a1.ID}), &h1)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "B", "apiaryId": a1.ID, "status": "DEAD"}), &h2)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "C", "apiaryId": a2.ID}), &h3)

	names := func(path string, header string) string {
		t.Helper()
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(c)
		if header != "" {
			r.Header.Set("X-Apiary-Id", header)
		}
		w := e.do(r)
		mustStatus(t, w, http.StatusOK)
		var list []struct {
			Name string `json:"name"`
		}
		decodeBody(t, w, &list)
		var out []string
		for _, h := range list {
			out = append(out, h.Name)
		}
		return strings.Join(out, ",")
	}
	for _, tc := range []struct{ path, header, want string }{
		{"/api/hives", "", "A,C"},
		{"/api/hives?includeInactive=true", "", "A,B,C"},
		{"/api/hives?status=DEAD", "", "B"},
		{"/api/hives?apiaryId=" + a1.ID, "", "A"},
		{"/api/hives?apiaryId=" + a1.ID + "&includeInactive=true", "", "A,B"},
		{"/api/hives", a2.ID, "C"},
		{"/api/hives?apiaryId=" + a2.ID, a1.ID, "A"},
		{"/api/hives", "all", "A,C"},
	} {
		if got := names(tc.path, tc.header); got != tc.want {
			t.Errorf("%s (x-apiary-id %q) = %q, want %q", tc.path, tc.header, got, tc.want)
		}
	}

	// DELETE archives, .../permanent removes.
	w := e.call(c, "DELETE", "/api/hives/"+h1.ID, nil)
	mustStatus(t, w, http.StatusOK)
	var archived idJSON
	decodeBody(t, w, &archived)
	if archived.Status != "ARCHIVED" {
		t.Fatalf("after DELETE: %+v", archived)
	}
	if got := names("/api/hives?status=ARCHIVED", ""); got != "A" {
		t.Fatalf("archived = %q", got)
	}
	w = e.call(c, "DELETE", "/api/hives/"+h1.ID+"/permanent", nil)
	mustStatus(t, w, http.StatusNoContent)
	mustStatus(t, e.call(c, "GET", "/api/hives/"+h1.ID, nil), http.StatusNotFound)

	// Moving a hive to another own apiary works.
	w = e.call(c, "PATCH", "/api/hives/"+h3.ID, map[string]any{"apiaryId": a1.ID})
	mustStatus(t, w, http.StatusOK)

	// Deleting an apiary takes its hives along.
	mustStatus(t, e.call(c, "DELETE", "/api/apiaries/"+a1.ID, nil), http.StatusOK)
	mustStatus(t, e.call(c, "GET", "/api/apiaries/"+a1.ID, nil), http.StatusNotFound)
	for _, id := range []string{h2.ID, h3.ID} {
		mustStatus(t, e.call(c, "GET", "/api/hives/"+id, nil), http.StatusNotFound)
	}
	if got := names("/api/hives?includeInactive=true", ""); got != "" {
		t.Fatalf("hives after deleting the apiary: %q", got)
	}
}

// TestHivesIncludeArchived: includeArchived=false leaves out ARCHIVED
// hives, only together with includeInactive; the default keeps them.
func TestHivesIncludeArchived(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	a := e.create(c, "/api/apiaries", map[string]any{"name": "Garten"})
	for _, st := range []string{"ACTIVE", "INACTIVE", "DEAD", "SOLD", "ARCHIVED"} {
		e.create(c, "/api/hives", map[string]any{"name": st, "apiaryId": a, "status": st})
	}
	for _, tc := range []struct{ query, want string }{
		{"includeInactive=true&includeArchived=false", "ACTIVE,DEAD,INACTIVE,SOLD"},
		{"includeInactive=true", "ACTIVE,ARCHIVED,DEAD,INACTIVE,SOLD"},
		{"includeInactive=true&includeArchived=true", "ACTIVE,ARCHIVED,DEAD,INACTIVE,SOLD"},
		{"includeArchived=false", "ACTIVE"},
		{"status=ARCHIVED&includeInactive=true&includeArchived=false", "ARCHIVED"},
	} {
		w := e.call(c, "GET", "/api/hives?"+tc.query, nil)
		mustStatus(t, w, http.StatusOK)
		var list []struct {
			Name string `json:"name"`
		}
		decodeBody(t, w, &list)
		var got []string
		for _, h := range list {
			got = append(got, h.Name)
		}
		if strings.Join(got, ",") != tc.want {
			t.Errorf("%s: %v, want %s", tc.query, got, tc.want)
		}
	}
	mustStatus(t, e.call(c, "GET", "/api/hives?includeArchived=x", nil), http.StatusBadRequest)
}

func TestCSRF(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	send := func(method, path, origin, contentType, body string) int {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.AddCookie(c)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
		return e.do(r).Code
	}
	for _, tc := range []struct {
		name, method, path, origin, contentType string
		want                                    int
	}{
		{"foreign origin", "POST", "/api/apiaries", "https://evil.example", "application/json", http.StatusForbidden},
		{"no origin", "POST", "/api/apiaries", "", "application/json", http.StatusForbidden},
		{"other module", "PATCH", "/api/apiaries/" + a.ID, "https://kasse-abc.verein.example", "application/json", http.StatusForbidden},
		{"foreign origin delete", "DELETE", "/api/apiaries/" + a.ID, "https://evil.example", "", http.StatusForbidden},
		{"form post", "POST", "/api/apiaries", moduleURL, "application/x-www-form-urlencoded", http.StatusUnsupportedMediaType},
		{"text post", "PATCH", "/api/apiaries/" + a.ID, moduleURL, "text/plain", http.StatusUnsupportedMediaType},
		{"no content type", "POST", "/api/apiaries", moduleURL, "", http.StatusUnsupportedMediaType},
		{"json with charset", "POST", "/api/apiaries", moduleURL, "application/json; charset=utf-8", http.StatusCreated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := send(tc.method, tc.path, tc.origin, tc.contentType, `{"name":"x"}`); got != tc.want {
				t.Fatalf("status %d, want %d", got, tc.want)
			}
		})
	}
	mustStatus(t, e.call(c, "GET", "/api/apiaries/"+a.ID, nil), http.StatusOK)
}

func TestHeaders(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	for _, w := range []*httptest.ResponseRecorder{
		e.call(c, "GET", "/api/apiaries", nil),
		e.call(nil, "GET", "/api/apiaries", nil),
		e.vosCall("GET", "/vos/health"),
	} {
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("headers %v", w.Header())
		}
	}
	w := e.call(c, "GET", "/api/nope", nil)
	mustStatus(t, w, http.StatusNotFound)
}
