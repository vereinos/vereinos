## Runde 1
Status: FERTIG
Commits:
- 98aac30f1 restore: keep vos-core down after a failed rollback
- 2dfc9e72d packaging: match the aligned lock line of tmpfiles in check-units
- fb9369624 help: add page for restoring a backup in the browser
- 30ec19801 docs: restore in the browser, records entry and Debian acceptance
- 2d54a4f9c e2e: restore a core backup in the browser on the real core

### Ergebnis

| Aufgabe | Ergebnis |
| --- | --- |
| 1 E2E-Ablauf | `web/e2e/flows/core/backup-wiederherstellen.spec.ts`, grün in allen vier Projekten (Einzellauf 36 s gesamt; im vollen Lauf längstes Projekt 23 s inkl. Warten auf das erste); am echten Kern bis zum Auftrag (`requested`) |
| 2 Hilfeseite | `docs/hilfe/{de,en}/backup-wiederherstellen.md` (47 Zeilen), Links in Dialog, Ergebnis und Abschnitt umgestellt |
| 3 Doku | `docs/backup.md` („Im Browser“), `docs/datenschutz/backup.md`, Verarbeitungsverzeichnis `core_restore`, `docs/installation.md`, `docs/abnahme-debian-vm.md`, `docs/browserpruefung.md` |
| 4 Security-Low Etappe a | eigene Blockier-Markierung `/var/lib/vos-core-restore/blocked` mit Tests |
| 5 runuser/check-units | check-units im Release-Container (debian:13, systemd 257) grün, nachdem ein echter Fehler behoben war; runuser unter der Sandbox der Unit mit systemd als PID 1 geprüft: geht |

### Geändert
- `core/internal/restoreproto/restoreproto.go`: Konstante `BlockedFile`.
- `core/cmd/vos-upgrade/restore.go`, `restore_test.go`: nach gescheitertem Rückweg (`rollback_restore`) Markierung `blocked` schreiben; Handanleitung im Protokoll nennt `rm -f …/blocked`.
- `core/cmd/vos-core/restore_staged.go`, `restore_staged_test.go`: `checkRestorePhase` verweigert den Start bei `blocked`, auch ohne `inflight`.
- `packaging/check-units`: Muster für `/run/vos-core-upgrade.lock` an die ausgerichteten Spalten von `tmpfiles.conf` angepasst (vorher hätte `scripts/release` abgebrochen).
- `packaging/packaging_test.go`: neuer Test `TestCheckUnitsFindsTmpfiles` prüft jedes tmpfiles-Muster von check-units gegen die Datei (schlägt mit dem alten Muster fehl).
- `docs/hilfe/{de,en}/backup-wiederherstellen.md` neu, `docs/hilfe/{de,en}/backup.md` verweist darauf, `docs/hilfe/hilfe_test.go` kennt die Seite.
- `web/app/src/lib/help.ts`, `backup-restore-{dialog,result,section}.tsx`, `admin-backup-restore.test.tsx`: Hilfe-Links auf die neue Seite (`#identitaet`, `#probleme`), Abschnitt hat jetzt einen Hilfe-Link.
- `web/app/src/locales/{de,en}.json`: Vorschau-Warnung nennt gesperrte Zugänge, widerrufene Einladungen und Links für Gäste.
- `core/internal/records/records.go`, `records_test.go`: Eintrag `core_restore` (Staging, before-restore, Ergebnis, Protokolle; 7 Tage).
- `docs/backup.md`, `docs/datenschutz/backup.md`, `docs/installation.md`, `docs/abnahme-debian-vm.md`: Ablauf, Ergebniscodes inkl. `busy`, Folgen, Fristen, Prüfprotokoll, Startsperre, VM-Schritte.
- `scripts/browsercheck`: im Kernmodus `VOS_BACKUP_DIR=/data/backups`, zwei Wegwerf-Schlüsselpaare (`backup keygen`), Kern-Backup auf Anforderung der Einrichtung (`.core-backup-ask` → `docker exec … backup create`), Identitäten nur über die Umgebung an den Runner, Marker beim Aufräumen weg.
- `core/cmd/vos-testcore/browsercheck_test.go`: Docker-Stub kann keygen und den Helfer; Test prüft, dass die Identitäten nur über die Umgebung gehen und der Kern `VOS_BACKUP_DIR` bekommt.
- `web/e2e/src/{env,core,redact}.ts`, `report.test.ts`, `flows/core/setup.ts`: Umgebung, Marker, Schwärzen der Identitäten (`identityKeys`) mit Test, Einrichtung wartet auf das Backup.
- `web/e2e/flows/core/backup-wiederherstellen.spec.ts` neu; `web/e2e/flows/core/backup.spec.ts`: die Prüfung „kein Nur-am-Computer-Hinweis“ gilt nur außerhalb des Abschnitts Wiederherstellung (der ist jetzt im Browsercheck sichtbar).
- `docs/browserpruefung.md`: Einrichtungsschritt 5 und Tabellenzeile `core/backup-wiederherstellen`.

