# Installation fragt verständlich nach Internetadresse und Port

## Ziel
Beim VM-Test hat `install.sh` nicht nach der Domain gefragt. `--domain` und `sh -s --` lassen sich auf einer VNC-Konsole ohne Einfügen kaum tippen. Ein belegter Port 80/443 bricht die Installation ab, und die Docker-Meldung versteht ohne IT-Wissen niemand. Danach führt `curl -fsSL …/get.sh | sh` ohne Optionen durch die Installation: Es stellt einfache Fragen auf Deutsch oder Englisch, nennt und prüft die DNS-Einträge, bietet bei Apache/nginx den Betrieb dahinter an und sagt am Ende klar, was im Browser zu tun ist.

## Umfang
Der Kern bleibt unverändert, ebenso die Datenbank (keine Migration). Geändert werden `packaging/install.sh`, `packaging/get.sh`, die Tests in `packaging/` und die Doku (de).
1. **Sprache:** Neue Hilfsfunktion `say <en> <de>` in beiden Skripten. Deutsch, wenn die erste gesetzte Variable aus `LC_ALL`, `LC_MESSAGES`, `LANG` mit `de` beginnt, sonst Englisch. Begründung: Die Zielgruppe ist die deutschsprachige Vereinsleitung, bisher gab es nur Englisch. Die Tests setzen `LC_ALL=C` und bleiben damit englisch. Bestehende englische Meldungen (`Nothing was changed.` usw.) bleiben wörtlich gleich, damit die bisherigen Tests und die Doku stimmen. `TestGetShText` erlaubt diese drei Variablen ausdrücklich: Sie wählen nur Text, keine Adresse, Version oder Schlüssel.
2. **Fragen nur über das Terminal:** Ganz oben in `install.sh` steht `TTY=/dev/tty`, die Tests ersetzen diese Zeile. Gefragt wird nur, wenn `(: <"$TTY")` klappt. Die Antworten kommen von `$TTY`, nicht von stdin, deshalb klappt das auch bei `curl | sh`. Die Domain fragt das Skript nicht, wenn `--domain` oder `--yes`/`-y` gegeben ist oder kein Terminal da ist. Dann gilt das bisherige Verhalten, also keine Domain. `get.sh` stellt keine eigene Domain-Frage mehr und reicht nur die Optionen weiter, das Fragen übernimmt `install.sh`. Damit klappt der Aufruf ganz ohne Optionen: `curl -fsSL https://…/get.sh | sh`.
3. **Domain-Frage** (nach den Systemprüfungen, vor der Port-Prüfung): „Unter welcher Internetadresse soll VereinOS erreichbar sein, z. B. verein.example? Leer lassen, wenn du erst testen willst:“ / „Which web address should VereinOS use, e.g. club.example? Leave empty to test first:“. Ungültige Eingaben werden mit der bisherigen Prüfung (Hostname, nicht localhost) erklärt, danach fragt das Skript erneut, höchstens dreimal. Dann gilt „leer“ und die Installation läuft weiter.
4. **DNS nennen und prüfen** (mit Domain, nach der Installation): Die Tabelle kommt wie bisher aus `public_addrs`. Neu ist die Prüfung `check_dns`: `getent ahostsv4`/`ahostsv6` für `<domain>` und einen Zufallsnamen `<12 a-z0-9>.<domain>` (für `*.<domain>`, wie im Einrichtungsschritt „Domain“). Die Antworten werden mit den eigenen öffentlichen Adressen verglichen. Je Name meldet das Skript „stimmt“, „fehlt noch“ oder „zeigt auf eine andere Adresse (…)“. Ohne öffentliche Adresse auf den Schnittstellen (NAT) zeigt es nur, was der Name ergibt. Mit Terminal folgt bei Abweichung: „Trag die Einträge jetzt beim Anbieter deiner Domain ein. Enter = noch einmal prüfen, w = weiter (das kann einige Minuten dauern)“. Ohne Terminal gibt es nur die Meldung, nie einen Abbruch.
5. **Port 80/443 belegt:** Ohne Domain ist das kein Fehler, nur ein Hinweis, denn der Kern lauscht dann nur auf `127.0.0.1:8300`. Mit Domain nennt das Skript den Programmnamen aus `ss -Hltnp` (z. B. „nginx“, „apache2“) und fragt: „Port 80/443 benutzt schon <prog>. VereinOS kann hinter <prog> laufen: <prog> nimmt die Anfragen an und reicht sie weiter. Dafür musst du danach ein paar Zeilen in seine Konfiguration einfügen. So einrichten? [J/n]“. Bei Nein bricht es wie bisher ab (Exit 2, nichts geändert). Ohne Terminal entscheidet die neue Option `--proxy` (Kurzform `-p`), ohne sie folgt der Abbruch mit verständlicher Meldung. Im Proxy-Modus setzt das Skript per `vos-core config set`: `public_url https://<domain>`, `tls off`, `trusted_proxies 127.0.0.1,::1`. `addr` bleibt ungesetzt (`127.0.0.1:8300`). Am Webserver ändert es nichts.
6. **Snippets:** Das Skript schreibt `/etc/vereinos/webserver/nginx.conf` bzw. `apache.conf` (root, 0644; bei unbekanntem Programm beide) und gibt sie aus.
   - nginx: `server_name <d> *.<d>`, `listen 443 ssl` (IPv4/6) mit den Pfaden `/etc/letsencrypt/live/<d>/…`, Weiterleitung 80→443, `proxy_pass http://127.0.0.1:8300`, `proxy_set_header Host $host`, `X-Forwarded-For $proxy_add_x_forwarded_for`, `client_max_body_size 0` (die Grenzen setzt der Kern).
   - Apache: `ServerName`/`ServerAlias *.<d>`, `ProxyPreserveHost On`, `ProxyPass`/`ProxyPassReverse`, `LimitRequestBody 0`, SSL-Zeilen, dazu den Hinweis `a2enmod proxy proxy_http ssl`.
   - Der Text sagt ehrlich, dass der Webserver das Zertifikat besorgt. Module unter `*.<d>` brauchen ein Wildcard-Zertifikat oder je Modul eines (Link zu `docs/ingress.md#zertifikate`).
   - Ein zweiter Lauf mit derselben Konfiguration fragt nicht erneut.
