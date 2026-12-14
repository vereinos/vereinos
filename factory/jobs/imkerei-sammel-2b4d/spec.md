# Imkerei 1c-ii-c: Sammel-Durchsicht, Stand-Modus und Schnellkontrolle

## Ziel
Wer einen ganzen Stand an einem Tag durchsieht, legt heute jede Durchsicht einzeln an, ohne Überblick, welche Völker noch fehlen. Kurze Beobachtungen im Vorbeigehen („ruhig“, „braucht Honigraum“) passen auch nicht in eine volle Durchsicht. Danach gibt es Sammel-Durchsichten (`/api/batch-inspections`) mit Warteschlange und Fortschritt, den Stand-Modus (`GET /api/today/round/{apiaryId}`) mit Vorbelegung aus der letzten Durchsicht und die Schnellkontrolle (`/api/quick-checks`). Pfade und JSON-Formen sind wie in Stockkarte.

## Umfang
Entscheidungen und Annahmen:
- **Schnitt:** `STATUS_CHANGE`, `SPLIT` und eigene Futtersorten gehen nach „Später“, `SPLIT` allein ist in Stockkarte ein eigener Dienst mit fast 400 Zeilen. Sie ergeben weiter `400`.
- **Rollen** wie bei Durchsichten: Lesen dürfen OWNER, EDITOR und VIEWER, schreiben OWNER und EDITOR (`accessCTE`, vorher Kern-Recht `imkerei.staende.lesen/schreiben`). Unerreichbar ergibt `404`, eine zu niedrige Rolle `403`. Abweichung: Stockkarte antwortet bei `POST /api/batch-inspections` auf fremde Stände mit `403`.
- **Zeit:** Fortschritt und „heute“ rechnen mit der Uhr des Stores (feste Uhr in Tests) und UTC-Tagen wie `status/due-today`. Stockkarte nimmt hier die Ortszeit des Servers.
- **Sammel-Durchsicht** (`batch-inspections.service.ts`):
  - Status `DRAFT`, `IN_PROGRESS`, `COMPLETED` und `CANCELLED`. Einträge haben `PENDING`, `COMPLETED` oder `CANCELLED`. `CANCELLED` setzt kein Endpunkt, wie in Stockkarte.
  - Antwort `{id,name,apiaryId,status,startedAt,completedAt,createdAt,updatedAt,hives:[{id,hiveId,order,status,inspectionId,completedAt,skippedCount,hive:{id,name,status,apiaryId}}],progress}`. `hives` ist nach `order` sortiert, bei Gleichstand nach `id`.
  - `progress` wie `mapToResponse`: `total`, `completed`, `pending`, `cancelled` und `elapsedMinutes` (abgerundet). Dazu `averageMinutesPerHive` (ungerundet) und `estimatedRemainingMinutes` (aufgerundet), ohne Start oder ohne erledigtes Volk `null`.
  - `POST /api/batch-inspections` mit `{name,apiaryId,hiveIds}`, Antwort `201`. `name` hat 1–200 Zeichen. `hiveIds` sind 1–200 UUIDs ohne Doppelte, alle aus dem Stand, sonst `400` „One or more hives do not belong to this apiary“. `order` folgt der Reihenfolge der Liste.
  - `GET /api/batch-inspections`: Stand-Filter wie bei Durchsichten (`x-apiary-id`/`apiaryId`), sortiert nach `createdAt` absteigend, dann `id`. Gleich viele Abfragen, egal wie viele Sammel-Durchsichten.
  - `GET /api/batch-inspections/{id}` liefert die Sammel-Durchsicht, sonst `404` „Batch inspection not found“.
  - `PATCH /api/batch-inspections/{id}` mit `{name?}` und `PATCH …/{id}/reorder` mit `{hiveOrders:[{hiveId,order}]}` gehen nur bei `DRAFT`, sonst `400` mit dem Text von Stockkarte. `order` ist eine ganze Zahl von 0 bis 1e6. Ein Volk, das nicht in der Sammel-Durchsicht ist, ergibt `400`; Stockkarte übergeht es stillschweigend.
  - `DELETE /api/batch-inspections/{id}` antwortet `200` mit `{"message":"Batch inspection deleted successfully"}`. Abweichung: Das geht in jedem Status, wie es die Stockkarte-Hilfe beschreibt („jederzeit“). Sonst blieben abgeschlossene Sammel-Durchsichten für immer stehen. Die Durchsichten selbst bleiben erhalten.
  - `POST …/{id}/start` geht nur von `DRAFT` aus und setzt `startedAt`.
  - `GET …/{id}/current` geht bei `DRAFT` und `IN_PROGRESS` und liefert `{batchInspectionHive,position,hasNext,hasPrevious}`. Ohne offenes Volk kommt `404` „No pending hives in this batch“.
  - `POST …/{id}/skip` geht nur bei `IN_PROGRESS`. Das Volk geht ans Ende (`max(order)+1`), `skippedCount` steigt um 1, die Antwort ist das neue `current`.
  - `DELETE …/{id}/hives/{hiveId}` geht nicht bei `COMPLETED` und setzt den Eintrag auf `CANCELLED`. Die Antwort ist die Sammel-Durchsicht.
  - `POST …/{id}/inspect` geht nur bei `IN_PROGRESS`. Der Body ist der von `POST /api/inspections` (gleiche Prüfung, auch `actions`). Ist `hiveId` nicht das aktuelle Volk, kommt `400` „Inspection hive does not match current hive in batch“. Antwort `201` mit `{inspection:{id,hiveId,status,date},next}`, `next` ist `current` oder `null`.
  - Durchsicht, Rähmchen-Änderung, Eintrag (`COMPLETED`, `inspectionId`, `completedAt`) und Abschluss laufen in **einer** Transaktion. Dafür wird `CreateInspection` in eine Funktion mit `*sql.Tx` aufgeteilt.
  - Abschluss wie `checkAndCompleteIfDone`: Ist kein Eintrag mehr `PENDING`, wird die Sammel-Durchsicht `COMPLETED` mit `completedAt`.
  - POST-Antworten haben `201` wie in NestJS.
