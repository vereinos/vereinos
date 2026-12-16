package conformtest

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/sdk/vosauth/vosauthtest"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// hiveModule keeps vos-club-export.v1 for the kind hives with two rows
// per page; broken changes one thing about it.
type hiveModule struct {
	rows   map[string][]map[string]any
	broken string
}

var hiveColumns = []string{"apiary", "name", "count", "active"}

func (m *hiveModule) handler() http.Handler {
	ref := &refModule{}
	mux := http.NewServeMux()
	mux.HandleFunc("/vos/club-export/{kind}", ref.only("GET", func(w http.ResponseWriter, r *http.Request) {
		subject, _, ok := ref.subject(w, r)
		if !ok {
			return
		}
		if r.PathValue("kind") != "hives" {
			ref.write(w, http.StatusNotFound, map[string]string{"error": "not_found"})
			return
		}
		cols := strings.Split(r.URL.Query().Get("columns"), ",")
		for i, c := range cols {
			if !slices.Contains(hiveColumns, c) || slices.Contains(cols[:i], c) {
				ref.write(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
				return
			}
		}
		all := m.rows[subject]
		start, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Query().Get("cursor"), "p"))
		end := min(start+2, len(all))
		rows := [][]any{}
		for _, row := range all[start:end] {
			cells := []any{}
			for _, c := range cols {
				cells = append(cells, row[c])
			}
			if m.broken == "cells" {
				cells = append(cells, "extra")
			}
			rows = append(rows, cells)
		}
		var next any
		if end < len(all) {
			next = "p" + strconv.Itoa(end)
		}
		if m.broken == "loop" && start > 0 {
			next = "p2"
		}
		total := len(all)
		if m.broken == "total" {
			total++
		}
		ref.write(w, http.StatusOK, map[string]any{"contract": vosconform.ClubExport, "module": "ref", "kind": "hives", "total": total, "rows": rows, "next": next})
	}))
	return mux
}

func newHiveModule(broken string) *hiveModule {
	var rows []map[string]any
	for i := range 5 {
		rows = append(rows, map[string]any{"apiary": "Stand " + strconv.Itoa(i), "name": nil, "count": i, "active": i%2 == 0})
	}
	return &hiveModule{rows: map[string][]map[string]any{"pairwise-ada": rows}, broken: broken}
}

func TestClubExport(t *testing.T) {
	opts := ClubExportOptions{ModuleID: "ref", Kind: "hives", Columns: hiveColumns, Subject: "pairwise-ada", UnknownSubject: "never-seen"}
	ClubExport(t, callOf(newHiveModule("").handler()), opts)

	key := vosauthtest.NewKey(t, "k-1")
	_, call, raw := guarded(t, newHiveModule("").handler(), key)
	withRaw := opts
	withRaw.Raw = raw
	ClubExport(t, call, withRaw)

	for _, tc := range []struct{ broken, fails string }{
		{"cells", "5 cells, want 4"},
		{"loop", "repeats a cursor"},
		{"total", "total 6"},
	} {
		t.Run(tc.broken, func(t *testing.T) {
			var r recorder
			clubExport(&r, callOf(newHiveModule(tc.broken).handler()), opts)
			if all := strings.Join(r.errs, "\n"); !strings.Contains(all, tc.fails) {
				t.Fatalf("failures %q, want %q in them", all, tc.fails)
			}
		})
	}
	// Without a token the guard must refuse; a module that answers fails.
	var r recorder
	unguarded := opts
	unguarded.Raw = rawOf(newHiveModule("").handler())
	clubExport(&r, callOf(newHiveModule("").handler()), unguarded)
	if all := strings.Join(r.errs, "\n"); !strings.Contains(all, "without a token") {
		t.Fatalf("failures %q", all)
	}
}
