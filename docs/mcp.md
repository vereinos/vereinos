# MCP-Gateway

Der Kern ist ein **MCP-Server** ([Model Context Protocol](https://modelcontextprotocol.io/specification/2026-07-28)). Eine KI-Anwendung (Claude, ChatGPT, eine IDE) verbindet sich per OAuth mit dem Konto einer Person, die Person stimmt einmal zu, und die Anwendung kann danach wenige **lesende Werkzeuge** des Kerns aufrufen – mit den Rechten des Kontos, nie mit mehr. Jeder Aufruf wird live gegen die Rechte geprüft, landet im Prüfprotokoll und lässt sich jederzeit widerrufen.

Stand: Teil 29a. Werkzeuge der Module (`provides.tools`) folgen mit 29b, weitere Kern-Werkzeuge mit 29c.

## Einrichtung im Client

1. Die Administration legt eine Rolle mit dem Recht `core.mcp.use` („KI-Anwendungen verbinden“) an und vergibt sie. **Ab Werk hat es niemand, auch die Rolle `admin` nicht** (siehe [Rollen](rollen.md)): Das Recht gehört zu den *expliziten* Rechten, die nur eine Rolle gibt, die sie ausdrücklich enthält.
2. Die Person fügt in ihrer KI-Anwendung einen MCP-Server hinzu („Connector“, „Integration“) mit der Adresse `<public_url>/mcp`, z. B. `https://verein.example/mcp`.
3. Die Anwendung findet über die Metadaten den Autorisierungsserver und schickt die Person zur Anmeldung beim Kern. Danach zeigt die Seite **`/verbinden`** Name und **Adresse (Host)** der Anwendung, die Rücksprungadresse, die Werkzeuge und den Hinweis auf Drittländer. „Erlauben“ braucht eine frisch bestätigte Sitzung (Passkey oder Code).
4. Unter **Konto → Sicherheit → Verbundene KI-Anwendungen** sieht die Person ihre Verbindungen und trennt sie mit „Trennen“.

Die Kurzfassung für Mitglieder steht in der eingebauten Hilfe ([`/hilfe/ki-anwendungen`](hilfe/de/ki-anwendungen.md)).

Voraussetzung ist eine öffentlich per HTTPS erreichbare `public_url`: Die Anwendung bzw. ihr Anbieter ruft `/mcp` und die OAuth-Endpunkte selbst auf. Hinter einem Proxy muss `/mcp`, `/mcp/oauth/…` und `/.well-known/…` durchgereicht werden.

## Werkzeuge

| Werkzeug | Liefert | Recht neben `core.mcp.use` |
| --- | --- | --- |
| `club_info` | Name des Vereins, Version des Kerns | – |
| `whoami` | eigener Anzeigename, eigene Kern-Rechte | – |
| `member_statistics` | Zahl der Mitglieder je Status (`active`, `left`, `total`), keine Namen | `core.members.read` |

Alle tragen `readOnlyHint: true`. `tools/list` zeigt nur die Werkzeuge, die das Konto gerade darf. Ein Aufruf eines bekannten Werkzeugs ohne Recht ergibt ein Fehlerergebnis ohne Daten (Prüfprotokoll `denied`); jeder Handler prüft Konto, `core.mcp.use` und sein Recht beim Aufruf erneut.

## Ablauf und Endpunkte

| Pfad | Zweck |
| --- | --- |
| `POST /mcp` | MCP über Streamable HTTP, zustandslos: kein `Mcp-Session-Id`, kein SSE, Antworten `application/json`; `GET`/`DELETE` 405 |
| `GET /.well-known/oauth-protected-resource/mcp` | Protected Resource Metadata (RFC 9728): `resource=<public_url>/mcp`, Autorisierungsserver, `scopes_supported=["mcp"]` |
| `GET /.well-known/oauth-authorization-server/mcp/oauth` | Metadaten des Autorisierungsservers (RFC 8414), Issuer `<public_url>/mcp/oauth`, mit `client_id_metadata_document_supported` und `authorization_response_iss_parameter_supported` |
| `GET /mcp/oauth/authorize` | Code-Flow mit PKCE S256 und Pflichtparameter `resource` (RFC 8707); ohne Sitzung weiter zu `/anmelden`, ohne Zustimmung zu `/verbinden` |
| `POST /mcp/oauth/token` | `authorization_code` und `refresh_token`, nur öffentliche Clients (`token_endpoint_auth_method=none`) |
| `POST /mcp/oauth/revoke` | Widerruf (RFC 7009): ein Token beendet die ganze Verbindung |
| `GET /api/v1/mcp/requests/{id}`, `POST …/approve`, `POST …/deny` | Zustimmungsseite; `approve` braucht `core.mcp.use` (sonst 403 `insufficient_scope`) und eine frische Sitzung (403 `reauth_required`) |
| `GET /api/v1/me/mcp/connections`, `DELETE …/{id}` | eigene Verbindungen; Trennen braucht kein Recht |

Jede Antwort mit Code oder Fehler an die Anwendung trägt `iss` (RFC 9207).

**Clients nur über CIMD.** Die `client_id` ist die HTTPS-Adresse eines *Client ID Metadata Document*. Der Kern lädt es selbst: nur `https` auf Port 443, keine Weiterleitungen, kein Proxy, höchstens 5 KiB, 5 s Zeitlimit, zwischengespeichert bis 24 h. Der Dialer prüft **nach der Namensauflösung** jede Zieladresse und verbindet nie zu Loopback-, privaten, Link-local- oder anderen nicht öffentlichen Adressen (SSRF-Schutz, auch gegen DNS-Rebinding). Der Host der `client_id` muss ASCII sein: Die Zustimmungsseite zeigt ihn als Beleg, wer fragt, und ein Unicode-Host könnte einen anderen nachahmen (IDN-Homograph, kyrillisches „а“ statt lateinischem „a“). Internationalisierte Domains gehen in Punycode (`xn--…`). Der Host darf höchstens 253 Byte lang sein, jedes Label höchstens 63 (DNS-Grenzen). Zustimmungsseite und Verbindungsliste zeigen ihn kleingeschrieben und **vollständig**: Gekürzt könnte ein langer Host wie `claude.ai.<langes Label>.angreifer.example` die eigentliche Domain an seinem Ende verbergen. Nur im Prüfprotokoll (Ziel-ID höchstens 64 Zeichen) wird ein längerer Host von vorn gekürzt (`…` am Anfang), sodass die Domain erhalten bleibt. Im Dokument muss `client_id` genau der Adresse entsprechen; `redirect_uris` werden exakt verglichen und wie bei Modulen geprüft (`http` nur für localhost). Dynamic Client Registration und vorregistrierte Clients gibt es nicht.

**Token.** Zugriffstoken (10 min) und Refresh-Token sind undurchsichtige Zufallswerte, gespeichert nur als SHA-256, gebunden an Konto, Client und die Ressource `…/mcp`. Ein Refresh-Token gilt **30 Tage ab der letzten Nutzung** und wird bei jeder Nutzung ersetzt; wird ein ersetzter noch einmal vorgelegt, widerruft der Kern die ganze Verbindung. `/mcp` nimmt weder Sitzungs-Cookies noch Sitzungs-Token der CLI noch Token des Modul-OIDC an. Ein Token, das nicht die Form der ausgegebenen hat (43 Zeichen base64url), gilt ohne Datenbankabfrage als ungültig.

**Middleware vor dem SDK** an `/mcp`: `Origin` muss fehlen oder `public_url` sein (sonst 403) → Bearer-Token prüfen. Anfragen **ohne gültiges Token** sind je Client-Adresse (60/min, Burst 20, IPv6 je /64) und insgesamt (300/min) begrenzt und enden mit 401 (mit `resource_metadata` und `scope="mcp"`). Anfragen **mit gültigem Token** zählen nie in diese Eimer, eine Flut ohne Token sperrt verbundene Anwendungen also nicht aus: Ratenbegrenzung je Konto (30/min, Burst 10) und insgesamt (300/min), darüber 429 mit `Retry-After` → Konto aktiv (sonst 401) und `core.mcp.use` (sonst 403 mit `WWW-Authenticate: Bearer error="insufficient_scope", scope="mcp"`) → Zeitlimit 10 s → SDK. Rumpf über 64 KiB ergibt 413. Ein Datenbankfehler bei der Token-Prüfung steht im Log, die Antwort (500) nennt nur `server_error`. Authorize-, Token- und Widerrufs-Endpunkt sind je Client-Adresse (10/min) und insgesamt (60/min) begrenzt wie die Anmeldung. Ausnahme: Ein Refresh mit einem gültigen, noch nicht ersetzten Refresh-Token zählt je Verbindung (10/min, Burst 5), damit eine Flut von anderen Adressen die Verlängerung bestehender Verbindungen nicht blockiert.

**Prüfprotokoll:** `mcp.connect` (Ausgang `ok`/`denied`), `mcp.disconnect` (Grund `user`, `revoked`, `refresh_reuse`), `mcp.tool_call` (Ausgang `ok`/`denied`/`error`), nie Argumente oder Ergebnisse (siehe [Prüfprotokoll](datenschutz/pruefprotokoll.md)). Datenschutz: [MCP-Gateway](datenschutz/mcp.md).

## Technik

- Paket `core/internal/mcp`, Tabellen `mcp_clients`, `mcp_requests`, `mcp_codes`, `mcp_grants` (Verbindungen) und `mcp_tokens` (Migration `0037_mcp.sql`). Konto-Spalten mit `ON DELETE CASCADE`; die tägliche Bereinigung löscht abgelaufene Codes, Anfragen, Token, Zwischenspeicher und Verbindungen ohne gültigen Refresh-Token. Module sehen von MCP nichts, auch nicht über den Rückkanal.
- Der Autorisierungsserver ist getrennt vom [Modul-OIDC](module-anmeldung.md) (dort sind Clients Module mit Geheimnis); PKCE-, Secret- und Hash-Helfer teilen sich beide Pakete.
- `server.WithAPI` lässt `/mcp` zu; die Oberfläche fällt für `/mcp` und `/mcp/…` nie auf die SPA zurück.

## Abhängigkeit (CRA)

Protokoll und Transport kommen aus dem **offiziellen MCP Go SDK** `github.com/modelcontextprotocol/go-sdk` **v1.8.0** (Apache-2.0, ältere Teile MIT; verträglich mit EUPL-1.2), statt JSON-RPC, Versionsaushandlung und Streamable HTTP selbst nachzubauen. Genutzt werden die Pakete `mcp` (Server, Transport, Werkzeug-Schemas), `auth` (`RequireBearerToken`, `ProtectedResourceMetadataHandler`) und die Metadaten-Typen aus `oauthex`; die Client-, DCR- und Token-Exchange-Teile nicht. Der Client des SDK steckt nur in Tests.

Neu kompiliert werden damit:

| Modul | Version | Lizenz |
| --- | --- | --- |
| `github.com/modelcontextprotocol/go-sdk` | v1.8.0 | Apache-2.0 / MIT |
| `github.com/google/jsonschema-go` | v0.4.3 | MIT |
| `github.com/segmentio/encoding` | v0.5.4 | MIT |
| `github.com/segmentio/asm` | v1.1.3 | MIT |
| `github.com/yosida95/uritemplate/v3` | v3.0.2 | BSD-3-Clause |
| `golang.org/x/oauth2` | v0.35.0 | BSD-3-Clause |
| `golang.org/x/sync` | v0.24.0 | BSD-3-Clause |
| `golang.org/x/time` | v0.15.0 | BSD-3-Clause |

Nur im Modulgraph (nicht kompiliert) kommen `cloud.google.com/go/compute/metadata` v0.3.0 (aus dem `go.mod` von `x/oauth2`) und `github.com/google/go-cmp` v0.7.0 statt v0.5.9 (Tests des SDK) hinzu. Die Lizenztexte stehen in `LICENSE-3RD-PARTY` des Pakets (erzeugt von `packaging/notices`, dessen Test das SDK und `x/oauth2` ausdrücklich erwartet), die Module in der SBOM (`packaging/sbom`). Das SDK ist auf v1.8.0 festgelegt; ein Update nur bewusst und mit Blick auf die Änderungen in `go.sum`.
