package routes

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestMuxRecords(t *testing.T) {
	m := NewMux()
	m.HandleFunc("GET /routes-test/a", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	m.Handle("POST /routes-test/b/{id}", http.NotFoundHandler())
	Record("/routes-test/c")
	got := Patterns()
	for _, p := range []string{"GET /routes-test/a", "POST /routes-test/b/{id}", "/routes-test/c"} {
		if !slices.Contains(got, p) {
			t.Errorf("%q missing in %v", p, got)
		}
	}
	if !slices.IsSorted(got) {
		t.Error("not sorted")
	}
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest("GET", "/routes-test/a", nil))
	if rec.Code != http.StatusTeapot {
		t.Fatalf("served %d", rec.Code)
	}
}
