# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 vollständig behoben (b121b1b): `getEvent` liefert bei `audience = account` ohne `core.accounts.read` `404 not_found` ohne Konto-ID (manage.go:270-275); `PUT` und `DELETE` prüfen das Recht vor dem Schreiben und reichen `personal` in `ReplaceCoreEvent`/`DeleteCoreEvent` durch, die Bedingung `(? OR audience <> 'account')` steht in derselben Abfrage innerhalb der Transaktion (`coreKey`, `DELETE … RETURNING`), also kein Zeitfenster zwischen Prüfen und Ändern. Umstellen eines persönlichen Termins auf `all`/`role` ohne das Recht damit ausgeschlossen. Fehler bei der Rechteprüfung gehen über `h.fail` (fail-closed). Gleiche Antwort `404` wie für nicht vorhandene IDs, also kein Existenz-Orakel.
- Test `TestManageInvalid` deckt GET/PUT/DELETE ohne Recht (404, keine Konto-ID in der Antwort, Termin unverändert) und GET/DELETE mit Recht ab; `go test ./core/internal/calendar/ ./core/internal/access/ ./core/cmd/vos-core/` grün.
- `readEvent` nutzt dieselbe Hilfsfunktion `personal`, Neuanlage/Änderung auf Zielgruppe `account` weiter nur mit `core.accounts.read`.
- SQL weiter vollständig parametrisiert (bool als Parameter).
- Oberfläche: Zielgruppen „Rolle“/„Person“ ohne Leserecht nur gesperrt angezeigt; Server prüft unabhängig, keine neuen Datenflüsse, keine `innerHTML`-Nutzung; neuer i18n-Schlüssel de+en.
- Merge von `main` (59af44b) ohne sicherheitsrelevante Wechselwirkung mit dem Kalender-Code.
- Lieferkette: keine neuen Abhängigkeiten; keine Migration, keine Container-Änderung.
- Hinweis ohne Sicherheitsrelevanz: Ein Konto mit `core.calendar.manage`, aber ohne `core.accounts.read`, das selbst Ziel eines persönlichen Termins ist, sieht diesen in der Liste als `editable` (http.go:159), bekommt beim Öffnen aber 404. Das schlägt sicher fehl, ist nur eine kleine Unstimmigkeit in der Oberfläche.

Urteil: OK
