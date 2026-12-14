# Code-Review Runde 3
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); laut build.md Runde 3 grün (`.cache/check-r3.log`), bisherige Runden ebenfalls grün.

## Befunde
Keine.

Geprüft wurde der Diff 13de450..47fe37d (Commit 47fe37d), der die drei Security- und zwei Code-Befunde aus Runde 2 behebt:

- `core/internal/mcp/mcp.go:281` `clientHost` zeigt jetzt den vollen, nur kleingeschriebenen Host statt auf 64 Zeichen gekürzt; `auditHost` (`mcp.go:293`) kürzt stattdessen von links für das Prüfprotokoll, mit `…`-Präfix. `checkID` im Audit-Paket zählt Runen (`utf8.RuneCountInString`), die Kürzung auf 64 Runen passt also exakt zur Grenze, auch mit dem 3-Byte-Zeichen `…`. Konsistent verwendet: `consent.go:101/251` und die Verbindungsliste nutzen `clientHost` (voll), `consent.go:207` und `oauth.go:507` (Audit `mcp.connect`/`mcp.disconnect`) nutzen `auditHost`.
- `cimd.go:129-176` `checkClientID` lehnt jetzt Hosts über 253 Byte bzw. Labels über 63 Byte ab (`dnsLength`), passend zur Begründung, dass die Zustimmungsseite den Host vollständig zeigen will. `asciiHost` lehnt zusätzlich `0x7F` (DEL) ab.
- `endpoint.go:93-96` `verifyToken` weist Token, die nicht wie ausgegebene aussehen (43 Zeichen base64url), ohne Datenbankzugriff zurück (`wellFormedSecret`, `mcp.go:309`).
- `oauth.go:230-396` `lookupRefresh`/`refreshRow` ersetzen `liveRefresh`: eine einzige Datenbankabfrage pro Token-Anfrage, deren Ergebnis sowohl für die Ratenbegrenzung (`rt.live`) als auch für `refresh` wiederverwendet wird; bei unpassender Form entsteht gar keine Abfrage. Die Kontrollflüsse (invalid_request bei leerem Token, invalid_grant bei unbekanntem/ersetztem/abgelaufenem Token, Trennung der Verbindung bei Wiederverwendung) sind unverändert erhalten; `rt` als `nil`-Zeiger wird in `live()` korrekt zuerst auf `nil` geprüft, bevor Felder gelesen werden.

Die zugehörigen Tests (`TestClientHost`, `TestAuditHost`, `TestLongHostShownInFull`, `TestMalformedTokenNoQuery`) decken die neuen Grenzen tabellen- bzw. ablaufgetrieben ab, prüfen Verhalten (sichtbarer Host auf Zustimmungsseite/Verbindungsliste, gekürztes Audit-Ziel, 400/`invalid_grant` statt 500 bei kaputter Tokentabelle) statt Implementierungsdetails. `host253` ist korrekt als 253-Byte-Host mit Labels ≤ 63 konstruiert (nachgerechnet: Label-Längen 62/62/62/60/3).

Der in Runde 2 unverändert gelassene Punkt „DB-Fehler bei `verifyToken` fällt in den `anon`-Eimer“ bleibt bewusst so (bereits in Runde 2 als gewollt bestätigt) und ist kein neuer Befund.

Keine Verstöße gegen CLAUDE.md (Go-Stdlib, `%w`, englische Bezeichner/Kommentare, deutsche Doku unter `docs/`) gefunden; keine neuen Abhängigkeiten in dieser Runde.

Urteil: OK
