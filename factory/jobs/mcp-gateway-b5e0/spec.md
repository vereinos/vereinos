# MCP-Gateway Teil 29a: Kern als MCP-Server mit OAuth und lesenden Kern-Werkzeugen

## Ziel
Mitglieder und Vorstände wollen ihren Verein aus einem KI-Client (Claude, ChatGPT, IDE) heraus abfragen, ohne Zugangsdaten herauszugeben oder Daten zu kopieren. Danach verbindet sich ein MCP-Client per OAuth mit dem eigenen Konto, die Person stimmt einmal zu, und der Client kann wenige lesende Kern-Werkzeuge aufrufen. Jeder Aufruf wird live gegen die Rechte geprüft, landet im Prüfprotokoll und lässt sich jederzeit widerrufen.

## Umfang
Maßgeblich ist die MCP-Spezifikation **2026-07-28**. Entscheidungen vom 2026-11-10: Client-Registrierung **nur über CIMD** (kein DCR, keine vorregistrierten Clients); **offizielles MCP go-SDK** für Protokoll und Transport; `core.mcp.use` ab Werk bei niemandem; Refresh-Token 30 Tage gleitend.
- **Abhängigkeit `github.com/modelcontextprotocol/go-sdk` v1.8.0** (neueste stabile Version, unterstützt 2026-07-28; Lizenz Apache-2.0/MIT, mit EUPL-1.2 verträglich). Neu kompiliert werden nur: go-sdk, `google/jsonschema-go`, `segmentio/encoding` und `segmentio/asm` (MIT, JSON-Backend des SDK), `yosida95/uritemplate/v3` (BSD-3), `golang.org/x/oauth2`, `x/sync`, `x/time`. Im Modulgraph kommt `x/tools` hinzu (nicht kompiliert). Begründung, Lizenzen und diese Liste stehen in der Commit-Nachricht und in `docs/mcp.md` (CRA).
- **Was das SDK übernimmt** (Paket `mcp`, `auth`, `oauthex`): JSON-RPC, `initialize`, `ping`, `tools/list`, `tools/call`, Versionsaushandlung, Prüfung von `Mcp-Method` gegen den Rumpf, Ablehnung von Batches ab 2025-06-18, Werkzeug-Registrierung mit JSON-Schema, Streamable-HTTP-Transport, PRM-Handler (`auth.ProtectedResourceMetadataHandler`) und Bearer-Middleware (`auth.RequireBearerToken` mit eigenem `TokenVerifier`).
- **Konfiguration des SDK** in `core/internal/mcp`: `mcp.NewStreamableHTTPHandler(getServer, &StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: 64<<10, DisableLocalhostProtection: true, Logger: nil})`. Damit gibt es kein `Mcp-Session-Id`, kein SSE, `GET`/`DELETE` ergeben 405, ein zu großer Rumpf 413. `ServerOptions.SupportedProtocolVersions` = 2026-07-28, 2025-11-25, 2025-06-18. Der eingebaute Localhost-Schutz ist aus, weil der Kern hinter TLS oder einem Proxy mit fremdem `Host` läuft. Stattdessen prüft der Kern selbst den `Origin` gegen `public_url` (403). `getServer` baut je Anfrage einen `mcp.Server` nur mit den Werkzeugen, die das Konto gerade darf. Logs des SDK sind aus (personenbezogene Daten).
- **Was der Kern selbst macht** (neues Paket `core/internal/mcp`, ohne `oauthex`-Client- und DCR-Teile):
  - **Middleware-Kette vor dem SDK** an `/mcp`: Ratenbegrenzung → `Origin`-Prüfung → `RequireBearerToken` (Scope `mcp`, `ResourceMetadataURL`) → Kontosperre und `core.mcp.use` (sonst 403 mit `WWW-Authenticate: Bearer error="insufficient_scope", scope="mcp"`) → Zeitlimit 10 s per `context.WithTimeout`.
  - **Protected Resource Metadata (RFC 9728)** unter `/.well-known/oauth-protected-resource/mcp` mit `resource=<public_url>/mcp`, Autorisierungsserver und `scopes_supported=["mcp"]`.
  - **Autorisierungsserver** mit eigenem Issuer `<public_url>/mcp/oauth`, getrennt vom Modul-OIDC in `core/internal/oidc` (dort sind die Clients Module mit Geheimnis). Metadaten (RFC 8414) unter `/.well-known/oauth-authorization-server/mcp/oauth` mit `authorization_response_iss_parameter_supported=true` und `client_id_metadata_document_supported=true`. `GET /mcp/oauth/authorize` (Code-Flow, PKCE S256, Pflichtparameter `resource`), `POST /mcp/oauth/token` (`authorization_code`, `refresh_token`; `token_endpoint_auth_method=none`), `POST /mcp/oauth/revoke` (RFC 7009), `iss` in jeder Antwort (RFC 9207). Die Sitzung erkennt der Kern über `access.Identifier`; PKCE-, Secret- und Hash-Helfer aus `oidc` werden exportiert und gemeinsam genutzt. Die Metadaten-Typen aus `oauthex` dürfen genutzt werden.
  - **CIMD-Abruf** (`client_id` ist eine HTTPS-URL): nur `https`, Port 443, keine Weiterleitungen; kein Verbindungsaufbau zu Loopback-, privaten oder Link-local-Adressen (Prüfung im `net.Dialer.Control` nach der Namensauflösung); Zeitlimit 5 s, höchstens 5 KiB, Zwischenspeicher bis 24 h. `client_id` im Dokument muss genau der URL entsprechen; `redirect_uris` werden exakt verglichen und mit `oidc.CheckRedirectURI` geprüft (http nur für localhost).
  - **Token**: Zugriffstoken (10 min) und Refresh-Token sind undurchsichtig, nur als SHA-256 gespeichert, gebunden an ein Konto, einen Client und die Ressource `…/mcp` (Audience-Prüfung im `TokenVerifier`, der `TokenInfo.UserID` und `Expiration` setzt). Refresh-Token gelten **30 Tage ab letzter Nutzung** und werden bei jeder Nutzung ersetzt; die Wiederverwendung eines alten widerruft die ganze Verbindung. Andere Token (Modul-OIDC, Sitzungs-Cookie) akzeptiert `/mcp` nicht.
  - **Zustimmung**: Ohne gültige Zustimmung für (Konto, client_id, scope) leitet `authorize` auf `/verbinden?anfrage=<id>` weiter (Anfrage serverseitig, 10 min). `GET /api/v1/mcp/requests/{id}` liefert Name und Host des Clients, Redirect-Adresse und Werkzeuge; `POST …/{id}/approve|deny` antwortet mit der Redirect-URL. Zustimmen braucht `core.mcp.use` und `Principal.Fresh` (wie beim Terminal).
  - **Verbindungen**: `GET /api/v1/me/mcp/connections` (Client-Name, Host, verbunden seit, zuletzt genutzt), `DELETE /api/v1/me/mcp/connections/{id}` trennt und widerruft alle Token.
  - **Ratenbegrenzung** als Token-Bucket wie in `auth/ratelimit.go`: `/mcp` 30/min je Konto (Burst 10) und 300/min insgesamt, darüber 429 mit `Retry-After`; Token- und Authorize-Endpunkt je Adresse wie bei der Anmeldung.
  - **Prüfprotokoll**: `mcp.connect`, `mcp.disconnect`, `mcp.tool_call` (in den Werkzeug-Handlern).
