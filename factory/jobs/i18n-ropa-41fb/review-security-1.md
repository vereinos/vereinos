# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Übersetzungen als fremde Eingabe: Das Verzeichnis entsteht weiter nur in `de`/`en` (`Lang()` in `core/internal/ropa/ropa.go:168` lässt nur `Languages` durch, sonst `Languages[0]`). Texte aus Weblate in anderen Sprachen erreichen Markdown und JSON des Verzeichnisses nicht. Ändert eine Weblate-Übernahme `ropa.*` in `de.json`/`en.json` auch nur um ein Zeichen (etwa `|`, `#`, Zeilenumbruch oder Markdown-Link in einer Beschriftung), schlägt `TestRegisterGolden` fehl. Jede Änderung braucht damit ein sichtbares `-update` der Golden-Dateien im PR. Das ist eine bessere Sperre als das in der Spec genannte reine Review.
- Escaping wie vorher: Beschriftungen bleiben unescapt (feste Kerntexte), Kern-Maßnahmen gehen weiter durch `escape(t.In(lang))` (`markdown.go`, Schleife über `r.TOMs`). `{{help}}` wird vor dem Escaping mit der Konstante `HelpPath` gefüllt. `i18n.fill` setzt nur einmal ein, ohne Rekursion, mit festen Variablen. Modul-, Vereins- und Verantwortlichen-Texte laufen weiter über `escape`/`lines`/`code`. `TestMarkdownEscapesModuleTexts` und `TestMarkdownEscapesControllerLines` sind unverändert und grün.
- Enum-Lookup mit Modulwerten: `label()` sucht nur unter dem festen Präfix `ropa.enum.<kind>.`. Ein Modulwert kann also höchstens einen anderen Text dieses Namensraums treffen. Unbekannte Werte werden wie vorher escapt; die Golden-Dateien belegen das mit `unknown_cat`/`unknown_sg`. Fehlt ein Schlüssel, liefert `l()` den Schlüssel selbst (fester String) und keine Eingabe.
- Auslieferung unverändert: Der Download in `http.go` geht als `attachment` mit `nosniff` und `Content-Security-Policy: sandbox; default-src 'none'`, Rechteprüfung und Audit-Eintrag sind unverändert. Neue Endpunkte, Migrationen oder Rechte gibt es nicht.
- Golden-Dateien ohne echte Daten: Platzhalternamen („Erika Muster“, „Max Muster“, „Dr. Daten“), Adressen unter `example.org`, Musteranschrift. `records.Core` wird per `t.Cleanup` zurückgesetzt. `-update` schreibt nur nach `testdata/`. `git diff 486808d -- core/internal/ropa/testdata` ist leer, und Commit 1 enthält nur Test und `testdata/`.
- DSGVO: keine neue Datenart, Verarbeitung oder Löschfrist und keine Logs mit Personenbezug. Inhalt von Verzeichnis und Kern-Maßnahmen ist byte-gleich (Golden de/en, md/json).
- Lieferkette: keine neue Abhängigkeit. Hinzugekommen ist nur `cmp` aus der Standardbibliothek.
- Init-Reihenfolge: `toms` wird beim Paketstart über `i18n.T` gebaut. Die Texte von `i18n` sind als Paketvariable des importierten Pakets vorher geladen, und ein kaputtes Locale bricht schon heute den Start ab (`mustLoad`). Neue Fehlerpfade zur Laufzeit gibt es nicht.
- Tests: `go test ./core/internal/ropa/ ./core/internal/i18n/` grün, `i18ncheck` grün (de/en 100 %).
- Hinweis für später (c-ii / Vereinssprache, kein Befund jetzt): Wenn `Languages` zu `i18n.Codes` wird, gelten die Golden-Dateien nicht mehr für Weblate-Sprachen. Dann sollte ein Test für alle Sprachen Markdown-Steuerzeichen (`|`, Zeilenumbruch, führendes `#`, `[`, `<`) in `ropa.*` ablehnen, oder die Beschriftungen sollten escapt werden.

Urteil: OK
