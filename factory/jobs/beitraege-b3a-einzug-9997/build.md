## Runde 1
Status: FERTIG
Commits: 50565dfb beitraege: collections with pain.008 file, bank days and restore lock
Geändert:
- `modules/beitraege/internal/sepa/` (neu): `bankdays.go` (TARGET2-Schließtage nur in `IsBankDay`, Osterformel, `EarliestCollection`), `translit.go` (SEPA-Zeichensatz, ä→ae, ß→ss, &→+, Akzente weg, Rest →`.`, Kürzen auf 70/140), `ids.go` (`MsgID`/`EndToEndID` als HMAC-SHA256, 35 Hex-Zeichen), `pain008.go` (`encoding/xml`, eine `PmtInf`, CORE, RCUR, SLEV, NOTPROVIDED, `AmdmntInd` mit SMNDA/`OrgnlCdtrSchmeId`, A→B→A ignoriert, `NbOfTxs`/`CtrlSum` mit Überlaufprüfung, `MaxTransactions = 5000`, `MaxAmountCents`); Tests und 10 Golden-Files in `testdata/`.
- `internal/crypt/crypt.go`: neuer abgeleiteter Schlüssel `beitraege sepa ids v1` (`SEPAIDKey`).
- `internal/store/migrations/0006_collections.sql`: `collections`, `collection_items`, `collection_item_charges` (STRICT), `settings.restore_ack`, Trigger (unveränderlich außer Zustand entlang CREATED→SUBMITTED|DISCARDED, SUBMITTED→BOOKED|REJECTED und `*_by_sub`→NULL; Löschen erst nach `retain_until`).
- `internal/store/collections.go` (neu): Auswahl, Vorschau, Anlegen, Liste/Detail, Datei (Neuerzeugung + Hash + `FILE_DOWNLOADED` in einer Transaktion), Zustände, `checkNotInCollection`, `PurgeCollections`; `collections_data.go` (Export/Erase-Helfer); `restore.go` (Restore-Markierung, fail closed, `AckRestore`).
- `internal/store/audit.go`: Aktionen `STATE_CHANGED`, `FILE_DOWNLOADED`, `CREDITOR_CONFIRMED`, `RESTORE_ACK`; `store.go`: `Options.RestoredAtFile`; `charges.go`: Storno/Korrektur → `ErrChargeInCollection` (je eine Zeile); `subjects.go`: Export (Member `collection_items`, Konto `collections_written`), Konto-Erase leert `created_by_sub`/`state_by_sub`, Member-Erase meldet `collection_items` als retained.
- `internal/api/collections.go` (neu) + `server.go` (7 Routen, Fehlercodes), `handlers.go` (`GET /api/settings` mit `restore`), `records.go` (Records `collections`, `collection_items`, `collection_file`, Audit-Text).
- `cmd/beitraege/main.go`: `VOS_RESTORED_AT_FILE`, Fristlauf `PurgeCollections`.
- `scripts/xsdcheck-pain008` (neu, nur Docker, Exit 0/1/2), in `scripts/check` nur bei shellcheck eingetragen.
- `docs/datenschutz/beitraege.md` (Records, Fristen, Restore-Sperre, Audit-Aktionen, „Prüfpunkt R4“), `modules/beitraege/README.md` (Routen, Restore-Sperre, VM-Schnappschüsse, xsdcheck), `module.json` Version `2026.11.9` (Rechte unverändert).
Prüfungen:
- `./scripts/check` im Worktree – **rot, nur wegen der Migrationslücke** (Festlegung des Orchestrators: 0006 ohne 0005 bis B4b-ii in main ist). `store.migrate` verlangt lückenlose Nummern, darum scheitert jedes `store.Open` in `internal/store` und `internal/api`: `store: migration migrations/0006_collections.sql is out of sequence` (FAIL nur in diesen beiden Paketen; alles andere grün, inkl. gofmt, vet, sepa, crypt, cmd, Manifeste, i18n, shellcheck). Keine 0005 im Branch angelegt.
- Gegenprobe: dieselbe Arbeitskopie außerhalb des Worktrees (Scratchpad) mit einer leeren Platzhalter-`0005_setup.sql` (`SELECT 1;`): `./scripts/check` → `✓ all checks passed` (web übersprungen, kein node_modules). Nach dem Merge von B4b-ii sollte der Branch ohne Änderung grün sein (Merge-Konflikte erwartbar in `store_test.go` TestSchema-Tabellenzahl, `module.json`, ggf. `handlers.go`/`api_test.go`).
- `scripts/xsdcheck-pain008` → Exit 0, alle 11 Dateien „validates“ (10 aus `internal/sepa/testdata/`, dazu `internal/api/testdata/collection.xml`, der Download-Golden-Fall). Absichtlich kaputte Datei (`<MsgId>` entfernt, `.cache/xsdbroken/broken.xml`): „Element CreDtTm: This element is not expected. Expected is MsgId“ → Exit 1. Datei außerhalb des Repos → Exit 2. XSD-SHA-256 `7edf4e4c…10f5ba`, Image `alpine:3@sha256:71e9b7ba…`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Migration heißt `0006_collections.sql` (Spec nennt 0005; Orchestrator-Festlegung). `TestMigration0006` baut eine B2b-Datenbank aus 0001–0004 mit Mandat, Gläubiger und Sollposten und startet dann mit allen Migrationen.
- Kein Fremdschlüssel von `collection_items.mandate_id` auf `mandates` und von `collection_item_charges.charge_id` auf `charges`: Mandate (14 Monate) und Sollposten-Schlüssel können vor dem Lauf (Jahresende + 8 Jahre) gelöscht werden; sonst bräche der Fristlauf.
- Auslegungen (auch als Fragen in „Prüfpunkt R4“):
  - `mandate_expired` prüft `MandateExpiresOn < Ausführungstag` statt `< heute` – strenger, schließt „heute“ ein (ein Einzug nach Verfall wäre ungültig).
  - `credit`: Guthaben wird nie verrechnet. Deckt das Guthaben (negative Schlüssel der Zahler des Mandats) das Offene ganz (Summe ≤ 0), wird das Mandat mit `credit` übersprungen; sonst wird das volle Offene eingezogen.
  - `no_payer` = keine Zahler-Zeile; Überweiser fehlen still (wie die Spec sagt).
  - Ein beendetes oder gelöschtes Mandat (bzw. ein verschwundener Sollposten) beim Download ergibt `409 file_changed`.
  - Ohne `VOS_RESTORED_AT_FILE` (Entwicklung) gibt es keine Sperre, mit Warnung im Log; ist die Variable gesetzt, sperren fehlende Datei, Müll und > 128 Byte (fail closed). Eine kaputte Markierung lässt sich nicht bestätigen (muss der Supervisor/Admin richten).
  - Download ab `SUBMITTED` (und `DISCARDED`) → `409 invalid_state`; Restore-Ack ohne Markierung → `400 invalid` (daher `want 400` im Rollen-Tabellentest).