- **Recht `core.mcp.use`** in `access.CoreRights`, **nicht** in `AdminRights`: ab Werk hat es niemand, der Admin vergibt es über eine Rolle.
- **Werkzeuge** (`readOnlyHint: true`, Beschreibungen englisch, Eingabe/Ausgabe als Go-Typen mit SDK-Schema): `club_info` (Vereinsname, Kern-Version), `whoami` (eigener Anzeigename, eigene Rechte), `member_statistics` (Anzahl Mitglieder je Status, nur Zahlen, zusätzlich `core.members.read`). Jeder Handler prüft sein Recht beim Aufruf erneut.
- **Migration `0037_mcp.sql`** (reserviert): `mcp_clients` (CIMD-Zwischenspeicher), `mcp_requests`, `mcp_codes`, `mcp_grants` (= Verbindung), `mcp_tokens`; Konto-Spalten mit `REFERENCES accounts ON DELETE CASCADE`. Das tägliche Aufräumen löscht abgelaufene Codes, Anfragen, Token und Verbindungen ohne gültigen Refresh-Token.
- **Verdrahtung**: `server.go` lässt `/mcp` und die beiden `.well-known`-Pfade zu; `webui.reserved` bekommt `/mcp`; `web/app/src/pages/sign-in.tsx` folgt zusätzlich `/mcp/oauth/authorize?`.
- **Oberfläche** (`web/app`): Seite `/verbinden`, Abschnitt „Verbundene KI-Anwendungen“ in `security.tsx`.
- **Doku**: `docs/mcp.md` (Einrichtung im Client, Abhängigkeiten), `docs/datenschutz/mcp.md`, Ist-Stand in `docs/architektur.md` Abschnitt 6, `records.Core`-Eintrag `mcp_connections`.

