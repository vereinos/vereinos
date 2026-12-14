## Runde 1
Status: FERTIG
Commits: 85d773b mcp: core as MCP server with OAuth and reading tools (29a)
Geändert:
- `go.mod`, `go.sum` – go-sdk v1.8.0 (Begründung, Lizenzen und `go list -m all`-Unterschied in der Commit-Nachricht und in `docs/mcp.md`).
- `core/internal/mcp/` (neu) – `mcp.go` Service/Optionen/Purge, `endpoint.go` Middleware-Kette + SDK-Transport (stateless, JSON, 64 KiB, Versionen 2026-07-28/2025-11-25/2025-06-18, Logger nil) + TokenVerifier + Middleware für versteckte Werkzeuge, `tools.go` drei Werkzeuge mit erneuter Rechteprüfung und Audit, `oauth.go` PRM/AS-Metadaten, authorize, token (code + refresh mit Rotation/Wiederverwendungserkennung), revoke, `cimd.go` CIMD-Abruf mit SSRF-Dialer (`net.Dialer.Control`, im Test über das unexportierte Feld `fetch` austauschbar), `consent.go` Anfrage-/Zustimmungs- und Verbindungs-API, `ratelimit.go` Token-Bucket, `export.go` Auskunft; Tests `mcp_test.go`, `helpers_test.go`.
- `core/internal/store/migrations/0037_mcp.sql` – fünf Tabellen, Konto-Spalten mit `ON DELETE CASCADE`, Token/Codes hängen per Cascade an der Verbindung.
- `core/internal/access` – Recht `MCPUse` in `CoreRights`, nicht in `AdminRights`; neu `Explicit(right)`.
- `core/internal/roles` (`roles.go`, `me.go` + Tests) – `admin` hält explizite Rechte nicht implizit (HasRight, CoreGrants).
- `core/internal/oidc` – PKCE-/Secret-/Hash-/Form-Helfer und `AuthorizeError` exportiert (`S256`, `ValidChallenge`, `ValidVerifier`, `NewSecret`, `HashSecret`, `SingleParams`, `ReadForm`), Fehlercode `invalid_client_metadata`; Umbenennungen in den Tests.
- `core/internal/server/server.go`, `core/internal/webui/webui.go` (+ Tests) – `/mcp` als API-Mount zugelassen bzw. reserviert.
- `core/cmd/vos-core` – `mcp_wiring.go` (Verdrahtung, Mounts, Purge-Job, Account-Adapter), `main.go`, `dataexport_wiring.go` (Abschnitt `mcp`), `mcp_wiring_test.go` (echter Handler: Metadaten, Cookie/CLI-Sitzung/Modul-OIDC-Token → 401, `/mcp/…` keine SPA), `topbar_wiring_test.go` (admin ohne `core.mcp.use`).
- `core/internal/records/records.go`, `core/internal/dataexport/records.go` (+ Tests), `core/internal/i18n/locales/{de,en}.json` – Eintrag `mcp_connections` (third_party, ohne Übermittlung), Auskunftsabschnitt und Texte, Fehlerseite.
- `packaging/notices/notices_test.go` – Wächter erwartet go-sdk und x/oauth2 im Lizenzbündel.
- `web/app` – `lib/mcp.ts`, `pages/connect.tsx` (`/verbinden`, Route außerhalb der Shell), `components/mcp-connections.tsx` (Abschnitt in `security.tsx`), `sign-in.tsx` folgt `/mcp/oauth/authorize?`, `lib/roles.ts` (`core.mcp.use` in `CORE_RIGHTS`, `EXPLICIT_RIGHTS`, `hasRight`), `lib/help.ts`, Locales de/en (`mcp.*`, Rechtetext, angepasster Admin-Hinweis), Tests (`connect.test.tsx`, `lib/mcp.test.ts`, `security.test.tsx`, `roles.test.ts`, `sign-in.test.tsx`, `account-roles.test.tsx`).
- `web/e2e/flows/core/ki-anwendungen.spec.ts` – Browserprüfung von `/verbinden` und Sicherheit.
- Doku: `docs/mcp.md`, `docs/datenschutz/mcp.md`, Hilfe `docs/hilfe/{de,en}/ki-anwendungen.md` (+ `hilfe_test.go`), `docs/architektur.md` Abschnitt 6, `docs/rollen.md`, `docs/datenschutz/pruefprotokoll.md`, `docs/datenschutz/auskunft.md`.

