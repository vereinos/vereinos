# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Go, Web inkl. vitest, Manifeste; "all checks passed")
## Befunde
1. [niedrig] modules/finanzen/internal/store/reserves.go:226 – Die Sortierung ist nur für Original/Gegeneintrag vollständig deterministisch. Zwei unabhängige Bewegungen mit gleichem Tag und gleicher Zeit fallen weiter auf die zufällige UUID zurück. Das ist unkritisch: Salden sind Summen und hängen nicht von der Reihenfolge ab. Es bleibt eine stabile Reihenfolge je Datenstand, nur keine fachlich bestimmte. → Nichts nötig; wenn gewünscht, später eine Folgenummer.
2. [niedrig] modules/finanzen/internal/store/purge.go (Kommentar PurgeRecords) – Der Satz zu `recorded_by_sub` steht mitten im Satz, mit einem unschön umbrochenen Rest ("All by the earlier of …"). → Satzbau glätten.
## Geprüft
- Migrationen: 0015_budget_next_year (main) und 0016_reserves lückenlos. Die Rückbau-Tests löschen die Rücklagen-Tabellen mit. `TestMigrateToBudgetNextYear` lädt nur Dateien unter 0015, `TestMigrateToReserves` ermittelt die Nummer aus dem Namen. TestSchema steht auf 27 Tabellen. Version 2026.11.45 in module.json und README.
- Konfliktauflösung: In den Docs verschwinden nur Zeilen, die F6-i ersetzt oder erweitert hat. Die Inhalte aus main (Plan Folgejahr, 2026.11.44) sind erhalten.
- Trigger: Die Ausnahme `recorded_by_sub → NULL` gilt nur bei `OLD.retain_until < date('now')`, alle anderen Spalten werden NULL-sicher mit IS verglichen. Der Fristlauf hängt die Jahre dieser Bewegungen an die Jahresliste an, leert nach dem Löschen abgelaufener Rücklagen und zählt in `ReserveSubsCleared`. Er nutzt min(heute, date('now')), damit Trigger und Lauf übereinstimmen. Tests decken Ausnahme, Gegenproben, Fristlauf (31.12./1.1., zweiter Lauf) ab.
- Golden: nur `report_reserves.html` ist neu und enthält den Satz zu den Rücklagen. Die übrigen Goldens sind unverändert.
Urteil: OK
