package xlsx

import (
	"bytes"
	"slices"
	"testing"

	"vereinos.org/vereinos/sdk/vostable"
)

func TestColumnRef(t *testing.T) {
	for i, want := range map[int]string{0: "A", 5: "F", 25: "Z", 26: "AA", 27: "AB", 701: "ZZ", 702: "AAA"} {
		if got := ColumnRef(i); got != want {
			t.Errorf("ColumnRef(%d) = %s, want %s", i, got, want)
		}
	}
}

// With and without text columns vostable reads back what was written.
func TestReadBack(t *testing.T) {
	for _, text := range []bool{false, true} {
		var b bytes.Buffer
		w := NewWriter(&b, "liste")
		w.TextColumns = text
		for _, err := range []error{w.Begin([]string{"Nummer", "Name <&>"}), w.Row([]string{"0012", "=1+1"}), w.End()} {
			if err != nil {
				t.Fatal(err)
			}
		}
		got, err := vostable.ReadFile(b.Bytes(), 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.Header, []string{"Nummer", "Name <&>"}) || !slices.Equal(got.Rows[0].Cells, []string{"0012", "=1+1"}) || got.Sheets[0] != "liste" {
			t.Errorf("text %v: %+v", text, got)
		}
	}
}
