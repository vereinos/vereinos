package desk

import (
	"slices"
	"strings"
	"testing"
)

func rows(n int) []Row {
	out := make([]Row, n)
	for i := range out {
		out[i] = Row{Title: title("Zeile"), URL: "/r"}
	}
	return out
}

// kind and rows: only in the section tiles, each kind with what it needs,
// at most five rows with the rules of title and url.
func TestDeskTileData(t *testing.T) {
	long := strings.Repeat("x", MaxTitleLen+1)
	tests := []struct {
		name    string
		section Section
		item    Item
		valid   bool
	}{
		{"count", SectionTiles, Item{ID: "a", Title: title("Offen"), URL: "/x", Kind: KindCount, Count: intp(3)}, true},
		{"list", SectionTiles, Item{ID: "a", Title: title("Stände"), URL: "/x", Kind: KindList, Rows: rows(MaxRows)}, true},
		{"list row without link", SectionTiles, Item{ID: "a", Title: title("x"), URL: "/x", Kind: KindList, Rows: []Row{{Title: title("Stand 1")}}}, true},
		{"event", SectionTiles, Item{ID: "a", Title: title("Treffen"), URL: "/x", Kind: KindEvent, At: at(9)}, true},
		{"unknown kind", SectionTiles, Item{ID: "a", Title: title("x"), URL: "/x", Kind: "chart", Count: intp(1)}, false},
		{"count without count", SectionTiles, Item{ID: "a", Title: title("x"), URL: "/x", Kind: KindCount}, false},
		{"event without at", SectionTiles, Item{ID: "a", Title: title("x"), URL: "/x", Kind: KindEvent}, false},
		{"list without rows", SectionTiles, Item{ID: "a", Title: title("x"), URL: "/x", Kind: KindList}, false},
		{"six rows", SectionTiles, Item{ID: "a", Title: title("x"), URL: "/x", Kind: KindList, Rows: rows(MaxRows + 1)}, false},
		{"rows without list", SectionTiles, Item{ID: "a", Title: title("x"), URL: "/x", Kind: KindCount, Count: intp(1), Rows: rows(1)}, false},
		{"rows without kind", SectionTiles, Item{ID: "a", Title: title("x"), URL: "/x", Rows: rows(1)}, false},
		{"row title too long", SectionTiles, Item{ID: "a", Title: title("x"), URL: "/x", Kind: KindList, Rows: []Row{{Title: title(long)}}}, false},
		{"row with control character", SectionTiles, Item{ID: "a", Title: title("x"), URL: "/x", Kind: KindList, Rows: []Row{{Title: title("a\nb")}}}, false},
		{"row with javascript", SectionTiles, Item{ID: "a", Title: title("x"), URL: "/x", Kind: KindList, Rows: []Row{{Title: title("x"), URL: "javascript:alert(1)"}}}, false},
		{"row with text key of a module", SectionTiles, Item{ID: "a", Title: title("x"), URL: "/x", Kind: KindList, Rows: []Row{{Title: Text{Key: "k"}}}}, false},
		{"kind outside tiles", SectionNew, Item{ID: "a", Title: title("x"), URL: "/x", Kind: KindCount, Count: intp(1)}, false},
		{"rows outside tiles", SectionToday, Item{ID: "a", Title: title("x"), URL: "/x", Kind: KindList, Rows: rows(1)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			ok := Item{ID: "ok", Title: title("gültig"), URL: "/ok"}
			f.h.Register(&fakeSource{key: "imkerei", section: tt.section, items: []Item{ok, tt.item}})
			r := f.desk(t, Prefix)
			want := []string{"imkerei/ok"}
			if tt.valid {
				want = append(want, "imkerei/a")
			}
			if got := ids(r.Sections[tt.section]); !slices.Equal(got, want) {
				t.Fatalf("entries = %v, want %v", got, want)
			}
			if tt.valid {
				e := r.Sections[tt.section][1]
				if e.Kind != tt.item.Kind || len(e.Rows) != len(tt.item.Rows) {
					t.Fatalf("entry = %+v", e)
				}
			} else if logs := f.logs.String(); !strings.Contains(logs, "reason=") || strings.Contains(logs, "Zeile") {
				t.Fatalf("log = %s", logs)
			}
		})
	}
}

// kind and rows reach the JSON answer; empty ones stay out of it.
func TestDeskTileDataJSON(t *testing.T) {
	f := newFixture(t)
	f.h.Register(&fakeSource{key: "core.tiles", section: SectionTiles, items: []Item{
		{ID: "imkerei", Title: title("Stände"), URL: "/x", Kind: KindList, Rows: []Row{{Title: title("Stand 1"), URL: "/s/1"}, {Title: title("Stand 2")}}},
	}})
	f.h.Register(&fakeSource{key: "core.other", section: SectionNew, items: []Item{item("n")}})
	a := f.do(t, "GET", Prefix, accountA, "")
	for _, want := range []string{`"kind":"list"`, `"rows":[{"title":{"byLang":{"de":"Stand 1"}},"url":"/s/1"},{"title":{"byLang":{"de":"Stand 2"}}}]`} {
		if !strings.Contains(a.raw, want) {
			t.Fatalf("answer lacks %s: %s", want, a.raw)
		}
	}
	if strings.Count(a.raw, `"kind"`) != 1 {
		t.Fatalf("kind in an entry without one: %s", a.raw)
	}
}
