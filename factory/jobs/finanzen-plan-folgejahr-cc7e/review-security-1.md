# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Migration `0015_budget_next_year.sql`: Der Lauf hängt an `migrate` → `inTx` (`store.go:215`). Ein Fehler in irgendeiner Anweisung führt zu `tx.Rollback()`. Weil SQLite DDL transaktional behandelt, kommen Trigger, Tabellen und Zeilen dann vollständig zurück, und `schema_migrations` wird nicht erhöht. Beim nächsten Start läuft die Migration erneut.
- Reihenfolge der Migration: Erst werden die Trigger gelöscht, dann `*_new` angelegt und die Zeilen kopiert, danach wird erst `budget_lines` (Kind) und dann `budgets` (Eltern) gelöscht. Bei `foreign_keys=ON` verletzt das implizite DELETE von `DROP TABLE budgets` keinen Verweis. Außer `budget_lines` verweist keine Tabelle, kein Trigger und keine View auf `budgets` oder `budget_lines` (geprüft mit grep über 0001–0013). Beim Umbenennen folgt der Verweis `budget_lines_new → budgets_new` dem neuen Namen. Der Test prüft `pragma_foreign_key_list`/`foreign_key_check`.
- Datenverlust: Beide `INSERT … SELECT` führen alle zwölf bzw. fünf Spalten ausdrücklich auf. Die Spalten, CHECKs, `UNIQUE`, `STRICT` und `WITHOUT ROWID` stimmen mit 0014 überein, nur `REFERENCES fiscal_years` fehlt. Die vorhandenen Daten erfüllen alle CHECKs von 0014, deshalb kann das Kopieren nicht scheitern. Der Test vergleicht alle Zeilen vor und nach der Migration.
- Trigger: Die sieben Trigger sind wortgleich mit 0014 (`diff` der Trigger-Abschnitte leer). Der Test vergleicht außerdem `sqlite_schema.sql` und deckt tabellengetrieben ab: Ändern, Löschen vor Fristende, `INSERT OR REPLACE` und Beschluss eines leeren Entwurfs.
- `budgets_year` lässt sich nicht umgehen:
  - Bei leerer `fiscal_years` ist `max(year)+1` NULL, `NEW.year IS NOT NULL` ist also wahr, und der Trigger bricht ab.
  - Ein UPDATE des Jahres verhindert `budgets_immutable` (`NEW.year IS NOT OLD.year`).
  - Geschäftsjahre lassen sich nicht löschen (Trigger `fiscal_years_kept`, 0001). Ein einmal erlaubtes Folgejahr bleibt deshalb gültig, und ein Plan kann nicht auf `max+2` „verwaisen“.
  - Im Code gibt es kein UPDATE von `fiscal_years.year`.
- Prüfprotokoll und Hash-Kette: Die Migration fasst `audit_log` nicht an. `CreateBudget` schreibt weiter `BUDGET_CHANGED` wie bisher.
- Store `budgetYear`: Die Abfrage ist parametrisiert, ohne Geschäftsjahr gibt es `ErrYearNotFound`. Er gilt nur in `Budgets` und `CreateBudget`. Übersicht, CSV/HTML, Soll-Ist, Kassenbericht und Abschluss nutzen weiter `yearState`, also 404 (API-Test vorhanden). Buchen in 2027 ist weiter durch den Fremdschlüssel `entries → fiscal_years` und die Buchungsregeln gesperrt.
- Rechte: Die Routen in `api/server.go:341-346` sind unverändert (`RightRead` bzw. `RightClose`). Die Prüfung findet auf dem Server statt, und der Test deckt Leser und Teilkasse (403) ab.
- DSGVO: Es entstehen keine neuen Datenarten. `retain_until` = `RecordRetainUntil(year)` ergibt für 2027 den 31.12.2037. Fristlauf, `/vos/erase` und `/vos/export` arbeiten ohne JOIN auf `fiscal_years` und erfassen damit auch Pläne des Folgejahres (Tests vorhanden). Die Zeile im Datenschutz-Verzeichnis ist ergänzt. Es kommen keine neuen Logausgaben hinzu.
- `Open → openFS`: `openFS` ist nicht exportiert, und `Open` übergibt immer das eingebettete `migrationFiles`. Weder Konfiguration noch Umgebung noch API geben einen anderen Migrationssatz vor.
- Oberfläche: Die Texte laufen über i18n, es gibt kein `dangerouslySetInnerHTML`, und die Jahreszahl kommt aus der Liste der Geschäftsjahre.
- Lieferkette: keine neuen Abhängigkeiten.
- Tests: `go test ./modules/finanzen/...` ist grün (0 FAIL).

Urteil: OK