- **Stand-Modus** (`today.service.ts` `getRound`, `roundResponseSchema`):
  - `GET /api/today/round/{apiaryId}` mit Recht „lesen“. Eine ID, die keine UUID ist, ergibt `400`.
  - Antwort `{apiary:{id,name},hives:[…]}`. Aufgeführt sind nur Völker mit `ACTIVE`, sortiert nach `position_row`, `position_col` (NULL zuletzt), `name`, `id`.
  - Je Volk `{id,name,status,alerts:[],last,lastFeeding,lastTreatment:null,openInspectionId,doneInspectionId}`. `last` ist `roundObservations` 1:1 plus `date` der letzten `COMPLETED`-Durchsicht vor heute.
  - `status` ist `warn`, wenn eine offene (`SCHEDULED`/`OVERDUE`) Durchsicht vor jetzt liegt, sonst `ok`. `alerts` gibt es noch nicht.
  - Gleich viele Abfragen, egal wie viele Völker. Gespeichert wird über die vorhandenen `POST`/`PATCH /api/inspections`.
- **Schnellkontrolle** (`quick-checks.service.ts`, `quick-check.schema.ts`):
  - `POST /api/quick-checks` mit `{hiveId?,apiaryId,date?,note?,tags?}`, Antwort `201`. Mit `hiveId` gilt der Stand des Volks (wie Stockkarte), sonst `apiaryId`.
  - `note` hat höchstens 2000 Zeichen. `tags` sind Werte aus `additionalObservations` ∪ `reminderObservations` ohne Doppelte. Neu: Ohne Tag und ohne Notiz kommt `400` (in Stockkarte prüft das nur die Oberfläche).
  - `GET /api/quick-checks` mit `hiveId`, `startDate`, `endDate` und dem Stand-Filter, sortiert nach `date` absteigend, dann `id`. `GET /api/quick-checks/{id}` gibt `404` bei unbekannter oder fremder ID. `DELETE /api/quick-checks/{id}` antwortet `204`. Ein `PATCH` gibt es nicht (wie Stockkarte).
  - Antwort `{id,hiveId,apiaryId,date,note,tags,photos:[],createdAt,updatedAt,createdByUserName}`.
  - Verfasser wie bei Durchsichten über `created_by_sub`.
- **Umzug eines Volks** (`UpdateHive`, gleicher Halter) in derselben Transaktion:
  - `quick_checks.apiary_id` zieht mit, sonst sähen Helfer des alten Stands die Kontrollen weiter.
  - `PENDING`-Einträge in Sammel-Durchsichten anderer Stände werden `CANCELLED`, danach wird der Abschluss geprüft.
