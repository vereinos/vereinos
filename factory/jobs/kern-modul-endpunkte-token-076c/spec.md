# Kern: Pflicht-Endpunkte der Module nur mit Aufruf-Token des Kerns
## Ziel
`/vos/health`, `/vos/export`, `/vos/erase` und `/vos/records` liefern personenbezogene Daten bzw. löschen sie, sind heute aber nur durch die Pfadsperre im Ingress geschützt (Restrisiko: Unicode-Varianten, Kodierungstiefe, Fehler eines großzügigen Modul-Servers). Danach legt der Kern jedem Aufruf ein kurzlebiges, von ihm signiertes Token bei, Module antworten nur damit, und der Vertrag beschreibt sprachneutral die Prüfung. Die Pfadsperre bleibt zusätzlich bestehen (defense in depth).

## Umfang
**Entscheidung: kurzlebiges ES256-JWS des Kerns, geprüft gegen den JWKS des Kerns (`/oidc/jwks`), kein Geheimnis je Installation.** Begründung: Module brauchen Issuer und JWKS ohnehin für die Anmeldung (OIDC); es entsteht kein neues Geheimnis, das verteilt, gespeichert oder rotiert werden müsste. Der Supervisor kennt den Kern nicht und bleibt unverändert. Das Client-Secret taugt nicht, weil der Kern davon nur SHA-256 hat. **Keine Migration** (0027 bleibt frei), kein Eingriff in `web/` oder `core/internal/supervisor`.
- **Token „vos-call“:** Header `{"alg":"ES256","typ":"vos-call+jwt","kid":…}` (explizite Typisierung, RFC 8725 §3.11). Claims: `iss` = `public_url`, `aud` = Modul-ID (String), `iat`, `exp` = `iat`+60 s, `jti` (16 Byte Zufall, base64url), `htm` = HTTP-Methode, `vos_path` = Pfad samt Query genau so, wie er gesendet wird (z. B. `/vos/export?subject=…`). Bewusst **kein** `sub`, `nonce`, `auth_time`: kein gültiges ID-Token, und ein ID-Token (typ `JWT`, ohne `htm`/`vos_path`) ist kein gültiges Aufruf-Token.
- `core/internal/jws`: Signieren mit frei wählbarem `typ` (bestehender Aufruf für ID-Tokens/VAPID bleibt `JWT`).
- `core/internal/oidc`: schmale exportierte Funktion, die ein Aufruf-Token mit dem aktiven Signaturschlüssel ausstellt; der private Schlüssel verlässt das Paket nicht.
- Neues Paket `core/internal/modcall`: `Client` ruft einen Modul-Endpunkt am registrierten Upstream (`module_ingress`, TCP oder Unix-Socket, `ingress.ParseUpstream`) mit `Authorization: Bearer <token>` auf; neues Token je Anfrage; Zeitlimits wie Ingress (Verbindung 2 s, Kopf 15 s, gesamt 30 s), keine Weiterleitungen, Antwort höchstens 1 MiB beim Health-Aufruf (Grenze als Parameter für spätere Exporte). Dazu `Verify` als Go-Referenz der Modul-Prüfung (für Tests und als Vorlage).
- CLI `vos-core module-health <id>` (Eigentümer der Datenbank, braucht `core.key` und `public_url`, wie `oidc-client set`): ruft `GET /vos/health` des Moduls; Ausgabe Statuscode und Dauer, Exit 0 bei 2xx, 1 sonst (bei 401 Hinweis: Uhrzeit, Issuer, JWKS des Moduls prüfen), 2 falscher Aufruf/unbekanntes Modul/Modul ohne Upstream. Erster echter Aufrufer und End-to-End-Prüfung.
- Vertrag `sdk/pflicht-endpunkte.md` (Deutsch wie die übrigen sdk-Dokumente): Prüfregeln für Module, in dieser Reihenfolge, **vor** jedem Datenzugriff:
  1. `Authorization: Bearer` vorhanden; `alg` genau `ES256`, `typ` genau `vos-call+jwt`, `kid` vorhanden.
  2. Schlüssel nur aus dem JWKS des konfigurierten Issuers (nie aus dem Token); Cache, bei unbekanntem `kid` höchstens einmal je 60 s neu laden.
  3. Signatur; `iss` = konfigurierter Issuer; `aud` = eigene Modul-ID (`VOS_MODULE_ID`).
  4. Zeit: `exp − iat` ≤ 300 s; gültig, wenn `iat` ≤ jetzt + 30 s und jetzt < `exp` + 30 s (Uhrzeitversatz 30 s).
  5. `htm` = Methode, `vos_path` = roher Request-Target byte-genau.
  6. Optional: `jti` bis `exp` + 30 s merken und Wiederholung ablehnen; `/vos/erase` muss ohnehin idempotent sein.
  - Jeder Fehler: `401`, `WWW-Authenticate: Bearer`, `Cache-Control: no-store`, immer derselbe kurze Body, unabhängig vom Grund und davon, ob es den `subject` gibt. Token nie loggen.
