# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht ausgeführt (Vorgabe); gezielt `go test ./sdk/...` grün, `gofmt -l` leer, `go vet ./sdk/...` ohne Befund.

## Befunde
(keine)

## Geprüft
- `sdk/contracts/vos-export.v1.json:25` – `files[].id` jetzt `^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,63}$`: kein führender Punkt mehr möglich, damit sind `.`, `..` und `.hidden` ausgeschlossen; Test deckt genau diese Fälle plus einen gültigen Namen mit Punkt (`a.b-1_c`) und einen Schrägstrich-Fall ab. `/` ist über die Zeichenklasse ohnehin nie erlaubt. Beschreibungen für `id` (Pfadsegment) und `name` (freier Text, nie Pfad) wie in Security-Runde-1 Befund 1 verlangt ergänzt.
- `sdk/pflicht-endpunkte.md:81,93` – Satz zu `/vos/health` (nur `GET`, sonst `405 method_not_allowed`) und Satz, dass der Kern `id` escapt als Pfadsegment einsetzt und `name` nie ungeprüft als Dateipfad/ZIP-Eintrag nimmt, decken Security-Befund 1 und Code-Befund 1 aus Runde 1 ab.
- `sdk/vosconform/validate.go:241-246` – Schlüsselname fehlt jetzt in der Fehlermeldung (`"a property not in the contract"`), Pfad wird als `at+".*"` statt `at+"."+k` gebaut. Das ist pro Verschachtelungsebene korrekt: `at` ist immer der Pfad des umschließenden Objekts ohne den aktuellen Schlüssel, also entsteht keine Verkettung mehrerer `.*` und auch keine Wertleckage – passt zu Security-Befund 2.
- `sdk/vosconform/validate_test.go` – neue Tabellenzeilen für `id` mit `.`, `..`, `.hidden`, `a/b` (ungültig) und `a.b-1_c` (gültig) sowie Erweiterung von `TestErrorsHoldNoValues` um einen Schlüssel mit eingebettetem Namen (`secret-Xk2 Max Mustermann`), der weder als `secret` noch als `Mustermann` in der Fehlermeldung auftaucht. Beide Befunde aus der Security-Review sind damit durch Tests abgedeckt, nicht nur durch Beschreibung.
- Nichts kaputt: keine Modul-Änderungen in diesem Commit, nur `sdk/`; Diff ist minimal und auf die zwei Befunde begrenzt. `go test ./sdk/...` bleibt grün.
- Zu Code-Befund 2 aus Runde 1 (zusätzlicher Export-Lesezugriff bei Erase) wurde laut `build.md` bewusst nichts geändert; das war in Runde 1 kein „hoch“/„mittel“-Befund, daher kein Hindernis für dieses Urteil.

Urteil: OK
