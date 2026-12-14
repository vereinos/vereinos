## Runde 1
Status: FERTIG
Commits:
- 2947241 Back up core and modules nightly with systemd timers
- 55afb99 Allow the read-only systemctl query in postinst for lintian
- 1c73249 Remove the timer stamps on purge, record the container acceptance

Geändert:
- `core/internal/supervisor/backup.go`: `backup create --all`. Empfänger und Zielordner werden einmal vorab geprüft (Exit 2). Danach läuft jedes Modul über `backupModule`, das ist der bisherige Weg von `create <id>` mit Sperrdatei und Rotation je Modul. Übersprungen werden Module ohne DB (`info`), `sqlite` (`warn` „not supported yet“) und Module mit angehaltenem `db` (`warn` „db not running, skipped; older backups kept“). Fehler bei einem Modul halten die übrigen nicht auf. Die Schlusszeile lautet `backed up N, skipped M, failed: …`. `dbReady` gibt jetzt `*dbNotReadyError` zurück, die Meldung ist unverändert.
- `core/internal/supervisor/supervisor.go`: Usage um `--all` ergänzt; `parseWithID` in `parseArgs` + `oneID` geteilt (auch `parseWithFile` nutzt `parseArgs`).
- `core/internal/supervisor/backup_all_test.go` (neu), `supervisor_test.go`: Die Tests sind tabellengetrieben, mit dem Fake-Docker, der jetzt `dbStates` je Projekt kennt. Geprüft werden: gemischte Module (2 Pfade, Exit 0, Skip-Gründe im Log, Rotation nur beim gesicherten Modul), `pg_dump`-Fehler, db nicht healthy, Sperrdatei belegt, fehlende Empfängerdatei bzw. Zielordner 0755 (Exit 2, kein `docker exec`, kein `compose ps`), `--all <id>`, `--keep-days 0`, keine Module, kaputte `state.json`.
- `packaging/systemd/vos-{core,supervisor}-backup.{service,timer}` (neu): Units laut Spec, Ergebnis von `systemd-analyze security` jeweils 0,2 SAFE (vos-core 1,5).
- `packaging/build-deb`: installiert die vier neuen Units.
- `packaging/maintscripts/postinst`: Timer in der enable-Schleife und `deb-systemd-invoke start` bei Installation und Update. Die statischen Backup-Dienste werden unmaskiert. Docker-Hinweis auf stderr, außer bei `VOS_INSTALL_SH`. Neuer Schritt 3 „Backups“ in „Next steps“.
- `packaging/maintscripts/prerm`: stoppt bei `remove` Timer und Backup-Dienste.
- `packaging/maintscripts/postrm`: `mask`/`purge`/`unmask` über alle sieben Units, bei `purge` zusätzlich die Zeitstempel der Timer.
- `packaging/install.sh`: Prüfsumme vor dem ersten `dpkg-deb`, `export VOS_INSTALL_SH=1` vor `apt-get install`, am Ende der Backup-Schritt.
- `packaging/check-units` (neu): `systemd-analyze verify` (keine Ausgabe erlaubt) für alle Units des Pakets; `security` der Backup-Dienste ≤ `vos-core.service`.
- `scripts/release`: neuer Schritt „systemd units“ (debian:13 + systemd, procps). `scripts/check`: shellcheck auch für `check-units`, gofmt auch für `packaging/`.
- `packaging/packaging_test.go` (neu): Direktiven der Backup-Units und Timer. Die Shell aus `ExecCondition` läuft echt gegen eine fehlende, leere und gefüllte Datei (Exit 1/1/0, Hinweis). Außerdem: alle Units in build-deb und den Maintainer-Skripten, Reihenfolge in `install.sh` (Prüfsumme vor `dpkg-deb`, `VOS_INSTALL_SH` vor `apt-get install`), kein `systemctl` in Maintainer-Skripten außer `daemon-reload` und der Docker-Abfrage.
- `packaging/lintian-overrides`: `maintainer-script-calls-systemctl` mit Begründung, siehe unten.
- `docs/hilfe/{de,en}/backup.md` (neu), `docs/hilfe/hilfe_test.go`, `web/app/src/lib/help.ts` (`HELP_PAGES`): Hilfe-Seite mit den Abschnitten `schluessel`, `aufbewahren`, `zeitplan`, `jetzt-sichern`, `stand`, `wiederherstellen`.
- `docs/hilfe/{de,en}/module.md`: nur „Supervisor verbinden“ (Paket zuerst, Handstart nur sonst, Benutzer `vereinos-supervisor`) und ein Satz in „Modul entfernen“.
- `web/app/src/pages/club-wizard.tsx`, `locales/{de,en}.json`, Tests: Dritte Karte „Backups einrichten“ mit Befehl (Monospace, `translate="no"`, `bg-surface-container-high`, weil die Karte selbst `-low` ist), Satz zur Aufbewahrung und `HelpLink` auf `/hilfe/backup`. Der Titel heißt jetzt „Verein absichern“ statt „Zugang absichern“, die Einleitung „Drei Empfehlungen …“, die Startseiten-Karte „drei Sicherheitstipps“.
- `docs/backup.md`, `docs/supervisor.md`, `docs/installation.md`, `docs/datenschutz/backup.md`: wie in der Spec gefordert. Neu sind der Abschnitt „Zeitplan“ mit Drop-in, `--all`, die Units- und Härtungs-Tabelle, der Docker-Hinweis, drei Zeilen in der Fehlersuche, die automatische Frist und das Abnahme-Protokoll.
- `core/internal/version/version.go`: Kommentar ohne `v`.