### Prüfungen
- `./scripts/check` – grün (Go, Fuzz, i18n, shellcheck, Oberfläche: 3418 Tests app u. a.).
- `./scripts/browsercheck --core --flow core/backup-wiederherstellen` – grün, 4/4.
- `./scripts/browsercheck --core` (voll) – grün, 208/208 (52 Abläufe × 4 Projekte, 328 Tests), 701 s. Ein erster voller Lauf war rot (`core/backup` „Backup: Stand“ am Handy, feste Reihenfolge der Desktop-Projekte im neuen Ablauf); beides behoben, siehe unten. Im Ausgabeordner keine Identität (grep `AGE-SECRET-KEY-PQ-1` leer).
- `packaging/check-units` im Release-Image `debian:13@sha256:4c25…` mit systemd 257.13 auf einem amd64-Paket dieses Worktrees: alle 17 Units `verify ok`; Exposure `vos-core-restore.service` 1.6 (vos-core 1.5, Grenze +0.4) – passt zur Tabelle in `docs/installation.md`.

### Entscheidung zur Startsperre (Aufgabe 4)
Eigene Markierung statt nur Doku-Notiz. Grund: Nach `rollback_failed` kann `data_dir` halb getauscht sein. Ohne Sperre startet systemd `vos-core` beim nächsten Neustart des Servers einfach auf diesem Stand – das ist genau der Datenverlust, den die Startsperre verhindern soll, und eine Doku-Notiz liest in dem Moment niemand. Die Markierung ist klein (eine leere Datei in `StateDir`, kein Auslöser der Path-Unit, kein neues Datenmodell, keine Migration), wird nur bei Code `rollback_restore` geschrieben und vom Kern vor allem anderen geprüft. Aufheben nur von Hand (`rm -f /var/lib/vos-core-restore/blocked`), wie in `docs/backup.md` und im Protokoll beschrieben. Tests: `TestCheckRestorePhase` (Fälle „rollback failed“, „rollback failed, state left“) und `TestRestoreFlows` (Markierung genau bei `rollback_restore`).

### Grenzen des E2E-Ablaufs
- Den Austausch macht der root-Dienst `vos-core-restore` (vos-upgrade, systemd); der Docker-Browsercheck hat ihn nicht. Der Ablauf geht bis zum Auftrag: `POST …/apply` mit frischer Passkey-Bestätigung, Fortschritt „Der Server übernimmt den Auftrag …“ mit fünf Schritten, Sitzung `requested`. Danach verwirft der Kern nach 60 s (`not_taken`); darauf wartet der Ablauf nicht.
- Eine Sitzung je Kern: Das Desktop-Projekt, das zuerst kommt, macht den Durchgang bis zur Vorschau und endet mit „Jetzt nicht“ (Sitzung auf dem Server weg); das zweite wartet höchstens 45 s darauf und erteilt den Auftrag. Eine feste Rollenverteilung (hell wartet auf dunkel) scheiterte im vollen Lauf, weil Playwright die Projekte in beliebiger Reihenfolge startet und `desktop-dunkel` Minuten später kam. Welches Projekt den Auftrag erteilt, hängt deshalb vom Lauf ab.
- Am Handy nur der Hinweis „nur am Computer“.
- Das Backup des Browserchecks hat weder Laufmarker noch `.sha256` (beides löscht das Skript, damit `core/backup` weiter „Noch keins“ sieht); die Wiederherstellung überspringt dann die Prüfsumme wie bei einem Backup ohne. Der Pfad mit Prüfsumme bleibt Go-Test.
- Nach dem Auftrag des zweiten Projekts zeigt die Seite Backup bis zu 60 min die Ergebniskarte `not_taken`; kein anderer Ablauf prüft sie.

