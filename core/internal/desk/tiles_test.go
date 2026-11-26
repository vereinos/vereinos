package desk

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func tilesBody(tiles ...Tile) string {
	b, _ := json.Marshal(map[string][]Tile{"tiles": tiles})
	return string(b)
}

func (f *fixture) storedTiles(t *testing.T, account string) []Tile {
	t.Helper()
	a := f.do(t, "GET", Prefix, account, "")
	if a.status != http.StatusOK {
		t.Fatalf("GET = %d", a.status)
	}
	var r Response
	if err := json.Unmarshal([]byte(a.raw), &r); err != nil {
		t.Fatal(err)
	}
	return r.Tiles
}

func TestDeskNeedsSignIn(t *testing.T) {
	f := newFixture(t)
	for _, tt := range []struct{ method, path, body string }{
		{"GET", Prefix, ""},
		{"PUT", TilesPath, tilesBody(Tile{ID: "imkerei"})},
	} {
		a := f.do(t, tt.method, tt.path, "", tt.body)
		if a.status != http.StatusUnauthorized || a.body["error"] != "unauthenticated" {
			t.Errorf("%s %s = %d %v", tt.method, tt.path, a.status, a.body)
		}
	}
	if n := f.count(t); n != 0 {
		t.Fatalf("%d rows after unauthenticated PUT", n)
	}
}

func (f *fixture) count(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.st.DB().QueryRow(`SELECT count(*) FROM desk_tiles`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Each account sees and changes only its own tiles.
func TestTilesPerAccount(t *testing.T) {
	f := newFixture(t)
	a := []Tile{{ID: "brett", Hidden: false}, {ID: "imkerei", Hidden: true}}
	r := f.do(t, "PUT", TilesPath, accountA, tilesBody(a...))
	if r.status != http.StatusOK || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("PUT = %d %s", r.status, r.raw)
	}
	if got := f.storedTiles(t, accountA); !slices.Equal(got, a) {
		t.Fatalf("A = %v", got)
	}
	if got := f.storedTiles(t, accountB); len(got) != 0 {
		t.Fatalf("B sees %v", got)
	}
	b := []Tile{{ID: "imkerei"}}
	f.do(t, "PUT", TilesPath, accountB, tilesBody(b...))
	if got := f.storedTiles(t, accountA); !slices.Equal(got, a) {
		t.Fatalf("A after B's PUT = %v", got)
	}
	if got := f.storedTiles(t, accountB); !slices.Equal(got, b) {
		t.Fatalf("B = %v", got)
	}
	// Replaces the whole list; the order is the new position. The tile
	// "For me" of the core (core.selfservice) is stored like a module.
	a = []Tile{{ID: "imkerei"}, {ID: "core.selfservice"}, {ID: "kasse", Hidden: true}}
	f.do(t, "PUT", TilesPath, accountA, tilesBody(a...))
	if got := f.storedTiles(t, accountA); !slices.Equal(got, a) {
		t.Fatalf("A after second PUT = %v", got)
	}
	f.do(t, "PUT", TilesPath, accountA, `{"tiles":[]}`)
	if got := f.storedTiles(t, accountA); len(got) != 0 {
		t.Fatalf("A after empty PUT = %v", got)
	}
}

func TestTilesRejectsInvalidLists(t *testing.T) {
	many := make([]Tile, MaxTiles+1)
	for i := range many {
		many[i] = Tile{ID: fmt.Sprintf("m%d", i)}
	}
	maxList := many[:MaxTiles]
	tests := []struct {
		name   string
		body   string
		status int
		fields map[string]any
	}{
		{"duplicate", tilesBody(Tile{ID: "a"}, Tile{ID: "b"}, Tile{ID: "a"}), 400, map[string]any{"tiles.2.id": "duplicate"}},
		{"201 entries", tilesBody(many...), 400, map[string]any{"tiles": "too_many"}},
		{"invalid id", tilesBody(Tile{ID: "Imkerei"}), 400, map[string]any{"tiles.0.id": "invalid"}},
		{"id with slash", tilesBody(Tile{ID: "a"}, Tile{ID: "../x"}), 400, map[string]any{"tiles.1.id": "invalid"}},
		{"empty id", `{"tiles":[{"hidden":true}]}`, 400, map[string]any{"tiles.0.id": "required"}},
		{"missing list", `{}`, 400, map[string]any{"tiles": "required"}},
		{"null list", `{"tiles":null}`, 400, map[string]any{"tiles": "required"}},
		{"body over 16 KiB", `{"tiles":[{"id":"` + strings.Repeat("a", 17<<10) + `"}]}`, 400, map[string]any{"tiles": "too_large"}},
		{"unknown field", `{"tiles":[],"x":1}`, 400, nil},
		{"hidden not a bool", `{"tiles":[{"id":"a","hidden":"yes"}]}`, 400, nil},
		{"two objects", `{"tiles":[]}{}`, 400, nil},
		{"no json", `tiles`, 400, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			old := []Tile{{ID: "alt", Hidden: true}}
			f.do(t, "PUT", TilesPath, accountA, tilesBody(old...))
			a := f.do(t, "PUT", TilesPath, accountA, tt.body)
			if a.status != tt.status {
				t.Fatalf("status = %d %s", a.status, a.raw)
			}
			if tt.fields != nil {
				fields, _ := a.body["fields"].(map[string]any)
				if a.body["error"] != "invalid" || fmt.Sprint(fields) != fmt.Sprint(tt.fields) {
					t.Fatalf("body = %v", a.body)
				}
			}
			if got := f.storedTiles(t, accountA); !slices.Equal(got, old) {
				t.Fatalf("stored = %v, want unchanged %v", got, old)
			}
		})
	}
	// Exactly 200 entries are fine.
	f := newFixture(t)
	if a := f.do(t, "PUT", TilesPath, accountA, tilesBody(maxList...)); a.status != http.StatusOK {
		t.Fatalf("200 entries = %d %s", a.status, a.raw)
	}
	if n := f.count(t); n != MaxTiles {
		t.Fatalf("rows = %d", n)
	}
}

