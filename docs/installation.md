# Installation auf Debian 13

VereinOS kommt als Debian-Paket `vereinos` (amd64, arm64) mit einem Installationsskript `install.sh`. Der Ablauf für Laien:

1. **Server bestellen:** ein VPS mit Debian 13, mindestens 2 GB Arbeitsspeicher, dazu eine eigene Domain (z. B. `verein.example`).
2. **Skript ausführen:** fünf Dateien laden, Signatur und Prüfsummen prüfen, `install.sh` starten. Es prüft den Server, installiert alles und nennt am Ende die DNS-Einträge, die Adresse der Einrichtung und den Einmal-Code.
3. **DNS eintragen:** zwei Einträge beim Anbieter der Domain.
4. **Browser:** `https://verein.example/einrichten` öffnen und den Einmal-Code eingeben.

Daten löscht das Paket nie, auch nicht beim Entfernen. Kein Dienst läuft als root. Backups laufen jede Nacht, sobald jemand einmal `sudo vos-core backup keygen` ausgeführt hat (siehe [Backup](backup.md#zeitplan)).

## Voraussetzungen

- Debian 13 (trixie), amd64 oder arm64, mit systemd. Ein frischer Server ist am besten: Auf Port 80 und 443 darf noch nichts laufen (kein Apache, kein nginx), und Docker darf noch keine Container haben.
- Zugang als root oder mit `sudo` über SSH.
- Mindestens 2 GB Arbeitsspeicher (bei weniger warnt das Skript).
- cgroup v2 und unprivilegierte User-Namespaces (bei Debian 13 Standard), für rootless Docker.
- Eine Domain, bei der man zwei DNS-Einträge anlegen kann. Ohne Domain läuft VereinOS nur auf dem Server selbst (Zugriff über einen SSH-Tunnel, siehe unten).

## Schritt für Schritt

Auf dem Server, als normaler Benutzer mit `sudo` (oder als root ohne `sudo`). `<version>` ist die Version des Release, z. B. `2026.10.0`; bei arm64-Servern `arch=arm64` setzen.

```sh
v=<version>
arch=amd64   # auf arm64-Servern: arm64 (dpkg --print-architecture zeigt es)
(
set -e   # in den Klammern: beim ersten Fehler aufhören, die Shell bleibt offen
mkdir vereinos-$v   # frischer Ordner je Version; gibt es ihn schon, endet der Block hier
cd vereinos-$v
base=https://codeberg.org/oerm/vereinos/releases/download/v$v
deb=vereinos_${v}_${arch}.deb
curl -fLO $base/install.sh
curl -fLO $base/$deb
curl -fLO $base/SHA256SUMS
curl -fLO $base/SHA256SUMS.sig
# Die erlaubten Schlüssel aus dem Git-Repository am Tag, nicht aus dem Release:
curl -fL -o allowed_signers https://codeberg.org/oerm/vereinos/raw/tag/v$v/packaging/allowed_signers
# Erst die Signatur, dann je Datei ihre Zeile in SHA256SUMS, nur dann installieren:
ssh-keygen -Y verify -f allowed_signers -I release@vereinos -n vereinos-release -s SHA256SUMS.sig < SHA256SUMS
grep "  install.sh\$" SHA256SUMS | sha256sum -c -
grep "  $deb\$" SHA256SUMS | sha256sum -c -
sudo sh install.sh --deb $deb --domain verein.example
)
```

Den Block am Stück einfügen. In den Klammern bricht `set -e` beim ersten Fehler ab, und `install.sh` startet nur, wenn alle Downloads geklappt haben, die Signatur gültig ist (`Good "vereinos-release" signature for release@vereinos`) und `install.sh` und das Paket zu ihrer Prüfsumme passen (je eine Zeile `OK`). Scheitert ein Schritt, steht die Fehlermeldung darüber, und es wurde nichts installiert. `curl -f` speichert eine Fehlerseite (z. B. 404) nicht als Datei, sondern bricht ab. Die Klammern sorgen dafür, dass nur dieser Block endet, nicht die SSH-Sitzung.

Warum so genau:

- **Frischer Ordner:** Dateien eines früheren Versuchs oder der Vorversion können nicht mitgeprüft werden. Gibt es `vereinos-<version>` schon, endet der Block mit `File exists`; dann den Ordner löschen (`rm -r vereinos-<version>`) und den Block noch einmal einfügen.
- **Je Datei ihre Zeile:** `sha256sum -c -` bekommt genau die Zeile der Datei. Fehlt sie, scheitert es (`no properly formatted checksum lines found`, deutsch „keine korrekt formatierte Prüfsummenzeile“). Weil der Dateiname die Version enthält, gehört die Signatur damit sicher zu dieser Version: Eine alte, echt signierte `SHA256SUMS` nennt das neue Paket nicht. Ein `sha256sum -c --ignore-missing SHA256SUMS` würde eine fehlende Zeile dagegen still übergehen.

Bewusst nicht `curl … | sh`: So liegt das Skript vor dem Start auf der Platte, man kann es lesen, und Signatur und Prüfsumme sind vorher geprüft. `install.sh` prüft die Prüfsumme des Pakets noch einmal (`SHA256SUMS` muss daneben liegen), die Signatur aber nicht: Es kommt vom selben Server wie die Dateien, die es prüfen müsste.

**Signatur prüfen.** `ssh-keygen` (OpenSSH 8.1 oder neuer, auf Debian 13 im Paket `openssh-client`) prüft, dass `SHA256SUMS` mit dem Release-Schlüssel signiert ist und seitdem nicht verändert wurde. Schlägt die Prüfung fehl, nichts installieren. Die Meldung nennt den Fingerabdruck des Schlüssels; er muss lauten (und darf in [`SECURITY.md`](../SECURITY.md#schlüsselwechsel-und-widerruf) nicht als widerrufen stehen):

```
SHA256:Y5a25cbBI8cWEgqUt4rG6qW1/uMIYf9FIVVLKOgzcxE
```

Derselbe Fingerabdruck steht in [`SECURITY.md`](../SECURITY.md#release-signatur) und als Kommentar in [`packaging/allowed_signers`](../packaging/allowed_signers).

> **Was Prüfsumme und Signatur schützen:** Die Prüfsumme erkennt kaputte oder abgebrochene Downloads. Die Signatur erkennt außerdem einen ausgetauschten Download: Wer nur die Release-Dateien ändern kann (Server, Spiegel, Zwischenstation), kann keine gültige Signatur erzeugen, denn der private Schlüssel liegt nur beim Maintainer. **Vertrauensanker** ist `allowed_signers` im Git-Repository (mit Historie und Review), nicht eine Datei neben dem Download. Ehrlich gesagt kommen beide hier von Codeberg: Wer das Konto des Maintainers oder Codeberg selbst übernimmt, könnte auch `allowed_signers` ändern. Dagegen hilft nur der Abgleich des Fingerabdrucks über einen zweiten Weg, etwa einen älteren Klon des Repositorys (`git log -p packaging/allowed_signers`) oder eine Nachfrage beim Maintainer. Ein geänderter Schlüssel kommt nur per Pull Request und wird in den Release-Notizen genannt.

### Was `install.sh` tut

Aufruf: `sudo sh install.sh --deb <datei> [--domain verein.example] [--yes]`

**Zuerst nur prüfen.** Schlägt eine Prüfung fehl, endet das Skript mit Exit-Code 2 und der Meldung „Nothing was changed.“; am Server hat sich dann nichts geändert:

- läuft als root, `/etc/os-release` ist Debian 13, Architektur amd64 oder arm64 und passend zum Paket,
- `SHA256SUMS` liegt neben dem Paket, und die Prüfsumme stimmt,
- systemd ist PID 1, cgroup v2, unprivilegierte User-Namespaces erlaubt,
- Port 80 und 443 sind frei (`ss`; belegt sie schon `vos-core` aus einem früheren Lauf, ist das in Ordnung),
- die Domain ist ein Hostname (ohne `https://`, ohne Pfad, keine IP-Adresse) und `public_url` ist nicht schon auf eine andere Domain gesetzt,
- der systemweite Docker-Daemon (`docker.service` aus dem Paket `docker.io`) hat keine Container. Hat er welche, bricht das Skript ab: VereinOS braucht einen eigenen Server. Sonst fragt es, ob es ihn abschalten darf (`--yes` beantwortet die Frage; ohne Terminal ist `--yes` nötig).

Warnungen (ohne Abbruch) gibt es bei weniger als 2 GB Arbeitsspeicher und bei nicht synchronisierter Uhr (`timedatectl`): Passkeys und Zertifikate brauchen die richtige Zeit.

**Dann installieren:** `apt-get update` und `apt-get install ./<paket>` (holt Docker und die übrigen Abhängigkeiten aus Debian, mit `VOS_INSTALL_SH=1`, damit `postinst` weder zusätzlich auf den systemweiten Docker hinweist noch eigene „Next steps“ ausgibt: die nächsten Schritte zeigt nur das Skript), danach `systemctl disable --now docker.socket docker.service`. Mit `--domain` setzt es per `vos-core config set` erst `public_url https://<domain>`, dann `tls acme`, und startet `vos-core` neu. Ist beides schon so gesetzt, ändert es nichts.

**Am Ende zeigt es:**

- mit `--domain` die DNS-Einträge: `<domain>` und `*.<domain>` je öffentlicher Adresse der eigenen Netzwerkschnittstellen (A für IPv4, AAAA für IPv6). Steht keine öffentliche Adresse auf den Schnittstellen (NAT), nimmt man die Adresse aus dem Kundenmenü des Anbieters. Den genauen Abgleich macht der Schritt „Domain“ der Einrichtung (siehe [TLS](tls.md#in-der-oberfläche)).
- ohne `--domain` statt der Tabelle den Hinweis, die Domain später in der Verwaltung (Verein → Domain und Zertifikate, dort mit den DNS-Einträgen) oder mit einem zweiten Lauf mit `--domain` einzurichten, und den SSH-Tunnel (siehe unten),
- die Adresse der Einrichtung (`https://<domain>/einrichten`, ohne `--domain` `http://localhost:8300/einrichten`),
- den Einmal-Code aus dem Journal von `vos-core` (es wartet darauf höchstens 30 Sekunden). Der Code steht nur auf dem Terminal und im Journal, in keiner Datei; das Skript schreibt kein eigenes Protokoll. Er gilt 60 Minuten und einmal; nach Ablauf gibt ein `sudo systemctl restart vos-core` einen neuen, solange es noch keine Administration gibt.
- den Schritt für die Backups: `sudo vos-core backup keygen` und die Identität außerhalb des Servers aufbewahren (siehe [Backup](backup.md#einmalig-schlüssel-einrichten)).

Ein zweiter Lauf ändert nichts, was schon eingerichtet ist, und zeigt die Angaben erneut.

**Ohne `install.sh`** (`apt-get install ./<paket>` von Hand) gibt `postinst` bei der ersten Installation selbst kurze „Next steps“ aus (Domain, Einmal-Code, Backups). Läuft dann der systemweite Docker-Daemon (`docker.service` oder `docker.socket` aktiv), warnt `postinst` auf stderr. Er läuft als root und wird nicht gebraucht; abschalten mit `sudo systemctl disable --now docker.socket docker.service`, aber nur, wenn `/var/lib/docker/containers` leer ist. Das Paket selbst ändert am Docker-Dienst nichts.

**Ohne `--domain`** lauscht der Kern nur auf `127.0.0.1:8300`. Entweder das Skript später mit `--domain` noch einmal starten, oder die Einrichtung über einen SSH-Tunnel öffnen: `ssh -L 8300:localhost:8300 <benutzer>@<server>`, dann im eigenen Browser `http://localhost:8300/einrichten`. Eine Domain lässt sich auch danach im Schritt „Domain“ der Einrichtung setzen.

**Lokaler Test in einer VM:** Hier empfiehlt sich vor der Einrichtung `sudo vos-core config set public_url http://verein.localhost:8300` und `sudo systemctl restart vos-core`, dann derselbe Tunnel und im Browser `http://verein.localhost:8300/einrichten`. Browser lösen `*.localhost` selbst auf den eigenen Rechner auf, der Tunnel nimmt den `Host`-Header mit. Die Module liegen dann unter `<adresse>.verein.localhost:8300` und gehören zur selben Site wie der Kern; ihre obere Leiste zeigt Konto und App-Raster (unter `http://localhost:8300` nur „Anmelden“, siehe [Site und Sitzungs-Cookie](konfiguration.md#site-und-sitzungs-cookie)). Ist Port 8300 auf dem eigenen Rechner belegt: `public_url` `http://verein.localhost:8301`, Tunnel `ssh -N -L 8301:localhost:8300 …`, Aufruf `http://verein.localhost:8301/einrichten`. Passkeys sind an den Hostnamen gebunden, die Adresse also vor dem ersten Passkey festlegen. Ein späterer Umstieg mit `install.sh --domain` ist auch von `http://<name>.localhost` aus möglich, braucht dann aber neue Passkeys.

Exit-Codes: `0` fertig, `1` ein Schritt ist fehlgeschlagen (`apt-get`, `systemctl`), `2` eine Prüfung ist fehlgeschlagen oder der Aufruf ist falsch, nichts wurde geändert.

## Was das Paket einrichtet

| Was | Wo |
| --- | --- |
| Programme | `/usr/bin/vos-core`, `/usr/bin/vos`, `/usr/bin/vos-supervisor`; `/usr/lib/vereinos/vos-upgrade` (0755, nicht im `PATH`) für das [Kern-Update mit Rückweg](#automatisch-mit-rückweg) |
| Abhängigkeiten (`Depends`) | aus Debian: `docker.io`, `docker-cli`, `docker-compose`, `rootlesskit`, `uidmap`, `slirp4netns`, `dbus-user-session` (rootless Docker), `busybox-static` (`/bin/busybox` für das [Terminal](supervisor.md#terminal)), `procps` (`/bin/kill` für `vos-docker.service`), dazu `systemd`, `init-system-helpers`, `ca-certificates` |
| Modulkatalog | `/usr/share/vereinos/catalog/<id>/module.json` (die Manifeste aus `modules/`) |
| Vertrauensanker | `/usr/share/vereinos/allowed_signers` (root, 0644): der Release-Schlüssel, gegen den der Supervisor einen [signierten Modul-Katalog](supervisor-schnittstelle.md#signierter-katalog) und `vos-upgrade` die Pakete eines [Kern-Updates](#automatisch-mit-rückweg) prüfen |
| Dienste | `vos-core.service` (Alias `vereinos.service`), `vos-supervisor.service`, `vos-docker.service` in `/usr/lib/systemd/system/` |
| Kern-Update | `vos-core-upgrade.path` (eingeschaltet) startet `vos-core-upgrade.service` (root, `oneshot`), ebenda |
| Backup-Schlüssel | `vos-backup-key.path` (eingeschaltet) startet `vos-backup-key.service` (root, `oneshot`), siehe [Backup](backup.md#einrichten-in-der-verwaltung) |
| Kopie außer Haus einrichten | `vos-backup-offsite-setup.path` (eingeschaltet) startet `vos-backup-offsite-setup.service` (root, `oneshot`), siehe [Backup](backup.md#einrichten-im-browser) |
| Backups | `vos-core-backup.service` mit `vos-core-backup.timer` (jede Nacht ab 3:00) und `vos-supervisor-backup.service` mit `vos-supervisor-backup.timer` (ab 3:30), ebenda; die Timer sind eingeschaltet, die Dienste laufen nur über sie oder von Hand |
| Benutzer | `vereinos` (Kern) und `vereinos-supervisor` (Supervisor und Docker), aus `/usr/lib/sysusers.d/vereinos.conf`; ohne Login-Shell, in keiner weiteren Gruppe, auch nicht in `docker` |
| Ordner | aus `/usr/lib/tmpfiles.d/vereinos.conf`: `/run/vereinos-supervisor` mit `ingress` und `terminal` (je 2750, `vereinos-supervisor:vereinos`), `/var/backups/vereinos` (0755 root), darin `core` (0700 `vereinos`) und `modules` (0700 `vereinos-supervisor`), `/var/lib/vos-core-upgrade` (0750 `root:vereinos`); von systemd: `/var/lib/vereinos`, `/var/lib/vereinos-supervisor`, `/var/cache/vereinos-supervisor` (je 0700) und `/var/lib/vereinos-docker` (0700, Docker selbst setzt 0710) |
| Konfiguration | `/etc/vereinos/core.json` (root, 0644), nur wenn sie fehlt, und dann nur mit `supervisor_socket` |
| Untergeordnete IDs | je 65536 in `/etc/subuid` und `/etc/subgid` für `vereinos-supervisor` (für rootless Docker), hinter dem höchsten belegten Bereich, nur wenn noch kein Eintrag da ist |

Das Paket setzt `public_url` und `tls` nicht: `"tls": "acme"` ohne Domain würde den Start des Kerns mit Exit-Code 2 verhindern. ACME schaltet `install.sh --domain` ein (oder die Administration von Hand, siehe [TLS](tls.md#einrichten)).

Docker kommt aus Debian (`docker.io`, `docker-cli`, `docker-compose`, `rootlesskit`), nicht aus dem Repository von Docker: Sicherheitsupdates kommen über Debian, es braucht keinen fremden APT-Schlüssel, und die Versionen reichen (Docker 26.1, Compose 2.26).

`busybox-static` liefert `/bin/busybox` für das [Terminal](supervisor.md#terminal): Der Supervisor kopiert das statische Programm unverändert in das Image `vos-terminal`. Updates kommen so über Debian; fehlt es, antwortet nur das Terminal mit `terminal_unavailable`.

### Die Dienste

- **`vos-core`** läuft als `vereinos`, Daten in `/var/lib/vereinos` (`StateDirectory`, 0700). Er hat nur das Sonderrecht `CAP_NET_BIND_SERVICE` (Ports unter 1024, für ACME auf 80/443), immer, auch ohne ACME: So muss nie ein Drop-in zur Einstellung `tls` passen. Schreiben darf er sonst nur nach `/var/backups/vereinos/core`. Exit-Code 2 (falsche Konfiguration) startet ihn nicht endlos neu. Die fertige Unit: [`packaging/systemd/vos-core.service`](../packaging/systemd/vos-core.service).
- **`vos-supervisor`** läuft als `vereinos-supervisor` ohne Capabilities, nur mit Unix-Sockets (`RestrictAddressFamilies=AF_UNIX`), und beantwortet über `/run/vereinos-supervisor/supervisor.sock` (0660, Gruppe `vereinos`) die Fragen des Kerns (siehe [Supervisor](supervisor.md#schnittstelle-für-den-kern)). Er braucht `vos-docker`.
- **`vos-docker`** ist rootless Docker als Systemdienst unter `vereinos-supervisor`, Socket `/run/vereinos-docker/docker.sock` in einem Ordner mit 0700: Der Kern kommt nicht an Docker, und `/run/docker.sock` des systemweiten Daemons nutzt niemand. Details in [Supervisor](supervisor.md#betrieb-mit-rootless-docker-debian-13).
- **`vos-core-backup`** (`Type=oneshot`) ruft als `vereinos` `vos-core backup create --keep-days ${VOS_BACKUP_KEEP_DAYS}` auf, ohne Docker, höchstens 1 Stunde. **`vos-supervisor-backup`** ruft als `vereinos-supervisor` `vos-supervisor backup create --all …` auf, mit demselben `DOCKER_HOST` wie `vos-supervisor`, höchstens 3 Stunden; es braucht einen laufenden `vos-docker` (`Requisite=`), startet ihn aber nie selbst. Fehlt `/etc/vereinos/backup-recipients.txt` oder ist sie leer, gilt ein Lauf als übersprungen, nicht als fehlgeschlagen, und das Journal sagt warum. Beide laufen ohne Netz (`PrivateNetwork=yes`, `IPAddressDeny=any`, nur `AF_UNIX`), ohne Capabilities, mit `PrivateUsers=yes`, und geben nach (`Nice=10`, `IOSchedulingClass=idle`, `CPUWeight=20`). Schreiben dürfen sie nur: der Kern-Lauf in `/var/lib/vereinos` und `/var/backups/vereinos/core`, der Supervisor-Lauf in `/var/lib/vereinos-supervisor`, `/var/cache/vereinos-supervisor` und `/var/backups/vereinos/modules`; fehlt einer dieser Ordner, scheitert der Lauf. Zeitplan, Aufbewahrung und Drop-ins: [Backup](backup.md#zeitplan).

- **`vos-core-upgrade`** (`Type=oneshot`, höchstens 3 Stunden) führt als root genau `/usr/lib/vereinos/vos-upgrade run` aus, gestartet von `vos-core-upgrade.path`, sobald der Kern `/var/lib/vereinos/core-update/request.json` anlegt oder `/var/lib/vos-core-upgrade/inflight` nach einem unterbrochenen Update noch da ist. Ohne Netz (`PrivateNetwork=yes`, `IPAddressDeny=any`, nur `AF_UNIX` für `systemctl`), mit `ProtectHome`, `PrivateTmp`, `ProtectKernelTunables`/`-Modules`/`-Logs`, `ProtectClock`, `ProtectHostname`, `RestrictRealtime`, `LockPersonality` und `SystemCallArchitectures=native`. `ProtectSystem=` geht nicht, weil `dpkg` nach `/usr` und `/etc` schreibt; `NoNewPrivileges=` und `RestrictSUIDSGID=` gehen nicht, weil Maintainer-Skripte und `runuser` sie brauchen. Ablauf: [Automatisch mit Rückweg](#automatisch-mit-rückweg).
- **`vos-backup-key`** (`Type=oneshot`, höchstens 1 Minute) führt als root `vos-core backup install-recipient --request /var/lib/vereinos/backup-key/request.txt` aus, gestartet von `vos-backup-key.path`, sobald der Kern nach dem Assistenten „Backup einrichten“ einen öffentlichen Schlüssel ablegt. Ohne Netz, mit `ProtectSystem=strict`, schreiben nur in `/etc/vereinos` und den Anfrageordner, einzige Capability `CAP_DAC_OVERRIDE` (Anfrage im Ordner von `vereinos` lesen und löschen). Eine vorhandene Empfängerdatei ändert er nie: [Backup, Einrichten in der Verwaltung](backup.md#einrichten-in-der-verwaltung).
- **`vos-backup-offsite-setup`** (`Type=oneshot`, höchstens 1 Minute) führt als root `vos-core backup offsite install-request --request /run/vereinos/offsite-setup/request.json` aus, gestartet von `vos-backup-offsite-setup.path`, sobald der Kern nach dem Assistenten „Kopie außer Haus“ eine Anfrage in sein `RuntimeDirectory=` (`/run/vereinos`, tmpfs) legt. Ohne Netz, mit `ProtectSystem=strict`, schreiben nur in `/etc/vereinos`, den Anfrageordner und `/var/lib/vereinos-offsite`, einzige Capability `CAP_DAC_OVERRIDE`; das Ergebnis liegt in seinem `RuntimeDirectory=` `/run/vos-backup-offsite-setup` (`0755`, bleibt bis zum Neustart). Mit `/etc/vereinos/backup-offsite.lock` lehnt er jede Anfrage ab: [Backup, Einrichten im Browser](backup.md#einrichten-im-browser).

Bewertung mit `systemd-analyze security --offline=true` (Debian 13, systemd 257):

| Unit | Wert |
| --- | --- |
| `vos-core.service` | 1,5 OK |
| `vos-supervisor.service` | 1,1 OK |
| `vos-docker.service` | 9,2 UNSAFE |
| `vos-core-backup.service` | 0,2 SAFE |
| `vos-supervisor-backup.service` | 0,2 SAFE |
| `vos-core-upgrade.service` | 6,3 MEDIUM |

Der Wert von `vos-core-upgrade` ist erwartet hoch: Der Dienst muss als root Pakete einspielen. Dafür führt er nur ein Programm aus, ohne Netz, und installiert nur signierte Pakete. Der hohe Wert von `vos-docker` ist erwartet: rootless Docker muss Namespaces anlegen und die setuid-Programme `newuidmap`/`newgidmap` aufrufen, verträgt also kaum eine der Sperren. Der Daemon läuft trotzdem als `vereinos-supervisor`, nicht als root.

Nützliche Befehle:

```sh
systemctl status vereinos vos-supervisor vos-docker
sudo journalctl -u vos-core -f            # Meldungen des Kerns, auch der Einmal-Code
sudo systemctl restart vos-core           # nach einer Änderung an core.json
systemctl list-timers 'vos-*'             # nächstes und letztes Backup
```

## Update

Ist eine Version mit `/usr/lib/vereinos/vos-upgrade` installiert, aktualisiert sich der Server auf Wunsch selbst, mit automatischem Rückweg: [Automatisch mit Rückweg](#automatisch-mit-rückweg). Von Hand geht es so, wie bei der Installation, in einem frischen Ordner je Version und nur nach Signatur und Prüfsumme; statt `install.sh` spielt `apt-get` das Paket ein:

```sh
v=<neue version>
arch=amd64   # auf arm64-Servern: arm64
(
set -e
mkdir vereinos-$v
cd vereinos-$v
base=https://codeberg.org/oerm/vereinos/releases/download/v$v
deb=vereinos_${v}_${arch}.deb
curl -fLO $base/$deb
curl -fLO $base/SHA256SUMS
curl -fLO $base/SHA256SUMS.sig
curl -fL -o allowed_signers https://codeberg.org/oerm/vereinos/raw/tag/v$v/packaging/allowed_signers
ssh-keygen -Y verify -f allowed_signers -I release@vereinos -n vereinos-release -s SHA256SUMS.sig < SHA256SUMS
grep "  $deb\$" SHA256SUMS | sha256sum -c -
sudo apt-get install ./$deb
)
```

Die Zeile mit `grep` ist hier besonders wichtig: Ohne sie würde eine alte, echt signierte `SHA256SUMS` zusammen mit einem ausgetauschten neuen Paket durchgehen. Ein Test (`TestInstallGuide` in [`packaging/guide_test.go`](../packaging/guide_test.go)) führt beide Blöcke mit nachgestellten Downloads aus und prüft, dass in diesen Fällen nichts installiert wird.

Das Update startet `vos-core` und `vos-supervisor` neu (`try-restart`: nur was läuft). `vos-docker` und damit die Module laufen weiter, damit nicht jedes Update des Kerns alle Module anhält. `core.json` und alle Daten bleiben, wie sie sind; auch ein zweites `apt-get install` oder `dpkg-reconfigure vereinos` ändert sie nicht. Einen Dienst oder Timer, den die Administration abgeschaltet hat (`systemctl disable`), schaltet das Update nicht wieder ein; die eingeschalteten Backup-Timer startet es (falls sie nicht laufen).

Aktualisiert Debian Docker selbst (`docker.io`, `rootlesskit`), läuft `vos-docker` bis zum nächsten Neustart mit den alten Programmen weiter (`needrestart` zeigt das an). Dann `sudo systemctl restart vos-docker`; die Module starten danach von selbst wieder.

**Backup vor dem Update.** Bevor `apt-get` etwas austauscht, sichert das Paket (`preinst`) Kern und Module verschlüsselt, mit denselben Units wie das [nächtliche Backup](backup.md#zeitplan): erst `vos-core-backup`, dann `vos-supervisor-backup`. Sobald die erste Backup-Unit startet, zeigt die Ausgabe `vereinos: backing up before the update …`; je nach Datenmenge dauert das einige Minuten. Läuft gerade der nächtliche Lauf, wartet das Update auf ihn. Die Backups landen im üblichen Ziel und unterliegen der üblichen Rotation.

Scheitert ein Backup, bricht das Update ab: `apt-get` meldet einen Fehler, die alte Version bleibt installiert und läuft weiter, angehalten wurde nichts. Die Meldung nennt die Unit und `sudo journalctl -u <unit>`. Erst die Ursache beheben, dann das Update wiederholen. Nur wer bewusst ohne Backup aktualisieren will, setzt die Übersteuerung für genau diesen Aufruf:

```sh
sudo VOS_UPGRADE_WITHOUT_BACKUP=1 apt-get install ./$deb
```

Ohne Abbruch, aber mit Warnung (im Protokoll `/var/log/apt/term.log`) läuft das Update ohne Backup weiter, wenn

- noch kein Schlüssel eingerichtet ist (`/etc/vereinos/backup-recipients.txt` fehlt oder ist leer; einrichten mit `sudo vos-core backup keygen`),
- `VOS_UPGRADE_WITHOUT_BACKUP=1` gesetzt ist,
- systemd nicht läuft (chroot, Container),
- `/usr/sbin/policy-rc.d` den Start verbietet (Exit-Code 101, wie bei `deb-systemd-invoke`; dann nur diese Unit; startet so keine der beiden, warnt `preinst` zusätzlich „no backup unit was started“),
- `vos-docker` nicht läuft: Dann sichert es nur den Kern („modules not backed up: vos-docker is not running“).

Die Backup-Dienste startet `preinst` mit `systemctl start`, nicht mit `deb-systemd-invoke`: Sie sind statisch (ohne `[Install]`), und `deb-systemd-invoke` startet statische Units nicht.

**Härtung der Module nachziehen.** Die Module laufen beim Update weiter, mit den Container-Einstellungen ihrer letzten Installation bzw. ihres letzten Updates. Bringt die neue Version eine strengere [Härtung](supervisor.md#härtung) mit, weist das Update darauf hin. Übernehmen, wenn es passt (jedes geänderte Modul startet dabei kurz neu, die Daten bleiben):

```sh
sudo -u vereinos-supervisor vos-supervisor compose refresh --all
```

Ein Modul, das so nicht startet, behält seine alten Einstellungen (Exit-Code 1); ein angehaltenes bekommt die neuen bei seinem nächsten Start. Einzelheiten: [Supervisor, Härtung nachziehen](supervisor.md#härtung-nachziehen).

Automatisch geprüft sind `preinst` (mit nachgestelltem `systemctl`, `packaging/preinst_test.go`) und `compose refresh` (mit Docker im Integrationstest). **Noch von Hand auf der Test-VM zu prüfen:** ein Paket-Update mit Backup (beide Dateien im Ziel, `verify` intakt), ohne Schlüssel (Warnung, Update läuft), mit scheiterndem Backup (etwa Empfängerdatei `0666`: Abbruch, alte Version läuft weiter, danach mit `VOS_UPGRADE_WITHOUT_BACKUP=1`) und `compose refresh --all` auf einer Anlage mit Modulen eines älteren Supervisors.

**Neu nach 2026.11.6: Umleitung auf `public_url`.** Der Kern leitet Seiten der Oberfläche, die unter einer anderen Adresse als `public_url` geöffnet werden, auf `public_url` um (siehe [Konfiguration](konfiguration.md#umleitung-auf-die-öffentliche-adresse)). Wer einen Reverse-Proxy davor hat, prüft vor dem Update, dass er den `Host`-Header unverändert weitergibt (nginx: `proxy_set_header Host $host;`) oder in `trusted_proxies` steht. Sonst endet der Aufruf nach dem Update in einer Weiterleitungsschleife.

Die Module aktualisiert das Paket nicht selbst: Es bringt nur den neuen Katalog mit, auf Digests festgelegte Images inklusive. Ein Modul kommt danach mit `sudo -u vereinos-supervisor vos-supervisor update <id>` auf die neue Version, mit verschlüsseltem Backup vorher und Rückweg bei Fehlern ([Supervisor, Update](supervisor.md#update)).

### Automatisch mit Rückweg

Braucht ein [Transport](stand.md#kern-update) einen neueren Kern, gibt eine Person mit `core.transport.apply` das Kern-Update frei (`vos stand apply` mit frischem `vos login`). Der Kern lädt dann ohne besondere Rechte die Release-Dateien der Zielversion und der installierten Version von `release_url` nach `/var/lib/vereinos/core-update/<version>/` und legt `request.json` an. `vos-core-upgrade.path` startet daraufhin den root-Dienst `vos-core-upgrade.service` (`/usr/lib/vereinos/vos-upgrade run`). Er läuft unter einer Sperre (`flock` auf `/run/vos-core-upgrade.lock`), ruft Programme nur mit absolutem Pfad und fester Umgebung (`PATH`, `LANG=C`, `DEBIAN_FRONTEND=noninteractive`) und ohne Shell auf und nimmt vom Kern nur `id`, zwei streng geprüfte Versionen (`^20\d\d\.(1[0-2]|[1-9])\.(0|[1-9]\d{0,2})$`) und `arch` an:

1. `request.json` lesen (nur eine reguläre Datei bis 4 KiB, kein Link, JSON ohne unbekannte Felder) und sofort löschen; was keine solche Datei ist (auch ein Ordner), löscht der Dienst ebenso und lehnt ab (`bad_request`). `state.json` mit der Phase entsteht schon hier, **bevor** `request.json` verschwindet: So sieht der Kern immer eine der beiden Dateien und kann eine laufende Prüfung von einem verlorenen Auftrag unterscheiden (im Protokoll steht dann die Phase `checking`). Die Zielversion muss neuer sein, die Ausgangsversion die installierte (`dpkg-query`, Status `install ok installed`), `arch` die von `dpkg --print-architecture`.
2. Je Version `SHA256SUMS` (bis 64 KiB), `SHA256SUMS.sig` (bis 16 KiB) und das Paket (bis 256 MiB) in das root-eigene `work/<id>/` (`0700`) kopieren. **Vor** dem Kopieren prüft der Dienst den freien Platz aus den Größen der Dateien: in `/var/lib/vos-core-upgrade` für die Kopien, in `/var/lib/vereinos` zweimal `core.db` (Kopie, migrierte Datenbank) und zweimal das größere der beiden Pakete (zum Entpacken, das alte im Rückweg); liegen beide Ordner auf einem Dateisystem, muss alles zusammen passen. Jeden Ordner und jede Datei unterhalb von `/var/lib/vereinos` öffnet er ohne symbolische Links (`openat` mit `O_NOFOLLOW`). Geprüft wird **nur die Kopie**: die Signatur gegen das installierte `/usr/share/vereinos/allowed_signers` (Namensraum `vereinos-release`), genau eine Zeile `  vereinos_<version>_<arch>.deb`, der SHA-256 und mit `dpkg-deb -f` `Package`, `Version` und `Architecture`. Bis hier ändert sich nichts; jede Ablehnung hat einen Code (siehe [Kern-Update](stand.md#kern-update)).
3. `systemctl stop vos-core`, dann als `vereinos` `vos-core update snapshot` ([Kopie vor einem Kern-Update](backup.md#kopie-vor-einem-kern-update)). Erst jetzt entsteht `inflight`, und `state.json` merkt sich den SHA-256 der Kopie. Lässt sich eine der beiden Dateien nicht schreiben, bricht der Dienst ab, bevor sich etwas ändert (`refused`/`snapshot_failed`): Ohne `inflight` führte ein Neustart des Servers nicht zurück.
4. `apt-get install -y -o Acquire::Retries=0 -o Dpkg::Options::=--force-confold <work>/vereinos_<neu>_<arch>.deb`: Dabei läuft das [Backup vor dem Update](#update) durch `preinst`, und `postinst` startet den Supervisor neu. Fehlende neue Abhängigkeiten kann `apt` nicht laden (der Dienst hat kein Netz); der Download scheitert, bevor `dpkg` etwas ändert, und das endet als `install_failed`. (`--no-download` geht nicht: Damit sucht `apt` ein lokales Paket in seinem Archiv-Ordner und bricht ab.) Scheitert nur das Vorher-Backup (`preinst`), hat sich nichts geändert: Der alte Kern startet wieder, Ergebnis `refused`/`backup_failed`.
5. `systemctl start vos-core`. Gesund heißt: Innerhalb von 120 Sekunden ist die Unit `active` und `/var/lib/vereinos/core-update/started.json` nennt die neue Version (der Kern schreibt die Datei nach den Migrationen, sobald er lauscht), danach 30 Sekunden ohne Neustart (`NRestarts` unverändert). Dann löscht der Dienst Kopie, `work/<id>` und `inflight`: `updated`.
6. **Rückweg** bei einem Fehler ab Schritt 4 oder wenn `inflight` nach einem Neustart des Servers noch da ist (`interrupted`): `systemctl stop vos-core`, das alte Paket mit `apt-get install --allow-downgrades` und `VOS_UPGRADE_WITHOUT_BACKUP=1` (damit `preinst` nicht den kaputten Stand sichert oder den Rückweg abbricht), dann mit dem **alten** Programm `vos-core update restore-snapshot --sha256 <hash>`, `vos-core` starten und wie in Schritt 5 auf die alte Version warten: `rolled_back`. Scheitert ein Schritt des Rückwegs, bleibt `vos-core` gestoppt, die Kopie bleibt liegen (der Kern löscht sie nach 7 Tagen, siehe [Kopie vor einem Kern-Update](backup.md#kopie-vor-einem-kern-update)), und das Ergebnis `rollback_failed` nennt im Protokoll die Befehle für die Handarbeit.

Kein Maintainer-Skript stoppt oder startet `vos-core-upgrade.service` bei einem Update (nur `prerm remove` stoppt ihn): Das laufende, alte Programm führt das Update zu Ende und notfalls zurück.

**Ergebnis und Protokoll:** `/var/lib/vos-core-upgrade/result.json` (`0640 root:vereinos`) mit `id`, `from`, `to`, `outcome` (`updated`, `refused`, `rolled_back`, `rollback_failed`), `code`, `step`, Zeiten und `replays`; dazu `log/<id>.log` (`0640`, die letzten 10 bleiben) mit Zeit, Schritt, Programm, Exit-Code und der Ausgabe von `apt`/`dpkg`, höchstens 64 KiB, nur druckbares ASCII. Was der Kern ins Journal schreibt, steht dort nie, nur der Verweis `journalctl -u vos-core`. Der Kern übernimmt das Ergebnis in die Tabelle `core_updates` und zeigt es in `vos stand core-update status`; auf dem Server zeigt es `sudo /usr/lib/vereinos/vos-upgrade status`.

**Von Hand nach `rollback_failed`** (die Befehle stehen auch im Protokoll):

```sh
sudo /usr/lib/vereinos/vos-upgrade status          # Ergebnis und Pfad des Protokolls
sudo dpkg --configure -a                            # nur wenn dpkg einen unterbrochenen Lauf meldet
sudo VOS_UPGRADE_WITHOUT_BACKUP=1 apt-get install -y --allow-downgrades /var/lib/vos-core-upgrade/work/<id>/<alt>/vereinos_<alt>_<arch>.deb
sudo runuser -u vereinos -- vos-core update restore-snapshot --sha256 <hash>
sudo systemctl start vos-core
```

**Schlüsselwechsel:** `vos-upgrade` prüft gegen das **installierte** `allowed_signers`, also das des alten Pakets. Ein neuer Release-Schlüssel muss deshalb schon in einer Zeile des alten Pakets stehen, bevor ein mit ihm signiertes Release automatisch eingespielt werden kann: erst ein Release mit beiden Zeilen (signiert mit dem alten Schlüssel), dann Releases mit dem neuen. Wer das überspringt, aktualisiert einmal von Hand. Ein übernommener Kern kann so höchstens ein **neueres, signiertes** Release auslösen – genau das darf `core.transport.apply` ohnehin; ein Downgrade gibt es nur im Rückweg und nur auf die geprüfte vorherige Version.

Ein APT-Repository gibt es nicht: Es bräuchte eine eigene Signier-Infrastruktur, und `apt upgrade` würde am Rückweg vorbei aktualisieren. Ein Update, das `apt` von Hand eingespielt hat, rollt `vos-upgrade` nicht zurück.

### Neue Modul-Versionen ohne neues Paket

Zwischen zwei Paketen kann der Maintainer neue Modul-Versionen als signierten Katalog herausgeben: `vereinos-catalog.json` und `vereinos-catalog.json.sig`. Beide herunterladen, nebeneinander ablegen und einspielen:

```sh
sudo install -m 0644 vereinos-catalog.json vereinos-catalog.json.sig /tmp/
sudo -u vereinos-supervisor vos-supervisor catalog import /tmp/vereinos-catalog.json
sudo -u vereinos-supervisor vos-supervisor update <id>
```

Der Supervisor prüft die Signatur selbst gegen `/usr/share/vereinos/allowed_signers` aus dem Paket, ein eigenes `ssh-keygen -Y verify` braucht es nicht. Er lehnt einen Katalog ab, der nicht neuer ist als der schon eingespielte (Exit-Code 2). `catalog show` zeigt den eingespielten Stand. Wie der Supervisor Paket-Katalog und signierten Katalog zusammenführt: [Supervisor, Signierter Katalog](supervisor-schnittstelle.md#signierter-katalog).

**Erst den Kern, dann den Katalog.** Ein signierter Katalog passt zu jeder Kernversion ab der Untergrenze in `packaging/catalog-floor` (zurzeit 2026.11.14). Ein Modul, dessen neues Manifest einen neueren Kern braucht, lässt der Maintainer im signierten Katalog weg und nennt es im Release-Hinweis; auf einem älteren Kern kommt es dann erst nach dem Kern-Update, auch mit seinen Sicherheitskorrekturen. Neuere Kerne bekommen es schon vorher über ihren Paket-Katalog. Stand das Modul schon in einem früher eingespielten signierten Katalog, ersetzt der neue Katalog diesen ganz: Für das Modul gilt dann wieder der Eintrag des Paket-Katalogs. Eine schon installierte neuere Version bleibt installiert und läuft weiter (ein Update geht nie auf eine ältere Version zurück), bekommt aber kein Update angeboten, bis der Kern aktualisiert ist (dann bringen dessen Paket-Katalog oder der nächste signierte Katalog das Modul wieder). Gab es das Modul bisher nur im signierten Katalog, nicht im Paket-Katalog der Installation, verschwindet es nach dem Import ganz aus dem Katalog: Es lässt sich nicht mehr neu installieren, eine schon installierte Version läuft aber weiter. Lehnt `catalog import` den Katalog trotzdem ab, weil ein Manifest ungültig ist (`invalid signed catalog: module <id>: invalid manifest; nothing was changed`, Exit-Code 2), läuft der Server auf einem Kern unter der Untergrenze: zuerst den Kern aktualisieren ([Update](#update) oder [Automatisch mit Rückweg](#automatisch-mit-rückweg)), dann den Katalog erneut einspielen. Kern-Updates kommen nie über den Modul-Katalog, sondern immer als signiertes Paket. Bis dahin ändert der abgelehnte Import nichts: Der zuvor eingespielte Katalog und der Paket-Katalog gelten weiter.

Module eines anderen Anbieters kommen über dessen eigenen signierten Katalog. In der Regel abonniert ihn die Administration im Browser unter **Verwaltung → Module → Anbieter** mit Kurzname, Katalog-Adresse (`https://`) und Schlüssel des Anbieters, bestätigt mit Passkey ([Hilfe: Anbieter hinzufügen](hilfe/de/module-anbieter.md#abonnieren)). Der Kern holt den Katalog dann sofort, danach etwa stündlich und beim Öffnen der Modulseite (dann höchstens alle 15 Minuten) über https und reicht ihn an den Supervisor weiter; dafür braucht der Server ausgehend Zugang zur Adresse des Anbieters, und der Anbieter sieht die IP-Adresse des Servers. Ohne Browser bleibt der Expertenweg: Schlüssel des Anbieters in `/etc/vereinos/allowed_signers` (root, `0644`; das Paket liefert die Datei nicht aus) und den Katalog ebenso mit `catalog import` einspielen; ein solcher Anbieter steht in der Oberfläche als „Auf dem Server eingetragen“. Seine Module installiert die Administration bewusst, in der Oberfläche unter **Verwaltung → Module → Hinzufügen** (mit dem Hinweis „Nicht von VereinOS“) oder mit `vos-supervisor install --catalog-id <id> --publisher <anbieter>`. Module von VereinOS kann kein Anbieter überschreiben. Dass auch ein übernommener Kern so einen Anbieter hinzufügen kann, ist bewusst in Kauf genommen. Ablauf, Vorrang, Widerruf und Restrisiken: [Supervisor, Kataloge Dritter](supervisor-schnittstelle.md#kataloge-dritter).

## Entfernen und purge

```sh
sudo apt-get remove vereinos    # stoppt und deaktiviert Dienste und Backup-Timer, alle Daten bleiben
sudo apt-get purge vereinos     # löscht ebenfalls keine Daten und nennt, was übrig ist
```

`purge` entfernt die Einträge des Pakets (Dienst-Verknüpfungen, die Zeitstempel der Backup-Timer in `/var/lib/systemd/timers/`), aber nie Daten: `/var/lib/vereinos`, `/var/lib/vereinos-supervisor`, `/var/lib/vereinos-docker`, `/var/lib/vereinos-offsite`, `/var/cache/vereinos-supervisor`, `/var/backups/vereinos`, `/etc/vereinos` (mit `core.json`, der `backup-recipients.txt` und der `backup-offsite.json`, die nur die Administration anlegt), die Benutzer und ihre Einträge in `/etc/subuid` und `/etc/subgid` bleiben. Die Ausgabe nennt die verbliebenen Ordner und die Befehle zum Löschen. Wer wirklich alles entfernen will, macht **erst ein Backup** und dann von Hand:

```sh
sudo rm -rf /var/lib/vereinos /var/lib/vereinos-supervisor /var/lib/vereinos-docker /var/lib/vereinos-offsite /var/cache/vereinos-supervisor /var/backups/vereinos /etc/vereinos
sudo userdel vereinos && sudo userdel vereinos-supervisor && sudo userdel vereinos-offsite   # entfernt auch die Einträge in /etc/subuid und /etc/subgid
```

Vorbild ist YunoHost: Daten gehen nur mit ausdrücklicher Löschung.

## Fehlersuche

| Meldung oder Zustand | Abhilfe |
| --- | --- |
| `this is debian 12; VereinOS needs Debian 13` | Server mit Debian 13 neu aufsetzen; ein Upgrade von Debian 12 geht auch, ist aber Sache der Administration. |
| `checksum of … does not match SHA256SUMS` | Download kaputt: alle Dateien neu laden. |
| `FAILED` oder `no properly formatted checksum lines found` bei `sha256sum -c -` | Nicht installieren. `FAILED`: Download kaputt oder ausgetauscht. Keine Zeile: `SHA256SUMS` nennt die Datei nicht, ist also nicht die dieser Version. Den Ordner `vereinos-<version>` löschen und den Block noch einmal ausführen; bleibt der Fehler, als Sicherheitslücke melden ([SECURITY.md](../SECURITY.md)). |
| `mkdir: cannot create directory 'vereinos-…': File exists` | Ein früherer Versuch liegt noch da: `rm -r vereinos-<version>`, dann den Block noch einmal. |
| `Signature verification failed` oder `Could not verify signature` bei `ssh-keygen -Y verify` | Nicht installieren. Erst alle Dateien und `allowed_signers` (vom Tag `v<version>`) neu laden; bleibt der Fehler, ist `SHA256SUMS` nicht vom Release-Schlüssel signiert: als Sicherheitslücke melden ([SECURITY.md](../SECURITY.md)). |
| `ssh-keygen: unknown option -- Y` | OpenSSH ist älter als 8.1; auf einem Rechner mit neuerem OpenSSH prüfen (Debian 13 hat 10.0). |
| `port 80 is in use` | Ein anderer Webserver läuft, meist Apache oder nginx: `ss -ltnp 'sport = :80'` zeigt ihn, `sudo systemctl disable --now apache2` (oder `nginx`) schaltet ihn ab. |
| `the system-wide Docker daemon has containers` | Auf dem Server laufen schon Container. VereinOS braucht einen eigenen Server. |
| `user namespaces are off` | Beim Anbieter nachfragen; manche Container-VPS (OpenVZ, LXC) erlauben sie nicht. Dann einen KVM-Server nehmen. |
| `vos-docker` startet nicht | `sudo journalctl -u vos-docker`. Fehlt der Eintrag in `/etc/subuid`, `sudo dpkg-reconfigure vereinos`. |
| `vos-supervisor` startet nicht | Er braucht `vos-docker`: erst den reparieren, dann `sudo systemctl restart vos-supervisor`. |
| `vereinos: warning: the system-wide Docker daemon …` | Beim `apt-get install` ohne `install.sh` läuft noch der Docker-Daemon von `docker.io` als root. Ist `/var/lib/docker/containers` leer: `sudo systemctl disable --now docker.socket docker.service`. |
| `backups are off: no recipients …` im Journal | Es gibt noch keinen Backup-Schlüssel: `sudo vos-core backup keygen` (siehe [Backup](backup.md#einmalig-schlüssel-einrichten)). |
| `vos-supervisor-backup` fehlgeschlagen | `sudo journalctl -u vos-supervisor-backup`: Die letzte Zeile nennt `failed: <ids>`, die Zeilen davor den Grund je Modul. Läuft `vos-docker` nicht, scheitert der Lauf sofort. |
| Kein Einmal-Code | `sudo journalctl -u vos-core`. Gibt es schon ein Administrationskonto, gibt es keinen Code; sonst `sudo systemctl restart vos-core` für einen neuen. |
| `vos-core` startet nicht, Exit-Code 2 | Konfiguration falsch, die Meldung nennt Schlüssel und Wert (siehe [Konfiguration](konfiguration.md#fehlermeldungen-und-exit-codes)). |
| Browser meldet „zu viele Weiterleitungen“ | Ein Reverse-Proxy schreibt den `Host`-Header um: `Host` unverändert weitergeben (nginx: `proxy_set_header Host $host;`) oder den Proxy in `trusted_proxies` eintragen (siehe [Reverse-Proxy](konfiguration.md#reverse-proxy)). |
| Welche Version läuft? | `vos-core --version` (ebenso `vos-supervisor --version`, `vos --version`). |
| Zertifikat kommt nicht | Siehe [TLS, Fehlersuche](tls.md#fehlersuche); meist DNS oder die Firewall beim Anbieter. |

## Test- und Produktionsinstanz

Eine Testinstanz ist vorerst ein eigener Server mit eigener Domain (z. B. `test.verein.example`) und einer ganz normalen Installation wie oben. Mehrere Instanzen auf einem Server (`vos-core@test`) kommen später: Mit ACME braucht jeder Kern Port 80 und 443 für sich, und einen gemeinsamen Eingang oder eine SNI-Weiterleitung gibt es noch nicht. Die rote Markierung der Testinstanz und der Transport Test → Produktion gehören zu #19.

## Release bauen (Maintainer)

```sh
docker login codeberg.org                 # einmalig vorab, siehe Modul-Images
./scripts/release 2026.10.0
./scripts/release --no-publish 2026.10.0  # Probelauf: nichts wird veröffentlicht
```

Braucht nur Docker mit buildx (und Git). Das Skript

- verlangt eine Version `YYYY.M.N` und einen sauberen Git-Stand (`git status` leer), sonst bricht es ab. Gibt es schon das Tag `v<version>`, muss es auf den aktuellen Commit zeigen; das Tag selbst setzt der Maintainer, die Paketversion ist `<version>` ohne `v`;
- baut die **Modul-Images** aller Module, deren `module.json` ein `image` hat, für `linux/amd64` und `linux/arm64` (siehe [Modul-Images](#modul-images)), veröffentlicht sie unter `<image>:<Modulversion>` und schreibt die Digests der Multi-Arch-Indizes mit [`packaging/write-pins`](../packaging/write-pins) als `module-images.json` ins Paket. Fehlt einem dieser Module der Digest, entsteht kein Release;
- baut aus `git archive HEAD` (nie aus ignorierten Dateien des Checkouts) die Oberfläche in `node:22` (`pnpm install --frozen-lockfile && pnpm build`) und bricht ab, wenn danach `core/internal/webui/static/index.html` fehlt;
- baut `vos-core`, `vos` und `vos-supervisor` für amd64 und arm64 in `golang:1.27` mit `CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags "-s -w -buildid= -X …/internal/version.Version=<version>"`;
- schreibt mit [`packaging/notices`](../packaging/notices) `LICENSE-3RD-PARTY`: die Lizenztexte aller Go-Module der drei Programme (für amd64 und arm64, aus `go list -deps`), der Go-Standardbibliothek und der npm-Pakete der Oberfläche (`pnpm list --prod` für `@vereinos/app` und `@vereinos/topbar`), sortiert und ohne Zeitstempel. Fehlt einem Fremdteil die Lizenzdatei und steht es nicht begründet in `packaging/notices/exceptions.txt`, bricht der Bau ab;
- packt je Architektur ein `.deb` mit [`packaging/build-deb`](../packaging/build-deb) in `debian:13` (`dpkg-deb --root-owner-group`, kein weiteres Werkzeug in der Lieferkette) und prüft beide mit `lintian` (Fehler und Warnungen brechen ab; begründete Ausnahmen in [`packaging/lintian-overrides`](../packaging/lintian-overrides));
- prüft die Units mit [`packaging/check-units`](../packaging/check-units) in `debian:13`: `systemd-analyze verify` ohne jede Meldung für alle sieben Units, und `systemd-analyze security` bewertet beide Backup-Dienste mindestens so gut wie `vos-core.service`;
- schreibt mit [`packaging/sbom`](../packaging/sbom) je Programm eine SBOM im Format CycloneDX 1.6 (JSON): `vos-core.cdx.json` (Go-Module beider Architekturen aus `go version -m` und die npm-Pakete der eingebauten Oberfläche), `vos.cdx.json` und `vos-supervisor.cdx.json` (Go; `vos-supervisor` dazu das Debian-Paket `busybox-static` als `pkg:deb/debian/busybox-static` ohne Version, denn es gilt die auf dem Server installierte, siehe [Terminal](supervisor.md#terminal)). Jede Komponente hat eine purl (`pkg:golang/…`, `pkg:npm/…`), Go-Module ihren `h1:`-Hash als Eigenschaft `go:h1`, npm-Pakete SHA-512 aus `web/pnpm-lock.yaml` und die Lizenz aus ihrer `package.json`; dazu die Go-Standardbibliothek (`pkg:golang/stdlib@…`). Zeit ist `SOURCE_DATE_EPOCH`, es gibt keine zufällige Seriennummer;
- legt alles in `dist/<version>/` ab: `vereinos_<version>_{amd64,arm64}.deb`, `install.sh`, `LICENSE-3RD-PARTY`, die drei `*.cdx.json`, `module-images.json`, `SHA256SUMS` (über Pakete, `install.sh`, `LICENSE-3RD-PARTY`, `module-images.json`, SBOMs und `BUILDINFO`) und `BUILDINFO` (Commit, Versionen von Go, Node und pnpm, Digests der Bilder samt `Image-Buildkit`, `Module-Images: published` bzw. `unpublished` und je Modul `Image-Module-<id>: <image>:<Modulversion>@<digest>`, Prüfsummen von `web/pnpm-lock.yaml` und `go.sum`). Signiert wird danach getrennt (siehe [Signieren](#signieren)); `scripts/release` braucht keinen Schlüssel.

### Modul-Images

Der Supervisor installiert ein Katalog-Modul nur mit Pin (`image.json` im Paket, sonst `not_pinned`, siehe [Pin](supervisor-schnittstelle.md)). Deshalb baut `scripts/release` die Images selbst:

- je Modul mit `image` in `module.json`: `docker buildx build --platform linux/amd64,linux/arm64 -f modules/<id>/Dockerfile` aus `git archive HEAD`, mit `--build-arg VERSION=<Modulversion>` und `SOURCE_DATE_EPOCH`, ohne Provenance und SBOM-Attestierung (`--provenance=false --sbom=false`; die SBOM liegt im Image unter `/sbom.cdx.json`);
- mit einem eigenen buildx-Builder `vereinos-release` (Treiber `docker-container`), dessen BuildKit per Digest gepinnt ist (`BUILDKIT_IMAGE` im Skript). Das Skript legt ihn an, wenn er fehlt, und bricht ab, wenn ein vorhandener ein anderes BuildKit hat (dann `docker buildx rm vereinos-release`). Die Stufen `web` und `build` der Dockerfiles laufen mit `--platform=$BUILDPLATFORM` auf dem eigenen Rechner, Go übersetzt per `GOARCH=$TARGETARCH` für das Ziel: kein QEMU nötig;
- reproduzierbar: Exporter mit `oci-mediatypes=true,compression=gzip,force-compression=true,rewrite-timestamp=true`, alle Zeitstempel aus `SOURCE_DATE_EPOCH`, Go mit `-trimpath -buildid=`. Der lokale Bau läuft mit `--no-cache`, denn `rewrite-timestamp` setzt nur spätere Zeiten auf `SOURCE_DATE_EPOCH` zurück: Eine Schicht aus dem Cache eines Baus mit älterer Epoche behielte ihre früheren Zeiten und änderte den Digest. Zwei Läufe auf demselben Commit ergeben dieselben Digests;
- **eigene Epoche je Modul:** `SOURCE_DATE_EPOCH` eines Modul-Images ist nicht die Zeit von HEAD, sondern die des letzten Commits, der eine seiner **Bau-Eingaben** geändert hat (`git log -1 --format=%ct HEAD -- <pfade>`, höchstens die Zeit von HEAD). Die Bau-Eingaben stehen in `modules/<id>/Dockerfile.inputs`, ein Pfad je Zeile ab Wurzel des Repositorys: jede `COPY`-Quelle des Dockerfiles (also auch gemeinsame Teile wie `go.mod`, `sdk/vosauth`, `packaging/notices`, `web/ui/src`, `web/pnpm-lock.yaml`) und der Ordner des Moduls mit Dockerfile und `Dockerfile.dockerignore`; Zeilen mit `!<glob>` lassen weg, was `Dockerfile.dockerignore` aus dem Kontext hält (Tests, Testdaten). `packaging/epoch_test.go` prüft, dass jede `COPY`-Quelle abgedeckt ist, kein Eintrag überzählig ist und jedes `!` in `Dockerfile.dockerignore` steht. Ein Commit, der keine Bau-Eingabe eines Moduls ändert (etwa nur `docs/`, `core/` oder `factory/`), ändert dessen Digest nicht; das Release kann dann die schon veröffentlichte Modulversion wiederverwenden. Ändert ein Commit eine Bau-Eingabe, ändert sich der Digest, und die Modulversion muss steigen (siehe unten). `BUILDINFO` nennt die Epoche je Modul (`Source-Date-Epoch-Module-<id>`), Pakete, Programme und SBOMs behalten die von HEAD (`Source-Date-Epoch`). Ein flacher Clone (`--depth`) kennt die Geschichte nicht; das Skript bricht dort ab;
- veröffentlicht nach dem lokalen Bau: Gibt es `<image>:<Modulversion>` schon in der Registry (`docker buildx imagetools inspect`), muss der Digest gleich sein – dann kein neuer Push, der Pin bleibt. Bei anderem Digest bricht das Release **vor** dem Push ab: Ein veröffentlichter Tag wird nie verschoben, Vereine und Pakete sehen für eine Modulversion immer denselben Code. Dann die `version` in `modules/<id>/module.json` erhöhen – am besten schon im Commit, der die Bau-Eingabe ändert ([CONTRIBUTING.md](../CONTRIBUTING.md#modul-image-festlegen)). Nach dem Push vergleicht das Skript den Digest der Registry mit dem lokalen;
- **Anmeldung:** vorab `docker login codeberg.org` mit einem Codeberg-Token mit Schreibrecht auf Pakete, über `--password-stdin` (der Token landet im Credential-Store von Docker, nicht in der Shell-History). Das Skript liest, setzt oder zeigt nie Zugangsdaten; scheitert die Abfrage oder der Push an der Anmeldung, nennt es `docker login codeberg.org`;
- schreibt die Pins nach `dist/<version>/module-images.json` und in die Pakete (`/usr/share/vereinos/catalog/<id>/image.json`). Für die Pakete des Release gilt immer die frisch erzeugte Datei; den Checkout ändert das Skript nicht. Weicht sie von `packaging/module-images.json` ab, sagt das Skript am Ende, sie per Pull Request zu übernehmen ([CONTRIBUTING.md](../CONTRIBUTING.md#modul-image-festlegen)), damit `scripts/catalog-sign` und spätere Pakete dieselben Pins haben.

**`--no-publish`** baut dieselben Images (gleiche Exporter-Optionen, also gleicher Digest) als OCI-Archiv in den Arbeitsordner und pusht nichts, ohne Anmeldung. Das Ergebnis liegt in `dist/<version>-unpublished/`, `BUILDINFO` hat `Module-Images: unpublished`, und das Skript schließt mit „NOT published – do not sign, do not distribute“: Die Pakete pinnen Images, die niemand ziehen kann. `scripts/release-sign` signiert nur Ordner, deren `BUILDINFO` die Zeile `Module-Images: published` hat (auch über `VOS_RELEASE_DIR`).

**Abnahme (Maintainer):** nach `docker login codeberg.org` liefert `./scripts/release <v>` die Images; `docker buildx imagetools inspect codeberg.org/oerm/vereinos-imkerei:<Modulversion>` zeigt denselben Digest wie `dist/<v>/module-images.json` und Manifeste für `linux/amd64` und `linux/arm64`. Auf der Debian-VM installiert der Katalog dann Imkerei ohne `not_pinned`. Ein zweiter Lauf bricht nicht ab (gleicher Digest); ein geänderter Build bei gleicher Modulversion bricht vor dem Push ab.

**Lizenzhinweise.** Wer das Paket oder ein Modul-Image weitergibt, verbreitet auch fremden Code (Go-Module wie `modernc.org/sqlite` mit den Texten von SQLite und musl, npm-Pakete wie React). Deren Lizenzen (MIT, BSD, Apache-2.0, ISC) verlangen, dass ihr Text mitgeht. Das Paket legt `LICENSE-3RD-PARTY` deshalb nach `/usr/share/doc/vereinos/LICENSE-3RD-PARTY` (`copyright` verweist darauf), jedes Modul-Image hat `/LICENSE`, `/NOTICE` und `/LICENSE-3RD-PARTY` für sein Programm und seine Oberfläche. Ansehen etwa mit `docker create <image>` und `docker cp <container>:/LICENSE-3RD-PARTY .`.

**SBOM.** Der Cyber Resilience Act verlangt eine Stückliste (SBOM) je Produkt. Das Release legt sie je Programm als `*.cdx.json` bei, jedes Modul-Image trägt seine unter `/sbom.cdx.json` (Programm und Oberfläche, gebaut in der Go-Stufe des Dockerfiles wie `/LICENSE-3RD-PARTY`; Version und Zeit über `--build-arg VERSION=… --build-arg SOURCE_DATE_EPOCH=…`, ohne sie `dev` und 1970). Im Image ist sie über dessen Digest mit abgesichert und bleibt beim Image, wohin es auch kopiert wird; herausholen wie oben mit `docker cp <container>:/sbom.cdx.json .`. Einen Abhängigkeitsgraphen gibt es noch nicht: Das Programm hängt flach von allen Komponenten ab, weil `go version -m` keinen Graphen kennt. Wie der Generator arbeitet: [CONTRIBUTING.md](../CONTRIBUTING.md#lizenzhinweise-der-fremdteile).

Alle Zeitstempel kommen aus `SOURCE_DATE_EPOCH` = Zeit des Commits (bei Modul-Images die des letzten Commits auf ihre Bau-Eingaben, siehe oben), die Bilder sind per Digest im Skript gepinnt (wie alle Images in Skripten und Dockerfiles, ein Test in `packaging/digest_test.go` wacht darüber). Zwei Läufe auf demselben Commit ergeben byte-gleiche Pakete, eine byte-gleiche `LICENSE-3RD-PARTY`, byte-gleiche SBOMs und dieselben Modul-Image-Digests; prüfen mit einem zweiten Lauf und `diff` der beiden `SHA256SUMS`. Neue Bilder (etwa für ein Go-Update) trägt man bewusst mit neuem Digest im Skript ein ([CONTRIBUTING.md](../CONTRIBUTING.md#images-per-digest)).

Das Paket bringt `allowed_signers` als `/usr/share/vereinos/allowed_signers` mit; dagegen prüft der Supervisor den [signierten Modul-Katalog](supervisor-schnittstelle.md#signierter-katalog), den der Maintainer mit `scripts/catalog-sign` signiert ([CONTRIBUTING.md](../CONTRIBUTING.md#katalog-signieren)). Noch nicht enthalten: APT-Repository, Upload der Pakete auf Codeberg, signierte Modul-Images (cosign) samt Provenance-Attestierung und eine Prüfung des Pakets selbst gegen den installierten Schlüssel (das Paket-Update bleibt Handarbeit mit `ssh-keygen -Y verify` wie oben).

### Signieren

Nach `scripts/release` signiert der Maintainer `SHA256SUMS` auf seinem eigenen Rechner:

```sh
./scripts/release-sign 2026.11.0                         # Schlüssel ~/.ssh/vereinos-release
./scripts/release-sign 2026.11.0 ~/.ssh/vereinos-release.pub   # Schlüssel im ssh-agent
```

Das Skript braucht OpenSSH 8.1 oder neuer und

- prüft, dass `dist/<version>/SHA256SUMS` da ist (sonst Exit-Code 2) und der öffentliche Schlüssel (`<schlüssel>.pub` bzw. die `.pub` selbst) in [`packaging/allowed_signers`](../packaging/allowed_signers) steht. Fehlt er, bricht es mit seinem Fingerabdruck und der fertigen Zeile ab; die kommt per Pull Request ins Repository, gemergt **vor** dem Tag `v<version>`, denn Nutzer laden `allowed_signers` vom Tag;
- signiert mit `ssh-keygen -Y sign -n vereinos-release` (die Passphrase fragt `ssh-keygen` selbst, das Skript liest den privaten Schlüssel nie) und schreibt `dist/<version>/SHA256SUMS.sig`;
- prüft die neue Signatur sofort mit `ssh-keygen -Y verify` gegen `allowed_signers` und löscht sie, wenn das scheitert.

Den [Modul-Katalog](../CONTRIBUTING.md#katalog-signieren) signiert `scripts/catalog-sign` mit demselben Schlüssel. Es braucht zusätzlich Docker und einen vollständigen Klon, keinen Teilklon (Partial Clone): Ein präparierter Teilklon holt fehlende Objekte nach und startet dabei einen Befehl aus seiner Konfiguration. Deshalb bricht das Skript ab (Exit-Code 1), sobald `extensions.partialclone`, `remote.<name>.promisor` oder `remote.<name>.partialclonefilter` gesetzt ist, unabhängig von der Git-Version. Das zusätzlich gesetzte `GIT_NO_LAZY_FETCH` wertet Git erst seit den Sicherheits-Releases vom 14.05.2024 aus (ab 2.39.4, 2.40.2, 2.41.1, 2.42.2, 2.43.4, 2.44.1 bzw. 2.45.1 oder mit Rückportierung der Distribution). Nur signieren, wenn keine Fabrik-Jobs laufen.

Das Skript signiert nur, wenn `BUILDINFO` die Zeile `Module-Images: published` enthält. Einen Ordner aus `scripts/release --no-publish` (`Module-Images: unpublished`), einen ohne `BUILDINFO` oder ohne diese Zeile signiert es nicht (Exit-Code 1). `SHA256SUMS` ändert sich dabei nicht, die Reproduzierbarkeit bleibt. Hochgeladen werden alle Dateien aus `dist/<version>/` und `SHA256SUMS.sig`.

Der Release-Schlüssel ist ein eigener Ed25519-Schlüssel mit Passphrase, nur für Releases (`ssh-keygen -t ed25519 -f ~/.ssh/vereinos-release -C "VereinOS release signing"`); der private Teil verlässt den Rechner des Maintainers nie. Der Namensraum `vereinos-release` sorgt dafür, dass eine Git- oder Login-Signatur mit demselben Schlüssel nicht als Release-Signatur durchgeht, und `allowed_signers` erlaubt den Schlüssel nur für diesen Namensraum und `vereinos-catalog` (den [signierten Modul-Katalog](supervisor-schnittstelle.md#signierter-katalog)). Aktueller Schlüssel: `SHA256:Y5a25cbBI8cWEgqUt4rG6qW1/uMIYf9FIVVLKOgzcxE`. Ein Schlüsselwechsel geht in zwei Releases, jeweils als Pull Request auf `allowed_signers` mit Hinweis in den Release-Notizen und in `SECURITY.md`: erst die neue Zeile dazu (dieses Release noch mit dem alten Schlüssel signiert), dann die alte Zeile raus. Denn das [automatische Kern-Update](#automatisch-mit-rückweg) prüft gegen das `allowed_signers` des installierten Pakets: Ein Release mit einem Schlüssel, der dort noch fehlt, lehnt es ab (`signature_invalid`). Ist ein Schlüssel kompromittiert, steht er in [`SECURITY.md`](../SECURITY.md#schlüsselwechsel-und-widerruf) als widerrufen, und die unterstützten Releases werden neu signiert, denn die `allowed_signers` alter Tags erlauben ihn weiter.

## Abnahme

**Container (2026-10-26, Job debian-paket-ad94):** In `debian:13` mit systemd als PID 1 (privilegierter Container, Docker als Speichertreiber nur `vfs`, weil verschachtelt):

- `scripts/release 2026.10.0` zweimal: gleiche `SHA256SUMS`; `lintian` ohne Fehler und Warnungen; `systemd-analyze verify` ohne Meldung für alle drei Units.
- `apt-get install ./vereinos_2026.10.0_amd64.deb`: beide Benutzer ohne Zusatzgruppen, `vereinos-supervisor:100000:65536` in `/etc/subuid` und `/etc/subgid`, Ordner mit den Rechten wie oben, `core.json` nur mit `supervisor_socket`, `vos version` zeigt `2026.10.0`.
- Socket `0660 vereinos-supervisor:vereinos` (auch mit `vos-supervisor serve` von Hand als `vereinos-supervisor` gestartet); `curl --unix-socket … http://supervisor/v1/modules` gelingt als `vereinos`, nicht als `nobody`. `vereinos` kommt nicht in `/run/vereinos-docker`, `vereinos-supervisor` nicht in `/var/lib/vereinos`.
- `vos-core` schreibt den Einmal-Code ins Journal, `GET /` liefert die gebaute Oberfläche.
- `docker info` zeigt `rootless` und den Cgroup-Treiber `systemd`. `vos-supervisor install` eines Testmoduls (busybox, 64 MB, 0,5 CPU): `memory.max` 67108864 und `cpu.max` `50000 100000` im Container; `vos-supervisor serve` liefert Verbrauch und Grenzen. Nach einem Neustart des Containers (systemd bootet neu) laufen alle drei Dienste und das Modul wieder.
- Zweites `apt-get install`, `--reinstall` und `dpkg-reconfigure vereinos` lassen eine geänderte `core.json` unverändert; ein Update auf 2026.10.1 startet `vos-core` und `vos-supervisor` neu, `vos-docker` und das Modul laufen weiter.
- `apt-get purge vereinos` lässt Ordner, `core.json` und Benutzer stehen und nennt sie.
- `install.sh` endet mit Exit-Code 2 und ohne Änderung auf Debian 12, bei falscher oder fehlender `SHA256SUMS`, bei belegtem Port 80 und bei einer Domain mit `https://`; mit `--domain test.verein.example` stehen danach `public_url` und `"tls": "acme"` in `core.json`, ein zweiter Lauf ändert nichts.

**Container (2026-10-26, Job backup-timer-paket-e715):** derselbe Aufbau (`debian:13`, systemd als PID 1, privilegiert; `/usr/sbin/policy-rc.d` des Docker-Images entfernt, weil es jeden Dienststart verbietet):

- `scripts/release 2026.10.1`: `lintian` ohne Fehler und Warnungen, `packaging/check-units`: `systemd-analyze verify` ohne Meldung für alle sieben Units, `security` 0,2 für beide Backup-Dienste; `dpkg-deb -c` zeigt beide `.service` und beide `.timer`.
- Nach `apt-get install` (mit laufendem `docker.service`, ohne `install.sh`): Hinweis `vereinos: warning: the system-wide Docker daemon …` auf stderr (auch `postinst configure` direkt aufgerufen), `docker.service` läuft weiter; mit `VOS_INSTALL_SH=1` kein Hinweis. `systemctl list-timers 'vos-*'` zeigt beide Timer (Kern 3:43, Module 3:46 durch den festen Versatz).
- `systemctl start vos-core-backup` ohne Empfängerdatei: Exit-Code 0, `Result=exec-condition`, Zustand „skipped“ (nicht `failed`), im Journal `backups are off: … sudo vos-core backup keygen (docs/backup.md)`; ebenso `vos-supervisor-backup`. Nach `vos-core backup keygen` legt derselbe Befehl `vereinos-core-<zeit>.tar.age` (0600 `vereinos`) in `/var/backups/vereinos/core` an, `verify --identity` meldet es intakt.
- `vos-supervisor-backup` mit drei Testmodulen (busybox mit `sleep`, je PostgreSQL 18): `kasse` gesichert (verify intakt), `archiv` nach `vos-supervisor stop` übersprungen („db not running …“), `chor` (`sqlite`) übersprungen („not supported yet“), Schluss `backed up 1, skipped 2, failed: none`, `backup-tmp/` leer. Ohne laufenden `vos-docker`: Start scheitert sofort („Dependency failed“), Docker wird nicht gestartet.
- Drop-in `Environment=VOS_BACKUP_KEEP_DAYS=0` → Exit-Code 2 mit `--keep-days must be between …` (die Variable kommt an), `=30` → Erfolg. Empfängerdatei 0666 → `failed` mit Exit-Code 2.
- `systemctl disable --now vos-core-backup.timer`, dann Update auf 2026.10.2: der Timer bleibt `disabled`/`inactive`, der andere läuft. `apt-get remove` stoppt beide Timer und alle Dienste; erneutes `install` hebt die Masken auf und startet die Timer; `purge` hinterlässt weder Verknüpfungen in `/etc/systemd/system` noch Zeitstempel.
- `install.sh` mit kaputtem `.deb` und falscher Summe: „checksum of … does not match SHA256SUMS“, Exit-Code 2. Mit dem echten Paket: kein Docker-Hinweis von `postinst`, am Ende der Schritt `sudo vos-core backup keygen`, beide Timer aktiv.

**VM, lokal (2026-10-26, Maintainer):** KVM/libvirt unter Cockpit, Debian 13 aus dem Cloud-Image `debian-13-genericcloud-amd64` (Kernel 6.12.113+deb13-cloud-amd64), 2 vCPU, 4 GB, 20 GB, NAT ohne öffentliche Adresse, Paket `amd64` 2026.10.0 bzw. 2026.10.1:

- Vorab: `cgroup2fs`, `max_user_namespaces` 15589, Zeit synchronisiert, 80/443 frei.
- `install.sh --deb … --yes` (ohne Domain): Exit-Code 0, Einmal-Code im Journal. Ohne `--yes` Exit-Code 2 „docker.service will be switched off“, nichts geändert.
- `vereinos`, `vos-supervisor`, `vos-docker` aktiv; `docker info`: `name=rootless`, `overlay2`, `systemd`. Beide Benutzer ohne Zusatzgruppen; `systemd-analyze security`: `vos-core` 1.5 OK, `vos-supervisor` 1.1 OK.
- Einrichtung im Browser über SSH-Tunnel (`public_url` `http://localhost:8301`): Einmal-Code (nach Ablauf neuer Code per `systemctl restart vos-core`), Admin mit Passkey und TOTP, Anmeldung. `/verwaltung/module` ohne Banner „Supervisor aus“; Imkerei installieren endet wie erwartet mit `pull_failed` („manifest unknown“, Image gibt es noch nicht).
- Backup: `keygen`, `create` (0600 `vereinos`), `verify` mit und ohne Identität intakt; `restore --replace` bei gestopptem Kern, danach `audit verify` intakt und Anmeldung wie vorher.
- `reboot`: alle drei Dienste laufen wieder. Update auf 2026.10.1 mit `apt-get install`: `vos-docker` läuft weiter (gleiche PID), Daten und Prüfprotokoll intakt, Anmeldung gelingt.
- `apt-get purge vereinos`: Ordner, `core.json` und Benutzer bleiben und werden genannt; erneutes `install` startet mit den alten Daten.

**Container (2026-11-13, Job kern-update-rollback-f9af):** derselbe Aufbau (`debian:13`, systemd als PID 1, privilegiert, `policy-rc.d` entfernt). `scripts/release 2026.11.90`: `lintian` ohne Fehler und Warnungen, `packaging/check-units`: `systemd-analyze verify` ohne Meldung für alle neun Units, `security` 0,2 für beide Backup-Dienste und 6,3 für `vos-core-upgrade.service` mit vollständiger Sandbox. Für den Rückweg vier Test-Pakete mit `packaging/build-deb` aus derselben Quelle, mit einem Test-`allowed_signers` (eigener Wegwerf-Schlüssel, Namensraum `vereinos-release`), jedes `SHA256SUMS` damit signiert: 2026.11.80 und 2026.11.81 regulär, 2026.11.82 mit einem `vos-core`, das mit Exit-Code 1 endet, 2026.11.83 mit einem, das nie `started.json` schreibt. Die Dateien legte ein Skript als `vereinos` nach `/var/lib/vereinos/core-update/<version>/` und schrieb `request.json` wie der Kern (den Weg über die API prüfen die Tests mit `httptest`):

- 2026.11.80 → 2026.11.81 mit Schlüssel für Backups: `vos-core-upgrade.path` startet den Dienst, `preinst` sichert den Kern (neue Datei in `/var/backups/vereinos/core`), `updated` nach 33 s, `vos-core version` 2026.11.81, Kopie, `work/<id>` und `inflight` weg.
- 2026.11.81 → 2026.11.82: Unit `failed` nach drei Neustarts, `rolled_back`/`core_failed`; das alte Paket mit `--allow-downgrades` und `VOS_UPGRADE_WITHOUT_BACKUP=1` (Warnung von `preinst`), `restore-snapshot`, 2026.11.81 läuft wieder, `before-rollback-<zeit>/` mit der Datenbank der neueren Version (darin der `backup.create` des Vorher-Backups, der in der wieder eingesetzten fehlt), `vos-core audit verify` intakt.
- 2026.11.81 → 2026.11.83, Neustart des Containers während der Gesundheitsprüfung: Nach dem Boot startet die Path-Unit den Dienst wegen `inflight`, `rolled_back`/`interrupted` (Schritt `health`), 2026.11.81 läuft wieder.
- Der Kern übernimmt jedes Ergebnis einmal („core update ended“); Protokolle und `result.json` sind `0640 root:vereinos`, das Protokoll enthält nur Programme, Exit-Codes und die Ausgabe von `apt`/`dpkg`.

Nach den Änderungen aus dem Review (Platzprüfung vor dem Kopieren, Abbruch ohne `inflight`, Aufräumen der Kopie) dieselben drei Fälle erneut (2026-11-13): `updated`, `rolled_back`/`core_failed` und `rolled_back`/`interrupted` wie oben. Zusätzlich: ein (nicht leerer) Ordner `request.json` endet in einem Lauf mit `refused`/`bad_request`, der Ordner ist weg, `vos-core-upgrade.path` bleibt aktiv; eine liegen gebliebene `update-snapshot/` ohne Auftrag und ohne `inflight` löscht ein Lauf von `vos-upgrade`.

Dabei gefunden und behoben: `apt-get install --no-download` bricht mit einem lokalen Paket ab („Pathname to install is not absolute“), darum ohne diese Option (der Dienst hat kein Netz); der Start des alten Kerns nach einem `failed` brauchte `systemctl reset-failed`; systemd gibt das `StateDirectory` bei jedem Start root:root, `vos-upgrade` gibt die Gruppe `vereinos` zurück. Das Protokoll eines unterbrochenen Updates beginnt nach dem Neustart neu (es wird erst am Ende geschrieben).

**Noch offen:** Zertifikat von Let's Encrypt mit echter Domain (VPS), ein lauffähiges Modul mit Speicher- und CPU-Grenzen und der Rückweg zum Kern (Schritt 8 der [Anleitung](abnahme-debian-vm.md)) – sobald ein Modul-Image im Katalog ist.
