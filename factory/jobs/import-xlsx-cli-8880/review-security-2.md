# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (Verstärkung über Shared Strings) ist behoben. `readRow` (core/internal/clubimport/xlsx.go:676-679) zählt die volle Länge jedes Zellwerts in `cellBytes`, auch jeden weiteren Verweis auf denselben Shared String und auch leere Zeilen und die Kopfzeile. Danach bricht es mit `xlsx_too_large` ab, sobald ein einzelner Wert größer als 32 KiB ist oder alle Werte zusammen `MaxFileSize` überschreiten. Das geschieht, bevor der Wert in die `Table` geht. Damit hat die Tabelle für `Analyze`, `Suggest` und `SuggestMapping` dieselbe Größenordnung wie beim CSV-Import. `cellBytes` gehört zum `xlsxReader` jedes Aufrufs, es gibt also keinen gemeinsamen Zustand zwischen Anfragen.
- `cut` schneidet jetzt an der Byte-Position des 200. Zeichens (`runeOffset` liest höchstens `MaxCell` Zeichen). `addError` ruft `cut` nur auf, wenn der Fehler tatsächlich in `p.Errors` aufgenommen wird. `checkRow` prüft die Länge ebenfalls mit `runeOffset`. Das Schneiden an `runeOffset` liegt immer auf einer Zeichengrenze.
- Befund 2 aus Runde 1 ist behoben. `printable` (core/cmd/vos/import.go:244-246) ersetzt jetzt auch `Cf` (U+200E/F, U+202A–E, U+2066–9 und weitere). Ein Test liegt vor.
- Weitere mögliche Verstärkungen habe ich in einer Kopie des Worktrees nachgemessen (`ReadFile` + `Analyze`):
  - 15 MiB leere Zellen `<c/>` (16 000 je Zeile, Zip 66 KiB): 0,53 s Lesen, 0,2 ms Analyse. Leere Werte zählen 0 Byte, Spalten jenseits von 50 belegen keinen Speicher, und die Zahl der Spalten ist auf 16 384 begrenzt. Der Aufwand wächst nur linear mit den entpackten Bytes, die höchstens 32 MiB betragen dürfen.
  - 5000 × 50 Verweise auf einen kurzen Shared String (Zip 52 KiB): 0,12 s Lesen, 9 ms Analyse.
  - Zahlen-Formatierung: `<v>1e308</v>` (5 Byte) wird zu 309 Zeichen. Gezählt wird der formatierte Wert, deshalb endet die Datei nach rund 2 MiB in 5 ms mit `xlsx_too_large`.
- Inline-Strings (`<is>`), `t="str"` und `t="d"`: Der zurückgegebene Wert durchläuft dieselbe Zählung. Ein langes `<v>` kostet nur seine eigenen entpackten Bytes (`TrimSpace`/`ParseFloat`/`Atoi` laufen linear).
- Analyse- und Vorschlagspfad: `SuggestMapping` gibt höchstens `SampleRows` Zeilen der jetzt begrenzten Tabelle an den bestehenden Suggester weiter. Die Pseudonymisierung bleibt unverändert, und dieser Pfad ist in dieser Runde nicht geändert worden.
- Die CLI-Erkennung von XLSX (`PK\x03\x04`) dient nur der Anzeige. Den Typ bestimmt weiterhin der Server.
- Tests: `go test ./core/internal/clubimport/ ./core/cmd/vos/` ist grün. `TestReadXLSXSharedStringAmplification` deckt das Szenario aus Runde 1, die Grenze je Zelle und die Gesamtgrenze ab.
- Lieferkette, DSGVO und Zugriffsrechte sind gegenüber Runde 1 unverändert: keine neuen Abhängigkeiten, keine neuen Datenarten, keine Logs, keine Änderung an http.go.
Urteil: OK