Prüfungen: `./scripts/check` – grün (`✓ all checks passed`, Protokoll `WT/.cache/check3.log`). `./scripts/browsercheck --core` – grün, 48/48 (alle Kern-Abläufe inkl. neuem `core/ki-anwendungen`, Bericht `WT/.cache/browsercheck/core-all/`).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung/Auslegung „ab Werk bei niemandem“:** Die Rolle `admin` hält im Kern jedes Katalogrecht implizit. Nur „nicht in `AdminRights`“ hätte `core.mcp.use` trotzdem jedem Admin gegeben. Deshalb gibt es `access.Explicit`: `roles.HasRight` und `CoreGrants` (also auch `/api/v1/me/rights`) geben explizite Rechte nur über eine Rolle, die sie enthält – auch Admins. Die Oberfläche (`hasRight`) folgt dem; Admins vergeben das Recht weiter frei (Eskalationsregeln unverändert). `docs/rollen.md` und der Hinweis beim Vergeben von `admin` sagen das.
- **Akzeptanz 10 „31. Aufruf in einer Minute ergibt 429“** ist mit der Vorgabe „30/min, Burst 10“ als Token-Bucket nicht wörtlich erfüllbar (in einer Minute gehen bis zu 10+30). Getestet ist: von 31 Aufrufen ohne Zeitvergang gehen genau 10 durch, der Rest (also auch der 31.) bekommt 429 mit `Retry-After: 2`; nach 2 s geht wieder einer; in 60 s nie mehr als 40. Die Begrenzung je Konto sitzt hinter der Token-Prüfung (Konto erst dann bekannt), vorn in der Kette sitzt die Gesamtgrenze 300/min (Burst 60).
- **Akzeptanz 11 `go list -m all`:** Zusätzlich zur Liste der Spec erscheinen nur im Modulgraph `cloud.google.com/go/compute/metadata v0.3.0` (aus dem go.mod von x/oauth2) und `github.com/google/go-cmp` v0.5.9→v0.7.0 (Tests des SDK); beide werden nicht kompiliert (`go list -deps` geprüft). `x/tools` und `x/sync` standen schon vorher im Graph. Neu kompiliert wird genau die Liste der Spec.
- **Versteckte Werkzeuge:** `getServer` registriert nur erlaubte Werkzeuge; eine SDK-Middleware fängt `tools/call` für bekannte, aber nicht erlaubte Werkzeuge ab und liefert ein Fehlerergebnis ohne Daten mit Audit `denied` (sonst gäbe es nur den SDK-Fehler „unknown tool“ ohne Eintrag). Aufrufe mit Argumenten, die das Schema ablehnt, erreichen den Handler nicht und erzeugen keinen Audit-Eintrag (Test in `TestAudit`).
- **Audit-Details:** `mcp.tool_call` und `mcp.connect` nur `outcome`; `mcp.disconnect` hat `reason` (`user`/`revoked`/`refresh_reuse`). Ziel des Clients ist `mcp_client/<host>` (Audit-IDs ≤ 64 Zeichen, die volle `client_id`-URL passt nicht immer).
- **Hilfe-Link:** Der leere Zustand in „Verbundene KI-Anwendungen“ verlinkt die eingebaute Hilfe `/hilfe/ki-anwendungen` statt `docs/mcp.md` (die Oberfläche kann `docs/` nicht ausliefern; `docs/mcp.md` verweist auf die Hilfeseite).
- **Ohne Recht** zeigt `/verbinden` eine Meldung und einen Link zum Schreibtisch statt der Buttons (Spec). Die wartende Anwendung erfährt dann nichts; „Ablehnen“ bräuchte kein Recht (`deny` prüft keins), wird aber laut Spec nicht angeboten.
- **Bestehende Verbindung:** `authorize` stellt ohne erneute Zustimmung sofort einen Code aus, solange das Konto `core.mcp.use` hat; ohne Recht geht es wieder auf die Zustimmungsseite.
- Browserprüfung von `/verbinden`: Anfrage und das Recht werden im Browser per `page.route` beantwortet (ein echter CIMD-Client bräuchte HTTPS auf Port 443 im Internet); eine unbekannte Anfrage-ID würde eine 404 in der Konsole erzeugen, deshalb prüft der Ablauf den Zustand ohne `anfrage`.
- Mögliche Konflikte mit 21c: `web/app/src/lib/roles.ts` (`CORE_RIGHTS` +1 Zeile, `hasRight`), Locales (`roles.right.core_mcp_use`, `roles.assign.adminHint`, neuer Block `mcp`), `core/internal/access` (`CoreRights` + `MCPUse`).

