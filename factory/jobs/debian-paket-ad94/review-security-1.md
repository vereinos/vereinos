# Security-Review Runde 1
## Befunde
1. [niedrig] packaging/maintscripts/postinst:67 – Wer das Paket ohne `install.sh` installiert (`apt-get install ./vereinos_*.deb`, später aus dem APT-Repository), bekommt über `docker.io` den systemweiten Docker-Daemon. Er läuft dann als root mit `/run/docker.sock` und bleibt eingeschaltet. Das widerspricht „Kein Dienst läuft als root“ in `docs/installation.md`. Ausnutzbar ist es derzeit nicht, weil niemand in der Gruppe `docker` ist, aber es bleibt unnötige Angriffsfläche als root. → In `postinst configure` prüfen, ob `docker.service` oder `docker.socket` aktiv bzw. eingeschaltet ist. Falls ja, in den Hinweis „Next steps“ `sudo systemctl disable --now docker.socket docker.service` aufnehmen (das Paket selbst schaltet fremde Dienste nicht ab). Denselben Satz in `docs/installation.md` unter „Was das Paket einrichtet“ ergänzen.
2. [niedrig] packaging/install.sh:69-72 – `dpkg-deb --field` liest das heruntergeladene Paket als root, bevor die Prüfsumme in Zeile 76-82 geprüft ist. Ein kaputter Download wird also erst geparst und meldet dann „is not the package vereinos“ statt „checksum … does not match“. → Den Block mit `SHA256SUMS` (Zeilen 76-82) direkt hinter `[ -f "$deb" ]` und das Absolut-Machen des Pfads ziehen, `dpkg-deb --field` erst danach.

## Ohne Befund geprüft
- **vos-core.service:** läuft als `vereinos` mit `NoNewPrivileges`. Bounding-Set und Ambient-Set enthalten nur `CAP_NET_BIND_SERVICE`. Dazu `ProtectSystem=strict`, `ProtectHome` (versteckt auch `/run/user`), `PrivateTmp/Devices`, `ProtectKernel*`, `ProtectProc=invisible`, `RestrictNamespaces`, `RestrictSUIDSGID`, `MemoryDenyWriteExecute`, `@system-service` ohne `@privileged @resources`, Netlink begründet, `UMask=0077`. Schreiben darf der Dienst nur in `StateDirectory` (0700) und mit `-` in `/var/backups/vereinos/core`. `systemd-analyze security --offline=true` in `debian:13` selbst nachgemessen: 1,5 OK, wie in der Doku. `CAP_NET_BIND_SERVICE` gilt immer. Das ist vertretbar, weil das Recht nur das Öffnen von Ports unter 1024 erlaubt, und so ist es in der Spec festgelegt.
- **vos-supervisor.service:** keine Capabilities, nur `AF_UNIX`, dieselbe Härtung. `@chown` ist nur für `--socket-group` wieder erlaubt. Schreibrechte nur auf `/run/vereinos-supervisor` und die Modul-Sicherungen. `HOME/DOCKER_CONFIG` zeigen auf `CacheDirectory`. Nachgemessen: 1,1 OK. Wegen `ProtectHome=yes` erreicht der Dienst den Sitzungsbus in `/run/user/<uid>` nicht und kann über `systemd-run --user` nicht aus seiner Sandbox.
- **vos-docker.service und Abweichung 1 (User-Manager statt `Delegate=`):** sicherheitlich vertretbar.
  - Nur `ExecStartPre=+` läuft als root, mit fester Befehlszeile (`id -u vereinos-supervisor`, keine Eingaben von außen).
  - `dockerd` läuft rootless als `vereinos-supervisor`, ohne Linger. Der Bus des User-Managers liegt in `/run/user/<uid>` (0700). Weder `vereinos` noch Module erreichen ihn.
  - Der User-Manager gibt `vereinos-supervisor` kein Recht, das der Docker-Socket nicht ohnehin gibt.
  - Der Wert 9,2 und das fehlende `NoNewPrivileges` sind begründet (`newuidmap`/`newgidmap` sind setuid). Der Dienst hat damit nicht mehr Rechte als ein normaler Benutzer ohne Login.
  - Ein Ausbruch aus einem Container führt zu `vereinos-supervisor` und nicht zu root. Dass dieser Benutzer auch die Modul-Geheimnisse hält, folgt aus Entscheidung 1 des Maintainers.
  - Fachlich bestätigen muss der Maintainer die Abweichung trotzdem, weil die Spec „ohne User-Manager“ verlangt.
- **Trennung Kern / Supervisor / Docker:**
  - `/var/lib/vereinos` hat 0700 und `vereinos-supervisor` ist in keiner Zusatzgruppe.
  - `/run/vereinos-docker` hat 0700 und gehört `vereinos-supervisor`. `/var/lib/vereinos-docker` hat 0700 bzw. 0710, in der Gruppe ist nur `vereinos-supervisor`.
  - Socket-Ordner `/run/vereinos-supervisor`: 2750 `vereinos-supervisor:vereinos`. Der Socket hat 0660, nur die Gruppe `vereinos` kann verbinden, andere kommen nicht in den Ordner.
  - `/run` und `/var/backups` gehören root. Für die tmpfiles-Pfade gibt es also keine Symlink-Falle.
