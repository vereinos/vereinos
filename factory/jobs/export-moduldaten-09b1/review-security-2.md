# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (`count` ungeprüft) ist behoben. `checkFirst` (core/internal/clubexport/modules.go:194) weist die erste Seite ab, wenn `total > MaxModuleRows`, wenn `len(rows) > total` oder wenn `next == null && len(rows) != total`. Die Prüfung läuft in `download` (http.go:254) vor dem Prüfprotokoll: Der Client bekommt 502 `module_unavailable`, es entsteht kein Eintrag, und ins Log geht nur der feste Grund `wrong_total` bzw. `too_many_rows`. Ein negatives `total` lehnt schon das Schema ab (`minimum: 0`). Es würde außerdem an `len(rows) > total` scheitern.
- Abbruch beim Streamen: `moduleRows` bricht ab, sobald mehr Zeilen kommen als `req.first.Total`. Weil `total ≤ MaxModuleRows` gilt, ersetzt das die alte Grenze gleichwertig. Der protokollierte `count` ist damit eine echte Obergrenze. Weniger Zeilen bleiben erlaubt, das steht in `docs/export.md`, `docs/datenschutz/pruefprotokoll.md` und `sdk/pflicht-endpunkte.md`. Die Seiten- und Cursor-Grenzen sind unverändert.
- Befund 2 aus Runde 1 (Circuit-Breaker): Die Spec-Abweichung ist jetzt in `docs/export.md` beschrieben. Kein weiterer Bedarf.
- `extendWrite` (http.go:310): Die Obergrenze wird einmal beim Aufruf festgelegt (`time.Now() + writeMax`, 10 min) und von jeder Verlängerung eingehalten (`d.After(limit)`). Verlängert wird nur nach erfolgreich geholter und geprüfter erster Seite (`req.onPage()` erst nach `checkFirst`) und nach jeder weiteren erfolgreich geholten Seite (`onPage` erst nach `fetchPage` ohne Fehler). Schlägt ein Abruf fehl, gibt es keine Verlängerung.
- Kein Slowloris-Hebel: Der Client kann die Frist nicht selbst verschieben, denn sie hängt nur an Modulseiten. Liest ein Client nicht mehr, blockiert `emit`. Dann holt der Kern keine weitere Seite, die Frist bleibt stehen, und das Schreiben scheitert spätestens 30 s nach der letzten Seite (`stageWrite`). Ein Client, der gerade schnell genug liest, hält eine Verbindung höchstens 10 min. Dafür braucht er eine Anmeldung, das Modulrecht und eine frische Sitzung, und das Modul muss genug Seiten liefern. `ReadTimeout` und `IdleTimeout` des Servers bleiben unverändert. Die Kern-Exportarten (ohne Modul) bekommen keine Verlängerung.
- Schreibt ein Writer ohne Deadline-Unterstützung (Middleware ohne `Unwrap`), wird der Fehler von `SetWriteDeadline` ignoriert. Dann gilt das alte Verhalten (30 s). Das ist fail-safe, kein Sicherheitsproblem.
- Keine neuen Abhängigkeiten, keine neuen Eingabepfade, keine personenbezogenen Daten in den neuen Logzeilen. Die Doku-Änderungen (`docs/cli.md`: gleiche Meldung für unbekannte und nicht erlaubte Art) verraten nichts über Modularten.
- Tests: `go test ./core/internal/clubexport/` grün. `TestModuleWriteDeadline` deckt Verlängerung und Obergrenze ab, `TestModuleUnavailable` die vier `total`-Fälle samt Grund im Log.

Urteil: OK