- Testvektoren `sdk/testdata/vos-call/`: JWKS (nur öffentlicher Schlüssel), Fälle mit festem „jetzt“ und erwartetem Ergebnis; erzeugt von einem Go-Test mit `-update` und frischem Schlüssel (kein privater Schlüssel im Repository), sonst gegen `modcall.Verify` geprüft. Grundlage der späteren TypeScript-Referenz.
- Doku: `docs/ingress.md` (Abschnitt Restrisiko: Pflicht-Endpunkte zusätzlich per Token), `docs/module-anmeldung.md` (Verweis), `docs/cli.md` (`module-health`).

## Nicht im Umfang
TypeScript-Referenz (SDK-Paket/Imkerei #34); Aufrufe von `/vos/export`, `/vos/erase`, `/vos/records` durch den Kern (#23/#24, nutzen dann `modcall`); Health-Prüfung durch Supervisor oder Oberfläche (web-moduluebersicht-5db5); Circuit-Breaker im `modcall`-Client (für den einmaligen CLI-Aufruf unnötig); Module ohne `ingress`; Schlüsselrotation; Änderung an `docs/architektur.md`.

## Akzeptanzkriterien
1. Tabellentest `modcall.Verify`: gültiges Token akzeptiert; abgelehnt werden fehlender Header, `alg` `none`/`HS256`, `typ` `JWT`, ein echtes ID-Token des Providers für dieselbe Modul-ID, falsches `aud`/`iss`, fremder Schlüssel, unbekanntes `kid`, manipulierte Signatur, abgelaufen (jetzt = `exp` + 31 s), aus der Zukunft (`iat` = jetzt + 31 s), Laufzeit > 300 s, abweichende Methode, abweichender `vos_path` (auch nur andere Query). Grenzfälle `exp` + 29 s und `iat` = jetzt + 29 s gültig.
2. Ausgestellte Tokens haben genau die Claims aus „Umfang“, `exp − iat` = 60 s, `kid` steht im JWKS von `/oidc/jwks`; zwei Tokens haben verschiedene `jti`.
3. `modcall.Client` gegen einen Test-Modulserver (httptest, TCP und Unix-Socket), der mit `Verify` prüft: 200 mit Token; der Server sieht kein Cookie; Weiterleitung wird nicht verfolgt; hängender Server bricht nach dem Zeitlimit ab; Antwort über der Grenze ergibt Fehler.
4. `vos-core module-health imkerei` mit registriertem Client und Upstream auf Testserver: Exit 0; Testserver antwortet 401 → Exit 1 mit Hinweis; unbekanntes Modul oder ohne Upstream → Exit 2; ohne `core.key` → Exit 2, kein Schlüssel angelegt.
5. Testvektoren in `sdk/testdata/vos-call/` werden im normalen Testlauf geprüft; `-update` erzeugt sie neu.
6. Bestehende Ingress-Tests zur Pfadsperre bleiben unverändert grün (`/vos/*` von außen weiter 404).
7. Weder Token noch Subject erscheinen in Logs oder Prüfprotokoll (Test mit Log-Puffer).
8. `./scripts/check` grün.

## Sicherheit & Datenschutz
- Zwei unabhängige Schranken: Pfadsperre im Ingress und Token. Ein Token gilt 60 s, nur für ein Modul, eine Methode und einen Pfad samt Query; kein Token wird gespeichert.
- Explizite Typisierung trennt Aufruf-Token und ID-Token in beide Richtungen, obwohl beide mit demselben Schlüssel signiert sind und dasselbe `aud` tragen.
- `subject` ist das paarweise Pseudonym (wie OIDC `sub`), nie Konto- oder Mitglieds-ID. Die 401-Antwort verrät nichts über Daten oder den Ablehnungsgrund.
- Rotation: Tokens laufen nach 60 s ab; der Signaturschlüssel ist der OIDC-Schlüssel (neuer Schlüssel nach Austausch von `core.key`, Module laden den JWKS bei unbekanntem `kid` nach). Echte Schlüsselrotation folgt mit der OIDC-Rotation.
- Modulgrenzen: Module importieren nichts aus `core/internal`; sie brauchen nur Issuer, JWKS und `VOS_MODULE_ID`. Keine neue Abhängigkeit, nur Standardbibliothek.

## Vorbild
DPoP (RFC 9449: `htm`/Pfadbindung, `jti`), RFC 8725 (explizites `typ`), Home Assistant Supervisor (Add-ons vertrauen Aufrufen nur mit vom Supervisor ausgestelltem Token).

## Später
TypeScript-Prüfung im SDK samt Testvektoren (#34); `modcall` mit Circuit-Breaker für #23/#24; Health-Anzeige in Oberfläche/Supervisor; Erreichbarkeit von Issuer/JWKS aus internen Modul-Netzen (gilt genauso für OIDC); Abschnitt 4 der Architektur um das Token ergänzen (Maintainer); OIDC-Schlüsselrotation.