- **sysusers:** beide Benutzer mit `/usr/sbin/nologin`, ohne `m`-Zeilen, also ohne Zusatzgruppen und nicht in `docker`. subuid/subgid: 65536 IDs hinter dem höchsten belegten Bereich (mindestens ab 100000). Ein vorhandener Eintrag wird über Name oder UID erkannt, `usermod` bekommt nur berechnete Zahlen.
- **Backup-Ordner:** `/var/backups/vereinos` hat 0755 root. Darin `core` mit 0700 `vereinos` und `modules` mit 0700 `vereinos-supervisor`, jeweils ohne Altersgrenze wie in der Spec. Wegen `UMask=0077` entstehen Sicherungen mit 0600.
- **/etc/vereinos/core.json:** root, 0644, nur `supervisor_socket`. Die Datei wird nur angelegt, wenn sie fehlt (auch kein Symlink), und `VOS_CONFIG` ist ausgeblendet. Die Schlüssel in `core/internal/config/config.go` enthalten keine Geheimnisse, daher ist 0644 unbedenklich. `vos-core` schreibt die Datei zur Laufzeit nicht, nur die CLI tut das, also passt `ProtectSystem=strict`.
- **Maintainer-Skripte:** `set -e`, idempotent, `deb-systemd-helper`/`deb-systemd-invoke` (`policy-rc.d` gilt).
  - Eingaben von außen werden nicht ausgewertet, alle Variablen stehen in Anführungszeichen.
  - `postrm purge` löscht weder Daten noch Benutzer noch `core.json`/`backup-recipients.txt` und nennt nur feste Pfade.
  - Eine abgeschaltete Unit bleibt abgeschaltet (`was-enabled`/`update-state`).
  - Ein Update startet `vos-docker` nicht neu (Abweichung 5, aus Sicht der Verfügbarkeit sinnvoll).
- **install.sh:**
  - kein `curl | sh`, Prüfsumme gegen die `SHA256SUMS` neben der Datei. Die Grenze (kein Schutz ohne Signatur) ist in `docs/installation.md` genannt.
  - Alle Prüfungen laufen vor jeder Änderung (Exit 2), auch die Rückfrage zum systemweiten Docker. Ob dort Container liegen, prüft das Skript ohne `docker ps`, sodass `docker.socket` nicht anspringt.
  - `--domain`: Kleinschreibung, strenger Hostname-Regex (kein Schema, kein Pfad, keine IP), kein `localhost`, eine schon gesetzte andere `public_url` wird nicht überschrieben. Danach nur `vos-core config set` mit Werten in Anführungszeichen, keine Injection.
  - Der Paketpfad wird absolut gemacht, damit apt ihn als Datei behandelt und eine Option wie `-…` unmöglich ist.
  - Kein eigenes Log. Der Einmal-Code steht nur auf dem Terminal, gelesen aus dem Journal des aktuellen Laufs (`_SYSTEMD_INVOCATION_ID`).
  - Ports 80/443 werden nur belegt, wenn `--domain` gesetzt ist (sonst `127.0.0.1:8300`).
  - Der systemweite Daemon wird mit `disable --now` abgeschaltet. `deb-systemd-invoke` startet abgeschaltete Units auch beim Update von `docker.io` nicht wieder.
- **Release-Build:** Alle drei Bau-Images sind per Digest gepinnt und stehen in `BUILDINFO`. Gebaut wird aus `git archive HEAD` (keine ignorierten Dateien, keine Geheimnisse aus dem Checkout) als normaler Benutzer (`-u uid:gid`). Abhängigkeiten werden geprüft: `--frozen-lockfile` mit den Integritäts-Hashes der Lockfile, Go mit `-mod=readonly` und `go.sum`, `GOTOOLCHAIN=local`. `lintian` läuft als `nobody` auf schreibgeschütztem Mount. Das Paket enthält nur die in `build-deb` ausdrücklich genannten Dateien, root-Besitz kommt über `--root-owner-group`. `shellcheck` (gepinntes Image) auf allen neuen Skripten selbst laufen lassen: ohne Befund.
- **lintian-Ausnahmen:** `statically-linked-binary` (CGO_ENABLED=0, kein Debian-golang) und `no-manual-page` sind begründet und sicherheitlich neutral.
- **Lieferkette (CRA):** keine neue Go- oder npm-Abhängigkeit. Docker, Compose, rootlesskit, uidmap, slirp4netns und dbus-user-session kommen aus Debian (Sicherheitsupdates von Debian, kein fremder APT-Schlüssel). Freie Lizenzen, und als Laufzeitpakete werden sie nicht mit dem EUPL-Code verbunden.
- **DSGVO:** keine neue Verarbeitung personenbezogener Daten und keine personenbezogenen Daten in Ausgaben oder Logs. Löschfristen bleiben unverändert. `/vos/export` und `/vos/erase` sind nicht betroffen.
- Selbst gebaut habe ich das Paket nicht. Die Nachweise für Reproduzierbarkeit und Paketinhalt stehen in `build.md`, und der Code von `build-deb`/`release` lässt keine weiteren Dateien zu. Das eigene Image `debian:13` ist wieder entfernt, der Worktree ist sauber.

Urteil: OK
