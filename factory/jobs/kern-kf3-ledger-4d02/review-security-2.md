# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund aus Runde 1 behoben: `forward` nutzt `moduledir.AuthorizeGet` (core/internal/ledgerfwd/ledgerfwd.go:276). HEAD auf Feed und IDs endet in `Authenticate` mit 405 und `Allow: GET`. Das passiert vor `parse`, `Sources`, dem Slot (Zeile 304) und dem Aufruf der Quelle, also ohne Prüfprotokoll-Eintrag. `TestForwardHead` belegt das für Feed, Feed mit Query und IDs: 0 Aufrufe, keine Anfragen an die Quelle, kein Audit-Eintrag. Der Sonderfall für HEAD beim Schreiben des Körpers ist folgerichtig entfernt.
- `moduledir.AuthorizeGet`: kein neuer Weg an der Authentifizierung vorbei. Beide Exporte rufen dasselbe `authorize` auf. Die Reihenfolge bleibt: Rückweg (`oidc.ModuleFrom`, sonst 404), dann Methode (405), dann Client-Secret (`VerifyClient`, 401/500), dann Recht aus dem gespeicherten Manifest (403), dann Query-Parameter (400). Nur die Methodenliste ist anders. Anfragen außerhalb des Rückwegs bekommen weiter 404, bevor die Methode geprüft wird. Ein 405 verrät also nichts über den Endpunkt.
- `Authorize` verhält sich für bestehende Aufrufer wie vorher: weiterhin `GET, HEAD`, gleiche Prüfungen und gleiche Reihenfolge. Aufrufer sind memberdir, roledir, structdir (3x), helperdir und die ledgerfwd-Quellenliste. Die Liste antwortet weiter auf HEAD (Test).
- `TestAuthorizeGet`: GET ok, HEAD/POST 405 mit `Allow: GET`, unbekannter Parameter 400.
- sdk/kern-erreichen.md: Die 405-Zeile beschreibt `Allow: GET` für Feed und IDs richtig.
- conformtest: Die Prüfung, dass `(id, rev)` über alle Seiten eindeutig ist, betrifft nur die Testseite und hat keine Folgen für die Laufzeit des Kerns.
- Lieferkette: keine neuen Abhängigkeiten. Härtung: keine Änderung an Containern oder Packaging.
- Tests: `go test ./core/internal/ledgerfwd/ ./core/internal/moduledir/ ./sdk/vosconform/...` grün.

Urteil: OK
