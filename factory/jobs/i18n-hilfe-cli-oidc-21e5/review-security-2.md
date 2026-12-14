# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (Verarbeitungsverzeichnis) ist behoben: `core/internal/records/records.go:180-181`, Eintrag `accounts`, `Recipients` nennt in de und en jetzt „falls gewählt, die Kontosprache“ bzw. „if chosen, the account language“. Das passt zu `provider.go` (Claim `locale` nur, wenn gesetzt). Die `records`- und `ropa`-Tests sind grün; die Golden-Dateien in `ropa/testdata` enthalten den Kerneintrag nicht.
- Befund 2 aus Runde 1 (Überschriften-Attribute), Laufzeit: `render` (`docs/hilfe/hilfe.go:216-221`, `keepOnlyID`) läuft mit `ast.Walk` über den ganzen Baum. Damit sind alle Ebenen und verschachtelte Knoten erfasst, die Seiten-Überschrift H1 wird vorher entfernt. Geprüft mit einer Kopie des Pakets im Scratchpad und goldmark v1.8.6:
  - `## A {#a #b}` und `{#a id=b .x}` ergeben nur `id="b"`. Das ist harmlos, die ID-Prüfung vor dem Merge meldet die abweichende ID.
  - `{id="a\" onclick=x"}` wird als `id="a&quot; onclick=x"` escaped, es entsteht kein neues Attribut.
  - Im Code von goldmark v1.8.6 werden Attribute nur an ATX- und Setext-Überschriften gesetzt (`parser/atx_heading.go`, `parser/setext_headings.go`). Der Kern nutzt keine Erweiterungen.
  - Links mit `{.fixed}` bleiben Text (`<a href=…>a</a>{.fixed}`), ebenso Absätze mit `{.fixed}`.
  - Codeblöcke mit ```` ```go {.fixed hidden=true} ```` ergeben nur `class="language-go"`. Weitere Stellen mit Attributen gibt es nicht.
- Befund 2, Prüfung vor dem Merge: `checkTranslation` (`docs/hilfe/translations_test.go:81-91`) parst die Übersetzung zusätzlich roh und meldet jedes Attribut außer `id` an jeder Überschrift. Die Tabellenfälle für `class`, `style`, `hidden` und `contenteditable` (an `###`) sind vorhanden. `TestRenderDropsHeadingAttributes` deckt das Rendern ab, auch ohne id, für Setext und in einer Liste. Die Tests laufen grün.
- `i18n.Name`: Die Map ist fest im Code und wird nur gelesen, für unbekannte Codes gibt sie `""` zurück. Es kommen keine Eingaben hinzu und keine neue Abhängigkeit. `TestNamesMatchWeb` liest `web/app/src/locales/en.json` nur im Test.
- CLI `vos account language`: Die Namen kommen nur aus der festen Liste. Ein unbekannter Code vom Server wird unverändert ausgegeben, wie vor dieser Runde, und der Kern prüft ihn beim Setzen mit `i18n.Valid`. `--json` bleibt unverändert. Es gibt keine neuen Anfragen und keine neuen Logs.
- `library.list`: Der Umbau auf eine Menge ändert das Verhalten nicht, die Prüfung von `lang` gegen `Languages` bleibt.
- Lieferkette, Geheimnisse und Container: keine Änderung.

Urteil: OK
