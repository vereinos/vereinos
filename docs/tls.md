# TLS mit automatischen Zertifikaten (ACME)

Auf einem VPS braucht VereinOS keinen eigenen Reverse-Proxy. Mit `"tls": "acme"` lauscht der Kern selbst auf Port 80 und 443. Er holt die Zertifikate für den Kern-Host und für jeden Modul-Host (`<id>-<zufall>.<kern-host>`, siehe [Ingress](ingress.md)) bei Let's Encrypt und erneuert sie. Hinter einem eigenen Proxy bleibt es bei `"tls": "off"`, dort ändert sich nichts.

Vorbild sind die Zustände und Wiederholungen von Caddy/certmagic und der Probelauf von `certbot --dry-run`. Der Kern nutzt dafür nur das ACME-Client-Paket `golang.org/x/crypto/acme`.

## Einrichten

> **Standard und Debian-Paket:** Die Programmdatei `vos-core` startet ohne Konfiguration mit `"tls": "off"` (für Entwicklung und Betrieb hinter einem Proxy). Auch das Debian-Paket setzt `tls` nicht von selbst: Ohne Domain würde `"tls": "acme"` den Start verhindern. ACME schaltet erst `install.sh --domain verein.example` ein, das die Schritte 3 und 4 erledigt (siehe [Installation](installation.md)); die systemd-Unit mit `CAP_NET_BIND_SERVICE` bringt das Paket mit. **DNS (1) und Firewall (2) bleiben immer Sache der Administration**, das kann kein Paket übernehmen. Ohne Paket gelten alle Schritte von Hand.

