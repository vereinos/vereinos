# Betrieb #20d: Vorher-Backup beim Paket-Update und `compose refresh`
## Ziel
Wer heute das `.deb` aktualisiert, muss selbst daran denken, vorher zu sichern (docs/installation.md: „gibt es noch nicht“). Ein Update, das `core.db` migriert und dann scheitert, hat also womöglich kein frisches Backup. Außerdem bekommen Module, die nie aktualisiert werden, die Härtung eines neueren Supervisors nie, weil `compose.json` nur bei `install`/`update` neu entsteht (#20c). Danach sichert das Paket-Update selbst und bricht ab, wenn das scheitert. Ein Befehl bringt die aktuelle Härtung in jedes installierte Modul. Von #20 bleibt dann nur Menschenarbeit offen (siehe Später).

## Umfang
Baut auf #20c (rueckweg-schnappschuss-0668) auf: `refreshedCompose`, `composeInputs`, `codeHardeningNotRefreshed` in `core/internal/supervisor/update.go`. Keine Migration, keine Änderung an Kern, Web oder Socket.

**Teil 1: `packaging/maintscripts/preinst` (neu)**, `build-deb` installiert es (Schleife `preinst postinst prerm postrm`).
- Läuft nur bei `upgrade` (`$1 = upgrade`). Bei `install` und `abort-*` passiert nichts. Exit 0.
- Ablauf: (a) Ohne `/run/systemd/system` (chroot, Container): Warnung, kein Backup. (b) Ist `VOS_UPGRADE_WITHOUT_BACKUP=1` gesetzt: Warnung „updating without a backup“, kein Backup. (c) Ist `/etc/vereinos/backup-recipients.txt` fehlend oder leer: Warnung mit `sudo vos-core backup keygen`, kein Backup, das Update läuft weiter. (d) Liefert `/usr/sbin/policy-rc.d <unit> start` den Wert 101: Warnung, diese Unit wird übersprungen (Semantik wie bei `deb-systemd-invoke`). (e) Eine Zeile „vereinos: backing up before the update …“ ausgeben, dann `systemctl start vos-core-backup.service`. Danach `systemctl start vos-supervisor-backup.service`, aber nur wenn `systemctl -q is-active vos-docker.service` gilt. Sonst Warnung „modules not backed up: vos-docker is not running“. Die Aufrufe laufen nacheinander und synchron (oneshot: `start` wartet). Läuft der nächtliche Lauf gerade, hängt sich `start` an ihn an.
- Scheitert ein Start: Meldung auf stderr mit der Unit, `journalctl -u <unit>` und der Übersteuerung `sudo VOS_UPGRADE_WITHOUT_BACKUP=1 apt-get install ./<deb>`, dann `exit 1`. dpkg bricht ab, die alte Version bleibt installiert und läuft weiter (preinst hält nichts an). `postrm abort-upgrade` der neuen Version tut nichts und endet mit Exit 0. Das bleibt so und wird geprüft.
- **Warum direktes `systemctl start`:** Beide Backup-Units sind statisch (kein `[Install]`). `deb-systemd-invoke start` startet statische Units nicht („is a disabled or a static unit, not starting it“). Die gehärteten Units sollen aber wiederverwendet werden: Benutzer, Sandbox und `ExecCondition`. Darum bekommt `forbiddenSystemctl` in `packaging_test.go` eine Positivliste. Nur in `preinst` sind genau diese zwei Aufrufe `systemctl start vos-core-backup.service` und `systemctl start vos-supervisor-backup.service` erlaubt. `TestMaintainerScriptsSystemctl` prüft künftig auch `preinst`.
- `postinst` gibt beim Update (`configure` mit `$2`) eine Zeile mit dem Hinweis auf `compose refresh --all` (Teil 2) aus, ebenso auf den kurzen Neustart geänderter Module.

**Teil 2: `vos-supervisor compose refresh <id>|--all`** (neue Datei `core/internal/supervisor/refresh.go`, Befehl in `commands` und Hilfe)
- Je Modul unter `lockModule`: Liegt eine Markierung `update.json` vor (`updating` oder `restore_pending`), wird abgelehnt. Bei `<id>` mit Exit 2 und Hinweis auf `update <id> --rollback`, bei `--all` mit einer Zeile und Exit 1 am Ende.
- Neue Datei = `refreshedCompose(alt, installiertes module.json, Image des Moduldienstes aus alt)`. Das Image von `db` bleibt dabei. Liefert `composeInputs` einen Fehler, bleibt alles unverändert, es gibt den Log-Code `hardening_not_refreshed`, eine Zeile in der Ausgabe und Exit 1. `derivedCompose` wird nicht als Rückfall genutzt, denn das würde nichts bringen.
- Ist die Datei anders, wird sie atomar geschrieben (`0600`, wie bei `update`). Dann gilt:
  - Lief das Modul: `compose up -d --no-build`. Compose erzeugt nur geänderte Container neu, die Volumes bleiben. Ändert sich ein Netz, kommt vorher wie bei `update` Schritt 9 `compose down` mit der alten Datei. Danach warten wie bei `update` (Start, `db` `healthy`, Relay, 10 s stabil).
  - War es angehalten: nur die Datei schreiben. Die Ausgabe sagt „applies at its next start“.
- Lief das Modul und die Datei ist unverändert, läuft trotzdem `compose up -d --no-build`. Ohne Änderung tut Compose dabei nichts. So holt ein zweiter Lauf nach einem Abbruch (neue Datei, alte Container) den Rest nach.
- Startet das Modul danach nicht: alte Datei zurück, `compose up -d --no-build` (bei geändertem Netz vorher `down`), Ausgabe „kept the previous settings“, Exit 1.
- Ausgaben je Modul: `refreshed; it is running`, `is up to date`, `refreshed; applies at its next start`. Exit-Code 0 / 1 (ein Modul gescheitert) / 2 (Aufruf, Markierung bei `<id>`).

**Doku:** `docs/installation.md` (Abschnitt Update: Vorher-Backup, Warnfälle, Übersteuerung, `compose refresh`, Handprüfungen), `docs/backup.md` (Vorher-Backup beim Paket-Update), `docs/supervisor.md` (Befehl unter „Befehle“; „Härtung“: gilt ab dem nächsten Update **oder** `compose refresh`).

## Nicht im Umfang
- Den Refresh automatisch im `postinst` auszuführen: Das würde bei jedem Paket-Update Module neu starten. Bisher laufen sie bewusst weiter.
- Refresh über den Socket bzw. die Oberfläche, eine eigene Option `--check`.
- Ein Restore oder Rollback des Kerns bei gescheitertem `postinst` (#19c).
- Backup vor `apt-get remove`/`purge`.

## Akzeptanzkriterien
1. `packaging/preinst_test.go` (tabellengetrieben, mit `sh`, übersprungen ohne `sh`): Die Pfade `/run/systemd/system`, `/etc/vereinos/backup-recipients.txt` und `/usr/sbin/policy-rc.d` werden im Skripttext auf Testordner umgeschrieben, ein Fake-`systemctl` im `PATH` protokolliert die Aufrufe. Fälle: `install` → kein Aufruf. `upgrade` ohne Empfänger → Warnung, Exit 0, kein `start`. Mit Empfängern → beide `start` in dieser Reihenfolge, Exit 0. `vos-docker` inaktiv → nur der Kern, Warnung. Kern-Backup scheitert → Exit 1, die Meldung nennt `VOS_UPGRADE_WITHOUT_BACKUP` und `journalctl`. Mit `VOS_UPGRADE_WITHOUT_BACKUP=1` → kein `start`, Warnung, Exit 0. `policy-rc.d` 101 → kein `start`. Ohne systemd-Ordner → kein Aufruf.
2. `TestForbiddenSystemctl`/`TestMaintainerScriptsSystemctl`: `preinst` wird geprüft. Die zwei erlaubten Aufrufe gehen nur in `preinst` durch, jeder andere `systemctl start` (auch in `postinst`) bleibt verboten.
3. `build-deb` installiert `preinst` mit `0755` (Test wie bei den anderen Skripten). `postrm abort-upgrade` endet mit Exit 0 ohne Ausgabe.
4. `shellcheck`-Sauberkeit wie bei den übrigen Maintainer-Skripten, sofern `./scripts/check` sie prüft. `preinst` nutzt `set -e` und nur POSIX-sh.
5. Supervisor, Fake-Docker, tabellengetrieben (`refresh_test.go`): Eine alte `compose.json` ohne `pids_limit`/`security_opt` ergibt bei laufendem Modul eine Datei byte-gleich mit `Compose()` und ein `compose up -d --no-build`. Ein angehaltenes Modul bekommt die neue Datei und keinen `up`. Unverändert + laufend → genau ein `up`, Ausgabe „is up to date“. postgres: Das `db`-Image bleibt das alte.
6. `update.json` vorhanden → Exit 2 bei `<id>`. Bei `--all` wird übersprungen, die anderen Module werden bearbeitet, Exit 1.
7. Nicht lesbare Eingaben (`composeInputs` scheitert) → Datei unverändert, Log `hardening_not_refreshed`, Exit 1.
8. Neuer Start scheitert (Fake) → alte Datei byte-gleich zurück, erneuter `up` mit alter Datei, Exit 1.
9. Integrationstest mit echtem Docker (Konvention des Pakets, ohne `-short`): sqlite-Modul mit absichtlich „alter“ `compose.json` (Härtungsfeld entfernt), `compose refresh` → `docker inspect` zeigt das Feld, Daten in `/data` sind unverändert.
10. Logs enthalten nur ID, Ergebnis und Code, keine Pfade aus Volumes und keine Inhalte.
11. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- `preinst` läuft als root, startet aber nur die schon gehärteten Units (eigener Benutzer, kein Netz, `ProtectSystem=strict`). Es liest keine Daten, nur ob die Empfängerdatei vorhanden und nicht leer ist. Die Backups sind verschlüsselt und landen im üblichen Ziel mit der üblichen Rotation (`VOS_BACKUP_KEEP_DAYS`, 14 Tage). Es gibt keine neue Datenart und keine neue Löschfrist.
- Die Übersteuerung wirkt nur bewusst gesetzt und nur für diesen Aufruf. Die Warnung landet im apt-Protokoll (`/var/log/apt/term.log`).
- `compose refresh` läuft als `vereinos-supervisor` und nutzt nur den Docker-Zugriff des Supervisors. Es ändert nur Container-Einstellungen aus `Compose()`, nie Secrets (Dateipfade bleiben, Inhalte werden nicht gelesen) und nie Volumes. Die Modulgrenzen bleiben unverändert.

## Vorbild
Debian-Praxis (`invoke-rc.d`/`deb-systemd-invoke`, `policy-rc.d` 101 = nicht starten). YunoHost sichert vor jedem Upgrade und bricht ab, wenn das Backup scheitert, mit `--no-safety-backup` als Übersteuerung. Home Assistant: Supervisor-Updates wenden neue Add-on-Optionen beim Neustart an. Wir übernehmen das Abbrechen mit Übersteuerung und den ausdrücklichen Neustart je Modul.

## Später
- **Damit ist #20 technisch fertig.** Offen bleibt nur Menschenarbeit:
  - Digests der veröffentlichten Images in `packaging/module-images.json` eintragen.
  - Einen echten Katalog mit `scripts/catalog-sign` signieren.
  - Handprüfungen auf der Test-VM: 20b-i, 20b-ii-b, 20b-ii-c, 20b-iii-a, 20b-iii-b, Rückweg mit Daten (#20c) und aus diesem Job: Paket-Update mit, ohne und mit scheiterndem Backup, sowie `compose refresh --all` auf einer echten Anlage.
- Refresh in der Oberfläche (Verwaltung → Module, „Härtung veraltet“) über einen Supervisor-Auftrag.
