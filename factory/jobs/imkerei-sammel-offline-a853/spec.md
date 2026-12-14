# Imkerei 2g-ii-a: Sammel-Durchsicht – Anlegen, start, skip und Auslassen idempotent

## Ziel
Die Sammel-Durchsicht soll am Stand ohne Netz laufen (Entscheidung 2026-11-02). Dafür muss jeder ihrer Schritte nach einer verlorenen Antwort gefahrlos wiederholt werden können. Heute vergibt der Server die ID beim Anlegen, eine Wiederholung legt also eine zweite Sammel-Durchsicht an. Ein wiederholter `start` endet mit `400`, ein wiederholter `skip` schiebt ein weiteres Volk ans Ende, und ein wiederholtes Auslassen des letzten Volks endet mit `400`. Nach diesem Job beantwortet das Modul jede Wiederholung mit dem gespeicherten Zustand. Damit kann 2g-ii-b (Oberfläche ohne Netz) die Schritte in die Warteschlange legen. Dieser Job ist der Backend-Teil. Die Oberfläche bekommt nur die kleinen Anpassungen, ohne die sie mit dem neuen Vertrag nicht idempotent wäre.

## Umfang
- **Anlegen** (`createBatch` in `internal/api/batches.go`, `CreateBatch` in `internal/store/batches.go`): Der Body darf ein optionales `id` (UUID, wird kleingeschrieben) enthalten. Ohne `id` vergibt der Server die ID wie heute. Ablauf: zuerst `EDITOR` am Stand prüfen. Gibt es die `id` schon als Sammel-Durchsicht **desselben Stands** mit derselben Menge von `hiveIds` (Reihenfolge und Name egal, beide können sich seitdem geändert haben), antwortet das Modul `200` mit dem heutigen Stand der Sammel-Durchsicht und ändert nichts. Jede andere vergebene `id` ergibt `409` „This id is taken already“ (`ErrIDTaken`), ohne Inhalt. Neu angelegt bleibt es `201`.
- **`start`**: `DRAFT` → `IN_PROGRESS` antwortet wie heute `201`. Ist die Sammel-Durchsicht schon `IN_PROGRESS`, antwortet das Modul `200` mit ihr, ohne `startedAt` zu ändern. `COMPLETED` oder `CANCELLED` bleiben `400` wie heute.
- **`skip`** wird ein Ziel-Schritt mit Aktions-ID. Body `{hiveId, actionId}`, beide UUID und beide Pflicht, sobald ein Body da ist. Ein leerer Body behält das heutige Verhalten (Stockkarte-Vertrag). Die Route wechselt von `apiNoBody` zu einem Handler, der einen leeren Body erlaubt und einen vorhandenen per `decode` prüft. Ablauf nach der Rechteprüfung, **vor** Status und `current`:
  1. Trägt der Eintrag zu `hiveId` in dieser Sammel-Durchsicht `last_skip_id = actionId`, antwortet das Modul `200` mit dem heutigen `current` und ändert nichts. Ist `IN_PROGRESS` vorbei oder nichts mehr offen, antwortet es `200` mit `null`.
  2. Trägt ein anderer Eintrag diese `actionId`, antwortet das Modul `409` (`ErrIDTaken`).
  3. Sonst gelten die Regeln von heute (`IN_PROGRESS` nötig). Ist `hiveId` nicht das aktuelle Volk, antwortet das Modul `400` „Skipped hive is not the current hive in batch“ (wie bei `inspect`). Danach ans Ende stellen, `skippedCount + 1` und `last_skip_id = actionId` setzen, Antwort `201`.
- **Migration** `internal/store/migrations/0011_batch_skip_action.sql`: `ALTER TABLE batch_inspection_hives ADD COLUMN last_skip_id TEXT;`. Es wird nur die letzte Aktions-ID je Eintrag gespeichert. Das reicht, weil die Warteschlange streng der Reihe nach sendet und nur unbestätigte Befehle wiederholt.
- **Auslassen** (`DELETE …/hives/{hiveId}`, `CancelBatchHive`): Steht der Eintrag schon auf `CANCELLED`, antwortet das Modul in **jedem** Status der Sammel-Durchsicht (auch `COMPLETED`) `200` mit ihr und ändert nichts. Ist `hiveId` nicht in der Sammel-Durchsicht, antwortet es `404` „Hive not in this batch“ (heute ein stilles `200`). Ein erledigter Eintrag bleibt erledigt und ergibt `200` wie heute.
- **Oberfläche, nur das Nötige** (`web/imkerei/src/lib/api.ts`, `api/hooks.ts`):
  - `useCreateBatch` vergibt die `id` (mit `newId()` aus `lib/save.ts`) einmal je Formular-Eingabe. Ein erneuter Klick nach einem Netzfehler schickt dieselbe `id`, ein geänderter Inhalt bekommt eine neue.
  - `useSkipBatchHive` schickt `{hiveId, actionId}` und behält die `actionId` beim erneuten Versuch für dasselbe Volk.
  - Kein neuer Text, keine neue Warteschlangen-Art.