- **Dateien** unter `modules/imkerei/`:
  - `internal/store/migrations/0006_batches_quick_checks.sql`, alle Tabellen `STRICT`:
    - `batch_inspections`: `id`, `apiary_id` (FK, Kaskade), `name`, `status` (`CHECK`), `started_at`, `completed_at`, `created_at`, `updated_at`. Index `(apiary_id, status)`.
    - `batch_inspection_hives`: `id`, `batch_inspection_id` (FK, Kaskade), `hive_id` (FK, Kaskade), `order_index`, `status` (`CHECK`), `inspection_id` (FK `ON DELETE SET NULL`, `UNIQUE`), `completed_at`, `skipped_count`. `UNIQUE(batch_inspection_id, hive_id)`, Index `(batch_inspection_id, status, order_index)`.
    - `quick_checks`: `id`, `apiary_id` (FK, Kaskade), `hive_id` (FK, Kaskade, NULL erlaubt), `date`, `note`, `tags` (JSON-Text, `CHECK json_valid`), `created_by_sub`, `created_at`, `updated_at`. Indizes `(hive_id, date)`, `(apiary_id, date)` und `created_by_sub`.
  - Neu: `internal/store/batches.go`, `quickchecks.go` und `round.go`, außerdem `internal/api/batches.go`, `quickchecks.go` und `round.go`, jeweils mit Tests.
  - Angepasst:
    - `store/inspections.go` (`createInspectionTx`)
    - `store/hives.go` (Umzug)
    - `store/members.go`: `authoredTables` und `otherAuthors` auch für `quick_checks`, die über `apiary_id` statt `hive_id` gehen; dazu `Export` und `Erase`
    - `api/server.go` und `api/vos.go`
    - `README.md` mit Abschnitten, API-Tabelle, Rollen und Datenarten
  - `module.json` bleibt unverändert.
- **`/vos/*`:**
  - Export der Halterin: jeder Stand mit `batchInspections` (mit Einträgen) und `quickChecks` (mit Notiz und Tags, statt Kennung `createdBySubject`).
  - Export eines Helfers: `authoredQuickChecks:[{id,apiaryId,hiveId,date}]` ohne Inhalt.
  - Erase setzt `quick_checks.created_by_sub` auf NULL. `/vos/records` bekommt drei neue Einträge.

## Nicht im Umfang
- `STATUS_CHANGE`, `SPLIT`, eigene Futtersorten
- Fotos an Schnellkontrollen (kein Dateispeicher, `photos` ist immer `[]`, die Foto-Pfade ergeben `404`)
- `alerts` und die übrige Startseite (`GET /api/today`), Ableitung einer Sammel-Durchsicht aus geplanten Durchsichten
- Oberfläche, `modules/chat`, `web/chat`, Kern-Code

## Akzeptanzkriterien
1. `./scripts/check` ist grün und `TestImports` gilt weiter. `TestMigration0006`: Auf einer 0005-DB mit Ständen, Durchsichten und Aktionen bleiben alle Zeilen gleich. `TestMigrations` erreicht `user_version` 6.
2. Golden-Tests: `batch-create`, `batch-get` (mit `progress`, feste Uhr), `batch-list`, `batch-current`, `batch-inspect`, `round`, `quick-check-create`, `quick-check-list`, `vos-export` mit `batchInspections`/`quickChecks` und `vos-export-helper` mit `authoredQuickChecks`.
3. Ablauf mit drei Völkern A, B, C:
   - `start`, dann `current` liefert A mit Position 1. `skip` liefert B, A steht am Ende mit `skippedCount` 1.
   - `inspect` für A ergibt `400`. `inspect` für B legt eine `COMPLETED`-Durchsicht samt `FRAME`-Aktion an, die Zargen ändern sich, `next` ist C.
   - `DELETE …/hives/C` und `inspect` für A machen die Sammel-Durchsicht `COMPLETED`, `next` ist `null`.
   - `progress` nach 30 Minuten mit 1 von 3 erledigt: `elapsedMinutes` 30, `averageMinutesPerHive` 30, `estimatedRemainingMinutes` 60.
4. Zustandsregeln: `PATCH`, `reorder` und `start` außerhalb von `DRAFT`, `skip`/`inspect` außerhalb von `IN_PROGRESS` und Abbrechen bei `COMPLETED` ergeben `400`. Schlägt die Durchsicht in `inspect` fehl (ungültige Beobachtung), bleibt der Eintrag `PENDING` und keine Zarge ändert sich.
5. Validierung ergibt `400`: Volk aus einem anderen Stand, doppelte `hiveIds`, 201 Völker, leerer oder 201 Zeichen langer Name, unbekanntes Volk in `reorder`, unbekannter Tag, Notiz mit 2001 Zeichen, Schnellkontrolle ohne Tag und Notiz, unbekannte Felder. Fehlertexte nennen nie den Wert.
6. Stand-Modus (feste Uhr): Ein `INACTIVE`-Volk fehlt. `last` stammt von gestern, nicht von heute. `doneInspectionId` ist die heutige `COMPLETED`-Durchsicht. Eine überfällige Durchsicht ergibt `warn` und `openInspectionId`. `lastFeeding` ist das Datum der letzten Fütterung. Die Tabelle für `roundObservations` prüft `temperament` und `queenCells` aus `swarm_cells` vor `queen_cells`.
7. Ein Test mit zählendem `querier` zeigt, dass Stand-Modus und `GET /api/batch-inspections` für 1 und 5 Völker beziehungsweise Sammel-Durchsichten gleich viele Abfragen machen.
8. `TestRoleMatrix` deckt alle neuen Endpunkte ab: VIEWER liest, Schreiben ergibt `403`, ein Fremder bekommt `404`. IDOR, jeweils `404`: Sammel-Durchsicht oder Schnellkontrolle aus Stand B lesen, ändern oder löschen; `POST` mit `apiaryId` B oder einem Volk aus B; `round` für B; `x-apiary-id` von B.
9. Umzug von Volk X von Stand A nach C (gleicher Halter): Ein VIEWER nur an A sieht die Schnellkontrolle von X nicht mehr, und der `PENDING`-Eintrag von X in einer Sammel-Durchsicht von A ist `CANCELLED`.
10. Kaskaden, jeweils mit Zählung 0 je Tabelle:
    - Das Löschen eines Stands entfernt Sammel-Durchsichten, Einträge und Schnellkontrollen.
    - `DELETE …/permanent` am Volk entfernt seine Einträge und Schnellkontrollen.
    - Das Löschen einer Durchsicht setzt `inspectionId` auf `null`.
    - Das Löschen einer Sammel-Durchsicht lässt ihre Durchsichten stehen.
