# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Zugriff: `status` wird weiter nur über `self` (Identify plus `Directory.OfAccount`) oder `member(false, …)` (Authorize mit `core.privacy.manage`) erreicht. Ohne Sitzung kommt 401, ohne Recht 403, beides vor `status`. `200 null` entsteht erst danach (`core/internal/dataexport/http.go:151`).
- IDOR und Enumeration: `Manager.Get` gibt `ErrNotFound` nur für einen fehlenden Auftrag unter `jobKey(requester, p)` zurück (`export.go:437-439`). Ein fremder Auftrag bleibt unsichtbar (`200 null` wie zuvor `404`), das ist im Test abgedeckt. Ein unbekanntes Mitglied bleibt `404` aus `member()`, nur mit Recht erreichbar, Test neu (`http_test.go`). Es gibt keinen neuen Orakel-Kanal.
- `Cache-Control: no-store` gilt weiter für `null` (gesetzt in `ServeHTTP`, im Test `wantNull` geprüft).
- `DELETE`, `download` und `download/check` sind unverändert: `fail` → `404`.
- Oberfläche: `apiGetOrNull` lässt `null` nur durch, wenn tatsächlich JSON-`null` geparst wurde. Antworten ohne JSON ergeben weiter `invalid_response`. `apiCall` ist unverändert, deshalb gibt es bei anderen Aufrufern keinen ungeprüften `null`-Cast. Zeitlimit (`TIMEOUT_MS`) und Abbruch-Signal bleiben erhalten.
- Eingaben, Injection: keine neuen Eingaben oder Pfade. `r.PathValue("id")` geht wie bisher nur an `Directory.OfMember`.
- Geheimnisse und Logs: keine neuen Logs, Schlüssel oder Zufallsquellen.
- DSGVO: Es werden keine neuen Daten verarbeitet. Der E2E-Ablauf `verarbeitungsverzeichnis.spec.ts` liest nur die Testdaten des Setups, druckt nicht und lädt nichts herunter.
- Browserprüfung: Die `allow.ts`-Liste ist jetzt leer. Damit nimmt die Prüfung weniger aus, die Härtung wird also stärker.
- Lieferkette: keine neuen Abhängigkeiten (`go.mod`, `package.json` und Lockfile unverändert).
- Härtung: Fehlerantworten und Container unverändert.

Urteil: OK