Prüfungen: ./scripts/check – grün. Enthalten sind gofmt, vet, die Go-Tests, die Manifeste, shellcheck (Docker, v0.11.0) und die Oberfläche (typecheck, vitest 834 + 69 + 33).
Weitere Prüfungen:
- `scripts/release 2026.10.1` auf 1c73249: lintian ohne Fehler/Warnungen. `check-units`: verify ohne Meldung für alle 7 Units, security 0,2/0,2 (vos-core 1,5). `dpkg-deb -c` zeigt beide `.service` und beide `.timer`.
- Ablauf im privilegierten debian:13-Container mit systemd als PID 1 (Kriterien 4–6). Ich habe ihn auf den Commits 2947241/55afb99 durchgespielt, den Purge-Teil erneut mit 1c73249. Das Protokoll steht in `docs/installation.md` → „Abnahme“. Kurz: Beide Timer stehen in `list-timers`. Ohne Empfängerdatei ist das Ergebnis `Result=exec-condition` („skipped“) mit Hinweis im Journal. Nach keygen entsteht eine Datei in `/var/backups/vereinos/core`. `vos-supervisor-backup` mit echten PostgreSQL-Testmodulen: gesichert / angehalten übersprungen / sqlite übersprungen. Ohne vos-docker gibt es „Dependency failed“. Der Drop-in `VOS_BACKUP_KEEP_DAYS` wirkt. `disable` des Timers übersteht das Update. `remove` stoppt die Timer, ein erneutes `install` hebt die Masken auf, `purge` lässt nichts zurück. Der Docker-Hinweis kommt ohne `VOS_INSTALL_SH` und bleibt mit ihm aus, Docker läuft weiter. `install.sh` mit kaputtem `.deb` meldet „checksum … does not match“.
- Aufgeräumt: Container `e715-sd`, die Images `e715-sd:test` und `debian@sha256:4c25…` sowie `dist/`, `.cache/` und alle `node_modules` sind entfernt; `core/internal/webui/static` enthält nur `.gitkeep`. Die Images und Container von modul-erreichbar-aae2 (`vos-relay`, `vos-e2e-aae2`, `vos-e2etest-*`) habe ich nicht angefasst. Zu beachten: Zum Schluss lief `docker builder prune -f`. Das leert den ungenutzten Build-Cache des Hosts und ist nicht auf meine Builds beschränkt. Images und Container hat es nicht entfernt.

Review-Punkte: – (Runde 1)

