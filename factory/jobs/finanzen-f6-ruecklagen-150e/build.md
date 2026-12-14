## Runde 1
Status: FERTIG
Commits: db77e161 finanzen: reserves under § 62 AO with moves and cash report (F6-i)

**Migration wird beim Merge umbenannt:** im Worktree `0015_reserves.sql`, weil 0015 (Plan fürs Folgejahr) noch nicht auf `main` liegt und der Migrationslauf keine Lücke verträgt. Beim Merge nach `0016_reserves.sql` umbenennen (bzw. nächste freie Nummer). Nichts hängt von der Nummer ab: `TestMigrateToReserves` sucht die Version über den Dateinamen `*_reserves.sql`, die angepassten Alt-Tests löschen `version >= 14` bzw. `>= 13` und droppen die Rücklagen-Tabellen mit.

Geändert:
- `store/migrations/0015_reserves.sql` (neu): `reserves`, `reserve_moves` STRICT mit CHECKs und Triggern (Insert-Kollision/REPLACE, Unveränderlichkeit außer `created_by_sub` → NULL und steigendem `retain_until`, Löschsperre, Gesamtsaldo ≥ 0, Gegeneintrag spiegelt ein Original und nie einen Gegeneintrag, `retain_until` der Reserve per Trigger angehoben).
- `store/reserves.go` (neu): Anlegen, Löschen, Bewegung, Gegeneintrag, Jahresliste mit Ständen, Hinweisen und Überlaufprüfung, Detail, `ReserveMovesBy`. Arten-Liste genau einmal: `store.ReserveKinds` + CHECK in der Migration.
- `store/audit.go`: `RESERVE_CHANGED`, Details `MOVE_RECORDED`, `MOVE_REVERSED`.
- `store/overview.go`: Feld `Reserves` (`json:"-"`) aus derselben Transaktion, nur für den Kassenbericht; JSON der Übersicht unverändert (Test).
- `store/purge.go`: Rücklagen samt Bewegungen im Fristlauf (siehe Hinweise).
- `store/subjects.go`: Export `reserves`/`reserve_moves` (id, Jahr, Art), Erase leert `reserves.created_by_sub`.
- `api/reserves.go` (neu), `api/server.go` (Store-Interface, 6 Routen, 3 Fehlercodes – nur angehängt), `api/vos.go` (`retained` `reserve_moves`), `api/records.go` (Einträge `reserves`, `reserve_moves`; Satz im `audit_log`-Eintrag ergänzt).
- `printout/reserves.go` (neu), `printout/report.go` (Feld + Template-Einhängung nach Soll und Ist). `report.css` **nicht** geändert; Tabelle nutzt die vorhandene Klasse `stack`.
- Tests: `store/reserves_test.go`, `api/reserves_test.go`, `printout/reserves_test.go`; angepasst `store/budgets_test.go` (`TestMigrateToBudgets` unabhängig von späteren Migrationen), `store/cashboxclosing_test.go` (droppt Rücklagen-Tabellen), `store/store_test.go` (27 Tabellen).
- Doku: `docs/finanzen-verfahren.md` Abschnitt 15 + Änderungsverzeichnis, `docs/datenschutz/finanzen.md` (zwei Zeilen, Prüfprotokoll, Auskunft/Löschung, Logs), `modules/finanzen/README.md`, `module.json` 2026.11.46.

Golden-Dateien: **neu** `printout/testdata/report_reserves.html`; **keine** bestehende geändert (`TestReportWithoutReserves` prüft `report_draft.html` und `report_budget.html` byte-gleich ohne Rücklagen und mit einer Rücklage ohne Bewegung). Kettenkopf, `facts_sha256`, Abschlussnachweis, Prüfvermerk, Übersicht-JSON 2025 vor/nach Anlegen, Zuführen, Gegeneintrag gleich (`TestReserveClosedYear`).

