## Runde 1
Status: FERTIG
Commits: 621a46b Delete inspections without network through the offline queue
Geändert:
- `modules/imkerei/internal/store/migrations/0012_inspection_deletions.sql`: Tabelle der Grabsteine (inspection_id PK, command_id, apiary_id mit CASCADE, deleted_at) und Index auf deleted_at für das Aufräumen.
- `internal/store/inspections.go`: `DeleteInspection(…, DeleteOptions{RevertFrames, IfUpdatedAt, CommandID})`, Reihenfolge wie in der Spec (Zugriff → Wiederholung über den Grabstein mit EDITOR heute, sonst ErrNotFound → ErrChanged → Löschen und Grabstein in derselben Transaktion); `PurgeDeletions`, `DeletionRetention` = 30 Tage.
- `internal/api/inspections.go`: Query `ifUpdatedAt` (ISO 8601, sonst 400) und `commandId` (UUID wie `uuidField`, sonst 400); ohne die beiden Parameter wie bisher.
- `internal/api/server.go`, `vos_test.go`: Signatur.
- `internal/api/vos.go`: Datenart `inspection_deletions` in `/vos/records` mit Zweck, Frist 30 Tage, Stand und `/vos/erase`, ohne Export; der Zweck der `offline-queue` nennt jetzt auch das Löschen.
- `cmd/imkerei/main.go`: Der stündliche Lauf löscht auch alte Grabsteine (beim Start und stündlich), im Log steht nur die Anzahl.
- Tests: `store/deletions_test.go` (tabellengetrieben mit 13 Fällen, Aufräumen/CASCADE, **TestMigration0012** von Version 11 mit Bestandsdaten), `api/inspections_delete_test.go` (13 Fälle: 400/409/200-Wiederholung/404/403 vor der Vorbedingung, Antwort byte-gleich), `log_test.go` (commandId nicht im Log), `main_test.go`, `store_test.go` (12 Migrationen).
- `web/imkerei/src/lib/save.ts`: `inspection.delete`, `deleteInspectionCommand` (Query über `URLSearchParams`, commandId = Befehls-id), `withIfUpdatedAt`, `queryOf`; `recordId` ohne Query. `lib/api.ts`: `deleteInspection` entfernt (alles über save.ts, `save-only.test.ts` prüft das).
- `lib/queue.ts`: `queueDelete` (discarded/queued/blocked unter `withSyncLock`), `undoDelete`, `isDeleteOf`, `editGroup`.
- `lib/insp-local.ts`: Marken `deleting`/`conflict` (`deleteMarks`), `followDelete` entfernt die Durchsicht aus `insp:`; `inspectionOf` ohne Query.
- `lib/sync.ts`: Nach `200` `followDelete` und `onDeleted` (vor `refreshQueue`, sonst zeigt die offene Seite die Durchsicht aus dem Cache); `sendOver` setzt bei einer Löschung `ifUpdatedAt` im Pfad.
- `api/hooks.ts`: `useDeleteInspection` (direkt mit ifUpdatedAt und commandId, bei Status 0 derselbe Befehl in die Warteschlange, lokal oder bei wartender Änderung über `queueDelete`; nie mit Behandlung), `useUndoDelete`, `forgetInspection`, Marken über Liste und Detail auch mit Netz (`select`); `editState` mit Löschungen. `app.tsx`: `onDeleted`.
- `pages/inspection-detail.tsx`: Löschen auch ohne Netz und für `unsent`, `deleteBlocked` mit Grund (Behandlung, geplant, Eintrag in /queue, ohne Basis), Satz zur verworfenen Änderung im Dialog, „Wird gelöscht, sobald Netz da ist.“ und „Nicht löschen“, Weiterleitung zum Volk nach 404, sobald die Löschung durch ist.
- `pages/hive-detail.tsx`: Marken in beiden Listen, Ansage „Durchsicht verworfen – …“. `components/badges.tsx`: `EditMark` mit `deleting`. `pages/inspection-form.tsx`: Formular gesperrt, solange eine Löschung wartet.
- `pages/queue.tsx`: Art „Durchsicht löschen“, 409 mit „Server-Stand übernehmen“/„Trotzdem löschen“ (Hinweis bei Behandlung), 404 „gibt es nicht mehr (inzwischen anderswo gelöscht)“, kein „Neu erfassen“ für Löschungen.
- i18n de/en, `types/index.ts` (`deleting`, `conflict`), `test/fake-server.ts` (ifUpdatedAt, Grabsteine).
- vitest: neu `delete-offline.test.tsx` (23 Tests: queueDelete inkl. Lock, offline Detail/Volk/„Nicht löschen“, Behandlung, unsent, Abgleich, Status 0 mit Wiederholung, /queue 409/404/„Trotzdem löschen“, spätere `edit:`-Einträge warten); angepasst wurden `edit-offline`, `unsent-offline`, `flows`, `boxes-actions` (Löschen ist jetzt ohne Netz da, DELETE trägt Query).
- e2e: neu `web/e2e/flows/imkerei/loeschen-offline.spec.ts` (zwei Abläufe), `bearbeiten-offline.spec.ts` erwartet jetzt „Löschen“ ohne Netz.
- Doku: `modules/imkerei/README.md` (Löschen ohne Netz, /queue, Endpunkt, Datenarten, cmd, Speichern), `docs/browserpruefung.md`.