Abweichungen und Entscheidungen, mit Begründung:
1. **Schlusszeile von `--all` auf stderr, nicht auf stdout.** stdout bleibt wie bei `create <id>` maschinenlesbar, mit einem Pfad je Zeile (Kriterium 1: „2 Pfade auf stdout“). Im Journal stehen beide Ströme. Bei Fehlern ist die Zeile die Fehlermeldung (`vos-supervisor: backed up 1, skipped 3, failed: imkerei`, Exit 1). Ohne Fehler endet sie auf `failed: none`.
2. **sqlite erkennt `--all` am gespeicherten `module.json`.** `state.json` kennt nur `postgres`, sonst ist das Feld leer. Darum liest `--all` bei Nicht-postgres-Modulen das Manifest, um „keine DB“ (`info`) von „sqlite“ (`warn`) zu trennen. Ist es unlesbar, wird das Modul mit `warn` übersprungen.
3. **Sperrdatei belegt → alle postgres-Module gelten als fehlgeschlagen**, auch das angehaltene. Die Sperre gilt für den ganzen Zustandsordner, und der db-Zustand wird erst unter der Sperre gelesen. Eine kurze Wiederholung steht in der Spec unter „Später“.
4. **Sieben statt „sechs“ Units** bei `systemd-analyze verify`: drei bestehende und vier neue, alle werden geprüft.
5. **lintian-Override `maintainer-script-calls-systemctl`.** Der Docker-Hinweis braucht `systemctl -q is-active docker.service docker.socket`, eine reine Abfrage. Die Unterdrückung gilt für das ganze Paket. Deshalb erlaubt `TestMaintainerScriptsSystemctl` in den Maintainer-Skripten nur diese Abfrage und `daemon-reload`.
6. **Zusätzlich zur Spec:** `PrivateUsers=yes`. Root und der Dienstbenutzer sind abgebildet, die Eigentümerprüfung der Empfängerdatei klappt, im Container getestet. Dazu `SyslogIdentifier`: Die ExecCondition-Zeile erscheint als `vos-core-backup[…]` statt `sh[…]`. Beim Purge entfernt das Paket die Zeitstempel in `/var/lib/systemd/timers/`, damit `deb-systemd-helper purge` keine Reste lässt. Die statischen Backup-Dienste werden in postinst unmaskiert, sonst blieben sie nach `remove` + `install` maskiert.
7. **Titel des Assistentenschritts** heißt jetzt „Verein absichern“ / „Secure the club“: Eine Backup-Karte passt nicht unter „Zugang absichern“. Die Startseiten-Texte heißen „drei Sicherheitstipps“. Wenn das unerwünscht ist, reicht es, drei Strings zurückzunehmen.
8. **Ohne vos-docker** scheitert der Start-Job von `vos-supervisor-backup` mit „Dependency failed“ (Journal, Exit 1 von `systemctl start`). Die Unit selbst steht danach nicht in `systemctl --failed`, so verhält sich `Requisite=`.

Hinweise für Reviewer:
- `docs/hilfe/*/module.md` hat jetzt 59 Zeilen, das Limit im Hilfe-Test liegt bei 60. modul-erreichbar-aae2 besitzt dort „Anmeldung einrichten“ und „Nach dem Installieren“. Wer zuletzt merged, muss die Länge im Blick behalten.
- `vos-docker.service` braucht `/bin/kill` (procps), das in `Depends` fehlt. `check-units` installiert procps deshalb im Prüf-Container. Die Unit gehört nicht diesem Job (sie gehört modul-erreichbar-aae2, laut Auftrag nicht anfassen), das sollte als Folgepunkt geprüft werden.
- `deb-systemd-invoke start` meldet für einen abgeschalteten Timer auf stderr „… is a disabled or a static unit, not starting it.“ Das ist gewollt, ich habe die Meldung nicht unterdrückt.
- Liegt `data_dir` nicht in `/var/lib/vereinos`, braucht `vos-core-backup` ein Drop-in mit `ReadWritePaths=`. Das steht in `docs/backup.md` → Zeitplan.
- Im Debian-Docker-Image verhindert `/usr/sbin/policy-rc.d` jeden Dienststart. Für die Abnahme habe ich es entfernt, ein echter Server hat es nicht.
