## Runde 1
Status: FERTIG
Commits: 0540b5f imkerei: boxes and inspections with observations (1c-i)
Geändert:
- `internal/store/migrations/0003_inspections_boxes.sql` – Tabellen `boxes`, `inspections`, `inspection_observations` mit CHECKs, FK-Kaskade, `UNIQUE(hive_id, position)`, `UNIQUE(inspection_id, type)`, Indizes `(hive_id, date)`, `(status, date)`, `created_by_sub`.
- `internal/store/boxes.go` (neu) – `Box`, `ReplaceBoxes` (ID bleibt, wenn sie eine alte Zarge des Volks nennt; `addedAt` über ID, dann Position), Laden per `json_each` (konstante Abfragen).
- `internal/store/inspections.go` (neu) – `Inspection`, `Observation`, `Scores`; Create (Status aus Datum, `ErrIDTaken`), Get, Liste mit Filtern und `Due` (overdue/today), Update (Umzug nur mit Rolle an Ziel und gleichem Halter, `ErrInspectionOtherOwner`), Delete; `markOverdue` liest erst und schreibt nur bei Bedarf.
- `internal/store/hives.go` – `Hive.Boxes`, `Hive.Last` (Stats aus den letzten zwei COMPLETED per `row_number()`), `HiveFilter.WithBoxes`, `CreateHive` legt Zargen an, `ownersMatch` aus `sameOwner` herausgelöst.
- `internal/store/members.go` – `Reconcile` setzt `created_by_sub = NULL` für Durchsichten an Ständen verfallener Freigaben (`Reconciled.Unlinked`), `Export` mit Zargen, Durchsichten, `Authored`; `Erase` setzt die Verfasser-Kennung auf NULL.
- `internal/store/apiaries.go` – `querier` um `QueryContext` erweitert.
- `internal/api/framesizes.go` (neu) – 31 eingebaute Maße aus den drei Stockkarte-Migrationen, feste IDs `f5a1e000-0000-4000-8000-0000000000NN`, Zeitstempel = Migrationsdatum; `GET /api/frame-sizes`.
- `internal/api/boxes.go` (neu) – `isVariantCompatible`/`HIVE_SYSTEM_VARIANTS`, Prüfung der Zargen (≤ 20, Positionen einmalig, `frameSizeId` aus der Tabelle, Farbe, Pflichtfelder), `PUT /api/hives/{id}/boxes`.
- `internal/api/inspections.go` (neu) – Beobachtungen ↔ Typ/Wert-Zeilen (Typnamen wie `buildObservationRecords`), Validierung mit Obergrenzen, `score`, `createdByUserName` (Sitzung, sonst Verzeichnis, sonst null), alle Durchsicht-Endpunkte.
- `internal/api/hives.go` – `boxes` (POST speichert, PATCH prüft und ignoriert), `includeBoxes`, `lastInspection*`-Felder.
- `internal/api/server.go` – Routen, Store-Interface, PUT braucht wie POST/PATCH JSON und Größenlimit.
- `internal/api/apiaries.go` – `fail`: 409 für vergebene ID, 403 für Durchsicht-Umzug zu anderem Halter.
- `internal/api/vos.go` – Export mit `boxes`, `inspections` (`createdBySubject`), `authoredInspections`; Records `boxes`, `inspections`, `inspection_observations`.
- `internal/api/members.go` – Abgleich loggt zusätzlich `unlinked` (nur Anzahl).
- Tests: `api/inspections_test.go` (neu: Golden, Round-Trip, Validierung, Zargen, Status mit fester Uhr, Stats, IDOR, Verfasser, Export/Erase), `store/inspections_test.go` (neu: `TestMigration0003`, Store, Reconcile), erweitert `TestRoleMatrix`, `TestNoNamesInDatabase`, Log-Test, `TestMigrations` (Version 3); Golden-Dateien neu (`frame-sizes`, `boxes-put`, `hive-get-boxes`, `inspection-create`, `inspection-get`, `inspection-list`, `vos-export-inspections`) und angepasst (`hive-list`, `vos-export`, `vos-export-helper`).
- `README.md` – Abschnitte Zargen, Durchsichten, Verfasser; API-Tabelle, Rollen, Pflicht-Endpunkte, Datenarten. `module.json` unverändert.
Prüfungen: ./scripts/check – grün. Zusätzlich `go test -race -count=1 ./modules/imkerei/...` in `golang:1` (CGO_ENABLED=1) – grün; `GOOS=windows go build ./...` in `golang:1-alpine` – grün.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Liste der Völker ohne `includeBoxes`:** `boxes` fehlt jetzt (vorher `[]`), wie `hiveResponseSchema` in Stockkarte (optional); Golden `hive-list` entsprechend. Mit `includeBoxes=true` tragen die Zargen wie im Einzelabruf `frameSize` (eine Form für alle Antworten).
- **`lastInspection*` auch im Einzelabruf:** Die Spec nennt die Felder für Völker allgemein; `hiveJSON` ist eine Form für Liste und Detail, also kommen sie überall. Gezählt werden nur `COMPLETED` (Stockkarte-Liste nimmt alles außer `SCHEDULED`; Spec sagt `COMPLETED`).
- **Zargen-IDs:** Stockkarte vergibt bei `updateBoxes` immer neue IDs. Hier bleibt eine ID, wenn sie eine bisherige Zarge desselben Volks nennt (einmalig im Body), sonst neu – das löst Stockkartes Kollisionsgrund (fremde/doppelte IDs) und hält IDs für die Oberfläche stabil. Bei `POST /api/hives` werden IDs aus dem Body ignoriert.
- **Reihenfolge der Listen in `observations`:** `additionalObservations`/`reminderObservations` kommen in Enum-Reihenfolge zurück, Doppelte werden zusammengefasst (sonst `UNIQUE`-Verletzung). Der Round-Trip-Test sendet Enum-Reihenfolge.
- **Nachsicht bei `null`:** `additionalObservations: null`, `reminderObservations: null`, `variant: null`, `actions: null`, `weights: null` und fehlende Schlüssel in `score` gelten als nicht gesetzt (zod wäre strenger). `observations: null`, `isAllDay: null`, `date: null`, `hiveId: null` ergeben `400`.
- **`hiveId`-Filter auf fremdes Volk:** leere Liste (wie Stockkarte), kein `404`; `apiaryId`/`x-apiary-id` fremd dagegen `404` wie bei Völkern. `x-apiary-id` wirkt auch auf `status/overdue` und `status/due-today`, nicht auf Einzelabrufe (wie bei Völkern).
- **`409` bei vergebener ID** verrät, dass eine zufällige UUID existiert, auch an fremden Ständen (von der Spec so verlangt; Prüfung erst nach Rolle am Ziel-Volk).
- **`markOverdue`** ist global (wie Stockkartes Cron) und ändert `updated_at` nicht. Erst ein `SELECT … LIMIT 1`, damit Lesen im Normalfall nicht schreibt.
- **Verfasser bei entfernter Freigabe:** bleibt (Spec). Verlässt ein Helfer den Stand selbst (`members/me`), bleibt die Verknüpfung ebenfalls, bis zu seinem `/vos/erase`; der 30-Tage-Abgleich greift dann mangels Freigabe-Zeile nicht. Das entspricht dem Wortlaut der Spec, ist aber eine Lücke, die 1c-ii oder ein Folgejob schließen könnte.
- **PATCH ohne `observations`** schreibt die Beobachtungszeilen nicht neu (Vergleich vor dem Ersetzen).
- **DELETE-Antwort** ist `text/plain` mit dem Stockkarte-Text; NestJS schickt dort `text/html`.
- Fehlertexte nennen nur Felder; Ausnahme ist die Varianten-Meldung, die wie Stockkarte Positionen und den Enum-Wert der Hauptzarge nennt (kein Personenbezug). Validierungsfehler werden nie geloggt.