Prüfungen:
- `./scripts/check`: grün (Exit 0; Go, vitest 825 Tests, Typen, e2e-unit).
- `./scripts/browsercheck --flow loeschen-offline`: grün, 8 von 8 Projekten, Bericht `/home/[geschwärzt]/vereinos/.worktrees/imkerei-loeschen-offline-8044/.cache/browsercheck/loeschen/report.md`.
- `./scripts/browsercheck` komplett (inkl. bearbeiten-offline, volk-offline, offline, grundablauf): grün, 77 bestanden, Exit 0, Bericht `/home/[geschwärzt]/vereinos/.worktrees/imkerei-loeschen-offline-8044/.cache/browsercheck/full/report.md` (Hinweise: axe ungeprüft 20, Ziele < 48 px 49, beides keine Befunde).

Review-Punkte: – (Runde 1)

Abweichungen / Entscheidungen:
- Die „API-Änderung anderswo“ im zweiten e2e-Ablauf ist ein `PATCH` per `fetch` aus der überwachten Seite. Löschen und Konflikt laufen in einem zweiten, nicht überwachten Kontext, weil Chrome das gewollte `409` als Konsolenfehler meldet. So macht es auch `bearbeiten-offline`.
- Akzeptanzkriterium 1 („VIEWER bzw. ohne Zugang“): Bei einer Wiederholung bekommen VIEWER und Fremde beide `ErrNotFound` (Spec-Schritt 2: „sonst ErrNotFound“). `ForbiddenError` bekommt ein VIEWER, solange die Durchsicht noch besteht, und zwar vor `ErrChanged`. Beides ist getestet.
- `queueDelete` gibt auch `blocked` zurück, wenn keine Basis (`updatedAt`) bekannt ist. Eine schon wartende Löschung ergibt `queued`, ohne einen zweiten Eintrag anzulegen.
- Mit Netz geht das Löschen ebenfalls über die Warteschlange, solange Änderungen der Gruppe `edit:<id>` warten. Das ist dasselbe Verhalten wie bei `useSubmit`, damit die Löschung nichts überholt.
- Das Bearbeiten-Formular ist gesperrt, solange eine Löschung wartet („Diese Durchsicht wird gelöscht …“). Die Spec nennt nur das Detail. Eine spätere Änderung würde aber sicher an `404` scheitern.
- Grabstein mit `INSERT OR REPLACE`, falls eine Kennung je wieder vergeben und erneut gelöscht wird.
- `docs/browserpruefung.md`: Eine Zeile für `loeschen-offline` ist neu. In der Beschreibung von `bearbeiten-offline` steht jetzt „mit ‚Löschen‘“ statt „ohne“.

Hinweise für Reviewer:
- `lib/sync.ts`: `onDeleted` läuft bewusst vor `refreshQueue`. Sonst holt die offene Detailseite die Durchsicht aus dem Cache zurück. Bleibt jemand auf der Detailseite, während die Löschung durchgeht, fragt die Seite einmal ab, bekommt `404` und leitet zum Volk weiter. Im Browser erscheint dabei ein Konsoleneintrag; der e2e-Ablauf steht deshalb auf der Volk-Seite.
- `useDeleteMarks` (hooks.ts) liegt per `select` über Server-Daten; nach einem 412 gibt es keine Marken.
- In der Server-Liste des Volks steht die Marke neben dem Link (kein verschachtelter Link).

