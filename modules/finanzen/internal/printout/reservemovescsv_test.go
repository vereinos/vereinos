package printout

import (
	"regexp"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestReserveMovesCSV: head, a line per move in the order of the detail
// with kind, amount as recorded, day and body of the decision (empty for
// a reversal) and "ja" for a move recorded after the audit note, then the
// state; never name, purpose, reference, reason or the time of recording;
// only the head without a move (F6-iv AK 1).
func TestReserveMovesCSV(t *testing.T) {
	const head = "\uFEFFJahr;Art;Betrag;Beschlossen am;Gremium;Nach Prüfvermerk eingetragen\r\n"
	reserve := store.Reserve{ID: "0b5e8f2a-1c3d-4e5f-8a9b-0c1d2e3f4a5b", Kind: store.ReservePurpose, Name: "Vereinsheim Hilde Muster",
		Purpose: "Dach des Vereinsheims", HasMoves: true}
	moves := []store.ReserveMove{
		{ID: "m1", Year: 2025, Kind: store.MoveAllocate, AmountCents: 500_000, DecidedOn: ptr("2025-04-01"),
			DecidedBody: ptr(store.BodyMembersMeeting), DecidedRef: ptr("TOP 7 Protokoll Erika"), RecordedAt: "2025-04-02T08:00:00.000000Z"},
		{ID: "m2", Year: 2026, Kind: store.MoveAllocate, AmountCents: 999, DecidedOn: ptr("2026-03-13"), DecidedBody: ptr(store.BodyBoard),
			ReversedBy: ptr("m3"), RecordedAt: "2026-03-13T08:00:00.000000Z"},
		{ID: "m3", Year: 2026, Kind: store.MoveAllocate, AmountCents: 999, ReversesID: ptr("m2"), Reason: ptr("Tippfehler beim Betrag"),
			AfterAudit: true, RecordedAt: "2027-04-01T08:00:00.000000Z"},
		{ID: "m4", Year: 2026, Kind: store.MoveRelease, AmountCents: 20_000, DecidedOn: ptr("2026-06-01"), DecidedBody: ptr(store.BodyOther),
			RecordedAt: "2026-06-02T08:00:00.000000Z"},
		{ID: "m5", Year: 2026, Kind: store.MoveRelease, AmountCents: 1_000, ReversesID: ptr("m6"), Reason: ptr("doppelt")},
	}
	d := store.ReserveDetail{Reserve: reserve, BalanceCents: 481_000, Moves: moves}
	file, err := ReserveMovesCSV(d)
	if err != nil {
		t.Fatal(err)
	}
	want := head +
		"2025;Zuführung;5000,00;01.04.2025;Mitgliederversammlung;\r\n" +
		"2026;Zuführung;9,99;13.03.2026;Vorstand;\r\n" +
		"2026;Gegeneintrag Zuführung;9,99;;;ja\r\n" +
		"2026;Auflösung;200,00;01.06.2026;anderes Gremium;\r\n" +
		"2026;Gegeneintrag Auflösung;10,00;;;\r\n" +
		";Stand;4810,00;;;\r\n"
	if string(file) != want {
		t.Fatalf("%q\nwant %q", file, want)
	}
	for _, never := range []string{"Vereinsheim", "Hilde", "Dach", "TOP 7", "Erika", "Tippfehler", "doppelt", "2027", "08:00", "m1", reserve.ID[:8]} {
		if strings.Contains(string(file), never) {
			t.Errorf("holds %q", never)
		}
	}
	for _, empty := range []store.ReserveDetail{{Reserve: reserve, Moves: []store.ReserveMove{}}, {Reserve: reserve}} {
		file, err := ReserveMovesCSV(empty)
		if err != nil || string(file) != head {
			t.Fatalf("%q %v", file, err)
		}
	}
}

// TestReserveMovesCSVName: the first eight characters of the id; any
// character outside [0-9a-f-] becomes "x", so a name never reaches the
// file name (F6-iv AK 2).
func TestReserveMovesCSVName(t *testing.T) {
	safe := regexp.MustCompile(`^ruecklage-[0-9a-fx-]{0,8}\.csv$`)
	for _, tc := range []struct{ id, want string }{
		{"0b5e8f2a-1c3d-4e5f-8a9b-0c1d2e3f4a5b", "ruecklage-0b5e8f2a.csv"},
		{"0b5e8f2a", "ruecklage-0b5e8f2a.csv"},
		{"abc", "ruecklage-abc.csv"},
		{"../a/b\"c", "ruecklage-xxxaxbxc.csv"},
		{"a b\"c/dé", "ruecklage-axbxcxdx.csv"},
		{"Ä0ß1 2345678", "ruecklage-x0x1x234.csv"},
		{"ABCDEF12", "ruecklage-xxxxxx12.csv"},
		{"", "ruecklage-.csv"},
	} {
		got := ReserveMovesCSVName(tc.id)
		if got != tc.want || !safe.MatchString(got) {
			t.Errorf("%q: %q, want %q", tc.id, got, tc.want)
		}
	}
}
