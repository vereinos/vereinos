# Build: Supervisor – Backup für SQLite-Module

## Runde 1
Status: FERTIG
Commits: 204e878 Supervisor: back up and restore sqlite modules
(vorher `git merge main --no-edit`: bereits aktuell, kein Merge-Commit)

Geändert:
- `core/internal/supervisor/backup_sqlite.go` (neu): Cold Backup (`backupVolume`), Tar-Filter `filterVolume` (docker-cp-Strom bzw. `volume.tar`), `copyVolume`/`copyIntoVolume` über `io.Pipe`, `restoreVolume`/`replaceVolume`, Prüf-Handler `checkModuleEntry` für beide Arten.
- `core/internal/supervisor/backup.go`: `create <id>`/`--all` wählen den Weg über `backupState` (statt `postgresModule`, liest `storedDatabase`); `--all` nimmt SQLite-Module mit, auch angehaltene; `verify --identity` prüft den inneren Aufbau von `volume.tar`; `restore` hat `--recipients`/`--out-dir` und verzweigt zu `restoreVolume`; `removeStaleDumps` löscht auch `volume-*`; gemeinsame Hilfen `newBackupTarget` und `rotate`; **`startModule` wartete fest auf `db`** (`withDB=true`) – jetzt nur bei `postgres`, sonst lief jeder Neustart eines SQLite-Moduls in die Zeitüberschreitung.
- `core/internal/supervisor/docker.go`: nur ergänzt – Interface + CLI `ComposeCreate` (`up --no-start --no-build`), `CopyFrom` (`cp -- c:/data -`), `CopyTo` (`cp -a -- - c:/data`), Hilfsfunktion `stream` mit `*ExecError` (stderr von docker nicht in der Meldung, da er Dateinamen aus dem Volume nennen kann).
- `core/internal/supervisor/supervisor_test.go`: Fake nur ergänzt – `seq` (Reihenfolge ändernder Aufrufe), `stopped`/`stopIgnored`, `volumeTar`/`copyFrom`, `copied`/`copyTo`, `createErr`, `afterUp`; `ComposeCreate`, `CopyFrom`, `CopyTo`.
- `core/internal/supervisor/backup_sqlite_test.go` (neu): Kriterien 1–12 tabellengetrieben, Filter-Tests, CLI-Argumente.
- `core/internal/supervisor/integration_backup_sqlite_test.go` (neu): Kriterium 13.
- `core/internal/supervisor/backup_test.go`, `backup_all_test.go`: Erwartungen angepasst (SQLite nicht mehr „not supported yet“; PG-Backup auf SQLite-Modul jetzt Exit 2 mit eigener Meldung; `restore`-Helfer gibt `--recipients`/`--out-dir` mit).
- `docs/backup.md`, `docs/supervisor.md` (Backup-Abschnitt, dazu Synopsis von `restore`, Zeile `backup-tmp/` im Zustandsordner, Absatz Integrationstests), `docs/datenschutz/backup.md`.

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, alle Tests, Manifeste, shellcheck per Docker; web übersprungen, kein pnpm).
- Windows: `docker run -e GOOS=windows … golang:1-alpine go build ./... && go vet ./core/internal/supervisor/ && go test -c ./core/internal/supervisor/` – grün.
- Integration (Kriterium 13), Testbinary im Docker-Image gebaut, auf dem Host gegen Docker 29.1.3 (rootful) ausgeführt: `TestIntegrationBackupSQLite` PASS; zur Kontrolle auch `TestIntegrationBackup` (PostgreSQL) und `TestIntegrationDocker` PASS. Danach keine Container, Volumes, Netze oder Images `*it-*` übrig.

