# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Commit 8f27e224, Exit 0, „all checks passed“, `# skipped 0`, finanzen-vitest 1515/1515). Keiner der bekannten wackligen Tests ist aufgetreten, keine Wiederholung. Log: `[geschwärzt]`. Browsercheck nicht gestartet (Bericht des Builders `20261202T110545Z`: 104/104, 239 Tests). Der Worktree ist unverändert.

## Geprüft (Änderung 8f27e224)
- `audit.facts.hintsNone` steht in de und en. `pages/audit.tsx:578` nutzt den Schlüssel nur im leeren Zustand von „Zur Durchsicht“. Die anderen Abschnitte behalten `audit.facts.none` (`FactSection`, Zeile 446). Sonst ändert sich in der Datei nichts.
- vitest: Der leere Zustand wird in de und en geprüft (Überschrift „(0)“, Erklärung, `hintsNone`, zugeklappt). Ein eigener Test belegt, dass die Sätze den gedruckten Prüfbericht und die Feststellungen nennen (Vergleich mit dem echten Feldnamen `audit.findings`) und dass eine leere Liste keine Entwarnung ist. Die Schleife über die anderen leeren Abschnitte unterscheidet `hints` richtig.
- E2E „Zur Durchsicht Y-1“ erwartet den neuen Text über `t('audit.facts.hintsNone')` ohne fest verdrahteten Wortlaut. Das verbleibende `audit.facts.none` in Zeile 122 gehört zu einem anderen Abschnitt.
- Hilfe `finanzen-pruefhinweise`: de und en je 36 Zeilen. Die neuen Formulierungen („VereinOS“, Regel (b) in Alltagssprache) ändern die Regeln nicht. Der Hilfe- und Jargon-Test ist im check-Lauf grün.
- Keine weiteren Änderungen: Der Commit enthält nur Locales, die eine Zeile in `audit.tsx`, vitest, E2E und die zwei Hilfeseiten.

## Merge-Vorschau (main 7264f647, Finanzen 2026.11.73 mit F3a-v; Basis 21a5a6be ist der Stand .72)
- `git merge-tree --write-tree HEAD main`: Konflikte genau in `docs/finanzen-verfahren.md` (Änderungstabelle), `modules/finanzen/README.md` (Stand-Absatz und die Zeilen `/closing`, `/audit`) und `modules/finanzen/module.json` (Version). `docs/hilfe/hilfe_test.go` und beide Locale-Dateien mergen automatisch, die JSON-Dateien sind gültig und ohne doppelte Schlüssel.
- Auflösung: In README und Verfahrensdoku beide Inhalte behalten (README Zeile `/closing` aus main, Zeile `/audit` aus dem Branch, jeweils am Diff prüfen; in der Tabelle .73 und .74). Version 2026.11.74.
- Umnummerieren von .75 auf .74 auch außerhalb der Konflikte: `docs/finanzen-verfahren.md` („Zur Durchsicht (`hints`, 2026.11.75)“ und Tabellenzeile), README (Stand, Überschrift „Zur Durchsicht auf der Prüfseite (2026.11.75)“ samt Anker `...-20261175`), `web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts` (Kommentar „(2026.11.75)“ und Kommentar zu `SECTIONS` „since 2026.11.75“).
- Regel (b) passt zu F3a-v: F3a-v ändert das Schreiben von `cash_box_closings` nicht, die Rückbuchung der Kassenschließung bleibt darüber ausgenommen. Das neu gesperrte Storno auf geschlossenen Kassen (Go-Prüfung und Trigger aus Migration 0030) betrifft nur Zeilen mit `reverses_id`, die der Hinweis ohnehin ausschließt. Nach Reaktivieren und Stornieren gilt dasselbe. Dieser Job bringt keine Migration mit, es gibt also keine Nummernkollision. Die Hilfeaussage zu Rückbuchung und Storno bleibt richtig.
- Probemerge in einer Kopie im Scratchpad (Merge-Baum, nur `module.json` auf .74 gelöst): `go test` für finanzen `internal/store`, `internal/api` und `docs/hilfe` grün. vitest und E2E liefen auf dem Merge-Stand nicht, nach dem echten Merge deshalb `./scripts/check` laufen lassen.

## Befunde
Keine mit „hoch“ oder „mittel“.
1. [niedrig, nur genannt] `spec.md` AK 5 – dort steht noch „Ohne Treffer steht „Keine““. Der Code zeigt bewusst `hintsNone` (UX-Befund 2 aus Runde 1, in `build.md` festgehalten). Keine Änderung am Code nötig.
2. [niedrig, für den Merge-Schritt] die oben genannten Stellen mit „2026.11.75“ → beim Merge auf 2026.11.74 setzen, einschließlich README-Anker.

Urteil: OK