## Nicht im Umfang
Werkzeuge der Module (`provides.tools`), schreibende Werkzeuge, Werkzeuge mit Daten anderer Personen, Ressourcen und Prompts, SSE/Streaming, `EventStore`, MRTR, Dynamic Client Registration, vorregistrierte Clients, MCP-Client-Seite des SDK, Admin-Übersicht aller Verbindungen, CLI-Befehle, Anbindung an das KI-Gateway (`core/internal/ai`).

## Akzeptanzkriterien
1. `POST /mcp` ohne Token ergibt 401 mit `resource_metadata` und `scope="mcp"`. PRM und AS-Metadaten haben die genannten Felder (Test).
2. Kompletter Ablauf im Test: CIMD von einem httptest-TLS-Server, authorize, Weiterleitung auf `/anmelden`, Zustimmung, Code, Token mit PKCE und `resource`, dann mit dem SDK-Client (`mcp.NewClient` + `StreamableClientTransport`, nur im Test) `tools/list` und `tools/call club_info`.
3. CIMD wird abgelehnt bei `http`, Weiterleitung, privater oder Loopback-Adresse, mehr als 5 KiB, abweichender `client_id` und nicht exakt passender `redirect_uri` (tabellengetrieben).
4. Token mit falscher `resource`, abgelaufenes oder widerrufenes Token, Modul-OIDC-Token und Sitzungs-Cookie ergeben an `/mcp` jeweils 401.
5. Ohne `core.mcp.use` lehnen `approve` und `/mcp` mit 403 `insufficient_scope` ab. Ohne `core.members.read` fehlt `member_statistics` in `tools/list`, und `tools/call member_statistics` ergibt ein Fehlerergebnis ohne Daten (Prüfprotokoll `denied`). Ein entzogenes Recht wirkt beim nächsten Aufruf.
6. `approve` ohne frische Sitzung ergibt 403 `reauth_required`. `deny` leitet mit `error=access_denied` und `iss` zurück.
7. Refresh rotiert; die Wiederverwendung eines alten Refresh-Tokens widerruft die Verbindung. Ein 31 Tage unbenutzter Refresh-Token ist ungültig (Test mit Uhr).
8. `DELETE /api/v1/me/mcp/connections/{id}` und `POST /mcp/oauth/revoke` machen alle Token der Verbindung ungültig. Nach dem Löschen eines Kontos sind dessen Zeilen weg (Cascade-Test).
9. Prüfprotokoll: `mcp.connect`, `mcp.disconnect`, `mcp.tool_call` mit Ziel Werkzeug bzw. Client und nur dem Ausgang (`ok`/`denied`/`error`) als Detail, keine Argumente oder Ergebnisse (Test).
10. 31. Aufruf in einer Minute ergibt 429, Rumpf über 64 KiB 413, fremder `Origin` 403, `GET /mcp` 405. `initialize` mit 2025-11-25 ergibt eine gültige Antwort ohne `Mcp-Session-Id`; Antworten sind `application/json`.
11. Der Unterschied von `go list -m all` gegenüber `main` umfasst nur die oben genannten Module; die Ausgabe steht in der Commit-Nachricht. `webui`-Test: `/mcp` und `/mcp/…` fallen nicht auf die SPA zurück. `./scripts/check` grün, `./scripts/browsercheck --core` für `/verbinden` und `security` sauber.