Prüfungen: `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`; finanzen vitest 897 passed, Go alle ok). `./scripts/browsercheck --module finanzen` – Exit 0 (80/80 grün, 171 Tests bestanden, Vorjahr grün).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung Fristlauf (bewusst, begründet):** Spec sagt „Bewegungen nach `retain_until`, danach Reserven ohne Bewegung“. Einzelne Bewegungen zu löschen würde den Stand 1.1. aller späteren Jahre verfälschen und eine noch bestehende Rücklage (z. B. Wiederbeschaffung über > 10 Jahre) ihres Bildungsnachweises berauben. Umgesetzt: Rücklage **mit allen Bewegungen** wird gelöscht, wenn ihr `retain_until` (= späteste Frist ihrer Bewegungen bzw. Anlagejahr + 10) abgelaufen **und** ihr Stand 0 ist; `RECORDS_PURGED` mit dem Jahr der letzten Bewegung. Die Trigger-Löschsperre je Bewegung (`retain_until`) bleibt die zweite Linie. In Records, Datenschutz- und Verfahrensdoku so beschrieben.
- **Erase:** leert `created_by_sub` **jeder** Rücklage (nicht nur ohne Bewegung). Grund: Die Spec lässt per Trigger gerade „`created_by_sub` → NULL“ auch nach der ersten Bewegung zu; der Nachweis liegt in den Bewegungen (`recorded_by_sub` bleibt, `retained` nennt `reserve_moves`). `retained` nennt nur IDs aus `/vos/records` (SDK), deshalb zwei Einträge `reserves` und `reserve_moves`.
- Gegeneintrag hat **keinen eigenen Beschluss** (`decided_*` NULL, CHECK), nur Grund; gleiche Art/Jahr/Betrag (Trigger). Zweiter Gegeneintrag `409 move_reversed`, Gegeneintrag zum Gegeneintrag `409 is_reversal` (bestehender Code).
- `created_year` = laufendes Jahr (Europe/Berlin) beim Anlegen; Bewegungen dürfen auch frühere Geschäftsjahre betreffen (Beschluss in der MV des Folgejahres).
- Jahresliste: Rücklagen ohne Bewegung erscheinen in **jedem** Jahr (damit F6-ii sie zum Zuführen findet), solche mit Bewegung nur bei Stand 1.1. ≠ 0 oder Bewegung im Jahr. Kassenbericht druckt nur Rücklagen mit Bewegung; ohne solche fehlt der Abschnitt.
- Hinweise: Jahr `timely_use_exempt` (über `limits.Lights`, Ampel grün/gelb), `free_cap`/`replacement_cap` (nur nicht berichtigte Zuführungen), `exceeds_funds`; Rücklage `no_plan`; Bewegung `late_allocation`. Alle Codes stabil für i18n in F6-ii.
- Prüfprotokoll-Objekt: Rücklage bei `CREATED`/`DELETED`, neue Bewegung bei `MOVE_RECORDED`/`MOVE_REVERSED`.
- R8-a Nr. 4 später: eine Konstante in `ReserveKinds` + CHECK (Tabellenumbau in SQLite).
- Merge-Konfliktstellen: `server.go` (Interface/Routen/fail, nur angehängt), `subjects.go`, `vos.go`, `records.go`, `purge.go`, `audit.go`, Datenschutz-/Verfahrensdoku, README, `module.json`, `store_test.go` (Tabellenzahl 27 – mit `approvals` und 0015 entsprechend höher), `budgets_test.go`/`cashboxclosing_test.go` (DROP-Listen).

## Runde 2
Status: FERTIG
Commits: 5ac85791 Merge main into factory/finanzen-f6-ruecklagen-150e · 285ef167 finanzen: purge sub of expired reserve moves, report note