Status: OK

## Runde 2
Status: FERTIG
Commits: ea25ece imkerei: unlink missing inspection authors by subject
Geändert:
- `internal/store/migrations/0004_missing_authors.sql` (neu) – Tabelle `missing_authors(sub PRIMARY KEY, missing_since)`, seit wann eine Verfasser-Kennung fremder Durchsichten im Verzeichnis fehlt.
- `internal/store/members.go` – `Reconcile` löst die Verknüpfung über die Kennung statt über den heutigen Stand (`unlinkMissingAuthors`): Kandidaten sind `DISTINCT created_by_sub` von Durchsichten, deren Stand nicht dem Verfasser gehört; in Go mit `present` gefiltert. Fehlende bekommen beim ersten Fehlen eine Zeile (`INSERT OR IGNORE`; hat der Helfer noch eine Freigabe, zählt deren frühestes `missing_since`, damit Freigabe und Verknüpfung wie bisher im selben Schritt enden). Wieder vorhandene oder nicht mehr verknüpfte Kennungen verlieren die Zeile. Nach 30 Tagen und ohne Freigabe-Zeile: `created_by_sub = NULL` (nur an fremden Ständen) und die Zeile geht. Reihenfolge im Tx: Freigaben markieren → verfallene Freigaben löschen → Verfasser. `Erase` löscht auch `missing_authors`; `Export` liefert `AuthorMissingSince`. `memberSubs` nutzt das neue `querySubs`.
- `internal/api/vos.go` – Export-Feld `authorMissingSince` (Art. 15, die Zeile ist ein Datum über das Subject); Records: `inspections`-Löschfrist neu formuliert (nicht mehr „mit der Freigabe am Stand“), neuer Eintrag `missing_authors` (de/en).
- `README.md` – Verfasser-Abschnitt (Abgleich über die Kennung, Umzug/Verlassen/Entfernen, eigene Stände, fail closed), Datenarten-Tabelle (`inspections`, neue Zeile `missing_authors`), `/vos/export` und `/vos/erase`.
- Tests: `store/inspections_test.go` – `TestReconcileUnlinks` auf die neue Regel umgeschrieben (Helfer an zwei fremden Ständen, beide Verknüpfungen enden mit den Freigaben, die eigene des Halters bleibt); neu `TestReconcileAuthors` mit fester Uhr: Umzug des Volks in einen anderen Stand derselben Halterin, Verlassen (`LeaveApiary`, eigene Durchsicht am eigenen Stand bleibt verknüpft, Export zeigt `AuthorMissingSince`), Entfernen durch die Halterin (bleibt, solange im Verzeichnis, auch nach 60 Tagen; danach 30-Tage-Frist), Wiederauftauchen innerhalb der Frist (Zeile weg, Frist beginnt neu), Erase. Jeweils Grenze 30 Tage − 1 s / 30 Tage. `api/inspections_test.go` – `TestInspectionAuthor/left the apiary, stale directory` (über `members/me` und den echten Verzeichnis-Client: bei 500 des Kerns über 30 Tage wird nichts gelöst, erst mit frischem Verzeichnis); neu `TestInspectionScore` (subjective mit Score → `score` fehlt; data_driven → `score` mit Werten, `warnings:[]`, `confidence:0`; data_driven ohne Werte → fehlt; Umstellen auf data_driven zeigt die gespeicherten Werte). Mutationsprobe: ohne die `subjective`-Bedingung schlägt `TestInspectionScore` fehl. `TestMigrations` erwartet Version 4, die Migrationstests vergleichen mit der Zahl der Migrationsdateien; `dump` sortiert nach Spalte 1 (`missing_authors` hat kein `id`). Golden `vos-export*` um `"authorMissingSince": null` ergänzt, sonst unverändert.
Prüfungen: ./scripts/check – grün. Zusätzlich `go test -race -count=1 ./modules/imkerei/...` in `golang:1` (CGO_ENABLED=1, `docker run --rm`) – grün.
Review-Punkte:
- Security 1 [mittel] (Verknüpfung nur über heutigen Stand) – behoben wie vorgeschlagen, mit Schonfrist über `missing_authors`.
- Security 2 [niedrig] (409 verrät Existenz einer ID) – bewusst nicht geändert (Spec verlangt 409; vom Auftraggeber so bestätigt).
- Code 1 [mittel] (Test für `score` bei `subjective`) – behoben (`TestInspectionScore` mit Gegentest).
Hinweise für Reviewer:
- **Fail closed:** `Reconcile` läuft nur nach erfolgreichem Abruf (`directory.Client.reconcile` mit frischem Snapshot); bei Fehlern des Kerns wird nichts gelöst. Die Zeit seit dem ersten Fehlen zählt aber weiter: Fehlt jemand vor einem Ausfall und nach dem Ausfall immer noch, wird sofort gelöst, wenn 30 Tage um sind (wie bei Freigaben). Eine leere, aber gültige Antwort des Kerns markiert alle als fehlend; die 30 Tage schützen davor wie bisher.
- **Spec-Wortlaut „Entfernt der Halter einen Helfer, bleibt die Verknüpfung“** gilt weiter, solange der Helfer im Verzeichnis steht. Fehlt er 30 Tage, endet sie (Austritt) – das ist die Löschfrist aus Spec und `/vos/records`.
- **Eigene Stände:** Durchsichten an Ständen, deren `owner_sub` der Verfasser ist, sind keine Kandidaten (Bedingung im SQL statt in Go, damit `missing_authors` keine Halter ohne fremde Durchsichten aufnimmt). Hält jemand eigene Stände und fehlt, bleibt dort die Kennung bis zu seinem `/vos/erase` (Halter-Daten).
- **Bestehende Datenbanken:** Wer vor 0004 den Stand verlassen hat und schon fehlt, bekommt seine Zeile beim ersten Abgleich nach dem Update; die 30 Tage zählen ab dann.
- `idList(missing)` wird mit `[]string{}` aufgerufen, nie `nil`: `json_each('null')` liefert eine NULL-Zeile, und `NOT IN` mit NULL würde nichts löschen.
- Migration 0003 bleibt unverändert (ihr Kommentar zu `created_by_sub` nennt noch die Freigabe; Migrationen ändern wir nicht nachträglich, 0004 beschreibt die neue Regel).

Status: OK