7. **Docker-Frage** (j/n, Standard Ja, denn ohne Container geht nichts verloren): „Auf diesem Server ist schon Docker eingerichtet. VereinOS bringt ein eigenes, abgesichertes Docker mit und schaltet das vorhandene ab. Darin laufen keine Programme, es geht nichts verloren. Abschalten und weitermachen? [J/n]“. Akzeptiert werden j/ja/y/yes/Enter bzw. n/nein/no. Ohne Terminal: „… Ohne Bildschirm-Eingabe kann ich nicht fragen: starte den Befehl in einer Konsole oder hänge -y an.“
8. **Abschluss-Text:**
   - Mit Domain: Schritte nummeriert. (1) DNS-Einträge nur, wenn sie noch nicht stimmen. (2) Im Proxy-Modus: Snippet einfügen und Webserver neu laden. (3) „Öffne im Browser: https://<d>/einrichten“. (4) „Gib diesen Einmal-Code ein (60 Minuten gültig, einmal): …“. (5) Backup-Schlüssel. Kein `ssh -L`.
   - Ohne Domain: Der Tunnel wird in einfachen Worten erklärt. „Auf deinem eigenen Rechner (nicht hier) eingeben:“ `ssh -L 8300:localhost:8300 root@<erste öffentliche IP oder <server>>`, danach `http://localhost:8300/einrichten`. Dazu der Hinweis, dass ein Passkey nur für die Adresse gilt, unter der er angelegt wurde: Wer VereinOS dauerhaft nutzt, richtet besser zuerst die Domain ein (gleichen Befehl noch einmal starten).
   - Die Abschluss-Zeile von `get.sh` sagt das ebenfalls ohne `--domain`.