11. Verfasser: Ein EDITOR legt eine Schnellkontrolle an, die Halterin sieht `createdByUserName`. Nach Erase des Helfers und nach dem 30-Tage-Abgleich ist `created_by_sub` NULL, die Kontrolle bleibt.
12. `TestNoNamesInDatabase` und der Log-Test decken die neuen Tabellen ab (Marker in Notiz und Name der Sammel-Durchsicht). Im Log stehen kein Freitext, kein Tag und kein `sub`.

## Sicherheit & Datenschutz
- **Neu gespeichert:**
  - Sammel-Durchsichten mit Freitext-Namen, ohne Verfasser wie in Stockkarte.
  - Schnellkontrollen mit Freitext-Notiz und Tags (Beobachtungen am Volk) und `created_by_sub` (pseudonym). Anzeigenamen werden nie gespeichert.
  - Betroffene ist die Halterin oder der Halter des Stands.
- **Löschfristen:**
  - Sammel-Durchsichten bleiben bis zum Löschen (jetzt in jedem Status möglich), bis zum Löschen des Stands oder bis `/vos/erase` der Halterin.
  - Schnellkontrollen bleiben bis zum Löschen einzeln, mit Volk oder Stand, oder bis `/vos/erase` der Halterin.
  - Die Verfasser-Kennung endet mit `/vos/erase` des Verfassers oder 30 Tage nach seinem Fehlen im Verzeichnis.
- **Rechte:** Jeder Zugriff geht über `accessCTE`. `inspect` prüft die Rolle für Sammel-Durchsicht und Volk in derselben Transaktion. Der Umzug hält `apiary_id` der Schnellkontrollen gleich mit dem Stand des Volks.
- **Modulgrenzen:** keine Kern-Importe, kein Netzzugriff, keine KI, keine neue Abhängigkeit. Migrationen 0001–0005 bleiben unverändert.

## Bedienung
Keine neue Oberfläche, Stand-Modus, Assistent und Schnellkontroll-Dialog kommen mit Etappe 2 (Texte dann über i18n, Stockkarte `round`/`quickCheck`). Fehlertexte bleiben englisch in NestJS-Form, Tags sind feste Codes.

## Vorbild
Stockkarte:
- `batch-inspections.service.ts` und `batch-inspection.schema.ts` (Ablauf, Fortschritt, Texte)
- `today.service.ts` `getRound`/`roundObservations` und `today.schema.ts` (Stand-Modus)
- `quick-checks.service.ts` und `quick-check.schema.ts`
- Prisma-Modelle `BatchInspection`, `BatchInspectionHive` und `QuickCheck`

Übernommen werden Pfade, JSON-Formen und Zustandsregeln. Abweichungen: `404` statt `403`, `DELETE` in jedem Status, Pflicht zu Tag oder Notiz, UTC-Tage.

## Später
- [ ] `STATUS_CHANGE` mit `recomputeHiveStatusFromChanges` (Volksstatus aus Aktionen).
- [ ] `SPLIT` (Ableger, `split.service.ts`) mit Rückgängig.
- [ ] Eigene Futtersorten (`/api/feed-types`, `UserFeedType`, `feedTypeId` als UUID), Fütterungsübersicht, Herbstfütterung.
- [ ] Fotos an Schnellkontrollen, sobald es einen Dateispeicher gibt (Kern oder Modul, Löschfrist mit der Kontrolle).
- [ ] Startseite `GET /api/today` mit Saisonzielen und Aufgaben, dazu `alerts` und `lastTreatment` mit 1d.
- [ ] „Als Sammel-Durchsicht anlegen“ aus geplanten Durchsichten.
