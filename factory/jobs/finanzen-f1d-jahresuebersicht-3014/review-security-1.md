# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- **Zugriff:** `server.go:173–175` hängt die drei Routen mit `RightRead` (`finanzen.lesen`) an denselben `s.api`-Wrapper wie die übrigen Routen: Sitzung (401), Recht serverseitig (403). `overview_test.go:167` prüft 403 ohne Recht. Es gibt keine Objekt-IDs im Pfad, nur das Jahr, also keinen IDOR-Pfad. Andere Lese-Teilrechte gibt es im Manifest nicht; die Teilkassen-Sperre ist laut Spec bewusst F3b.
- **Eingaben:** `parseYear` nimmt nur `^[0-9]{4}$`, dazu `year < FirstYear (2000)` → 400 `invalid`; ein unbekanntes Jahr gibt `ErrYearNotFound` → 404. Alle SQL-Abfragen in `store/overview.go` haben Platzhalter und kein String-Bauen. Es wird kein Body gelesen.
- **Druck-HTML:** `report.go` rendert mit `html/template`, alle Vereinsnamen (Konto, Kategorie) sind Daten und werden escaped (Test mit `<script>`). Das CSS ist eingebettet und fest, der Hash wird aus derselben Quelle gebildet, und `printout_test.go:101` vergleicht ihn mit dem tatsächlich gerenderten `<style>`. Die CSP ist `default-src 'none'; style-src 'sha256-…'`, ohne Skript und ohne Formular. Die Header: `no-store` und `nosniff` setzt die Middleware `logged`, der Handler überschreibt `Referrer-Policy: no-referrer`; `overview_test.go:183` prüft das.
- **CSV:** `csvText` ist identisch zu beitraege (führende Leerzeichen, `= + - @ \t \r`) und wird auf Bereich, Schlüssel und Name angewandt. Abschnitt und Beträge sind feste Werte bzw. Zahlen. `encoding/csv` quotet `;`, `"` und Zeilenumbrüche. Header: `attachment` über `mime.FormatMediaType`, CSP `default-src 'none'`, `no-store` und `nosniff` aus der Middleware (Test Zeile 221).
- **Überlauf:** `checked.add/sub` in `aggregate` und `balances` sowie `calc.surplus` in printout erkennen Überläufe korrekt. SQLites `integer overflow` wird auf `ErrOverflow` abgebildet, die Route antwortet dann generisch 500. `amount()` behandelt `MinInt64` über `uint64` richtig.
- **Datensparsamkeit/DSGVO:** Die Abfragen lesen weder Buchungstexte, Belegnummern noch Personen-/`booked_by`-Felder, nur Summen und die Namen von Konten, Kategorien und Kostenstellen (Vereinsdaten). Es gibt keinen neuen Datenbestand und keine neue Frist; `/vos/export` und `/vos/erase` bleiben unberührt. Der Test in `overview_test.go:197` schließt Namen und Belegnummern aus.
- **Logs:** Die Middleware loggt nur Methode, Routenmuster, Status und Dauer. Die Fehlertexte von `overview.go` enthalten keine Beträge und keine Namen (höchstens einen unbekannten Bereichs-Code).
- **Lieferkette:** Es gibt keine neuen Abhängigkeiten, nur die Standardbibliothek.
- **Modulgrenzen und Härtung:** Kein Zugriff auf Kern, Docker oder fremde Datenbanken. Die Fehlerantworten verraten keine Interna. Am Container ändert sich nichts.
- `go test ./modules/finanzen/...` läuft grün.

Urteil: OK