func TestTilesNeedJSON(t *testing.T) {
	f := newFixture(t)
	req := func(ct string) int {
		r := httptest.NewRequest("PUT", TilesPath, strings.NewReader(tilesBody(Tile{ID: "a"})))
		r.Header.Set("X-Account", accountA)
		r.Header.Set("Content-Type", ct)
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, r)
		return rec.Code
	}
	if s := req("text/plain"); s != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain = %d", s)
	}
	if s := req("application/json; charset=utf-8"); s != http.StatusOK {
		t.Fatalf("json with charset = %d", s)
	}
}

// Deleting an account deletes its tiles (ON DELETE CASCADE).
func TestTilesGoWithTheAccount(t *testing.T) {
	f := newFixture(t)
	f.do(t, "PUT", TilesPath, accountA, tilesBody(Tile{ID: "imkerei"}))
	f.do(t, "PUT", TilesPath, accountB, tilesBody(Tile{ID: "imkerei"}))
	if _, err := f.st.DB().Exec(`DELETE FROM accounts WHERE id = ?`, accountA); err != nil {
		t.Fatal(err)
	}
	var left []string
	rows, err := f.st.DB().Query(`SELECT account_id FROM desk_tiles`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		left = append(left, id)
	}
	if !slices.Equal(left, []string{accountB}) {
		t.Fatalf("rows left = %v", left)
	}
}

// The table refuses what the handler refuses, should a later caller skip
// the check.
func TestTilesTableChecks(t *testing.T) {
	f := newFixture(t)
	for _, tt := range []struct {
		name   string
		tile   string
		pos    int
		hidden int
	}{
		{"upper case", "Imkerei", 0, 0},
		{"leading dot", ".x", 0, 0},
		{"slash", "a/b", 0, 0},
		{"too long", strings.Repeat("a", 65), 0, 0},
		{"negative position", "a", -1, 0},
		{"hidden 2", "a", 0, 2},
	} {
		if _, err := f.st.DB().Exec(`INSERT INTO desk_tiles VALUES (?, ?, ?, ?)`, accountA, tt.tile, tt.pos, tt.hidden); err == nil {
			t.Errorf("%s: accepted", tt.name)
		}
	}
	if _, err := f.st.DB().Exec(`INSERT INTO desk_tiles VALUES (?, 'x', 0, 0)`, "00000000-0000-4000-8000-0000000000ff"); err == nil {
		t.Error("tile of an unknown account accepted")
	}
}
