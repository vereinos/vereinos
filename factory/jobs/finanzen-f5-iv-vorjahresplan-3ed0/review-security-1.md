# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Rechte: `POST /api/years/{year}/budgets` bleibt die einzige Route, weiterhin `RightClose` im Router (`api/server.go:342`), also fail-closed auf dem Server. Keine neue Route und kein neues Recht. Der API-Test deckt ohne Sitzung `401`, Teilkasse `403`, Leser/Prüfer `403` und fremde Origin `403` ab.
- Quelle/IDOR: `copy_from` wird nicht nachgeschlagen, sondern mit der höchsten beschlossenen Version von `year − 1` verglichen (`store/budgets.go`, Abfrage `WHERE year = ? AND state = ? ORDER BY version DESC LIMIT 1`). Ein Entwurf, eine überholte Version, ein anderes Jahr, eine unbekannte ID und ein Vorjahr ohne Geschäftsjahr ergeben `ErrBudgetChanged`. Eine ID, die keine UUID ist, ergibt vorher `ErrInvalid`. Kopiert wird nur aus der so ermittelten Kennung (`source = prev`), nie aus der Kennung des Clients. Das Modul hat eine eigene Datenbank für einen Verein, deshalb ist kein vereinsfremder Zugriff möglich.
- Eingabe: `decode` mit `DisallowUnknownFields` und Größenlimit. `copy_from: ""` ergibt `400`. Alle SQL-Abfragen sind parametrisiert.
- Transaktion/Wettlauf: Prüfung, Insert, Kopie der Positionen und Prüfprotokoll laufen in einer Transaktion mit `_txlock=immediate`, also mit serialisierten Schreibern. Zusätzlich sichern `UNIQUE (year, version)` und `budgets_draft` ab. Zwei gleichzeitige Anlagen ergeben genau eine Version 1, die zweite bekommt `budget_exists`. Eine abgelehnte Anfrage hinterlässt keine Zeile in `budgets` (getestet).
- Abgeschlossene Jahre: Das Verhalten ist unverändert („A closed year is allowed“, wie F5-i/ii). `TestBudgetClosedYear` prüft nach der Übernahme `facts_sha256`, den Kettenkopf und den Prüfvermerk beider Jahre. Die Quelle bleibt unverändert, denn sie wird nur gelesen, und `lines_sha256` ist gleich.
- Prüfprotokoll: genau ein `BUDGET_CHANGED`/`CREATED_FROM_PREVIOUS` mit der neuen Kennung, ohne Betrag und ohne Kennung der Quelle. Das Detail steht in `auditDetails` und passt zum CHECK der Spalte. Der Eintrag läuft in derselben Transaktion durch die bestehende Hash-Kette.
- Logs und Fehler: kein neuer Log-Aufruf. `fail` bildet `ErrBudgetExists` auf `409 budget_exists` ab, ohne Interna.
- DSGVO: Kopiert werden nur `category_id`, `area`, `direction` und `amount_cents`. Fundstelle, Gremium und `*_by_sub` der Quelle werden nicht übernommen, `created_by_sub` ist das übernehmende Konto. `retain_until` richtet sich nach dem Planjahr. `docs/datenschutz/finanzen.md` nennt das neue Detail. Es gibt keine neue Datenart, und Export/Löschung sind unverändert.
- Oberfläche: Das Vorjahr wird nur mit `may.close` abgefragt. Es gibt kein `dangerouslySetInnerHTML` und keine Speicherung im Browser.
- Lieferkette: keine neuen Abhängigkeiten (go.mod und package.json unverändert).
- Tests: `go test ./modules/finanzen/...` ist grün.
Urteil: OK