9. **Lows aus `ideen.md` („get.sh Lows“):**
   - In `installation.md` stimmt der Satz „muss lauten“ beim kurzen Weg nicht mehr, er wird ersetzt. Der Kasten nennt Widerruf (`SECURITY.md`) und `allowed_signers` alter Tags.
   - „ändert nichts am Server, außer der Nachinstallation fehlender Prüfwerkzeuge“.
   - Der Einzeiler bleibt zum Tippen kurz. Eine gehärtete Variante mit `--proto '=https' --tlsv1.2` zum Einfügen kommt darunter.
   - `-y` steht in der usage von `get.sh`, die zu lange Kommentarzeile wird umbrochen.
   - Tests: ein Fall „nur curl fehlt“; der id-Stub ruft das echte `id` über einen im Test ermittelten Pfad auf statt fest `/usr/bin/id`; „first half of a download“ wird ein Tabellenfeld statt Namensvergleich.
10. **Doku:**
   - `docs/installation.md`: Kurzer Weg ohne Optionen, Fragen, Sprache, Abschnitt „Hinter Apache oder nginx“ mit beiden Snippets, `--proxy`/`-p`, Voraussetzungen angepasst.
   - `docs/tls.md`, Einrichten Schritt 4: statt „muss vorher aus“ der Hinweis auf den Proxy-Modus.
   - `docs/konfiguration.md#reverse-proxy`: Verweis auf das Apache-Snippet.

## Nicht im Umfang
Änderungen am Kern und an der Oberfläche. Kein Eingriff in Apache/nginx-Konfigurationen und kein Neustart fremder Dienste. Kein whiptail/dialog. Keine kurze Adresse (eigene Domain/Weiterleitung) für `get.sh`. Kein cloud-init-Starttext (Job „Installation ohne Terminal“). Kein Zugriff im lokalen Netz ohne Domain.

## Akzeptanzkriterien
1. `TTY` durch Datei mit Antworten ersetzt, `LC_ALL=C`: Leere Domain-Antwort ergibt das bisherige Verhalten. `verein.example` ergibt dieselben `config set`-Aufrufe wie `--domain verein.example`. Zwei ungültige Antworten und dann eine gültige ergeben die gültige, drei ungültige ergeben „leer“.
2. Ohne Terminal (`setsid`, `TTY` nicht lesbar) fragt das Skript nicht und wartet nicht. Mit `--domain` oder `-y` wird die Domain nicht abgefragt.
3. `LANG=de_DE.UTF-8` ergibt die deutschen Fragen und den deutschen Abschluss-Text. `LC_ALL=C LANG=de_DE.UTF-8` ergibt Englisch. Alle bestehenden Tests in `packaging/` bleiben unverändert grün.
4. Ein `ss`-Stub meldet `nginx` auf :443, mit Domain: Antwort „n“ ergibt Exit 2 und „Nothing was changed.“. Antwort „j“ bzw. `--proxy` ohne Terminal ergibt `config set public_url https://verein.example`, `tls off`, `trusted_proxies 127.0.0.1,::1`, die Datei `nginx.conf` mit `proxy_set_header Host $host` und `server_name verein.example *.verein.example`, aber keinen Aufruf von `nginx`, `apache2ctl` oder `systemctl reload|restart` für fremde Dienste. Ohne Domain bleibt es beim Hinweis, ohne Abbruch.
5. Ein `apache2`-Stub ergibt `apache.conf` mit `ProxyPreserveHost On` und `ServerAlias *.verein.example`.
6. Docker-Frage: Enter oder „j“ geht weiter, „n“ ergibt Exit 2. Ohne Terminal und ohne `-y` erscheint die neue Meldung mit „-y“.
7. Ein `getent`-Stub liefert die eigene Adresse und meldet „stimmt“. Eine fremde Adresse ergibt „zeigt auf eine andere Adresse“, ein leeres Ergebnis „fehlt noch“. Mit Terminal: Enter prüft erneut, „w“ geht weiter. Ohne Terminal gibt es keinen Abbruch.
8. Abschluss-Text (Erweiterung von `TestInstallShNextSteps`): Mit Domain enthält er kein `ssh -L`. Ohne Domain enthält er den Tunnel mit der Stub-IP `203.0.113.7` und den Passkey-Hinweis.
9. `TestGetSh`: Der Aufruf ohne Optionen läuft durch, `install.sh` bekommt nur `--deb …`. `--proxy`/`-p` und `-y` werden weitergereicht. Der neue Fall „nur curl fehlt“ installiert `curl ca-certificates`.
10. In keiner Frage muss man `--` tippen. Ein Test prüft, dass keine Frage- oder Abschluss-Zeile von `install.sh` und `get.sh` die Zeichenfolge ` --` als Aufforderung enthält, außer in Snippets.
11. `./scripts/check` ist grün. Ein Testlauf auf einer frischen Debian-13-VM mit `curl -fsSL …/get.sh | sh` an der VNC-Konsole wird im Job-Bericht festgehalten (Mensch).

