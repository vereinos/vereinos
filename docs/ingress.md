# Modul-Oberflächen unter eigener Subdomain (Ingress)

Module haben eine eigene Oberfläche, laufen aber nur im internen Netz. Der Kern reicht sie unter einer Subdomain seiner eigenen Adresse weiter: Ist `public_url` `https://verein.example`, öffnet sich die Imkerei unter `https://imkerei.verein.example`, lokal unter `http://imkerei.localhost:8300`. Vorbild ist der Ingress von Home Assistant (Issue #15), die Trennung der Origins je App übernehmen wir von Sandstorm.

## Warum eine Subdomain

- **Gleiche Site:** `verein.example` und `imkerei.verein.example` haben dieselbe registrierbare Domain. Beim Sprung vom Modul zu `/oidc/authorize` schickt der Browser das Sitzungs-Cookie des Kerns (`SameSite=Strict`) mit. Die Anmeldung am Modul klappt ohne zweite Anmeldung, auch mit `prompt=none` (siehe [Anmeldung an Modulen](module-anmeldung.md)).
- **Andere Origin:** Modul-JavaScript kommt nicht an Sitzung, Web Storage und Seiten des Kerns.
  - Das Sitzungs-Cookie ist host-only (`Path=/`, kein `Domain`, unter HTTPS `__Host-vos_session`). Eine Subdomain sieht es nicht und kann es nicht überschreiben.
  - Schreibende Anfragen an die Kern-API mit fremdem `Origin` lehnt der Kern ab (CSRF-Prüfung), lesende verhindert der Browser (kein CORS).
- Jedes Modul hat seine eigene Origin, Module sind also auch voneinander getrennt.

## Wer eine Oberfläche bekommt

Nur Module, die als OIDC-Client registriert sind (`vos-core oidc-client set`) und in ihrem Manifest `ingress` angeben. Die Modul-ID ist das erste Label des Hostnamens. Wo der Kern das Modul erreicht, trägt die Administration mit `vos-core ingress set` ein (siehe [unten](#kommandozeile)). Der Kern liest die Einträge beim Start, Änderungen gelten nach einem Neustart von `vos-core`.

## Betrieb: DNS und vorgelagerter Proxy

- **DNS:** Jeder Modul-Host muss auf den Server zeigen. Empfohlen ist ein Wildcard-Eintrag `*.verein.example` neben `verein.example`, sonst je Modul ein eigener Eintrag. Unter `localhost` lösen Browser `*.localhost` von selbst auf.
- **Zertifikate:** Ein Wildcard-Zertifikat ist nicht nötig. Die Zertifikate je Host holt später der Kern selbst (eigener Ausbau). Bis dahin muss der vorgelagerte Proxy auch für die Modul-Hosts ein Zertifikat haben. Die Liste der Hosts liefert `ingress.Hosts` (Kern-Host plus `<id>.<kern-host>` aller Einträge), sie gilt sofort, auch ohne Neustart.
- **Vorgelagerter Proxy:** Er muss alle Modul-Hosts an den Kern weiterreichen und dabei den `Host`-Header **unverändert** lassen. Der Kern entscheidet nur nach `Host`, nie nach `X-Forwarded-Host`. Bei Caddy etwa `verein.example, *.verein.example { reverse_proxy 127.0.0.1:8300 }`, bei nginx `proxy_set_header Host $host;`.
- `public_url` mit IP-Adresse hat keine Subdomains, dort gibt es keine Modul-Oberflächen. Der Kern lehnt eine IP-Adresse dort ohnehin ab (siehe [Konfiguration](konfiguration.md#öffentliche-adresse)).

## Wie der Kern eine Anfrage zuordnet

- `<id>.<kern-host>` mit Eintrag geht an das Modul. Groß- und Kleinschreibung zählen nicht, ein Punkt am Ende auch nicht. Der Port muss der von `public_url` sein (fehlt er im `Host`, gilt der Standard-Port des Schemas).
- Jede andere Subdomain des Kern-Hosts (unbekanntes Modul, `a.imkerei.verein.example`) bekommt `404` mit einer schlichten Seite, nie die Oberfläche des Kerns.
- Alle anderen Hosts, auch der Kern-Host selbst, gehen unverändert an den Kern.
- `GET /` am Modul-Host leitet mit `302` auf `ingress.path` aus dem Manifest weiter, wenn dieser nicht `/` ist.
- Pfade gehen unverändert weiter, ohne Präfix. Vorher bereinigt der Proxy sie (`.`, `..`, doppelte `/`, `\` als `/`).

## Was das Modul bekommt

- Die Pflicht-Endpunkte `/vos` und `/vos/*` jedes Moduls sind nur für den Kern da. Von außen antwortet der Proxy darauf ohne Rücksicht auf Groß- und Kleinschreibung mit `404` und fragt das Modul nicht.
- `Host` bleibt der Modul-Host, etwa `imkerei.verein.example`.
- `X-Forwarded-For` mit der Adresse des Browsers (so wie der Kern sie bestimmt, siehe [Reverse-Proxy](konfiguration.md#reverse-proxy)), `X-Forwarded-Proto` aus `public_url` und `X-Forwarded-Host` (der Modul-Host). Mitgeschickte `Forwarded`, `X-Forwarded-*` und `X-Real-IP` verwirft der Proxy vorher.
- Keine Angaben zur Person: Wer angemeldet ist, erfährt das Modul nur über OIDC.
- Cookies ohne die des Kerns: Alles mit `vos_`, `__Host-` oder `__Secure-` am Anfang des Namens (ohne Rücksicht auf Groß- und Kleinschreibung) entfernt der Proxy, falls ein Browser sie doch mitschickt. Bleibt nichts übrig, fehlt der `Cookie`-Header ganz.
- Höchstens 10 MiB Anfrage-Body, sonst `413`. WebSockets (`Connection: Upgrade`) gehen noch nicht und ergeben `501`.

## Was der Browser bekommt

- **Cookies des Moduls:** Namen, die ohne Rücksicht auf Groß- und Kleinschreibung mit `vos_`, `__Host-vos_` oder `__Secure-vos_` beginnen, verwirft der Proxy. Das ist der Namensraum des Kerns. Bei allen anderen fällt `Domain` weg: Sie gelten nur für den Modul-Host, ein Modul kann also keine Cookies auf `verein.example` setzen (Cookie-Tossing). `Path` bleibt, wie das Modul ihn setzt.
- **Immer gesetzt:** `X-Content-Type-Options: nosniff` und `X-Frame-Options: DENY`.
- **Standard, wenn das Modul nichts setzt:** `Content-Security-Policy: default-src 'self'; frame-ancestors 'none'` und `Referrer-Policy: no-referrer`. Eine CSP des Moduls bleibt unverändert.
- **Verworfen** werden `Clear-Site-Data` (mit `"cookies"` würde es die Cookies der ganzen Site löschen, also auch die Sitzung des Kerns) und `Strict-Transport-Security` (das gehört dem Betreiber).
- Die Sicherheits-Header der Kern-Oberfläche landen nicht auf Antworten des Moduls.

## Zeitlimits und Störungen

- Verbindungsaufbau höchstens 2 Sekunden, Antwort-Header nach höchstens 15 Sekunden, die ganze Anfrage höchstens 30 Sekunden (wie `WriteTimeout` des Kerns). Leerlauf-Verbindungen bleiben höchstens 90 Sekunden offen, je Modul höchstens 8.
- Ist das Modul nicht erreichbar, antwortet der Proxy mit `502`, antwortet es zu langsam, mit `504`.
- **Circuit-Breaker je Modul** (nur im Arbeitsspeicher):
  - Verbindungsfehler, Zeitüberschreitungen und die Statuscodes `502`, `503` und `504` zählen als Fehler.
  - Nach 5 Fehlern in Folge antwortet der Proxy 30 Sekunden lang sofort mit `503` und `Retry-After: 30`, ohne das Modul zu fragen.
  - Danach lässt er eine einzelne Anfrage als Probe durch. Gelingt sie, ist alles wieder normal, sonst folgen weitere 30 Sekunden.
- Jedes Modul hat seine eigenen Verbindungen. Ein hängendes Modul bremst weder andere Module noch den Kern.
- Die Fehlerseiten sind Deutsch und Englisch, ohne Skripte und Styles (CSP `default-src 'none'`).
- Ins Log kommen nur Modul-ID, Statuscode und Zustand des Breakers (`open`, `half-open`, `closed`), nie Pfade, Querys, Cookies oder Adressen.

## Grenzen und Restrisiko

- **Kein Login-Gate:** Jeder Endpunkt eines Moduls ist von außen erreichbar. Die Module prüfen selbst über OIDC, wer angemeldet ist.
- **Dieselbe Site:** Ein Modul könnte Cookies auf die Eltern-Domain setzen. Das verhindern das Entfernen von `Domain` und die Präfixe `__Host-` beim Sitzungs-Cookie. Unter `http://localhost` gibt es kein `__Host-`, das betrifft nur die Entwicklung.
- Keine WebSockets, kein Pfad-Modus (`/m/<id>/`) für Instanzen ohne eigene Domain, kein Neuladen der Zuordnung ohne Neustart.

## Kommandozeile

Wie `vos-core oidc-client` auf dem Server als Eigentümer der Datenbank:

```sh
sudo -u vereinos vos-core ingress set imkerei --upstream http://imkerei:3000
sudo -u vereinos vos-core ingress set imkerei --upstream unix:/run/vereinos/ingress/imkerei.sock
vos-core ingress list            # ID, Adresse im Browser, Upstream, letzte Änderung
vos-core ingress remove imkerei
```

- `--upstream` ist `http://<host>:<port>` ohne Pfad, Query und Zugangsdaten oder `unix:<absoluter Pfad>` (höchstens 103 Byte). Wie die Adresse im Betrieb entsteht, regelt ein späterer Ausbau des Supervisors.
- `set` legt den Eintrag an oder ersetzt ihn, nennt die Adresse des Moduls und erinnert an den Neustart. `oidc-client remove` löscht den Eintrag mit.
- `set` und `remove` schreiben ins Prüfprotokoll: `ingress.set` bzw. `ingress.remove`, Akteur `system/cli`, Ziel `module/<id>`, ohne den Upstream. Sie brauchen dafür die vorhandene `core.key`, `list` nicht.
- Exit-Codes: `0` Erfolg, `1` Datenbankfehler, `2` falscher Aufruf, Modul nicht als OIDC-Client registriert, Manifest ohne `ingress`, ungültiger Upstream, eine ID, die kein DNS-Label ist (endet auf `-`), `public_url` mit IP-Adresse, kein Eintrag bei `remove`, fehlende `core.key` oder falscher Benutzer.

## Daten

Tabelle `module_ingress` (Migration `0015_module_ingress.sql`): Modul-ID, Upstream, Zeitpunkte von Anlage und letzter Änderung. Sie enthält keine personenbezogenen Daten und braucht keine Löschfrist. Einen HTTP-Endpunkt zum Ändern gibt es nicht.
