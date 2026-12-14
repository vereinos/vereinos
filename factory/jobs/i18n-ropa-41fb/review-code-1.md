# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); stattdessen geprüft: `git diff 486808d -- core/internal/ropa/testdata` ist leer (AK 1 erfüllt), Golden-Dateien (`.md`/`.json`) byte-gleich seit Commit 486808d, `gofmt`-Grep auf verbliebene Fließtexte sauber.

## Befunde
Keine Befunde mit Schweregrad hoch oder mittel.

1. [niedrig] `core/internal/ropa/markdown_test.go:TestLabelsInBothLanguages` – Die Regex `l\(lang, "([^"]+)"\)|\{"(\w+)", (?:c|rec|dpo)\b` ist an die aktuelle Formulierung von `markdown.go` gekoppelt (Feldname `c`/`rec`/`dpo`); ein künftiges Refactoring der Zeilentabellen ohne diese Variablennamen würde den Test leise auf 0 Treffer unterhalb der `len(keys) < 30`-Schranke laufen lassen, bis er dort knapp scheitert. Das ist bewusst in den Hinweisen für Reviewer dokumentiert und durch die 30er-Schwelle abgesichert; kein Änderungsbedarf, nur zur Kenntnis.

## Prüfung gegen Spec/Build
- AK 1: Commit 486808d enthält nur `register_golden_test.go` + `testdata/`; `git diff 486808d -- core/internal/ropa/testdata` ist leer (geprüft). Golden-Tests decken laut `goldenRegisters`/`goldenCore` alle 3 Fehlerstatus, v1/v2-Module mit/ohne eigene Maßnahmen, alle 5 Empfängerkategorien (inkl. unbekanntem Wert `unknown_cat`) und alle 4 Garantien (inkl. unbekanntem Wert `unknown_sg`), 0/1/5 Drittlandübermittlungen, einen Teil ohne Verarbeitungen (`delta`), DSB vollständig und `dpo_appointed=false`, `<`, `|`, `#` in Modul- und Vereinsnamen sowie eine ungültige Modul-ID (`Bad ID\``) ab – deckt die Spec-Vorgaben vollständig.
- AK 2: `grep -vE '^\s*//' core/internal/ropa/markdown.go core/internal/ropa/toms.go | grep -iE '[äöüß]|DSGVO|GDPR|\bthe\b|\bder\b|\bund\b'` liefert keine Treffer – keine verbliebenen Fließtexte außer Kommentaren, Datumsformat und `blank`.
- AK 3: `TestLabelsInBothLanguages` prüft per `i18n.Has` alle über die Regex gefundenen Markdown-Schlüssel, `status.*` für alle drei Fehlerstatus und `core_toms.*` in de/en; `TestLabelsOfTheEnums` prüft zusätzlich alle Enum-Werte aus `vos-records.v2.json` (5 Kategorien, 4 Garantien) in beiden Sprachen über das Schema selbst statt über eine feste Liste – robust gegen Schema-Änderungen.
- AK 4: `TestTOMs` prüft, dass kein gebauter Maßnahmentext noch `{{` enthält und der letzte `HelpPath` in beiden Sprachen enthält.
- AK 5: `TestMarkdownEscapesModuleTexts` und `TestMarkdownEscapesControllerLines` sind inhaltlich unverändert (nur Anpassung an `lang`-Signatur), ihre Aussage bleibt.
- AK 6: nicht per `./scripts/check` nachvollzogen (laut Auftrag nicht ausgeführt); `de.json`/`en.json` enthalten für jeden referenzierten Schlüssel einen Eintrag in beiden Sprachen (stichprobenhaft über `grep` und Lesen der Dateien bestätigt), sodass `i18ncheck` voraussichtlich 100 % liefert.

## Weitere Beobachtungen
- `markdown.go`/`toms.go` folgen den CLAUDE.md-Konventionen: Standardbibliothek, keine neue Abhängigkeit, Kommentare erklären das Warum (z. B. `goldenCore`, `chain`, `escaper`).
- `label()` nutzt bewusst `i18n.Lookup` (mit Fallback-Kette) statt `i18n.Has`, das entspricht der Spec-Vorgabe; der Fallback auf `escape(v)` bei unbekanntem Enum-Wert bleibt wie vor dem Umbau.
- `toms` wird einmalig beim Paketstart über `coreTOMs()` gebaut (keine Schleife zur Laufzeit, kein Polling) – passt zu den Ressourcen-Leitplanken.
- CONTRIBUTING.md wurde konsistent um das Verarbeitungsverzeichnis in der Liste der Go-Texte des Kerns ergänzt.

Urteil: OK
