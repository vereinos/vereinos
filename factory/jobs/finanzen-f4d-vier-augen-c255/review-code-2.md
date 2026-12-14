# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (selbst gelaufen, "all checks passed")
## Befunde
Geprüft wurde nur die Zusammenführung mit main.
- Migrationen: 0015_budget_next_year, 0016_reserves, 0017_approvals lückenlos. 0017 gegenüber Runde 1 (3bb1ad4e) nur umbenannt, eine Zeile geändert (Kopfkommentar). 0015 und 0016 sind unverändert von main übernommen.
- Routentabelle (api/server.go): Rücklagen-Routen und Freigabe-Routen stehen beide drin. Keine doppelten Muster (geprüft per sort | uniq -d), keine Konfliktmarker im Baum.
- api/vos.go: Der Kommentar zum Export nennt Rücklagen, Bewegungen und Freigaben. Der Kommentar zu Erase/retained nennt reserve_moves und approvals. Das passt zur Datenschutz-Doku.
- Stand-Schutz von main ist unbeschädigt: ErrBudgetChanged, lines_sha256 als Pflichtfeld, seen für doppelte Schlüssel. Doku (Abschnitt 14) und README stimmen damit überein.
- Tests: store_test (Trigger- und Tabellenliste) und die Rückbau-Tests sind bei den Konflikten mit angepasst. TestMigrateToReserves, budgets_test und cashboxclosing_test bauen über undoApprovals auch die Freigaben zurück. Das ist berechtigt, denn sonst fände die Migration 0017 beim erneuten Lauf schon eine vorhandene Tabelle und eine vorhandene Spalte vor. Alle Tests sind grün.
- Doku: Rücklagen sind Abschnitt 15 und Vier-Augen Abschnitt 16. Das Änderungsverzeichnis läuft über 45, 46 und 47 (Zeilen 405 bis 407). Version 2026.11.47 steht in module.json und README. Datenschutz-Doku nennt approvals mit Frist und Löschung.
- Kleinigkeiten aus Runde 1: Der Kommentar an RequestReverse ist vorhanden und klar, er nennt, dass four_eyes nicht gelesen wird. Die Sätze in Abschnitt 16 sind eingearbeitet.
1. [niedrig] docs/finanzen-verfahren.md:403–404 – Im Änderungsverzeichnis fehlt 2026.11.43. Das stammt von main, nicht aus dieser Zusammenführung. → Kein Handeln in diesem Job nötig.
Urteil: OK