- **Doku**: README „Sammel-Durchsicht“ (neuer Punkt „Wiederholung von Anlegen, start, skip, Auslassen“) und Abschnitt „API“ ergänzen.

## Nicht im Umfang
Alles, was ohne Netz geschieht: Warteschlangen-Arten, lokaler Fortschritt, Schnappschüsse (2g-ii-b). Ebenfalls nicht: `reorder`, `PATCH`, Löschen der Sammel-Durchsicht und eine Kern-Migration.

## Akzeptanzkriterien
1. Store-Test, tabellengetrieben: Anlegen mit `id` zweimal → beim zweiten Mal `ErrReplay` und genau eine Sammel-Durchsicht. Gleiche `id` mit anderem Stand oder anderer Völker-Menge → `ErrIDTaken`. Gleiche `id` nach `reorder`/`PATCH` → weiter `ErrReplay`.
2. API-Test: Anlegen mit `id` → `201`, gleicher Body → `200` mit gleicher `id`. Ohne Zugriff auf den Stand → `404`/`403` wie heute, auch wenn die `id` existiert (die Rechte werden zuerst geprüft). Ungültige `id` → `400`.
3. `start` zweimal → `201`, dann `200`, `startedAt` unverändert. `start` bei `COMPLETED` → `400`.
4. `skip` mit `{hiveId, actionId}` zweimal → `201`, dann `200`. `order` und `skippedCount` ändern sich nur einmal. Beide Antworten tragen dasselbe `current`.
5. `skip` mit `hiveId` ≠ aktuelles Volk → `400`, nichts geändert. Bekannte `actionId` an einem anderen Volk → `409`. `skip` ohne Body verhält sich wie heute (bestehende Tests bleiben grün).
6. Folge `skip` A (a1) → `inspect` B → Wiederholung von a1 → `200`, nichts geändert, A ist weiter dran.
7. Auslassen des letzten offenen Volks zweimal → `200`/`200`. Die Sammel-Durchsicht ist `COMPLETED`, der zweite Aufruf ändert `updatedAt` nicht. Volk nicht in der Sammel-Durchsicht → `404`.
8. Migration 0011 läuft auf einer Datenbank mit Daten aus 0006 bis 0010 (Migrationstest des Moduls).
9. Vitest: Ein zweiter `createBatch`-Versuch nach `ApiError(0)` schickt dieselbe `id`. Ein zweiter `skip`-Versuch für dasselbe Volk schickt dieselbe `actionId`. Das nächste Volk bekommt eine neue `actionId`.
10. `./scripts/check` grün. Die Browserprüfung `imkerei/batch` (falls vorhanden) bleibt grün.

## Sicherheit & Datenschutz
- Die Rechteprüfung (`EDITOR` am Stand) kommt bei allen vier Schritten vor der Prüfung auf eine Wiederholung. Eine fremde `id` oder `actionId` verrät deshalb nur „vergeben“ (`409`), ohne Inhalt, und nur Personen mit Schreibrecht am Stand. Eine UUID v4 lässt sich nicht erraten.
- `last_skip_id` ist eine Zufallskennung ohne Personenbezug. Kein Eintrag in `/vos/records` nötig. `/vos/export` und `/vos/erase` bleiben unverändert (eine Sammel-Durchsicht hat keinen Verfasser).
- Kennungen erscheinen nicht in Logs. Der Test in `log_test.go` zu den Routen bleibt gültig.

## Vorbild
Stockkarte (Fachmodell `BatchInspection`). Idempotenz-Schlüssel wie bei `inspect` in 2c-ii und beim Postfach des Kerns (Entscheidung 2026-10-24: „Idempotenz-Schlüssel und Outbox“).

## Später
- **2g-ii-b – Sammel-Durchsicht ohne Netz (Oberfläche):**
  - Neue Arten `batch.create`, `batch.start`, `batch.skip`, `batch.leaveOut` und `batch.inspect` in `QUEUE_KINDS`. `SaveCommand.method` bekommt dafür `DELETE`.
  - Abhängigkeiten über `createdAt` und eine gemeinsame Gruppe je Sammel-Durchsicht: Ein Konflikt hält alle späteren Befehle derselben Sammel-Durchsicht an.
  - Lokaler Fortschritt mit denselben Regeln wie der Store: erster offener Eintrag nach `order`, `skip` = `max+1`. Nach dem Abgleich übernimmt die App den Stand des Servers.
  - Schnappschuss der offenen Sammel-Durchsichten je Stand: nur IDs, Volk-Namen, `order`, `status`. Die Absage einer geplanten Durchsicht kommt als zweiter Befehl.
  - Browserprüfung „Sammel-Durchsicht offline anlegen und durchgehen, online gesendet“.
- **2g-ii-c:** volles Durchsicht-Formular und Schnellkontrolle am Volk ohne Netz.
- **2g-ii-d:** Planen ohne Netz.
- **2g-ii-e:** Warnung beim Abmelden bzw. Kontowechsel, solange Einträge warten.
