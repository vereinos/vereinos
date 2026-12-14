# Security-Review Runde 1

Verzeichnis: `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-iii-soll-ist-d8e0`, Commit `32fcca59`.
Befehle (nur lesend):
- `git log -1 --oneline`, `git diff main...HEAD --stat`, `git diff main...HEAD -- modules/finanzen/internal/store/ modules/finanzen/module.json web/…`
- `grep`/`sed` auf `modules/finanzen/internal/api/{overview,server,scope}.go`, `store/{budgets,audits}.go`, `store/migrations/0014_budgets.sql`
- `./scripts/go-run go test ./modules/finanzen/...` – alle Pakete `ok`

## Befunde
Keine.

## Ohne Befund geprüft
- **Zugriff:** Route `GET /api/years/{year}/overview` unverändert `right: RightRead`, ohne `partial` also `partialDeny`; in `api()` (server.go) wird bei reiner `finanzen.teilkasse` vor jedem Store-Zugriff `403 {"error":"forbidden"}` geantwortet – gleicher Text, gleiche Größe wie bisher, kein Seitenkanal über Plan-Existenz. Keine andere Route liefert den Vergleich; `GET …/budgets` und `GET /api/budgets/{id}` waren schon `RightRead` ohne Teilkasse. Die einzige Einschränkung von Lesern im Modul ist die Teilkassen-Sicht (`scope`); wer `finanzen.lesen` hat, bekommt `everyAccount` und sieht das Ist aller Bereiche schon heute – Soll aller Bereiche legt also nichts Neues offen. Kassenprüfer-Rolle mit `finanzen.lesen` bekommt `budget` (Test `TestOverviewBudgetRights`).
- **Kein Entwurf:** `budgetComparison` liest `WHERE year = ? AND state = 'ADOPTED' ORDER BY version DESC LIMIT 1`; ein jüngerer Entwurf über einer beschlossenen Version wird nie gewählt, nur-Entwurf → `nil` (Test `TestBudgetComparisonVersion`). Positionen nur über `budgetLines(…, b.BudgetID)` dieser einen Version (eine Abfrage, keine Schleife über Versionen). Schema-CHECK erzwingt `adopted_on`/`adopted_body` NOT NULL bei `ADOPTED`, kein Scan-Fehler auf NULL möglich.
- **Personenbezogene Daten:** `BudgetComparison` enthält nur `budget_id`, `version`, `adopted_on`, `adopted_body`, Kategorie-/Bereichs- und Betragsfelder; kein `*_by_sub`, kein `adopted_ref`, keine Zeitstempel mit Personenbezug (API-Test prüft Abwesenheit). Nichts Neues gespeichert, nichts geloggt (Logzeile nur Methode/Route/Status/Dauer).
- **Prüfwerte:** `facts_sha256` (audits.go) hängt nicht an `store.Overview`; `printout.Report`/`OverviewPage`/`OverviewCSV` lesen `Budget` nicht (byte-gleich, Test). Overview-Transaktion liest nur, kein Eintrag in `audit_log` (Test `TestOverviewBudgetAuditFacts`).
- **SQL/Eingaben:** beide Abfragen parametrisiert (`?`), `year` wie bisher über `parseYear` + `FirstYear` validiert. Abfrage begrenzt (≤ 300 Positionen `MaxBudgetLines`, ein Datensatz Kopf).
- **Überlauf:** Diffs/Summen über `checked` → `ErrOverflow` (Test mit `math.MinInt64`); praktisch ausgeschlossen durch `MaxBudgetLineCents = 100_000_000_000` × 300 Positionen.
- **Fehlerbilder:** unbekannter Bereich → interner Fehler über `s.fail` (500 ohne Werte), keine Interna in der Antwort.
- **Oberfläche:** nur React-Text-Knoten, kein `dangerouslySetInnerHTML`, keine Inline-Styles/`eval`; Link `/budget?year=${o.year}` aus Server-Integer. CSP-konform.
- **Lieferkette:** keine neuen Go- oder npm-Abhängigkeiten (go.mod/go.sum/package.json/pnpm-lock unverändert). Keine Migration.
- **Modulgrenzen/Härtung:** keine neuen Kern-, Docker- oder Host-Zugriffe; Security-Header (`nosniff`, `no-store`, `Referrer-Policy`) unverändert über `logged`.

Urteil: OK
