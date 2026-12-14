## Runde 1
Status: FERTIG
Commits: 3bb1ad4e finanzen: optional four eyes for reversals (F4d-i)

**Migration wird beim Merge umbenannt:** Der Migrationslauf (`store.migrate`) verlangt Nummern ab 0001 ohne Lücke („out of sequence“). Deshalb liegt die Migration im Worktree als `0015_approvals.sql` (nächste freie Nummer), reserviert ist 0017. Beim Merge nach 0015 (Folgejahr) und 0016 (Rücklagen) in `0017_approvals.sql` umbenennen. Der Inhalt hängt nicht von der Nummer ab; die Tests finden die Migration über den Dateinamen `*_approvals.sql` (`approvalsMigration`). Die Rückbau-Tests `TestMigrateToBudgets` und `TestMigrateToCashBoxClosings` nutzen `undoApprovals` (DROP TABLE approvals, DROP COLUMN four_eyes) – kommen 0015/0016 dazu, brauchen sie deren Rückbau ebenso.

Geändert:
- `modules/finanzen/internal/store/migrations/0015_approvals.sql` – `settings.four_eyes` (0/1, Standard 0), Tabelle `approvals` STRICT mit CHECKs (JSON gültig, `$.action`/`$.entry_id` = Spalten, Hash 64 hex, `decided_by_sub <> requested_by_sub` bei CONFIRMED), Trigger insert/immutable/retained wie `year_reopenings`, `retain_until` ganz unveränderlich, UNIQUE (action, object_id) WHERE PENDING.
- `store/approvals.go` (neu) – `RequestReverse`, `ConfirmApproval`, `CancelApproval`, `ExpireApprovals`, `Approvals`, `Approval`, `ApprovalsBy`, `eraseApprovals`, `PurgeApprovals`; gemeinsame Helfer `requestTable`, `expireDue`, `decide`, `onPending` (generisch), `eraseRequests` für beide Tabellen.
- `store/reopening.go` – nutzt die Helfer (`reopeningTable` mit `retainOnDecide` = `ReopenRetainUntil`, also verhaltensgleich); `pendingReopening` entfällt (in `onPending` aufgegangen); `ErrExpired`-Text jetzt „request expired“ (gemeinsam).
- `store/entries.go` – `ReverseEntry` geteilt in `checkReverse` (Vorprüfung, auch für den Antrag) und `reverse` (Wirkung in tx, auch für die Bestätigung); `ReverseEntry` liefert bei `four_eyes = 1` `ErrFourEyes` (in seiner Transaktion gelesen, kein Rennen mit dem Schalter); sonst unverändert (gleiche Reihenfolge der Prüfungen und ID-Vergabe).
- `store/settings.go` – `four_eyes` in `Settings`/`SettingsInput` (fehlt = unverändert, `coalesce`), `FOUR_EYES_ON`/`OFF` nur bei echter Änderung.
- `store/audit.go` – Aktion `APPROVAL`, Details `FOUR_EYES_ON`/`FOUR_EYES_OFF`.
- `store/subjects.go` – Export `approvals` (mit Payload, `requested`/`decided`), Erase ruft `eraseApprovals`.
- `store/subcash.go` – `entryAccounts(q)` für den Teilkassen-Filter der Freigaben.
- `store/closing.go` – Aufruf `expireDue(…, reopeningTable)`.
- `retention/retention.go` – `ApprovalDays = 7`.
- `api/approvals.go` (neu), `api/server.go` (Store-Interface, vier Routen, Fehler `approval_pending`, `approval_closed`, `payload_mismatch`), `api/entries.go` (202 bei `ErrFourEyes`), `api/vos.go` (`retained` nennt `approvals`), `api/records.go` (Eintrag `approvals` vollständig statt „noch nicht erhoben“).
- `daily/daily.go` – `ExpireApprovals` und `PurgeApprovals` im Tagelauf, Log nur Anzahlen.
- Tests: `store/approvals_test.go`, `api/approvals_test.go`, `daily/daily_test.go` (TestExpireApprovals); angepasst: `TestSchema` (26 Tabellen, neue Trigger), `TestPartialTable` (3 neue Teilkassen-Routen), `TestPairAccountNoLeak` (Freigabe-Routen), zwei Rückbau-Migrationstests (s. o.).
- Doku: `docs/finanzen-verfahren.md` Abschnitt 15 „Vier-Augen“ + Änderungsverzeichnis; `docs/datenschutz/finanzen.md` (Stand, Betroffene, `audit_log`, Zeile `approvals`, Auskunft/Löschung, Logs); `modules/finanzen/README.md` und `module.json` → 2026.11.45.
- `web/finanzen/src/locales/{de,en}.json` + `i18n.test.tsx` – nur zwei Übersetzungen `audit.detail.FOUR_EYES_ON/OFF`, damit die Prüfseite (zeigt `SETTINGS_CHANGED`) keine Rohschlüssel zeigt; keine neue Oberfläche.

