package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// migrationsUpTo is the embedded migrations 1 to n.
func migrationsUpTo(t *testing.T, n int) fstest.MapFS {
	t.Helper()
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(names)
	out := fstest.MapFS{}
	for _, name := range names[:n] {
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = &fstest.MapFile{Data: body}
	}
	return out
}

func noForeignKeyErrors(t *testing.T, s *Store) {
	t.Helper()
	if n := foreignKeyCheck(t, s); n != 0 {
		t.Fatalf("foreign_key_check: %d rows", n)
	}
}

// TestMigration0017 runs migration 0017 on a database of stage 3c-ii
// (version 15) and of version 16 with a purchase of a veterinary
// medicine, its hold and a lot: every row stays, the foreign keys hold,
// and a protected receipt cannot change.
func TestMigration0017(t *testing.T) {
	for _, from := range []int{15, 16} {
		t.Run(fmt.Sprint(from), func(t *testing.T) {
			ctx := context.Background()
			path := filepath.Join(t.TempDir(), "imkerei.db")
			db, err := openDB(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			if err := migrate(ctx, db, migrationsUpTo(t, from)); err != nil {
				t.Fatal(err)
			}
			const ts = "2026-10-01T10:00:00.000Z"
			for _, q := range []string{
				`INSERT INTO stock_items (id, owner_sub, name, category, unit, created_at, updated_at) VALUES ('i1', 'o', 'Oxalsäure', 'TREATMENT', 'ml', '` + ts + `', '` + ts + `')`,
				`INSERT INTO stock_movements (id, item_id, type, quantity, date, created_at) VALUES ('m1', 'i1', 'PURCHASE', 10, '` + ts + `', '` + ts + `')`,
				`INSERT INTO medicine_record_holds (owner_sub, kind, source_id, date, product, unit, held_until, created_at)
					VALUES ('o', 'ACQUISITION', 'm0', '` + ts + `', 'Oxalsäure', 'ml', '2032-01-01T00:00:00.000Z', '` + ts + `')`,
				`INSERT INTO honey_lots (id, owner_sub, lot_number, honey_type, harvest_date, quantity_kg, created_at, updated_at)
					VALUES ('l1', 'o', '2026-FT-01', 'Frühtracht', '` + ts + `', 10, '` + ts + `', '` + ts + `')`,
			} {
				if _, err := db.Exec(q); err != nil {
					t.Fatalf("%s: %v", q, err)
				}
			}
			_ = db.Close()
			s := open(t, path)
			if v := userVersion(t, s); v != latest(t) {
				t.Fatalf("user_version %d", v)
			}
			for table, want := range map[string]int{"stock_items": 1, "stock_movements": 1, "medicine_record_holds": 1, "honey_lots": 1, "attachments": 0} {
				if n := countRows(t, s, table); n != want {
					t.Errorf("%s: %d rows", table, n)
				}
			}
			noForeignKeyErrors(t, s)
			sum := strings.Repeat("a", 64)
			if _, err := s.db.Exec(`INSERT INTO attachments (id, owner_sub, sha256, name, type, size, target_kind, target_id, protected, created_at)
				VALUES ('a1', 'o', ?, 'Rechnung.pdf', 'application/pdf', 5, 'movement', 'm1', 1, ?)`, sum, ts); err != nil {
				t.Fatal(err)
			}
			_, err = s.db.Exec(`UPDATE attachments SET name = 'x' WHERE id = 'a1'`)
			if err == nil || !strings.Contains(err.Error(), "attachment_protected") {
				t.Fatalf("update of a protected receipt: %v", err)
			}
			if _, err := s.db.Exec(`INSERT INTO attachments (id, owner_sub, sha256, name, type, size, target_kind, target_id, created_at)
				VALUES ('a2', 'o', ?, 'x', 'application/pdf', 5, 'sale_line', 'm1', ?)`, sum, ts); err == nil {
				t.Fatal("unknown target kind taken")
			}
		})
	}
}

// receipt is a receipt of 5 bytes with content sum.
func receipt(name, sum string) Attachment {
	return Attachment{SHA256: sum, Name: name, Type: "application/pdf", Size: 5}
}

var bigQuota = AttachmentQuota{Owner: 1 << 40, Module: 1 << 40}

func sumOf(c byte) string { return strings.Repeat(string(c), 64) }

// TestAttachments: a purchase of a veterinary medicine gets a protected
// receipt, working material an unprotected one; targets of others and
// unknown ones are ErrNotFound alike; the limits per target and the
// quotas hold.
func TestAttachments(t *testing.T) {
	ctx := context.Background()
	f, _, med := stock(t)
	s := f.s
	day := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	purchase, err := s.CreateStockMovement(ctx, f.owner, med.ID, StockMovement{Type: MovementPurchase, Quantity: 100, Date: day,
		Supplier: ref("Apotheke"), LotNumber: ref("L1")})
	if err != nil {
		t.Fatal(err)
	}
	glass, err := s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: "Glas", Category: "PACKAGING", Unit: "pcs"}})
	if err != nil {
		t.Fatal(err)
	}
	glasses, err := s.CreateStockMovement(ctx, f.owner, glass.ID, StockMovement{Type: MovementPurchase, Quantity: 10, Date: day})
	if err != nil {
		t.Fatal(err)
	}

	prot, err := s.CreateAttachment(ctx, f.owner, TargetMovement, purchase.ID, receipt("Rechnung.pdf", sumOf('a')), bigQuota)
	if err != nil || !prot.Protected || prot.ID == "" || prot.TargetID != purchase.ID {
		t.Fatalf("receipt of the purchase: %+v %v", prot, err)
	}
	free, err := s.CreateAttachment(ctx, f.owner, TargetMovement, glasses.ID, receipt("Lieferschein.pdf", sumOf('b')), bigQuota)
	if err != nil || free.Protected {
		t.Fatalf("receipt of the glasses: %+v %v", free, err)
	}
	for _, tc := range []struct {
		name       string
		actor      Actor
		kind, id   string
		wantErr    error
		attachment string
	}{
		{"other keeper", f.otherOwner, TargetMovement, purchase.ID, ErrNotFound, prot.ID},
		{"helper of the apiary", f.editor, TargetMovement, purchase.ID, ErrNotFound, prot.ID},
		{"unknown movement", f.owner, TargetMovement, "nope", ErrNotFound, prot.ID},
		{"wrong kind", f.owner, TargetLot, purchase.ID, ErrNotFound, prot.ID},
		{"unknown kind", f.owner, "sale", purchase.ID, ErrNotFound, prot.ID},
		{"other target", f.owner, TargetMovement, glasses.ID, ErrNotFound, prot.ID},
	} {
		if _, err := s.Attachment(ctx, tc.actor, tc.kind, tc.id, tc.attachment); !errors.Is(err, tc.wantErr) {
			t.Errorf("%s: get %v", tc.name, err)
		}
		if err := s.DeleteAttachment(ctx, tc.actor, tc.kind, tc.id, tc.attachment); !errors.Is(err, tc.wantErr) {
			t.Errorf("%s: delete %v", tc.name, err)
		}
		if tc.id == glasses.ID {
			continue
		}
		if _, err := s.Attachments(ctx, tc.actor, tc.kind, tc.id); !errors.Is(err, tc.wantErr) {
			t.Errorf("%s: list %v", tc.name, err)
		}
		if _, err := s.CreateAttachment(ctx, tc.actor, tc.kind, tc.id, receipt("x", sumOf('c')), bigQuota); !errors.Is(err, tc.wantErr) {
			t.Errorf("%s: create %v", tc.name, err)
		}
	}
	list, err := s.Attachments(ctx, f.owner, TargetMovement, purchase.ID)
	if err != nil || len(list) != 1 || list[0].Name != "Rechnung.pdf" || list[0].SHA256 != sumOf('a') {
		t.Fatalf("list: %+v %v", list, err)
	}
	if err := s.DeleteAttachment(ctx, f.owner, TargetMovement, purchase.ID, prot.ID); !errors.Is(err, ErrAttachmentProtected) {
		t.Fatalf("delete of a protected receipt: %v", err)
	}
	// The trigger holds without the check of the store, too.
	if _, err := s.db.Exec(`DELETE FROM attachments WHERE id = ?`, prot.ID); err == nil || !strings.Contains(err.Error(), "attachment_protected") {
		t.Fatalf("delete past the store: %v", err)
	}

	// Quotas: owner and module, the sum of the sizes of the rows.
	small := AttachmentQuota{Owner: 15, Module: 1 << 40}
	if _, err := s.CreateAttachment(ctx, f.owner, TargetMovement, glasses.ID, receipt("y", sumOf('b')), small); err != nil {
		t.Fatalf("up to the quota of the owner: %v", err)
	}
	if _, err := s.CreateAttachment(ctx, f.owner, TargetMovement, glasses.ID, receipt("y", sumOf('b')), small); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("over the quota of the owner: %v", err)
	}
	if _, err := s.CreateAttachment(ctx, f.owner, TargetMovement, glasses.ID, receipt("y", sumOf('b')), AttachmentQuota{Owner: 1 << 40, Module: 19}); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("over the quota of the module: %v", err)
	}
	for i := 2; i < MaxAttachmentsPerTarget; i++ {
		if _, err := s.CreateAttachment(ctx, f.owner, TargetMovement, glasses.ID, receipt("z", sumOf('d')), bigQuota); err != nil {
			t.Fatalf("receipt %d: %v", i+1, err)
		}
	}
	if _, err := s.CreateAttachment(ctx, f.owner, TargetMovement, glasses.ID, receipt("z", sumOf('d')), bigQuota); !errors.Is(err, ErrAttachmentLimit) {
		t.Fatalf("receipt %d: %v", MaxAttachmentsPerTarget+1, err)
	}
	if err := s.DeleteAttachment(ctx, f.owner, TargetMovement, glasses.ID, free.ID); err != nil {
		t.Fatal(err)
	}
	// 'b' is still used by "y", 'd' everywhere: nothing to collect yet.
	if sums, err := s.DeleteUnreferencedBlobs(ctx); err != nil || len(sums) != 0 {
		t.Fatalf("unreferenced: %v %v", sums, err)
	}
	if n := countRows(t, s, "attachment_orphans"); n != 0 {
		t.Fatalf("%d orphans left", n)
	}
}

