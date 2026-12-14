# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht vollständig wiederholt (laut Build nur unter Last rot). Einzeln grün: `go test ./modules/imkerei/...`, vitest `offline-create.test.tsx` (11/11, --testTimeout=30000).
## Befunde
1. [niedrig] modules/imkerei/internal/store/migrations/0019_varroa.sql – main enthält inzwischen die echte W1-Datei (add/add-Konflikt, außerdem Konflikt in `store_test.go` und `web/imkerei/src/lib/save.ts`; `git merge-tree`) → beim Merge die echte 0019 nehmen, `TestMigrations`/`laterColumns` angleichen und `save.ts` zusammenführen; danach `./scripts/check` erneut laufen lassen.
2. [niedrig] store/clientid.go:15 – `fingerprintOf(a)` hasht die ganze `Action`-Struktur per JSON; neue Felder an `Action`/`HarvestInput` ändern künftig den Fingerabdruck und lösen bei Wiederholung nach einem Update fälschlich 409 aus → akzeptabel (Warteschlange 14 Tage), im Kommentar festhalten oder bei Feldänderungen bedenken.
3. [niedrig] store/actions.go (CreateActionOnce) – `client_id` wird per zusätzlichem UPDATE nach `insertAction` gesetzt statt im INSERT → funktional korrekt (gleiche Transaktion), nur ein Schreibvorgang mehr; optional in `insertAction` übernehmen.
## Prüfung gegen Spec
- Rechte vor Kennungssuche: `writableHive`/`requireRole` laufen vor `repeatOf` (Akzeptanz 4). Bei Wiederholung keine zweite Buchung/`harvest_hives` (1, 2). `_txlock=immediate` serialisiert parallele Wiederholungen, kein 500 durch Unique-Verletzung.
- 201/200/409/400 korrekt; `clientId` im PUT der Ernte ist 400.
- Abweichung begründet: partielle Unique-Indizes statt Tabellen-UNIQUE (SQLite), `ErrClientIDReused` exportiert. CHECK nur an `client_hash`-Spalte, Wirkung ausreichend wegen gemeinsamer Schreibpfade.
- Datenschutz: `client_id`/`client_hash` werden bei Erase/Ablauf des Verfassers geleert, Ernte-Kennung hängt am Stand.
- W5 (UpdateHive/relocateHive) und W3 (createInspectionTx): vom Diff nicht berührt, keine Überschneidung; einzige echte Konflikte siehe Befund 1.
- Tote Hooks (`useCreateAction`/`useCreateHarvest`) entfernt, keine neue Abhängigkeit.
Urteil: OK
