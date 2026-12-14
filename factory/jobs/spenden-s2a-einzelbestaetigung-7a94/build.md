## Runde 1
Status: FERTIG
Commits: 68498172 spenden: single money receipts with numbers, sealed copy, hash chain
Geändert:
- `modules/spenden/internal/store/migrations/0004_receipts.sql` – neu: `receipts`, `receipt_items`, `number_floors` (mit `retain_until` für den Fristlauf), Spalten `settings.backup_confirmed_at`/`fee_clause`, Trigger gegen Ändern/frühes Löschen; `replaces_id` ohne Fremdschlüssel, damit die alte Bestätigung vor ihrem Ersatz gelöscht werden kann.
- `internal/store/receipts.go` – neu: Typen und Funktionen der Schnittstelle für S2b (`PrepareReceipt`, `IssueReceipt`, `OpenReceipt`, `Receipts`, `VerifyChain`, `PurgeReceipts`, `DonorRecipient`, `ValidAddress`, `ChainStart`), Fehler der Sperren.
- `internal/store/restore.go` – neu: `AckRestore` (Nummern je Jahr in `number_floors`), `NextNumbers`.
- `internal/store/keys.go` – `RestorePending` → `RestoreLocked` (Name der Schnittstelle), `RestoredAt`, HKDF-Zweck `spenden receipt enc v1`; `store.go` leitet den Schlüssel ab.
- `internal/store/settings.go`, `audit.go` – `fee_clause`, `backup_confirmed_at`, `ConfirmBackup`; Aktionen `RECEIPT_ISSUED`, `RESTORE_ACK`, Detail `BACKUP_CONFIRMED`.
- `internal/store/exemptions.go` – Lesen in der Transaktion, `409 in_use` beim Löschen eines genutzten Bescheids.
- `internal/store/donations.go` – Storno einer bestätigten Zuwendung `ErrDonationReceipted`.
- `internal/store/subjects.go` – Export/Löschung: Bestätigungen und Untergrenzen je Konto, entschlüsseltes Doppel je Mitglied, `retained` `receipts`.
- `internal/words` – neu: `Euro(cents)` mit Tabellentest.
- `internal/printout` – neu: `MoneyReceipt`, `Footer`, `Money`, CSS mit Hash in der CSP, Golden-Files `testdata/freistellung-fee.html` und `testdata/feststellung60a-nofee.html`.
- `internal/api/receipts.go` – neu: Vorschau, Ausstellen, Liste, Restore-Bestätigung, `recipientFor`; `handlers.go` (Einstellungen mit `restored_at`, `next_numbers`, `backup-confirmed`), `server.go` (Routen, Codes), `vos.go`, `records.go` (Datenart Doppel, `receipts_issued_by`, TOMs).
- `internal/daily/daily.go` – Fristlauf löscht Bestätigungen vor den Zuwendungen.
- Tests: `store/receipts_test.go`, `api/receipts_test.go`, `printout/printout_test.go`, `words/words_test.go`, `daily/daily_test.go`, angepasst `store_test.go`, `donors_test.go`, `vos_test.go` (Konformität jetzt mit Bestätigung).
- `README.md`, `docs/datenschutz/spenden.md` (Abschnitt „Prüfpunkte R8/R14“ wörtlich aus der Spec), `docs/backup.md` (`spenden` ausdrücklich, E13), `module.json` 2026.11.4.
Prüfungen: ./scripts/check – grün (`# skipped 0`)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **AK 4 „gelöschte letzte Bestätigung“:** Mit `seq = max(MAX(seq)+1, MAX(floor))` aus der Spec ist eine gelöschte *letzte* Bestätigung über die Kette allein nicht erkennbar. `VerifyChain` prüft deshalb zusätzlich, ob es zu jedem `RECEIPT_ISSUED` im Prüfprotokoll (2 Jahre) des Jahres noch die Bestätigung gibt; dann `broken` mit der nächsten Nummer nach der letzten vorhandenen. Danach greift nur noch die Nummer auf Papier (README „Grenzen“).
- `PrepareReceipt` nimmt `donorID == ""` als „Spender der Zuwendungen“ an, damit das API die Sperren in der Reihenfolge der Spec prüfen kann (404 erst nach den Bescheid-Sperren). Signatur unverändert.
- `ChainResult` hat zusätzlich `CopiesChecked` (ohne Schlüssel `ok` werden die Doppel nicht verglichen); `Receipt` hat Felder mit `json:"-"` (u. a. `SHA256` für die Fußzeile).
- Empfänger-Codes liegen nach der Sperren-Kette: Externer mit `recipient` → `400 invalid`, ohne Anschrift → `409 address_missing`; Mitglied ohne `recipient` ebenfalls `409 address_missing`; Name aus dem Register (`503 core_unavailable`, `422 unknown_member`).
- `PUT /api/settings` ersetzt wie bisher alle freien Felder: Ein PUT ohne `fee_clause` setzt die Antwort zurück auf „nicht beantwortet“ (README).
- `printout.MoneyReceipt` lehnt `ReplacesNumber` ab (Vermerk „ersetzt Nr. …“ kommt mit S2b), statt ihn still zu verlieren. Die Seite hat keinen Druck-Hinweis (anders als `beitraege`), damit nichts außer dem Mustertext auf ihr steht.
- Die gespeicherte Seite endet vor `</body>`; `Footer` liefert Fußzeile und schließende Tags. Hash und Doppel sind über diese Seite ohne Fußzeile.
- Vorschau schreibt nichts ins Prüfprotokoll (AK 9), auch nicht `ADDRESS_SHOWN` für Externe.
- `GET /api/settings` `next_numbers` nennt Jahre mit Bestätigungen **oder** `number_floors`-Zeilen.
- Prüfpunkte R8/R14: Maintainer prüft die beiden Golden-Files vor dem Merge.

