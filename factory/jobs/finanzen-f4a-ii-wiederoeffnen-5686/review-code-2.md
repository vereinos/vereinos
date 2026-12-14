# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Exit 0, "all checks passed", Oberfläche 65/65 Tests)

## Prüfung der Nacharbeit
- **Merge 14bfb3ed:** `server.go` enthält `GET /api/roles` (RightSetup) und die drei Wiederöffnen-Routen (Antrag `RightClose`, Bestätigen/Cancel `anyRight` Close|Confirm). Alle vier sind `partialDeny`. `TestPartialTable` ist unverändert und prüft damit auch die neuen Routen als gesperrt. Version 2026.11.21 in `module.json` und README, Verfahren und Datenschutz enthalten beide Zeilen. Die Konfliktlösung ist korrekt.
- **closing_no (0010):** Die Migration ändert `year_closings` nur in 0010, 0008/0009 bleiben unverändert. Rückfüllung nach rowid, dann Unique-Index, Insert-Trigger (nur max+1) und `year_closings_immutable` mit `closing_no` neu. Der Update-Trigger `fiscal_years_state` nutzt `closing_no DESC`. `TestMigrateToReopenings` prüft Nummerierung und früheres `closed_at`, `TestMigrateToClosing` die Trigger-Tabelle. `CloseYear` vergibt die Nummer in derselben `immediate`-Transaktion. Alle Go-Stellen mit „letzter Abschluss“ laufen über `yearClosings` (ORDER BY `closing_no`): `lastClosing`, Prüfseite, `auditorConflict`, Bestätigung. Es gibt nur noch zwei Stellen mit `closed_at`-Sortierung. Eine davon ist der Export (`subjects.go`, nur Anzeige, im Build begründet), die andere der Fensterende-Maximum in `auditWindow`. Das schließt Security-Befund 1; `TestReopenClockBack` deckt den Fall ab (direktes SQL scheitert am Trigger).
- **F4b-Prüffenster:** `auditWindow` endet am größten `closed_at` aller Abschlüsse. Bei einem Abschluss ist das identisch zu vorher, `facts_sha256` bleibt gleich. Die F4b-Goldens ändern sich gegenüber Runde 1 nicht, die Tests sind grün. `TestAuditWindow` deckt das Fenster ab. Im Sonderfall zurückgestellter Uhr können eigene `OPENING_SET CARRIED`-Zeilen des Wiederabschlusses in `changes` auftauchen. Das ist konservativ und dokumentiert.
- **GET …/closing:** `YearChecklist` lässt fällige Anträge vorher verfallen, in derselben `immediate`-Transaktion (`TestReopenExpiry`). Code-Befund 3 ist erledigt.
- **ReopenYear:** Leere oder beantragende `sub` ergibt früh `ErrSamePerson` (`TestReopenNextYearClosed`). Code-Befunde 1 und 2 sind erledigt (`slices.ContainsFunc`).

## Befunde
1. [niedrig] modules/finanzen/internal/store/subjects.go:205 – Der Export sortiert Abschlüsse weiter nach `closed_at`. Nur Anzeige, kein Handlungsbedarf, optional später nach `closing_no`.

## Erwartbare Konflikte mit F9 (paralleler Job)
- `modules/finanzen/module.json`: F9 steht auf 2026.11.20, F4a-ii auf 2026.11.21. Nach dem Merge von F4a-ii muss F9 auf 2026.11.22 (zusätzlich Manifest `provides.group`).
- `modules/finanzen/README.md` (Stand-Zeile, Version) und `docs/finanzen-verfahren.md` (Änderungsverzeichnis) sind sehr wahrscheinlich ebenfalls betroffen.
- `web/finanzen` (app-nav): F4a-ii ändert dort nichts. Konflikte sind dort nicht zu erwarten.

Kein Befund hoch oder mittel.

Urteil: OK
