# Security-Review Runde 1

Verzeichnis: `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-iii-b-kassenbericht-e23e`, Commit `aeb16665`.
Befehle: `git diff main...HEAD` (Stat und Code), `grep`/`sed` lesend in `modules/finanzen/internal/{api,printout,store}`, `./scripts/go-run go test ./modules/finanzen/...` (alle Pakete ok).

## Befunde
Keine.

## Ohne Befund geprüft
- Route `GET /api/years/{year}/soll-ist.csv` (`api/server.go:328`): `RightRead`, ohne `partial`-Feld also `partialDeny` (Nullwert). Die Middleware (`api/server.go:433-443`) antwortet mit 401 bzw. 403, bevor der Handler läuft. Damit kommt 403 für die reine Teilkasse immer vor 404/`year_not_found` und verrät nicht, ob ein Plan existiert. Getestet in `api/sollist_test.go:30`.
- 404 ohne beschlossenen Plan: `getBudgetCSV` prüft `o.Budget == nil` und antwortet mit `store.ErrNotFound`. `budgetComparison` liest nur `state = ADOPTED`, ein Entwurf kommt also nicht in die Datei. Test mit Entwurf: `sollist_test.go:23-26`.
- Formel-Injektion: Bereich, Schlüssel und Name (Kategorie `NameDe`, Kopfzeile mit Gremium) laufen durch `csvText` (`=`, `+`, `-`, `@`, Tab, CR, auch nach führenden Leerzeichen). Abschnitt und Hinweis sind feste Konstanten. Beträge kommen aus `csvAmount` (Ziffern, Komma, `-`). Das Gremium stammt aus `bodyNames` bzw. aus dem Code, den der CHECK auf `MEMBERS_MEETING|BOARD|OTHER` beschränkt.
- Header: `writeCSV` setzt `text/csv; charset=utf-8`, die `Content-Disposition` über `mime.FormatMediaType` mit einem Dateinamen aus festem Text und einer Zahl, dazu `Content-Security-Policy: default-src 'none'`. Unverändert für `overview.csv`.
- Kein `adopted_ref`, kein `adopted_by_sub`, keine Personen: Das SELECT in `store/budgetcompare.go:80` liest nur id, version, adopted_on, adopted_body und adopted_at.
- HTML-Escaping: `printout/budget.go` nutzt nur `html/template` und kein `template.HTML`. Alle Daten (Label, Name, Beträge, Sätze) kommen als `{{.}}`-Werte. In den Template-Text werden nur Go-Konstanten eingesetzt (`data-label`, Kopfzeilen). Das `+` wird über `DiffPlus` im Template geschrieben, ohne Umgehung des Escapings.
- CSP/Style-Hash: `StyleSource` hasht das eingebettete `report.css` zur Laufzeit (`printout/report.go:34-37`). Die neue Datei hat keine CSS-Kommentare, die `html/template` entfernen würde. `printout_test.go:98-104` vergleicht den Hash des tatsächlich ausgelieferten `<style>` mit `CSP`. Laut build.md ist die Browserprüfung grün.
- Teilkasse: Bericht (`report`), `overview.html` und `overview` sind `partialDeny`. Der Teilkassen-Zählbericht (`counts/{count}/report`) ruft `planOf` nicht auf. Andere Aufrufer von `planOf` gibt es nicht.
- Prüfwerte: Es gibt keine Migration und keine Schreibzugriffe. Der Abschnitt entsteht nur beim Rendern. `facts_sha256`, Kettenkopf und Prüfvermerk bleiben unberührt, und es gibt keinen `audit_log`-Eintrag (Test `sollist_test.go:126-138`).
- Satz „Version {n} wurde nach der Kassenprüfung beschlossen.“: Je Jahr gibt es nur einen Vermerk (`audits.year UNIQUE`). Er ist unveränderlich und nicht löschbar (Trigger `audits_immutable`/`audits_retained`), einen Widerruf gibt es nicht, und ein geprüftes Jahr lässt sich nicht wieder öffnen (`0010`). `adopted_at` ist bei ADOPTED NOT NULL (CHECK in `0014`). Beide Werte stammen aus `formatTime` (UTC, feste Breite `…T15:04:05.000000Z`), der Vergleich als String ist also korrekt. Eine Lücke, in der der Satz fälschlich fehlt, gibt es nicht.
- `json:"-"` für `BudgetComparison.AdoptedAt` und `OverviewAudit.CreatedAt`: Die Felder tauchen in keiner JSON-Antwort auf. Der Test prüft die JSON-Schlüssel von `audit`/`budget`.
- Lieferkette: keine Änderung an `go.mod`/`go.sum`/`package.json`/`pnpm-lock.yaml`, keine Migration.
- DSGVO: keine neuen personenbezogenen Daten, keine neuen Logs, keine Speicherung, Löschfristen unberührt.
- Fehler: Ein Parse-Fehler in `day()` landet über `s.fail` als generische Antwort ohne Interna.

Urteil: OK
