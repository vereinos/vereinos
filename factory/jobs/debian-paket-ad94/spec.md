# Installation: Debian-Paket, Release-Build und Installationsskript für Debian 13 (#22, Teil 1)

## Ziel
Wer heute VereinOS auf einem VPS betreiben will, muss Programme bauen, Benutzer, Ordner, systemd-Units und rootless Docker selbst einrichten – für Laien unmöglich. Danach gibt es ein reproduzierbar gebautes Paket `vereinos` (amd64, arm64) und ein Skript, das auf einem frischen Debian 13 alles prüft, installiert und am Ende Adresse, DNS-Einträge und Einmal-Code für `/einrichten` nennt. Ablauf: VPS bestellen → Skript → DNS → Browser.

## Umfang
- **Release-Build `scripts/release <YYYY.M.N>`** (POSIX sh, nur Docker nötig): verlangt sauberen Git-Stand und Version nach CLAUDE.md. Baut die Oberfläche in `node:22`-Container (`pnpm install --frozen-lockfile && pnpm build`). Bricht ab, wenn `core/internal/webui/static/index.html` fehlt. Danach `go build` der drei Programme je Architektur in `golang:1.27` mit `CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags "-s -w -buildid= -X …/internal/version.Version=<v>"`, dann `.deb` je Architektur. `SOURCE_DATE_EPOCH` = Commit-Zeit. Containerbilder per Digest im Skript gepinnt. Ausgabe `dist/<v>/`: `vereinos_<v>_{amd64,arm64}.deb`, `install.sh`, `SHA256SUMS`, `BUILDINFO` (Commit, Go-, Node-, pnpm-Version, Bild-Digests, Hash der Lockfile; Vorarbeit für #30). Git-Tag `v<v>` setzt der Maintainer; die Paketversion ist `<v>` ohne `v`.
- **Werkzeug: `dpkg-deb --build --root-owner-group` im Container `debian:13`** mit eigenem Skript `packaging/build-deb`. Begründung: dpkg gehört zu jedem Debian. Damit kommt kein zusätzliches Build-Werkzeug in die Lieferkette (nfpm wäre ein weiteres Go-Programm mit vielen Abhängigkeiten, debhelper bräuchte einen vollen Quellpaket-Bau). `lintian` läuft im selben Container nur als Prüfung. Im Produkt kommt keine Go-Abhängigkeit dazu, Go-Code wird nicht geändert.
- **Paket `vereinos`** (Ordner `packaging/`, Inhalt):
  - `/usr/bin/{vos-core,vos,vos-supervisor}`
  - Katalog `/usr/share/vereinos/catalog/<id>/module.json`: Kopie von `modules/*/module.json`, root, Ordner 0755, Dateien 0644. Der Pfad steht an genau einer Stelle in `build-deb`.
  - Hilfe ist in `vos-core` eingebaut und braucht keinen eigenen Pfad.
  - `/usr/share/doc/vereinos/{copyright,changelog.gz}` (EUPL-1.2)
  - `/usr/lib/systemd/system/{vos-core,vos-supervisor,vos-docker}.service`, `/usr/lib/sysusers.d/vereinos.conf`, `/usr/lib/tmpfiles.d/vereinos.conf`
  - `Depends: systemd, init-system-helpers, ca-certificates, docker.io (>= 26.1), docker-cli, docker-compose (>= 2.26), rootlesskit, uidmap, slirp4netns`
  - Docker kommt aus Debian, nicht aus dem Docker-Repository: Sicherheitsupdates über Debian, kein fremder APT-Schlüssel, und die Versionen reichen.
- **Benutzer (sysusers):** `vereinos:vereinos`, Home `/var/lib/vereinos`. `vereinos-supervisor:vereinos-supervisor`, Home `/var/lib/vereinos-supervisor`. Beide ohne Login-Shell und in keiner Zusatzgruppe, auch nicht in `docker` (siehe Offene Fragen).
- **tmpfiles:** `d /run/vereinos-supervisor 2750 vereinos-supervisor vereinos`. Durch das setgid-Bit bekommt der Socket schon beim Anlegen die Gruppe `vereinos`. Linux erlaubt dem Besitzer ein `chown` auf die Gruppe, die die Datei schon hat. Damit gelingt `--socket-group vereinos`, ohne dass der Supervisor Mitglied von `vereinos` ist. Außerdem die Sicherungsordner für supervisor-backup-edc6 (ohne Altersgrenze, also nie aufgeräumt; die Backup-Befehle legen den Elternordner nicht an): `d /var/backups/vereinos 0755 root root`, `d /var/backups/vereinos/core 0700 vereinos vereinos`, `d /var/backups/vereinos/modules 0700 vereinos-supervisor vereinos-supervisor`.
- **`vos-core.service`:** `Type=exec`, `User=/Group=vereinos`, `ExecStart=/usr/bin/vos-core`, `StateDirectory=vereinos` (0700), `Restart=on-failure`, `RestartPreventExitStatus=2`, `Alias=vereinos.service`. Den Namen `vereinos` nennen Oberfläche, Hilfe und CLI-Hinweise schon (`systemctl restart vereinos`).
  - Härtung: `NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`, `PrivateDevices`, `ProtectKernel*`, `ProtectControlGroups`, `ProtectClock`, `ProtectHostname`, `RestrictNamespaces`, `RestrictSUIDSGID`, `LockPersonality`, `MemoryDenyWriteExecute`, `SystemCallArchitectures=native`, `SystemCallFilter=@system-service`, `UMask=0077`. `ReadWritePaths=/var/backups/vereinos/core`, sonst sperrt `ProtectSystem=strict` Sicherungen, die der laufende Dienst schreibt. Die Sperre `<data_dir>/core.lock` liegt im `StateDirectory` und braucht nichts weiter.
  - `RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK`: Netlink braucht der Schritt „Domain“, um die eigenen Adressen zu lesen.
  - `AmbientCapabilities=` und `CapabilityBoundingSet=CAP_NET_BIND_SERVICE` gelten immer, nicht nur bei ACME. Sonst müsste ein Drop-in mit `tls` in `core.json` Schritt halten. Das Recht erlaubt nur, Ports unter 1024 zu öffnen.
- **`vos-supervisor.service`:** `User=/Group=vereinos-supervisor`, `Requires=`/`After=vos-docker.service`, `ExecStart=/usr/bin/vos-supervisor serve --socket /run/vereinos-supervisor/supervisor.sock --socket-group vereinos`.
  - Umgebung: `DOCKER_HOST=unix:///run/vereinos-docker/docker.sock`. `HOME` und `DOCKER_CONFIG` zeigen auf `CacheDirectory=vereinos-supervisor`, nicht in den Zustandsordner.
  - `StateDirectory=vereinos-supervisor` (0700), `ReadWritePaths=/var/backups/vereinos/modules`, leeres `CapabilityBoundingSet`, `RestrictAddressFamilies=AF_UNIX` und dieselbe Härtung wie oben, soweit `docker compose` sie verträgt.
- **`vos-docker.service`:** rootless `dockerd` als Systemdienst, ohne Linger und ohne User-Manager.
  - `User=vereinos-supervisor`, `ExecStart=/usr/share/docker.io/contrib/dockerd-rootless.sh --data-root /var/lib/vereinos-docker`
  - `Type=notify`, `NotifyAccess=all`, `Delegate=cpu cpuset io memory pids`: Die Grenzen der Module brauchen `cpu` und `memory`.
  - `RuntimeDirectory=vereinos-docker` (0700, als `XDG_RUNTIME_DIR`), `StateDirectory=vereinos-docker` (0700)
  - Ohne `NoNewPrivileges`, weil `newuidmap` setuid ist. Begründung steht als Kommentar in der Unit.
- **Maintainer-Skripte** (`set -e`, idempotent, mit `deb-systemd-helper`/`deb-systemd-invoke`, damit `policy-rc.d` gilt):
  - `postinst configure`: führt `systemd-sysusers` und `systemd-tmpfiles --create` aus. Hat `vereinos-supervisor` noch keinen Eintrag in `/etc/subuid` und `/etc/subgid`, trägt es einen freien Bereich von 65536 IDs hinter dem höchsten vorhandenen ein. Fehlt `/etc/vereinos/core.json`, setzt es nur `vos-core config set supervisor_socket /run/vereinos-supervisor/supervisor.sock`. `public_url` und `tls` setzt es nicht, denn ACME ohne Domain würde den Start mit Exit 2 verhindern. Dann `daemon-reload`, alle drei Units aktivieren und starten. Am Ende ein Hinweis mit den nächsten Schritten (Domain setzen, `journalctl -u vos-core` für den Einmal-Code).
  - Beim Update: `try-restart` statt `start`.
  - `prerm remove`: stoppt und deaktiviert die Units.
  - `postrm purge`: löscht keine Daten unter `/var/lib/vereinos*`, unter `/var/backups/vereinos`, keine Benutzer, keine `core.json` und keine `backup-recipients.txt`. Die Datei `/etc/vereinos/backup-recipients.txt` legt die Administration an, nie das Paket. Es nennt die verbliebenen Ordner und wie man sie nach einem Backup von Hand löscht.
- **`packaging/install.sh`** (POSIX sh). Empfohlen wird kein `curl … | sh`: In der Anleitung werden Skript, `.deb` und `SHA256SUMS` geladen und mit `sha256sum -c` geprüft, das Skript prüft die Datei noch einmal. Das Skript ändert nichts, bevor alle Prüfungen bestanden sind. Ein zweiter Lauf überschreibt nichts.
  - Prüfungen: root, `/etc/os-release` = Debian 13, amd64/arm64, systemd als PID 1, cgroup v2, unprivilegierte User-Namespaces, Ports 80/443 frei (`ss`). Warnungen bei weniger als 2 GB RAM und bei nicht synchronisierter Uhr.
  - Aufruf: `install.sh --deb <datei> [--domain verein.example] [--yes]`.
  - Ablauf: `apt-get install ./<deb>`. Hat der systemweite Docker-Daemon von `docker.io` keine Container, schaltet das Skript ihn nach Rückfrage ab (`--yes` überspringt sie); sonst bricht es mit Hinweis ab. Mit Domain setzt es per `vos-core config set` `public_url=https://<domain>` und `tls=acme` und startet `vos-core` neu.
  - Ausgabe: die zwei DNS-Einträge mit öffentlichen Adressen der eigenen Schnittstellen, die URL `/einrichten` und den Einmal-Code aus dem Journal (wartet höchstens 30 s). Der Code steht nur auf dem Terminal.
- **Test- und Produktionsinstanz:** vorerst auf getrennten Hosts, jede ist eine normale Installation mit eigener Domain (z. B. `test.verein.example`). Mehrere Instanzen auf einem Host (`vos-core@test`) kommen später. Grund: Mit ACME braucht jeder Kern 80/443 für sich, und einen gemeinsamen Listener oder SNI-Weiterleitung gibt es nicht. Die rote Markierung und der Transport gehören zu #19.
- **Doku:**
  - Neu: `docs/installation.md` mit Laien-Ablauf, Prüfsumme, Update, Entfernen und purge, Fehlersuche, Test/Produktion und Release-Build.
  - `docs/tls.md` und `docs/konfiguration.md` anpassen: Das Paket setzt ACME erst, wenn eine Domain angegeben ist. Die fertige Unit wird verlinkt.
  - `docs/supervisor.md`: Abschnitt zu rootless Docker im Paket.
  - `CLAUDE.md`: Befehl `./scripts/release` ergänzen.

## Nicht im Umfang
Signatur und SBOM (#30), APT-Repository, Upload auf Codeberg und Konfigurator-Website. Ebenso: Backup-Timer und Backup vor dem Update (Folgejob), Upstream bzw. Erreichbarkeit der Module vom Kern aus (Ausbau des Supervisors), mehrere Instanzen auf einem Host, Firewall-Einrichtung und Änderungen an Go-Code oder Migrationen.

## Akzeptanzkriterien
1. `scripts/release 2026.10.0` erzeugt beide `.deb`, `SHA256SUMS` und `BUILDINFO`. Ein zweiter Lauf auf demselben Commit ergibt byte-gleiche `.deb` (gleiche Prüfsummen).
2. Ohne gebaute Oberfläche oder mit unsauberem Git-Stand bricht `scripts/release` mit klarer Meldung ab (Exit ≠ 0). `vos version` aus dem Paket gibt `2026.10.0` aus.
3. `lintian` meldet für das Paket keine Fehler (Warnungen sind begründet in `packaging/lintian-overrides`). `dpkg-deb -c` zeigt genau die Dateien aus „Umfang“ mit root-Besitz, die Programme mit 0755.
4. `systemd-analyze verify` meldet für alle drei Units keine Fehler. `systemd-analyze security --offline=true` bewertet `vos-core.service` mit „OK“ oder besser (Wert ≤ 3,0); der Wert steht in `docs/installation.md`.
5. In einem Container `debian:13` (mit systemd als PID 1, falls der Runner das erlaubt) gelingt `apt-get install ./vereinos_*_amd64.deb`. Danach gibt es beide Benutzer ohne Zusatzgruppen, `/etc/subuid` hat einen Eintrag für `vereinos-supervisor`, `/run/vereinos-supervisor` hat 2750 mit `vereinos-supervisor:vereinos`, `/var/backups/vereinos/{core,modules}` haben 0700 mit dem jeweiligen Besitzer, und `core.json` enthält nur `supervisor_socket`.
6. Im selben Container: `vos-supervisor serve` mit der Befehlszeile der Unit, gestartet als `vereinos-supervisor` ohne Gruppe `vereinos`, legt den Socket mit 0660 und Gruppe `vereinos` an. `vos-core` als `vereinos` erreicht ihn (`curl --unix-socket … /v1/modules` als `vereinos`).
7. `vos-core` startet als `vereinos` mit der installierten Konfiguration, schreibt den Einmal-Code ins Journal bzw. auf stderr, und `GET /` liefert die gebaute Oberfläche, nicht „User interface not built“.
8. Ein zweiter Lauf von `apt-get install` und `dpkg-reconfigure vereinos` ändert eine geänderte `core.json` nicht. Ein Update auf eine höhere Version startet die laufenden Dienste neu.
9. `apt-get purge vereinos` lässt `/var/lib/vereinos`, `/var/lib/vereinos-supervisor`, `/var/lib/vereinos-docker`, `/var/backups/vereinos`, `core.json` und die Benutzer stehen und nennt sie in der Ausgabe.
10. `install.sh` bricht auf Debian 12, mit falscher Prüfsumme und bei belegtem Port 80 vor jeder Änderung ab (Exit 2 mit Meldung). Mit `--domain` stehen danach `public_url` und `tls=acme` in `core.json`.
11. Von Hand auf einem Debian-13-VM vor dem ersten Release, Protokoll in `docs/installation.md`: Ablauf `install.sh --domain` → `vos-docker` läuft rootless (`docker info` zeigt `rootless`) → `vos-supervisor install` eines Test-Moduls funktioniert mit gesetzten Speicher- und CPU-Grenzen.
12. `./scripts/check` ist grün. `shellcheck` läuft über alle neuen Skripte (im Container) und ist in `scripts/check` eingebunden, wenn das ohne lokale Installation geht.

## Sicherheit & Datenschutz
- Kein Dienst läuft als root. Der Kern hat nur `CAP_NET_BIND_SERVICE`, der Supervisor keine Capabilities. Docker läuft rootless, und `/run/docker.sock` des systemweiten Daemons nutzt niemand.
- Der Supervisor kann die Kerndaten nicht öffnen: `/var/lib/vereinos` hat 0700, der Supervisor ist nicht in der Gruppe `vereinos`. Der Kern kommt nicht an Docker (`/run/vereinos-docker` hat 0700).
- `core.json`: root, 0644, Ordner 0755, wie `vos-core config` es verlangt. Die Maintainer-Skripte erraten keine Werte.
- Der Einmal-Code steht nur im Journal (60 Minuten gültig, wie bisher) und auf dem Terminal von `install.sh`, in keiner Datei. Das Skript schreibt kein eigenes Log.
- Daten löscht nie das Paket, sondern nur die Administration von Hand. Löschfristen der Kerndaten ändern sich nicht.
- Die Prüfsumme schützt vor Übertragungsfehlern, ohne Signatur (#30) aber nicht vor einem manipulierten Server. Das steht ausdrücklich in `docs/installation.md`.

## Vorbild
- Stockkarte `ops/server/install.sh`: Prüfungen vorab, idempotent, vorhandene Dateien nie überschreiben. Von dort kommen auch die Tags `vYYYY.M.N` mit Release-Notizen.
- YunoHost: purge nur mit ausdrücklicher Löschung der Daten.
- Debian-Pakete mit sysusers und tmpfiles (z. B. `systemd-resolved`).

## Später
- APT-Repository mit signiertem `InRelease`, Signatur und SBOM (#30)
- Backup-Timer und Backup vor dem Update
- Konfigurator-Daten als `--config` für `install.sh`
- Test und Produktion auf einem Host (`vos-core@.service` mit gemeinsamem 80/443-Eingang)
- Firewall-Hinweise je Anbieter
- debconf-Abfrage der Domain

## Offene Fragen
1. **Docker-Gruppe oder rootless?** Laut den gemeinsamen Festlegungen soll `vereinos-supervisor` Mitglied der Gruppe `docker` sein. Das gibt Root-Rechte am Host, und `vos-supervisor install` bricht beim systemweiten (rootful) Daemon ohne `--allow-rootful` ab, das laut `docs/supervisor.md` nur für die Entwicklung gedacht ist. **Vorschlag:** rootless über `vos-docker.service` wie oben, keine Gruppe `docker`.
2. **Namen:** Das Backlog nennt `apt install vos`, `architektur.md` dagegen `apt install vereinos`. **Vorschlag:** Paket `vereinos`, passend zu Pfaden und Benutzern. Die Units heißen wie festgelegt `vos-core`/`vos-supervisor`, mit `Alias=vereinos.service`, damit alle vorhandenen Texte stimmen.

## Entscheidungen des Maintainers (2026-10-26)

1. Docker läuft **rootless** über `vos-docker.service` unter `vereinos-supervisor`; der Supervisor ist **nicht** in der Gruppe `docker` (Vorschlag angenommen, ersetzt die gemeinsame Festlegung „Mitglied der Gruppe docker“).
2. Paketname **`vereinos`** (`apt install vereinos`); Units `vos-core` und `vos-supervisor`, `vos-core.service` mit `Alias=vereinos.service` (Vorschlag angenommen). Backlog-Text „apt install vos“ entsprechend anpassen ist Sache des Orchestrators.
