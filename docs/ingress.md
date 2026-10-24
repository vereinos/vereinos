# Modul-Oberflächen unter `/m/<id>/` (Ingress)

Module haben eine eigene Oberfläche, laufen aber nur im internen Netz. Der Kern reicht sie unter seiner eigenen Adresse weiter: Die Imkerei öffnet sich unter `https://verein.example/m/imkerei/`. Weil das dieselbe Site ist, schickt der Browser beim Sprung zu `/oidc/authorize` das Sitzungs-Cookie des Kerns mit, und die Anmeldung am Modul klappt ohne zweite Anmeldung, auch mit `prompt=none` (siehe [Anmeldung an Modulen](module-anmeldung.md)). Vorbild ist der Ingress von Home Assistant (Issue #15).

## Wer eine Oberfläche bekommt

Nur Module, die als OIDC-Client registriert sind (`vos-core oidc-client set`) und in ihrem Manifest `ingress` angeben. Wo der Kern das Modul erreicht, trägt die Administration mit `vos-core ingress set` ein (siehe [unten](#kommandozeile)). Der Kern liest die Einträge beim Start; Änderungen gelten nach einem Neustart von `vos-core`.

## Pfad und Präfix

- Der Proxy **entfernt** `/m/<id>`, bevor er die Anfrage weitergibt: Aus `/m/imkerei/stock?x=1` wird am Modul `/stock?x=1`. Die Routen des Moduls hängen also nicht von seiner ID oder dem Einhängeort ab.
- Der Präfix kommt als Header mit: `X-Forwarded-Prefix: /m/imkerei`. Absolute Links, Weiterleitungen und Cookies muss das Modul damit bilden (`<base href>`, Basis-Pfad des Frameworks). `Location` und HTML schreibt der Proxy **nicht** um. Eine Weiterleitung auf `/oidc/authorize` ist ja gewollt.
- Als Redirect-URI für die Anmeldung registriert man deshalb die volle Adresse, z. B. `https://verein.example/m/imkerei/callback`.
- `/m/<id>` leitet mit `308` auf `/m/<id>/` weiter. Ist im Manifest `ingress.path` nicht `/`, leitet `GET /m/<id>/` mit `302` dorthin weiter (`/m/<id><ingress.path>`).
- `/m`, `/m/` und unbekannte Module ergeben `404`. Die Oberfläche des Kerns fällt unter `/m/…` nie auf ihre Startseite zurück.
- Der Pfad wird vor der Weitergabe bereinigt (`.`, `..`, doppelte `/`, `\` als `/`). Die Pflicht-Endpunkte `/vos` und `/vos/*` jedes Moduls sind nur für den Kern da: Unter `/m/<id>/vos…` antwortet der Proxy ohne Rücksicht auf Groß- und Kleinschreibung mit `404` und fragt das Modul nicht.

## Was das Modul bekommt

- `X-Forwarded-For` mit der Adresse des Browsers (so wie der Kern sie bestimmt, siehe [Reverse-Proxy](konfiguration.md#reverse-proxy)), `X-Forwarded-Proto` und `X-Forwarded-Host` aus `public_url`, `X-Forwarded-Prefix`. Mitgeschickte `Forwarded`, `X-Forwarded-*` und `X-Real-IP` verwirft der Proxy vorher.
- Keine Angaben zur Person: Wer angemeldet ist, erfährt das Modul nur über OIDC.
- Cookies ohne die des Kerns: Alles mit `vos_`, `__Host-` oder `__Secure-` am Anfang des Namens (ohne Rücksicht auf Groß- und Kleinschreibung) entfernt der Proxy. Bleibt nichts übrig, fehlt der `Cookie`-Header ganz.
- Höchstens 10 MiB Anfrage-Body, sonst `413`. WebSockets (`Connection: Upgrade`) gehen noch nicht und ergeben `501`.

## Was der Browser bekommt

- **Cookies des Moduls:** Namen mit `vos_`, `__Host-` oder `__Secure-` verwirft der Proxy (ohne Rücksicht auf Groß- und Kleinschreibung), damit ein Modul keine Kern-Cookies setzen oder überschreiben kann. Alle anderen verlieren `Domain` und bekommen `Path=/m/<id>/`. Sie gelten also nur für dieses Modul.
- **Verworfen** werden `Service-Worker-Allowed` (sonst könnte ein Service Worker die ganze Adresse übernehmen), `Clear-Site-Data` (sonst könnte das Modul den Nutzer aus dem Kern abmelden) und `Strict-Transport-Security` (das gehört dem Betreiber).
- **Immer gesetzt:** `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY` und ein zweiter, eigener CSP-Header:

  ```
  connect-src <origin>/m/<id>/; worker-src <origin>/m/<id>/; form-action <origin>/m/<id>/ <origin>/oidc/; frame-ancestors 'none'; base-uri 'self'
  ```

  `<origin>` ist `public_url`. Browser erzwingen alle CSP-Header gemeinsam, das Modul kann diese Regeln also nicht lockern. Seine eigene CSP bleibt daneben unverändert.
- Die Sicherheits-Header der Kern-Oberfläche (deren CSP `default-src 'self'`) landen nicht auf Antworten des Moduls.

## Zeitlimits und Störungen

- Verbindungsaufbau höchstens 2 Sekunden, Antwort-Header nach höchstens 15 Sekunden, die ganze Anfrage höchstens 30 Sekunden (wie `WriteTimeout` des Kerns). Leerlauf-Verbindungen bleiben höchstens 90 Sekunden offen, je Modul höchstens 8.
- Ist das Modul nicht erreichbar, antwortet der Proxy mit `502`, antwortet es zu langsam, mit `504`.
- **Circuit-Breaker je Modul** (nur im Arbeitsspeicher): Verbindungsfehler, Zeitüberschreitungen und die Statuscodes `502`, `503` und `504` zählen als Fehler. Nach 5 Fehlern in Folge antwortet der Proxy 30 Sekunden lang sofort mit `503` und `Retry-After: 30`, ohne das Modul zu fragen. Danach lässt er eine einzelne Anfrage als Probe durch: Gelingt sie, ist alles wieder normal, sonst folgen weitere 30 Sekunden.
- Jedes Modul hat seine eigenen Verbindungen. Ein hängendes Modul bremst weder andere Module noch den Kern.
- Die Fehlerseiten sind Deutsch und Englisch, ohne Skripte und Styles (CSP `default-src 'none'`).
- Ins Log kommen nur Modul-ID, Statuscode und Zustand des Breakers (`open`, `half-open`, `closed`), nie Pfade, Querys, Cookies oder Adressen.

## Restrisiko: dieselbe Origin

**Modul-JavaScript läuft auf derselben Origin wie die Oberfläche des Kerns.** Das hat der Maintainer am 2026-10-24 bewusst so entschieden, wie Home Assistant es für Add-ons tut. Die Folgen:

- Ein Modul kann mit der Sitzung des angemeldeten Nutzers die API des Kerns aufrufen, mit allen Rechten dieses Nutzers. Die Prüfung von `Origin` lässt das durch, denn die Origin ist dieselbe.
- Es kann Kern-Seiten mit `window.open` öffnen und in sie schreiben, den Web Storage der Kern-Oberfläche lesen und andere Module unter `/m/<andere>/` aufrufen.

**Deshalb nur vertrauenswürdige Module installieren:** aus dem Repository des Projekts, geprüft. Das gehört auch in die Installationshinweise jedes Moduls.

Was das Risiko mindert, aber nicht beseitigt:

- Das Sitzungs-Cookie ist `HttpOnly` und wird aus Anfragen an das Modul entfernt.
- Modul-Cookies gelten nur unter `/m/<id>/`, Kern-Cookie-Namen kann ein Modul nicht setzen.
- Die Proxy-CSP sperrt `fetch`, XHR, Worker und Formulare außerhalb von `/m/<id>/`. Über `window.open` auf eine Kern-Seite lässt sie sich umgehen. Sie hält also nur plumpe Versuche und XSS mit Standard-Payload auf.
- Ohne `Service-Worker-Allowed` kann kein Service Worker für `/` entstehen.
- Kern-Seiten haben `X-Frame-Options: DENY`, ein Modul kann sie nicht einbetten.

Untauglich sind `CSP: sandbox` (ohne `allow-same-origin` gingen Cookies, `localStorage` und die Sitzung nach der Anmeldung verloren, mit `allow-same-origin` schützt es nicht mehr) und eine Prüfung von `Referer` oder `Sec-Fetch-Site` im Kern (bei gleicher Origin `same-origin`, den `Referer` steuert das Skript selbst). Beseitigen lässt sich das Risiko erst mit einem späteren Subdomain-Modus (`<id>.verein.example`).

## Kommandozeile

Wie `vos-core oidc-client` auf dem Server als Eigentümer der Datenbank:

```sh
sudo -u vereinos vos-core ingress set imkerei --upstream http://imkerei:3000
sudo -u vereinos vos-core ingress set imkerei --upstream unix:/run/vereinos/ingress/imkerei.sock
vos-core ingress list            # ID, Pfad, Upstream, letzte Änderung
vos-core ingress remove imkerei
```

- `--upstream` ist `http://<host>:<port>` ohne Pfad, Query und Zugangsdaten oder `unix:<absoluter Pfad>` (höchstens 103 Byte). Wie die Adresse im Betrieb entsteht, regelt ein späterer Ausbau des Supervisors.
- `set` legt den Eintrag an oder ersetzt ihn und erinnert an den Neustart. `oidc-client remove` löscht den Eintrag mit.
- `set` und `remove` schreiben ins Prüfprotokoll: `ingress.set` bzw. `ingress.remove`, Akteur `system/cli`, Ziel `module/<id>`, ohne den Upstream. Sie brauchen dafür die vorhandene `core.key`, `list` nicht.
- Exit-Codes: `0` Erfolg, `1` Datenbankfehler, `2` falscher Aufruf, Modul nicht als OIDC-Client registriert, Manifest ohne `ingress`, ungültiger Upstream, kein Eintrag bei `remove`, fehlende `core.key` oder falscher Benutzer.

## Daten

Tabelle `module_ingress` (Migration `0015_module_ingress.sql`): Modul-ID, Upstream, Zeitpunkte von Anlage und letzter Änderung. Sie enthält keine personenbezogenen Daten und braucht keine Löschfrist. Einen HTTP-Endpunkt zum Ändern gibt es nicht.
