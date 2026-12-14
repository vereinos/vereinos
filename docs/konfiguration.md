# Konfiguration des Kerns

`vos-core` liest seine Einstellungen beim Start aus einer JSON-Datei und aus Umgebungsvariablen mit dem Präfix `VOS_`. Die Konfiguration wird vollständig geprüft, bevor der Server startet. Ist etwas ungültig, startet der Kern nicht – auch nicht teilweise – und nennt jeden Fehler mit Schlüssel, Wert und Quelle.

## Einstellungen

| Schlüssel (Datei) | Variable        | Standard            | Prüfung                                                        |
|-------------------|-----------------|---------------------|----------------------------------------------------------------|
| `addr`            | `VOS_ADDR`      | `127.0.0.1:8300`    | `host:port`, Port 1–65535; Host darf leer sein (`:8300` = alle Schnittstellen) |
| `data_dir`        | `VOS_DATA_DIR`  | `/var/lib/vereinos` | nicht leer (Existenz und Rechte werden hier nicht geprüft)     |
| `dev_relay_ports` | `VOS_DEV_RELAY_PORTS` | `0` (aus) | **nur für die Entwicklung** mit Docker Desktop: Basis `B` von 1024 bis 65336; braucht `supervisor_socket`, der Port von `addr` darf nicht in `[B, B+200)` liegen (siehe [Supervisor verbinden](#supervisor-verbinden)) |
| `inbox_quota_mb` | `VOS_INBOX_QUOTA_MB` | `2048` | ganze Zahl von 1 bis 1048576 (MiB) |
| `log_level`       | `VOS_LOG_LEVEL` | `info`              | `debug`, `info`, `warn` oder `error`                           |
| `member_retention_years` | `VOS_MEMBER_RETENTION_YEARS` | `3` | ganze Zahl von 0 bis 10 |
| `supervisor_socket` | `VOS_SUPERVISOR_SOCKET` | leer (nicht verbunden) | absoluter Pfad ohne `..`, höchstens 103 Byte, z. B. `/run/vereinos-supervisor/supervisor.sock` (siehe [Supervisor verbinden](#supervisor-verbinden)) |
| `public_url`      | `VOS_PUBLIC_URL` | `http://localhost:8300` | `https://<hostname>[:port]`, `http://localhost[:port]` oder `http://<name>.localhost[:port]`, ohne Pfad; keine IP-Adresse (siehe [Öffentliche Adresse](#öffentliche-adresse)) |
| `trusted_proxies` | `VOS_TRUSTED_PROXIES` | leer (keinem Proxy glauben) | Liste von IP-Adressen oder CIDR-Netzen, z. B. `["127.0.0.1", "172.30.0.2"]`; in der Variable durch Komma getrennt (leere Einträge werden übersprungen); kein `/0`, keine gesetzten Host-Bits, keine Zone (siehe [Reverse-Proxy](#reverse-proxy)) |
| `tls` | `VOS_TLS` | `off` | `off` (Kern spricht http, für Entwicklung und Betrieb hinter einem Reverse-Proxy) oder `acme` (Kern holt Zertifikate selbst, siehe [TLS mit ACME](tls.md)) |
| `tls_http_addr` | `VOS_TLS_HTTP_ADDR` | `:80` | nur bei `acme`: `host:port` für Port 80 (ACME-Prüfung und Weiterleitung auf https) |
| `tls_https_addr` | `VOS_TLS_HTTPS_ADDR` | `:443` | nur bei `acme`: `host:port` für https |
| `acme_directory_url` | `VOS_ACME_DIRECTORY_URL` | `https://acme-v02.api.letsencrypt.org/directory` | nur bei `acme`: `https://`-URL des ACME-Verzeichnisses, für Tests z. B. Let's Encrypt Staging |
| `restore_upload_max_mb` | `VOS_RESTORE_UPLOAD_MAX_MB` | `4096` | ganze Zahl von 1 bis 4096 (MiB): größtes Kern-Backup, das die Verwaltung zum Zurückspielen hochladen darf; Backups im Backup-Verzeichnis des Servers sind davon nicht betroffen |
| `release_url` | `VOS_RELEASE_URL` | `https://github.com/vereinos/vereinos/releases/download` | `https://`-URL ohne Benutzer, Query und Fragment: woher der Kern bei einem [Kern-Update](stand.md#kern-update) `v<version>/SHA256SUMS`, `SHA256SUMS.sig` und das Paket lädt. Vertrauen schafft allein die Signatur gegen `/usr/share/vereinos/allowed_signers`, nicht die Herkunft; ein Spiegel ist also möglich. Bis 2026.12.4 war der Standard Codeberg. |

`member_retention_years` ist die Löschfrist für ausgetretene Mitglieder: so viele volle Kalenderjahre nach dem Jahr des Austritts bleiben die Daten erhalten, danach löscht der Kern sie selbst. Begründung des Standards und Beispiele: [Mitglieder](mitglieder.md#löschfrist). Der Kern liest die Frist nur beim Start. Eine geänderte Frist gilt deshalb erst nach einem Neustart von `vos-core`; eine kürzere Frist wirkt dann gleich beim Löschlauf direkt nach dem Start, auch für früher Ausgetretene. Ohne Neustart rechnen die Läufe alle 24 Stunden weiter mit der alten Frist.

`inbox_quota_mb` begrenzt den Platz aller PDFs im [Postfach](postfach.md) zusammen (Verzeichnis `<data_dir>/inbox`); gleicher Inhalt zählt einmal. Darüber lehnt der Kern neue Dokumente mit `507 quota_exceeded` ab. Das Verzeichnis gehört zur Sicherung wie `core.db` und `core.key`; `vos-core backup create` nimmt es mit (siehe [Backup](backup.md)). Der Wert gilt ab dem nächsten Start.

## Supervisor verbinden

`supervisor_socket` ist der Unix-Socket von `vos-supervisor serve` (siehe [Supervisor](supervisor.md#schnittstelle-für-den-kern)). Darüber liest der Kern Zustand und Verbrauch der Module für die Seite **Verwaltung → Module**; er ändert darüber nichts. Leer heißt „nicht verbunden“: Die Seite zeigt dann nur die zur Anmeldung eingetragenen Module mit Zustand „unbekannt“. Der Kern prüft beim Start nur die Form des Pfads, nicht, ob der Socket existiert: Antwortet der Supervisor nicht innerhalb von 3 Sekunden, zeigt die Seite „Zustand gerade nicht abrufbar“, und der Kern läuft unverändert weiter. Der Benutzer des Kerns braucht Schreibrecht am Socket, also die Gruppe aus `--socket-group`. Der Wert gilt ab dem nächsten Start.

```sh
sudo vos-core config set supervisor_socket /run/vereinos-supervisor/supervisor.sock
```

**Nur Entwicklung, Docker Desktop:** Mit `dev_relay_ports` = `B` (passend zu `vos-supervisor serve --allow-rootful --dev-relay-ports B`) erreicht der Kern die Oberfläche eines Moduls unter `http://127.0.0.1:<h>` und lauscht für dessen Rückweg auf `127.0.0.1:<h+1>`, mit `h = B+2k` (100 Paare, die der Kern selbst vergibt), statt über Unix-Sockets, die nicht in die VM von Docker Desktop reichen. Beim Start schreibt der Kern eine Warnung „development only“: Jeder lokale Prozess erreicht diese Ports. Das Debian-Paket setzt den Schlüssel nie. Einzelheiten: [Supervisor, „Relay über TCP“](supervisor.md#module-mit-oberfläche-relay-über-tcp).

Der Standard für `addr` lauscht nur lokal. Wer den Kern im Netz erreichbar machen will, muss das ausdrücklich einstellen (siehe [Erreichbarkeit im Netz](#erreichbarkeit-im-netz)).

## TLS mit ACME und systemd

Mit `"tls": "acme"` lauscht der Kern selbst auf `tls_http_addr` und `tls_https_addr` und holt die Zertifikate bei Let's Encrypt (Ablauf, Zustände und Fehlersuche: [TLS mit ACME](tls.md)).

**Standard:** Die Programmdatei `vos-core` nutzt ohne Konfiguration `"tls": "off"`. Auch das Debian-Paket schaltet ACME nicht von selbst ein: Seine erste `core.json` enthält nur `supervisor_socket`, denn `"tls": "acme"` ohne Domain würde den Start mit Exit-Code 2 verhindern. `public_url` und `"tls": "acme"` setzt erst `install.sh --domain verein.example` (siehe [Installation](installation.md)) oder die Administration mit `vos-core config set`. DNS-Einträge und Firewall richtet in jedem Fall die Administration ein (siehe [Einrichten](tls.md#einrichten)).

Mit `acme` lehnt der Kern beim Start mit Exit-Code 2 ab, jeweils mit eigener Meldung:

- ein `public_url`, das nicht `https://<hostname>` ohne Port (oder mit `:443`) ist, etwa `https://verein.example:8443`,
- `localhost` (auch `*.localhost`) als Host: Für ihn gibt es kein Zertifikat,
- ein ausdrücklich gesetztes `addr` (in Datei oder `VOS_ADDR`): Es gilt dann nicht. Entfernen, oder `tls_https_addr` setzen.

Die Warnung „reachable from the network“ entfällt mit `acme`: Der Kern spricht dann selbst TLS.

Unter Linux darf nur root Ports unter 1024 öffnen, also auch 80 und 443, oder ein Programm mit der Capability `CAP_NET_BIND_SERVICE`. Eine Capability ist ein einzelnes Sonderrecht von root, hier nur dieses eine. Der Kern läuft **nie als root**, sondern als eigener Benutzer mit genau diesem Recht. Ausschnitt der systemd-Unit (die fertige Unit des Debian-Pakets mit allen Sperren: [`packaging/systemd/vos-core.service`](../packaging/systemd/vos-core.service); sie gibt das Recht immer, auch mit `"tls": "off"`):

```ini
[Service]
User=vereinos
Group=vereinos
ExecStart=/usr/bin/vos-core
# Nur das Recht, Ports unter 1024 zu öffnen, und keines dazu:
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=true
# Exit-Code 2 heißt falsche Konfiguration: nicht endlos neu starten.
RestartPreventExitStatus=2
```

Fehlt das Recht, bricht der Start mit Exit-Code 1 ab:

```
ERROR vos-core stopped err="listen on :80 (tls_http_addr): permission denied. The service may not open port 80: on Linux only root may open ports below 1024, or a program with the capability (a single special right) CAP_NET_BIND_SERVICE. …"
```

Belegt schon ein anderes Programm den Port, meist ein Webserver wie Apache oder nginx, bricht der Start ebenfalls mit Exit-Code 1 ab und nennt den Befehl, der das Programm zeigt:

```
ERROR vos-core stopped err="listen on :80 (tls_http_addr): port 80 is already in use, often by another web server such as Apache or nginx. Show which program: ss -ltnp 'sport = :80'. Stop it for good (e.g. systemctl disable --now apache2 or nginx) or set another tls_http_addr, …"
```

## Öffentliche Adresse

`public_url` ist die Adresse, unter der Menschen VereinOS im Browser öffnen, z. B. `https://verein.example` hinter einem Reverse-Proxy. Der Kern leitet daraus ab:

- **Passkeys (WebAuthn):** Ursprung (`https://verein.example`) und Relying-Party-ID (der Hostname `verein.example`). Ein Passkey gilt nur für diesen Hostnamen. Wer die Adresse später ändert, braucht neue Passkeys.
- **Sitzungs-Cookie:** heißt immer `__Host-vos_session`, auch bei `http://localhost` und `http://<name>.localhost` (Browser behandeln beide als sicheren Kontext und nehmen das Präfix dort an). Es ist immer `Secure`, `HttpOnly`, `SameSite=Strict`, `Path=/` und ohne `Domain`. Das Präfix verhindert, dass eine Modul-Oberfläche unter derselben Eltern-Domain mit `document.cookie` ein eigenes Sitzungs-Cookie unterschiebt. Kommen trotzdem zwei Cookies mit diesem Namen an, gilt die Anfrage als nicht angemeldet. Bis Version 2026.11.2 hieß das Cookie unter `http://localhost` `vos_session`; nach dem Update ist dort einmal eine neue Anmeldung nötig.
- **CSRF-Schutz:** Schreibende Anfragen (POST, PUT, PATCH, DELETE) aus dem Browser müssen genau diesen Ursprung im `Origin`-Header tragen.
- **Modul-Oberflächen:** Jedes Modul mit Oberfläche läuft unter `<id>-<zufall>.<hostname>` mit gleichem Schema und Port, etwa `https://imkerei-k7m2qx9a.verein.example` oder lokal `http://imkerei-k7m2qx9a.localhost:8300` bzw. `http://imkerei-k7m2qx9a.verein.localhost:8300`. Dafür braucht es einen Wildcard-Eintrag `*.verein.example` im DNS (siehe [Ingress](ingress.md)).

Zulässig sind nur:

- `https://<hostname>` mit optionalem Port, z. B. `https://verein.example` oder `https://verein.example:8443`,
- `http://localhost` mit optionalem Port – nur für Entwicklung und Tests auf dem eigenen Rechner,
- `http://<name>.localhost` mit optionalem Port, z. B. `http://verein.localhost:8300` – ebenso nur lokal, aber mit den Modulen in derselben Site wie der Kern (siehe [Site und Sitzungs-Cookie](#site-und-sitzungs-cookie)).

`*.localhost` löst der Browser nach RFC 6761 nur auf den eigenen Rechner (Loopback) auf und behandelt es als sicheren Kontext; über das Netz geht dabei nichts unverschlüsselt (ein SSH-Tunnel ist verschlüsselt).

Alles andere lehnt der Kern beim Start mit Exit-Code 2 ab:

- `http://` mit anderem Host als `localhost` oder `<name>.localhost`: Browser verwerfen `Secure`-Cookies über unverschlüsseltes http ohne Fehlermeldung, die Anmeldung würde still scheitern.
- IP-Adressen wie `http://192.168.1.5:8300` oder `https://10.0.0.2`: WebAuthn erlaubt keine IP-Adresse als Relying-Party-ID. Abhilfe: einen Hostnamen vergeben (DNS oder Eintrag im Router) und TLS über einen Reverse-Proxy.
- Andere Schemata (`ftp://…`), Pfade (`https://verein.example/vos`), Query, Fragment oder Benutzerangaben.

```
$ VOS_PUBLIC_URL=http://192.168.1.5:8300 vos-core
vos-core: invalid configuration:
  - public_url: "http://192.168.1.5:8300" must use a host name, not an IP address (WebAuthn does not accept IP addresses) (from VOS_PUBLIC_URL)
```

> **Hinter einem Reverse-Proxy** `trusted_proxies` setzen, sonst teilen sich alle Clients ein Limit für Anmeldeversuche (siehe [Reverse-Proxy](#reverse-proxy)).

Der Standard `http://localhost:8300` passt zum Standard von `addr`. Für den Vite-Entwicklungsserver (`pnpm dev` in `web/`) den Kern mit `VOS_PUBLIC_URL=http://localhost:5173` starten; Vite reicht dabei nur `/api` und `/vos` an den Kern weiter, die Umleitung unten greift dort nicht.

### Umleitung auf die öffentliche Adresse

Passkeys funktionieren nur unter `public_url`. Öffnet jemand die Oberfläche unter einer anderen Adresse, etwa `http://localhost:8300` oder `http://127.0.0.1:8300` statt `http://verein.localhost:8300`, leitet der Kern den Browser mit `302` (und `Cache-Control: no-store`) auf dieselbe Seite unter `public_url` um. Pfad und Query bleiben, das Fragment (`/gast#…`) behält der Browser.

- Verglichen wird nur der `Host`-Header (Groß- und Kleinschreibung und ein Punkt am Ende zählen nicht, ohne Port gilt der Standardport). Das Ziel kommt nur aus `public_url`, nie aus `Host` oder `X-Forwarded-Host`; eine offene Umleitung gibt es so nicht.
- Umgeleitet werden nur `GET` und `HEAD` auf Seiten der Oberfläche. `/vos/health`, `/api/…`, `/oidc`, `/.well-known/…`, `/mcp` und die Modul-Hosts antworten weiter unter jedem Host.
- **Nicht** umgeleitet werden Anfragen ohne `Host` und Anfragen, deren direkter Absender in `trusted_proxies` steht (siehe [Reverse-Proxy](#reverse-proxy)). Dort zeigt die Anmeldeseite stattdessen einen Hinweis mit Link auf die richtige Adresse.

Eine dauerhafte Umleitung (`301`/`308`) gibt es nicht, weil sich `public_url` ändern kann.

### Site und Sitzungs-Cookie

Das Sitzungs-Cookie ist `SameSite=Strict`: Der Browser schickt es nur an Anfragen, die von derselben Site kommen. Die obere Leiste einer Modul-Oberfläche holt Konto und App-Raster per `fetch` vom Kern (`/api/v1/topbar`) – das klappt nur, wenn Modul-Host und Kern zur selben Site gehören.

- **`https://verein.example`:** `imkerei-k7m2qx9a.verein.example` gehört zur selben Site. Die Leiste zeigt Konto und App-Raster.
- **`http://localhost:8300`:** Unter `localhost` ist jeder Host eine eigene Site, auch `imkerei-k7m2qx9a.localhost`. Das Cookie fehlt, die Leiste im Modul zeigt nur „Anmelden“ und kein App-Raster. Für die Entwicklung reicht das.
- **`http://verein.localhost:8300`:** Module liegen unter `imkerei-k7m2qx9a.verein.localhost:8300` und gehören zur selben Site wie der Kern – wie später mit echter Domain. Die Leiste zeigt Konto und App-Raster. Empfohlen für den lokalen Test einer VM über einen SSH-Tunnel (siehe [Installation](installation.md)).

```sh
sudo vos-core config set public_url http://verein.localhost:8300
sudo systemctl restart vos-core
# auf dem eigenen Rechner:
ssh -L 8300:localhost:8300 <benutzer>@<vm>
# im Browser: http://verein.localhost:8300/einrichten
```

Der Browser löst `verein.localhost` und die Modul-Hosts selbst auf den eigenen Rechner auf, der Tunnel reicht den `Host`-Header unverändert an den Kern weiter.

> **Achtung, Passkeys:** Ein Passkey ist an den Hostnamen gebunden (Relying-Party-ID). Wer von `localhost` auf `verein.localhost` wechselt (oder später auf die echte Domain), kann sich mit den bisherigen Passkeys nicht mehr anmelden. Die Adresse deshalb **vor der Einrichtung** festlegen. Bei einer bestehenden Installation vorher den Weg zurück bereithalten: lokalen Zugriff auf den Server für `sudo -u vereinos vos-core recover` (siehe [Zugang wiederherstellen](#zugang-wiederherstellen)); der Link zeigt auf die neue Adresse und legt dort einen neuen Passkey an. Jedes weitere Konto braucht danach ebenfalls einen neuen Passkey.

## Reverse-Proxy

Der Kern begrenzt Anmeldeversuche (alle POST unter `/api/v1/auth` außer Abmelden, also `/logout` und `/logout-all`) je Absenderadresse auf 10 pro Minute (5 direkt hintereinander) und insgesamt auf 60 pro Minute. Hinter einem Reverse-Proxy sieht er als Absender zunächst nur den Proxy. Ohne weitere Einstellung teilen sich dann **alle** Clients ein einziges Limit: Wer von außen alle paar Sekunden eine Anmeldung startet, blockiert damit auch die Anmeldung der Administration (Antwort `429`). Abmelden bleibt immer möglich.

Abhilfe: in `trusted_proxies` die Adressen der Proxys nennen, die direkt mit dem Kern sprechen. Nur von diesen Absendern glaubt der Kern den Header `X-Forwarded-For`; das Limit gilt dann je echtem Client.

```json
{
  "public_url": "https://verein.example",
  "trusted_proxies": ["127.0.0.1", "::1"]
}
```

Oder per Umgebung: `VOS_TRUSTED_PROXIES=127.0.0.1,::1` (Leerzeichen um die Einträge und leere Einträge, etwa ein Komma am Ende, sind erlaubt).

**`Host` unverändert weitergeben:** Der Proxy soll den `Host`-Header des Browsers unverändert an den Kern weiterreichen (Caddy tut das von selbst, nginx mit `proxy_set_header Host $host;`). Ein Proxy, der stattdessen etwa `127.0.0.1:8300` schickt und nicht in `trusted_proxies` steht, löst die [Umleitung auf die öffentliche Adresse](#umleitung-auf-die-öffentliche-adresse) aus; der Browser landet wieder beim Proxy und dreht sich im Kreis („zu viele Weiterleitungen“). Abhilfe: `Host` weitergeben oder den Proxy in `trusted_proxies` eintragen; vom vertrauten Proxy leitet der Kern nie um.

**Modul-Hosts:** Der Proxy muss neben `verein.example` auch die Subdomains der Module (`*.verein.example`) an den Kern weiterreichen und den `Host`-Header dabei unverändert lassen. Der Kern ordnet Anfragen nur nach `Host` den Modulen zu, `X-Forwarded-Host` wertet er nicht aus (siehe [Ingress](ingress.md#einrichten-in-6-schritten), Schritt 4).

**Proxy in Docker:** So eng wie möglich eintragen, am besten nur die Adresse des Proxy-Containers selbst. Dafür dem Proxy eine feste IP geben (`ipv4_address` in Docker Compose), z. B. `172.30.0.2`, oder Proxy und Kern in ein eigenes Netz legen, in dem nur diese beiden laufen, und dieses Netz eintragen. **Kein Netz eintragen, in dem auch Module oder andere Dienste laufen**, also z. B. nicht das ganze gemeinsame Docker-Netz `172.18.0.0/16`: Jeder Container darin könnte dem Kern sonst mit einem selbst gesetzten `X-Forwarded-For` eine beliebige Absenderadresse vorgeben und so das Limit umgehen.

**Adresse des Proxys finden:** Bei Docker zeigt `docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' <proxy-container>` die Adresse(n) des Containers; läuft der Proxy auf demselben Rechner ohne Docker, ist es `127.0.0.1` bzw. `::1`. **Prüfen, ob die Einstellung wirkt:** Beim Start schreibt der Kern die Zeile `vos-core configuration` ins Log; dort steht `trusted_proxies=[…]` mit den übernommenen Einträgen. Steht da `trusted_proxies=[]`, glaubt der Kern keinem Proxy.

- Ein Eintrag ist eine IP-Adresse (`10.0.0.5`, `::1`) oder ein CIDR-Netz (`172.18.0.0/16`). Der Kern lehnt beim Start ab: Unlesbares, `0.0.0.0/0` und `::/0` (damit würde er jedem Absender glauben), Netze mit gesetzten Host-Bits (`10.0.0.5/8`, gemeint ist `10.0.0.0/8`) und Zonen (`fe80::1%eth0`).
- **Standard ist leer:** Der Kern wertet `X-Forwarded-For` dann gar nicht aus, denn jeder Client kann den Header fälschen.
- Der Kern liest `X-Forwarded-For` **von rechts** und überspringt vertrauenswürdige Proxys; der erste andere Eintrag gilt als Client. Einträge, die ein Client selbst vorne in den Header schreibt, wirken so nicht. Ist ein Eintrag unlesbar, gilt der zuletzt geprüfte Proxy als Absender. Mehrere Proxy-Stufen (z. B. CDN vor Caddy) gehen, wenn alle Stufen eingetragen sind. Höchstens 32 Einträge werden betrachtet.
- `X-Real-IP` und `Forwarded` wertet der Kern nicht aus.
- Nur Proxys eintragen, die die Adresse ihres Absenders an `X-Forwarded-For` anhängen oder den Header neu setzen – wie Caddy und nginx in den Beispielen unten.

**Caddy** setzt `X-Forwarded-For` mit `reverse_proxy` von selbst:

```
verein.example {
	reverse_proxy 127.0.0.1:8300
}
```

**nginx** braucht die Zeile ausdrücklich:

```nginx
location / {
    proxy_pass http://127.0.0.1:8300;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
```

Eine vollständige Konfiguration für nginx und für **Apache** (`ProxyPreserveHost On`; Apache setzt `X-Forwarded-For` mit `mod_proxy` von selbst), mit Zertifikat und `*.verein.example` für die Module, schreibt `install.sh` im Proxy-Modus; beide stehen unter [Installation, Hinter Apache oder nginx](installation.md#hinter-apache-oder-nginx).

Die Client-Adressen liegen nur flüchtig im Arbeitsspeicher und erscheinen nicht in Logs (siehe [Verarbeitungsverzeichnis Anmeldung](datenschutz/anmeldung.md)).

## Erste Einrichtung

Gibt es noch kein Konto, schreibt der Kern beim Start genau eine Warnung mit einem Einmal-Code und der Adresse der Einrichtungsseite, unabhängig von `log_level`:

```
level=WARN msg="vos-core: no administrator account yet. Open the setup page and enter this one-time code; …" url=https://verein.example/einrichten code=ABCDE-FGHIJ-KLMNO-PQRST
```

Der Code ist 60 Minuten gültig, nur einmal verwendbar und nach 5 Fehlversuchen gesperrt. Ist er abgelaufen oder gesperrt, erzeugt ein Neustart von `vos-core` einen neuen Code. Der Kern speichert nur einen Hash des Codes im Arbeitsspeicher, nie auf der Platte. Weil der Code im Journal steht, sollte die Einrichtung zeitnah nach dem ersten Start erfolgen. Gibt es ein Konto, erzeugt der Kern keinen Code mehr. Das erste Konto erhält die Rolle `admin` und damit alle Rechte (siehe [Rollen und Rechte](rollen.md)); kann der Kern die Rolle nicht vergeben, nimmt er das Konto zurück und der Code bleibt gültig.

**Einrichtung abschließen, bevor VereinOS öffentlich erreichbar ist.** Solange es kein Konto gibt, kann jeder, der die Einrichtungsseite erreicht, den Code mit 5 falschen Versuchen sperren – nach jedem Neustart erneut. Den Code erraten kann niemand (etwa 100 Bit), aber die Einrichtung lässt sich so blockieren. Deshalb: den Reverse-Proxy erst nach der Einrichtung für alle freigeben, oder ihn bis dahin per Firewall nur für die eigene Adresse öffnen. Details: [Verarbeitungsverzeichnis Anmeldung](datenschutz/anmeldung.md).

## core.key und Backup

Nur beim ersten Start, also solange es noch keine `<data_dir>/core.db` gibt, legt der Kern `<data_dir>/core.key` an: 32 zufällige Bytes, Rechte `0600`, nur für den Benutzer lesbar, unter dem `vos-core` läuft. Aus diesem Schlüssel leitet der Kern (HKDF-SHA256) den Schlüssel ab, mit dem er die Geheimnisse der Authenticator-Apps (TOTP) in der Datenbank verschlüsselt (AES-256-GCM, an die Kontokennung gebunden). Eine Kopie von `core.db` allein – etwa für den Support oder in einem Fehlerbericht – enthält so kein nutzbares Geheimnis. Aus demselben Schlüssel leitet der Kern einen zweiten ab, mit dem er die Einträge des Prüfprotokolls verkettet (HMAC-SHA256, siehe [Prüfprotokoll prüfen](#prüfprotokoll-prüfen)). Vorbild ist `SECRET_KEY` von Forgejo.

Hat die Datei eine andere Größe als 32 Bytes oder dürfen andere als der Besitzer sie lesen oder schreiben (z. B. Modus `0644`), startet der Kern nicht (Exit-Code 2):

```
vos-core: /var/lib/vereinos/core.key: is accessible by others (mode 0644), allow only the owner (chmod 600)
```

Behebung: `chmod 600 /var/lib/vereinos/core.key`. Eine Datei mit falscher Größe aus dem Backup zurückholen (siehe [core.key verloren oder ersetzt](backup.md#corekey-verloren-oder-ersetzt)). Fehlt die Datei, obwohl es `core.db` schon gibt, legt der Kern **keinen** neuen Schlüssel an, sondern startet ebenfalls nicht (Exit-Code 2) und verweist auf das Backup; einen neuen gibt es nur ausdrücklich mit `vos-core --new-core-key`.

**Backup:** `vos-core backup create` sichert `core.key` zusammen mit `core.db` und dem Postfach in **einer verschlüsselten Datei** (siehe [Backup und Wiederherstellung](backup.md)). So ist ein Backup vollständig wiederherstellbar oder gar nicht; eine getrennte Kopie des Schlüssels, die man vergessen könnte, ist nicht mehr nötig. Den Schutz, den früher die getrennte Aufbewahrung bot, übernimmt die Verschlüsselung: Ein abhandengekommenes Backup gibt ohne die Identität, die nur der Vorstand außerhalb des Servers hat, weder die Datenbank noch die TOTP-Geheimnisse preis. Eine Kopie von `core.db` ohne Verschlüsselung (etwa für den Support) enthält den Schlüssel weiterhin nicht. Der Schlüssel erscheint nie im Log und gehört nicht in Git.

**Schlüssel verloren:** Den Schlüssel aus dem Kern-Backup zurückholen, bevor der Kern wieder startet; wie das geht und was ein neuer Schlüssel kostet (verschlüsselte Felder in Modulen wie die IBAN, TOTP, Kette des Prüfprotokolls, Anmeldung bei Modulen, Client-Secrets externer Anbieter), steht unter [core.key verloren oder ersetzt](backup.md#corekey-verloren-oder-ersetzt). Passkeys, Sitzungen und Mitgliederdaten in `core.db` sind nicht betroffen. Mit einem neuen Schlüssel passen die Codes der Authenticator-Apps nicht mehr; der Kern meldet einmal `a TOTP secret cannot be decrypted` und lehnt die Codes ab. Abhilfe: unter *Einstellungen → Konto → Sicherheit* die Authenticator-App entfernen (Bestätigung mit Passkey) und neu einrichten. Außerdem lässt sich der bisherige Bestand des Prüfprotokolls nicht mehr prüfen: `vos-core audit verify` meldet einen Bruch schon am ältesten Eintrag, der noch mit dem alten Schlüssel verkettet ist (`mac_mismatch` oder `head_not_anchored`), bis dieser Bestand mit der Frist wegfällt. Die gemeldete Nummer ist also nicht der Zeitpunkt des Schlüsselwechsels.

**Grenze:** Wer den laufenden Server samt Datenverzeichnis übernimmt, hat auch den Schlüssel. Die Verschlüsselung und die Kette des Prüfprotokolls schützen Kopien der Datenbank, nicht den Server selbst.

## Zugang wiederherstellen

Wer keinen Passkey mehr hat (Gerät verloren, Passwortmanager gelöscht), kommt mit lokalem Zugriff auf den Server zurück:

```
$ sudo -u vereinos vos-core recover
Recovery link for "Erika" (…). Open it within 30 minutes in the browser to create a new passkey.
…
https://verein.example/wiederherstellen#…
```

- `vos-core recover` liest dieselbe Konfiguration wie der Kern (Datei und `VOS_*`-Variablen) und braucht die vorhandene `<data_dir>/core.db`. Fehlt sie, bricht der Befehl ab und legt nichts an – meist stimmt dann `data_dir` nicht.
- Er muss unter dem Benutzer laufen, dem `core.db` gehört (dem Dienstbenutzer), sonst endet er mit Exit-Code 2 und nennt den passenden `sudo -u <besitzer> vos-core recover`. Als `root` gestartet würden sonst Hilfsdateien der Datenbank `root` gehören und der Dienst käme nicht mehr an seine Daten.
- Gibt es genau ein Konto, gilt der Link für dieses. Bei mehreren listet der Befehl Kennung, Anzeigename, Anlage, Zahl der Passkeys und TOTP ja/nein auf und endet mit Exit-Code 1; dann `vos-core recover --account <kennung>`. Die Spalte STATUS zeigt `active`, `locked` oder `leaving` (aktives Konto, für dessen Mitglied ein Austritt eingetragen ist).
- Der Link steht **nur** auf der Standardausgabe, nie im Log oder Journal. Das Token steht hinter `#` und erreicht so weder Server-Logs noch den Referer. In der Datenbank liegt nur sein SHA-256.
- Er gilt 30 Minuten und einmal. Ein neuer Aufruf macht den vorigen Link ungültig. Läuft der Kern gerade nicht, gilt der Link ab dem nächsten Start (bis zum Ablauf).
- Auf der Seite `/wiederherstellen` erstellt man einen neuen Passkey. Dabei endet **jede** Sitzung des Kontos, und man ist mit einer neuen Sitzung angemeldet. Danach verlorene Passkeys unter *Sicherheit* entfernen.
- Hat **kein** Konto die Rolle `admin`, erhält das wiederhergestellte Konto beim Einlösen `admin` (Prüfprotokoll: `role.assign` durch `system/roles`). Seit Migration `0007` behält das letzte Konto mit `admin` die Rolle immer; im Normalbetrieb entsteht dieser Zustand nur noch bei Altbeständen, in denen `admin` vorher allein an Kennungen ohne Konto vergeben war (siehe [Rollen: Altbestand](rollen.md#rechtemodell)). Beim Start warnt der Kern in diesem Zustand immer, auch bei `log_level: error`:
  ```
  WARN msg="vos-core: no account holds the admin role, so nobody can manage roles and rights. Run `vos-core recover` on the server as the service user: …"
  ```
- Hat kein Konto `admin` und ist für das Mitglied des gewählten Kontos ein Austritt eingetragen (künftig oder schon erreicht), stellt der Befehl keinen Link aus und endet mit Exit-Code 1, ohne Eintrag `auth.recover_issued`: Das Konto könnte `admin` nicht bekommen (siehe [Rollen](rollen.md#rechtemodell), „Keine neue Rolle nach eingetragenem Austritt“). Die Meldung nennt nur die Konto-Kennung, weder Namen noch Datum. Dann ein anderes Konto mit `--account <kennung>` wählen oder, solange der Austritt in der Zukunft liegt, ihn von jemandem mit `core.members.write` zurücknehmen lassen (siehe [Mitglieder](mitglieder.md#api)); ab dem Austrittstag nennt die Meldung nur noch das andere Konto, weil sich der Austritt dann nicht mehr zurücknehmen lässt. Hat schon ein Konto `admin`, stellt der Befehl den Link wie gewohnt aus.
- Haben Konten `admin`, aber keines ist eine wirksame Administration (Altbestand von vor Migration `0036`, etwa wenn das einzige Konto mit `admin` einen Austritt eingetragen hat), warnt der Kern beim Start ebenfalls, ohne Konto-Kennung oder Namen: ``no effective administrator; run `vos-core recover`, then cancel the leaving date or give admin to another account``. Ausweg siehe [Immer ein Admin](rollen.md#immer-ein-admin).
- Wird der Austritt erst nach dem Ausstellen eingetragen, gelingt das Einlösen trotzdem: Die Person ist mit dem neuen Passkey angemeldet, bekommt `admin` aber nicht. Der Kern schreibt dann eine Warnung ins Log, ohne Konto-Kennung, Namen oder Datum, und im Prüfprotokoll steht nur `auth.recover_used`, kein `role.assign`. Für `admin` dann ein anderes Konto mit `vos-core recover --account <kennung>` wiederherstellen.
- Ausstellen und Einlösen stehen im Prüfprotokoll (`auth.recover_issued` mit Akteur `system/cli`, `auth.recover_used`). Deshalb braucht der Befehl die vorhandene `<data_dir>/core.key`; fehlt sie, endet er mit Exit-Code 2 und legt keine an.

## Prüfprotokoll prüfen

Jeder Eintrag des Prüfprotokolls trägt einen Prüfwert (HMAC-SHA256) über seinen Inhalt und den Prüfwert seines Vorgängers. Der Schlüssel dafür wird aus `core.key` abgeleitet und liegt nicht in der Datenbank. So fällt auf, wenn jemand ohne `core.key` – etwa an einer Kopie der Datenbank oder mit Schreibzugriff nur auf `core.db` – Einträge ändert, einfügt oder löscht. Geprüft wird lokal auf dem Server, als Dienstbenutzer:

```
$ sudo -u vereinos vos-core audit verify
audit log intact: 4711 entries (seq 120–4830), 12 older entries without checksum
```

Bei einem Bruch nennt der Befehl auf der Standardausgabe nur die laufende Nummer des ersten betroffenen Eintrags und den Grund, nie Inhalte. Auf der Fehlerausgabe folgt ein Hinweis auf den nächsten Schritt (siehe [Was tun bei Bruch?](#was-tun-bei-bruch)):

```
audit log broken at seq 2001: mac_mismatch
Next: keep a copy of core.db and core.key and change or delete nothing. See docs/konfiguration.md, section "Was tun bei Bruch?".
```

| Grund | Bedeutung |
|-------|-----------|
| `mac_mismatch` | Der Eintrag wurde geändert oder eingefügt, oder sein Vorgänger fehlt. |
| `head_not_anchored` | Am Anfang fehlen Einträge: Der älteste Eintrag ist weder der Beginn der Kette noch der erste, den die letzte Bereinigung übrig gelassen hat. |
| `legacy_after_chain` | Ein Eintrag ohne Prüfwert steht hinter einem mit Prüfwert. |

- Einträge von vor dieser Funktion (Migration `0012`) haben keinen Prüfwert. Der Befehl zählt sie als „older entries without checksum“; sie fallen mit der Aufbewahrungsfrist weg.
- Der Befehl liest dieselbe Konfiguration wie der Kern, braucht die vorhandenen `core.db` und `core.key` und muss wie `vos-core recover` als Besitzer von `core.db` laufen. Er legt keine Datei an und schreibt keinen Eintrag ins Protokoll. Der Kern darf währenddessen weiterlaufen.
- **Achtung, Migrationen:** Wie der Kern beim Start spielt der Befehl beim Öffnen ausstehende Migrationen in `core.db` ein (etwa nach einem Update, bevor der Kern neu gestartet wurde). Er kann `core.db` also verändern. Für eine forensische Prüfung, etwa eines sichergestellten Backups, deshalb immer an einer Kopie prüfen: `core.db` und `core.key` in ein eigenes Verzeichnis kopieren und den Befehl mit `VOS_DATA_DIR=<kopie>` als Besitzer der Kopie aufrufen.
- Es gibt bewusst keinen Weg über die API: Wer dem Server nicht mehr traut, prüft dort, wo der Schlüssel liegt, und der Schlüssel verlässt den Server nie.
- Ein gefälschter Eintrag der Bereinigung (`audit.purge`) mit verschobenem Anfang fällt auf, wird aber oft nicht an sich selbst gemeldet: Passt der älteste Eintrag nicht zum (gefälschten) neuesten Anker, meldet der Befehl den Bruch am Anfang der Kette (`head_not_anchored` oder `mac_mismatch`), sonst am Bereinigungseintrag selbst (`mac_mismatch`).
- **Grenzen:** Wer den laufenden Server samt Datenordner übernimmt, kann die Kette neu berechnen. Wer nur die neuesten Einträge löscht, fällt nicht auf. Geht `core.key` verloren, bricht die Prüfung schon am ältesten Eintrag, der noch mit dem alten Schlüssel verkettet ist, bis dieser Bestand mit der Frist wegfällt (siehe [core.key und Backup](#corekey-und-backup)).

| Exit-Code | Bedeutung |
|-----------|-----------|
| 0 | Kette intakt |
| 1 | Laufzeitfehler, z. B. keine `<data_dir>/core.db` |
| 2 | falscher Aufruf, ungültige Konfiguration, `core.key` fehlt oder ist unbrauchbar, falscher Benutzer |
| 3 | Kette gebrochen |

Das [Postfach](postfach.md#prüfen) hat eine eigene Kette mit eigenem Befehl: `vos-core inbox verify` (gleiche Exit-Codes, prüft zusätzlich Dokumentzeilen und PDF-Dateien).

### Was tun bei Bruch?

1. **Nichts ändern oder löschen.** Sofort `core.db` und `core.key` (samt `core.db-wal`, falls vorhanden) in ein sicheres Verzeichnis kopieren. Weitere Prüfungen nur noch an dieser Kopie (siehe oben „Achtung, Migrationen“).
2. **Schlüsselverlust ausschließen.** Wurde `core.key` neu angelegt (`vos-core --new-core-key`) oder aus einem falschen Backup zurückgeholt, ist ein Bruch am ältesten Eintrag mit Prüfwert (`mac_mismatch` oder `head_not_anchored`) erwartbar und kein Hinweis auf Manipulation (siehe [core.key und Backup](#corekey-und-backup)). Mit dem richtigen `core.key` aus dem Backup an der Kopie erneut prüfen.
3. **Zeitpunkt eingrenzen.** An der Kopie die Einträge um die gemeldete Nummer ansehen, z. B. `sqlite3 -readonly <kopie>/core.db "SELECT seq, at, action FROM audit_log WHERE seq BETWEEN 1990 AND 2010"`, und ihre Zeit mit Arbeiten am Server abgleichen: Wiederherstellung aus einem Backup, Eingriffe mit `sqlite3`, Wechsel des Datenverzeichnisses.
4. **Lässt sich der Bruch so nicht erklären**, von einem unbefugten Zugriff auf die Datenbank ausgehen: den Vorstand informieren, Zugänge zum Server prüfen und Passwörter wechseln und abklären, ob eine Meldung nach Art. 33 DSGVO nötig ist (72 Stunden).

## Erreichbarkeit im Netz

Dieser Abschnitt gilt für `"tls": "off"`. Mit `"tls": "acme"` spricht der Kern selbst TLS (siehe [TLS mit ACME und systemd](#tls-mit-acme-und-systemd)).

Mit einem `addr` wie `:8300`, `0.0.0.0:8300`, `[::]:8300` oder einer IP des Servers im Netz (z. B. `192.168.1.10:8300`) ist der Kern von anderen Rechnern aus erreichbar. Das ist erlaubt, aber eine bewusste Entscheidung des Admins – die Absicherung liegt dann bei ihm. Nur `127.x.x.x`, `[::1]` und `localhost` gelten als „nur lokal“. Andere Hostnamen werden nicht aufgelöst und gelten im Zweifel als im Netz erreichbar.

Lauscht der Kern nicht nur lokal, protokolliert er beim Start eine Warnung und läuft normal weiter. Die Warnung erscheint immer, auch bei `log_level: error`:

```
WARN vos-core is reachable from the network; securing it (TLS via reverse proxy, firewall, access restrictions) is the administrator's responsibility addr=0.0.0.0:8300
```

Empfehlung:

1. Den Kern auf `127.0.0.1:8300` lassen und einen Reverse-Proxy mit TLS davorsetzen, z. B. [Caddy](https://caddyserver.com/) oder nginx. Nur der Proxy ist dann im Netz erreichbar.
2. Geht das nicht, den Port per Firewall auf bekannte Netze beschränken (z. B. das Vereinsnetz oder ein VPN).
3. Den Kern nie ohne TLS ins Internet stellen.

## Ausgehende Verbindungen

Von sich aus baut der Kern keine Verbindung nach außen auf. Ausnahmen sind TLS mit ACME (siehe unten, nur mit `"tls": "acme"`), ein eingerichteter **KI-Anbieter** (siehe unten), ein freigegebenes **Kern-Update** (siehe unten) und die **externe Anmeldung** (Google, Microsoft oder ein anderer OpenID-Anbieter). Die externe Anmeldung verbindet sich nur, wenn die Administration einen Anbieter mit `vos-core external-login enable` eingeschaltet hat (siehe [Kommandozeile](cli.md#server-befehl-externe-anmeldung)). Dann ruft der Kern beim Anbieter ab:

- die Konfiguration `<issuer>/.well-known/openid-configuration` (bei `enable` und danach höchstens einmal am Tag),
- die öffentlichen Schlüssel (`jwks_uri`; einmal am Tag, bei einem unbekannten Schlüssel höchstens einmal pro Minute erneut),
- den Token-Endpunkt beim Abschluss jeder externen Anmeldung.

Nur `https`, höchstens 10 Sekunden je Anfrage, Antworten höchstens 256 KiB, Weiterleitungen werden nicht verfolgt. Der Kern verbindet sich dabei nur mit öffentlichen Adressen: Löst ein Host (auch ein Endpunkt aus der Discovery) auf eine Loopback-, private (`10/8`, `172.16/12`, `192.168/16`, `fc00::/7`), link-lokale (z. B. `169.254.169.254`), unspezifizierte, Multicast- oder sonst nicht öffentliche Adresse auf, bricht er ab, ohne zu verbinden. Geprüft wird die tatsächlich verwendete Adresse nach der Namensauflösung, also auch bei wechselnden DNS-Antworten. Ein selbst betriebener Anbieter (z. B. Keycloak) muss deshalb unter einer öffentlichen Adresse erreichbar sein. Ein Proxy aus `HTTPS_PROXY` wird **nicht** genutzt, weil die Prüfung hinter einem Proxy nicht greifen würde. Eine Firewall, die ausgehende Verbindungen sperrt, muss für eingeschaltete Anbieter deren Hosts erlauben (Google: `accounts.google.com`, `oauth2.googleapis.com`, `www.googleapis.com`; Microsoft: `login.microsoftonline.com`). Ohne eingeschalteten Anbieter gibt es keine ausgehende Verbindung. Lokal verbindet er sich mit gesetztem `supervisor_socket` mit dem Unix-Socket des Supervisors (kein Netz, siehe [Supervisor verbinden](#supervisor-verbinden)).

**KI-Anbieter:** Unter *Verwaltung → Verein → KI* oder mit `vos-core ai set` eingerichtet, ruft der Kern für Vorschläge der Assistenten `<base_url>/chat/completions` beim eingerichteten Anbieter auf (siehe [Kommandozeile](cli.md#server-befehl-ki-anbieter), [KI-Gateway](datenschutz/ki.md)). `https` zu jeder Adresse außer link-lokalen, Multicast- und unspezifizierten; `http` nur zu Loopback- und privaten Adressen, geprüft bei jeder Verbindung. Höchstens 60 Sekunden je Aufruf, Antworten höchstens 64 KiB, ohne Proxy aus `HTTPS_PROXY`, ohne Weiterleitungen. Ohne Einrichtung keine Verbindung.

**Kern-Update:** Nur nachdem eine Person ein [Kern-Update](stand.md#kern-update) freigegeben hat, lädt der Kern von `release_url` (Standard `github.com`; bis 2026.12.4 war der Standard Codeberg) je für die Ziel- und die installierte Version `SHA256SUMS`, `SHA256SUMS.sig` (je 20 Sekunden, höchstens 64 bzw. 16 KiB) und das Paket (höchstens 256 MiB, 30 Minuten). Nur `https`, auch nach Weiterleitungen (höchstens 5; GitHub leitet Release-Dateien auf seinen Speicher für Release-Dateien um), 10 Sekunden Verbindungsaufbau, 30 Sekunden bis zur Antwort, ohne Proxy aus `HTTPS_PROXY`. Der root-Dienst `vos-upgrade`, der das Paket einspielt, hat selbst kein Netz.

**TLS mit ACME:** Mit `"tls": "acme"` spricht der Kern außerdem mit dem ACME-Verzeichnis aus `acme_directory_url` (Standard Let's Encrypt, `acme-v02.api.letsencrypt.org`) und für den Probelauf mit Let's Encrypt Staging (`acme-staging-v02.api.letsencrypt.org`). Nur `https`, mit Zeitlimit (10 Sekunden Verbindungsaufbau, 30 Sekunden je Anfrage), ohne Proxy aus `HTTPS_PROXY`, ohne Weiterleitungen. Dazu kommt der Selbsttest: Der Kern ruft seine eigenen, per DNS aufgelösten Adressen auf Port 80 auf (`/.well-known/acme-challenge/…`, 15 Sekunden). Eine Firewall für ausgehende Verbindungen muss diese Hosts und Port 80 zu den eigenen Adressen erlauben. Details: [TLS mit ACME](tls.md). Der Schritt „Domain“ der Oberfläche fragt auf Knopfdruck zusätzlich das DNS und probt mit `"tls": "acme"` Port 80 nur öffentlicher Adressen; mit `"tls": "off"` nur DNS (siehe [In der Oberfläche](tls.md#in-der-oberfläche)). Externe Dienste zum Ermitteln der eigenen IP fragt er nicht.

## Konfigurationsdatei

- Pfad: `VOS_CONFIG`, sonst `/etc/vereinos/core.json`.
- Fehlt die Standarddatei, gelten Standardwerte und Umgebung (praktisch für die Entwicklung).
- Fehlt eine per `VOS_CONFIG` angegebene Datei, ist das ein Fehler.
- Die Datei enthält genau ein JSON-Objekt. Unbekannte Schlüssel, weitere Daten nach dem Objekt und Dateien über 1 MiB werden abgelehnt. Syntaxfehler nennen Zeile und Spalte.
- Auf Linux und macOS darf die Datei nicht für alle schreibbar sein (`chmod o-w`).
- Auf Linux und macOS muss die Datei `root` oder dem Benutzer gehören, unter dem `vos-core` läuft. So kann kein anderer lokaler Benutzer z. B. `addr` oder `data_dir` umbiegen. Sonst startet der Kern nicht:
  ```
  config file /etc/vereinos/core.json: owned by uid 1001, must be owned by root or the user running vos-core (uid 998), fix with chown
  ```
  Behebung: `chown root /etc/vereinos/core.json` oder – wenn `vos-core` unter einem eigenen Dienstbenutzer läuft – `chown <dienstbenutzer> /etc/vereinos/core.json`. Unter Windows wird der Besitzer nicht geprüft.
- Die Datei gehört nicht in allgemein schreibbare Verzeichnisse wie `/tmp` – auch nicht über `VOS_CONFIG`. Dort könnte ein anderer Benutzer sie ersetzen, bevor der Kern sie liest.
- Empfohlen: `/etc/vereinos/core.json`, Besitzer `root`, Modus `0644`; der Ordner `/etc/vereinos` gehört ebenfalls `root` und hat Modus `0755`. `sudo vos-core config set|unset` schreibt nur in einen solchen Ordner (siehe [Ändern ohne Texteditor](#ändern-ohne-texteditor)).
- Ein Schlüssel mit `null` gilt als nicht gesetzt.

Beispiel `/etc/vereinos/core.json`:

```json
{
  "addr": "127.0.0.1:8300",
  "data_dir": "/var/lib/vereinos",
  "log_level": "info",
  "member_retention_years": 3,
  "public_url": "https://verein.example"
}
```

## Ändern ohne Texteditor

Einzelne Schlüssel ändert `vos-core config`, ohne dass jemand JSON von Hand schreibt (fehlende Kommas oder Anführungszeichen würden den Start verhindern):

```sh
sudo vos-core config set public_url https://verein.example
sudo vos-core config set tls acme
sudo vos-core config unset addr          # Schlüssel entfernen, dann gilt der Standard
vos-core config get tls                  # Wert aus der Datei, sonst der Standard (Hinweis auf stderr)
sudo systemctl restart vos-core          # der Kern liest die Datei nur beim Start
```

- **Datei:** dieselbe wie beim Start, also `VOS_CONFIG`, sonst `/etc/vereinos/core.json`. Fehlt sie, legt `set` sie an (samt Ordner, Modus `0644`, Besitzer ist der aufrufende Benutzer, mit `sudo` also `root` wie empfohlen).
- **Benutzer:** Die Datei gehört `root` (empfohlen) und ist nur für ihn schreibbar, daher `sudo vos-core config …` – nicht `sudo -u vereinos` wie bei `tls` oder `ingress`, denn die Datenbank wird nicht angefasst. Ohne Schreibrecht nennt der Befehl genau das und schlägt `sudo` vor.
- **Prüfung:** Nach der Änderung muss die Datei dieselbe Prüfung bestehen wie beim Start (Standardwerte < Datei), einschließlich der Regeln für `"tls": "acme"` (z. B. `public_url` mit `https://` ohne Port, kein `addr`). Sonst ändert sich nichts, und jeder Fehler steht mit Schlüssel und Wert da. Ist `addr` der Grund, nennt der Befehl `sudo vos-core config unset addr`. Reihenfolge beim Umstieg auf ACME deshalb: erst `public_url`, dann `tls`.
- **Schreiben:** in eine temporäre Datei im selben Ordner, dann umbenennen. Der Befehl öffnet den Ordner dafür einmal und arbeitet danach nur noch über diesen geöffneten Ordner; tauscht jemand den Pfad zwischendurch gegen einen Link, landet trotzdem nichts an einer anderen Stelle. Der Kern liest so nie eine halbe Datei. Modus, Besitzer und Gruppe der alten Datei bleiben, ein symbolischer Link bleibt ein Link (geschrieben wird sein Ziel). Alle anderen Schlüssel behalten Wert und Reihenfolge; die Datei wird einheitlich mit zwei Leerzeichen eingerückt. Ein doppelt vorhandener Schlüssel bleibt nur einmal stehen.
- **Werte:** Zahlen (`member_retention_years`) als ganze Zahl, Listen (`trusted_proxies`) durch Komma getrennt wie in `VOS_TRUSTED_PROXIES`, alles andere als Text. Eine leere Liste (`sudo vos-core config set trusted_proxies ""`, ebenso `" , "`) steht als `[]` in der Datei und heißt wie der Standard: keinem Proxy glauben.
- **Ordner unter root:** Läuft der Befehl als `root` (mit `sudo`), schreibt `set`/`unset` nur in einen Ordner, der `root` gehört und weder für die Gruppe noch für andere schreibbar ist (auch nicht mit Sticky-Bit wie `/tmp`). Sonst könnte ein anderer Benutzer, etwa der Dienstbenutzer, die Datei gegen einen Link tauschen und `root` eine Datei an eine fremde Stelle schreiben lassen. Geprüft wird nur der Ordner, in dem die Datei liegt (bei einem Link: der Ordner des Ziels). Andernfalls ändert sich nichts, Exit-Code `2`:
  ```
  config file /srv/vereinos/core.json: directory /srv/vereinos: owned by uid 998, not root and writable by group or others (mode 0775); as root, vos-core config only writes into a directory that belongs to root and that nobody else may write to, fix: sudo chown root /srv/vereinos && sudo chmod go-w /srv/vereinos
  ```
  Behebung: den Befehl hinter `fix:` ausführen (ein Pfad mit Leerzeichen steht dort schon in Anführungszeichen), oder die Datei in einen solchen Ordner legen. Legt `set` den Ordner selbst neu an, bekommt er unabhängig von der umask den Modus `0755`; vorhandene Ordner ändert der Befehl nie. `get` liest nur und prüft den Ordner nicht; ohne `root` gilt die Regel nicht.
- **Umgebung:** Die Prüfung nutzt nur die Datei. Setzt die Umgebung des aufrufenden Befehls den Schlüssel (etwa `VOS_PUBLIC_URL`, `VOS_TLS`), warnt `vos-core config` deutlich: Die Variable hat [Vorrang](#vorrang), der Wert in der Datei wirkt nicht, solange sie gesetzt ist. Variablen aus `Environment=` der systemd-Unit sieht der Befehl nicht; dort selbst nachsehen.
- **Ausgabe:** neuer Wert und Datei, danach der Hinweis auf den Neustart mit `sudo systemctl restart vos-core` (die Unit des Pakets heißt `vos-core.service`; heißt der Dienst anders, dessen Name). Ist der Wert schon gesetzt, ändert sich nichts und es folgt kein Neustart-Hinweis.
- **Exit-Codes:** `0` Erfolg (auch ohne Änderung), `2` bei jedem Fehler (falscher Aufruf, unbekannter Schlüssel, ungültiger Wert, kaputte oder für alle schreibbare Datei, unsicherer Ordner unter `root`, fehlendes Schreibrecht). Dann bleibt die Datei unverändert.

## Vorrang

Standardwert < Datei < Umgebungsvariable. Eine gesetzte, aber leere Variable (`VOS_ADDR=`) gilt als nicht gesetzt.

Unbekannte `VOS_*`-Variablen (z. B. der Tippfehler `VOS_ADRR`) sind kein Fehler: Der Kern protokolliert beim Start eine Warnung mit ihren Namen (nie mit Werten), unabhängig von `log_level`. Das Präfix dürfen später auch andere Werkzeuge nutzen. Beispiel:

```
$ VOS_ADRR=0.0.0.0:8300 vos-core
…
WARN unknown VOS_ environment variables, not used by vos-core names=[VOS_ADRR]
```

Der Kern lauscht dann weiter auf dem bisherigen `addr` – gemeint war hier `VOS_ADDR`.

Beim Start protokolliert der Kern `addr`, `data_dir`, `log_level`, `member_retention_years`, `public_url`, `trusted_proxies`, `supervisor_socket` und die genutzte Konfigurationsdatei (`none`, wenn keine gelesen wurde). Mit `"tls": "acme"` stehen statt `addr` dort `tls`, `tls_http_addr`, `tls_https_addr` und `acme_directory_url`. Diese Zeile richtet sich nach `log_level` und fehlt bei `warn` oder `error`; die Start-Warnungen oben erscheinen dagegen immer.

## Fehlermeldungen und Exit-Codes

Bei ungültiger Konfiguration erscheinen alle Fehler auf einmal auf stderr, je Fehler eine Zeile:

```
$ VOS_ADDR=8300 VOS_LOG_LEVEL=verbose vos-core
vos-core: invalid configuration:
  - addr: "8300" is not host:port, e.g. 127.0.0.1:8300 (from VOS_ADDR)
  - log_level: "verbose" is not one of debug, info, warn, error (from VOS_LOG_LEVEL)
```

| Exit-Code | Bedeutung                                                    |
|-----------|--------------------------------------------------------------|
| 0         | regulär beendet (z. B. nach SIGTERM)                         |
| 1         | Laufzeitfehler, z. B. Adresse bereits belegt, Datenbank `<data_dir>/core.db` nicht zu öffnen oder `<data_dir>/core.lock` belegt (ein zweiter Kern oder `vos-core backup restore` läuft auf demselben Datenordner, siehe [Backup](backup.md)) |
| 2         | ungültige Konfiguration oder unbrauchbare `core.key`, Server wurde nicht gestartet |

Einen unbekannten Befehl (etwa `vos-core bakup`) meldet der Kern ebenfalls mit Exit-Code 2 und einer kurzen Hilfe, ohne die Konfiguration zu laden oder den Server zu starten; `vos-core version` (oder `--version`) gibt nur die Version aus, `vos-core help` die Hilfe, beide mit Exit-Code 0.

Exit-Code 2 heißt: Konfiguration korrigieren, ein Neustart ist zwecklos. Dienst-Manager sollten den Dienst dann nicht ständig neu starten (bei systemd z. B. `RestartPreventExitStatus=2`).

Hinweis: `go run` meldet den Exit-Code des Programms als `exit status 2` und beendet sich selbst mit 1. Das gebaute Programm liefert 2.

## Wo landen die Meldungen?

Alle Meldungen des Kerns – Startprotokoll, Warnungen und Konfigurationsfehler – gehen nach stderr.

- Im Terminal erscheinen sie direkt.
- Läuft der Kern als systemd-Dienst, stehen sie im Journal: `journalctl -u <dienst>` (mit `-f` laufend, mit `-b` seit dem letzten Systemstart).

Mit dem Debian-Paket heißt der Dienst `vos-core` (Alias `vereinos`): `sudo journalctl -u vos-core`. Die Units stehen in [`packaging/systemd/`](../packaging/systemd/), die Einrichtung in [Installation](installation.md).
