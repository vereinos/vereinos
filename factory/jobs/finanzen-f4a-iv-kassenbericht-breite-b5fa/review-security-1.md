# Security-Review Runde 1
## Befunde
(keine)
## Ohne Befund geprüft
- Escaping: `report.go`/`overview.go` nutzen weiter `html/template`; einziger dynamischer Attributwert ist `aria-label="Einnahmen und Ausgaben: {{.Name}}"` (report.go:304) in einem Attribut mit Anführungszeichen, `html/template` escaped dort `"`, `<`, `&` usw. kontextgerecht. Kein `template.HTML`/`HTMLAttr`/`CSS` eingeführt. Die übrigen aria-label (auch Übersicht: Kostenstellen, Bereiche, Ampeln) sind feste Texte; Kostenstellennamen stehen nur wie bisher im Zelltext.
- CSP: weiter `default-src 'none'; style-src 'sha256-…'`, Hash zur Laufzeit aus dem eingebetteten report.css errechnet, Tests (printout_test.go, overview_test.go) prüfen Hash gegen den ausgelieferten `<style>`. Kein Inline-`style`, kein Skript, kein Formular. Die neuen Regeln enthalten kein `url()`, keine externe Quelle, nur `linear-/radial-gradient` mit `local`/`scroll`.
- Druck (A4): `@media print` byte-gleich (narrow_test.go prüft das); `overflow-x: auto`, Verlaufshintergrund, `.prior`-Farbe und `overflow-wrap`-Änderungen nur in `@media screen`, also kein Abschneiden breiter Tabellen im Druck. Außerhalb von `@media screen` neu nur `.wide-hint { display: none; }` – betrifft ausschließlich den neuen Hinweis.
- Kein neuer Datenabfluss: keine neuen Routen, Handler, Felder oder Abfragen; Seiteninhalt nur um feste Texte und Wrapper erweitert. Keine personenbezogenen Daten in Logs.
- Lieferkette: keine neuen Abhängigkeiten (go.mod, package.json, Lockfiles unverändert); e2e-Hilfen (printout.ts, check.ts) sind nur Testcode und nutzen vorhandenes axe.
- Tests: `go test ./modules/finanzen/internal/printout/` grün.
Urteil: OK
