package store

import (
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// migrationsUpTo returns the migrations 1 to n of the module.
func migrationsUpTo(t *testing.T, n int) fstest.MapFS {
	t.Helper()
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) < n {
		t.Fatalf("%d migrations, want at least %d", len(names), n)
	}
	m := fstest.MapFS{}
	for _, name := range names[:n] {
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		m[name] = &fstest.MapFile{Data: body}
	}
	return m
}

// TestMigration0016 runs migration 0016 on a database of stage 3c-ii
// (version 15) with a container, its parts, a filling and finished goods:
// no row is lost or changed, the container becomes a jar, and the foreign
// keys hold. With foreign keys on, DROP TABLE jar_types would have deleted
// the parts and unlinked the finished goods.
func TestMigration0016(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, migrationsUpTo(t, 15)); err != nil {
		t.Fatal(err)
	}
	const (
		lid     = "00000000-0000-4000-8000-000000000010"
		jar     = "00000000-0000-4000-8000-000000000020"
		capItem = "00000000-0000-4000-8000-000000000021"
		product = "00000000-0000-4000-8000-000000000030"
		filling = "00000000-0000-4000-8000-000000000040"
		ts      = "'2026-11-01T10:00:00.000Z'"
	)
	for _, q := range []string{
		`INSERT INTO honey_lots (id, owner_sub, lot_number, honey_type, harvest_date, quantity_kg, container, created_at, updated_at)
			VALUES ('` + lid + `', 'sub-a', '2026-LI-01', 'Linde', '2026-07-01T00:00:00.000Z', 20, 'Hobbock 1', ` + ts + `, ` + ts + `)`,
		`INSERT INTO jar_types (id, owner_sub, name, fill_weight_g, archived, created_at, updated_at)
			VALUES ('` + jar + `', 'sub-a', 'Glas 500 g', 500, 0, ` + ts + `, ` + ts + `)`,
		`INSERT INTO stock_items (id, owner_sub, name, category, unit, archived, created_at, updated_at)
			VALUES ('` + capItem + `', 'sub-a', 'Deckel', 'PACKAGING', 'pcs', 0, ` + ts + `, ` + ts + `)`,
		`INSERT INTO jar_type_parts (jar_type_id, item_id, quantity) VALUES ('` + jar + `', '` + capItem + `', 1)`,
		`INSERT INTO stock_items (id, owner_sub, name, category, unit, archived, created_at, updated_at, honey_type, jar_type_id)
			VALUES ('` + product + `', 'sub-a', 'Linde · Glas 500 g', 'HONEY', 'pcs', 0, ` + ts + `, ` + ts + `, 'Linde', '` + jar + `')`,
		`INSERT INTO honey_fillings (id, lot_id, jar_type_id, product_item_id, date, jar_count, honey_kg, best_before, created_by_sub, created_at)
			VALUES ('` + filling + `', '` + lid + `', '` + jar + `', '` + product + `', ` + ts + `, 10, 5, '2028-11-01T00:00:00.000Z', 'sub-a', ` + ts + `)`,
		`INSERT INTO stock_movements (id, item_id, type, quantity, date, created_at, filling_id, created_by_sub)
			VALUES ('00000000-0000-4000-8000-000000000050', '` + product + `', 'PRODUCTION', 10, ` + ts + `, ` + ts + `, '` + filling + `', 'sub-a')`,
		`INSERT INTO stock_movements (id, item_id, type, quantity, date, created_at, filling_id, created_by_sub)
			VALUES ('00000000-0000-4000-8000-000000000051', '` + capItem + `', 'CONSUMPTION', -10, ` + ts + `, ` + ts + `, '` + filling + `', 'sub-a')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := &Store{db: db}
	if v := userVersion(t, before); v != 15 {
		t.Fatalf("user_version of the old database = %d", v)
	}
	tables, err := before.Tables(ctx)
	if err != nil {
		t.Fatal(err)
	}
	was := map[string]string{}
	for _, table := range tables {
		was[table] = dump(t, before, table)
	}
	for _, table := range []string{"jar_types", "jar_type_parts", "honey_fillings", "stock_items", "stock_movements"} {
		if was[table] == "" {
			t.Fatalf("no rows in %s", table)
		}
	}
	_ = db.Close()

	for range 2 { // a second start changes nothing
		s, err := Open(ctx, path, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if v := userVersion(t, s); v != latest(t) {
			t.Fatalf("user_version after migration = %d", v)
		}
		for _, table := range tables {
			got := dump(t, s, table)
			if table == "jar_types" {
				// The new column kind is 'jar' for every old row.
				if n := strings.Count(got, "kind=jar;"); n != 1 {
					t.Errorf("jar_types: %d rows of kind jar:\n%s", n, got)
				}
				got = strings.ReplaceAll(got, "kind=jar;", "")
			}
			if got != was[table] {
				t.Errorf("%s changed:\n%s\nwas\n%s", table, got, was[table])
			}
		}
		if n := foreignKeyCheck(t, s); n != 0 {
			t.Fatalf("foreign_key_check: %d rows", n)
		}
		var fk int
		if err := s.db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
			t.Fatalf("foreign_keys = %d, %v", fk, err)
		}
		list, err := s.JarTypes(ctx, Actor{Sub: "sub-a"})
		if err != nil || len(list) != 1 || list[0].Kind != KindJar || !list[0].InUse || len(list[0].Parts) != 1 {
			t.Fatalf("containers after migration: %+v, %v", list, err)
		}
		_ = s.Close()
	}

	// The new CHECK takes 40 kg and no more, and only the five kinds.
	s := open(t, path)
	for _, c := range []struct {
		weight int
		kind   string
		ok     bool
	}{
		{40000, "bucket", true},
		{40001, "bucket", false},
		{9, "jar", false},
		{12000, "barrel", false},
	} {
		_, err := s.db.Exec(`INSERT INTO jar_types (id, owner_sub, name, fill_weight_g, kind, created_at, updated_at) VALUES (?, 'sub-a', ?, ?, ?, `+ts+`, `+ts+`)`,
			NewUUID(), c.kind+time.Now().String(), c.weight, c.kind)
		if (err == nil) != c.ok {
			t.Errorf("%d g %s: err = %v, want ok %v", c.weight, c.kind, err, c.ok)
		}
	}
}

// TestMigrateForeignKeyCheck: a migration that breaks a foreign key is
// rolled back with an error; user_version stays, and the connection has
// foreign keys on again.
func TestMigrateForeignKeyCheck(t *testing.T) {
	ctx := context.Background()
	db, err := openDB(ctx, filepath.Join(t.TempDir(), "imkerei.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	// One connection: the one the migration ran on is the one checked.
	db.SetMaxOpenConns(1)
	m := migrationsUpTo(t, 15)
	if err := migrate(ctx, db, m); err != nil {
		t.Fatal(err)
	}
	m["migrations/0016_broken.sql"] = &fstest.MapFile{Data: []byte(`
CREATE TABLE marker (id TEXT PRIMARY KEY) STRICT;
INSERT INTO jar_type_parts (jar_type_id, item_id, quantity) VALUES ('no-such-container', 'no-such-item', 1);`)}
	err = migrate(ctx, db, m)
	if err == nil || !strings.Contains(err.Error(), "0016_broken.sql") || !strings.Contains(err.Error(), "jar_type_parts -> jar_types") {
		t.Fatalf("err = %v, want a broken foreign key of 0016", err)
	}
	s := &Store{db: db}
	if v := userVersion(t, s); v != 15 {
		t.Fatalf("user_version = %d, want 15", v)
	}
	tables, err := s.Tables(ctx)
	if err != nil || slices.Contains(tables, "marker") {
		t.Fatalf("tables after rollback: %v, %v", tables, err)
	}
	var n, fk int
	if err := db.QueryRow(`SELECT count(*) FROM jar_type_parts`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("jar_type_parts: %d, %v", n, err)
	}
	if err := db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d, %v, want 1", fk, err)
	}
}