- `file_sha256_hint` liefert den i18n-Schlüssel `collections.compareHash`; der Text kommt mit der Oberfläche (B5, `web/` nicht im Umfang).
- Golden-Files neu schreiben: `go test ./modules/beitraege/internal/sepa -run TestGolden -update` bzw. `./internal/api -run TestCollectionDownload -update`. Der API-Golden-Fall hängt an Uhr und gezählten IDs von `collectionEnv`.
- Das ISO-XSD trägt im Kopf selbst keinen SWIFT-Hinweis; laut Spec gelten Nutzungsbedingungen, darum nicht in Git.

## Merge mit main
Status: FERTIG
Commits: ea0e982b Merge main into factory/beitraege-b3a-einzug-9997
Konflikte (main hatte B4b-ii gemergt: Einrichtungs-Assistent):
- `modules/beitraege/module.json`: Version 2026.11.9 (diese Seite), `provides.setup` von main bleibt.
- `modules/beitraege/README.md`: Rechte-Absatz vereint – `GET`/`PUT /api/setup` mit `beitraege.einrichten` und Einzugsläufe mit `beitraege.einziehen`.
- `modules/beitraege/internal/api/server.go`: nur der Kommentar über `routes()` stand im Konflikt; neu formuliert mit Einrichtung und Einzugsläufen. Routen beider Seiten (`/vos/setup`, `/api/setup`, `/api/collections…`) sind drin.
- `modules/beitraege/internal/api/api_test.go`: roleCases hängt `setupRoleCases()` und `collectionRoleCases()` an.
- `modules/beitraege/internal/store/store_test.go`: TestSchema prüft `0005_setup.sql` und `0006_collections.sql`, Tabelle `setup` plus drei Einzugstabellen, zusammen 17.
Settings passen zusammen: `0005_setup.sql` ergänzt `settings.saved_at`, `0006_collections.sql` `settings.restore_ack`. `PutSettings` setzt nur `saved_at` und lässt `restore_ack` stehen; die Restore-Bestätigung legt eine fehlende Settings-Zeile mit Standardwerten ohne `saved_at` an, zählt im Assistenten also nicht als „Einstellungen gespeichert“ – genau die Semantik, die B4b-ii für solche Zeilen vorsieht. `getSettings` liest weiterhin nur die vier Felder.
Prüfungen: ./scripts/check – grün; scripts/xsdcheck-pain008 – grün; ./scripts/browsercheck --module beitraege – grün (32/32, inkl. beitraege/einrichtung).
Hinweise für Reviewer: Der Einrichtungs-Assistent (aus main unverändert) kennt Einzugsläufe nicht als Schritt; der Merge ergänzt dort nichts.

