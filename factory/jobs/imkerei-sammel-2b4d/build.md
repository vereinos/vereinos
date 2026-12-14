## Runde 1
Status: FERTIG
Commits: 2cfb193 imkerei: batch inspections, apiary round and quick checks
Geändert:
- `modules/imkerei/internal/store/migrations/0006_batches_quick_checks.sql` – neue Tabellen `batch_inspections`, `batch_inspection_hives`, `quick_checks` (STRICT, FKs, CHECKs, Indizes laut Spec; zusätzlich Index `batch_inspection_hives(hive_id)` für Kaskade und Umzug)
- `store/batches.go` (neu) – Sammel-Durchsicht: Laden mit 2 Abfragen, Fortschritt mit Store-Uhr, Zustandsregeln als `*BatchError` (Texte von Stockkarte, `Missing` = 404), `InspectBatchHive` in einer Transaktion, `completeIfDone`, `leaveBatchesElsewhere` für den Umzug
- `store/quickchecks.go` (neu) – Schnellkontrollen über `accessCTE`, Verfasser `created_by_sub`, Export/Authored-Abfragen
- `store/round.go` (neu) – Stand-Modus mit 3 Abfragen (Rolle+Name, Völker mit Unterabfragen, Beobachtungen), `roundObservations` 1:1
- `store/inspections.go` – `CreateInspection` ruft `createInspectionTx(ctx, tx, …)`
- `store/hives.go` – Umzug: `quick_checks.apiary_id` zieht mit, PENDING-Einträge anderer Stände → CANCELLED + Abschlussprüfung, gleiche Transaktion
- `store/members.go` – `authoredTables`/`otherAuthors` mit `quick_checks` (über `apiary_id`), Abgleich über alle Tabellen, Export mit `Batches`/`QuickChecks`/`AuthoredQuickChecks`
- `api/batches.go`, `api/quickchecks.go`, `api/round.go` (neu) – Handler und JSON-Formen wie Stockkarte
- `api/inspections.go` – Body-Prüfung von `POST /api/inspections` als `newInspection` herausgezogen (für `inspect` wiederverwendet)
- `api/server.go` – Store-Interface, Routen, `apiNoBody` für `start`/`skip`
- `api/apiaries.go` – `fail` bildet `*store.BatchError` auf 400/404 mit Text ab
- `api/vos.go` – Export (`batchInspections`, `quickChecks`, `authoredQuickChecks`), drei neue `/vos/records`, `missing_authors`-Texte
- Tests: `store/batches_test.go` (TestMigration0006, TestListQueries mit zählendem querier, TestInspectBatchRollsBack, TestBatchProgress), `store/round_test.go` (TestRoundObservations), `api/batches_test.go`, `api/quickchecks_test.go`, `api/round_test.go`; erweitert: TestRoleMatrix, TestNoNamesInDatabase, TestLogsHoldNoPersonalData, TestGolden/TestGoldenSharing, failingStore, TestMigrations (6), TestMigration0005 (`latest`)
- Golden neu: `batch-create`, `batch-get`, `batch-list`, `batch-current`, `batch-inspect`, `round`, `quick-check-create`, `quick-check-list`; angepasst: `vos-export` (mit Sammel-Durchsicht und Schnellkontrolle), `vos-export-helper` (`authoredQuickChecks`), `vos-export-inspections` (leere neue Listen)
- `modules/imkerei/README.md` – Stand 1c-ii-c, API-Tabelle, Abschnitte Sammel-Durchsicht/Stand-Modus/Schnellkontrolle, Rollen, Verfasser, Pflicht-Endpunkte, Datenarten
Prüfungen: ./scripts/check – grün. Zusätzlich `go test -race -count=1 ./modules/imkerei/...` in `golang:1` mit `CGO_ENABLED=1` – grün.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Akzeptanzkriterien → Tests: 1 TestMigration0006/TestMigrations; 2 TestGoldenBatches/TestGoldenRound/TestGoldenQuickChecks/TestGolden/TestGoldenSharing; 3 TestBatchFlow; 4 TestBatchStates + TestInspectBatchRollsBack (Store-Ebene, Fehler nach eingefügter FRAME-Aktion); 5 TestBatchValidation/TestQuickCheckValidation; 6 TestRound + TestRoundObservations; 7 TestListQueries; 8 TestRoleMatrix + TestBatchIDOR; 9 TestMoveHiveLeavesBatches; 10 TestBatchCascade; 11 TestQuickCheckAuthor; 12 TestNoNamesInDatabase/TestLogsHoldNoPersonalData.
- Eigene Entscheidungen, wo die Spec schweigt:
  - `DELETE …/hives/{hiveId}` bricht nur einen `PENDING`-Eintrag ab; ein `COMPLETED`-Eintrag bleibt mit seiner Durchsicht erledigt (Stockkarte setzt auch ihn auf `CANCELLED`, was Fortschritt und Verknüpfung verfälscht). Ein Volk, das nicht in der Sammel-Durchsicht ist, ändert nichts (wie Stockkarte, `200`).
  - Stand-Modus `status`: `warn`, sobald irgendeine offene Durchsicht vor jetzt liegt (Spec-Wortlaut „eine“). Stockkarte prüft nur die späteste offene bis Ende heute; eine spätere offene von heute verdeckte dort eine überfällige. `openInspectionId` bleibt wie Stockkarte die späteste offene bis Ende heute.
  - `start` und `skip` haben keinen Body: über `apiNoBody` brauchen sie ohne Body keinen `Content-Type` (sonst würde ein Client, der wie Stockkarte ohne Body POSTet, `415` bekommen). Origin-Prüfung bleibt; ein Body mit anderem Typ ergibt weiter `415`.
  - Schnellkontrolle: `apiaryId` ist Pflicht (Schema); mit `hiveId` zählt der Stand des Volks, `apiaryId` wird dann wie in Stockkarte nicht weiter geprüft. Eine Notiz aus nur Leerzeichen zählt als keine Notiz.
  - `completeIfDone` setzt `completedAt` nur beim ersten Abschluss (Stockkarte überschreibt bei jedem Aufruf).
  - `reorder` ohne Duplikat-Prüfung: Einträge werden der Reihe nach angewendet (wie Stockkarte); höchstens 200 Einträge.
  - Fehlertext für unbekanntes Volk in `reorder`: „One or more hives are not in this batch inspection“.
- `progress.elapsedMinutes` läuft auch nach `COMPLETED` weiter (wie `mapToResponse`).
- `module.json` unverändert, keine Kern-Importe, keine neue Abhängigkeit; 0001–0005 unverändert.

Status: OK
