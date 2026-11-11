# MCP-Gateway

Der Kern ist ein **MCP-Server** ([Model Context Protocol](https://modelcontextprotocol.io/specification/2026-07-28)). Eine KI-Anwendung (Claude, ChatGPT, eine IDE) verbindet sich per OAuth mit dem Konto einer Person, die Person stimmt einmal zu, und die Anwendung kann danach **lesende Werkzeuge** des Kerns und der aktiven Module aufrufen – mit den Rechten des Kontos, nie mit mehr. Jeder Aufruf wird live gegen die Rechte geprüft, landet im Prüfprotokoll und lässt sich jederzeit widerrufen.

Stand: Teil 29c – Kern-Werkzeuge (29a, eigene Termine und Ungelesenes mit 29c), lesende Werkzeuge der Module (`provides.tools`, 29b) und die Werkzeuge der Imkerei (29b-ii, `hive_summary`).

## Einrichtung im Client

1. Die Administration legt eine Rolle mit dem Recht `core.mcp.use` („KI-Anwendungen verbinden“) an und vergibt sie. **Ab Werk hat es niemand, auch die Rolle `admin` nicht** (siehe [Rollen](rollen.md)): Das Recht gehört zu den *expliziten* Rechten, die nur eine Rolle gibt, die sie ausdrücklich enthält.
2. Die Person fügt in ihrer KI-Anwendung einen MCP-Server hinzu („Connector“, „Integration“) mit der Adresse `<public_url>/mcp`, z. B. `https://verein.example/mcp`.
3. Die Anwendung findet über die Metadaten den Autorisierungsserver und schickt die Person zur Anmeldung beim Kern. Danach zeigt die Seite **`/verbinden`** Name und **Adresse (Host)** der Anwendung, die Rücksprungadresse, die Werkzeuge des Kerns und – nach Modul gruppiert – die der Module (mit Hinweis bei personenbezogenen Ergebnissen) sowie den Hinweis auf Drittländer. „Erlauben“ braucht eine frisch bestätigte Sitzung (Passkey oder Code).
4. Unter **Konto → Sicherheit → Verbundene KI-Anwendungen** sieht die Person ihre Verbindungen und trennt sie mit „Trennen“.

Die Kurzfassung für Mitglieder steht in der eingebauten Hilfe ([`/hilfe/ki-anwendungen`](hilfe/de/ki-anwendungen.md)).

Voraussetzung ist eine öffentlich per HTTPS erreichbare `public_url`: Die Anwendung bzw. ihr Anbieter ruft `/mcp` und die OAuth-Endpunkte selbst auf. Hinter einem Proxy muss `/mcp`, `/mcp/oauth/…` und `/.well-known/…` durchgereicht werden.

## Werkzeuge

| Werkzeug | Liefert | Recht neben `core.mcp.use` | personenbezogen |
| --- | --- | --- | --- |
| `club_info` | Name des Vereins, Version des Kerns | – | nein |
| `whoami` | eigener Anzeigename, eigene Kern-Rechte | – | nein (nur das eigene Konto) |
| `member_statistics` | Zahl der Mitglieder je Status (`active`, `left`, `total`), keine Namen | `core.members.read` | nein |
| `my_events` | Termine, die das Konto im [Kalender](kalender.md) sieht (eigene, über eine Rolle, für alle): Modul, Name des Modulkalenders, Titel (`de`/`en`), Ort, ganztägig, Beginn und Ende; ohne Text, Link, ID und Zielgruppe | – | **ja**: Titel und Ort können Namen oder Adressen nennen |
| `my_unread` | Zahl der ungelesenen Benachrichtigungen und der ungeöffneten Dokumente im eigenen Postfach (ohne verknüpftes Mitglied 0); keine Titel, keine Absender | – | nein (nur Zahlen über das eigene Konto) |

**`my_events` im Detail.** Eingabe (alles optional, andere Schlüssel sind ein Fehler): `from` als `YYYY-MM-DD` (Vorgabe heute, höchstens 30 Tage zurück und 365 Tage voraus) und `days` als ganze Zahl 1–31 (Vorgabe 14). Zeitzone ist die des Vereins, bisher fest `Europe/Berlin` wie im Kalender. Ergebnis: `{time_zone, from, to, events, truncated}` mit `to` exklusiv; zeitgebundene Termine mit Beginn und Ende als RFC 3339 mit Offset dieser Zone, ganztägige als `YYYY-MM-DD` (Ende exklusiv). Höchstens 100 Termine nach Beginn sortiert; `truncated: true` heißt, es gibt mehr – dann einen kürzeren Zeitraum abfragen. Sichtbar ist genau, was `GET /api/v1/calendar` demselben Konto zeigt (Konto aktiv, Modul sichtbar, Zielgruppe). Ungültige Eingaben ergeben ein Fehlerergebnis ohne Kalenderabfrage: Verstöße gegen das Schema (`days` außerhalb 1–31, `from` nicht in der Form `YYYY-MM-DD`, unbekannte Schlüssel) lehnt schon das SDK ab, ohne Eintrag im Prüfprotokoll; ein unmögliches Datum oder `from` außerhalb des Bereichs lehnt das Werkzeug ab (Prüfprotokoll `error`). Termin-Texte bleiben weg: Datensparsamkeit und weniger Freitext, der wie eine Anweisung an das Modell aussehen könnte.

`my_events` und `my_unread` gibt es nur, wenn der Kern Kalender bzw. Benachrichtigungen und Postfach hat (`mcp.Options.Calendar`, `Unread`); sonst fehlen sie in `tools/list` und auf der Zustimmungsseite. Die Zustimmungsseite kennzeichnet personenbezogene Kern-Werkzeuge (`personal_tools`) mit demselben Hinweis wie Modulwerkzeuge mit `personal`.

Alle tragen `readOnlyHint: true`, `idempotentHint: true` und `openWorldHint: false`. `tools/list` zeigt nur die Werkzeuge, die das Konto gerade darf. Ein Aufruf eines bekannten Werkzeugs ohne Recht ergibt ein Fehlerergebnis ohne Daten (Prüfprotokoll `denied`); jeder Handler prüft Konto, `core.mcp.use` und sein Recht beim Aufruf erneut.

## Werkzeuge der Module

Ein Modul meldet lesende Werkzeuge im Manifest unter `provides.tools` an (1–10, je mit Titel und Beschreibung in `de`/`en`, Recht aus `provides.rights`, Kennzeichen `personal` und eingeschränktem Eingabe-Schema; Vertrag: [Werkzeuge für KI-Anwendungen](../sdk/pflicht-endpunkte.md#werkzeuge-für-ki-anwendungen-optional)). **Alle Werkzeuge der Module lesen nur.**

**Namensschema.** Nach außen heißt ein Werkzeug `<modul-id>__<name>`, z. B. `imkerei__count_hives`: höchstens 64 Zeichen aus `[a-z0-9_-]`, passend zu den Namensgrenzen der verbreiteten Clients. Eindeutig, weil Modul-IDs kein `_` und Werkzeugnamen kein `__` enthalten; Kern-Werkzeuge haben kein `__`.

**Liste.** `tools/list` zeigt nach den Kern-Werkzeugen die Werkzeuge aller **aktiven** Module (registriert und mit Route zum Upstream), deren Recht das Konto gerade hat, mit englischem Titel und englischer Beschreibung aus dem Manifest und dem Eingabe-Schema des Manifests. Die Annotationen `readOnlyHint: true`, `idempotentHint: true`, `openWorldHint: false` setzt der Kern, nicht das Modul: Ein Modul kann sich nicht als schreibend oder offen ausgeben. Wird ein Recht entzogen oder ein Modul deaktiviert, fehlt das Werkzeug ab der nächsten Anfrage; ein Aufruf eines Werkzeugs eines inaktiven Moduls ist ein unbekanntes Werkzeug.

**Ablauf eines Aufrufs.**

1. Das Modul ist noch aktiv und hat das Werkzeug noch. Recht, Schema und Upstream kommen ab hier aus diesem aktuellen Manifest, nicht aus dem Stand beim Auflisten.
2. Konto aktiv, `core.mcp.use` und das aktuelle Recht des Werkzeugs – live geprüft (sonst Fehlerergebnis ohne Daten, Prüfprotokoll `denied`).
3. Der Kern prüft die Eingabe gegen das Schema aus dem Manifest (`jsonschema-go`, dazu `format: date` und ganze Zahlen bis ±2^53 − 1) und bildet kanonisches JSON von höchstens 1 KiB. Ungültig ⇒ Fehlerergebnis mit dem Grund, **ohne** Modulaufruf (Prüfprotokoll `error`).
4. `GET /vos/mcp-tool/{name}?subject=…&input=…` beim Modul mit Aufruf-Token (`modcall`) und dem paarweisen Subject des Kontos für dieses Modul, höchstens 8 Sekunden (innerhalb der 10 Sekunden von `/mcp`).
5. Der Kern prüft die Antwort (`vosconform.ValidateMCPTool`: Vertrag, `module`, `tool`, Objekt, höchstens 64 KiB). Das Ergebnis geht als `structuredContent` und als JSON-Text in `content` an die Anwendung; `is_error` des Moduls wird `isError` mit der Meldung (Prüfprotokoll `ok`, der Aufruf selbst hat ja geklappt).
6. Modul nicht erreichbar, zu langsam, Antwort ungültig oder zu groß ⇒ nur „module unavailable“, Prüfprotokoll `error`; der Grund (`unreachable`, `too_large`, `status`, `invalid`, `inactive`) steht im Log des Kerns, ohne Subject, Eingabe oder Ergebnis.

**Werkzeuge der Imkerei** (Details im [README des Moduls](../modules/imkerei/README.md#ki-anwendungen-mcp)):

| Werkzeug | Liefert | Recht neben `core.mcp.use` |
| --- | --- | --- |
| `imkerei__list_apiaries` | eigene und geteilte Stände: Name, Rolle, geteilt, Zahl der Völker; ohne Ort und Halterin oder Halter | `imkerei.staende.lesen` |
| `imkerei__list_hives` | Völker, optional je Stand (`apiary_id`) oder Status: Name, Stand, Status, Tag, Stärke und Bewertung der letzten Durchsicht; ohne Notizen | `imkerei.staende.lesen` |
| `imkerei__hive_summary` | ein Volk (`hive_id`): die letzten höchstens 5 abgeschlossenen Durchsichten mit Tag, Bewertungen, Warnungen und Beobachtungen als Zahlen, Flags und Codes; ohne Notizen, Wetter, Maßnahmen und Verfasser | `imkerei.staende.lesen` |

**Drei Ebenen** schützen die Daten: Der Kern prüft `core.mcp.use` und das Werkzeugrecht bei jedem Aufruf, er prüft die Eingabe vor dem Modulaufruf, und das Modul begrenzt per paarweisem Subject auf die Sicht des Kontos. Module erfahren nicht, dass es ein MCP-Aufruf ist, und sehen weder Token noch Client.

**Texte und Ergebnisse erreichen das Modell.** Titel und Beschreibungen stammen aus dem Manifest, das die Administration bei der Installation bestätigt. Ergebnisse sind Inhalte des Vereins, keine Anweisungen an das Modell – auch wenn ein Freitext (etwa eine Notiz) wie eine Anweisung aussieht. Wer eine KI-Anwendung verbindet, sollte ihr nicht ungeprüft Aktionen anderswo erlauben.

**Neue Werkzeuge in bestehenden Verbindungen** kommen ohne neue Zustimmung (Entscheidung 2026-11-10): Die Zustimmung lautet „lesen mit meinen Rechten“, ein Modul aktiviert nur die Administration, und die Person kann jederzeit trennen. Die Zustimmungsseite sagt das ausdrücklich. Verbindungen speichern deshalb keine Werkzeugliste.

## Ablauf und Endpunkte

| Pfad | Zweck |
| --- | --- |
| `POST /mcp` | MCP über Streamable HTTP, zustandslos: kein `Mcp-Session-Id`, kein SSE, Antworten `application/json`; `GET`/`DELETE` 405 |
| `GET /.well-known/oauth-protected-resource/mcp` | Protected Resource Metadata (RFC 9728): `resource=<public_url>/mcp`, Autorisierungsserver, `scopes_supported=["mcp"]` |
| `GET /.well-known/oauth-authorization-server/mcp/oauth` | Metadaten des Autorisierungsservers (RFC 8414), Issuer `<public_url>/mcp/oauth`, mit `client_id_metadata_document_supported` und `authorization_response_iss_parameter_supported` |
| `GET /mcp/oauth/authorize` | Code-Flow mit PKCE S256 und Pflichtparameter `resource` (RFC 8707); ohne Sitzung weiter zu `/anmelden`, ohne Zustimmung zu `/verbinden` |
| `POST /mcp/oauth/token` | `authorization_code` und `refresh_token`, nur öffentliche Clients (`token_endpoint_auth_method=none`) |
| `POST /mcp/oauth/revoke` | Widerruf (RFC 7009): ein Token beendet die ganze Verbindung |
| `GET /api/v1/mcp/requests/{id}`, `POST …/approve`, `POST …/deny` | Zustimmungsseite (`tools`: Kern-Werkzeuge, `personal_tools`: die davon mit personenbezogenen Ergebnissen, nie `null`, `module_tools`: `[{name, module, module_name, title, personal}]`); `approve` braucht `core.mcp.use` (sonst 403 `insufficient_scope`) und eine frische Sitzung (403 `reauth_required`) |
| `GET /api/v1/me/mcp/connections`, `DELETE …/{id}` | eigene Verbindungen; Trennen braucht kein Recht |

Jede Antwort mit Code oder Fehler an die Anwendung trägt `iss` (RFC 9207).

**Clients nur über CIMD.** Die `client_id` ist die HTTPS-Adresse eines *Client ID Metadata Document*. Der Kern lädt es selbst: nur `https` auf Port 443, keine Weiterleitungen, kein Proxy, höchstens 5 KiB, 5 s Zeitlimit, zwischengespeichert bis 24 h. Der Dialer prüft **nach der Namensauflösung** jede Zieladresse und verbindet nie zu Loopback-, privaten, Link-local- oder anderen nicht öffentlichen Adressen (SSRF-Schutz, auch gegen DNS-Rebinding). Der Host der `client_id` muss ASCII sein: Die Zustimmungsseite zeigt ihn als Beleg, wer fragt, und ein Unicode-Host könnte einen anderen nachahmen (IDN-Homograph, kyrillisches „а“ statt lateinischem „a“). Internationalisierte Domains gehen in Punycode (`xn--…`). Der Host darf höchstens 253 Byte lang sein, jedes Label höchstens 63 (DNS-Grenzen). Zustimmungsseite und Verbindungsliste zeigen ihn kleingeschrieben und **vollständig**: Gekürzt könnte ein langer Host wie `claude.ai.<langes Label>.angreifer.example` die eigentliche Domain an seinem Ende verbergen. Nur im Prüfprotokoll (Ziel-ID höchstens 64 Zeichen) wird ein längerer Host von vorn gekürzt (`…` am Anfang), sodass die Domain erhalten bleibt. Im Dokument muss `client_id` genau der Adresse entsprechen; `redirect_uris` werden exakt verglichen und wie bei Modulen geprüft (`http` nur für localhost). Dynamic Client Registration und vorregistrierte Clients gibt es nicht.

**Token.** Zugriffstoken (10 min) und Refresh-Token sind undurchsichtige Zufallswerte, gespeichert nur als SHA-256, gebunden an Konto, Client und die Ressource `…/mcp`. Ein Refresh-Token gilt **30 Tage ab der letzten Nutzung** und wird bei jeder Nutzung ersetzt; wird ein ersetzter noch einmal vorgelegt, widerruft der Kern die ganze Verbindung. `/mcp` nimmt weder Sitzungs-Cookies noch Sitzungs-Token der CLI noch Token des Modul-OIDC an. Ein Token, das nicht die Form der ausgegebenen hat (43 Zeichen base64url), gilt ohne Datenbankabfrage als ungültig.

**Middleware vor dem SDK** an `/mcp`: `Origin` muss fehlen oder `public_url` sein (sonst 403) → Bearer-Token prüfen. Anfragen **ohne gültiges Token** sind je Client-Adresse (60/min, Burst 20, IPv6 je /64) und insgesamt (300/min) begrenzt und enden mit 401 (mit `resource_metadata` und `scope="mcp"`). Anfragen **mit gültigem Token** zählen nie in diese Eimer, eine Flut ohne Token sperrt verbundene Anwendungen also nicht aus: Ratenbegrenzung je Konto (30/min, Burst 10) und insgesamt (300/min), darüber 429 mit `Retry-After` → Konto aktiv (sonst 401) und `core.mcp.use` (sonst 403 mit `WWW-Authenticate: Bearer error="insufficient_scope", scope="mcp"`) → Zeitlimit 10 s → SDK. Rumpf über 64 KiB ergibt 413. Ein Datenbankfehler bei der Token-Prüfung steht im Log, die Antwort (500) nennt nur `server_error`. Authorize-, Token- und Widerrufs-Endpunkt sind je Client-Adresse (10/min) und insgesamt (60/min) begrenzt wie die Anmeldung. Ausnahme: Ein Refresh mit einem gültigen, noch nicht ersetzten Refresh-Token zählt je Verbindung (10/min, Burst 5), damit eine Flut von anderen Adressen die Verlängerung bestehender Verbindungen nicht blockiert.

**Prüfprotokoll:** `mcp.connect` (Ausgang `ok`/`denied`), `mcp.disconnect` (Grund `user`, `revoked`, `refresh_reuse`), `mcp.tool_call` (Ziel das Werkzeug, Ausgang `ok`/`denied`/`error`, bei Modulwerkzeugen zusätzlich `module`), nie Argumente, Ergebnisse oder Subjects (siehe [Prüfprotokoll](datenschutz/pruefprotokoll.md)). Datenschutz: [MCP-Gateway](datenschutz/mcp.md).

## Technik

- Paket `core/internal/mcp`, Tabellen `mcp_clients`, `mcp_requests`, `mcp_codes`, `mcp_grants` (Verbindungen) und `mcp_tokens` (Migration `0037_mcp.sql`). Konto-Spalten mit `ON DELETE CASCADE`; die tägliche Bereinigung löscht abgelaufene Codes, Anfragen, Token, Zwischenspeicher und Verbindungen ohne gültigen Refresh-Token. Module sehen von MCP nichts, auch nicht über den Rückkanal: Ein Werkzeug eines Moduls ist für das Modul ein gewöhnlicher Aufruf von `/vos/mcp-tool/{name}` (`modcall.MCPToolTarget`); die aktiven Module mit `provides.tools` liefert `vos-core` über `Options.Modules`, Aufrufe über `Options.Caller` (`modcall.Client`), Subjects über `Options.Subjects` (`oidc.Provider.Subject`). Keine Migration: Verbindungen speichern keine Werkzeugliste.
- Der Autorisierungsserver ist getrennt vom [Modul-OIDC](module-anmeldung.md) (dort sind Clients Module mit Geheimnis); PKCE-, Secret- und Hash-Helfer teilen sich beide Pakete.
- `server.WithAPI` lässt `/mcp` zu; die Oberfläche fällt für `/mcp` und `/mcp/…` nie auf die SPA zurück.

## Abhängigkeit (CRA)

Protokoll und Transport kommen aus dem **offiziellen MCP Go SDK** `github.com/modelcontextprotocol/go-sdk` **v1.8.0** (Apache-2.0, ältere Teile MIT; verträglich mit EUPL-1.2), statt JSON-RPC, Versionsaushandlung und Streamable HTTP selbst nachzubauen. Genutzt werden die Pakete `mcp` (Server, Transport, Werkzeug-Schemas), `auth` (`RequireBearerToken`, `ProtectedResourceMetadataHandler`) und die Metadaten-Typen aus `oauthex`; die Client-, DCR- und Token-Exchange-Teile nicht. Der Client des SDK steckt nur in Tests.

Für die Werkzeuge der Module nutzt der Kern zusätzlich `github.com/google/jsonschema-go` direkt (seit 29b direkte statt indirekte Abhängigkeit, dieselbe Version), um Eingaben gegen das Schema aus dem Manifest zu prüfen.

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