## Sicherheit & Datenschutz
- `trusted_proxies` nur `127.0.0.1,::1`, nie ein Netz: Der Webserver läuft auf demselben Rechner.
- `addr` bleibt auf `127.0.0.1`, der Kern wird also nicht im Netz geöffnet. Die Snippet-Dateien enthalten nur die Domain.
- Die Domain und die DNS-Antworten erscheinen nur auf dem Terminal, kein Logfile. Der Einmal-Code steht weiter nur auf dem Terminal.
- `getent` nutzt den Resolver des Servers, es wird kein externer Dienst gefragt.
- Eingaben werden vor jeder Verwendung mit der bestehenden Hostname-Prüfung gefiltert. Sie gelangen nie ungeprüft in `printf`-Formatstrings oder Snippets.
- Fragen und Abbrüche ändern weiterhin nichts vor „Install“, Exit 2 heißt weiterhin: nichts geändert.

## Bedienung
Es handelt sich um eine Terminal-Oberfläche, nicht um die Web-Oberfläche. Daher gibt es kein i18n-Paket, die Texte stehen paarweise in `say`. „Später“ heißt bei der Domain-Frage leer lassen, bei der DNS-Prüfung „w“. „Jetzt nicht“ heißt beim Proxy-Angebot „n“: Das Skript bricht ab, ohne etwas zu ändern. Der Ton ist einfach und duzend, ohne Fachwörter. Fachbegriffe kommen nur in Klammern vor (z. B. „(DNS)“, „(Reverse-Proxy)“).

## Vorbild
- YunoHost `postinstall`: fragt die Domain interaktiv, danach folgt die Diagnose der DNS-Einträge mit „stimmt/fehlt“.
- rustup/Pi-hole-Installer: fragen bei `curl | sh` über `/dev/tty`.
- Übernommen wird nur das Muster, keine Abhängigkeit.

## Später
- **Entscheidung des Maintainers (Sicherheit): „im lokalen Netz ohne Domain erreichbar machen“.** Das würde bedeuten: `addr` auf `0.0.0.0` und http ohne TLS. Passkeys gehen nicht mit IP-Adressen, Cookies sind `Secure`. Nötig wären z. B. ein `.local`-/Router-Name mit eigenem Zertifikat. Wird nicht gebaut, bis der Maintainer entscheidet.
- Kurze Adresse für `get.sh` (Tippen an VNC-Konsolen).
- Die Proxy-Konfiguration auch in Verwaltung → Domain anzeigen.
- Caddy-Snippet.
