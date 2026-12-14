## Runde 1
Status: FERTIG
Commits: beaf336af Ask for domain, web server and Docker on the terminal
Geändert:
- `packaging/install.sh`: `TTY=/dev/tty` oben, Terminal einmal auf fd 3 geöffnet (Antwortdatei wird zeilenweise gelesen), `msg`/`say` (de/en), Domain-Frage mit höchstens 3 Versuchen, Prüfung über `normalize_domain`/`domain_problem` (lehnt jetzt auch Zeilenumbrüche/Steuerzeichen ab, Anzeige über `shown`), Port-Prüfung mit Programmname aus `ss -Hltnp`, Proxy-Modus (`--proxy`/`-p`, Frage [J/n], Snippets nginx/apache nach `/etc/vereinos/webserver/`, `public_url`/`tls off`/`trusted_proxies 127.0.0.1,::1`), Docker-Frage mit Standard Ja, `check_dns` per `getent` mit Zufallsname, nummerierter Abschluss, Tunnel ohne Domain mit erster öffentlicher IP und Passkey-Hinweis; alle Meldungen zweisprachig, englische wörtlich wie bisher.
- `packaging/get.sh`: `say`/`msg`, keine eigene Domain-Frage mehr, reicht `--proxy`/`-p` weiter, `-y`/`-p` in der usage, Kommentar umbrochen, Abschluss-Hinweis ohne `--domain` (nur wenn install.sh nicht fragen konnte: kein Terminal oder `-y`), Root-Hinweis endet auf `| sudo sh`.
- `packaging/installsh_test.go` (neu): Harness, das install.sh mit umgebogenen Pfaden gegen Stubs ausführt (id, dpkg, dpkg-deb, stat, ss, systemctl, apt-get, vos-core, ip, journalctl, getent, nginx, apache2ctl …); Tests für Domain-Frage, kein Terminal, Sprache, Proxy, Docker, DNS, Abschluss, public_url-Vorrang, `--`-Freiheit, echtes Pseudo-Terminal.
- `packaging/nextsteps_test.go`: `TestInstallShNextSteps` und `TestInstallShDomainOverLocalPublicURL` in den neuen Harness verschoben (Fälle und Prüfungen übernommen, siehe Hinweise).
- `packaging/getsh_test.go`: LC_ALL/LC_MESSAGES/LANG erlaubt, Fälle „no options“, `-p -y`, `--proxy`, Deutsch, `LC_ALL=C` vor `LANG`, „nur curl fehlt“; id-Stub über ermittelten Pfad, `anyExit` statt Namensvergleich.
- `scripts/check`: `TestInstallShTerminal` im Host-Lauf (braucht `script` aus util-linux, fehlt im Go-Image).
- `docs/installation.md`: kurzer Weg ohne Optionen plus gehärtete Variante, „Fragen statt Optionen“, Sprache, Lows aus ideen.md (Fingerabdruck-Satz ersetzt, „außer der Nachinstallation fehlender Prüfwerkzeuge“, Kasten mit Widerruf/`allowed_signers` alter Tags), neuer Abschnitt „Hinter Apache oder nginx“ mit beiden Snippets, Prüfliste/Abschluss/Fehlersuche angepasst.
- `docs/tls.md` (Schritt 4, Fehlersuche) und `docs/konfiguration.md#reverse-proxy`: Verweis auf den Proxy-Modus bzw. das Apache-Snippet.

