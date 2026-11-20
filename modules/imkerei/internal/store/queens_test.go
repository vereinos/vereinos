package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestQueenColor(t *testing.T) {
	year := func(y int) *int { return &y }
	for _, tc := range []struct {
		year *int
		want string
	}{
		{year(2021), ColorWhite},
		{year(2022), ColorYellow},
		{year(2023), ColorRed},
		{year(2024), ColorGreen},
		{year(2025), ColorBlue},
		{year(2026), ColorWhite},
		{year(2030), ColorBlue},
		{nil, ""},
	} {
		if got := QueenColor(tc.year); got != tc.want {
			t.Errorf("QueenColor(%v) = %q, want %q", tc.year, got, tc.want)
		}
	}
}

// TestMigration0022 runs migration 0022 on a database of version 21 with
// an apiary and a hive: they stay, the tables of queens come, and the
// second current queen of a hive is refused.
func TestMigration0022(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, migrationsUpTo(t, 21)); err != nil {
		t.Fatal(err)
	}
	const ts = "'2026-11-01T10:00:00.000Z'"
	for _, q := range []string{
		`INSERT INTO apiaries (id, owner_sub, name, created_at, updated_at) VALUES ('a1', 'sub-a', 'Garten', ` + ts + `, ` + ts + `)`,
		`INSERT INTO hives (id, apiary_id, name, notes, status, settings, created_at, updated_at)
			VALUES ('h1', 'a1', 'Volk', '', 'ACTIVE', '{}', ` + ts + `, ` + ts + `)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := &Store{db: db}
	was := map[string]string{"apiaries": dump(t, before, "apiaries"), "hives": dump(t, before, "hives")}
	_ = db.Close()

	s := open(t, path)
	if v := userVersion(t, s); v != latest(t) {
		t.Fatalf("user_version = %d", v)
	}
	for table, rows := range was {
		if got := dump(t, s, table); got != rows {
			t.Errorf("%s changed:\n%s\nwas\n%s", table, got, rows)
		}
	}
	insert := func(id, status string) error {
		_, err := s.db.Exec(`INSERT INTO queens (id, owner_sub, hive_id, status, status_changed_at, created_at, updated_at)
			VALUES (?, 'sub-a', 'h1', ?, `+ts+`, `+ts+`, `+ts+`)`, id, status)
		return err
	}
	if err := insert("q1", QueenActive); err != nil {
		t.Fatal(err)
	}
	if err := insert("q2", QueenReplaced); err != nil {
		t.Fatalf("a replaced queen beside the current one: %v", err)
	}
	if err := insert("q3", QueenVirgin); err == nil {
		t.Error("a second current queen in one hive was stored")
	}
}
