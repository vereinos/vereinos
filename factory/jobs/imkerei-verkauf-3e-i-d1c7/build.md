## Runde 1
Status: FERTIG
Commits: 77538fe imkerei: sales backend with customers and reversals (3e-i)
(vorher `git merge main`: Fast-forward auf 56a36af)

Geändert:
- `modules/imkerei/internal/store/migrations/0018_sales.sql` – Preise/Satz an `stock_items`, `customers`, `sales`, `sale_lines`, `sales_settings`, `sale_customers`, `stock_movements.sale_line_id`; Trigger gegen `UPDATE` und `DELETE` vor `retain_until`.
- `modules/imkerei/internal/store/migrations/0016_containers.sql`, `0017_attachments.sql` – **Platzhalter** (`SELECT 1;`), damit die Nummerierung lückenlos ist und 0018 auf diesem Branch läuft; siehe Hinweise.
- `internal/store/sales.go` – Verkauf, FIFO-Verteilung, Belegnummer, Frist, Storno, Summen mit Überlaufprüfung, Verkaufsteil der Rückverfolgung, Fristlauf, Export-Teil.
- `internal/store/customers.go` – Kunden: CRUD, Löschung mit Antwort zu Käufer-Kopien, Export, `DeleteAfter`.
- `internal/store/inventory.go` – Bewegungen tragen `SaleID` (aus `sale_line_id`).
- `internal/store/members.go` – Export (`SalesSettings`, `Sales`, `Customers`), Erase löscht `customers` (mit Verknüpfungen) und `sales_settings`; Verkäufe bleiben.
- `internal/store/honey.go` – Kommentar zu `Trace` (Verkäufe in `SaleTrace`).
- `internal/api/sales.go` – alle Routen von Verkauf und Kunden, `405` für `PATCH`/`DELETE /api/sales/{id}`.
- `internal/api/server.go` – `RightSales`, Store-Interface, Routen über `apiRight(RightSales, …)` (nicht in `helperRoutes`).
- `internal/api/apiaries.go` – `fail` kennt `*store.SaleError` (400/409).
- `internal/api/vos.go` – Export, `retained: ["sales"]`, sechs Records (siehe Hinweise), Kategorien von `stock_items`/`stock_movements` ergänzt.
- `internal/api/inventory.go`, `honey.go` – `saleId` an Bewegungen, Kommentare.
- `internal/ui/salescsv.go` – Verkaufs-CSV de/en (BOM, CRLF, `csvText`).
- `cmd/imkerei/main.go` – `PurgeSales` im Fristlauf (beim Start und stündlich, nur Anzahlen ins Log).
- `module.json` – Recht `imkerei.verkauf` mit Namen, im Rollenvorschlag `imker`, nicht in `guest_rights`; Version 2026.11.16. `packaging/module-images.json` hat keinen `imkerei`-Eintrag (nichts zu entfernen).
- Tests: `store/sales_test.go` (FIFO-Tabelle, Fristen, Summen, Fristlauf, Migration 0018), `api/sales_test.go` (AK 2–12), `cmd/imkerei/main_test.go`; angepasst: `store_test.go` (18 Migrationen), `members_test.go` (`laterColumns`), `vos_test.go` (leerer Export, `failingStore`), `mcptool_test.go` (Version), Golden-Dateien `testdata/vos-export*.json` (nur die drei neuen Schlüssel).
- Kern-Tests, die das Imkerei-Manifest lesen: `core/internal/manifest/rolehints_test.go`, `core/internal/roles/catalog_test.go`, `core/internal/roles/http_test.go`, `core/internal/supervisor/catalog_test.go` (ein Recht mehr).
- Doku: README-Abschnitt „Verkauf“ und Datenarten, `docs/datenschutz/imkerei.md` (Zeilen, R12-Rollen, Auskunft/Löschung), `docs/konzept-imkerei-etappe3.md` Abschnitt 10 (Vereinfachung 2026-11-19, Jobfolge 3e-i/ii/iii).