Prüfungen: ./scripts/check – grün (inkl. Host-Lauf mit TestGetSh, TestInstallGuide, TestInstallShTerminal; ShellCheck über Docker). Zusätzlich alle `TestInstallSh*`/`TestInstallTexts*` im Container `debian:13` (dash, `script`/`setsid` aus util-linux) grün, einschließlich Pseudo-Terminal. Die deutsche Ausgabe eines interaktiven Laufs (leer/ungültige Eingabe, Proxy, Docker, DNS falsch) habe ich gelesen.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Bestehende Tests geändert, wo die Spec es verlangt:** „Alle bestehenden Tests bleiben unverändert grün“ widerspricht AC 8 und Punkt 8/10 der Spec: Der alte Fall „without domain“ verlangte `--domain <domain>` und verbot `203.0.113.7`; jetzt nennt der Tunnel die Stub-IP und es gibt keinen `--`-Aufruf mehr („denselben Befehl noch einmal starten“). Ebenso prüfte `TestGetSh` den alten Hinweis „run the same command again with --domain“. Beide Erwartungen sind angepasst, alle übrigen Prüfungen dieser Tests sind erhalten. Die zwei install.sh-Tests liefen bisher auf ausgeschnittenen Teilen des Skripts; mit Funktionen und Fragen ging das nicht mehr sinnvoll, sie laufen jetzt auf dem ganzen Skript.
- **Reihenfolge:** Systemprüfungen → Domain (Frage + Prüfung) → Ports/Proxy → Docker → Install. Exit 2 bei „n“ bleibt vor jeder Änderung (Test prüft: kein `apt-get` bei Exit 2).
- **`-y` beantwortet die Proxy-Frage nicht** (nur `-p`), weil sie die Webserver-Einrichtung ändert; mit Terminal und `-y` wird sie trotzdem gestellt, ohne Terminal bricht es mit Hinweis auf `-p` ab.
- **`--proxy` mit Domain gilt auch bei freien Ports** (Webserver evtl. noch nicht gestartet); ohne Domain wird `--proxy` ignoriert.
- **Zweiter Lauf:** Mit Terminal und vorhandener `https://`-public_url übernimmt das Skript die Domain ohne Frage; Proxy-Modus ohne Frage, wenn `tls off` und `trusted_proxies 127.0.0.1,::1` schon gesetzt sind. `tls off` wird im Proxy-Modus immer ausdrücklich in die Datei geschrieben (Standard ist zwar off), ein Neustart nur bei echter Änderung.
- **fd 3** bleibt für die Fragen offen; `apt-get` bekommt es geschlossen (`3<&-`), weil debconf in Maintainer-Skripten fd 3 benutzt.
- **DNS:** `getent ahostsv6` filtert `::ffff:`-Adressen; „stimmt“ heißt: Name löst auf und alle Antworten sind eigene Adressen. Ohne öffentliche Adresse (NAT) gilt ein aufgelöster Name als ok (keine Wiederholungsfrage). Fehlt `getent`, kein Abbruch, Hinweis.
- **Snippets:** nginx zusätzlich `proxy_buffering off` (Event-Streams des Chats); Apache-Redirect braucht `rewrite`, daher `a2enmod proxy proxy_http ssl rewrite`. Link auf `docs/ingress.md#zertifikate` als Codeberg-URL (branch main), da install.sh ohne Repository läuft.
- **AC 11 (Mensch):** Ein Testlauf auf einer frischen Debian-13-VM mit `curl -fsSL …/get.sh | sh` an der VNC-Konsole steht noch aus; er braucht ein Release mit diesem `get.sh`. `scripts/release` wurde nicht aufgerufen.

