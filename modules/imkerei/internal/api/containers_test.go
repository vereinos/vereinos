package api_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

type containerT struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	FillWeightG int    `json:"fillWeightG"`
}

// TestContainersAPI: fill weights up to 40 kg, the kind of container with
// jar as default, and a kind that changes while the fill weight stays.
func TestContainersAPI(t *testing.T) {
	h := newHoneyEnv(t)
	for _, tc := range []struct {
		name     string
		body     map[string]any
		status   int
		wantKind string
	}{
		{"40 kg", map[string]any{"name": "Hobbock 40 kg", "fillWeightG": 40000, "kind": "hobbock"}, 201, "hobbock"},
		{"over 40 kg", map[string]any{"name": "zu groß", "fillWeightG": 40001, "kind": "hobbock"}, 400, ""},
		{"9 g", map[string]any{"name": "zu klein", "fillWeightG": 9}, 400, ""},
		{"no kind is a jar", map[string]any{"name": "Glas 250 g", "fillWeightG": 250}, 201, "jar"},
		{"bucket", map[string]any{"name": "Eimer 2,5 kg", "fillWeightG": 2500, "kind": "bucket"}, 201, "bucket"},
		{"bottle", map[string]any{"name": "Bär 250 g", "fillWeightG": 250, "kind": "bottle"}, 201, "bottle"},
		{"other", map[string]any{"name": "Wabe", "fillWeightG": 400, "kind": "other"}, 201, "other"},
		{"unknown kind", map[string]any{"name": "Fass", "fillWeightG": 30000, "kind": "barrel"}, 400, ""},
		{"kind null", map[string]any{"name": "Fass", "fillWeightG": 30000, "kind": nil}, 400, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := h.call(h.anna, "POST", "/api/honey/jar-types", tc.body)
			mustStatus(t, w, tc.status)
			if tc.status != http.StatusCreated {
				return
			}
			var c containerT
			decodeBody(t, w, &c)
			if c.Kind != tc.wantKind {
				t.Fatalf("kind %q, want %q", c.Kind, tc.wantKind)
			}
		})
	}

	// The kind of a container in use changes, its fill weight does not.
	mustStatus(t, h.fill(1, nil), http.StatusCreated)
	path := "/api/honey/jar-types/" + h.jar
	w := h.call(h.anna, "PATCH", path, map[string]any{"kind": "bottle"})
	mustStatus(t, w, http.StatusOK)
	var c containerT
	decodeBody(t, w, &c)
	if c.Kind != "bottle" || c.FillWeightG != 500 {
		t.Fatalf("after PATCH kind: %+v", c)
	}
	mustStatus(t, h.call(h.anna, "PATCH", path, map[string]any{"fillWeightG": 1000}), http.StatusBadRequest)
	mustStatus(t, h.call(h.anna, "PATCH", path, map[string]any{"kind": "barrel"}), http.StatusBadRequest)
	var list []containerT
	decodeBody(t, h.call(h.anna, "GET", "/api/honey/jar-types", nil), &list)
	i := slices.IndexFunc(list, func(c containerT) bool { return c.ID == h.jar })
	if i < 0 || list[i].Kind != "bottle" || list[i].FillWeightG != 500 {
		t.Fatalf("containers: %+v", list)
	}
}

// TestBucketFilling: a bucket of 12 kg without parts takes a lot of 12 kg
// once; two buckets are more than the lot and its 3 % tolerance.
func TestBucketFilling(t *testing.T) {
	h := newHoneyEnv(t)
	mustStatus(t, h.call(h.anna, "PATCH", "/api/honey/lots/"+h.lot, map[string]any{"quantityKg": 12}), http.StatusOK)
	h.jar = h.create(h.anna, "/api/honey/jar-types", map[string]any{"name": "Eimer 12 kg", "fillWeightG": 12000, "kind": "bucket"})
	w := h.fill(2, nil)
	mustStatus(t, w, http.StatusBadRequest)
	if !strings.Contains(w.Body.String(), "Not enough honey left in the lot") {
		t.Fatalf("two buckets: %s", w.Body.String())
	}
	mustStatus(t, h.fill(1, nil), http.StatusCreated)
	if l := h.lotOf(h.anna, h.lot); l.RemainingKg != 0 {
		t.Fatalf("remaining %v kg", l.RemainingKg)
	}
	var items []struct {
		Name     string `json:"name"`
		Category string `json:"category"`
	}
	decodeBody(t, h.call(h.anna, "GET", "/api/inventory/items", nil), &items)
	if !slices.ContainsFunc(items, func(it struct {
		Name     string `json:"name"`
		Category string `json:"category"`
	}) bool {
		return it.Category == "HONEY" && it.Name == "Frühtracht · Eimer 12 kg"
	}) {
		t.Fatalf("finished goods: %+v", items)
	}
}

// TestContainerExportFields: jarTypes of /vos/export have the fields of
// before and kind, nothing else.
func TestContainerExportFields(t *testing.T) {
	h := newHoneyEnv(t)
	var ex struct {
		JarTypes []map[string]any `json:"jarTypes"`
	}
	decodeBody(t, h.vosExport(anna.sub), &ex)
	if len(ex.JarTypes) != 1 {
		t.Fatalf("jarTypes: %+v", ex.JarTypes)
	}
	var keys []string
	for k := range ex.JarTypes[0] {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	want := []string{"archived", "components", "createdAt", "fillWeightG", "id", "kind", "name", "updatedAt"}
	if !slices.Equal(keys, want) {
		t.Fatalf("fields %v, want %v", keys, want)
	}
	if ex.JarTypes[0]["kind"] != "jar" {
		t.Fatalf("kind %v", ex.JarTypes[0]["kind"])
	}
	comp := ex.JarTypes[0]["components"].([]any)[0].(map[string]any)
	if len(comp) != 2 || comp["itemId"] == nil || comp["quantity"] == nil {
		t.Fatalf("component fields: %v", comp)
	}
}
