package store

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
	"time"
)

const (
	command1 = "6f7a8b9c-0d1e-4f2a-8b3c-4d5e6f7a8b01"
	command2 = "6f7a8b9c-0d1e-4f2a-8b3c-4d5e6f7a8b02"
)

// TestDeleteInspectionOptions: a delete with ifUpdatedAt and a command id
// keeps a changed inspection, writes a tombstone and takes its repeat as
// success, for those who may still write at the apiary only. Access goes
// before every precondition.
func TestDeleteInspectionOptions(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		// before runs after the inspection is created; it may delete it.
		before func(t *testing.T, f *shareFixture, in Inspection)
		actor  func(f *shareFixture) Actor
		opts   func(in Inspection) DeleteOptions
		want   error
		// gone: the inspection is deleted afterwards; tombstone: the
		// command id of its tombstone, "" for none.
		gone      bool
		tombstone string
	}{
		{
			name:  "matching ifUpdatedAt with command",
			actor: func(f *shareFixture) Actor { return f.editor },
			opts: func(in Inspection) DeleteOptions {
				return DeleteOptions{IfUpdatedAt: &in.UpdatedAt, CommandID: command1}
			},
			gone: true, tombstone: command1,
		},
		{
			name:  "no options as before",
			actor: func(f *shareFixture) Actor { return f.owner },
			opts:  func(Inspection) DeleteOptions { return DeleteOptions{} },
			gone:  true,
		},
		{
			name:  "changed since",
			actor: func(f *shareFixture) Actor { return f.editor },
			opts: func(in Inspection) DeleteOptions {
				old := in.UpdatedAt.Add(-time.Minute)
				return DeleteOptions{IfUpdatedAt: &old, CommandID: command1}
			},
			want: ErrChanged,
		},
		{
			name:   "repeat with the same command",
			before: deleteWith(command1),
			actor:  func(f *shareFixture) Actor { return f.editor },
			opts: func(in Inspection) DeleteOptions {
				return DeleteOptions{IfUpdatedAt: &in.UpdatedAt, CommandID: command1}
			},
			gone: true, tombstone: command1,
		},
		{
			name:   "repeat by the owner",
			before: deleteWith(command1),
			actor:  func(f *shareFixture) Actor { return f.owner },
			opts:   func(Inspection) DeleteOptions { return DeleteOptions{CommandID: command1} },
			gone:   true, tombstone: command1,
		},
		{
			name:   "other command",
			before: deleteWith(command1),
			actor:  func(f *shareFixture) Actor { return f.editor },
			opts:   func(Inspection) DeleteOptions { return DeleteOptions{CommandID: command2} },
			want:   ErrNotFound, gone: true, tombstone: command1,
		},
		{
			name:   "deleted without a tombstone",
			before: deleteWith(""),
			actor:  func(f *shareFixture) Actor { return f.editor },
			opts:   func(Inspection) DeleteOptions { return DeleteOptions{CommandID: command1} },
			want:   ErrNotFound, gone: true,
		},
		{
			name:   "repeat without a command",
			before: deleteWith(command1),
			actor:  func(f *shareFixture) Actor { return f.editor },
			opts:   func(Inspection) DeleteOptions { return DeleteOptions{} },
			want:   ErrNotFound, gone: true, tombstone: command1,
		},
		{
			name:   "repeat by a viewer",
			before: deleteWith(command1),
			actor:  func(f *shareFixture) Actor { return f.viewer },
			opts:   func(Inspection) DeleteOptions { return DeleteOptions{CommandID: command1} },
			want:   ErrNotFound, gone: true, tombstone: command1,
		},
		{
			name:   "repeat by a stranger",
			before: deleteWith(command1),
			actor:  func(f *shareFixture) Actor { return f.stranger },
			opts:   func(Inspection) DeleteOptions { return DeleteOptions{CommandID: command1} },
			want:   ErrNotFound, gone: true, tombstone: command1,
		},
		{
			name: "repeat after the editor became a viewer",
			before: func(t *testing.T, f *shareFixture, in Inspection) {
				deleteWith(command1)(t, f, in)
				if _, err := f.s.UpdateMember(context.Background(), f.owner, f.a.ID, f.ed.ID, RoleViewer); err != nil {
					t.Fatal(err)
				}
			},
			actor: func(f *shareFixture) Actor { return f.editor },
			opts:  func(Inspection) DeleteOptions { return DeleteOptions{CommandID: command1} },
			want:  ErrNotFound, gone: true, tombstone: command1,
		},
		{
			name:  "viewer before the precondition",
			actor: func(f *shareFixture) Actor { return f.viewer },
			opts: func(in Inspection) DeleteOptions {
				old := in.UpdatedAt.Add(-time.Minute)
				return DeleteOptions{IfUpdatedAt: &old, CommandID: command1}
			},
			want: ErrForbidden,
		},
		{
			name:  "stranger before the precondition",
			actor: func(f *shareFixture) Actor { return f.stranger },
			opts: func(in Inspection) DeleteOptions {
				old := in.UpdatedAt.Add(-time.Minute)
				return DeleteOptions{IfUpdatedAt: &old, CommandID: command1}
			},
			want: ErrNotFound,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newShareFixture(t)
			in, err := f.s.CreateInspection(ctx, f.editor, Inspection{HiveID: f.hive.ID, Date: f.now.Add(-time.Hour)})
			if err != nil {
				t.Fatal(err)
			}
			if tc.before != nil {
				tc.before(t, f, in)
			}
			err = f.s.DeleteInspection(ctx, tc.actor(f), in.ID, tc.opts(in))
			if tc.want == nil && err != nil || tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			_, err = f.s.Inspection(ctx, f.owner, in.ID)
			if gone := errors.Is(err, ErrNotFound); gone != tc.gone {
				t.Errorf("inspection gone = %v (%v), want %v", gone, err, tc.gone)
			}
			want := ""
			if tc.tombstone != "" {
				want = in.ID + "|" + tc.tombstone + "|" + f.a.ID + "|2026-10-26T12:00:00.000Z"
			}
			if got := tombstones(t, f.s); got != want {
				t.Errorf("tombstones:\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// tombstones returns the rows of inspection_deletions as lines of
// inspection|command|apiary|time.
func tombstones(t *testing.T, s *Store) string {
	t.Helper()
	var out string
	err := s.db.QueryRow(`SELECT coalesce(group_concat(inspection_id || '|' || command_id || '|' || apiary_id || '|' || deleted_at, char(10)), '')
		FROM (SELECT * FROM inspection_deletions ORDER BY inspection_id)`).Scan(&out)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// deleteWith deletes the inspection as its editor with command ("" for
// none).
func deleteWith(command string) func(t *testing.T, f *shareFixture, in Inspection) {
	return func(t *testing.T, f *shareFixture, in Inspection) {
		t.Helper()
		if err := f.s.DeleteInspection(context.Background(), f.editor, in.ID, DeleteOptions{CommandID: command}); err != nil {
			t.Fatal(err)
		}
	}
}

// TestDeletionTombstones: tombstones go after 30 days and with the
// apiary.
func TestDeletionTombstones(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	start := *f.now
	var ids []string
	for i, command := range []string{command1, command2} {
		in, err := f.s.CreateInspection(ctx, f.editor, Inspection{HiveID: f.hive.ID, Date: start.Add(-time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		*f.now = start.Add(time.Duration(i) * 24 * time.Hour)
		if err := f.s.DeleteInspection(ctx, f.editor, in.ID, DeleteOptions{CommandID: command}); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, in.ID)
	}
	for _, tc := range []struct {
		now  time.Time
		want int
		left int
	}{
		{start.Add(DeletionRetention), 0, 2},
		{start.Add(DeletionRetention + time.Millisecond), 1, 1},
		{start.Add(DeletionRetention + 24*time.Hour + time.Millisecond), 1, 0},
	} {
		*f.now = tc.now
		n, err := f.s.PurgeDeletions(ctx)
		if err != nil || n != tc.want {
			t.Fatalf("at %v: purged %d, %v; want %d", tc.now, n, err, tc.want)
		}
		var left int
		if err := f.s.db.QueryRow(`SELECT count(*) FROM inspection_deletions`).Scan(&left); err != nil || left != tc.left {
			t.Fatalf("at %v: %d left, %v; want %d", tc.now, left, err, tc.left)
		}
	}
	// A repeat after the purge is a delete of someone else.
	if err := f.s.DeleteInspection(ctx, f.editor, ids[0], DeleteOptions{CommandID: command1}); !errors.Is(err, ErrNotFound) {
		t.Errorf("repeat after the purge: %v", err)
	}

	in, err := f.s.CreateInspection(ctx, f.editor, Inspection{HiveID: f.hive.ID, Date: f.now.Add(-time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.DeleteInspection(ctx, f.editor, in.ID, DeleteOptions{CommandID: command1}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.DeleteApiary(ctx, f.owner, f.a.ID); err != nil {
		t.Fatal(err)
	}
	if got := tombstones(t, f.s); got != "" {
		t.Errorf("tombstones after deleting the apiary: %s", got)
	}
}

// TestMigration0012 runs migration 0012 on a database of stage
// 2g-ii-c-ii-b-ii (version 11) with rows of the earlier migrations: every
// row stays as it was, there are no tombstones, and an old inspection is
// deleted with a command id and its repeat.
func TestMigration0012(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/00[01][0-9]_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n > "migrations/0012" })
	if len(names) != 11 {
		t.Fatalf("migrations 1 to 11: %v", names)
	}
	for _, name := range names {
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: body}
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	const (
		apiary = "00000000-0000-4000-8000-000000000001"
		hive   = "00000000-0000-4000-8000-000000000003"
		insp   = "00000000-0000-4000-8000-000000000008"
		kept   = "00000000-0000-4000-8000-000000000009"
		batch  = "00000000-0000-4000-8000-000000000020"
	)
	for _, q := range []string{
		`INSERT INTO apiaries VALUES ('` + apiary + `', 'sub-a', 'Garten', 'Chemnitz', 50.83, 12.92, 'data_driven', '2026-10-01T10:00:00.000Z', '2026-10-02T10:00:00.000Z')`,
		`INSERT INTO hives VALUES ('` + hive + `', '` + apiary + `', 'Volk 1', 'sanft', '2026-04-15T00:00:00.000Z', 'ACTIVE', 0, 2, '{}', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z', NULL)`,
		`INSERT INTO apiary_members VALUES ('00000000-0000-4000-8000-000000000005', '` + apiary + `', 'sub-b', 'EDITOR', 'ACTIVE', '2026-10-03T10:00:00.000Z', NULL)`,
		`INSERT INTO inspections VALUES ('` + insp + `', '` + hive + `', '2026-10-20T10:00:00.000Z', 1, NULL, NULL, 'Weiselzelle', 'COMPLETED', 'sub-b', NULL, NULL, NULL, NULL, '2026-10-20T11:00:00.000Z', '2026-10-20T11:00:00.000Z')`,
		`INSERT INTO inspections VALUES ('` + kept + `', '` + hive + `', '2026-10-21T10:00:00.000Z', 1, NULL, NULL, NULL, 'COMPLETED', 'sub-a', NULL, NULL, NULL, NULL, '2026-10-21T11:00:00.000Z', '2026-10-21T11:00:00.000Z')`,
		`INSERT INTO inspection_observations VALUES ('00000000-0000-4000-8000-000000000010', '` + kept + `', 'strength', 7, NULL, NULL)`,
		`INSERT INTO batch_inspections VALUES ('` + batch + `', '` + apiary + `', 'Runde', 'IN_PROGRESS', '2026-10-24T10:00:00.000Z', NULL, '2026-10-24T09:00:00.000Z', '2026-10-24T10:00:00.000Z')`,
		`INSERT INTO batch_inspection_hives VALUES ('00000000-0000-4000-8000-000000000021', '` + batch + `', '` + hive + `', 0, 'PENDING', NULL, NULL, 1, '6f7a8b9c-0d1e-4f2a-8b3c-4d5e6f7a8b9c')`,
		`INSERT INTO keeper_profiles VALUES ('sub-a', 'Anna Imkerin', NULL, '276-14', '2026-10-30T10:00:00.000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := &Store{db: db}
	if v := userVersion(t, before); v != 11 {
		t.Fatalf("user_version of the 2g-ii-c-ii-b-ii database = %d", v)
	}
	tables, err := before.Tables(ctx)
	if err != nil {
		t.Fatal(err)
	}
	was := map[string]string{}
	for _, table := range tables {
		was[table] = dump(t, before, table)
	}
	for _, table := range []string{"inspections", "inspection_observations", "batch_inspection_hives", "keeper_profiles"} {
		if was[table] == "" {
			t.Fatalf("no rows in %s", table)
		}
	}
	_ = db.Close()

	now := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	s, err := Open(ctx, path, Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if v := userVersion(t, s); v != latest(t) {
		t.Fatalf("user_version after migration = %d", v)
	}
	for _, table := range tables {
		if got := dump(t, s, table); got != was[table] {
			t.Errorf("%s changed:\n%s\nwas\n%s", table, got, was[table])
		}
	}
	if got := tombstones(t, s); got != "" {
		t.Fatalf("tombstones after migration: %s", got)
	}

	// The old inspection goes with the new options, and its repeat too.
	editor := Actor{Sub: "sub-b", Shares: true}
	base := time.Date(2026, 10, 20, 11, 0, 0, 0, time.UTC)
	for i := range 2 {
		if err := s.DeleteInspection(ctx, editor, insp, DeleteOptions{IfUpdatedAt: &base, CommandID: command1}); err != nil {
			t.Fatalf("delete %d: %v", i, err)
		}
	}
	if got, want := tombstones(t, s), insp+"|"+command1+"|"+apiary+"|2026-11-03T10:00:00.000Z"; got != want {
		t.Errorf("tombstone %s, want %s", got, want)
	}
	if _, err := s.Inspection(ctx, editor, kept); err != nil {
		t.Errorf("other inspection: %v", err)
	}
}
