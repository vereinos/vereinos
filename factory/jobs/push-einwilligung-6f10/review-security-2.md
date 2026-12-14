# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund aus Runde 1 (`last_seen_at` bei Renew) ist behoben: `core/internal/push/subscriptions.go:288-291` setzt `last_seen_at = CASE WHEN consent_version >= ? THEN ? ELSE last_seen_at END` und übergibt `ConsentVersion` als Parameter (keine Injection, `col` bleibt eine Konstante). Ein Gerät mit veralteter Fassung bleibt für die Bereinigung `DELETE … WHERE last_seen_at < ?` (Zeile 433) sichtbar und wird nach `DeviceRetention` gelöscht, auch wenn der Browser das Abo regelmäßig erneuert. `>=` schreibt auch bei einer höheren gespeicherten Fassung fort. Das ist unkritisch, weil Versand und Einreihen weiterhin nur `= ConsentVersion` zulassen.
- Confirm (PUT) bricht wie bisher vor dem UPDATE mit 409 ab. Der neue CASE-Zweig betrifft also nur Renew.
- `TestRenewKeepsConsent` prüft beide Fälle: Bei Fassung 0 bleibt der alte Zeitpunkt, bei aktueller Fassung kommt der neue. `go test ./core/internal/push/` ist grün.
- `Devices`: Der Spaltenalias `AS consent_current` ändert nichts an der Abfrage. Sie bleibt parametrisiert und auf `account_id` beschränkt.
- `sender.go`: Nur der Kommentar wurde umgebrochen, am Verhalten ändert sich nichts.
- Oberfläche (`PushRenew`, Titel `renewTitle`, Zusatz `consentElsewhere`): Es kommen keine neuen Serveraufrufe oder Rechte dazu, die Texte laufen über i18n und React escaped sie. Die Snackbar zeigt nur feste Übersetzungen, keine Daten vom Server oder von Personen. „Jetzt nicht“ geht weiter über den Pfad aus Runde 1 (Gerät beim Kern löschen, Browser-Abo kündigen). Ob das Gerät fremd ist (`d.id !== mine`), wirkt sich nur auf die Anzeige aus. Die Sperre liegt im Kern.
- E2E-Probe und Doku: keine sicherheitsrelevanten Änderungen.
- DSGVO: keine neuen Datenarten, keine personenbezogenen Daten in Logs.
- Lieferkette: keine neuen Abhängigkeiten.

Urteil: OK