Ergebnis der zwei ungeprüften Annahmen (beide bestätigt, kein Umbau nötig):
1. `docker cp -a - <c>:/data` in einen nur mit `compose up --no-start` angelegten Container mit read-only Root funktioniert (Ziel liegt im Volume, Docker erlaubt das trotz `ReadonlyRootfs`). Alles in `/data` gehört danach `65532:65532`, das setuid-Bit ist weg, der Symlink fehlt.
2. Das neue Volume wird beim Anlegen aus dem Image befüllt: `/data` selbst gehört wieder `65532`, das Modul kann nach dem Restore schreiben. Folge (dokumentiert): Dateien, die das Image in `/data` mitbringt (im Test `seed`), sind nach dem Restore wieder da, auch wenn das Modul sie vor dem Backup gelöscht hatte.
Nicht geprüft: rootless Docker (hier nur rootful verfügbar).

Review-Punkte: – (Runde 1)

Abweichungen von der Spec, begründet:
- **Neustart nach der Kopie über `ComposeUpService(<id>)` + Warten statt `startModule`.** `startModule` ruft für Module mit Ingress `ensureRelayDir`, und das macht `chmod` auf `/run/vereinos-supervisor/…`. Die Unit `vos-supervisor-backup.service` hat `ProtectSystem=strict` ohne diesen Pfad in `ReadWritePaths` → `EROFS`, das Modul bliebe nach dem nächtlichen Backup aus. Angehalten wird nur der Dienst `<id>`, das Relay läuft weiter; also startet `startService` auch nur diesen Dienst (`compose up -d --no-build --no-deps <id>`) und wartet, bis er läuft. Am Ende des Restores (nach `compose down`) bleibt es bei `startModule`, das läuft von Hand ohne Sandbox. Im Fake erscheint dieser Aufruf als `up <id>`.
- **Strengere Prüfung von `volume.tar`:** zusätzlich zu den Spec-Fällen muss jeder Ordner vor seinem Inhalt stehen (sonst legt docker cp fehlende Elternordner als root an), keine Sparse-Dateien, kein Eintrag `.`. Der Filter beim Erstellen wendet dieselben Regeln an, also besteht jedes selbst erstellte Backup die Prüfung. Im docker-cp-Strom muss der erste Eintrag `data/` sein.
- **Fehler nach `VolumeRemove` immer Exit 1**, auch wenn der zweite Lesedurchgang eine Beschädigung findet (Ursache mit `%v` statt `%w`, sonst Exit 3). Ein Fehler von `VolumeRemove` selbst zählt vorsichtshalber schon als „danach“ (das Volume könnte teilweise gelöscht sein).
- `--recipients`/`--out-dir` von `restore` werden nur bei SQLite-Modulen gelesen/geprüft; beim PostgreSQL-Restore bleiben sie ohne Wirkung (sonst bräuchten bestehende PG-Restores plötzlich eine Empfängerdatei).
- Text der Sicherheitsabfrage „replaces the database“ → „replaces the data“ (gilt jetzt für beide Arten).
- Log: `deleted_old` steht nicht mehr in „backup written“, sondern in einer eigenen Zeile „old backups deleted“ (nur wenn etwas gelöscht wurde), weil die Rotation jetzt in `rotate` für beide Arten liegt.

Hinweise für Reviewer:
- Datenschutz: Fehlermeldungen des Filters nennen Einträge nur mit Nummer; `docker cp`-stderr landet nur in `ExecError.Stderr`, nie in Meldung oder Log (Tests mit `mitglied-erika.txt` für Erfolg, `docker cp`-Fehler, CopyTo-Fehler und kaputte `volume.tar`).
- Abbruch-Logik in `copyVolume`/`copyIntoVolume`: Wer zuerst scheitert (docker cp oder Filter), bestimmt die Meldung (`errReader` bzw. `writeError`); beide Seiten der Pipe werden geschlossen, damit nichts hängen bleibt.
- `backupVolume` startet ein vorher laufendes Modul bei jedem Fehler wieder (deferred, mit `context.WithoutCancel`); im Restore-Modus (`restart=false`) bleibt es nur nach Erfolg aus.
- Bekannte Randfälle: (a) Hat ein Ingress-Modul gar keinen Container, ruft `createContainer` `ensureRelayDir` – unter der Backup-Unit kann das mit `EROFS` scheitern (dann Fehler für dieses Modul, nichts verändert). (b) Vorher-Backup und eingespieltes Backup in derselben Sekunde im selben Ordner → `backup.Create` verweigert („exists already“), Restore endet vor jeder Änderung. (c) `verify` öffnet die SQLite-Datenbank nicht (keine `integrity_check`), prüft nur den Aufbau.
- `docs/installation.md` (Protokoll eines Tests vom 2026-10-26, „chor übersprungen“) habe ich als historischen Befund nicht geändert.
- Nicht angefasst: `modules/chat`, `modules/imkerei`, `scripts/check`, Units/Timer.