## Runde 2
Status: FERTIG
Commits: 9806ed0c beitraege: export holder debits, exact restore ack, narrower xsdcheck
Geändert:
- `modules/beitraege/internal/store/collections_data.go`: neue `CollectionHolderItemExport` und `collectionItemsOfHolder` (Datum, Zustand, Referenz, `••••last4`, Betrag des Postens, Namenskopie); die Mandatsauswahl `mandatesHeldBy` (`holder_member` ∪ `mandate_holds`) teilen sich Export und `memberInCollections`.
- `internal/store/subjects.go`: `MemberExport.CollectionItemsAsHolder` (`collection_items_as_holder`).
- `internal/store/restore.go`: Bestätigung und `restored_at` in `RFC3339Nano`, damit eine Markierung mit Sekundenbruchteilen nach dem Ack nicht gesperrt bleibt.
- `internal/store/collections_test.go`: `TestCollectionHolderSubjects` (Elternmandat: Elternteil sieht Einzug mit Namen, Kind nichts; nach Löschung `held: true` ohne Namen und `retained` mit `collection_items`; nach Löschen des Mandats nichts mehr); `TestRestoreLock` mit Bruchteil-Markierung (Ack ohne Bruchteil → invalid, mit Bruchteil → entsperrt; schlägt mit altem Code fehl).
- `internal/api/collections_test.go`: `collectionEnvClock` (Uhr verstellbar) und `TestCollectionCreditorChangedBeforeDownload` (PUT creditor nach Anlegen → `409 file_changed` ohne Datei und ohne `FILE_DOWNLOADED`; Folgelauf ohne `creditor_confirmed_at` → `409 creditor_unconfirmed`, mit → 201).
- `scripts/xsdcheck-pain008`: bindet nur `.cache/xsd/` und die Ordner der geprüften Dateien read-only ein (Wurzelordner abgelehnt), `libxml2`/`libxml2-utils` fest auf `2.13.9-r3` (Alpine 3.24.3 des gepinnten Images).
- `modules/beitraege/README.md`, `docs/datenschutz/beitraege.md`: Einbindung/Pinning; Auskunft für Kontoinhaber, `held`, Zuordnung nach Löschen des Mandats (14 Monate) nur noch über die Namenskopie und `••••1234`.
Prüfungen: ./scripts/check – grün; scripts/xsdcheck-pain008 – grün (11 Dateien), kaputte Datei → Exit 1, Datei außerhalb → Exit 2; im Container ist unter /src nur `.cache/xsd` und der Testdata-Ordner sichtbar.
Review-Punkte:
- Security 1 (mittel, Export Kontoinhaber): behoben. Abweichung: Bei Zuordnung nur über `mandate_holds` (nach Löschung des Mitglieds) fehlt der Name (`holder_name: null`, `held: true`), weil `mandate_holds` auch Zahler widerrufener Mandate enthält und das Modul dort nicht mehr erkennt, ob die Namenskopie die des Mitglieds ist – sonst ginge der Name eines Dritten heraus. Gleiches Vorgehen wie der Mandats-Export (`held: true`, nur Referenz und `••••1234`).
- Security 2 (Gläubiger-Änderung vor Download): behoben (Test).
- Security 3 (xsdcheck): behoben.
- Code 1 (restore RFC3339Nano): behoben, Test mit Bruchteil.
- Code 2 (N+1 in buildFile): nicht übernommen – nicht klein (zwei Abfragen bündeln und dabei `ErrFileChanged` je Mandat/Sollposten erhalten), Reviewer sagt selbst „jetzt nicht nötig“.
- Code 3 (BOOKED ohne RETURN ungetestet): bleibt für B3a-2 (Buchen); der Zustand ist in B3a-1 nicht erreichbar.
- Code 4 (`mandate_expired` gegen Ausführungstag): keine Änderung, steht in „Prüfpunkt R4“.
Hinweise für Reviewer:
- Der Betrag in `collection_items_as_holder` ist der ganze Einzugsposten (die Belastung des Kontos), nicht der Anteil einzelner Sollposten.
- Der Versions-Pin von libxml2 bricht, wenn Alpine 3.24 das Paket ersetzt; dann Image-Digest und `LIBXML2` gemeinsam anheben (Kommentar im Skript, Exit 2).

