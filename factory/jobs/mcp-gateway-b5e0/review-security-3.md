# Security-Review Runde 3

## Befunde

Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 2 (gekürzter Host) ist behoben. `clientHost` (mcp.go:285) liefert den vollen geprüften Host in Kleinschreibung. Er erscheint auf `/verbinden` (consent.go:101, connect.tsx:133 mit `break-all`) und in der Verbindungsliste (consent.go:251, mcp-connections.tsx:106 mit `break-all`, auch im Dialog zum Trennen). Die Oberfläche kürzt nirgends. `TestLongHostShownInFull` prüft beides Ende zu Ende mit `claude.ai.<langes Label>.attacker.example`.
- DNS-Grenzen: `dnsLength` (cimd.go) lehnt Hosts über 253 Byte und Labels über 63 Byte ab. Die Prüfung läuft in `checkClientID` vor jedem Abruf (cimd.go:270) und vor jeder Anzeige. Damit hat der angezeigte Host eine feste Obergrenze. `asciiHost` lehnt jetzt auch 0x7F ab. Tests decken 63/64-Label, 253/254 Byte, DEL und Steuerzeichen ab.
- Kürzung im Prüfprotokoll: `auditHost` schneidet von links ab und setzt „…“ plus die letzten 63 Byte des reinen ASCII-Hosts. Das ergibt 64 Zeichen. `audit.checkID` zählt Runen (`utf8.RuneCountInString(s) > 64`), der Eintrag wird also nicht abgewiesen, und Verbinden oder Trennen scheitert nicht am Protokoll. Die registrierbare Domain am Ende bleibt erhalten (Test `TestAuditHost`, Audit-Ziel endet auf `.attacker.example`).
- Befund 2 aus Runde 2 ist behoben. `wellFormedSecret` verlangt genau 43 Zeichen base64url, passend zu `oidc.NewSecret` (32 Byte). `verifyToken` gibt bei falscher Form `ErrInvalidToken` ohne Hash und ohne DB-Abfrage zurück. Damit landet die Anfrage wie bisher im Eimer ohne Token. `lookupRefresh` fragt nur bei richtiger Form ab und gibt sonst `sql.ErrNoRows` zurück. Daraus folgt der Eimer je Adresse und dann `invalid_grant`. `TestMalformedTokenNoQuery` belegt das bei gelöschter Token-Tabelle (kein 500).
- Zusammengelegte Refresh-Abfrage: Das Ergebnis aus `lookupRefresh` steuert jetzt sowohl die Ratenbegrenzung (`live`: nicht ersetzt, nicht abgelaufen, kein Fehler) als auch `refresh`. Zwischen Abfrage und Ausgabe kann eine parallele Rotation liegen. `issue` markiert das alte Token aber weiter nur mit `UPDATE … WHERE token_hash = ? AND replaced_at IS NULL` und verlangt `RowsAffected == 1` (oauth.go:413-418). Eine doppelte Einlösung ist also nicht möglich. Die Prüfung von `client_id`, Ablauf, `resource`, aktivem Konto und die Erkennung der Wiederverwendung mit Widerruf sind unverändert. Fehlt `refresh_token`, bleibt `rt` nil und die Antwort ist `invalid_request`. Ein DB-Fehler führt zur Grenze je Adresse und dann zu `server_error` ohne Interna.
- Test-Hilfe `env.useHost` mit `InsecureSkipVerify` und umgeleitetem `DialContext` steht nur in `helpers_test.go` und wird nicht in den Kern gebaut. Außerhalb von `_test.go` gibt es im MCP-Paket weder `InsecureSkipVerify` noch einen anderen Weg, `s.fetch` zu setzen. Gesetzt wird es nur in `New` über `newFetcher()` (mcp.go:198). Der Treffer in `core/internal/terminal/session.go` gehört nicht zu diesem Diff.
- `./scripts/go-run go test ./core/internal/mcp/` ist grün.

Urteil: OK
