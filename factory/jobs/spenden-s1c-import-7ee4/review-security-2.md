# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (Formelschutz-Umgehung) ist behoben. In modules/spenden/internal/importcsv/importcsv.go:341-356 prüft `Text` jetzt zuerst `\t` und `\r` nach `TrimLeft(" ")`. Danach prüft es `= + - @` nach `TrimLeftFunc(unicode.IsSpace)`. Das ist dieselbe Zeichenmenge, die `strings.TrimSpace` danach entfernt. Damit beginnt ein angenommener Wert nie mit einem Formelzeichen.
- Umgehungsversuche mit einer Kopie der Funktion im Scratchpad: Für jeden Unicode-Codepunkt r (ohne Surrogate) wurden die Präfixe `r`, `rr`, `" "+r`, `r+" "`, `"\n"+r`, `r+"\n"`, `"\t"+r` und `r+"\t"` getestet, jeweils vor `= + - @ \t \r` und `x`. Prüfbedingung: Der Wert wird angenommen und beginnt mit einem Formelzeichen. Ergebnis: 0 Treffer.
  - Einzelfälle: U+2028 und U+2029 ergeben `formula`. U+FEFF, U+200B, U+2060, U+00AD, U+180E, NUL und ESC ergeben `invalid`, weil `unsafeRune` die Zeichen Cc/Cf nach dem Trimmen weiter erkennt. `"\n\t=x"` ergibt `formula`.
  - Vollbreite und Ersatzzeichen (U+FF1D `＝`, U+FE66, U+2212, U+FF20) bleiben Text. Tabellenprogramme deuten sie beim Öffnen nicht als Formel, daher kein Befund.
- Windows-1252-Pfad: Nicht-UTF-8-Dateien werden vor dem CSV-Lesen nach UTF-8 umgewandelt. Daher erreichen nur gültige Runen `Text`, und der Codepunkt-Test deckt auch diesen Pfad ab.
- Tabellentest AK 3 deckt CR, U+00A0, `\n=x`, `\n=HYPERLINK`, `\v@x`, `\f+x`, U+0085 und U+3000 ab. Alle Felder, die `Text` durchlaufen, sind getestet: Name, Straße, Ort, Zweck. PLZ, Land und Mitgliedsnummer laufen ebenfalls über `Text` (importcsv.go:279-289).
- `503 busy` (store/imports.go, api/server.go): Der Fehler wird nur am Text `SQLITE_BUSY` erkannt. Die Antwort enthält nur den Code `busy` und weder Treibertext noch Interna. Ein Wiederholen ist sicher, weil der Doppelimport-Schutz (UNIQUE `file_sha256`, `FindImport` in `BEGIN IMMEDIATE`) unverändert bleibt.
- Hinweis `address_ignored` (api/imports.go:244-247): Er trägt nur Zeile und Code. Die gespeicherte Anschrift wird nicht entschlüsselt und nicht zurückgegeben, es gibt also kein Orakel über vorhandene Anschriften.
- Lieferkette: go.mod ist unverändert, es gibt keine neuen Abhängigkeiten.
- Tests: `go test ./modules/spenden/...` grün.

Urteil: OK