## Runde 2
Status: FERTIG
Commits: b11faa240 Address review: honest proxy offer, HSTS, plain-language texts · db5f6ff8a Merge branch 'main' into factory/install-fragen-545e · adc812bbc Lead the install guide with the 2026.12.4 way
Geändert:
- packaging/install.sh – nginx-Snippet mit `proxy_request_buffering off;` und HSTS, Apache-Snippet mit HSTS und `headers` bei a2enmod; Proxy-Angebot ehrlich (Zertifikate für Domain und Wildcard, Datei kopieren, Standard N), Abbruch nennt nächsten Schritt; Abschluss druckt die Snippets nicht mehr, sondern `cp`/`ln`/`a2ensite`/Neuladen und `cat <datei>`; Domain-Frage nimmt `http(s)://` und `/` am Ende weg, fragt bei `www.` nach; zweiter Lauf übernimmt `public_url` nur bei gültiger Domain; Server-Typ-Hinweis (KVM statt Container) bei systemd/cgroup/userns; alle restlichen englischen Meldungen über `msg` (public_url, apt-get, Neustart, Container); Docker: keine Frage auf frischem Server, Container auch über `docker ps -aq` (anderes data-root), Text „(geprüft)“; Uhr-Warnung mit `timedatectl set-ntp true`; Abschluss ohne Domain mit Empfehlung, PowerShell, Platzhalter DEINE-SERVER-ADRESSE, `adduser verein` bei gesperrtem root, Passkey erklärt; Backup-Schritt verweist auf den Assistenten im Browser statt keygen; DNS-Tabelle erklärt A/AAAA; usage mit „Internetadresse (Domain)“ und „-p nur mit Domain“.
- packaging/get.sh – usage auf Deutsch, `--proxy` „nur mit Domain“, Downloadfehler mit Abhilfe (`ping -c 1 codeberg.org`) und Hilfe-URL, Prüffehler „nicht deine Schuld … Hilfe: <URL>“.
- packaging/installsh_test.go – neue Texte; neue Fälle: https:// und / entfernt, www. ja/nein, zweiter Lauf mit `public_url` mit Port, Proxy Enter = nein, unbekanntes Programm, -p ohne Domain, Snippets mit HSTS/request buffering, keine Snippet-Zeilen in der Ausgabe, Docker frischer Server ohne Frage, Container laut `docker ps`, Abschluss ohne Domain/Adresse, Backup ohne keygen; Stubs `docker`, `dpkg-query` umschaltbar.
- packaging/getsh_test.go – Hilfe-URL als erlaubte Adresse, Ausgabe der Abhilfe bei Download- und Signaturfehler geprüft.
- packaging/guide_test.go – nimmt den ersten sh-Block mit `v=<version>` (der neue Werkzeug-Block davor wird übersprungen).
- docs/installation.md – Snippets (HSTS, `proxy_request_buffering off`, `headers`), Absatz zu den Grenzen erklärt, warum nginx die Zeile braucht; Proxy „Für Fortgeschrittene“, certbot/Wildcard; neue Frage- und Abschlusstexte; Fehlersuche KVM. Zusatzauftrag: Anleitung beginnt mit dem Weg für 2026.12.4 („So geht es mit 2026.12.4“) in zwei Blöcken (1. Werkzeuge inkl. `iproute2` und `sudo`, 2. Installieren, mit Hinweis auf die Docker-Frage `[y/N]` von 2026.12.4); Voraussetzungen um die Werkzeuge ergänzt; „Kurzer Weg“ hinter den Block verschoben, Kasten oben „Kommt mit dem nächsten Release (noch nicht in 2026.12.4)“, kein Beispiel `2027.1.0` mehr; „Was install.sh tut“ mit Kasten, was 2026.12.4 anders macht (kein --proxy, keine Fragen, Port belegt = Abbruch, Docker-Frage [y/N], keine DNS-Prüfung, keygen-Hinweis); „Hinter Apache oder nginx“, get.sh-Zeilen und neue Meldungen der Fehlersuche als „nächstes Release“ gekennzeichnet, Zeilen `port 80 is in use` und `ss is missing` für 2026.12.4 ergänzt.
- README.md – Wiederherstellen eines Kern-Backups im Browser steht jetzt unter „Schon da“ (Modul-Backups per Befehl), der falsche Satz unter „Als Nächstes“ ist weg.
Prüfungen: ./scripts/check – grün (nach jedem Commit; inkl. Host-Lauf TestInstallGuide/TestGetSh/TestInstallShTerminal und ShellCheck über Docker).
Review-Punkte:
- Security 1 (Request-Body auf Platte) – behoben: `proxy_request_buffering off;` im `location /`, Doku und Test.
- Security 2 (HSTS) – behoben in beiden Snippets, `headers` bei a2enmod, Doku und Test.
- Security 3 niedrig (Docker-Text, data-root) – behoben: auf frischem Server keine Frage mehr; bei laufendem Daemon zusätzlich `docker ps -aq`.
- UX 1 (Proxy-Angebot ehrlich, Standard N) – behoben. UX 2 (Abbruch mit nächstem Schritt) – behoben; der Vorschlag `sh -s -- -p` ist nicht übernommen, weil die Meldung `-p` nennt und AC10 kein `--` zum Abtippen will. UX 3 (Tunnel, root, Platzhalter, Passkey) – behoben. UX 4 (Domain-Frage, https://, www.) – behoben. UX 5 (get.sh-Abhilfe, URL) – behoben. UX 6 (KVM-Hinweis) – behoben. UX 7 (public_url-Meldung deutsch) – behoben, ebenso die übrigen englischen Reste. UX 9 (Backup-Schlüssel nicht abschreiben) – behoben, Verweis auf den Browser-Assistenten. UX 8, 10, 11, 12, 13, 14 (niedrig) – behoben (A/AAAA erklärt, Snippets nur als Datei mit `cat`, usage zweisprachig und „Internetadresse (Domain)“, „(geprüft)“, `timedatectl set-ntp true`, „Für Fortgeschrittene“).
- Code 1 (public_url mit Port im zweiten Lauf) – behoben, Test TestInstallShSecondRunURL. Code 2 (--proxy ohne Domain) – behoben in usage und Doku, Test. Code 3 (Container-Prüfung vor der Domain-Frage) – nicht übernommen: Die Spec legt die Reihenfolge fest, und der Fall (fremde Container auf dem Zielserver) ist selten; die Antworten kosten nur Sekunden. Code 4 – kein Handlungsbedarf (laut Review).
- Merge mit main: ohne Konflikt (README und docs/installation.md Zeile 47 wurden automatisch zusammengeführt), danach ./scripts/check grün.
Hinweise für Reviewer:
- Die Anleitung beschreibt jetzt zwei Stände: vorn 2026.12.4 (gegen `git show v2026.12.4:packaging/install.sh` geprüft: kein get.sh, kein --proxy, keine Domain-Frage, Docker-Frage `[y/N]` auch auf frischem Server, keine DNS-Prüfung, keygen-Hinweis), danach das nächste Release mit Kästen. Bitte die Kästen auf Lesbarkeit für Laien prüfen.
- Block 1 installiert auch `sudo`, damit der Block 2 als root unverändert läuft (sudo als root fragt nicht).
- Anker `#was-installsh-tut` (Überschrift jetzt `##` statt `###`) – Forgejo-Slug bitte einmal im gerenderten Codeberg prüfen.
- Letzter Commit mit Schlusszeile „Co-Authored-By: Claude Opus 5.5“ (Vorgabe der Umgebung), die ersten mit „Claude Sonnet 5.5“ wie beauftragt.

## Runde 3
Status: FERTIG
Commits: 5d2d73328 Close review round 2: HTTP/1.1 upstream, safer install guide
Geändert:
- packaging/install.sh – nginx-Snippet mit `proxy_http_version 1.1;` vor `proxy_request_buffering off;`; Tunnel-Hinweis: Testbenutzer nur mit langem Passwort (mindestens 16 Zeichen) und Entfernen nach dem Test (`userdel -r verein`).
- packaging/installsh_test.go – prüft die Zeile `proxy_http_version 1.1;` direkt vor `proxy_request_buffering off;` und die neuen Tunnel-Sätze.
- packaging/guide_test.go – erkennt `v=2026.12.4` wie `v=<version>`, verlangt genau eine Zeile `domain=DEINE-DOMAIN.TLD`, führt den Block mit eingesetzter Domain aus (Aufruf `--domain verein.example`) und zusätzlich unverändert: dann darf er in keinem Fall installieren.
- docs/installation.md – Snippet und Satz zu den Grenzen (HTTP/1.1, chunked); Ablauf Punkt 3: DNS-Prüfung erst im nächsten Release; Kasten und Fehlersuche nennen `port 80 is in use` und `port 443 is in use`; „So geht es mit 2026.12.4“: Satz zum Einfügen per SSH vom eigenen Rechner (`ssh root@<adresse-des-servers>`, Windows: PowerShell), Block 1 heißt „Benötigte Programme installieren“, Block 2 beginnt mit `domain=DEINE-DOMAIN.TLD` (Hinweis davor, Abbruch im Block, wenn unverändert; `domain=` leer für den Test ohne Domain), `v=2026.12.4` fest, `arch=amd64`, Aufruf `--domain "$domain"`; eigener Absatz nach dem Block zur Docker-Frage `Continue? [y/N]` (y + Enter, Enter allein bricht ab, dann Ordner löschen und neu einfügen); „Nur installieren? …“ am Ende des 2026.12.4-Teils; Tunnel-Absatz mit langem Passwort und `userdel -r verein`.
Prüfungen: ./scripts/check – grün (Host-Lauf TestInstallGuide inkl. „domain not filled in“, ShellCheck über Docker).
Review-Punkte:
- Security 1 (HTTP/1.0 puffert chunked) – behoben in install.sh, Doku und Test.
- Security 2 (adduser) – behoben. Statt `deluser --remove-home verein` steht `userdel -r verein` da (gleiche Wirkung, Heimordner wird entfernt): TestInstallTextsNoDoubleDash verbietet `--` in Texten von install.sh (AC10), und Doku und Skript sollen denselben Befehl nennen.
- Security 3 (Aussagen für 2026.12.4) – behoben (Punkt 3 des Ablaufs, beide Port-Meldungen).
- UX 1 (Konsole ohne Einfügen) – behoben; einen eigenen Abschnitt zum Verbinden gibt es nicht, der Satz nennt den Befehl direkt. UX 2 (Variablen am Blockanfang) – behoben, mit Schutz gegen unverändertes Einfügen. UX 3 (Docker-Hinweis nach dem Block) – behoben. UX 4, 5 (niedrig) – behoben. UX 6 – kein Handlungsbedarf laut Review.
- Code 1 (Docker-Satz nach dem Block) – mit UX 3 erledigt. Code 2 (`sh -s -- -p` in der Meldung) – nicht übernommen: AC10 schließt `--` in den Meldungen aus; die Doku nennt `sh -s --`. Code 3 (Commit-Zeile) – dieser Commit trägt wieder die Sonnet-Zeile.
Hinweise für Reviewer:
- main ist seit dem Merge in Runde 2 um zwei Commits weiter (Logo, Backlog; nur docs/marke/ und factory/backlog.md). Kein Konflikt mit diesem Branch; nicht erneut gemergt, weil nicht verlangt.
- Bitte prüfen, ob `domain=` (leer) für den Test ohne Domain verständlich genug ist; install.sh 2026.12.4 nimmt `--domain ""` als „keine Domain“.

## Runde 4
Status: FERTIG
Commits: f394557e6 Set the domain in its own line before the install block · 1474fd885 Merge branch 'main' into factory/install-fragen-545e
Geändert:
- docs/installation.md – „So geht es mit 2026.12.4“ in drei Schritten: 1 Programme, 2a eigene Zeile `domain=verein.example` (Beispiel als solches benannt; ohne Domain `domain=`), Enter; 2b Block ohne `domain=`-Zeile, „am Stück einfügen“ steht jetzt davor. Der Block bricht ab, wenn `domain` nicht gesetzt oder noch `DEINE-DOMAIN.TLD` ist: „Gib zuerst eine Zeile domain=deine-domain.de ein (ohne Domain: domain=), drück Enter und füge den Block dann noch einmal ein.“ Textprogramm als Alternative genannt. arm64: `arch=arm64` ebenfalls als eigene Zeile vorher (Block setzt `arch=amd64` nur, wenn `arch` leer ist), sonst bräuchte arm64 doch das Ändern im Block. SSH-Satz mit Beispiel `ssh root@203.0.113.10`, Herkunft der Adresse (Willkommens-Mail, Kundenbereich) und Hinweis bei gesperrtem root (Benutzer des Anbieters oder Zugang wie unter „Ohne Domain“, für die Installation mit `adduser verein sudo`, dann `sudo` davor). „Nur installieren?“ direkt unter dem Docker-Absatz.
- packaging/guide_test.go – führt den echten Block viermal aus: mit `domain=verein.example` (installiert mit `--domain verein.example`), mit `domain=` (installiert mit leerer Domain), ohne `domain` und mit dem Platzhalter (installiert in keinem Fall); prüft, dass der Block `domain` nicht selbst setzt und dass Schritt 2a da ist; `domain`/`arch` aus der Umgebung des Tests werden entfernt.
- install.sh unverändert (nur Texte im Dokument, wie verlangt).
Prüfungen: ./scripts/check – grün, vor und nach dem Merge.
Review-Punkte (review-ux-3.md):
- 1 mittel (Block nicht vorher änderbar) – behoben mit 2a/2b und Abbruchmeldung, die den Weg nennt.
- 2 niedrig (Platzhalter `<adresse-des-servers>`, root gesperrt) – behoben.
- 3 niedrig („am Stück einfügen“ zu spät) – behoben; der Docker-Absatz bleibt direkt nach dem Block, wie in Runde 3 verlangt.
- 4 niedrig („Nur installieren?“ zu spät) – behoben, steht direkt unter dem Docker-Absatz.
- 5 niedrig (Leerzeile vor dem Passkey-Hinweis) – nicht umgesetzt: Skriptverhalten/-ausgabe sollte in dieser Runde nicht geändert werden; laut Review kein Handlungsbedarf.
- Merge mit main (Logo-Dateien, Backlog): ohne Konflikt.
Hinweise für Reviewer:
- Die Zeile `[ -n "${arch:-}" ] || arch=amd64` im Block ist neu: sie macht arm64 ohne Textprogramm möglich. Ein in der Sitzung zufällig gesetztes `arch` würde übernommen; ein falscher Wert scheitert dann am Download (404) bzw. an der Architekturprüfung von install.sh, ohne etwas zu ändern.

## Runde 5
Status: FERTIG
Commits: fd2c7ec9a Stop the install block on example domains
Geändert:
- docs/installation.md – Block bricht auch bei `*.example` ab, Meldung ergänzt „verein.example ist nur ein Beispiel“; 2a zeigt `domain=meinverein.de` und „nur der Name, ohne `https://` und ohne `/`“; 2b nennt die abgefangenen Beispiele; ARM-Satz außerhalb des Blocks (`arch=arm64`, `uname -m`: `aarch64` = ARM); `File exists`-Hinweis direkt nach dem Docker-Absatz wiederholt; SSH-Absatz geteilt (Normalfall, dann eigener Absatz „Nur falls der Server root per SSH nicht hereinlässt“).
- packaging/guide_test.go – Erfolgsfall mit `verein.test-domain.de`; `domain=verein.example` ist jetzt ein Abbruchfall (installiert nie); Schritt 2a wird mit `domain=meinverein.de` erwartet.
Prüfungen: ./scripts/check – grün.
Review-Punkte (review-ux-4.md): 1 mittel behoben; 2, 3, 4 niedrig behoben; 5 kein Handlungsbedarf (laut Review), der File-exists-Hinweis ist trotzdem ergänzt wie beauftragt.
Hinweise für Reviewer: main ist weiter vollständig im Branch enthalten (kein neuer Merge nötig). `meinverein.de` ist ein Beispiel wie vom Koordinator gewünscht; der Block fängt es nicht ab, der Text sagt „durch die eigene Domain ersetzen“.

### Runde 5, Nachtrag
Commits: c107a3039 Use the caught example domain in step 2a
Geändert: docs/installation.md – Beispiel in 2a wieder `domain=verein.example` (der Block bricht damit ab, unverändertes Einfügen installiert also nie), Text: „`verein.example` ist nur ein Beispiel, ersetze es durch deine eigene Domain“; `meinverein.de` überall entfernt. packaging/guide_test.go – erwartet 2a mit `domain=verein.example`; der Fall `domain=verein.example` installiert weiter nie.
Prüfungen: ./scripts/check – grün.