Prüfungen: ./scripts/check – grün („all checks passed“, keine Go-Tests übersprungen). Der Teil `web` meldet „übersprungen (pnpm/node_modules fehlt)“ – dieser Job ändert die Oberfläche nicht.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abhängigkeit Migrationen:** Auf diesem Branch stehen Platzhalter `0016_containers.sql` und `0017_attachments.sql` mit denselben Dateinamen wie in den Jobs imkerei-gebinde und imkerei-belege. Beim Merge mit main (nachdem beide gemergt sind) gibt es einen add/add-Konflikt: **immer die Datei von main nehmen**. Danach: `TestMigrations` will 18, `laterColumns` in `store/members_test.go` und die `failingStore`-Methoden in `api/vos_test.go` bekommen dort ggf. auch Einträge der anderen Jobs (beide Seiten behalten). 0018 läuft mit `foreign_keys=ON` (heutiger Lauf) grün; mit der Umstellung auf `foreign_keys=OFF` aus 0016 ebenso (nur `CREATE`/`ALTER ADD COLUMN` mit `NULL`-Vorgabe, Trigger). `TestMigration0018` baut eine Datenbank auf Stand 17 und prüft Trigger und `foreign_key_check`.
- **`client_hash`** (neue Spalte, nicht in der Spec): SHA-256 der normalisierten Anfrage, damit „gleicher Inhalt → 200, anderer → 409“ auch bei FIFO-Aufteilung sicher entscheidbar ist. CHECK: `client_id` und `client_hash` nur zusammen.
- **`sale_lines.unit`** (Kopie, nicht in der Spec): Ohne Einheit ist die Menge eines `g`/`ml`-Postens nach dem Löschen des Postens nicht lesbar.
- **FK:** `sale_lines.sale_id → sales` ohne `ON DELETE` (der Fristlauf löscht erst die Positionen); `reverses_sale_id` ohne FK, weil das Original früher ablaufen kann als das Storno. Keine FK auf `customers`/`stock_items`.
- **Trigger und Uhr:** Die Trigger vergleichen mit `date('now')` der Datenbank; der Fristlauf löscht nur, was vor `min(heute in VOS_TIMEZONE, date('now'))` abgelaufen ist, damit eine vorgehende Uhr nie einen `ABORT` auslöst.
- **Records:** Vier Datenarten (`sales` anonym, `sales.buyer` Käufer-Kopie, `customers`, `sales_settings`) mit beiden Fristen; dazu `sale_lines` und `sale_customers`, weil `TestVosRecords` jede Tabelle verlangt.
- **Fristlauf** läuft im bestehenden Takt (beim Start und stündlich) statt täglich – strenger als die Spec, ohne Mehraufwand.
- **Datum** prüft Kalendertage in `VOS_TIMEZONE` (heute bis heute − 14), damit ein Offline-Gerät mit leicht vorgehender Uhr nicht scheitert.
- `stockItemJSON.salePriceGross`/`vatRate` (Stockkarte-Form im Lager) bleiben `null` und `400` beim Setzen; Preise laufen über `/api/sales/products`. Die Oberfläche in 3e-ii entscheidet, ob das Lager sie anzeigt.
- Ein Konto mit nur `imkerei.verkauf` erreicht alle Verkaufsrouten, aber nicht `GET /api/me` (braucht „lesen“) – für 3e-ii relevant, falls die Oberfläche ohne Leserecht starten soll.

## Merge mit main (nach 3d)
Status: FERTIG
Commits: 7d04469 Merge branch 'main' into factory/imkerei-verkauf-3e-i-d1c7
Geändert:
- migrations/0016_containers.sql, 0017_attachments.sql: Fassung von main übernommen (Platzhalter verworfen); 0018_sales.sql unverändert.
- module.json, mcptool_test.go: Version 2026.11.16; Rechte (`imkerei.verkauf`) und Manifest beider Seiten erhalten.
- store_test.go: TestMigrations erwartet 18; TestMigration0016/0017/0018 grün mit echten 0016/0017 und migrateOne (foreign_keys=OFF + foreign_key_check).
- server.go: Verkaufs-/Kunden-Routen und Beleg-Routen nebeneinander; `POST /api/sales/{id}/reverse` nutzt jetzt `apiWith(RightSales, bodyOptional, …)` (main hat `noBody bool` durch `bodyKind` ersetzt).
- vos.go: Export mit `attachments` (+ `files`) und `salesSettings`/`sales`/`customers`; Erase-Kommentar vereint; `/vos/records` enthält alle Datenarten beider Jobs (attachments, attachment_orphans, sales, sales.buyer, sale_lines, customers, sale_customers, sales_settings); `stock_items`-Beschreibung nennt Gebinde und Verkaufspreis/Steuersatz.
- store/members.go: Export lädt Belege und Verkäufe; Erase löscht customers/sales_settings und danach freie Belege (`deleteFreeAttachments`).
- store/inventory.go: StockMovement hat `SaleID` und `Attachments`; Spalten und Scan entsprechend.
- cmd/imkerei/main.go: purger-Interface mit `CollectFiles` und `PurgeSales`, `modulePurger` aus main.
- vos_test.go, testdata/vos-export*.json: `attachments` vor den Verkaufsfeldern, `files` am Ende; `go test -update` erzeugt identische Goldens.
- docs/datenschutz/imkerei.md: Auskunft und Löschung nennen Belege und Verkäufe/Kunden.
Prüfungen: ./scripts/check – grün (skipped 0)
Hinweise für Reviewer: Reihenfolge im Export ist keeperProfile, attachments, salesSettings, sales, customers. Verkaufs-Bewegungen können nun ebenfalls Belege tragen (Zielart `movement`), das war bisher nicht ausgeschlossen und ist unverändert.