## Runde 2
Status: FERTIG
Commits: 13de450 mcp: ASCII client hosts, separate limits for calls without token
Geändert:
- core/internal/mcp/cimd.go – `checkClientID` lehnt Hosts mit Nicht-ASCII-Bytes (auch per %-Escape) ab (`asciiHost`).
- core/internal/mcp/mcp.go – `clientHost` zeigt nur den über `checkClientID` geprüften Host, kleingeschrieben, ≤ 64 Zeichen, sonst „unknown“; neue Limiter `anon`/`refreshes`, `calls` jetzt mit Gesamtgrenze, `s.all` entfällt.
- core/internal/mcp/endpoint.go – Token wird vor dem SDK einmal geprüft (Ergebnis im Kontext, `checkedToken` als SDK-Verifier, keine zweite DB-Abfrage); ohne gültiges Token greift `anon` (je Adresse 60/min Burst 20, IPv6 /64, insgesamt 300/min), mit gültigem Token nur `calls` (je Konto 30/min Burst 10, insgesamt 300/min, erst je Konto, dann gemeinsam). Konto-Grenze steht jetzt am Anfang von `authorizeCall`, zählt also auch Aufrufe gesperrter Konten oder ohne Recht. `verifyToken` loggt DB-Fehler und gibt festes `server_error` zurück.
- core/internal/mcp/oauth.go – Token-Endpunkt begrenzt sich selbst (`limitToken`): Refresh mit lebendem (nicht ersetztem, nicht abgelaufenem) Refresh-Token zählt je Verbindung (10/min Burst 5), alles andere wie bisher je Adresse und gesamt.
- core/internal/mcp/ratelimit.go – Konstanten und Kommentar.
- core/internal/mcp/mcp_test.go – Tests `TestClientHost` (kyrillisches „а“, %-escaptes „а“, „ü“, Groß-/Kleinschreibung, `xn--`, http, Länge), zwei Homograph-Fälle in `TestClientMetadataRefused`, `TestAnonymousFlood` (Flut ohne/mit ungültigem Token von einer Adresse → 429, gültiges Token von derselben und anderer Adresse → 200; Flut von vielen Adressen leert die Gesamtgrenze → gültiges Token weiter 200), `TestVerifyTokenError` (500-Rumpf genau `server_error`, Ursache im Log), `TestRefreshRateLimit` (Token-Endpunkt durch Flut gesperrt, Refresh mit gültigem Token geht durch; nach dem Burst der Verbindung 429).
- core/internal/roles/me.go – Kommentar von `CoreGrants` umgebrochen (die überlange Zeile stand dort, nicht in roles.go).
- docs/mcp.md – ASCII-Host-Regel, neue Begrenzungskette, Refresh-Ausnahme, Fehlerverhalten.
- web/app/src/locales/{de,en}.json – `mcp.connect.notAllowed`: Hinweis, das Fenster zu schließen und die Verbindung später in der Anwendung neu zu starten (UX 1).
Prüfungen: ./scripts/check – grün (Protokoll .cache/check-r2.log)
Review-Punkte:
- Security 1 (mittel, IDN-Homograph): behoben. Punycode (`xn--…`) bleibt erlaubt: Es ist ASCII, sieht dem nachgeahmten Namen nicht ähnlich und lässt echte internationalisierte Domains zu. Groß-/Kleinschreibung wird angenommen, aber nur kleingeschrieben angezeigt (die `client_id` muss weiter exakt dem Dokument entsprechen).
- Security 2 (mittel, Gesamtgrenze sperrbar): behoben, beide Varianten kombiniert (je Adresse vor dem SDK und getrennte Eimer für ungeprüft/geprüft).
- Security 3 (niedrig, Interna im 500-Rumpf): behoben.
- Security 4 (niedrig, Refresh sperrbar): behoben (Grenze je Verbindung), zusätzlich in docs/mcp.md beschrieben. Authorize und Code-Tausch bleiben je Adresse/gesamt wie bei der Anmeldung.
- Code 1 (Kommentarumbruch): behoben. Code 2/3, UI 1/2: nur zur Kenntnis, keine Änderung (UI 2 betrifft gemeinsame Komponenten `HelpLink`/`Dialog`).
- UX 1: Text ergänzt. UX 2/3: bewusst unverändert (Abschnitt ohne Recht und Verbindung wäre leer; Rückleitungs-URI ist Kontrollinformation).
Hinweise für Reviewer:
- Die Token-Prüfung läuft jetzt vor jeder Ratenbegrenzung; eine Anfrage mit Bearer-Token kostet also eine indizierte SQLite-Abfrage (SHA-256-Hash), auch wenn sie danach als ungeprüft begrenzt wird. Ohne `Authorization`-Kopf gibt es keine DB-Abfrage.
- Die Origin-Prüfung steht jetzt vor der Begrenzung (ohne DB, nur 403).
- Eine Flut ohne Token von sehr vielen Adressen (≥ 10 000 Schlüssel oder Gesamtgrenze) kann weiterhin das erste, unangemeldete Anfragen neuer Clients (401-Erkennung) und Code-Tausch verzögern, nie aber Aufrufe und Refreshes bestehender Verbindungen.

