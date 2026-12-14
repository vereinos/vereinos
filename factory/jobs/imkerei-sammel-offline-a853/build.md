## Runde 1
Status: FERTIG
Commits: ba5c9cb imkerei: make batch create, start, skip and leave-out idempotent

Geändert:
- `modules/imkerei/internal/store/migrations/0011_batch_skip_action.sql` – neue Spalte `last_skip_id` plus partieller UNIQUE-Index (siehe Abweichungen).
- `modules/imkerei/internal/store/batches.go` – `CreateBatch` mit `id` (Wiederholung über `createReplay`: gleicher Stand + gleiche Menge `hiveIds` → `ErrReplay`, sonst `ErrIDTaken`, nach `requireRole` und vor der Völker-Prüfung); `StartBatch` gibt bei `IN_PROGRESS` `ErrReplay` mit unveränderter Sammel-Durchsicht; neuer Typ `BatchSkip{HiveID, ActionID}`, `SkipBatchHive` gibt jetzt `*BatchCurrent` zurück (Wiederholung → `ErrReplay` mit heutigem `current` oder `nil`, fremde `actionId` → `ErrIDTaken`, falsches Volk → `400`); `CancelBatchHive`: Volk fehlt → `404` „Hive not in this batch“, schon `CANCELLED` → `ErrReplay` in jedem Status, ohne Schreibzugriff.
- `modules/imkerei/internal/api/batches.go` – optionales `id` beim Anlegen (UUID, kleingeschrieben), `writeReplayable` (201/200/Fehler) für Anlegen, start und skip; skip liest optionalen Body `{hiveId, actionId}` (beide Pflicht, wenn ein Body da ist); Auslassen antwortet bei `ErrReplay` `200`.
- `modules/imkerei/internal/api/json.go` – `decodeOptional` (leerer Body = alter Vertrag, sonst `decode` mit denselben Regeln).
- `modules/imkerei/internal/api/server.go` – Store-Interface angepasst, Kommentar zu `apiNoBody`.
- Tests: `store/batches_test.go` (`TestMigration0011`, `TestBatchReplay` tabellengetrieben), `api/batches_replay_test.go` (`TestBatchCreateReplay`, `TestBatchStepReplay`), `api/batches_test.go` (zweiter start jetzt `200`, Auslassen eines ausgelassenen Volks im `COMPLETED` jetzt `200`), `api/log_test.go` (skip mit `actionId`, Wiederholung und `409`; `actionId` darf nicht ins Log), `store/members_test.go` (`laterColumns` um `batch_inspection_hives.last_skip_id`), `store/store_test.go` (11 Migrationen), `api/vos_test.go` (Signaturen).
- `web/imkerei/src/lib/save.ts` – `Commands` zu generischem `Held<T>` verallgemeinert (`Commands extends Held<SaveCommand>`), gleiche Regeln (behalten bis Erfolg/409/neue Eingabe).
- `web/imkerei/src/lib/api.ts`, `api/hooks.ts` – `useCreateBatch` vergibt die `id` je Eingabe über `Held<string>`, `useSkipBatchHive(id).mutate(hiveId)` schickt `{hiveId, actionId}` mit `actionId` je Volk; Antwort `BatchCurrent | null`.
- `web/imkerei/src/pages/batch/batch-inspect.tsx` – `skip.mutate(entry.hiveId)`, `onSkipped` nimmt `null` (geht dann in „fertig“).
- `web/imkerei/src/test/fake-server.ts` – neuer Vertrag (Client-`id`, start/skip/Auslassen-Wiederholung, 404).
- `web/imkerei/src/batch.test.tsx` – Body-Prüfungen, neue Tests: Anlegen nach `ApiError(0)` gleiche `id`, geänderte Eingabe neue; skip nach `0` gleiche `actionId`, Wiederholung ändert nichts, nächstes Volk neue `actionId`. Der Entwurf-Test fixiert die `id` per `crypto.randomUUID`-Spy (vorher `bi1` vom Fake-Server).
- `modules/imkerei/README.md` – Sammel-Durchsicht: neuer Punkt „Wiederholung von Anlegen, start, skip, Auslassen“, `id` beim Anlegen, `404` beim Auslassen; Tabelle API, CSRF-Hinweis, Oberflächen-Tabelle, Datenarten (`last_skip_id`), Einleitung.

Prüfungen:
- `./scripts/check` – grün.
- `./scripts/browsercheck --flow imkerei/am-stand` – grün (Exit 0, 4 Projekte, 0 Befunde; Hinweise wie bisher). Mit Docker-Shim (`DOCKER_BUILDKIT=0`) nur im Scratchpad im `PATH`, wie in `sdk-modul-menue-65b6`. Testcontainer `vos-test-core`/`vos-test-imkerei` nicht angefasst, kein Prune. Eine Prüfung `imkerei/batch` gibt es nicht; die Sammel-Durchsicht (anlegen, „Jetzt nicht“, speichern) läuft in `am-stand`.

Abweichungen:
- Migration 0011 legt zusätzlich `CREATE UNIQUE INDEX batch_inspection_hives_last_skip ON batch_inspection_hives (last_skip_id) WHERE last_skip_id IS NOT NULL` an. Grund: Schritt 2 der Spec („ein anderer Eintrag trägt diese actionId“) sucht über alle Einträge; ohne Index wäre das ein Tabellenscan je skip. Der UNIQUE sichert die Eindeutigkeit zusätzlich ab; das Modul prüft vorher, ein Verstoß kann also nur bei einem Fehler im Code auftreten.
- Route `…/skip` bleibt bei `apiNoBody` (erlaubt schon heute einen leeren Body ohne `Content-Type`, verlangt sonst JSON); neu liest der Handler einen vorhandenen Body per `decode`. Das erfüllt die Absicht der Spec ohne zweiten, gleichen Wrapper. Ein leerer Body mit `Content-Type: application/json` gilt wie heute als leer.
- Ein skip ohne Body lässt `last_skip_id` stehen (`coalesce`), statt es zu leeren; die Spec sagt dazu nichts.
- Anlegen-Wiederholung prüft keine Person (eine Sammel-Durchsicht hat keinen Verfasser): Halterin und Helfer mit `EDITOR` bekommen beide `200`. So in der Spec gemeint („ändert nichts“), im README festgehalten.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Reihenfolge Anlegen: Rechte → Wiederholung → Völker-Prüfung. Damit bleibt eine Wiederholung `200`, auch wenn ein Volk seitdem umgezogen ist. Wurde ein Volk gelöscht (Eintrag per Cascade weg), ist die Menge anders → `409`.
- Auslassen: „nicht in der Sammel-Durchsicht“ (`404`) wird vor dem `COMPLETED`-Check geprüft; ein erledigter Eintrag in einer `COMPLETED` Sammel-Durchsicht bleibt `400` wie heute.
- `useSkipBatchHive` behält die `actionId` auch nach `400`; das schadet nicht, weil der Server eine unbekannte `actionId` normal verarbeitet.
- `export`/`erase`/`/vos/records` unverändert; `last_skip_id` wird nicht exportiert.
