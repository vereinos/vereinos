# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (gofmt, vet, go test ./..., Modul-Manifeste, shellcheck per Docker-Image koalaman/shellcheck:v0.11.0; Web-Schritt übersprungen, da keine web/-Änderung)

## Abgleich mit dem seit Job-Start gemergten main (Backup #17, Modul-Katalog #16)
- `git merge-tree --write-tree main HEAD` (Dry-Run, Worktree unverändert): kein Konflikt, nur automatische Merges in `docs/konfiguration.md` und `docs/supervisor.md`.
- Katalogpfad: `core/internal/supervisor/catalog.go` definiert `DefaultCatalog = "/usr/share/vereinos/catalog"`; `packaging/build-deb` installiert die Manifeste genau dort, `vos-supervisor.service` übergibt kein `--catalog` und nutzt damit denselben Default. Passt.
- Backup-Ordner: `docs/backup.md` (main) verlangt `/var/backups/vereinos` (0755 root), `/var/backups/vereinos/core` (0700 vereinos), `/var/backups/vereinos/modules` (0700 vereinos-supervisor) – exakt das, was `packaging/tmpfiles.conf` anlegt. `vos-core.service`/`vos-supervisor.service` haben passend `ReadWritePaths=-/var/backups/vereinos/{core,modules}` (das „-“ lässt den Dienststart weiterlaufen, auch wenn der Ordner von Hand gelöscht wurde – wie in build.md begründet).
- `vos-supervisor serve`-Flags (`--socket`, `--socket-group`) stimmen mit der in `docs/supervisor.md` (main) dokumentierten Befehlszeile überein.
- Einzige verbleibende Inkonsistenz: `docs/backup.md:49` sagt noch „Das Debian-Paket legt sie künftig an; bis dahin von Hand“ – das ist jetzt nicht mehr richtig, das Paket legt die Ordner bereits an. Harmlos (die von Hand genannten `install -d`-Befehle sind idempotent und schaden nicht), aber ein Nachlauf-Punkt für den nächsten Job/Review, siehe Befund 1.

## Befunde
1. [niedrig] docs/backup.md:49 – Text „Das Debian-Paket legt sie künftig an; bis dahin von Hand“ ist seit diesem Job überholt (das Paket existiert und legt die Ordner über tmpfiles.d an) → Satz anpassen und auf `docs/installation.md#was-das-paket-einrichtet` verweisen. Kein funktionaler Schaden, da die Handbefehle idempotent sind.
2. [niedrig] packaging/install.sh:210-224 – Wartet mit `sleep 1` in einer Schleife bis zu 30 s auf den Einmal-Code im Journal (Polling statt Ereignis). Für eine einmalige, kurze Installationsroutine vertretbar und durch `CODE_WAIT` begrenzt; ein `timeout 30 journalctl -f ...`-Ansatz wäre etwas eleganter, aber kein Muss.
3. [niedrig] Akzeptanzkriterium 11 (echte Debian-13-VM, Let's-Encrypt-Zertifikat, overlay2) ist laut `docs/installation.md` Abschnitt „Abnahme“ noch offen – Container-Test (vfs-Treiber) ersetzt die VM nicht vollständig, besonders für die in Abweichung 1 beschriebene `user@<uid>.service`-Lösung für Rootless-Cgroups. Transparent dokumentiert und als offen markiert, braucht aber vor dem ersten Release eine echte VM-Abnahme durch einen Menschen (kann im Sandbox-Review nicht nachgeholt werden).

## Bewertung der acht/neun Abweichungen in build.md
1. **vos-docker ohne `Delegate=`, mit `user@<uid>.service`**: nachvollziehbar begründet (gemessenes Verhalten von Docker 26.1 rootless mit/ohne User-Manager), im Container getestet (Grenzen greifen, Neustart funktioniert). Fragil bleibt die Annahme, dass `systemctl start user@<uid>.service` ohne Linger auch auf einer echten VM zuverlässig den Runtime-Ordner `/run/user/<uid>` samt Bus anlegt (moderne systemd-Versionen tun das über `user-runtime-dir@.service`); das ist der Kern von AC 11 und bleibt offen (Befund 3). Nachvollziehbare, akzeptable Abweichung.
2. **lintian-Fehler `statically-linked-binary` unterdrückt**: korrekt begründet, da lintian Go-Statik nur über Debians eigene golang-Quellpakete erkennt.
3. **Overrides nicht im Paket**: sinnvoll, damit `dpkg-deb -c` exakt dem Dateiumfang aus der Spec entspricht (AC 3).
4. **`init-system-helpers (>= 1.66)`**: korrekt, da das Paket essential ist und lintian eine Version verlangt.
5. **Update startet `vos-docker` nicht neu**: sinnvoll (Module liefen sonst bei jedem Kern-Update an), dokumentiert in installation.md/supervisor.md.
6. **mask/unmask statt disable in prerm**: entspricht dem heute üblichen dh_installsystemd-Muster (mask bei remove, purge/unmask bei purge) und vermeidet das beschriebene `was-enabled`-Problem; sauberer als die in der Spec vorgeschlagene Variante.
7. **`ReadWritePaths=-...` und zusätzliche Härtung**: zusätzliche Sperren (`SystemCallFilter=~@privileged @resources` mit gezieltem `@chown`-Loch für `--socket-group`, `ProtectProc`, `ProcSubset`, `RestrictRealtime`, `RemoveIPC`, `KeyringMode=private`) sind eine sinnvolle Verschärfung über die Spec hinaus, ohne Funktion zu verlieren (durch die Abnahme-Werte „OK“ bestätigt).
8. **Kriterium 11 (VM) offen**: nachvollziehbar, da im Job keine VM verfügbar ist; bleibt ein echter, in der Spec geforderter Nachweis, der vor dem ersten Release nachgeholt werden muss (Befund 3).
9. **Maintainer-Feld**: unkritische, offene Rückfrage an den Maintainer, keine Blockade.

Alle Abweichungen sind transparent begründet, technisch nachvollziehbar und ändern den im Umfang beschriebenen Dateibestand/Verhalten nicht in einer Weise, die den Akzeptanzkriterien widerspricht. Shell-Skripte sind `set -eu`/`set -e`, durchgängig gequotet, shellcheck-sauber; systemd-Units sind plausibel (Alias im `[Install]`-Abschnitt, tmpfiles-/sysusers-Syntax korrekt, Capabilities minimal). `scripts/check` bindet shellcheck robust ein (lokal → gepinntes Docker-Image → Skip), ohne die Kern-Checks zu verlangsamen, wenn Docker fehlt.

Urteil: OK
