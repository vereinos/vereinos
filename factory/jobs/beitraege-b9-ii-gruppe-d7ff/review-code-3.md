# Code-Review Runde 3
Prüfungen: ./scripts/check – grün (all checks passed)
## Befunde
1. [niedrig] modules/beitraege/internal/api/rolehints_test.go:121 – Der Test nutzt `(&server{}).routes()` im selben Paket. Das ist sauber: kein Produktcode wurde für den Test geändert. Der Abgleich läuft in beide Richtungen (fehlende und überzählige Einträge in `readRoutes`, Zeilen 121–133), und die Fehlermeldungen nennen die vier Texte, die zu prüfen sind. Nur zur Kenntnis; `routes()` darf keine Felder von `server` dereferenzieren, sonst panikt der Test mit nil. → keine Änderung nötig.
2. [niedrig] docs/hilfe/{de,en}/beitraege.md – Beide Dateien haben 60 Zeilen und decken dieselben Inhalte ab. Die lange Zeile (de bis 1790 Zeichen) ist ein Markdown-Absatz in einer Zeile und bricht im Renderer normal um. Sie ist aber schwer zu lesen und zu diffen. → optional später in Absätze oder Listenpunkte teilen.
3. [niedrig] core/cmd/vos-core/guests_admin_wiring_test.go:33 – `TestGuestAccountReport` hat einmal „directory not empty“ beim TempDir-Aufräumen gemeldet. Wahrscheinliche Ursache: `POST …/accounts/<id>` antwortet 202 und startet einen asynchronen Export-Job. Der schreibt noch ins Datenverzeichnis, während der Test endet und `t.TempDir` aufräumt. Bei Last, etwa parallel zum Browsercheck, wird das zum Wettlauf. Der Fehler liegt nicht in diesem Job und ist ohne Bezug zu B9-ii. → in einem eigenen Backlog-Punkt vor dem Ende des Tests auf das Jobende warten oder den Job-Runner per `t.Cleanup` stoppen.

Keine Befunde „hoch“ oder „mittel“.

Urteil: OK