### runuser unter NoNewPrivileges=yes (Aufgabe 5)
Im Container geprüft: debian:13 mit systemd 257 als PID 1 (privilegiert), Unit = `vos-core-restore.service` aus dem Worktree mit ersetztem `ExecStart`:
- `ExecStart=/usr/sbin/runuser -u vereinos -- /usr/bin/id` → `Result=success`, Ausgabe `uid=996(vereinos) gid=996(vereinos)`, pam_unix öffnet und schließt die Sitzung ohne Fehler.
- `ExecStart=/usr/sbin/runuser -u vereinos -- /usr/bin/touch /var/lib/vereinos/probe` → Datei gehört `vereinos:vereinos`.
`NoNewPrivileges` verbietet nur das Gewinnen von Rechten über setuid/Datei-Capabilities; runuser ist nicht setuid und gibt Rechte ab (`setgid`/`setuid` mit `CAP_SETUID`/`CAP_SETGID` im Bounding-Set), `@system-service` erlaubt diese Aufrufe.

#### Anleitung für den echten Test auf Debian 13 (VM, root)
Auch als Schritte in `docs/abnahme-debian-vm.md`, Abschnitt „Wiederherstellung im Browser“.
1. Paket installieren (`apt install ./vereinos_<version>_amd64.deb`), dann
   `systemctl is-enabled vos-core-restore.path` → `enabled`; `systemctl is-active vos-core-restore.path` → `active`;
   `stat -c '%a %U %G' /var/lib/vos-core-restore` → `750 root vereinos`.
2. runuser in der Sandbox:
   `systemd-run --wait --pipe -p NoNewPrivileges=yes -p ProtectSystem=strict -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_SETUID CAP_SETGID' -p SystemCallFilter=@system-service -p SystemCallArchitectures=native -p PrivateNetwork=yes runuser -u vereinos -- /usr/bin/id`
   → `uid=…(vereinos) gid=…(vereinos)`, `Finished with result: success`.
3. `systemd-analyze security vos-core-restore.service | tail -1` → `1.6 OK`.
4. Echter Durchgang: Backup-Schlüssel einrichten, `systemctl start vos-core-backup`, ein Mitglied anlegen und einen Zugang sperren, im Browser Verwaltung → Backup → „Backup wiederherstellen“: erst eine falsche Identität (Meldung „passt nicht“), dann die richtige, Vorschau, mit Passkey bestätigen. Erwartet: Ergebnis „Wiederhergestellt“, Mitglied weg, Zugang wieder offen; `cat /var/lib/vos-core-restore/result.json` → `"code":"ok"`; `ls /var/lib/vereinos/before-restore` vorhanden; Vorher-Backup in `/var/backups/vereinos/core`; `grep -rc AGE-SECRET-KEY /var/lib/vereinos /var/lib/vos-core-restore /var/log/journal 2>/dev/null | grep -v ':0$'` → keine Ausgabe; `vos-core audit verify` → ok.
5. Startsperre: `touch /var/lib/vos-core-restore/blocked && systemctl restart vos-core; systemctl status vos-core` → beendet mit Exit 2, Journal nennt die Handschritte; `rm /var/lib/vos-core-restore/blocked && systemctl start vos-core` → läuft.

### Review-Punkte
Runde 1, keine.

### Hinweise für Reviewer
- `scripts/browsercheck`: Die Identitäten liegen nur im Temp-Ordner `$secrets` und gehen per `-e NAME` (ohne Wert) an den Runner; der Reporter schwärzt sie (`identityKeys` in `redact.ts`). Im Ausgabeordner des Laufs steht kein `AGE-SECRET-KEY-PQ-1…` (geprüft mit grep).
- Der Kern-Container bekommt jetzt `VOS_BACKUP_DIR`; dadurch ist der Abschnitt „Backup wiederherstellen“ in allen Abläufen auf `/verwaltung/backup` sichtbar (vorher 404 → ausgeblendet). Nur `core/backup` „Backup: Stand“ musste angepasst werden.
- check-units-Fix betrifft das Release direkt: mit dem alten Muster bricht `scripts/release` an dieser Stelle ab.