## Runde 2
Status: FERTIG
Commits: fe0ad34 Keep offline deletes off another account's queue entries
Geändert:
- `web/imkerei/src/lib/queue.ts`: `queueDelete` prüft unter der Sperre zuerst `ownEntries()` und gibt sonst `'foreign'` zurück, ohne etwas zu ändern. Das gilt für alle Zweige, also für das wartende Create, für Änderungen und für eine schon wartende Löschung. Ein `inspection.create` mit `attempts > 0` wird nicht mehr verworfen, das Ergebnis ist dann `'blocked'`. `undoDelete` gibt jetzt `UndoOutcome` zurück (`'undone' | 'gone' | 'foreign'`) und prüft ebenfalls zuerst `ownEntries()` unter der Sperre.
- `web/imkerei/src/api/hooks.ts`: `useDeleteInspection` zählt eine wartende Gruppe `edit:<id>` nur mit, wenn die Einträge diesem Tab gehören (`own && groupWaits`). Fremde Einträge halten die Löschung mit Netz also nicht auf, die Löschung geht direkt an den Server, und fremde Einträge werden dabei nicht verworfen. Bei `'foreign'` gibt es weder `syncNow` noch `forgetInspection`.
- `web/imkerei/src/pages/inspection-detail.tsx`: Bei `'foreign'` sagt die Seite „Die Einträge auf diesem Gerät gehören zu einem anderen Konto. Die Durchsicht wurde nicht gelöscht. …“. Bei „Nicht löschen“ mit fremden Einträgen steht neben „Wird gelöscht …“ der Satz „… Die Warteschlange bleibt, wie sie ist.“. `deleteBlocked` hat den neuen Grund `deleteUnanswered` für ein schon gesendetes Create ohne Antwort; der Knopf ist dann gesperrt, Grund und Link zu `/queue` werden angezeigt. Bei `'blocked'` sagt die Ansage jetzt den passenden Grund aus `deleteBlocked`.
- `web/imkerei/src/locales/de.json`, `en.json`: `inspection.offline.deleteUnanswered`, `deleteForeign` und `undoForeign`.
- `web/imkerei/src/delete-offline.test.tsx`: 9 neue Tests. Ein Test läuft je Fremd-Fall (`wrongAccount`, `accountUnbound`, fremdes `meta.account`): `queueDelete` liefert für eine Änderung, ein Create und eine wartende Löschung sowie `undoDelete` jeweils `'foreign'`, die Warteschlange bleibt byte-gleich. `undoDelete` wird mit `'undone'` und `'gone'` geprüft. In der Oberfläche: Ohne Netz und mit fremdem Konto bleibt die Warteschlange gleich, es gibt keinen Request, und der Hinweis erscheint. Mit Netz, wenn nach einem 412 eine fremde Änderung wartet, geht die Löschung direkt und die fremde Änderung bleibt. „Nicht löschen“ bei einer fremden Löschung ändert nichts und zeigt den Hinweis. Das Create mit `attempts > 0` steht in der `blocked`-Tabelle und hat einen eigenen Detail-Test mit gesperrtem Knopf und Link zur Warteschlange.

Prüfungen:
- `./scripts/check`: grün (Exit 0).
- `./scripts/browsercheck --flow imkerei/loeschen-offline` (mit eigenen Tags je Worktree, siehe unten): grün, Exit 0, 4 von 4 Projekten (desktop/mobile, hell/dunkel) ohne Befund. Hinweise, keine Fehler: axe ungeprüft 1, Ziele < 48 px (mobil) 2. Bericht `/home/[geschwärzt]/vereinos/.worktrees/imkerei-loeschen-offline-8044/.cache/browsercheck/loeschen-r2/report.md`.

Review-Punkte:
- Security 1 [mittel], Kontobindung bei `queueDelete`/`undoDelete`: behoben wie oben. Mit Netz und fremden Einträgen geht die Löschung direkt an den Server und nicht in die Warteschlange. Sie läuft in der eigenen Sitzung und mit den eigenen Rechten. Die fremde Änderung bleibt für ihre Besitzerin erhalten und trifft später auf 409/404, wie bei jeder anderswo gemachten Löschung. Ohne Netz gibt es nur den Hinweis, denn eine Löschung in einer fremden Warteschlange würde im Namen der anderen Person gesendet.
- Security 2 [niedrig], gesendetes Create ohne Antwort: behoben durch Sperren (`'blocked'`, Grund `deleteUnanswered` mit Link zu `/queue`). Ich habe nicht „verwerfen und dann eine Löschung reihen“ gewählt: Für das Create gibt es kein `updatedAt` des Servers als Basis, die Löschung müsste also ohne `ifUpdatedAt` laufen, was die Vorbedingung aushebelt. Außerdem müssten Create und Löschung in einer Gruppe hintereinander laufen. Nach dem nächsten Versuch ist die Durchsicht entweder durch (dann normal löschbar) oder abgelehnt (dann in `/queue` verwerfbar).

Hinweise für Reviewer:
- Im Test „mit Netz“ wird das Fremdwerden über einen 412 (`wrongAccount`) erst nach dem Laden der Seite gesetzt. Mit fremdem `meta.account` und Netz zeigt `/api/me` vorher den Bildschirm „Einträge eines anderen Kontos“, die Detailseite ist dann gar nicht erreichbar.
- Die Marke „wird gelöscht“ zeigt bei fremdem `meta.account` (ohne 412) weiterhin eine fremde wartende Löschung an. Das war schon vorher so (`useDeleteMarks` blendet nur bei `wrongAccount` aus) und ist nicht Teil der Befunde. „Nicht löschen“ ändert daran jetzt nichts mehr und sagt das auch.
- Browserprüfung: Das Skript in diesem Branch hat noch keine Tags je Worktree. Deshalb lief die Fassung aus `main` (`git show main:scripts/browsercheck`) als unversionierte Kopie im Worktree; die Kopie wurde danach gelöscht und nicht committet.
