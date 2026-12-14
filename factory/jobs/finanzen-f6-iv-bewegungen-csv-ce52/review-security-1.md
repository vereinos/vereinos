# Security-Review Runde 1
## Befunde
1. [niedrig] docs/finanzen-verfahren.md (Änderungsverzeichnis 2026.11.58) – „Teilkasse nie“ ist ungenau: Wer `finanzen.lesen` und Teilkasse zugleich hat, bekommt 200, wie bei `GET /api/reserves/{id}` und `reserves.csv`. Gesperrt ist nur die reine Teilkasse. → Bei Gelegenheit „Teilkasse ohne `finanzen.lesen` nie“ schreiben. Es ist kein Sicherheitsfehler, weil der Code fail-closed ist.

## Ohne Befund geprüft
- Zugriff: Die Route `GET /api/reserves/{id}/moves.csv` hat `RightRead`. Ohne `partial` gilt `partialDeny`, wie bei `GET /api/reserves/{id}` und `reserves.csv` (server.go:504–507). Ohne Sitzung kommt 401. Reine Teilkasse und Sitzung ohne Recht bekommen 403. Bei `lesen`+Teilkasse ist `whole` wahr, daher 200. Die Abweichung des Builders vom Wortlaut von AK 3 ist richtig. Sie gleicht genau dem bestehenden Verhalten und gibt keine neuen Rechte. Die CSV ist eine echte Teilmenge von `GET /api/reserves/{id}` mit demselben Recht und denselben Daten aus `Store.Reserve`. Niemand sieht damit mehr als bisher.
- Unbekannte ID: `Store.Reserve` gibt `ErrNotFound`, `s.fail` macht daraus `404 not_found`. Antwort und Code sind dieselben wie bei `GET /api/reserves/{id}`, die Route verrät also nichts über die Existenz. Die ID geht nur als gebundener SQL-Parameter weiter (`m.reserve_id = ?`).
- CSV-Inhalt: Name, Zweck, `decided_ref`, Grund, `recorded_at` und Subs stehen nicht darin. Golden-Test und Negativtest in `reservemovescsv_test.go` prüfen das, `TestReserveMovesCSVRoute` prüft die ganze Antwort.
- Formel-Schutz: Jahr ist eine Zahl. Die Art kommt aus einer festen Map, der Betrag ist eine Zahl. Das Datum kommt aus `germanDay`. Das Gremium ist durch DB-CHECK auf `MEMBERS_MEETING|BOARD|OTHER` begrenzt (0016_reserves.sql:35) und wird über `bodyName` übersetzt. Datum und Gremium laufen zusätzlich durch `csvText`. Freitext kommt in der Datei nicht vor.
- Dateiname/`Content-Disposition`: `ReserveMovesCSVName(d.ID)` nimmt die ID aus dem Store-Ergebnis, nicht aus dem Pfad. Die Whitelist `[0-9a-f-]` ersetzt alles andere durch `x`, ein Tabellentest deckt `/`, `"`, Leerzeichen, Umlaut und Großbuchstaben ab. Der Header kommt aus `mime.FormatMediaType`. `writeCSV` setzt `text/csv` und `CSP default-src 'none'`.
- Logs/Prüfprotokoll: Der Handler loggt nichts. `TestReserveAuditAndLogs` liest die neue Route und zeigt: Es entsteht kein Prüfprotokoll, und im Log stehen weder Name noch Betrag. `s.fail` loggt nur ohne Werte.
- Oberfläche: `saveFile` direkt, kein `localStorage` (Vitest). Der Aufruf geht nur an die eigene `/api`, die ID ist über `id()` kodiert.
- Doku/Hilfe/README: Recht `finanzen.lesen` und Sperre für Teilkassen stimmen mit dem Code überein. Ausnahme ist die ungenaue Formulierung im Änderungsverzeichnis unter Befund 1.
- Lieferkette: keine Änderung an `go.mod`/`go.sum`/`package.json`/Lockfile, keine neue Abhängigkeit.
- Keine Migration, kein neues Recht, keine neue Datenart. `/vos/export` und `/vos/erase` sind nicht betroffen.
- Tests: `go test ./modules/finanzen/internal/{printout,api} -run Reserve` grün.

Urteil: OK
