# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht ausgeführt (Vorgabe); gezielt `go test ./core/internal/dataexport/... -run TestSectionsInTheZip -v` – grün; `gofmt -l core` – leer; JSON-Validität de.json/en.json – ok

## Befunde

Keine. Der Commit ist reine Klarstellung (Doku, Kommentar, Berichtstext, i18n-Text, Test), kein Verhaltenswechsel:

- `docs/datenschutz/auskunft.md`: Die neue Zwei-Tabellen-Gliederung (Module vs. Bereiche des Kerns) trennt sauber, was vorher in einer Zeile vermischt war. Die Aussage „Grunddaten haben keinen eigenen Status … im Bericht stehen sie deshalb immer als vollständig; der Teil `core` der API trägt den schlechtesten Status der Bereiche“ stimmt mit dem Code überein: `report.go:210` rendert für die core-Zeile hart `status.ok`, während `collect.go:247` (`out := []Part{{Status: worst(sections)}}`) und `collect.go:560` (`manifestPart{Part: "core", Status: parts[0].Status}`) den schlechtesten Bereichsstatus in die API/`manifest.json` legen. Kein Widerspruch zwischen Doku und Code.
- `core/internal/dataexport/report.go`: Die Bezeichnung „Kern: Grunddaten (Konto, Mitgliedschaft, Prüfprotokoll)“ (de) bzw. „Core: basic data (…)“ (en) ist nur ein Anzeigetext, keine Logikänderung.
- `core/internal/dataexport/sections_test.go`: Die neue Prüfung `"Kern: Grunddaten (…)</td><td>vollständig"` bzw. `"Core: basic data (…)</td><td>complete"` deckt genau die oben beschriebene Berichts-Zeile ab und testet Verhalten (sichtbarer Text + Status), nicht Implementierung. Testlauf grün.
- `core/cmd/vos-core/dataexport_wiring.go`: Der erweiterte Kommentar beschreibt präziser, warum `AccountOnly` hier nicht gesetzt ist (Mitglied ohne Konto hat ein Postfach, Konto ohne Mitglied nicht) – reine Kommentarpräzisierung, keine Codeänderung außer dem Kommentartext selbst.
- `web/app/src/locales/{de,en}.json` (`rateLimitedLater`): Der Text wird nur angezeigt, wenn der 429-Fehler kein `retryAfter` liefert (`data-export-panel.tsx:101-106`); die neue Formulierung erklärt die Wartezeit korrekt (24 h nach der ersten der drei Anfragen) und ändert kein Verhalten, nur den Anzeigetext.

Urteil: OK