## Sicherheit & Datenschutz
- **Rechte**: `core.mcp.use` als Schalter (ab Werk aus), dazu das Recht des Werkzeugs, live bei jedem Aufruf. Der Client hat nie mehr Rechte als das Konto. Kontosperre beendet sofort Token und Aufrufe.
- **Token**: nur gehasht gespeichert, nie in Logs, nie an Module. SDK-Logger ist aus.
- **CIMD**: SSRF-Schutz wie oben. Die Zustimmungsseite zeigt den Host der `client_id`, nicht nur den selbst gemeldeten Namen.
- **Lieferkette (CRA)**: SDK auf v1.8.0 festgelegt, Updates nur bewusst mit Blick auf `go.sum`-Änderungen.
- **Personenbezogene Daten**: Die Werkzeuge geben nur eigene Daten oder Zahlen heraus, deshalb keine Pseudonymisierung. Die Zustimmungsseite weist darauf hin, dass Antworten an den KI-Client und dessen Anbieter gehen, möglicherweise in einem Drittland, ohne Vertrag mit dem Verein.
- **Verarbeitungsverzeichnis/Auskunft**: Eintrag `mcp_connections` (Konto, Client-URL und -Name, Zeitpunkte, Aufrufzähler), Empfänger `third_party` ohne Übermittlungseintrag (Person wählt den Client selbst, wie beim Kalender-Abo). Die Auskunft zeigt die Verbindungen.
- **Löschfrist**: Verbindungen beim Trennen, sonst 30 Tage nach letzter Nutzung. Prüfprotokoll nach dessen Frist.
- **Modulgrenzen**: Module sehen von MCP nichts; die Tabellen gehören nur dem Paket `mcp`.

## Bedienung
- **`/verbinden`** ist eine Entscheidungsseite, kein Assistent, deshalb ohne „Später“/„Jetzt nicht“: Client-Name, Host, Werkzeuge mit i18n-Beschreibung, Drittland-Hinweis, Buttons „Erlauben“ und „Ablehnen“; ohne Recht eine verständliche Meldung statt der Buttons.
- **„Verbundene KI-Anwendungen“** in `security.tsx`: Liste mit „Trennen“ und Bestätigung; leer ein kurzer Hinweis mit Link zu `docs/mcp.md`.
- Texte de und en über i18n, Material-3-Tokens, 360 px.

## Vorbild
- Stockkarte: MCP mit OAuth, Zustimmungsseite und Widerruf.
- Muster der Spezifikation (PRM → AS-Metadaten → CIMD → PKCE + `resource`) unverändert; Transport und Protokoll aus dem offiziellen SDK statt eigener Umsetzung.

## Später
- **29b**: `provides.tools` im Manifest, Weiterleitung an Module per `modcall` mit Aufruf-Token und Circuit-Breaker.
- **29c**: weitere Kern-Werkzeuge (eigene Termine, eigenes Postfach); Werkzeuge mit Daten anderer Personen erst nach eigener Datenschutz-Entscheidung.
- Admin-Übersicht aller Verbindungen, `vos-core mcp …`, Ressourcen und Prompts.