Geändert:
- Merge mit `main` (Plan Folgejahr, 0015_budget_next_year, 2026.11.44): Konflikte in `docs/datenschutz/finanzen.md` (Zeile `budgets` von main, Zeilen `reserves`/`reserve_moves` von hier), `docs/finanzen-verfahren.md` (Änderungsverzeichnis: 2026.11.44 Plan Folgejahr, danach 2026.11.45 F6-i), `modules/finanzen/README.md` (Text von main, F6-i vorn eingereiht, Version 2026.11.45), `module.json` 2026.11.45, `store/budgets_test.go` (DROP-Liste mit Rücklagen-Tabellen von hier, Versionsprüfung `n == latestVersion && n >= 15` von main).
- `store/migrations/0015_reserves.sql` → `0016_reserves.sql` (im Merge-Commit inhaltsgleich umbenannt, danach nur Trigger geändert).
- `0016_reserves.sql`: `reserve_moves_immutable` lässt als einzige Ausnahme `recorded_by_sub → NULL` zu, wenn `OLD.retain_until < date('now')` und alle anderen Spalten gleich bleiben (Security 1).
- `store/purge.go`: Fristlauf nimmt Jahre mit abgelaufenen Bewegungen mit `recorded_by_sub` in die Jahresliste und leert das Feld nach dem Löschen abgelaufener Rücklagen; Protokoll `RECORDS_PURGED` des Jahres (ohne Personenbezug); neues Zählfeld `ReserveSubsCleared`.
- `daily/daily.go`: Logzeile des Fristlaufs nennt die Zahlen `reserves`, `reserve_moves`, `reserve_subs_cleared` (fehlten bisher, nur Zahlen).
- `api/records.go`, `docs/datenschutz/finanzen.md`, `docs/finanzen-verfahren.md` Abschnitt 15 + Änderungsverzeichnis: je ein Satz zum Leeren von `recorded_by_sub` nach Fristablauf bei bestehender Rücklage.
- `printout/reserves.go`: Satz „Die Rücklagen sind nicht Gegenstand der Kassenprüfung.“ als zweiter Absatz im Abschnitt (Security 2); `testdata/report_reserves.html` als einzige Golden-Datei geändert (eine Zeile), alle anderen byte-gleich (`TestReportWithoutReserves` grün); Verfahrensdoku nennt den Satz.
- `store/reserves.go`: Bewegungen desselben Tages ordnen das Original vor seinen Gegeneintrag (`m.reverses_id IS NOT NULL` vor `m.id`). Grund: `api` `TestReserveFlow` schlug nach dem Merge zufällig fehl (Freigabe am 25.11. und Gegeneintrag am 25.11. bei fester Uhr, Reihenfolge hing an der zufälligen UUID). Danach 6× hintereinander grün.
- Tests: `TestReserveMoveSubAfterPeriod` (neu: nach Fristende gelingt nur das Leeren; anderer sub, Betrag, Leeren zusammen mit Fundstelle, Frist, Bezug, Grund oder Jahr scheitern), `TestReserveTriggers` (Leeren vor Fristende scheitert, schon vorhanden), `TestPurgeReserves` (31.12. nichts geleert, 1.1. genau die Bewegung der gehaltenen Rücklage ohne sub, zweiter Lauf ohne Jahr, Stand und Bewegung bleiben), `printout` Satz in `TestReportReserves`.

Prüfungen: `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`; finanzen vitest 902 passed, Go alle ok; `web/node_modules` vorher per `pnpm install` angelegt). `./scripts/browsercheck --module finanzen` – Exit 0, 84/84 grün, 175 Tests bestanden, Vorjahr grün.

Review-Punkte:
- Security 1 (`recorded_by_sub` unbegrenzt): behoben wie oben. `reserves.created_by_sub` bestätigt: Trigger `reserves_immutable` erlaubt `→ NULL` jederzeit, `/vos/erase` leert es für jede Rücklage des Kontos; ein Leeren im Fristlauf ist dort nicht nötig, weil der Nachweis der Bildung in den Bewegungen liegt und Erase den Personenbezug beim Löschen des Kontos entfernt (unverändert).
- Security 2 (Kassenbericht geprüfter Jahre): behoben mit dem Satz im Abschnitt; die Zeile „Vermerk für Bewegungen nach dem Prüfvermerk“ bleibt für F6-ii.
- Code 1–3 (niedrig, keine Text-/Doku-Punkte): nicht geändert, wie im Review empfohlen (F6-ii bzw. nur Absicherung).

Hinweise für Reviewer:
- Trigger vergleicht alle Spalten außer `recorded_by_sub` mit `IS` (NULL-sicher); maßgeblich ist die Uhr der Datenbank (`date('now')`), wie bei den Löschsperren. Der Fristlauf nutzt `min(heute, date('now'))`.
- `ReserveMovesBy` (Erase → `retained`) findet geleerte Bewegungen nicht mehr – gewollt.
- Merge-Commit enthält nur Konfliktauflösung und Umbenennung; alle inhaltlichen Änderungen stehen im zweiten Commit.