## Runde 3
Status: FERTIG
Commits: aac20a0c beitraege: link held debits to erased account holders only
Geändert:
- `modules/beitraege/internal/store/migrations/0006_collections.sql` – `ALTER TABLE mandate_holds ADD COLUMN as_holder INTEGER NOT NULL DEFAULT 0 CHECK (as_holder IN (0, 1))` und Nachtrag für Altdaten (s. u.).
- `modules/beitraege/internal/store/subjects.go` – `EraseMember` schreibt `as_holder = l.holder` (bei Konflikt `max`, damit ein Holder-Eintrag nie auf 0 fällt).
- `modules/beitraege/internal/store/collections_data.go` – `mandatesHeldBy` nimmt aus `mandate_holds` nur `as_holder = 1` (gilt für Export und `memberInCollections`); `collectionItemsOfHolder` gibt die Namenskopie immer aus, `held` = `holder_member IS NOT member`; `HolderName` ist jetzt `string` statt `*string`.
- `modules/beitraege/internal/store/collections_test.go` – `TestCollectionHolderSubjects` erwartet nach dem Löschen den Namen; neu `TestCollectionRevokedPayerSubjects`; `TestMigration0006` prüft den Nachtrag.
- `modules/beitraege/internal/api/records.go`, `docs/datenschutz/beitraege.md` – `as_holder` beschrieben, Export nach dem Löschen, Altdaten.
Prüfungen: ./scripts/check – grün
Review-Punkte:
- review-security-2 Befund 1 (niedrig, `mandate_holds` enthält reine Zahler): behoben. Test `TestCollectionRevokedPayerSubjects`: X und Y zahlen über ein Mandat, nur Y hat einen Einzugsposten, Mandat widerrufen, X gelöscht → `collection_items_as_holder` leer, `collection_items` nicht in `retained`, Mandat weiter mit `held: true` (ohne Kontoinhaber-Daten); Y gelöscht → `collection_items` retained. Gelöschter Kontoinhaber sieht seine Posten mit Namen (`TestCollectionHolderSubjects`).
- Namenskopie: wird bei `as_holder` wieder ausgegeben. Sie ist immer eindeutig die des Mitglieds, weil `holder_member` nur beim Anlegen gesetzt und beim Löschen geleert wird (`ChangeMandate` ändert nur den Namen desselben Kontoinhabers); ein Fall „nicht eindeutig“ bleibt daher nicht übrig, das Feld kann nicht mehr `null` sein.
- Altdaten (Einträge aus B2a/B2b): Ein Zahler bekam einen Eintrag nur an einem `REVOKED`-Mandat, und `REVOKED` ist endgültig (Widerruf verlangt `ended_on IS NULL`, der Verfall prüft nur `ended_on IS NULL`). Einträge an nicht widerrufenen Mandaten sind also sicher Kontoinhaber-Einträge und bekommen in der Migration `as_holder = 1` – sonst würde für einen früher gelöschten Kontoinhaber eines weiter aktiven Mandats (dessen neue Einzugsposten seinen Namen kopieren) `collection_items` bei einer zweiten Löschung fehlen. An widerrufenen Mandaten ist es nicht unterscheidbar: bleibt 0 (konservativ, nichts zeigen). Dokumentiert in `docs/datenschutz/beitraege.md`.
Hinweise für Reviewer: `INSERT … SELECT … ON CONFLICT (member, mandate_id) DO UPDATE` – das `WHERE` im SELECT verhindert die bekannte SQLite-Mehrdeutigkeit. `holder_name` im Export ist nicht mehr nullable.