## Runde 3
Status: FERTIG
Commits: 47fe37d mcp: show client hosts in full, refuse malformed tokens early
Geändert:
- core/internal/mcp/mcp.go – `clientHost` liefert den vollen geprüften Host (kleingeschrieben), neues `auditHost` kürzt nur fürs Prüfprotokoll von links auf „…“ + 63 Zeichen; `wellFormedSecret` prüft die Token-Form (43 Zeichen base64url, passend zu `oidc.NewSecret`).
- core/internal/mcp/cimd.go – `checkClientID` lehnt Hosts über 253 Byte und Labels über 63 Byte ab (`dnsLength`); `asciiHost` lehnt auch 0x7F ab (zusätzlich zu ≤ 0x20 und ≥ 0x80).
- core/internal/mcp/consent.go, oauth.go – Prüfprotokoll-Ziel `mcp_client` über `auditHost`; `/verbinden` und Verbindungsliste weiter über `clientHost` (jetzt voll).
- core/internal/mcp/endpoint.go – `verifyToken` gibt bei falscher Form `ErrInvalidToken` ohne DB-Abfrage zurück.
- core/internal/mcp/oauth.go – `liveRefresh` ersetzt durch `lookupRefresh`/`refreshRow`: Der Token-Endpunkt fragt den Refresh-Token einmal ab (nur bei richtiger Form) und nutzt das Ergebnis für Ratenbegrenzung (`live`) und `refresh` – keine doppelte Abfrage mehr.
- core/internal/mcp/helpers_test.go – `env.useHost`: Client-ID mit beliebigem Host, Abruf geht an den Test-Server.
- core/internal/mcp/mcp_test.go – `TestClientHost` (langer täuschender Host voll, 63/64-Label, 253/254 Byte, DEL, Steuerzeichen), `TestAuditHost`, `TestLongHostShownInFull` (Ende-zu-Ende: Zustimmungsseite und Verbindungsliste zeigen den vollen Host, Audit-Ziel ≤ 64 Zeichen endet auf `.attacker.example`), `TestMalformedTokenNoQuery` (bei gelöschter Token-Tabelle: falsche Form → `ErrInvalidToken` bzw. `invalid_grant`, kein 500).
- docs/mcp.md – volle Anzeige, DNS-Grenzen, Kürzung im Prüfprotokoll, Formprüfung der Token.
Prüfungen: ./scripts/check – grün (`.cache/check-r3.log`)
Review-Punkte:
- Security 1 [mittel] gekürzter Host: behoben (voll anzeigen, >253/Label >63 ablehnen, Audit von links gekürzt, Tests).
- Security 2 [niedrig] DB-Abfrage mit beliebigem Token: behoben (Formprüfung vor `verifyToken`-Abfrage und vor der Refresh-Abfrage).
- Code 1 [niedrig] DEL in `asciiHost`: behoben.
- Code 2 [niedrig] doppelte Abfrage in `liveRefresh`: behoben (eine Abfrage, Ergebnis an `refresh` weitergereicht).
- Code 3 [niedrig] DB-Fehler bei `verifyToken` → `anon`-Eimer: nicht geändert, wie im Review beschrieben gewollt (ohne bestätigtes Token kein Konto-Eimer; Security-Review Runde 2 bestätigt das ausdrücklich).
Hinweise für Reviewer: Die Oberfläche war schon auf `break-all` (connect.tsx, mcp-connections.tsx), daher keine UI-Änderung. `lookupRefresh` läuft wie zuvor `liveRefresh` vor den Formular-/Client-Prüfungen, aber nur bei `grant_type=refresh_token` und wohlgeformtem Token. Der Test-Fetcher in `useHost` setzt `InsecureSkipVerify` nur im Test, weil das Zertifikat des Test-Servers nicht für den langen Host gilt.