## Runde 2
Status: FERTIG
Commits: 299430f9 spenden: log address in preview, refuse ack without restore
Geändert:
- `internal/api/receipts.go` – Vorschau mit Anschrift `DONOR` schreibt `ADDRESS_SHOWN` für den Spender (vor der Antwort; scheitert das Protokoll, keine Seite).
- `internal/store/receipts.go` – `AddressShown`, `ErrRestoreNotPending`; `missingIssued` filtert das Jahr (Berliner Jahresgrenzen als `at`-Bereich) in SQL mit `LIMIT 1`; Kommentar an `PrepareReceipt`, dass `IssueReceipt` alle Sperren selbst prüft (Massenlauf S2b ohne Vorlauf).
- `internal/store/restore.go` – `AckRestore` nur bei aktiver Sperre, sonst `ErrRestoreNotPending`.
- `internal/api/server.go` – Code `409 restore_not_pending`.
- Tests: `api/receipts_test.go` (Vorschau eines Externen: `ADDRESS_SHOWN`, keine Bestätigung, nächste Nummer gleich; zweite Restore-Bestätigung `409`, keine neue `number_floors`-Zeile), `store/receipts_test.go` (zweites `AckRestore`, gelöschte letzte Bestätigung von 2026 bricht 2026, nicht 2027).
- `README.md` (Vorschau, Code `restore_not_pending` mit Text de/en), `docs/datenschutz/spenden.md` (Vorschau protokolliert; Restrisiko ungesalzener `html_sha256`).
Prüfungen: ./scripts/check – grün (`# skipped 0`)
Review-Punkte:
- security 1 [mittel] Vorschau ohne Protokoll – behoben (`ADDRESS_SHOWN`). AK 9 präzisiert: Nach der Vorschau sind `receipts` und die nächste Nummer unverändert; im `audit` steht höchstens `ADDRESS_SHOWN` (nur bei Externen, Anschrift `DONOR`).
- security 2 [niedrig] wiederholtes `AckRestore` – behoben (`409 restore_not_pending`).
- security 3 [niedrig] `html_sha256` ungesalzen – als Restrisiko dokumentiert. **Vormerkung für S2b:** Prüfwert als HMAC mit einem aus `core.key` abgeleiteten Schlüssel (Kettenverknüpfung bleibt ohne Schlüssel prüfbar) oder eine zufällige Nonce in der Seite.
- code 1 [niedrig] Jahresfilter in SQL – behoben.
- code 2 [niedrig] Kommentar an `PrepareReceipt` – behoben.
- code 3 [niedrig] `Footer(…, Duplicate)` ohne eigenen Fall im Einsatz – bereits in `TestFooter` geprüft; Einsatz kommt mit S2b.
Hinweise für Reviewer: Der Prüfprotokoll-Eintrag der Vorschau läuft in einer eigenen kleinen Transaktion nach dem Rendern; die Seite geht nur hinaus, wenn er geschrieben ist.