Status: FERTIG

## Runde 2
Status: FERTIG
Commits: b315fb0ef restore: direct help links, no trace of the identities in e2e
Geändert:
- `web/app/src/components/backup-restore-dialog.tsx`: `HELP_FOR` trägt jetzt das Linkziel; `schema_too_new` führt direkt auf `/hilfe/kern-update` („So wird VereinOS aktualisiert“), `other_installation` weiter auf `#probleme`.
- `docs/hilfe/{de,en}/backup-wiederherstellen.md`: „Anderer Server“ sagt, was die betreuende Person tun kann (VereinOS neu einrichten oder das Backup nach der Anleitung einspielen, Link auf `docs/backup.md#kern`), ohne Serverbefehl; im Abschnitt Identität neu „Identität verloren?“ mit Link zu „Backup einrichten“; die Ergebniskarten wörtlich zitiert. Beide 49 Zeilen.
- `web/app/src/pages/admin-backup-restore.test.tsx`: Die Tabelle der Fehlercodes prüft jetzt auch das Ziel des Hilfe-Links je Code (kein Link, `kern-update`, `#probleme`); der Test zu `schema_too_new` prüft Ziel und Linktext.
- `web/e2e/flows/core/backup-wiederherstellen.spec.ts`: `test.use({ trace: 'off' })`, `retries: 0` fest für diese Datei, und im `finally` wird das Identitätsfeld geleert, bevor die Fixture nach einem roten Schritt den Fehler-Screenshot macht.
- `docs/browserpruefung.md`: Hinweis „ohne Trace, ohne Wiederholung, Feld vor dem Fehler-Screenshot geleert“.
Prüfungen: ./scripts/check – grün; `./scripts/browsercheck --core --flow core/backup-wiederherstellen` – grün 4/4 (längstes Projekt 11,5 s), im Ausgabeordner keine Identität (grep `AGE-SECRET-KEY-PQ-1` leer).
Review-Punkte:
- UX 1 (mittel): behoben (direkter Link auf kern-update; Absatz „Anderer Server“ ergänzt, Linktext passt jetzt).
- UX 2 (niedrig): behoben („Identität verloren?“ im Abschnitt `#identitaet`).
- UX 3 (niedrig): behoben (Kartentitel wörtlich; Codeberg-Link bleibt, wie vom Review als vertretbar bewertet).
- UX 4 (niedrig): nur zur Kenntnis, nichts zu tun.
- Security 1 (niedrig): behoben. Der Ablauf zeichnet keinen Trace auf, und das Feld wird vor dem Fehler-Screenshot geleert (der zeigte sonst die Identität in der Monospace-Textarea). Der Einmal-Code in `setup.ts` war schon abgedeckt: Die Einrichtung läuft seit jeher mit `test.use({ trace: 'off', screenshot: 'off', video: 'off' })`.
- Code 1 (niedrig): behoben, soweit es das Review verlangt: `test.describe.configure({ retries: 0 })` in der Datei, sodass ein Retry den Anspruch nicht erneut erhebt (global steht `retries: 0` schon in `playwright.config.ts`, jetzt hängt der Ablauf nicht mehr davon ab). Eine weitergehende, zeitunabhängige Kopplung (etwa per Sitzungsstatus) habe ich nicht gebaut: Das zweite Projekt wartet nur auf das Ende des ersten (5–12 s), und bricht das erste ab, ist der Lauf ohnehin rot.
- Code 2, 3 (niedrig): kein Handlungsbedarf laut Review.
Hinweise für Reviewer: `HELP_FOR` hat statt `section` jetzt `href`, damit ein Code auch auf eine andere Hilfeseite zeigen kann. Das Leeren des Felds im `finally` passiert nur, wenn es das Feld gibt (mit 2 s Zeitlimit), damit der grüne Weg nicht wartet.

Status: FERTIG
