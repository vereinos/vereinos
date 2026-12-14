# Security-Review Runde 3
## Befunde
Keine.

## Ohne Befund geprüft
- Befund aus Runde 2 (Jahr eines Laufs): Er ist mit 5d66c1f2 behoben. `validRunPeriod` (store/validate.go:73) nimmt nur Jahre von 2000 bis heute + 2 an, gerechnet in der Vereinszone über `s.today()`. `prepareRun` (store/charges.go:239) prüft das direkt nach `ParsePeriod`, also vor jeder Abfrage und jedem INSERT. Weil `PreviewCharges` und `RunCharges` (in der Transaktion) beide über `prepareRun` laufen, gilt die Grenze für Vorschau und Lauf. Ein Verstoß liefert `invalid("period")` und damit `400 invalid`. Ein Lauf mit `2207` kann jetzt keinen Schlüssel mit der Frist 2215 mehr anlegen.
- Weitere Wege für einen Zeitraum von außen: Es gibt keine. Posten werden nur über den Lauf und über `CorrectCharge` eingefügt. `CorrectCharge` (charges.go:495) liest den Zeitraum aus dem gespeicherten Posten, und das neue `due_on` bleibt durch `validDueOn` gebunden. `periodIn` und `validPeriod` in api/charges.go dienen nur der Formprüfung und als Filter. Dass Filter den vollen Bereich behalten, ist unkritisch, denn Filter legen nichts an.
- Tests: `TestDateBounds` prüft die Grenzen 2000/1999 und 2028/2029 sowie 2207 und 9999 in allen Periodenformen. `TestToday` prüft die Vereinszone an Silvester. Der API-Test prüft Vorschau und Lauf mit `2207` (auch mit gültigem `expect`) auf `400 invalid`. `go test ./modules/beitraege/...` ist grün.
- Seit Runde 2 sind Manifest, Rechte, Routen, Logs und `go.mod` unverändert. Die Fehlermeldung enthält nur das Feld `period` und keine Interna.

Urteil: OK
