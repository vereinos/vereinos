## Runde 1
Status: FERTIG
Commits: e15727c package: back up before an update; add compose refresh · 36dc0b6 package: name policy-rc.d through a variable in preinst
Geändert:
- `packaging/maintscripts/preinst` (neu, 0755): nur bei `upgrade` Vorher-Backup über `systemctl start vos-core-backup.service`, dann (nur bei aktivem `vos-docker`) `vos-supervisor-backup.service`; Warnfälle ohne systemd-Ordner, mit `VOS_UPGRADE_WITHOUT_BACKUP=1`, ohne/leere Empfängerdatei, `policy-rc.d` 101 (je Unit), `vos-docker` inaktiv; scheiternder Start → stderr mit Unit, `journalctl -u <unit>`, Übersteuerung, `exit 1`. `set -e`, POSIX-sh, shellcheck-sauber.
- `packaging/build-deb`: Schleife `preinst postinst prerm postrm`.
- `packaging/maintscripts/postinst`: beim Update (`configure` mit `$2`) Hinweis auf `compose refresh --all` und den kurzen Neustart geänderter Module.
- `packaging/packaging_test.go`: Positivliste `preinstSystemctl` (nur in `preinst`); `forbiddenSystemctl(script, line)`; erlaubte Aufrufe dürfen nur noch von Operator/Umleitung gefolgt werden (vorher ging `systemctl start vos-core-backup.service vos-core.service` als Präfix-Treffer durch); `TestMaintainerScriptsSystemctl` prüft `preinst`; neu `TestMaintainerScriptsInPackage` (alle vier Skripte mit 0755 in build-deb, ausführbar) und `TestPostrmAbortUpgrade` (Exit 0, keine Ausgabe); `TestNoDevelopmentFlags` mit `preinst`.
- `packaging/preinst_test.go` (neu): tabellengetrieben mit `sh`, Pfade umgeschrieben, Fake-`systemctl` und Fake-`policy-rc.d`; 14 Fälle (install, install über config-files, abort-upgrade, ohne/leere Empfänger, mit Empfängern, vos-docker inaktiv, Kern- bzw. Modul-Backup scheitert, Übersteuerung, Übersteuerung nur mit „1“, policy 101, policy 0, ohne systemd).
- `packaging/lintian-overrides`: Begründung für `maintainer-script-calls-systemctl` um preinst ergänzt.
- `scripts/check`: shellcheck auch für `preinst`.
- `core/internal/supervisor/refresh.go` (neu): `compose refresh <id>|--all` wie spezifiziert (lockInstalled mit Update-Sperre, `refreshedCompose(alt, module.json, Image des Moduldienstes)`, kein Rückfall auf `derivedCompose`, atomar schreiben, laufend: ggf. `down` bei Netzänderung, `up`, Warten, 10 s stabil; Rückweg mit alter Datei; angehalten: nur Datei; unverändert + laufend: ein `up`). Logs nur `module`, `result`, `code`.
- `core/internal/supervisor/supervisor.go`: Befehl `compose` in `commands`, `Main` und Hilfe.
- `core/internal/supervisor/refresh_test.go` (neu): Fake-Docker, tabellengetrieben (alte Härtung laufend/angehalten/ohne Container, unverändert laufend/angehalten, Netzänderung → `down`+`up`, postgres behält `db`-Image, Eingaben unlesbar → Log-Code, Docker nicht erreichbar); Rückweg (alte Datei byte-gleich, zweites `up` mit alter Datei, Exit 1); `update.json` (unterbrochen, restore_pending) → Exit 2; `--all` mit Markierung → übersprungen, andere bearbeitet, Exit 1; Aufruffehler → Exit 2. Prüft auch, dass Logzeilen weder Zustandspfad noch `err=` enthalten.
- `core/internal/supervisor/integration_refresh_test.go` (neu): echtes Docker, sqlite-Modul auf `compose.json` ohne `pids_limit` gestartet, `compose refresh` → `docker inspect` zeigt 256, Datei gleich der von `install`, `/data/kept` unverändert, zweiter Lauf „is up to date“.
- `docs/installation.md` (Update: Vorher-Backup, Abbruch, Übersteuerung, Warnfälle, warum `systemctl start`, `compose refresh`, Handprüfungen), `docs/backup.md` (Vorher-Backup beim Paket-Update), `docs/supervisor.md` (Befehl, Abschnitt „Härtung nachziehen“, „Härtung“: nächstes Update **oder** `compose refresh`, Integrationstest).
Prüfungen: ./scripts/check – grün (Exit 0; Web übersprungen, weil im Worktree kein `web/node_modules`, Web unverändert). `TestIntegrationComposeRefresh` lief zusätzlich gegen den Docker des Hosts (Testbinary in `.cache/`, rootful mit `--allow-rootful`) – PASS; im `./scripts/check` (Go im Container ohne Docker) wird er wie die übrigen Integrationstests übersprungen. `./scripts/release 2026.11.90` (Testversion, Ausgabe in `dist/2026.11.90/`): lintian ohne Fehler/Warnungen, `check-units` ok (verify alle 7 Units, security 0,2 für beide Backup-Dienste); `dpkg-deb -I` zeigt `preinst`. Der erste Release-Lauf fand `command-with-path-in-maintainer-script` für `/usr/sbin/policy-rc.d` → zweiter Commit (Pfad über Variable `POLICY`).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Positivliste: Neben den zwei `start`-Aufrufen erlaubt sie in `preinst` auch `systemctl -q is-active vos-docker.service` (nur lesend). Die Spec verlangt die Prüfung „nur wenn `systemctl -q is-active vos-docker.service` gilt“, die Positivliste nennt aber nur die zwei Starts; ohne den dritten Eintrag wäre `preinst` nicht testbar grün.
- `forbiddenSystemctl` ist strenger als vorher: Nach einem erlaubten Aufruf darf nur noch Leerraum, ein Operator (`; & | ) \``) oder eine Umleitung folgen, kein weiteres Argument.
- Bei `policy-rc.d` 101 für beide Units gibt `preinst` trotzdem die Zeile „backing up before the update …“ aus, danach je Unit eine Warnung (der Test nimmt diesen Fall bei „keine Ausgabe auf stdout ohne Backup“ aus).
- `compose refresh` prüft wie `start` nicht, ob Docker rootless läuft; es nutzt nur Compose mit bestehender Datei.
- Ein angehaltenes Modul mit Stopp-Markierung eines abgebrochenen Backups gilt als „nicht laufend“ und bekommt nur die Datei; der nächste Backup-Lauf bzw. `start` startet es dann mit der neuen.
- `restoreCompose` schreibt erst die alte Datei zurück, dann (bei Netzänderung) `down` und `up` – Reihenfolge wie `rollbackUpdate`.
- Upgrade von einer Paketversion ganz ohne Backup-Units würde mit „Unit not found“ abbrechen (Übersteuerung nötig); laut Abnahme hatte schon 2026.10.1 beide Units, daher nicht abgefangen.