1. **DNS:** `verein.example` und `*.verein.example` zeigen (A und/oder AAAA) auf den Server. Gibt es einen AAAA-Eintrag, muss auch IPv6 bis zum Server durchgehen. Let's Encrypt fragt bevorzugt über IPv6.
2. **Firewall:** Port 80 und 443 (TCP) von außen offen, auch in der Firewall im Kundenmenü des Anbieters. Port 80 bleibt dauerhaft nötig: Let's Encrypt prüft dort bei jeder Erneuerung.
3. **Konfiguration** `/etc/vereinos/core.json`:

   ```json
   {
     "public_url": "https://verein.example",
     "tls": "acme"
   }
   ```

   Ohne Texteditor (prüft den Wert, legt die Datei an, wenn sie fehlt):

   ```sh
   sudo vos-core config set public_url https://verein.example
   sudo vos-core config set tls acme
   ```

   `addr` bleibt dabei ungesetzt (`sudo vos-core config unset addr`). Weitere Schlüssel (`tls_http_addr`, `tls_https_addr`, `acme_directory_url`) stehen in [Konfiguration](konfiguration.md#einstellungen).
4. **Dienst** ohne root, nur mit dem Sonderrecht `CAP_NET_BIND_SERVICE` (die Unit des Pakets: [`packaging/systemd/vos-core.service`](../packaging/systemd/vos-core.service), Erklärung in [Konfiguration](konfiguration.md#tls-mit-acme-und-systemd)), dann starten (`sudo systemctl restart vos-core`). Läuft auf dem Server schon ein anderer Webserver (Apache, nginx), braucht er Port 80 und 443 selbst: Dann VereinOS mit `"tls": "off"` hinter ihm betreiben, das richtet `install.sh` auf Nachfrage ein (siehe [Installation, Hinter Apache oder nginx](installation.md#hinter-apache-oder-nginx)), oder ihn abschalten (siehe [Fehlersuche](#fehlersuche)).
5. **Prüfen:** `sudo -u vereinos vos-core tls status`, oder ohne Terminal in der Oberfläche unter Einstellungen → „Domain und Zertifikate“ (siehe [In der Oberfläche](#in-der-oberfläche)). Nach ein bis zwei Minuten steht der Kern-Host auf `valid`. Bleibt er auf `pending`, steht die Ursache in der Spalte `REASON` und als Hinweis unter der Tabelle; Abhilfe in der [Fehlersuche](#fehlersuche).

Mit `"tls": "acme"` gelten die [Nutzungsbedingungen von Let's Encrypt](https://letsencrypt.org/repository/) als angenommen. Das Konto bei Let's Encrypt hat keine Kontakt-E-Mail.

## Ablauf

Let's Encrypt stellt ein Zertifikat erst aus, wenn der Server beweist, dass er den Namen kontrolliert. Der Kern nutzt dafür **HTTP-01**: Let's Encrypt ruft eine Zufallsadresse unter `http://<host>/.well-known/acme-challenge/` auf, und der Kern antwortet mit dem verabredeten Wert. Für jeden Host gilt:

1. **Selbsttest (`Check`):** Der Kern löst den Host auf. Für **jede** A- und AAAA-Adresse ruft er `http://<adresse>:80/.well-known/acme-challenge/<zufall>` mit `Host: <host>` auf und erwartet einen Wert, den er gerade selbst erzeugt hat. Das zeigt: Das DNS zeigt auf diesen Kern, und Port 80 antwortet. Let's Encrypt wird dabei nicht gefragt. Zeitlimit 15 Sekunden, Weiterleitungen werden nicht verfolgt.
2. **Probelauf:** Hat der Host noch kein gültiges Zertifikat und ist `acme_directory_url` die Produktion von Let's Encrypt, läuft zuerst eine Autorisierung (HTTP-01) gegen **Let's Encrypt Staging**, mit eigenem Staging-Konto. Nur das prüft wirklich „von außen“. So fällt etwa eine Firewall beim Anbieter auf, ohne dass die Produktion einen Fehlversuch zählt.
3. **Bestellung:** ein Zertifikat je Host (keine Sammlung mehrerer Namen), Schlüssel ECDSA P-256. Ein Fehler betrifft so nur diesen Host, und ein neues Modul ändert die Zertifikate der anderen nicht.
4. **Erneuerung:** beim Start und dann alle 12 Stunden mit einem Zufallsversatz bis zu einer Stunde. Erneuert wird, sobald weniger als ein Drittel der Laufzeit übrig ist (bei 90 Tagen nach 60 Tagen). Vorher läuft der Selbsttest, aber kein Probelauf.
5. **Hosts:** Der Kern liest die Liste beim Start und alle 5 Minuten aus der Datenbank (Kern-Host und alle Modul-Hosts aus `vos-core ingress`). Ein neues Modul bekommt sein Zertifikat deshalb meist schon, bevor der Kern für `ingress set` neu startet. Ein Host, der nicht mehr in der Liste steht, wird nicht mehr ausgeliefert und nicht erneuert, seine Zeilen löscht der nächste Abgleich.

Die Hosts arbeitet der Kern nacheinander ab, ein Versuch dauert höchstens 3 Minuten. Bei vielen neuen Modul-Hosts auf einmal kann es deshalb etwas dauern, bis alle `valid` sind.

Der Kern bestellt **nie** während eines TLS-Handshakes. Er liefert nur Zertifikate aus dem Speicher für bekannte Hosts aus. Für unbekannte Namen und für Hosts, deren Zertifikat noch aussteht, scheitert der Handshake.

**Port 80** beantwortet nur offene Tokens (von Let's Encrypt oder vom Selbsttest) bekannter Hosts. Alles andere bekommt für bekannte Hosts `308` auf `https://<host><pfad>`, für unbekannte Hosts `404`. Inhalte gibt es dort nicht.

**Port 443** setzt auf jeder Antwort, auch der Module, `Strict-Transport-Security: max-age=31536000` (ohne `includeSubDomains` und ohne `preload`). Ein eigenes HSTS der Module verwirft der Kern.

## Zustände und Gründe

`vos-core tls status` zeigt je Host Zustand, Grund, Ablauf des Zertifikats und nächsten Versuch, darunter zu jedem Problem einen kurzen Hinweis mit Abhilfe:

```
HOST                             STATE    REASON       VALID UNTIL                        NEXT ATTEMPT
imkerei-k7m2qx9a.verein.example  pending  dns_missing  -                                  2026-10-24T10:05:00Z (in 5 min)
verein.example                   valid    ok           2027-01-22T09:00:00Z (in 90 days)  -

imkerei-k7m2qx9a.verein.example: The host has no A or AAAA record. …
More: docs/tls.md#fehlersuche
```

`status` zeigt den Stand in der Datenbank, so wie ihn der laufende Kern bei seinem letzten Versuch geschrieben hat. Läuft der Kern nicht, ändert sich daran nichts.

### Zustände

| Zustand | Bedeutung |
|---------|-----------|
| `pending` | Noch kein Zertifikat, ein Versuch ist geplant (`NEXT ATTEMPT`). Ohne Grund wartet der Host auf den ersten Versuch (innerhalb einer Minute). |
| `valid` | Zertifikat vorhanden. Bei einer gescheiterten Erneuerung steht ein Grund und ein nächster Versuch dabei, das alte Zertifikat gilt bis `VALID UNTIL`. |
| `paused` | Drei Fehlversuche bei Let's Encrypt in Folge. Kein automatischer Versuch mehr. Reihenfolge: **erst die Ursache beheben** (der Grund steht in `REASON`, Abhilfe unten), **dann** `sudo -u vereinos vos-core tls retry <host>`. Ein noch gültiges Zertifikat wird weiter ausgeliefert. |

### Gründe beim Selbsttest

Diese Gründe stellt der Kern selbst fest, ohne Let's Encrypt zu fragen. Wartezeit: 5 min, 15 min, 1 h, danach stündlich, ohne Pause.

| Grund | Bedeutung |
|-------|-----------|
| `ok` | Alles in Ordnung: Selbsttest bestanden und Zertifikat bestellt bzw. erneuert. |
| `dns_missing` | Der Host hat keinen A- oder AAAA-Eintrag. |
| `dns_other_host` | Mindestens eine Adresse des Hosts führt nicht zu diesem Kern: Dort antwortet ein anderer Server, oder ein Server antwortet mit etwas anderem als dem Prüfwert, etwa mit einer Parkseite des Domain-Anbieters oder einem Status ungleich 200. |
| `port80_unreachable` | Auf Port 80 einer Adresse antwortet niemand (Verbindung abgelehnt, keine Route). |
| `timeout` | DNS oder Port 80 antworten nicht innerhalb des Zeitlimits. |
| `not_public` | Nur beim Selbsttest aus der Oberfläche (siehe [In der Oberfläche](#in-der-oberfläche)): Der Name löst zu einer Adresse auf, die aus dem Internet nicht erreichbar ist (Loopback, privat, link-local, ULA `fc00::/7`, Carrier-NAT `100.64.0.0/10`, Multicast, unspezifiziert). Dann wird nichts geprüft. Der Kern selbst nutzt den Grund bei seinen eigenen Versuchen nicht. |

### Gründe bei Let's Encrypt

Diese Gründe entstehen erst nach bestandenem Selbsttest. Wartezeit: 1 h, 6 h, beim dritten Fehler in Folge `paused`.

| Grund | Bedeutung |
|-------|-----------|
| `staging_failed` | Der Probelauf bei Let's Encrypt Staging ist gescheitert. Die Produktion wurde nicht gefragt. |
| `acme_failed` | Die Bestellung bei Let's Encrypt ist gescheitert, obwohl Selbsttest (und Probelauf) bestanden sind. |
| `store_failed` | Let's Encrypt hat das Konto angelegt oder das Zertifikat ausgestellt, aber `core.db` konnte es nicht speichern. Das Zertifikat wird bis zum nächsten Neustart aus dem Speicher ausgeliefert. Zählt wie ein Fehler bei Let's Encrypt, damit nicht jede Minute neu bestellt wird. |
| `budget` | Das Budget des Kontos ist aufgebraucht, die Bestellung wurde nicht abgeschickt. Kein Fehler, keine Pause: Der Kern versucht es selbst, sobald wieder Budget frei ist (`NEXT ATTEMPT`). |

**Budget je Konto:** höchstens 10 neue Bestellungen pro Stunde, 40 neue Zertifikate in 7 Tagen und 3 neue Konten in 3 Stunden. Das liegt unter den Grenzen von Let's Encrypt (300 Bestellungen in 3 Stunden, 50 Zertifikate je Domain in 7 Tagen, 10 Konten je IP-Adresse in 3 Stunden).

Wartezeiten, Pause und Budget stehen in der Datenbank. Nach einem Neustart bestellt der Kern also nicht sofort wieder. Kann der Kern auch das nicht speichern, hält er den Host für mindestens eine Stunde im Speicher zurück.

## Fehlersuche

Die Hinweise unter `vos-core tls status` sind die Kurzform dieser Tabellen.

### Beim Start

| Meldung | Abhilfe |
|---------|---------|
| `permission denied … CAP_NET_BIND_SERVICE` | Unter Linux darf nur root Ports unter 1024 öffnen, oder ein Programm mit dem einzelnen Sonderrecht (Capability) `CAP_NET_BIND_SERVICE`. Das Recht in der systemd-Unit eintragen wie in [Konfiguration](konfiguration.md#tls-mit-acme-und-systemd), den Kern nicht als root starten. |
| `port 80 is already in use` (bzw. 443) | Ein anderes Programm, meist ein Webserver wie Apache oder nginx, belegt den Port. `sudo ss -ltnp 'sport = :80'` (bzw. `:443`) zeigt, welches. Dauerhaft abschalten, z. B. `sudo systemctl disable --now apache2` oder `… nginx`, dann den Kern neu starten. Soll der andere Webserver bleiben, ist `"tls": "off"` mit ihm als Reverse-Proxy der richtige Weg ([Hinter Apache oder nginx](installation.md#hinter-apache-oder-nginx)). |
| Exit-Code 2 mit `public_url`, `addr` oder `tls` | Konfiguration korrigieren, die Meldung nennt je Problem den Schlüssel und die Quelle (Datei oder Umgebungsvariable). |

### Gründe beim Selbsttest

| Grund | Abhilfe |
|-------|---------|
| `dns_missing` | DNS-Eintrag beim Domain-Anbieter anlegen, mit `dig +short verein.example A` und `… AAAA` prüfen. Für Modul-Hosts braucht es den Wildcard-Eintrag `*.verein.example`. Neue Einträge brauchen manchmal bis zu einer Stunde. |
| `dns_other_host` | Eine Adresse zeigt auf einen **anderen Server**, oder dort antwortet etwas anderes, etwa eine **Parkseite** des Domain-Anbieters oder ein Server mit Status ungleich 200. Oft ist es ein alter AAAA-Eintrag. Alle Adressen aus `dig +short` müssen zu diesem Server gehören; falsche Einträge löschen. |
| `port80_unreachable` | Port 80 (TCP) in der Firewall öffnen, auch im Kundenmenü des Anbieters. `sudo ss -ltnp 'sport = :80'` zeigt, ob `vos-core` lauscht oder ein anderes Programm. |
| `timeout` | Wie oben. Schluckt eine Firewall Pakete ohne Antwort? Manche Anbieter lassen den Server seine eigene öffentliche Adresse nicht erreichen (Hairpin-NAT: Der Server kommt über seine öffentliche Adresse nicht bei sich selbst an). Dann scheitert nur der Selbsttest, obwohl Let's Encrypt durchkäme. Abhilfe beim Anbieter erfragen oder dort, wo der Server sich selbst auflöst, die öffentliche Adresse eintragen. |
| `not_public` | Den A- oder AAAA-Eintrag beim Anbieter auf die öffentliche Adresse des Servers stellen. Steht dort `127.0.1.1` oder eine andere lokale Adresse, kommt sie meist aus `/etc/hosts` des Servers (Debian trägt den eigenen Namen dort ein): Der Selbsttest fragt den Resolver des Servers, der `/etc/hosts` zuerst liest. Dann den Namen dort entfernen oder auf die öffentliche Adresse setzen. Nicht öffentlich sind neben lokalen und privaten Adressen auch CGNAT (`100.64.0.0/10`), Multicast, reservierte, Benchmark- und Dokumentationsnetze (z. B. `198.18.0.0/15`, `240.0.0.0/4`, `192.0.2.0/24`, `2001:db8::/32`, `3fff::/20`) sowie IPv6-Sonderbereiche (Site-Local, Discard, Dummy-Präfix `100:0:0:1::/64`, SRv6-SIDs `5f00::/16`, Teredo, ORCHIDv2, IPv4-kompatibel, NAT64 Local-Use); NAT64 (`64:ff9b::/96`) und 6to4 (`2002::/16`) zählen nur, wenn die eingebettete IPv4-Adresse öffentlich ist. |

### Gründe bei Let's Encrypt

| Grund | Abhilfe |
|-------|---------|
| `staging_failed` | Let's Encrypt erreicht Port 80 nicht von außen: Firewall beim Anbieter, IPv6 ohne Route bis zum Server, oder ein CAA-Eintrag ohne `letsencrypt.org` (ein CAA-Eintrag im DNS legt fest, welche Stellen Zertifikate für die Domain ausstellen dürfen; prüfen mit `dig +short verein.example CAA`). |
| `acme_failed` | Häufige Ursachen: CAA-Eintrag ohne `letsencrypt.org` (wie oben), eine Grenze von Let's Encrypt erreicht (dann einige Stunden warten), falsche Uhrzeit des Servers (`timedatectl` muss „synchronized: yes“ zeigen), Port 80 nur von außen gesperrt. |
| `store_failed` | Freien Speicherplatz (`df -h`) und die Rechte des Datenverzeichnisses prüfen. Das Log des Kerns nennt den Datenbankfehler. |
| `budget` | Nichts tun. Zu viele Bestellungen in kurzer Zeit, etwa nach vielen neuen Modulen; der Kern versucht es selbst zur Zeit in `NEXT ATTEMPT`. |
| Zustand `paused` | Erst die Ursache nach dem Grund in `REASON` beheben, dann `sudo -u vereinos vos-core tls retry <host>` (oder ohne Host für alle). Ohne Behebung scheitert der nächste Versuch wieder. |

### Sonstiges

| Symptom | Abhilfe |
|---------|---------|
| Browser meldet Zertifikatsfehler für einen Modul-Host | `vos-core tls status` zeigt, ob der Host schon `valid` ist. Neue Modul-Hosts erscheinen spätestens 5 Minuten nach `ingress set`. |
| `status` ändert sich nicht | `status` zeigt die Datenbank. Läuft der Kern (`systemctl status vereinos`)? |

Die Logs enthalten zu Hosts nur Host, Zustand und Grund-Code, keine Client-Adressen, Anfragepfade, Tokens oder Schlüssel. Gescheiterte TLS-Handshakes (etwa von Scannern) und Meldungen, die Bytes einer Anfrage zitieren, schreibt der Kern nicht ins Log; in anderen Meldungen des HTTP-Servers ersetzt er jede IP-Adresse durch `<client>`. Ein Absturzbericht (Stacktrace) kann Quelltextpfade des Programms enthalten, aber keine Daten von Anfragen.

## In der Oberfläche

Statt `vos-core tls status` im Terminal zeigt der Schritt „Domain“ des Einrichtungsassistenten (und später Verwaltung → Verein → „Domain und Zertifikate“, `/verwaltung/verein/domain`) dasselbe in Alltagssprache. Er braucht das Recht `core.system.read` (Standard: `admin`, siehe [Rollen](rollen.md)) und ändert nichts: `tls`, `public_url` und Ports bleiben Sache der Konfiguration.

- **Soll-Einträge:** A für `<host>` und `*.<host>` je öffentlicher IPv4-Adresse des Servers, AAAA je öffentlicher IPv6-Adresse, mit „Kopieren“. Die Adressen kommen nur von den eigenen Netzwerkschnittstellen (öffentlich im Sinne von `not_public` oben), kein externer Dienst wird gefragt. Steht auf keiner Schnittstelle eine öffentliche IPv4-Adresse (NAT), sagt der Schritt, dass die IP aus dem Kundenmenü des Anbieters kommt. Ist der Host von `public_url` eine IP-Adresse, erklärt er, dass Module und TLS eine Domain brauchen, und zeigt die Schritte dorthin (Domain besorgen, zwei A-Einträge, `sudo vos-core config set public_url https://<domain>`, `sudo systemctl restart vos-core`). Texteditor und JSON kommen in den Schritten nicht vor: `vos-core config` prüft den Wert wie ein Start (siehe [Konfiguration](konfiguration.md#ändern-ohne-texteditor)). Die Schritte sagen auch, was das Terminal ist, dass `sudo` das Passwort beim Tippen nicht zeigt und dass man sie an die Person weitergeben kann, die den Server betreut.
- **Prüfung** beim Öffnen und auf Knopfdruck, nie in Intervallen: der Host und ein Zufallsname `<12 Zeichen a-z0-9>.<host>` für den `*`-Eintrag. Mit `"tls": "acme"` wie der Selbsttest oben, aber nur über öffentliche Adressen (`not_public` sonst). Mit `"tls": "off"` nur DNS, ohne Port 80: `dns_other_host` heißt dann, eine Adresse gehört nicht zu den eigenen Schnittstellen (verglichen je Adressfamilie, für die der Server eine eigene öffentliche Adresse hat). Hinter einem eigenen Proxy ist das richtig.
- **Zertifikate:** aktiv (Kern-Host `valid`), wartet auf Zertifikat (je Host Zustand, Grund und nächster Versuch), pausiert (Kern-Host `paused`: erst Ursache beheben, dann `tls retry`, der Befehl steht zum Kopieren da) oder ausgeschaltet (`"tls": "off"`, mit den Schritten zum Einschalten wie unter [Einrichten](#einrichten)). Die Oberfläche verlinkt dafür nicht auf diese Doku; Anbieter-Hilfeseiten sind die einzigen externen Links.
- **Begrenzung** (im Speicher, ein Neustart setzt sie zurück): immer nur eine Prüfung gleichzeitig (sonst `429 busy`), je Konto höchstens eine in 10 Sekunden, insgesamt höchstens 60 in der Stunde (`429 rate_limited`), jeweils mit `Retry-After`. Die Oberfläche sperrt den Knopf so lange und nennt längere Wartezeiten in Minuten mit Uhrzeit.
- **Daten:** Ergebnisse werden nicht gespeichert, das Prüfprotokoll bekommt keinen Eintrag (es wird nur gelesen). Adressen und Hostnamen stehen nur in der Antwort an Berechtigte; das Log enthält je Prüfung nur Modus und Grund-Codes.

| Aufruf | Antwort |
|--------|---------|
| `GET /api/v1/setup/domain` | `200 {"host", "host_is_ip", "tls": "acme" \| "off", "addrs": {"v4": […], "v6": […]}, "records": [{"type", "name", "value"}], "hosts": [{"host", "state", "reason", "valid_until", "next_attempt"}]}`, ohne Netzzugriff; `hosts` ist bei `"tls": "off"` leer |
| `GET /api/v1/modules/{id}/address` | `200 {"tls": "acme" \| "off", "state": "ready" \| "waiting" \| "paused"}` für den Fertig-Dialog nach dem Hinzufügen eines Moduls: `ready` mit `"tls": "off"`, ohne Modul-Adresse oder mit gültigem Zertifikat des Modul-Hosts (auch wenn er pausiert ist), `paused` bei pausiertem Host ohne Zertifikat, sonst `waiting` (`pending` oder noch nicht in `tls_hosts`). Ohne Host, Grund und Zeiten. `404 not_found` für ein nicht registriertes Modul. Braucht `core.modules.manage` |
| `POST /api/v1/setup/domain/check` mit `{}` | `200 {"mode": "http" \| "dns", "host": {"reason", "addrs"}, "wildcard": {"reason", "addrs"}}`; der Zufallsname kommt nicht zurück. `409 host_is_ip`, `429 busy` oder `rate_limited` mit `Retry-After` |

Die beiden `setup/domain`-Aufrufe brauchen `core.system.read` (`401 unauthenticated`, `403 forbidden`) und antworten mit `Cache-Control: no-store`. `POST` verlangt `Content-Type: application/json` (`415`, schützt vor CSRF) und genau `{}` (`400 invalid_body`).

Der Fertig-Dialog nach dem Hinzufügen eines Moduls fragt `GET /api/v1/modules/{id}/address` alle 5 Sekunden ab, höchstens 10 Minuten lang und nur solange er offen ist. Bis `ready` sind „Öffnen“ und „Einstellungen jetzt vornehmen“ gesperrt, weil der Browser ohne Zertifikat nur eine Fehlerseite zeigt (der Kern liest neue Hosts alle 5 Minuten, siehe [Ablauf](#ablauf), Punkt 5). Ob der Assistent vorher darauf hinweist, sagt `"address_wait"` in `GET /api/v1/modules/catalog` (`true` genau bei `"tls": "acme"`). Die Abfrage schreibt nichts und keine Logzeile.

## Befehle

```sh
sudo -u vereinos vos-core tls status                 # Host, Zustand, Grund, gültig bis, nächster Versuch, Hinweise
sudo -u vereinos vos-core tls retry verein.example   # Wartezeit und Pause eines Hosts aufheben
sudo -u vereinos vos-core tls retry                  # … aller Hosts
```

- `retry` schreibt `tls.retry` ins Prüfprotokoll (Akteur `system/cli`) und braucht deshalb die vorhandene `core.key`. `status` braucht sie nicht.
- `retry` nennt die Hosts, die der laufende Kern innerhalb einer Minute neu versucht. Hosts mit gültigem Zertifikat, das noch nicht zur Erneuerung ansteht, nennt es getrennt: Für sie wird nichts bestellt. Ohne Hosts meldet es, dass es nichts zurückzusetzen gibt.
- Exit-Codes wie bei `vos-core ingress`: `0` Erfolg, `1` Datenbankfehler, `2` falscher Aufruf, ungültige Konfiguration, unbekannter Host, fehlende `core.key` oder falscher Benutzer.

## Manueller Lauf gegen Staging

Kein Test der CI spricht mit Let's Encrypt. Vor einem Update dieses Teils einmal von Hand auf einem Testserver mit eigener Domain prüfen:

1. Testserver mit DNS für `test.verein.example` und `*.test.verein.example`, Port 80/443 offen.
2. Konfiguration mit Staging:

   ```json
   {
     "public_url": "https://test.verein.example",
     "tls": "acme",
     "acme_directory_url": "https://acme-staging-v02.api.letsencrypt.org/directory"
   }
   ```

   Mit Staging als Verzeichnis entfällt der Probelauf. Die Zertifikate sind von Browsern nicht anerkannt.
3. Kern starten. `vos-core tls status` muss nach kurzer Zeit `valid` zeigen.
4. `curl -sv --insecure https://test.verein.example/vos/health` zeigt einen Aussteller mit „(STAGING)“ und den Header `strict-transport-security: max-age=31536000`. `curl -sI http://test.verein.example/x?y` ergibt `308` mit `location: https://test.verein.example/x?y`.
5. Ein Modul mit `vos-core ingress set` eintragen. Nach höchstens 5 Minuten steht sein Host in `tls status`, kurz danach auf `valid`.
6. Fehlerfall: Port 80 in der Firewall schließen, `vos-core tls retry` aufrufen. Der Status zeigt `port80_unreachable` oder `timeout`, und im Log von Let's Encrypt (Staging) taucht kein neuer Versuch auf.
7. Danach `core.db` des Testservers verwerfen: Die Staging-Konten und -Zertifikate gehören nicht in einen echten Betrieb.

## Datenschutz und Sicherheit

- **Keine personenbezogenen Daten:** Das ACME-Konto hat keinen Kontakt. Hosts und Zertifikate sind ohnehin öffentlich (DNS, Certificate-Transparency-Logs). Weil der Kern erst nach bestandenem Selbsttest bestellt, kann niemand Adressen „vorbestellen“.
- **Schlüssel:** Konto- und Zertifikatsschlüssel liegen in `core.db` nur verschlüsselt (AES-256-GCM, Schlüssel per HKDF aus `core.key` abgeleitet, an Verzeichnis bzw. Host gebunden), die Zertifikatskette als PEM (öffentlich). Lässt sich ein Schlüssel nicht entschlüsseln, weil `core.key` ersetzt wurde, warnt der Kern beim Start und legt Konto bzw. Zertifikat neu an.
- **Löschfrist:** Ein Zertifikat entfällt mit seinem Host und wird bei der Erneuerung ersetzt. Die Konten bleiben, solange `tls: "acme"` gilt. Die Zählung für das Budget wird nach 7 Tagen gelöscht.
- **Ausgehende Verbindungen:** nur zu `acme_directory_url` und Staging, siehe [Konfiguration](konfiguration.md#ausgehende-verbindungen).
- **Selbsttest:** Der Kern prüft bei seinen eigenen Versuchen nur Hosts, die er selbst kennt (`public_url` und Modul-Hosts), und dabei alle aufgelösten Adressen, auch lokale (manche Server lösen ihren eigenen Namen über `/etc/hosts` zu `127.0.1.1` auf). Der Selbsttest aus der Oberfläche probt dagegen nur öffentliche Adressen (sonst `not_public`), braucht `core.system.read`, ist begrenzt und prüft nur Namen, die der Kern selbst ableitet. So lässt sich damit kein Port 80 im internen Netz abtasten.
- **Module** sehen weder Zertifikate noch Schlüssel.
- Der Kern läuft ohne root, nur mit `CAP_NET_BIND_SERVICE`.

## Grenzen

Kein Wildcard-Zertifikat, kein DNS-01 oder TLS-ALPN-01, keine Ausstellung beim Handshake (On-Demand), kein ARI, kein Widerruf, keine eigenen Zertifikate von Hand, keine Zertifikate für IP-Adressen. Die Oberfläche zeigt den Status nur an; „Erneut versuchen“ (`tls retry`) und das Umschalten von `tls` gibt es dort nicht.
