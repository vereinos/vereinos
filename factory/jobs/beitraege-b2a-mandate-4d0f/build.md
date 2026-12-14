## Runde 1
Status: FERTIG
Commits: 92073fd5 beitraege: SEPA mandates with encrypted IBAN and audit log (B2a)
Geändert:
- `modules/beitraege/module.json` – Version 2026.11.5 (2026.11.4 ist durch B4b-i belegt), `"data_key": true`, keine neuen Rechte.
- `internal/crypt/crypt.go` (+Test) – neues Paket, nur Standardbibliothek: `Load`/`New` (genau 32 Byte, Fehler ohne Schlüssel und ohne Pfad), HKDF-SHA256 mit den drei Infos aus der Spec, `Seal`/`Open` mit AES-256-GCM, 12-Byte-Nonce, `nonce‖ciphertext`, Zusatzdaten `mandates.iban\x00<id>`, `IBANHMAC`, `Check`.
- `internal/store/migrations/0003_mandates.sql` – `settings.key_check`/`mandate_seq`, `mandates` (STRICT, Status-CHECK mit allen vier Werten, `iban_hmac` indiziert, nicht UNIQUE, `ended_on`/`retain_until` nur zusammen), `payers.mandate_id … ON DELETE SET NULL`, `audit` (action `[A-Z_]{1,32}`, UPDATE-Trigger), `mandate_holds` (siehe unten).
- `internal/store/keys.go` – `KeyState` (ok/unavailable/changed), `CheckKey(KeyUse)` als einzige Stelle der Sperr-Regeln, `initKey` beim Start (schreibt `key_check` bei leerer DB, prüft Abweichung, NULL mit Mandaten und ein Probe-`Open`).
- `internal/store/audit.go` – `AuditRetainYears = 2` (eine Zeile), Aktionen als Go-Konstanten, DELETE-Trigger wird beim Start aus der Konstante geschrieben (`ensureAuditTrigger`), `PurgeMandates`.
- `internal/store/mandates.go` – `MandateRetainMonths = 14`/`MandateRetainUntil` (eine Stelle), Anlegen/Zuordnen/IBAN anzeigen/Löschen, `endOrphanedMandates` für alle Wege, Exporte.
- `internal/store/iban.go` – `ValidIBAN`: EWR-Längentabelle, mod 97, sonstige SEPA-Länder → `ErrIBANOutsideEEA`, kein Fehlertext mit Eingabe.
- `internal/store/data.go` – `Payer.MandateID`; `PutPayer` leert `mandate_id` bei anderem Zahlweg/Zahler, `DeletePayer` in Transaktion, beide rufen `endOrphanedMandates`.
- `internal/store/subjects.go` – Erase/Export nach Konzept 8; `EraseMember` gibt `Erased` zurück, `EraseAccount` meldet, ob `audit` bleibt.
- `internal/store/charges.go` – Vorschau und Lauf prüfen `CheckKey(KeyForCharges)`.
- `internal/store/validate.go` – `validText(s, max)` aus `validName` herausgelöst (Kontoinhaber 70 Zeichen).
- `internal/api/mandates.go`, `server.go`, `handlers.go`, `charges.go`, `vos.go`, `records.go` – sechs Routen, Fehlercodes, Schlüssel-Sperre vor Body/Kern-Aufruf, Erase/Export, Einträge `mandates`, `mandates_by`, `audit` und zwei TOMs.
- `cmd/beitraege/main.go` – `VOS_DATA_KEY_FILE`, Log der Schlüssel-Lage (nur Zustand), `PurgeMandates` in der täglichen Schleife (nur Anzahlen).
- `docs/datenschutz/beitraege.md`, `modules/beitraege/README.md` – Einträge, Fristen in Worten mit Beispiel, Verschlüsselung, „core.key aus dem Kern-Backup zurückholen“, Abschnitt „Prüfpunkt R5/R7“.
- Tests: `crypt_test.go`, `store/mandates_test.go`, `api/mandates_test.go` neu; `TestSchema`, `TestConformance`, `TestRecordsDocumented`, `TestRoles`, `TestPurge` (vorher `TestPurgeCharges` in main) erweitert.