Prüfungen:
- `./scripts/check` – grün: „✓ all checks passed“, „# tests 78 / # pass 78 / # fail 0 / # skipped 0“; Web-Tests u. a. finanzen 897/897 (vorher `pnpm install` im Worktree nötig, sonst wurde der Web-Teil übersprungen).
- `./scripts/browsercheck --module finanzen` – Exit 0, 80/80 grün, 171 Tests bestanden, Vorjahr grün (Bericht `.cache/browsercheck/20261130T085927Z`).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Ablauf in der API: `reverseEntry` ruft `ReverseEntry`; nur bei `ErrFourEyes` (Schalter in derselben Transaktion gelesen) folgt `RequestReverse` → 202. Wird zwischen beiden Aufrufen ausgeschaltet, entsteht trotzdem nur eine Freigabe (harmlos); eingeschaltet kann nie ohne Freigabe gebucht werden.
- Umbuchung: Freigabe nennt immer die `TRANSFER_OUT`-Hälfte (`object_id` = `payload.entry_id`), damit der UNIQUE-Index beide Hälften abdeckt.
- Bestätigung: Reihenfolge `same_person` → `payload_mismatch` → Integrität (SHA der gespeicherten Payload gegen Spalte) → Wirkung aus der Payload (`DisallowUnknownFields`) als anfragende Person; Fehler rollen zurück, Freigabe bleibt PENDING. Abgelaufene werden wie beim Wiederöffnen committet und `409 expired`.
- Rechte: confirm `anyRight {bestaetigen, buchen}` ohne Teilkasse; GET und cancel `partialFiltered` (Teilkasse nur auf eigenen Konten, cancel nur eigene → sonst 403). Ablehnen darf jede Person mit Buchen/Bestätigen (Entscheidung 1).
- `retain_until` = Antragstag + 1 Jahr, ändert sich nie (auch nicht bei Entscheidung) – anders als bei `year_reopenings`, deshalb `retainOnDecide` nil.
- Fristlauf der Freigaben schreibt `RECORDS_PURGED` mit Objekt `approvals` (kein Jahr).
- Wiederöffnen: Verhalten unverändert, alle bestehenden Wiederöffnen-Tests unverändert grün; geteilt wurden auch die Erase-Schritte (`eraseRequests`), weil sie für beide Tabellen gleich sind.
- Mit `four_eyes = 0` ist kein bestehender Storno-Test geändert; `GET /api/settings` enthält zusätzlich `"four_eyes": false` (verlangt die Spec).

