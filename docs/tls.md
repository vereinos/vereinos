# TLS mit automatischen Zertifikaten (ACME)

Auf einem VPS braucht VereinOS keinen eigenen Reverse-Proxy. Mit `"tls": "acme"` lauscht der Kern selbst auf Port 80 und 443. Er holt die Zertifikate für den Kern-Host und für jeden Modul-Host (`<id>-<zufall>.<kern-host>`, siehe [Ingress](ingress.md)) bei Let's Encrypt und erneuert sie. Hinter einem eigenen Proxy bleibt es bei `"tls": "off"` (Standard), dort ändert sich nichts.

Vorbild sind die Zustände und Wiederholungen von Caddy/certmagic und der Probelauf von `certbot --dry-run`. Der Kern nutzt dafür nur das ACME-Client-Paket `golang.org/x/crypto/acme`.

## Einrichten

1. **DNS:** `verein.example` und `*.verein.example` zeigen (A und/oder AAAA) auf den Server. Gibt es einen AAAA-Eintrag, muss auch IPv6 bis zum Server durchgehen. Let's Encrypt fragt bevorzugt über IPv6.
2. **Firewall:** Port 80 und 443 (TCP) von außen offen. Port 80 bleibt dauerhaft nötig: Let's Encrypt prüft dort bei jeder Erneuerung.
3. **Konfiguration** `/etc/vereinos/core.json`:

   ```json
   {
     "public_url": "https://verein.example",
     "tls": "acme"
   }
   ```

   `addr` bleibt dabei ungesetzt. Weitere Schlüssel (`tls_http_addr`, `tls_https_addr`, `acme_directory_url`) stehen in [Konfiguration](konfiguration.md#einstellungen).
4. **Dienst** ohne root, nur mit `CAP_NET_BIND_SERVICE` (Ausschnitt in [Konfiguration](konfiguration.md#tls-mit-acme-und-systemd)), dann starten.
5. **Prüfen:** `sudo -u vereinos vos-core tls status`. Nach ein bis zwei Minuten steht der Kern-Host auf `valid`.

Mit `"tls": "acme"` gelten die [Nutzungsbedingungen von Let's Encrypt](https://letsencrypt.org/repository/) als angenommen. Das Konto bei Let's Encrypt hat keine Kontakt-E-Mail.

## Ablauf

Für jeden Host gilt:

1. **Selbsttest (`Check`):** Der Kern löst den Host auf. Für **jede** A- und AAAA-Adresse ruft er `http://<adresse>:80/.well-known/acme-challenge/<zufall>` mit `Host: <host>` auf und erwartet einen Wert, den er gerade selbst erzeugt hat. Das zeigt: Das DNS zeigt auf diesen Kern, und Port 80 antwortet. Let's Encrypt wird dabei nicht gefragt. Zeitlimit 15 Sekunden, Weiterleitungen werden nicht verfolgt.
2. **Probelauf:** Hat der Host noch kein gültiges Zertifikat und ist `acme_directory_url` die Produktion von Let's Encrypt, läuft zuerst eine Autorisierung (HTTP-01) gegen **Let's Encrypt Staging**, mit eigenem Staging-Konto. Nur das prüft wirklich „von außen“. So fällt etwa eine Firewall beim Anbieter auf, ohne dass die Produktion einen Fehlversuch zählt.
3. **Bestellung:** ein Zertifikat je Host (keine Sammlung mehrerer Namen), Schlüssel ECDSA P-256. Ein Fehler betrifft so nur diesen Host, und ein neues Modul ändert die Zertifikate der anderen nicht.
4. **Erneuerung:** beim Start und dann alle 12 Stunden mit einem Zufallsversatz bis zu einer Stunde. Erneuert wird, sobald weniger als ein Drittel der Laufzeit übrig ist (bei 90 Tagen nach 60 Tagen). Vorher läuft der Selbsttest, aber kein Probelauf.
5. **Hosts:** Der Kern liest die Liste beim Start und alle 5 Minuten aus der Datenbank (Kern-Host und alle Modul-Hosts aus `vos-core ingress`). Ein neues Modul bekommt sein Zertifikat deshalb meist schon, bevor der Kern für `ingress set` neu startet. Ein Host, der nicht mehr in der Liste steht, wird nicht mehr ausgeliefert und nicht erneuert, seine Zeilen löscht der nächste Abgleich.

Der Kern bestellt **nie** während eines TLS-Handshakes. Er liefert nur Zertifikate aus dem Speicher für bekannte Hosts aus. Für unbekannte Namen und für Hosts, deren Zertifikat noch aussteht, scheitert der Handshake.

**Port 80** beantwortet nur offene Tokens (von Let's Encrypt oder vom Selbsttest) bekannter Hosts. Alles andere bekommt für bekannte Hosts `308` auf `https://<host><pfad>`, für unbekannte Hosts `404`. Inhalte gibt es dort nicht.

**Port 443** setzt auf jeder Antwort, auch der Module, `Strict-Transport-Security: max-age=31536000` (ohne `includeSubDomains` und ohne `preload`). Ein eigenes HSTS der Module verwirft der Kern.

## Zustände und Gründe

`vos-core tls status` zeigt je Host:

```
HOST                              STATE    REASON       VALID UNTIL           NEXT ATTEMPT
imkerei-k7m2qx9a.verein.example   pending  dns_missing  -                     2026-10-24T10:05:00Z
verein.example                    valid    ok           2027-01-22T09:00:00Z  -
```

| Zustand | Bedeutung |
|---------|-----------|
| `pending` | Noch kein Zertifikat, ein Versuch ist geplant (`NEXT ATTEMPT`). |
| `valid` | Zertifikat vorhanden. Bei einer gescheiterten Erneuerung steht ein Grund und ein nächster Versuch dabei, das alte Zertifikat gilt bis `VALID UNTIL`. |
| `paused` | Drei Fehlversuche bei Let's Encrypt in Folge. Kein automatischer Versuch mehr, bis `vos-core tls retry`. Ein noch gültiges Zertifikat wird weiter ausgeliefert. |

| Grund | Bedeutung | Nächster Versuch |
|-------|-----------|------------------|
| `ok` | Zertifikat bestellt bzw. erneuert | – |
| `dns_missing` | Der Host hat keinen A- oder AAAA-Eintrag | Selbsttest: 5 min, 15 min, 1 h, danach stündlich |
| `dns_other_host` | Mindestens eine Adresse des Hosts führt nicht zu diesem Kern (dort antwortet etwas anderes) | wie oben |
| `port80_unreachable` | Auf Port 80 einer Adresse antwortet niemand (Verbindung abgelehnt, keine Route) | wie oben |
| `timeout` | DNS oder Port 80 antworten nicht innerhalb des Zeitlimits | wie oben |
| `staging_failed` | Der Probelauf bei Let's Encrypt Staging ist gescheitert | Let's Encrypt: 1 h, 6 h, danach `paused` |
| `acme_failed` | Die Bestellung bei Let's Encrypt ist gescheitert | wie oben |
| `budget` | Das Budget des Kontos ist aufgebraucht, die Bestellung wurde nicht abgeschickt | sobald wieder Budget frei ist |

Beim Selbsttest fragt der Kern Let's Encrypt nicht. Die Wartezeiten zählen getrennt von denen bei Let's Encrypt.

**Budget je Konto:** höchstens 10 neue Bestellungen pro Stunde und 40 neue Zertifikate in 7 Tagen. Das liegt unter den Grenzen von Let's Encrypt (300 Bestellungen in 3 Stunden, 50 Zertifikate je Domain in 7 Tagen).

Wartezeiten, Pause und Budget stehen in der Datenbank. Nach einem Neustart bestellt der Kern also nicht sofort wieder.

## Fehlersuche

| Symptom | Abhilfe |
|---------|---------|
| `dns_missing` | DNS-Eintrag anlegen, mit `dig +short verein.example A` und `… AAAA` prüfen. Für Modul-Hosts den Wildcard-Eintrag `*.verein.example`. |
| `dns_other_host` | Eine Adresse zeigt woandershin, oft ein alter AAAA-Eintrag oder ein Eintrag beim Domain-Anbieter („Parking“). Alle Adressen aus `dig` müssen zum Server gehören. |
| `port80_unreachable` | Firewall (auch beim Anbieter) für Port 80 öffnen. Prüft ein anderer Dienst Port 80 (alter nginx/Apache)? `ss -ltnp 'sport = :80'` zeigt, wer lauscht. |
| `timeout` | Wie oben. Schluckt eine Firewall Pakete ohne Antwort? Manche Anbieter lassen den Server seine eigene öffentliche Adresse nicht erreichen (Hairpin-NAT). Dann scheitert der Selbsttest, obwohl Let's Encrypt durchkäme. |
| `staging_failed` | Let's Encrypt erreicht Port 80 nicht von außen: Firewall beim Anbieter, IPv6 ohne Route, CAA-Eintrag ohne `letsencrypt.org`. |
| `paused` | Ursache beheben, dann `sudo -u vereinos vos-core tls retry <host>` (oder ohne Host für alle). |
| Start bricht ab mit „permission denied … CAP_NET_BIND_SERVICE“ | Der Dienst darf Port 80/443 nicht öffnen. Capability setzen wie in [Konfiguration](konfiguration.md#tls-mit-acme-und-systemd), nicht als root starten. |
| Browser meldet Zertifikatsfehler für einen Modul-Host | `vos-core tls status` zeigt, ob der Host schon `valid` ist. Neue Modul-Hosts erscheinen spätestens 5 Minuten nach `ingress set`. |

Die Logs enthalten nur Host, Zustand und Grund-Code, keine Client-Adressen, Pfade, Tokens oder Schlüssel. Gescheiterte TLS-Handshakes (etwa von Scannern) schreibt der Kern nicht ins Log.

## Befehle

```sh
sudo -u vereinos vos-core tls status                 # Host, Zustand, Grund, gültig bis, nächster Versuch
sudo -u vereinos vos-core tls retry verein.example   # Wartezeit und Pause eines Hosts aufheben
sudo -u vereinos vos-core tls retry                  # … aller Hosts
```

- `retry` schreibt `tls.retry` ins Prüfprotokoll (Akteur `system/cli`) und braucht deshalb die vorhandene `core.key`. `status` braucht sie nicht.
- Der laufende Kern versucht es danach innerhalb einer Minute. Ein Host mit gültigem Zertifikat, das noch nicht zur Erneuerung ansteht, wartet weiter auf die Erneuerung.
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
- **Schlüssel:** Konto- und Zertifikatsschlüssel liegen in `core.db` nur verschlüsselt (AES-256-GCM, Schlüssel per HKDF aus `core.key` abgeleitet, an Verzeichnis bzw. Host gebunden), die Zertifikatskette als PEM (öffentlich). Lässt sich ein Schlüssel nicht entschlüsseln, weil `core.key` ersetzt wurde, warnt der Kern und legt Konto bzw. Zertifikat neu an.
- **Löschfrist:** Ein Zertifikat entfällt mit seinem Host und wird bei der Erneuerung ersetzt. Die Konten bleiben, solange `tls: "acme"` gilt. Die Zählung für das Budget wird nach 7 Tagen gelöscht.
- **Ausgehende Verbindungen:** nur zu `acme_directory_url` und Staging, siehe [Konfiguration](konfiguration.md#ausgehende-verbindungen).
- **Module** sehen weder Zertifikate noch Schlüssel.
- Der Kern läuft ohne root, nur mit `CAP_NET_BIND_SERVICE`.

## Grenzen

Kein Wildcard-Zertifikat, kein DNS-01 oder TLS-ALPN-01, keine Ausstellung beim Handshake (On-Demand), kein ARI, kein Widerruf, keine eigenen Zertifikate von Hand, keine Zertifikate für IP-Adressen. Den Status gibt es nur über die Kommandozeile, noch nicht in der Oberfläche.