Prüfungen: ./scripts/check – grün (web übersprungen, pnpm/node_modules fehlt im Worktree; `web/` unverändert)

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichungen von der Spec, begründet:**
  - Spalte `iban_head` (Land + Prüfziffer, 4 Zeichen): Die Spec verlangt die Maske `DE89 •••• 1234` auf Lese-Routen, die auch ohne Schlüssel laufen müssen; aus `iban_last4` allein geht das nicht. Die zwei Prüfziffern sind aus dem Rest der IBAN berechnet und verraten praktisch nichts.
  - Tabelle `mandate_holds(member, mandate_id ON DELETE CASCADE)`: `/vos/erase` muss idempotent antworten (conformtest prüft das). Nach dem ersten Erase sind `holder_member` und die Zahler-Zeile leer; ohne Merker käme beim zweiten Aufruf `retained` ohne `"mandates"`. Die Tabelle hält das Pseudonym nur so lange wie das Mandat. Ist ein Mitglied Kontoinhaber eines Mandats, über das andere weiter zahlen, bleibt sein Name/IBAN im Mandat – dann steht `"mandates"` ebenfalls in `retained` (die Spec nennt nur den REVOKED-Fall; so ist `retained` ehrlich). Der Member-Export zeigt nach dem Erase keine Mandate mehr (kein Verweis über `holder_member`); falls gewünscht, könnte er sie über `mandate_holds` nennen.
  - Audit-DELETE-Trigger nicht in der Migration, sondern beim Start aus `AuditRetainYears` geschrieben (`ensureAuditTrigger`, nur wenn der Text abweicht): Sonst wäre eine Friständerung nach R7 eine neue Migration statt einer Zeile. Zweiter Start ändert das Schema nicht (Test).
  - `DELETE /api/mandates/{id}` ist bei `key_changed` erlaubt (braucht keinen Schlüssel, Spec sperrt nur Anlegen/Zuordnen/Anzeige/Sollstellung), bei `key_unavailable` aber `503` (Spec: alle Mandats-Routen außer Lesen).
  - Zusätzliche Audit-Details `PAYERS`, `ENDED`, `REVOKED` (Zuordnung ersetzt, Mandat ohne Zahler beendet, bei Erase widerrufen; beim Erase mit `sub = NULL`) für die spätere Kassenprüfung (B6).
- Beendet ein Zahlerwechsel ein Mandat, bleibt `status = ACTIVE` mit `ended_on`; „beendet“ heißt überall `ended_on IS NOT NULL`. Nur Erase setzt `REVOKED`.
- Fristlauf nimmt wie `PurgeCharges` das frühere Datum aus Store-Uhr und `date('now')`; der Audit-Trigger nutzt `date('now')`, daher bricht der Fristlauf nie am Trigger.
- Log-Test (`TestMandateLogs`) sucht IBAN und Teile (inkl. letzte 4/8 Zeichen), Kontoinhaber, Referenz, Mandats-IDs, Pseudonyme und Subjects; der DB-Dateitest (`TestMandates`) durchsucht Datei und WAL nach IBANs und ihren BBAN-Teilen.
- Unbekanntes Pseudonym bei Mandaten ergibt laut Spec `400 invalid` (andere Routen: `422 unknown_member`).

## Runde 2
Status: FERTIG
Commits: 02546e12 beitraege: keep mandate ID out of the broken-date error
Geändert:
- modules/beitraege/internal/store/mandates.go – Der Fehlertext bei einem kaputten `last_collected_on` nennt keine Mandats-ID mehr („store: orphaned mandate: last_collected_on is not a date“).
- modules/beitraege/internal/api/mandates_test.go – neuer Test `TestMandateLogsBrokenDate`: Bei einem beschädigten Datum scheitert die Löschung mit 500. Die Fehlerzeile steht im Log, die Mandats-ID nicht (AK 12). Gegenprobe: Mit dem alten Text schlägt der Test fehl.
- modules/beitraege/internal/store/subjects.go – Doku-Kommentar von EraseMember neu umbrochen.
Prüfungen: ./scripts/check – grün (web übersprungen, `web/` unverändert)
Review-Punkte:
- security 1 (Mandats-ID im Fehlertext/Log): behoben, mit Test.
- code 1 (Kommentar-Umbruch EraseMember): behoben.
- code 2–4: Nach Vorgabe des Auftraggebers nicht angefasst. Sie betreffen keine Texte im Code, sondern Verhalten bzw. Vermerke für README/B5/B2b; dafür ist der Maintainer bei R5/R7 zuständig.
Hinweise für Reviewer: Nur die drei Dateien oben geändert, kein Verhalten außer dem Fehlertext.