Status: OK

## Runde 2
Status: FERTIG
Commits: 6e9e861 Supervisor: restart modules a killed sqlite backup left stopped
(vorher `git merge main --no-edit`: bereits aktuell, kein Merge-Commit)

Geändert:
- `core/internal/supervisor/backup_sqlite.go`: Markierung `backup-tmp/stopped-<id>` (`0600`, Inhalt: Zeitpunkt) mit `markStopped`/`stopMarked`/`clearStopMark`; `backupVolume` legt sie vor `stopService` an und löscht sie nach erfolgreichem Neustart (scheitert der Neustart, bleibt sie für den nächsten Lauf); `restartIfLeftStopped` (ein Modul, Sperre beim Aufrufer) und `restartLeftStopped` (alle Markierungen, nimmt selbst die Sperre, für `serve`); `restoreVolume`: Markierung zeigt „lief vorher“, wird vor `ComposeDown` gelöscht, Fehlerzweig startet nur ein vorher laufendes Modul; Ausgabe zum Vorher-Backup je nach Zielordner.
- `core/internal/supervisor/backup.go`: `backupTarget.rotated` (Zielordner = Ordner, den `create` ohne `--out-dir` nimmt, also `VOS_BACKUP_DIR` bzw. `/var/backups/vereinos/modules`); `backupModule` ruft für SQLite-Module vor dem Backup `restartIfLeftStopped` – ein Fehler hält das Backup nicht auf, der Lauf endet aber mit Exit 1.
- `core/internal/supervisor/serve.go`: `restartLeftStopped` beim Start, vor `restoreRelays` (damit das Relay eines wieder gestarteten Moduls mit hochkommt).
- `core/internal/supervisor/supervisor.go`: `stop` und `removeModule` löschen die Markierung (absichtlich angehalten bzw. entfernt).
- `core/internal/supervisor/backup_sqlite_test.go`: Punkt 1 (`UpTimeout` im Fall „compose create“); neue Tests `TestSQLiteBackupStopMark` (Markierung während des Anhaltens da und `0600`; nächster Lauf startet wieder mit `warn`; läuft schon → nur Markierung weg; Start scheitert → Exit 1, Backup trotzdem geschrieben, Markierung bleibt; nach `stop` kein Start), `TestServeRestartsModulesLeftStopped` (inkl. Markierung eines nicht installierten Moduls), `TestRemoveClearsStopMark`, `TestSQLiteRestoreBeforeBackupDirectory` (anderer Ordner / `VOS_BACKUP_DIR` / `--out-dir` = `VOS_BACKUP_DIR`), `TestSQLiteRestoreFailsBeforeChange` um zwei Fälle „Modul war angehalten“ erweitert; `TestSQLiteBackupCreateFails` prüft, dass nur bei „only the start fails“ die Markierung bleibt. `assertClean` (backup-tmp leer) bleibt streng und deckt damit ab, dass Erfolg, Restore und Fehler nach `VolumeRemove` keine Markierung hinterlassen.
- `docs/backup.md`, `docs/supervisor.md`, `docs/datenschutz/backup.md`: Markierung und Verhalten nach hartem Abbruch, `stop`/`remove`, Restore-Fehlerzweig, Vorher-Backup außerhalb des Standard-Zielordners (Löschpflicht statt Rotationsversprechen).

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, alle Tests, Manifeste, shellcheck; web übersprungen, kein pnpm).
- `go test -race` im Image `golang:1` (Debian, `CGO_ENABLED=1`): `./core/internal/supervisor/...` mit `-short -count=3` grün, ohne `-short` `-count=2` grün (Integrationstests ohne Docker im Container übersprungen), dazu `TestCLICopyArguments|TestSQLiteBackupStopMark|TestServeRestartsModulesLeftStopped` `-count=10` grün.
- Windows: `GOOS=windows go vet` und `go test -c` für `core/internal/supervisor` – grün.