## Runde 2
Status: FERTIG
Commits: f255bc4 package: announce the pre-update backup only when one starts
Geändert:
- `packaging/maintscripts/preinst`: neue Funktion `announce` gibt „vereinos: backing up before the update …“ einmal aus, direkt vor dem ersten tatsächlich gestarteten `systemctl start`; startet keine Unit (z. B. `policy-rc.d` 101 für beide), warnt `preinst` „no backup unit was started; updating without a backup“.
- `packaging/packaging_test.go`: neues Muster `startEnd` für die zwei `start`-Einträge der Positivliste – wie `callEnd`, aber ohne einzelnes `&` (Hintergrund) und ohne einzelnes `|` (Pipe verdeckt den Exit-Code); `&&`, `||`, `;`, `)`, Backtick und Umleitungen bleiben erlaubt. Neue Fälle: `… service &` (1, wie gefordert), `… service & wait` (1), `… | cat` (1), `… && echo done` (0), `… >/dev/null 2>&1 || failed x` (0).
- `packaging/preinst_test.go`: „vos-docker not running“ erwartet jetzt die Ankündigung auf stdout; „policy-rc.d forbids“ erwartet die neue Warnung; die Ausnahme `tc.policy != 101` ist weg – die Prüfung „keine Ausgabe auf stdout“ gilt jetzt für jeden Fall ohne `start`-Aufruf.
- `docs/installation.md`: Ankündigung erscheint, sobald die erste Backup-Unit startet; Warnfall `policy-rc.d` nennt die zusätzliche Warnung, wenn keine Unit startet.
Prüfungen: ./scripts/check – grün (Exit 0, „all checks passed“), diesmal vollständig: vorher `pnpm install --frozen-lockfile --prefer-offline` in `web/`, Web-Typen und -Tests sowie shellcheck liefen, nichts übersprungen (Protokoll `.cache/check-r2.log`).
Review-Punkte:
- Security [niedrig] `callEnd` lässt `&` nach `start` zu – behoben (`startEnd`, Testfall `{"preinst", "systemctl start vos-core-backup.service &", 1}`); zusätzlich auch einzelne Pipe abgelehnt, da sie den Fehler genauso verschlucken würde.
- Code [niedrig] Ankündigung auch ohne gestartetes Backup – behoben (`announce`, Warnung, Test ohne Ausnahme).
- Code [niedrig] `is-active vos-docker.service` in der Positivliste – keine Änderung (Review: „keine Änderung nötig“; rein lesend, für die Spec-Bedingung nötig).
Hinweise für Reviewer:
- Die Hinweise aus Runde 1 zu `policy-rc.d` 101 (Ankündigung trotz keines Backups) und zu `&` in `forbiddenSystemctl` gelten nicht mehr.
- Für `is-active` und die allgemeinen Aufrufe gilt weiter `callEnd` (einzelnes `&`/`|` erlaubt); nur die beiden `start`-Einträge sind strenger.
