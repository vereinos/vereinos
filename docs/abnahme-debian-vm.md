# Abnahme auf einer Debian-13-VM

Schritt-für-Schritt-Anleitung für den Test vor jedem Release. Sie prüft, was im Container nicht geht: rootless Docker mit `overlay2`, echte Ports 80/443 und ein Zertifikat von Let's Encrypt. Dauer: etwa eine Stunde. Das Ergebnis steht in den Release-Notizen (siehe [Protokoll](#protokoll)).

## 1. Server besorgen

Eine von zwei Möglichkeiten:

- **VPS (empfohlen, prüft alles):** ein KVM-Server mit Debian 13, 2 GB Arbeitsspeicher, 20 GB Platte, öffentliche IPv4 (IPv6 gern dazu), z. B. bei Hetzner, netcup oder IONOS – Kosten wenige Euro im Monat, nach dem Test kündbar. **Kein** Container-VPS (OpenVZ, LXC): Rootless Docker braucht unprivilegierte User-Namespaces.
- **Lokale VM (ohne Zertifikat):** Debian 13 netinst in VirtualBox, Hyper-V (Windows 11) oder virt-manager/KVM (Linux), 2 GB RAM, Netzwerk „NAT“ mit Portweiterleitung für SSH. Ohne öffentliche Adresse gibt es kein Let's-Encrypt-Zertifikat; Schritt 6 entfällt dann, die Einrichtung läuft über einen SSH-Tunnel.

Bei der Debian-Installation nur „SSH-Server“ und „Standard-Systemwerkzeuge“ wählen, keinen Webserver und keine Desktop-Umgebung.

**Schneller mit dem Cloud-Image (lokale VM):** `debian-13-genericcloud-amd64.qcow2` von <https://cloud.debian.org/images/cloud/trixie/latest/> (Prüfsumme aus `SHA512SUMS`), auf 20 GB vergrößern (`qemu-img resize`) und mit einer cloud-init-Datei (Benutzer, SSH-Schlüssel, `sudo`) als Seed-ISO starten. Die VM braucht eine **Grafikkarte** (`virt-install --video vga`): Ohne startet das Image auf manchen Rechnern direkt nach GRUB immer wieder neu. Das Paket für `dig` heißt in Debian 13 `bind9-dnsutils`.

## 2. Domain vorbereiten (nur VPS)

Eine Test-Domain oder Subdomain, bei der du DNS-Einträge anlegen kannst, z. B. `test.verein.example`. Noch nichts eintragen – die genauen Einträge nennt `install.sh` am Ende. Wer Let's-Encrypt-Limits schonen will, testet zuerst mit dem Staging-Server (siehe Schritt 6).

## 3. Paket bauen und hochladen

Die Abnahme läuft vor dem Release, deshalb auf dem eigenen Rechner im Repository (braucht nur Docker und Git, Stand sauber):

```sh
git pull
./scripts/release <version>
ls dist/<version>/        # vereinos_<version>_amd64.deb, …_arm64.deb, install.sh, SHA256SUMS, BUILDINFO
```

Die Version ist nur eine Bezeichnung für den Test; ein Tag ist nicht nötig. Dann die drei Dateien auf den Server kopieren (`arm64` statt `amd64` bei einem ARM-Server, `dpkg --print-architecture` zeigt es):

```sh
cd dist/<version>
scp install.sh SHA256SUMS vereinos_<version>_amd64.deb <benutzer>@<server>:~
```

## 4. Vorab auf dem Server prüfen

Per SSH anmelden und festhalten (gehört ins Protokoll):

```sh
cat /etc/os-release | head -3          # Debian GNU/Linux 13 (trixie)
uname -r; nproc; free -h
stat -fc %T /sys/fs/cgroup             # cgroup2fs
sysctl kernel.unprivileged_userns_clone 2>/dev/null; cat /proc/sys/user/max_user_namespaces
timedatectl | grep synchronized        # yes
ss -ltn '( sport = :80 or sport = :443 )'   # keine Ausgabe
```

## 5. Installieren

```sh
sha256sum -c --ignore-missing SHA256SUMS          # beide Zeilen OK
sudo sh install.sh --deb vereinos_<version>_amd64.deb --domain test.verein.example
```

Ohne Domain (lokale VM) `--domain …` weglassen. Auf einem frischen Cloud-Image fragt `install.sh` nach `--yes`, weil es den systemweiten Docker-Dienst abschaltet.

**Erwartet:** Exit-Code 0, am Ende die DNS-Einträge (`test.verein.example` und `*.test.verein.example`, A bzw. AAAA), die Adresse `https://test.verein.example/einrichten` und der Einmal-Code. Ein zweiter Aufruf desselben Befehls ändert nichts und zeigt die Angaben erneut.

Prüfen:

```sh
systemctl status vereinos vos-supervisor vos-docker --no-pager
sudo -u vereinos-supervisor env DOCKER_HOST=unix:///run/vereinos-docker/docker.sock \
  HOME=/var/cache/vereinos-supervisor docker info --format '{{.SecurityOptions}} {{.Driver}} {{.CgroupDriver}}'
#  → enthält name=rootless, Treiber overlay2, Cgroup systemd
id vereinos; id vereinos-supervisor     # keine Gruppe docker
ls -ld /run/vereinos-supervisor /var/lib/vereinos /var/lib/vereinos-supervisor
sudo cat /etc/vereinos/core.json        # supervisor_socket, public_url, "tls": "acme"
systemd-analyze security vos-core vos-supervisor --no-pager | tail -2
```