Review-Punkte:
- Code 1 [mittel] `TestCLICopyArguments` „compose create“: behoben, `c.UpTimeout = 10 * time.Second` wie in `TestCLIParsesOutput`; mit `-race` mehrfach grün (s. o.).
- Code 2 [niedrig] `restoreVolume`, Fehlerzweig `ComposeDown`: behoben. Ob das Modul vorher lief, zeigt die Markierung (die `backupVolume` nur bei laufendem Modul anlegt; eine liegengebliebene Markierung zählt ebenfalls als „sollte laufen“). Vorher angehalten → bleibt aus, Meldung „the module was stopped before and stays stopped“. Test: zwei neue Fälle in `TestSQLiteRestoreFailsBeforeChange`.
- Code 3 [niedrig] `createContainer`/`ensureRelayDir` unter der Backup-Unit: laut Review kein Änderungsbedarf, unverändert.
- Security 1 [niedrig] Modul bleibt nach hartem Abbruch aus: behoben wie vorgeschlagen (Markierung `backup-tmp/stopped-<id>`, `0600`; `create`/`--all` und `serve` beim Start starten wieder, `warn` im Log). Zusätzlich löschen `stop` und `remove` die Markierung, damit eine Markierung ein absichtlich angehaltenes Modul nicht später wieder startet. Im Restore wird die Markierung vor `compose down` gelöscht, damit nach einem harten Abbruch nach `volume rm` niemand das Modul mit leerem Volume startet.
- Security 2 [niedrig] Vorher-Backup in abweichendem `--out-dir`: behoben. Weicht der Zielordner von dem ab, den `create` ohne `--out-dir` nimmt (`VOS_BACKUP_DIR`, sonst `/var/backups/vereinos/modules`), lautet die Ausgabe „… The nightly backups do not delete anything in that directory: delete the file once you no longer need it.“; Doku (Datenschutz und `docs/backup.md`) eingeschränkt. Test `TestSQLiteRestoreBeforeBackupDirectory`.

Hinweise für Reviewer:
- Nach einem harten Abbruch bleibt wie bisher auch die Sperrdatei liegen; der nächste Lauf startet erst, wenn die Administration sie entfernt hat (bestehendes Verhalten, in `docs/backup.md` erwähnt). `serve` überspringt bei belegter Sperre mit `warn`, dann startet der nächste Backup-Lauf oder `vos-supervisor start <id>` das Modul.
- Neustart über `startService` (`compose up -d --no-deps <id>`), wie nach dem Backup, damit er auch unter der Sandbox der Backup-Unit geht; das Relay lief weiter bzw. holt `restoreRelays` danach in `serve`.
- „rotated“ vergleicht mit `VOS_BACKUP_DIR` der aufrufenden Shell. Setzt die Administration `VOS_BACKUP_DIR` nur per Drop-in in der Unit, nicht in ihrer Shell, und gibt beim Restore `--out-dir <derselbe Ordner>` an, steht die (vorsichtigere) Löschaufforderung, obwohl der Timer dort rotiert – bewusst in diese Richtung gewählt.
- Scheitert im Restore-Fehlerzweig auch `startModule`, ist die Markierung schon weg; die Meldung nennt den Fehler direkt (interaktiver Lauf), kein späterer Automatik-Neustart.

Status: OK
