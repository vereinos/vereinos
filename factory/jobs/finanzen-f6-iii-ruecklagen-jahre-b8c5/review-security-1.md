# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Rechte `GET /api/years/{year}/reserves.csv`: `RightRead`, ohne `partial` (also `partialDeny`), `api/server.go:385`. Sitzung fehlt → 401, reine Teilkasse und fremdes Recht → 403, `lesen`, `lesen+teilkasse` (`mixed`) und `lesen+abschliessen` → 200 (`TestReserveRights`). Das ist dasselbe Verhalten wie bei `…/reserves` und `GET /api/reserves/{id}` seit F6-ii. `years` am Detail wird nur aus Bewegungen abgeleitet, die über dieselbe Route schon sichtbar waren. Niemand sieht mehr als vorher.
- Oberfläche: `/reserves/:id` liegt in `app.tsx` hinter `NotForSubCash`. Gesperrt wird nur die reine Teilkasse, der Server prüft ohnehin selbst. Der CSV-Knopf hängt an `useReserves`, und diesen Abruf macht die Teilkasse nie.
- Rechte-Doku: Die README-Teilkassen-Tabelle hat jetzt `…/reserves`, `…/reserves.csv`, `/api/reserves…`, `/api/reserve-moves/…` unter „nein → 403“. Das stimmt mit `partialDeny` überein. Die Hilfe de/en sagt „jede Person mit Lesen, eine Teilkasse nicht“, gleich wie in F6-ii, und passt zum Code („Teilkasse“ meint dort die Sitzung ohne Lesen). Die Seite hat für jedes Recht keine Schreibknöpfe, das Hilfe-Versprechen stimmt.
- IDOR: Das Modul hat einen Mandanten. `{id}` wird als SQL-Parameter gebunden (`readReserve`), im Client mit `id()` kodiert. Unbekannte ID → 404.
- CSV: `csvText(r.Name)` schützt gegen Formeln (`= + - @ \t \r`, auch nach führenden Leerzeichen). Art ist ein fester Name aus `reserveKindNames`. Zweck, Fundstelle und Grund stehen nicht im Code von `ReservesCSV`, `TestReservesCSVRoute` sucht die Beispieltexte. Dateiname nur aus der validierten Jahreszahl (`parseYear`, Regex), `Content-Disposition` über `mime.FormatMediaType`, `Content-Type text/csv`, CSP `default-src 'none'` über `writeCSV`. Summen mit `calc.add` und Überlaufprüfung. Ein Überlauf geht über `s.fail` und gibt keine Interna preis.
- Druck: `overview.go`, `report.go` nutzen `html/template`. Name und Sätze (`{{.}}`) werden escaped, kein `template.HTML`. Der neue Satz enthält nur das formatierte Datum. Golden-Tests für Byte-Gleichheit ohne Rücklagen bzw. ohne späte Bewegung sind vorhanden.
- `?year=`: Wird nur übernommen, wenn es auf `^\d{4}$` passt (`reserve.tsx`). Daraus entsteht nur ein interner `Link` auf `/reserves?year=…`, kein offener Redirect. In der URL stehen nur Rücklagen-ID und Jahr, keine Personendaten. Der Tab-Titel enthält keinen Freitext.
- `after_audit`/EXISTS: Der Vergleich gilt nur `a.year = m.year`, und `audits.year` ist UNIQUE. `created_at` des Prüfvermerks liefert `GET /api/years/{year}/overview` (`audit.created_at`) schon heute jedem mit `finanzen.lesen`. Der Bericht nennt nur den Tag. Über Zeitstempel lässt sich also nichts erschließen, was der Aufrufer nicht ohnehin sieht. Andere Jahre fließen nicht ein (Tabellentest „anderes Jahr“).
- Ressourcen: Die Lücken-Schleife in `reserveDetail` ist durch den Jahresbereich der Bewegungen begrenzt, Additionen laufen über `checked`.
- Logs/Prüfprotokoll: Lesen von Detail, Liste, CSV und `overview.html` schreibt nichts in `audit_log`. Das Log enthält nur die Route-Muster, keine Namen, Zwecke oder Beträge (erweiterter `TestReserveAuditAndLogs`). Kein `console`, kein `localStorage`, kein `dangerouslySetInnerHTML` in den neuen Komponenten. `useReserve` hat `gcTime: 0`.
- DSGVO: keine neue Datenart, `recorded_by_sub` bleibt draußen, `/vos/export` und `/vos/erase` ohne Änderung nötig.
- Lieferkette/Härtung: keine Änderung an `go.mod`/`go.sum`, `package.json` oder Lockfile. CSP unverändert, Container unverändert.
- Lokal ausgeführt: `go test` für `store`, `printout` und `api` (Reserve/Overview/Narrow), grün.
Urteil: OK
