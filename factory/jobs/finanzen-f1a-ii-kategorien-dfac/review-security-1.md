# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Rechte je Route (`server.go`): GET `/api/categories` und `/api/cost-centers` mit `finanzen.lesen`, alle POST/PATCH einschließlich `/api/categories/template` mit `finanzen.einrichten`. Die Prüfung läuft serverseitig über die bestehende Routentabelle, `sess.Sub` kommt aus der Sitzung, nie aus dem Body.
- IDOR: Die Daten gehören dem Verein, das Modul hat eine Datenbank je Instanz. `{id}` wird nur als SQL-Parameter benutzt, Unbekanntes ergibt `404`.
- `core.departments.read`: `coredir.DepartmentIDs` dekodiert nur `id` (Namen und Beitragsarten werden beim Dekodieren verworfen) und hat keinen Cache. Je Aufruf gibt es einen Abruf mit `coreCheckLimit` 10 s und `maxBody` 4 MiB. Nicht-200 und falsche Form ergeben `ErrUnavailable` und damit `503`. Die Fehlermeldung enthält nur den Status. Ohne Abteilung oder mit unveränderter Abteilung im PATCH wird der Kern nicht gefragt. Gespeichert wird nur die gewählte ID, wie in TOM und `department_directory` beschrieben. Kein Netzaufruf in der Schreib-Transaktion.
- Modulgrenze: nur `/api/v1/module/departments` und `/roles` mit Basic des Modul-Clients, Manifest-Rechte passen dazu. `fakecore` wird nur von Tests importiert.
- Migration 0002: STRICT-Tabellen, CHECKs spiegeln die Go-Validierung (Schlüssel, Längen, `chart_account`, Richtung, Bereich, Merkmale nur bei `IN`). Die Trigger `categories_fixed` (id/key/direction), `cost_centers_fixed` (id) und `*_kept` (kein DELETE) sind vorhanden. Der Unique-Index `lower(name)` und der partielle Unique-Index auf `department_id` sichern zusätzlich zur Go-Prüfung. Indizes auf `created_by_sub` sind da. `settings.template` mit CHECK, Altdaten bleiben unberührt.
- Eingaben: Body 64 KiB, unbekannte Felder `400`, also auch `key`/`direction` im PATCH. Die Texte werden mit `text()` geprüft (UTF-8, Länge in Runen, ohne Steuer- und Formatzeichen). `department_id` muss druckbares ASCII mit 1–64 Zeichen sein. `?active` erlaubt nur `all`. Alle SQL-Abfragen sind parametrisiert, es gibt keine String-Konkatenation mit Eingaben. Die Grenzen 200 und 200 gelten auch für Vorlagen.
- Logs: In den neuen Pfaden gibt es kein eigenes Logging. `fail` loggt nur Route und Fehler, und die Store-Fehler enthalten keine Namen, Schlüssel oder IDs (SQLite-Constraint-Meldungen nennen nur Spalten).
- Prüfprotokoll: Das Detail ist nur `CREATED`/`UPDATED`/`DEACTIVATED`/`REACTIVATED`. Bei `TEMPLATE_APPLIED` ist das Objekt der Vorlagenname aus der festen Liste. Ohne Wirkung wird keine Zeile geschrieben.
- DSGVO: `/vos/export` liefert `categories_created` (id, key) und `cost_centers_created` (nur id, ohne Namen), `/vos/erase` leert `created_by_sub` in beiden Tabellen. In `/vos/records` stehen `categories_created_by`, `cost_centers_created_by` und `department_directory` (memory, Dauer der Anfrage). TOM und Zweck von `audit_log` sind ergänzt.
- Lieferkette: Es gibt keine neuen Abhängigkeiten.
- Tests: `go test ./modules/finanzen/...` ist grün.
Urteil: OK