// TestAttachmentsGoWithTheirTarget: deleting a lot, a filling (its
// PRODUCTION movement) or erasing the keeper takes the unprotected
// receipts along; protected ones stay held after the erase until the
// hold ends; the hashes come back once, and only when no other row (also
// of another keeper) uses them.
func TestAttachmentsGoWithTheirTarget(t *testing.T) {
	ctx := context.Background()
	f := newFillingFixture(t)
	s := f.s
	lot, _, err := f.fill(2)
	if err != nil {
		t.Fatal(err)
	}
	var production string
	if err := s.db.QueryRow(`SELECT id FROM stock_movements WHERE filling_id = ? AND type = 'PRODUCTION'`, lot.Fillings[0].ID).Scan(&production); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAttachment(ctx, f.owner, TargetMovement, production, receipt("Etikett.pdf", sumOf('1')), bigQuota); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteFilling(ctx, f.owner, lot.Fillings[0].ID); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, "attachments"); n != 0 {
		t.Fatalf("%d receipts left after the filling", n)
	}
	if sums, err := s.DeleteUnreferencedBlobs(ctx); err != nil || !slices.Equal(sums, []string{sumOf('1')}) {
		t.Fatalf("after the filling: %v %v", sums, err)
	}

	second, err := s.CreateHoneyLot(ctx, f.owner, HoneyLot{LotNumber: "2026-FT-09", HoneyType: "Frühtracht", HarvestDate: f.fillDate, QuantityKg: 3}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAttachment(ctx, f.owner, TargetLot, second.ID, receipt("Befund.pdf", sumOf('2')), bigQuota); err != nil {
		t.Fatal(err)
	}
	// Another keeper has the same content.
	glass, err := s.CreateStockItem(ctx, f.otherOwner, NewStockItem{StockItem: StockItem{Name: "Glas", Category: "PACKAGING", Unit: "pcs"}})
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.CreateStockMovement(ctx, f.otherOwner, glass.ID, StockMovement{Type: MovementPurchase, Quantity: 1, Date: f.fillDate})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAttachment(ctx, f.otherOwner, TargetMovement, m.ID, receipt("Befund.pdf", sumOf('2')), bigQuota); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteHoneyLot(ctx, f.owner, second.ID); err != nil {
		t.Fatal(err)
	}
	if sums, err := s.DeleteUnreferencedBlobs(ctx); err != nil || len(sums) != 0 {
		t.Fatalf("content of the other keeper: %v %v", sums, err)
	}
	if has, err := s.HasBlob(ctx, sumOf('2')); err != nil || !has {
		t.Fatalf("has blob: %v %v", has, err)
	}
	if n := countRows(t, s, "attachments WHERE owner_sub = 'o'"); n != 0 {
		t.Fatalf("%d receipts of the lot left", n)
	}
}