## 6. DNS und Zertifikat (nur VPS)

1. Beim Domain-Anbieter die zwei Einträge aus der Ausgabe anlegen (A-Eintrag, bei IPv6 zusätzlich AAAA), TTL möglichst kurz.
2. Warten, bis `dig +short test.verein.example` und `dig +short x.test.verein.example` die Server-Adresse zeigen.
3. **Optional zuerst Staging** (schont die Limits, Zertifikat ist im Browser „nicht vertrauenswürdig“):
   ```sh
   sudo vos-core config set acme_directory_url https://acme-staging-v02.api.letsencrypt.org/directory
   sudo systemctl restart vos-core
   ```
   Klappt es, mit `sudo vos-core config unset acme_directory_url` und Neustart auf die Produktion umstellen.
4. `https://test.verein.example/einrichten` im Browser öffnen. Erwartet: gültiges Zertifikat (Schloss), Einrichtungsseite.
5. Bei Problemen: `sudo journalctl -u vos-core -e` und [TLS, Fehlersuche](tls.md#fehlersuche).

**Lokale VM ohne Domain:** Vor der Einrichtung in der VM `sudo vos-core config set public_url http://verein.localhost:8300` und `sudo systemctl restart vos-core`. Dann Tunnel vom eigenen Rechner `ssh -L 8300:localhost:8300 <benutzer>@<vm>` und im Browser `http://verein.localhost:8300/einrichten`. Der Browser löst `*.localhost` selbst auf den eigenen Rechner auf, der Tunnel nimmt den `Host`-Header mit. So gehören die Module (`<adresse>.verein.localhost:8300`) zur selben Site wie der Kern, und die obere Leiste im Modul zeigt Konto und App-Raster; mit `http://localhost:8300` wäre jedes Modul eine eigene Site und die Leiste zeigte nur „Anmelden“ (siehe [Site und Sitzungs-Cookie](konfiguration.md#site-und-sitzungs-cookie)). Läuft auf dem eigenen Rechner schon ein Kern auf 8300, in der VM `public_url` `http://verein.localhost:8301` setzen und neu starten, dann `ssh -N -L 8301:localhost:8300 …` und `http://verein.localhost:8301/einrichten` (die Adresse muss zum Tunnel passen, sonst scheitert der Passkey). Die Adresse vor dem ersten Passkey festlegen: Ein späterer Wechsel macht bestehende Passkeys ungültig.

**Prüfung Modul-Leiste lokal:** VM wie oben mit `public_url` `http://verein.localhost:8300`, Tunnel, Einrichtung mit Passkey, Imkerei installieren, Modul aus dem App-Raster öffnen (`http://<adresse>.verein.localhost:8300/`). Erwartet: Die obere Leiste im Modul zeigt das Konto und das App-Raster, nicht „Anmelden“.

## 7. Einrichten und Grundfunktionen

Im Browser:

1. Einmal-Code eingeben, Admin-Konto mit Passkey anlegen, TOTP einrichten.
2. Einrichtungsassistent: Verein, Sprache; Schritt „Domain“ prüft die DNS-Einträge live.
3. Ein Mitglied anlegen, einladen (Link in privatem Fenster annehmen), Rolle vergeben, abmelden und wieder anmelden.
4. `/verwaltung/module` öffnen: Banner „Supervisor aus“ darf **nicht** erscheinen, der Katalog listet die Module.
5. `/verwaltung/terminal` öffnen, `vos version` eingeben: Die Ausgabe erscheint. Auf dem Server `sudo stat -c '%A %U:%G' /run/vereinos-supervisor/terminal /run/vereinos-supervisor/ingress` – beide `drwxr-s--- vereinos-supervisor:vereinos` (setgid aus tmpfiles; ohne kann vos-core `core.sock` nicht anlegen, Codeberg #46).

## 8. Modul installieren

**Stand 2026-10-26:** Der Katalog enthält nur die Imkerei, deren Image es noch nicht gibt – eine Installation endet mit „Image konnte nicht geladen werden“. Das ist für diesen Test in Ordnung (Fehlerweg geprüft). Sobald ein lauffähiges Modul im Katalog ist:

1. In `/verwaltung/module` „Modul hinzufügen“, frische Bestätigung, Fortschritt bis „läuft“.
2. Grenzen prüfen:
   ```sh
   sudo -u vereinos-supervisor env DOCKER_HOST=unix:///run/vereinos-docker/docker.sock HOME=/var/cache/vereinos-supervisor \
     docker stats --no-stream
   ```
   Speicher- und CPU-Grenze müssen den Werten im Manifest entsprechen.
3. Modul über seine Adresse `https://<id>-<zufall>.test.verein.example` öffnen (erst nach dem Job „Module nach der Installation erreichbar“ ohne Kern-Neustart).
4. Rückweg zum Kern prüfen (Modul mit `ingress`; `<container>` ist der Modul-Container aus `D ps`):
   ```sh
   D() { sudo -u vereinos-supervisor env DOCKER_HOST=unix:///run/vereinos-docker/docker.sock HOME=/var/cache/vereinos-supervisor docker "$@"; }
   D exec <container> wget -qO- http://core:8080/.well-known/openid-configuration   # issuer = öffentliche Adresse
   D exec <container> wget -qO- http://core:8080/api/v1/members                     # Fehler 404
   D exec <container> cat /etc/resolv.conf                                          # keine search-Zeile, options ndots:1
   sudo -u nobody ls /run/vereinos-supervisor/ingress/                              # Permission denied (anderer Benutzer)
   ```
   Bei einem Modul mit `egress: true` zusätzlich das Relay anhalten (`D stop <relay-container>`): `D exec <container> wget -qO- http://core:8080/` muss mit „bad address“ scheitern statt eine fremde Adresse zu erreichen. Danach `D start <relay-container>`. Kann das Modul schon OIDC, muss die Anmeldung im Modul gelingen.
5. Entfernen mit „Daten behalten“, dann erneut installieren und mit Löschen entfernen; im Prüfprotokoll stehen alle Schritte.

## 9. Backup und Wiederherstellung

Den Backup-Schlüssel zuerst im Browser einrichten, wie es eine Vereinsleitung tut, ohne Befehl: im Einrichtungsassistenten, Schritt 5 „Verein absichern“, mit **Backup einrichten** (der Assistent öffnet sich auf derselben Seite), sonst unter Verwaltung → Backup. Prüfen:

- Im Schritt 5 steht kein Befehl, nur der Knopf **Backup einrichten**; am Handy steht dort stattdessen „Ändern geht hier nur am Computer.“
- **Kopieren** meldet „Schlüssel kopiert …“; **Als Datei speichern** lädt `vereinos-backup-identitaet-<datum>.txt` auf den eigenen Rechner. Diese Datei als `backup-identitaet.txt` für die Wiederherstellung unten aufheben.
- Nach den letzten 4 Zeichen und **Eintragen** mit Passkey meldet der Assistent „Fertig“, und die Karte im Schritt 5 zeigt „Backups sind eingerichtet“.

Dann auf dem Server ein Backup anlegen und prüfen:

```sh
sudo cat /etc/vereinos/backup-recipients.txt          # der öffentliche Schlüssel aus dem Browser (age1pq1…)
sudo -u vereinos vos-core backup create
sudo ls -l /var/backups/vereinos/core/
sudo -u vereinos vos-core backup verify /var/backups/vereinos/core/<datei>.tar.age   # ohne Identität: Prüfsumme
```

Weg für technisch Versierte, statt im Browser (oder wenn der Assistent nach 30 Sekunden meldet „Der Server hat den Schlüssel noch nicht übernommen“):

```sh
sudo vos-core backup keygen > ~/backup-identitaet.txt   # schreibt /etc/vereinos/backup-recipients.txt; Identität sofort vom Server holen und dort löschen!
scp <benutzer>@<server>:~/backup-identitaet.txt .   # auf dem eigenen Rechner
ssh <benutzer>@<server> shred -u ~/backup-identitaet.txt
```

Wiederherstellung auf der VM (Kern vorher anhalten; die Identität nur für diesen Schritt kurz auf den Server legen oder per Pipe übergeben, siehe [Backup](backup.md)):

```sh
scp backup-identitaet.txt <benutzer>@<server>:~          # vom eigenen Rechner, nur für diesen Schritt
# auf dem Server:
sudo systemctl stop vereinos
sudo -u vereinos vos-core backup restore /var/backups/vereinos/core/<datei>.tar.age --identity - --replace < ~/backup-identitaet.txt
shred -u ~/backup-identitaet.txt
sudo systemctl start vereinos
sudo -u vereinos vos-core audit verify
```

Erwartet: Anmeldung wie vorher, alle Mitglieder da, `audit verify` ohne Bruch.

**Kopie außer Haus** (K3-i, braucht einen WebDAV-Ordner, z. B. ein Unterkonto einer Storage Box oder eine Test-Nextcloud mit App-Passwort; [Backup](backup.md#kopie-außer-haus)):

```sh
systemctl list-timers vos-backup-offsite.timer                     # eingeschaltet, nächster Lauf 5:00–6:00
sudo systemctl start vos-backup-offsite; systemctl show -p ConditionResult vos-backup-offsite   # ohne Einrichtung: ConditionResult=no (übersprungen)
read -rs PW && printf '%s\n' "$PW" | sudo vos-core backup offsite setup --url https://<host>/<ordner>/ --user <benutzer> --password-stdin; unset PW
sudo ls -l /etc/vereinos/backup-offsite.json                       # -rw------- root root
sudo systemctl start vos-backup-offsite && vos-core backup offsite status   # result ok, uploaded = Zahl der Backups
sudo journalctl -u vos-backup-offsite | grep -c "<passwort>"        # 0
sudo systemctl start vos-backup-offsite && vos-core backup offsite status   # zweiter Lauf: uploaded 0
```

Erwartet: Auf dem Ziel liegen alle `vereinos-*.tar.age` mit `.sha256`, keine `.vos-upload`; Verwaltung → Backup zeigt „Letzte gelungene Übertragung: vor weniger als einer Stunde“, Verwaltung → System die Prüfung „Kopie außer Haus“ grün. Mit falschem Passwort (von Hand in der Datei geändert, denn `setup` prüft die Verbindung vorher) zeigt die Seite die Fehlerkarte „Anmeldung abgelehnt“ und der Systemzustand error `offsite_failed`.

Sandbox des Upload-Dienstes (dieselben Pfad-Einstellungen wie die Unit, Kopie aus `systemctl cat vos-backup-offsite`):

```sh
p='-p User=vereinos-offsite -p AmbientCapabilities=CAP_DAC_READ_SEARCH -p CapabilityBoundingSet=CAP_DAC_READ_SEARCH -p ProtectSystem=strict -p ProtectHome=yes -p TemporaryFileSystem=/var:ro -p "BindReadOnlyPaths=/var/backups/vereinos/core /var/backups/vereinos/modules" -p "InaccessiblePaths=-/etc/shadow -/etc/gshadow -/etc/ssh -/etc/ssl/private -/etc/vereinos"'
eval sudo systemd-run --wait --pipe -q $p cat /var/lib/vereinos/core.db | wc -c     # 0 bzw. "No such file"
eval sudo systemd-run --wait --pipe -q $p cat /etc/shadow | wc -c                   # 0
eval sudo systemd-run --wait --pipe -q $p ls /var/backups/vereinos/core            # die Backups
```

Erwartet: `core.db` und `/etc/shadow` sind nicht lesbar (fehlen bzw. leer), die Backups schon.

**Kopie außer Haus im Browser einrichten** (K3-ii; dasselbe WebDAV-Ziel, vorher `sudo rm /etc/vereinos/backup-offsite.json /etc/vereinos/backup-offsite.target.json`; [Backup](backup.md#einrichten-im-browser)):

```sh
systemctl is-enabled vos-backup-offsite-setup.path; systemctl is-active vos-backup-offsite-setup.path   # enabled, active
sudo ls -ld /run/vereinos                                          # drwx------ vereinos vereinos (tmpfs)
```

1. Verwaltung → Backup → „Kopie außer Haus einrichten“: Adresse, Benutzer, Passwort; „Verbindung testen“ mit falschem Passwort → Hinweis „Anmeldung abgelehnt“, „Speichern“ bleibt aus; mit richtigem → „Die Verbindung klappt“; „Speichern“ mit Passkey → „Gespeichert“. Die Seite zeigt Host und „30 Tage“.
2. Adresse `https://127.0.0.1/x/` bzw. `https://169.254.169.254/` testen → „zeigt auf den Server selbst …“ (`address_refused`).

```sh
sudo ls -l /etc/vereinos/backup-offsite.json /etc/vereinos/backup-offsite.target.json   # -rw------- root, -rw-r--r-- root
sudo -u vereinos cat /etc/vereinos/backup-offsite.json             # Permission denied
sudo cat /etc/vereinos/backup-offsite.target.json                  # nur host, keep_days, at
ls /run/vereinos/offsite-setup/; cat /run/vos-backup-offsite-setup/result.json   # leer; "result":"ok" mit der id
sudo journalctl -u vos-backup-offsite-setup -u vos-core | grep -c "<passwort>"   # 0
sudo grep -c "<passwort>" /var/lib/vereinos/core.db                # 0
sudo systemctl start vos-backup-offsite && vos-core backup offsite status   # result ok
```

3. „Abschalten“ → Rückfrage → bestätigen: Abschnitt zeigt „nicht eingerichtet“. `sudo systemctl start vos-backup-offsite; systemctl show -p ConditionResult vos-backup-offsite` → `ConditionResult=no` (übersprungen).
4. `sudo touch /etc/vereinos/backup-offsite.lock`, Seite neu laden: nur der Hinweis auf die Sperre, kein Assistent. Den Browser-Weg trotzdem probieren (`curl` mit Sitzungs-Cookie auf `POST /api/v1/system/backup/offsite/off` nach frischer Bestätigung) → `409 locked`; eine von Hand gelegte Anfrage lehnt der Dienst ab: `cat /run/vos-backup-offsite-setup/result.json` → `"code":"locked"`. Danach `sudo rm /etc/vereinos/backup-offsite.lock`.
5. Dienst angehalten (`sudo systemctl stop vos-backup-offsite-setup.path`), „Ziel ändern“ speichern → nach etwa einer Minute „Der Server hat die Änderung nicht übernommen“, `/run/vereinos/offsite-setup/request.json` ist weg. Danach `sudo systemctl start vos-backup-offsite-setup.path`.

`systemd-analyze security vos-backup-offsite-setup.service` darf nicht schlechter sein als `vos-core.service`.

**Wiederherstellung im Browser** (Kern-Backup, [Backup](backup.md#im-browser)). Voraussetzung: Schlüssel eingerichtet, ein Kern-Backup wie oben.

```sh
systemctl is-enabled vos-core-restore.path; systemctl is-active vos-core-restore.path   # enabled, active
sudo ls -ld /var/lib/vos-core-restore                              # drwxr-x--- root vereinos
# runuser in der Sandbox der Unit (dieselben Einstellungen wie vos-core-restore.service):
sudo systemd-run --wait --pipe -q -p NoNewPrivileges=yes -p "CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_SETUID CAP_SETGID" \
  -p SystemCallFilter=@system-service -p SystemCallErrorNumber=EPERM -p ProtectSystem=strict -p PrivateNetwork=yes \
  -p RestrictAddressFamilies=AF_UNIX -p RestrictNamespaces=yes -p ProtectKernelTunables=yes -p ProtectProc=invisible \
  /usr/sbin/runuser -u vereinos -- /usr/bin/id                       # uid=…(vereinos) gid=…(vereinos), Exit 0
sudo -u vereinos vos-core backup create                              # frisches Backup als Ausgangsstand
```

1. Danach ein Mitglied „Test Rückweg“ anlegen und einen Zugang sperren.
2. Verwaltung → Backup → „Backup wiederherstellen“: neuestes Backup wählen, zuerst eine falsche Identität → „Diese Identität passt nicht zu diesem Backup“; dann die richtige → Vorschau mit Datum, Version, Verein, Zahlen, „Vorher legt der Server ein verschlüsseltes Backup … an“.
3. „Wiederherstellen“ mit Passkey: Fortschritt Vorher-Backup → Anhalten → Daten ersetzen → Starten → Prüfen, dann „Bitte neu anmelden“. Neu anmelden: „Test Rückweg“ fehlt, der Zugang ist wieder offen, die Ergebniskarte zeigt „Backup wiederhergestellt“.

```sh
sudo cat /var/lib/vos-core-restore/result.json                     # "outcome":"restored"
sudo ls /var/lib/vereinos/ | grep before-restore-                   # ein Ordner, 0700 vereinos
sudo ls /var/backups/vereinos/core/                                 # ein Backup mehr (Vorher-Backup)
sudo journalctl -u vos-core-restore -u vos-core | grep -ci "AGE-SECRET-KEY"   # 0
sudo grep -rc "AGE-SECRET-KEY" /var/lib/vereinos /var/lib/vos-core-restore 2>/dev/null | grep -v ':0$'   # keine Ausgabe
sudo -u vereinos vos-core audit verify                              # ohne Bruch
```

4. Startsperre nach gescheitertem Rückweg (den Rückweg selbst prüfen die Go-Tests mit nachgestelltem System):

```sh
sudo touch /var/lib/vos-core-restore/blocked; sudo systemctl restart vos-core; systemctl is-active vos-core   # failed bzw. inactive
sudo journalctl -u vos-core -n 5                                    # "…failed and so did its rollback … then remove /var/lib/vos-core-restore/blocked"
sudo rm /var/lib/vos-core-restore/blocked; sudo systemctl start vos-core; systemctl is-active vos-core       # active
```

`systemd-analyze security vos-core-restore.service` muss den Wert der Tabelle in [Die Dienste](installation.md#die-dienste) treffen.

## 10. Update mit Backup prüfen

Automatische Tests prüfen das Backup vor dem Update ([Installation, Update](installation.md#update)) nur mit nachgestelltem `systemctl`. Auf der VM deshalb je Durchgang ein Paket mit höherer Version bauen (`./scripts/release <neue version>`), hochladen und mit `sudo apt-get install ./vereinos_<neue version>_amd64.deb` einspielen:

1. Mit Schlüssel aus Schritt 9: In `/var/backups/vereinos/core` und `/var/backups/vereinos/modules` liegen neue Dateien, `verify` meldet beide intakt.
2. Ohne Schlüssel (`/etc/vereinos/backup-recipients.txt` vorher beiseitelegen, danach zurück): Warnung in der Ausgabe, das Update läuft durch.
3. Mit scheiterndem Backup (Empfängerdatei auf `0666`): Abbruch, die alte Version läuft weiter. Danach dasselbe mit `sudo VOS_UPGRADE_WITHOUT_BACKUP=1 apt-get install ./vereinos_<neue version>_amd64.deb`: Warnung, Update läuft. Rechte der Empfängerdatei zurücksetzen: `sudo chmod 644 /etc/vereinos/backup-recipients.txt`.
4. `sudo -u vereinos-supervisor vos-supervisor compose refresh --all` auf einer Anlage mit Modulen, die ein älterer Supervisor angelegt hat: geänderte Module starten kurz neu, Daten bleiben.
5. Vor einem Kern-Release: Update von der ältesten unterstützten Linie (bis zu zwei Releases zurück, das dazwischenliegende Release wird übersprungen, siehe [Versionen](versionen.md#update-ohne-datenverlust)) direkt auf die neue Version, mit Mitgliedern, Modulen und deren Daten: Alles ist danach vollständig da.

## 11. Neustart, Update, Entfernen

1. `sudo reboot` – danach laufen alle drei Dienste, die Oberfläche ist erreichbar.
2. Update: mit `./scripts/release <neue version>` ein weiteres Paket bauen, hochladen, `sudo apt-get install ./vereinos_<neue version>_amd64.deb`. `vos-docker` läuft dabei weiter, Daten bleiben.
3. `sudo apt-get purge vereinos` – Daten, `core.json` und Benutzer bleiben, die Ausgabe nennt sie.
4. Danach den Server löschen bzw. kündigen; die DNS-Einträge entfernen.

## 12. Fähigkeiten, Umsteige-Release und Rückweg

Gehört zur Abnahme des Umsteige-Release und des Schnittstellen-Release ([Was ein Modul darf](modul-faehigkeiten.md)). Die Nummern in Klammern sind die Akzeptanzkriterien des Fabrik-Jobs „Fähigkeiten im Manifest (Vertrag 2)“. Vorbereitung je Durchgang: ein Test-Server mit den vier Modulen Beiträge, Vereinskasse, Imkerei und Spenden **aus dem Katalog** (Verwaltung → Module → Hinzufügen), in der Imkerei ein paar erfundene Einträge, davon zwei offline erfasst (Entwicklerwerkzeuge des Browsers → Netzwerk „Offline“, in der Imkerei erfassen, Tab offen lassen). Das Prüfprotokoll liest `protokoll` aus [Schritt 13](#13-herkunft-der-module-prüfen-pflicht); eine Seite dafür gibt es in der Oberfläche nicht.

1. **Kern 2026.12.6 überspringt Vertrag 2 (4).** Auf 2026.12.6 den signierten Katalog mit einem Modul in Vertrag 2 einspielen ([Neue Modul-Versionen ohne neues Paket](installation.md#neue-modul-versionen-ohne-neues-paket)). Erwartet: Der Katalog gilt, nur dieser Eintrag fehlt mit „braucht eine neuere Version von VereinOS“; die anderen Module laufen.
2. **Update ohne Unterbrechung (7).** 2026.12.6 (und in einem zweiten Durchgang 2026.12.5) mit den vier Modulen und den offline erfassten Einträgen auf das Umsteige-Release aktualisieren, Browser bleibt offline, danach online. Erwartet: (a) derselbe Service Worker der Imkerei ist aktiv (Entwicklerwerkzeuge → Anwendung → Service Worker: gleiche Registrierung, kein neuer Eintrag), (b) die offline erfassten Einträge sind da und gehen beim Wiederverbinden hinaus, (c) je Modul `module.capability_grandfathered` im Prüfprotokoll, (d) keine Frage nach dem Offline-Betrieb, das Ergebnis des Kern-Updates nennt „Offline-Betrieb von … bleibt erhalten.“ Zusätzlich auf einem dritten Server die Imkerei von Hand installieren (`sudo -u vereinos-supervisor env DOCKER_HOST=unix:///run/vereinos-docker/docker.sock HOME=/var/cache/vereinos-supervisor DOCKER_CONFIG=/var/cache/vereinos-supervisor/docker vos-supervisor install --manifest <module.json> --digest <fremder digest>` mit einem selbst gebauten Image): (e) nach dem Update ist ihr Offline-Betrieb aus, die Modulansicht zeigt „Offline-Betrieb ausgeschaltet, weil VereinOS nicht prüfen kann, woher das Modul stammt. Erlaube ihn nur, wenn du weißt, woher das Modul kommt.“ (installiert vor der Speicherung der Herkunft). Danach auf dem Umsteige-Release ein Modul mit fremder Kennung, Vertrag 2 und `"capabilities": ["offline"]` von Hand installieren und anmelden: **Erlauben** zeigt die Warnung „… wurde von Hand am Server installiert. …“ mit Häkchen
3. **Übergangsschutz auf dem Server (12).** Vor dem Kern-Update `sudo systemctl stop vos-supervisor`. Erwartet nach dem Update: `module.capability_grace_started`, die Modulliste zeigt „VereinOS prüft gerade, woher … stammen …“ mit Uhrzeit, die Imkerei arbeitet offline weiter. Dann `sudo systemctl start vos-supervisor`: binnen etwa einer Minute `module.capability_grandfathered`, der Hinweis ist weg, kein `module.capability_grace_expired`.
4. **Rückweg (8).** Auf dem Umsteige-Release die vier Module auf 2026.12.1 aktualisieren (der Dialog „Modul aktualisieren“ nennt den Rückweg und den Notausgang). (a) Nach Anleitung ([Installation](installation.md), „Zurück auf 2026.12.6 nach dem Modul-Update“): erst jedes Modul **Zur Vorversion zurück**, dann den Kern auf 2026.12.6. Erwartet: alle vier laufen, Daten auf dem Stand vom Beginn des Modul-Updates, die Warteschlange der Imkerei im Browser unverändert. (b) Gegen die Anleitung: nur den Kern zurück. Beobachten und in `docs/installation.md` nachtragen, was die Oberfläche von 2026.12.6 zeigt; dann die Module zurücksetzen oder den Kern erneut aktualisieren: Sie laufen wieder ohne Datenverlust, die Warteschlange bleibt, solange ihre 14 Tage nicht um sind.
5. **Punkt 13b (Pflicht): gespeicherter Digest = Digest der Sammelliste, auf amd64 und auf arm64.** Auf einem amd64-System (lokale Debian-VM) und auf dem arm64-Test-Server je die vier Module aus dem Paket installieren, dann:

   ```sh
   for id in beitraege finanzen imkerei spenden; do
     sudo jq -r '.digest' /var/lib/vereinos-supervisor/modules/$id/state.json
     jq -r '.digest' /usr/share/vereinos/catalog/$id/image.json
   done
   curl -s --unix-socket /run/vereinos-supervisor/supervisor.sock http://supervisor/v1/modules | jq -r '.modules[] | "\(.id) \(.digest) \(.publisher) \(.origin)"'
   docker buildx imagetools inspect ghcr.io/vereinos/vereinos-imkerei@<digest>   # auf einem Rechner mit Docker, zeigt linux/amd64 und linux/arm64
   ```

   Erwartet: Je Modul sind beide Werte gleich und gleich dem Wert in `packaging/module-images.json` des Release, `publisher` ist `vereinos`, `origin` ist `catalog`, `imagetools inspect` zeigt beide Plattformen. Den Pfad des Sockets nennt `supervisor_socket` in der Konfiguration des Kerns. Der Abnahmebericht legt die Ausgaben von amd64 und arm64 nebeneinander und führt die Digests aus `packaging/published-module-digests.json` je Modul mit Version und Commit auf.
6. **Punkt 14b (Pflicht der Abnahme des Schnittstellen-Release): Sprung über das Umsteige-Release.** Ein Test-Server auf 2026.12.6, in einem zweiten Durchgang auf 2026.12.5, jeweils mit den vier Modulen aus dem Katalog und offline erfassten Imkerei-Einträgen, geht **direkt** auf das Schnittstellen-Release. Erwartet wie in Schritt 2: derselbe Service Worker, keine Zustimmungsfrage, Einträge erhalten, `module.capability_grandfathered` im Prüfprotokoll. Vor dem Entfernen von `legacyOffline` und der Fingerabdruck-Liste prüft die Release-Checkliste, dass das Überspringen des Umsteige-Release nicht mehr gilt.

## 13. Herkunft der Module prüfen (Pflicht)

**Pflicht vor dem nächsten Release. Ohne diese Prüfung kein Release.** Die automatischen Tests arbeiten mit einem nachgestellten Supervisor und nachgestelltem Docker. Dieser Schritt zeigt am echten Server, dass VereinOS erkennt, woher ein Modul stammt, und eine Erlaubnis zurücknimmt, wenn es von Hand ersetzt wird ([Herkunft](modul-faehigkeiten.md#herkunft)). Dauer: etwa 45 Minuten. Geprüft wird nur mit der **Imkerei**: Beiträge, Vereinskasse und Spenden lassen sich nicht von Hand installieren, weil sie einen Schlüssel vom Kern brauchen.

„Im Browser“ heißt: angemeldet als Verwaltung. „Auf dem Server“ heißt: im SSH-Fenster einfügen und Enter drücken. Stimmt eine Erwartung nicht, hier aufhören, Punkt und Anzeige ins [Protokoll](#protokoll) schreiben und nicht veröffentlichen.

### Vorbereiten

1. Ein Test-Server mit dem **vorigen** Release (zurzeit 2026.12.6), eingerichtet nach den Schritten 5 bis 7, mit Backup-Schlüssel aus Schritt 9. Nur erfundene Daten: Der Server wird danach gelöscht.
2. Im Browser: **Verwaltung → Module → Hinzufügen**, bei der Imkerei **Hinzufügen**, warten, bis sie läuft.
3. Das neue Paket einspielen wie in Schritt 10. Es muss mit veröffentlichten Modul-Images gebaut sein: `grep Module-Images BUILDINFO` im Ordner `dist/<version>/` auf dem eigenen Rechner zeigt `published`. Die Imkerei noch **nicht** aktualisieren.
4. Auf dem Server diesen Block einfügen. Er legt drei Kurzbefehle an, die nur in diesem SSH-Fenster gelten; nach einem neuen Anmelden noch einmal einfügen.

   ```sh
   sudo apt-get install -y sqlite3
   cd /
   supervisor() { sudo -u vereinos-supervisor env DOCKER_HOST=unix:///run/vereinos-docker/docker.sock HOME=/var/cache/vereinos-supervisor DOCKER_CONFIG=/var/cache/vereinos-supervisor/docker vos-supervisor "$@"; }
   herkunft() { sudo grep -E '"(version|origin)"' /var/lib/vereinos-supervisor/modules/imkerei/state.json; }
   protokoll() { date -u; sudo -u vereinos sqlite3 -readonly /var/lib/vereinos/core.db "SELECT at, action, target_id, details FROM audit_log WHERE action LIKE 'module.capability_%' ORDER BY seq DESC LIMIT 5"; }
   ```

5. `protokoll` eingeben. Erwartet: die Uhrzeit (UTC), darunter eine Zeile mit `module.capability_grandfathered` und `imkerei`. Die neueste Zeile steht immer oben.

**Wo die Anzeige steht:** **Verwaltung → Module → Installiert → Imkerei**. Dort zählen zwei Stellen: der Abschnitt **Was das Modul zusätzlich darf** und, ganz unten aufgeklappt, **Technische Angaben** mit der Zeile **Herausgeber**. Vor jedem Ablesen die Seite neu laden.

Nach einer Installation auf dem Server kann die Anmeldung in der Imkerei selbst fehlen. Das ist hier normal und kein Fehler: Der Befehl richtet sie nicht ein.

**Den ausgegebenen „next step“ nicht ausführen.** `supervisor install` nennt am Ende zwei weitere Befehle, `vos-core oidc-client set …` und `vos-core ingress set …`. In diesem Schritt 13 gibst du beide **nicht** ein, auch nicht in 13a, 13c und 13d.

### 13a. Rückweg zur Vorversion

Zuerst, solange die alte Version noch installiert ist.

1. Auf dem Server die alte Version von Hand über sich selbst installieren:

   ```sh
   sudo install -m 0644 /var/lib/vereinos-supervisor/modules/imkerei/module.json /tmp/imkerei-alt.json
   supervisor install --manifest /tmp/imkerei-alt.json
   herkunft
   ```

   Erwartet: `Module imkerei <alte Version> is running.`, dann die alte Version und `"origin": "manual"`.
2. Zwei Minuten warten, dann `protokoll`. Erwartet: oben `module.capability_revoked` mit `"reason":"origin_changed"`. Im Browser **nichts** erlauben, auch wenn der Knopf dort steht.
3. Im Browser bei der Imkerei auf die neue Version aktualisieren. Erwartet: Die Frage „Offline-Betrieb für Imkerei erlauben?“ kommt ruhig, **ohne** rote Fläche und ohne Häkchen. **Erlauben** wählen und warten, bis das Update fertig ist.
4. `herkunft`. Erwartet: die neue Version und `"origin": "catalog"`. Im Browser: „Offline-Betrieb: erlaubt“, Herausgeber „VereinOS“.
5. Im Browser bei der Imkerei unter **Vorige Version** auf **Auf <alte Version> zurücksetzen**, dann **Zurücksetzen**. Warten, bis es fertig ist.
6. Erwartet:
   - `herkunft`: die alte Version und `"origin": "manual"`.
   - `protokoll`: oben eine **neue** Zeile `module.capability_revoked` mit `"reason":"origin_changed"`.
   - Im Browser: „Offline-Betrieb: nicht erlaubt“, darüber „Offline-Betrieb ausgeschaltet, weil das Modul von Hand am Server installiert wurde. Erlaube ihn nur, wenn du weißt, woher das Modul kommt.“, Herausgeber „Unbekannt (von Hand am Server installiert)“.

### 13b. Installation aus dem Katalog

1. Im Browser bei der Imkerei **Entfernen**, **Daten behalten**, bestätigen. Danach **Verwaltung → Module → Hinzufügen**, bei der Imkerei **Hinzufügen**.
2. Erwartet: Die Frage „Offline-Betrieb für Imkerei erlauben?“ ohne rote Fläche und ohne Häkchen; im Text steht „stammt aus dem Katalog von VereinOS“. **Erlauben** wählen und warten, bis die Imkerei läuft.
3. `herkunft`. Erwartet: die neue Version und `"origin": "catalog"`.
4. Im Browser: „Offline-Betrieb: erlaubt“, Herausgeber „VereinOS“.

### 13c. Von Hand ersetzt: Die Erlaubnis geht

Ausgangslage ist das Ende von 13b, die Erlaubnis gilt also.

1. Die Modulseite im Browser schließen: Schon ihr Öffnen löst den Abgleich aus, hier soll der Kern es allein merken.
2. Auf dem Server:

   ```sh
   date -u
   supervisor install --manifest /usr/share/vereinos/catalog/imkerei/module.json
   herkunft
   ```

   Erwartet: `Module imkerei <neue Version> is running.` und `"origin": "manual"`, obwohl es dasselbe Programm ist.
3. Zwei Minuten warten, dann `protokoll`. Erwartet: oben eine neue Zeile `module.capability_revoked` mit `"reason":"origin_changed"`, höchstens etwa 85 Sekunden nach dem Ende der Installation.
4. Erst jetzt die Modulseite öffnen. Erwartet: „Offline-Betrieb: nicht erlaubt“, der Hinweis „… weil das Modul von Hand am Server installiert wurde. …“ und der Herausgeber „Unbekannt (von Hand am Server installiert)“, wie in 13a.
5. **Erlauben** drücken. Erwartet: eine rote Warnung, die mit „Imkerei wurde von Hand am Server installiert.“ beginnt. Das Häkchen ist **leer**, und **Erlauben** geht erst, wenn es gesetzt ist. **Nicht erlauben** wählen.

### 13d. Aus dem Katalog mit `--no-pull`

`--no-pull` nimmt das Image, das schon auf dem Server liegt, ohne es neu zu laden. VereinOS kann die Herkunft dann nicht bestätigen.

1. 13b wiederholen (entfernen, hinzufügen, **Erlauben**), damit die Erlaubnis wieder gilt. `herkunft` zeigt `"origin": "catalog"`.
2. Auf dem Server:

   ```sh
   supervisor install --catalog-id imkerei --no-pull
   herkunft
   ```

   Erwartet: `Module imkerei <neue Version> is running.` und `"origin": "unverified"`.
3. Zwei Minuten warten, dann `protokoll`. Erwartet: oben eine neue Zeile `module.capability_revoked` mit `"reason":"origin_changed"`.
4. Im Browser. Erwartet: „Offline-Betrieb: nicht erlaubt“, „Offline-Betrieb ausgeschaltet, weil VereinOS nicht prüfen kann, woher das Modul stammt. Erlaube ihn nur, wenn du weißt, woher das Modul kommt.“, Herausgeber „Nicht bekannt (wird beim nächsten Update aus dem Katalog geprüft)“.
5. **Erlauben** drücken. Erwartet: eine rote Warnung, die mit „VereinOS kann nicht prüfen, woher diese Version von Imkerei stammt.“ beginnt, mit leerem Häkchen. **Nicht erlauben** wählen.

### Ergebnis festhalten

Ins [Protokoll](#protokoll): je 13a bis 13d „OK“ oder die abweichende Anzeige, dazu die Ausgaben von `herkunft` und `protokoll`. Danach den Server löschen (Schritt 11).

## Protokoll

In den Release-Notizen festhalten: Datum, Anbieter oder Hypervisor, Architektur, Kernel, Ergebnis je Schritt (OK oder Meldung), Werte aus `docker info` und `systemd-analyze security`. Fehler als GitHub-Issue mit Schritt und Meldung.