## Runde 2
Status: FERTIG
Commits: 8705b8e7 Merge main into factory/finanzen-f4d-vier-augen-c255
Geändert (Abgleich mit main: Plan Folgejahr 0015, Rücklagen F6-i 0016):
- Konflikte: `docs/datenschutz/finanzen.md`, `docs/finanzen-verfahren.md`, `modules/finanzen/README.md`, `internal/api/{records,server,vos}.go`, `internal/store/{audit,subjects}.go`, `internal/store/{budgets,cashboxclosing,store}_test.go` – jeweils beide Seiten erhalten (Rücklagen zuerst, dann Freigaben).
- `migrations/0015_approvals.sql` → `0017_approvals.sql`, Inhalt unverändert (der Kopfkommentar nennt noch „section 15“; bewusst nicht angefasst, weil der Inhalt gleich bleiben soll).
- Rückbau-Tests: `TestMigrateToBudgets`/`TestMigrateToCashBoxClosings` entfernen `undoApprovals` + Rücklagen-Tabellen; `TestMigrateToReserves` (von main) entfernt jetzt zusätzlich `undoApprovals`, sonst schlüge 0017 beim Neuaufbau fehl; `TestMigrateToBudgetNextYear` nimmt nur Migrationen < 0015 und bleibt unverändert; `TestMigrateToApprovals` findet die Migration über den Dateinamen.
- `TestSchema`: 28 Tabellen; Triggerliste um die 9 Trigger von `reserves`/`reserve_moves` und die Freigabe-Trigger ergänzt. `TestPartialTable`/`TestPairAccountNoLeak` laufen über `routes()` und enthalten so die Rücklagen-Routen (nicht teilkassenfähig) und die Freigabe-Routen.
- `/vos/export` (Reserves, ReserveMoves, Approvals), `/vos/erase` (`retained` mit `reserve_moves` und `approvals`), `/vos/records`, Prüfprotokoll-Aktionen/-Details (`RESERVE_CHANGED`, `APPROVAL`, `MOVE_*`, `FOUR_EYES_*`) zusammengeführt; Fristlauf-Log in `daily/daily.go` automatisch gemergt (Rücklagen-Zahlen + eigene Zeilen für Freigaben).
- Verfahrensdoku: Rücklagen bleibt Abschnitt 15, Vier-Augen wird **16** (Verweise in `approvals.go`/`settings.go` und Änderungsverzeichnis angepasst, Eintrag F4d-i mit 2026.11.47 nach F6-i). Datenschutz-Doku: `audit_log`, Auskunft/Löschung und Logs nennen Rücklagen und Freigaben.
- Version finanzen 2026.11.47 (`module.json`, README).
Prüfungen:
- `./scripts/check` – grün: „✓ all checks passed“, „# tests 78 / # pass 78 / # skipped 0“ (`web/node_modules` vorhanden).
- `./scripts/browsercheck --module finanzen` – Exit 0, 84/84 grün, 175 Tests bestanden, Vorjahr grün (`.cache/browsercheck/20261130T100428Z`).
Review-Punkte:
- Kommentar an `RequestReverse`: liest `four_eyes` nicht, der Aufrufer fragt nur bei eingeschaltetem Schalter – behoben.
- Abschnitt 16: Einleitungssatz in Alltagssprache und Satz, dass bei Ablehnen, Zurückziehen oder Ablauf kein Storno stattfindet – behoben.
Hinweise für Reviewer: nur Merge, Umbenennung und die zwei kleinen Review-Punkte; keine Verhaltensänderung an Freigaben oder Rücklagen.

## Abgleich mit main (nach Stand-Schutz)
Status: FERTIG
Commits: 5b651b4f Merge main into factory/finanzen-f4d-vier-augen-c255
Konflikte (beide Seiten erhalten):
- `docs/finanzen-verfahren.md`: Änderungsverzeichnis jetzt 44 → 45 → 46 (Stand-Schutz) → 47 (F4d-i); Abschnitt 14 (Haushaltsplan mit Stand-Schutz) von main unverändert, Vier-Augen bleibt Abschnitt 16.
- `modules/finanzen/README.md`: Stand 2026.11.47, Aufzählung F4d-i → Stand-Schutz Haushaltsplan → F6-i → …
- `modules/finanzen/module.json`: Version 2026.11.47.
Zusätzlich: Kopfkommentar von `migrations/0017_approvals.sql` verweist jetzt auf section 16 (nur Kommentar).
Prüfungen: ./scripts/check – grün („✓ all checks passed“, „# skipped 0“); keine Konfliktmarker in docs/ und modules/. Browsercheck läuft beim Orchestrator.
