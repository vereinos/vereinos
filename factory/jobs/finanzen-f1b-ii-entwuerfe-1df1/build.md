## Runde 1
Status: FERTIG
Commits: ed7e35f5 finanzen: drafts, late entries, cash floor, restore lock, daily run (auf main 9e0bab02 mit F1a-ii und F1b-i, per `git merge main` übernommen – Fast-Forward, kein Konflikt)
Geändert:
- `store/migrations/0004_drafts_floors.sql` – `entries.late`, `settings.anchor_month` (CHECK YYYY-MM), `drafts` (STRICT, payload JSON 2–16384 Byte, Index `created_by_sub`), `number_floors` je Konto und Jahr mit `number_floors_immutable`/`_retained`; Nachtrag: Trigger `entry_lines_with_entry` (keine Position zu Umbuchungen, `line_no` lückenlos, Summe ≤ Betrag ⇒ an eine gebuchte Buchung lässt sich nichts anhängen).
- `retention/retention.go` – `LateCashDays=1`, `LateBankDays=10`, `Late()`, `AuditPurgeBefore()` (wie spenden).
- `store/entries.go` – `Entry.Late`, `ErrCashNegative`/`CashNegativeError`, `ErrRestoreUnconfirmed`, `MaxNumber=999999`; `nextNumber` = max(MAX+1, MAX(floor)); `insertEntry` setzt `late`; `BookEntries` → `book()` (in Tx, auch von `BookDraft` genutzt) mit Restore-Prüfung und Kassenprüfung nach dem ganzen Stapel; `ReverseEntry` mit Restore- und Kassenprüfung.
- `store/cash.go` – `checkCash` (Tagesendbestand ab `booked_on` bis Jahresende, TAKINGS zählt als Einnahme), `checkRestore`/`restorePending`.
- `store/restore.go` – `RestoreStatus`, `AckRestore` (Paare Konto × eröffnetes Jahr ab Jahr(restored_at, Berlin) bis heute), `readFloors`/`covered` für `after_restore`.
- `store/chain.go` – `NumberGap.AfterRestore`.
- `store/drafts.go` – CRUD, Fristen, Erinnerung, `BookDraft`, `PurgeDrafts`.
- `store/purge.go` – `PurgeRecords` (je Jahr eine Tx, Positionen zuerst, `RECORDS_PURGED`), `AnchorMonth`/`SetAnchorMonth` (`ANCHOR_SENT`).
- `store/audit.go` – neue Aktionen/Details, `PurgeAudit`, `rowsAffected`.
- `store/accounts.go` – `ErrOpeningLocked` (Nachtrag); `store/subjects.go` – Export `drafts`, `number_floors_set`; Erase löscht Entwürfe und leert `number_floors.set_by_sub`; `store/keys.go` – `RestorePending` nutzt `restorePending`.
- `internal/notify` – Kopie von spenden; `internal/daily` – Fristlauf und Monatsanker; `internal/fakecore` – Benachrichtigungs-Endpunkt.
- `api/server.go`, `api/entries.go`, `api/drafts.go` – Routen Entwürfe/Restore, `draft_id`, Fehlercodes (`cash_negative` mit `day`, `restore_unconfirmed`, `restore_not_pending`, `unconfirmed`, `draft_not_found`, `too_many_drafts`, `opening_locked`); `api/records.go` – `drafts` (nicht mehr angekündigt), `number_floors`, Maßnahmen Monatsanker/Restore-Sperre.
- `cmd/finanzen/main.go` – Sender und `daily.Loop`; `module.json` 2026.11.4, `core.notifications.send`, `finanzen.anchor`; Dockerfile-Kommentar.
- Tests: `store/f1b2_test.go` (AK 1–6, 7/8 auf Store-Ebene, 9, Nachtrag), `api/f1b2_test.go` (AK 2, 3, 5–8, 11, Nachtrag), `daily/daily_test.go` (AK 9-Log, 10), `retention_test.go`; bestehende Tests angepasst (Schema-Version 4, 12 Tabellen; `newBooks` setzt einen Anfangsbestand der Kasse, weil die alten Tests Bar-Ausgaben ohne Bestand buchten).
- Doku: `docs/finanzen-verfahren.md` (Abschnitte 5, 6, 7, 9, Änderungsverzeichnis), `modules/finanzen/README.md` (API Stand F1b-ii, Entwürfe, Wiederherstellung, Täglicher Lauf), `docs/datenschutz/finanzen.md` (Zeilen `drafts`, `number_floors`, Maßnahmen, Auskunft/Löschung, neue Prüfpunkte R2-c, R4-g–i).
Prüfungen: ./scripts/check – grün (`# skipped 0`, web nach `pnpm install --frozen-lockfile --offline`). Zusätzlich `go test -race ./modules/finanzen/...` im Image golang:1 mit CGO – grün.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **AK 9 mit anderen Jahren:** Die Trigger `*_retained` und die Grenze `min(heute, date('now'))` rechnen mit der echten Uhr von SQLite. Mit der Testuhr auf 2037-01-01 bleiben Buchungen von 2026 deshalb stehen – das prüft `TestPurgeByDatabaseDay` ausdrücklich. Den eigentlichen Fristlauf prüft `TestPurge` um zehn Jahre verschoben: Uhr 2026-01-01, 2015 gelöscht, 2016 bleibt, `RECORDS_PURGED`, Entwürfe, `audit_log`, zweiter Lauf löscht nichts.
- **Obergrenze von `number`:** 0003 hat keine Obergrenze. Ich habe `MaxNumber = 999999` eingeführt (wie `MaxSeq` in spenden, CHECK in `number_floors`); `nextNumber` lehnt darüber mit `ErrInvalid` ab.
- **`anchor_month`** speichert den verankerten (abgelaufenen) Monat, verglichen wird mit dem Vormonat von heute (Berlin). Beim allerersten Lauf nach der Installation geht also sofort ein Anker für den Vormonat raus (Stand beim Versand). „Nur nach 202“ ist wörtlich umgesetzt (`status == 202`, spenden nimmt jedes 2xx).
- **300 Zeichen:** Der Kern erlaubt je Sprache nur 300 Zeichen Text; eine Zeile mit 64-Hex-Kopf hat ~90. Es passen also etwa 3 Jahre. Reihenfolge: unterbrochene Ketten, dann neueste Jahre; was nicht passt, fehlt (README/Verfahrensdoku sagen das). Bitte fachlich prüfen (R4-i).
- **Index bei `cash_negative` im Stapel:** geprüft wird nach dem ganzen Stapel (die Reihenfolge innerhalb des Stapels zählt nicht, nur die Tage); `Index` ist die erste Eingabe des Kontos (auch als Ziel einer Umbuchung) mit `booked_on` ≤ Tag. Bei mehreren Kassen gewinnt der kleinste Index.
- **Sperre des Anfangsbestands** nur in Go (`opening_locked`), kein Trigger: F4a muss beim Übertrag (`CARRIED`) ins Folgejahr, in dem oft schon gebucht ist, eine eigene Regel finden – ein Trigger hätte das verbaut. Derselbe Betrag noch einmal bleibt ein `200` ohne Änderung.
- **Entwürfe:** `GET /api/drafts` zeigt alle offenen Entwürfe des Vereins (nicht nur eigene), Limit 200 gilt vereinsweit. `PUT` auf ein Barkassen-Konto nach dem Anlagetag lässt den Entwurf sofort ablaufen (Antwort `200` mit `expires_on` in der Vergangenheit, danach `404`). Ein deaktiviertes Konto ist für Entwürfe erlaubt.
- **`acknowledged_at`** ist der zuletzt bestätigte Markierungszeitpunkt (`settings.restore_ack`), nicht die Uhrzeit der Bestätigung (die steht in `number_floors.set_at` und im Prüfprotokoll). `next_numbers` ist ohne gültige Markierung leer; eine kaputte Markierung lässt sich nicht bestätigen (wie spenden) – der Betreiber muss sie reparieren.
- Kleinkram: Rechte-Tabelle im README nannte Freigaben „ab F1b-ii“ – jetzt F4d (die Spec hat keine Freigaben); ebenso `approvals` im Verarbeitungsverzeichnis.