// TestEraseAndPurgeAttachments: /vos/erase leaves the receipt of a
// purchase of a veterinary medicine held, unchanged, and takes the
// receipt of a lot; the export marks the held one; the purge after the
// hold deletes hold, receipt and hands out the hash.
func TestEraseAndPurgeAttachments(t *testing.T) {
	ctx := context.Background()
	f, _, med := stock(t)
	s := f.s
	day := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	purchase, err := s.CreateStockMovement(ctx, f.owner, med.ID, StockMovement{Type: MovementPurchase, Quantity: 100, Date: day,
		Supplier: ref("Apotheke"), LotNumber: ref("L1")})
	if err != nil {
		t.Fatal(err)
	}
	prot, err := s.CreateAttachment(ctx, f.owner, TargetMovement, purchase.ID, receipt("Rechnung.pdf", sumOf('a')), bigQuota)
	if err != nil {
		t.Fatal(err)
	}
	lot, err := s.CreateHoneyLot(ctx, f.owner, HoneyLot{LotNumber: "2026-FT-01", HoneyType: "Frühtracht", HarvestDate: day, QuantityKg: 3}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAttachment(ctx, f.owner, TargetLot, lot.ID, receipt("Befund.pdf", sumOf('b')), bigQuota); err != nil {
		t.Fatal(err)
	}
	if err := s.Erase(ctx, f.owner.Sub); err != nil {
		t.Fatal(err)
	}
	noForeignKeyErrors(t, s)
	ex, err := s.Export(ctx, f.owner.Sub)
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.Attachments) != 1 || ex.Attachments[0].ID != prot.ID || !ex.Attachments[0].Held || ex.Attachments[0].TargetID != purchase.ID {
		t.Fatalf("after the erase: %+v", ex.Attachments)
	}
	if a, err := s.ExportAttachment(ctx, f.owner.Sub, prot.ID); err != nil || a.SHA256 != sumOf('a') {
		t.Fatalf("export file: %+v %v", a, err)
	}
	if _, err := s.ExportAttachment(ctx, f.otherOwner.Sub, prot.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("export file for another subject: %v", err)
	}
	if sums, err := s.DeleteUnreferencedBlobs(ctx); err != nil || !slices.Equal(sums, []string{sumOf('b')}) {
		t.Fatalf("after the erase: %v %v", sums, err)
	}
	// Before the end of the hold nothing changes.
	if _, err := s.PurgeHolds(ctx); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, "attachments"); n != 1 {
		t.Fatalf("%d receipts during the hold", n)
	}
	*f.now = time.Date(2033, 1, 1, 0, 0, 0, 0, time.UTC)
	if n, err := s.PurgeHolds(ctx); err != nil || n != 1 {
		t.Fatalf("purge: %d %v", n, err)
	}
	if n := countRows(t, s, "attachments"); n != 0 {
		t.Fatalf("%d receipts after the hold", n)
	}
	if sums, err := s.DeleteUnreferencedBlobs(ctx); err != nil || !slices.Equal(sums, []string{sumOf('a')}) {
		t.Fatalf("after the hold: %v %v", sums, err)
	}
	noForeignKeyErrors(t, s)
}

// TestEraseAfterTheHold: a receipt of a purchase whose record is past its
// hold goes with the erase; nothing holds it.
func TestEraseAfterTheHold(t *testing.T) {
	ctx := context.Background()
	f, _, med := stock(t)
	s := f.s
	purchase, err := s.CreateStockMovement(ctx, f.owner, med.ID, StockMovement{Type: MovementPurchase, Quantity: 100,
		Date: time.Date(2019, 9, 1, 10, 0, 0, 0, time.UTC), Supplier: ref("Apotheke"), LotNumber: ref("L1")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAttachment(ctx, f.owner, TargetMovement, purchase.ID, receipt("Rechnung.pdf", sumOf('a')), bigQuota); err != nil {
		t.Fatal(err)
	}
	if err := s.Erase(ctx, f.owner.Sub); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, "attachments"); n != 0 {
		t.Fatalf("%d receipts left", n)
	}
}