## Runde 2
Status: FERTIG
Commits: 998a06b4 finanzen: check cash boxes per account and year in a batch
Geändert:
- modules/finanzen/internal/store/entries.go – `touched` ist nach (Konto, Jahr) geschlüsselt; `checkCash` läuft je Gruppe ab dem frühesten `booked_on` dieser Gruppe, Gruppen sortiert nach Konto, dann Jahr; `Index` bleibt die erste Eingabe der Gruppe mit `booked_on` ≤ Tag, bei mehreren Gruppen der kleinste.
- modules/finanzen/internal/store/drafts.go – Kommentar in `BookDraft`: `in` wird nicht gegen den Entwurf geprüft, weil der Entwurf nur eine Vorlage ist und `in` wie jede Buchung geprüft wird.
- modules/finanzen/internal/store/f1b2_test.go – `TestCashNegativeBatch` um einen Stapel über den Jahreswechsel ergänzt (Bar-Einnahme 30.12.2026, Bar-Ausgabe 05.01.2027 ohne Anfangsbestand 2027): `ErrCashNegative` (HTTP 409 `cash_negative`), Index 1, Tag 2027-01-05, keine Buchung und kein Audit-Eintrag geschrieben. Der Test schlägt ohne die Änderung in entries.go fehl.
Prüfungen: ./scripts/check – grün (fail 0, skipped 0)
Review-Punkte:
- review-code-1 #1 / review-security-1 #1 (Kassenprüfung je Konto und Jahr): behoben.
- review-code-1 #2 (checkCash lädt das ganze Jahr): kein Handlungsbedarf laut Review, unverändert.
- review-code-1 #3 (Kommentar BookDraft): behoben.
Hinweise für Reviewer: Der Jahreswechsel-Test nutzt `clockFixture` (Uhr 31.12.2026, dann 10.01.2027 und `OpenYear(2027)`), weil Jahre nur der Reihe nach eröffnet werden und Buchungen in der Zukunft abgelehnt werden.
