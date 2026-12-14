## Runde 1
Status: FERTIG
Commits: d7e1d8f supervisor: pin catalog images by digest, add module update
Geändert:
- `packaging/module-images.json` (neu, `{}`): zentrale Pin-Datei; noch kein Modul-Image ist eingetragen, weil im Worktree kein veröffentlichter Digest nachprüfbar war („solange ein Image fehlt, fehlt sein Eintrag“).
- `packaging/write-catalog` (neu): schreibt `catalog/<id>/module.json` und für eingetragene Module `image.json` (`0644`), bricht bei Versionsabweichung, unbekannter ID oder falscher Zeilenform ab; POSIX-sh ohne JSON-Parser (debian:13 hat weder jq noch Python).
- `packaging/build-deb`: ruft `write-catalog` statt der eigenen Schleife auf; `scripts/check`: `write-catalog` in die shellcheck-Liste.
- `packaging/pins_test.go` (neu): Wächter (gültiges JSON, keine unbekannten Felder, ID ist Modul, Version = Manifest, Digest-Format, kanonische Form, die `write-catalog` liest) plus Tests, die `write-catalog` wirklich ausführen (nur eingetragene Module bekommen `image.json`; Abbruch bei Version/ID/Form; Lauf über das echte Repository; `build-deb` ruft das Skript).
- `core/internal/supervisor/catalog.go`: `image.json` mit denselben Prüfungen wie `module.json` (kein Symlink, Eigentümer, Rechte, ≤ 4 KiB), strikt geparst; `catalogEntry.pin`; Probleme als `image.json: …` ins Log, nie Inhalt.
- `supervisor.go`: `install --catalog-id <id> [--catalog]`, `fetchImage` (Pull per `<image>@<digest>`, Repo-Digest-Prüfung → `digest_mismatch`), `not_pinned` vor Lock und Docker, `update_not_supported`-Texte nennen `vos-supervisor update <id>`, `start` lehnt bei `update.json` ab, `list` zeigt `updating`, Hilfe-Text, `Env.SettleTime`.
- `update.go` (neu): Befehl `update <id>` und `--rollback` (Ablauf 1–9 der Spec), `consentChanges`, `updatedCompose` (alte compose.json mit neuem Image/Grenzen/Version, Relay/Anmeldung/DB bleiben), `checkSettled` (10 s, `restarting`, `RestartCount`), `rollbackUpdate`.
- `docker.go`: neue Methode `RestartCount` (`docker container inspect --format {{.RestartCount}} -- <name>`).
- `backup.go`, `backup_sqlite.go`: pg_dump-Teil als `dumpDatabase` herausgelöst (Update braucht ihn ohne eigenes Lock und ohne Rotation); `backup create` lehnt bei `update.json` ab; `serve` startet ein Modul mit `update.json` beim Start nicht wieder.
- `state.go`: `updated_at` (omitzero); `remove` löscht `previous/` und `update.json` mit.
- `codes.go`, `core/internal/modules/jobs.go`, `web/app/src/lib/modules.ts`, `de.json`/`en.json`: neue Codes `not_pinned`, `digest_mismatch` mit Texten; `update_not_supported`-Text angepasst.
- `jobs.go` (serve): Install-Auftrag mit `fromCatalog` und Pin des Eintrags.
- Tests: `update_test.go` (neu), `catalog_unix_test.go` (neu, fremder Eigentümer über gefälschte `Stat_t`), `integration_update_test.go` (neu, echtes Docker), Fake um `RestartCount`, `imageStates`, `"stop"` in `seq` erweitert; Serve-Tests nutzen `pinnedCatalogDir` (sonst `not_pinned`).
- Doku: `docs/supervisor.md` (Befehle, Optionen, install-Schritte, Abschnitt „Update“, Katalog/Pin, Job-Codes, Zustandsordner, Exit-Codes), `docs/installation.md` (Satz zu #20), `CONTRIBUTING.md` („Modul-Image festlegen“).
Prüfungen: ./scripts/check – grün (nach `pnpm install --frozen-lockfile` in web/). Zusätzlich `TestIntegrationUpdate` mit echtem Docker auf dem Host gelaufen (Testbinary aus `go-run go test -c`, Log in `.cache/integration-update.log`): PASS in 16 s, nur eigene Ressourcen `it-<zufall>`, danach aufgeräumt.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Akzeptanzkriterien → Tests: 1 `TestReadCatalogPin` + `TestCatalogOwnerProblem`; 2/3 `TestInstallFromCatalogPulls` (auch Job-Code über `installFromManifest`); 4 `TestCheckPins`, `TestWriteCatalog*` (in `pins_test.go`, nicht `packaging_test.go`: eigene Datei neben dem Wächter, gleiches Paket); 5/6 `TestUpdateRefused` (je Fall: kein Pull, kein Compose, kein Exec, kein Backup, Dateien unverändert); 7 `TestUpdateSuccess` (Reihenfolge über Fake-Hooks: Pull vor Backup, Backup vor previous/+Markierung, beides vor compose up; dann RestartCount vorher/nachher); 8 `TestUpdateFails` (auch Neustart-Zähler, Stopp nach dem Start, SIGTERM während des Updates); 9 `TestUpdateInterrupted`, `TestUpdateRollbackFails`; 10 `TestIntegrationUpdate`.
- Abweichung von der Spec beim Restore-Befehl: ausgegeben wird `vos-supervisor backup restore <datei> --identity - --yes`. Ohne `--yes` lehnt `backup restore` mit `--identity -` ab (stdin trägt die Identität und kann nicht bestätigen), der Befehl aus der Spec würde also nie funktionieren.
- Bei `postgres` startet der Rückweg nur den Dienst `db` (Modul bleibt aus), weil `backup restore` eine laufende, gesunde Datenbank braucht. Bei `sqlite` bleibt alles aus (restore arbeitet am gestoppten Container).
- Neue `compose.json` wird aus der alten abgeleitet statt mit `Compose()` neu erzeugt: Relay-Port, Socket-Ordner und Anmeldung (Secret-Datei, Rev, URLs) müssten sonst rekonstruiert werden. `TestUpdatedCompose` zeigt für sqlite/postgres/ohne DB/Relay+Anmeldung/Relay über TCP, dass das Ergebnis byte-gleich mit `Compose()` der neuen Version ist. Folge: Härtungsänderungen eines neueren Supervisors kommen erst mit einer Neuinstallation in ältere compose.json.
- `consentChanges` lehnt außer den genannten Feldern auch geänderte `provides` und `image` ab („Nur resources und name dürfen sich ändern“). Das kann reale Updates mit neuen Rechten/Benachrichtigungsarten blockieren, bis 20b die Zustimmung bringt.
- sqlite: Vorher-Backup mit `restart=false`, das Modul bleibt also ab dem Backup aus (keine Änderung geht verloren); die Stopp-Markierung wird gelöscht, sobald `update.json` steht. postgres: `pg_dump` bei laufendem Modul (Änderungen zwischen Dump und `compose up` sind beim Restore weg, wie bei jedem Backup).
- `update --rollback` endet mit Exit-Code 0, wenn der Rückweg gelang (auch mit Datenbank, dann mit Restore-Hinweis); das fehlgeschlagene `update` selbst mit 1.
- Ein abgebrochenes Update blockiert auch `backup create` (und damit das nächtliche `--all` für dieses Modul, als „failed“): sonst würde das sqlite-Backup das halb aktualisierte Modul wieder starten. `remove` bleibt erlaubt und löscht `previous/` und `update.json`.
- Der Pin wirkt auch auf den Job-Code bei `--manifest --digest` (`digest_mismatch` statt Code-los); dort wird wie bisher der Tag gezogen.
- `write-catalog` liest `version` aus `module.json` über die Zeile `  "version": "…",` (zwei Leerzeichen, oberste Ebene). Beide Module halten das ein; `TestWriteCatalog` deckt ein verschachteltes `"version"` ab.

## Runde 2 (Kleinkram)
Status: FERTIG
Commits: f6d7487 supervisor: keep restore pending after rolling back a DB update
Geändert:
- `core/internal/supervisor/update.go`: `updateMarker.Phase` (`restore_pending`); der Rückweg eines Moduls mit Datenbank löscht `update.json` nicht mehr, sondern schreibt sie mit `phase: "restore_pending"` neu (Pfad des echten Vorher-Backups bleibt drin); `refuseWhileUpdating` liest die Markierung und nennt bei „Restore ausstehend“ den Restore-Befehl statt `--rollback`; `update --rollback` wiederholt in diesem Zustand nur Hinweis und `db`-Start (Exit 0); `checkPendingRestore`/`clearPendingRestore`; Restore-Hinweis ohne die überflüssige Zeile `start` (Restore startet das Modul selbst); `consent`-Meldung in klaren Worten.
- `backup.go`: `backup restore` lehnt bei abgebrochenem Update (ohne `phase`) mit dem `--rollback`-Hinweis ab; bei `restore_pending` nur das Backup aus `update.json` (gleiche Datei, `os.SameFile`) oder eines von vor dem Update-Beginn, sonst Exit 2 mit dem richtigen Befehl; nach Erfolg (postgres und sqlite) wird die Markierung gelöscht.
- `supervisor.go`: `list` zeigt `restore pending`, loggt eine unlesbare Markierung (nur ID und Fehler mit Pfad, kein Inhalt) und zeigt dann `updating`; Hilfe-Text zu `update`.
- `backup_sqlite.go`: Log-Text beim Start von `serve` neutral (gilt für beide Phasen).
- `web/app/src/locales/de.json`/`en.json`: `update_not_supported` ohne Server-Befehl: Updates spielt bisher die Person ein, die den Server betreut; über die Oberfläche kommen sie später.
- `update_test.go`: neuer `TestUpdateRestorePending` (sqlite/postgres: start/install/update/backup create lehnen ab und nennen den Befehl, ohne Docker; `list`; erneutes `--rollback`; Kopie des Backups abgelehnt; echter Restore hebt den Zustand auf, danach `start` ok), `TestRestoreWhileUpdateInterrupted`; `TestUpdateFails`/`TestUpdateInterrupted` prüfen die Markierung je nach Datenbank. `integration_update_test.go`: Markierung nach dem Rückweg, `start` abgelehnt, nach dem Restore weg.
- `docs/supervisor.md`: Schritt 10 und neuer Absatz „Restore ausstehend“ (inkl. Ausweg bei verlorenem Backup: `remove`, dann bewusste Neuinstallation), Querverweise bei `install`/`start`, Zustandsordner, Job-Code-Text, `consent`-Text.
Prüfungen: ./scripts/check – grün (Log `.cache/check-r2.log`). `TestIntegrationUpdate` mit echtem Docker auf dem Host: PASS in 16 s (`.cache/integration-update-r2.log`), eigene Ressourcen `it-<zufall>`, aufgeräumt.
Review-Punkte:
- Security 1 (Restore ausstehend): behoben. Aufgehoben wird der Zustand nur durch erfolgreiches `backup restore` (das Einfachste und Sicherste); `remove` löscht ihn wie bisher mit. Kein `start --force`: eine eigene Abkürzung, die die alte Version auf migrierten Daten startet, wäre genau das, was der Befund verhindern will; der bewusste Weg ist dokumentiert.
- Code 1 (Lesefehler in `list`): behoben, `log.Warn` ohne Inhalt.
- Code 2 (`provides`/`image` in `consentChanges`): bewusst unverändert (Befund verlangt keine Änderung).
- UX 1 (`update_not_supported`): behoben. UX 2 (`consent`): behoben („needs the approval of the administration in the web interface, which is not available yet; until then version X stays as it is“). UX 3: kein Änderungsbedarf laut Review.
Hinweise für Reviewer:
- Markierungen aus Runde 1 ohne `phase` gelten als abgebrochenes Update (rückwärtskompatibel).
- Die Altersregel in `checkPendingRestore` nutzt `CreatedAt` aus dem Backup-Manifest gegen `StartedAt` der Markierung; das Vorher-Backup selbst ist jünger als `StartedAt` und geht über `os.SameFile`. Eine Kopie des Vorher-Backups an anderem Ort wird abgelehnt (bewusst streng; die Meldung nennt den Pfad der richtigen Datei).
- `backup restore` bei `sqlite` legt vorher wie immer ein Backup der aktuellen (ggf. migrierten) Daten an; dieses ist jünger als das Update und würde bei weiter ausstehendem Restore abgelehnt – so kann es nicht mit dem Vorher-Backup verwechselt werden.

## Runde 3
Status: FERTIG
Commits: b4d5677 supervisor: keep module stopped when a pending restore fails
Geändert:
- `core/internal/supervisor/backup.go`: Scheitert `restoreDatabase` bei ausstehendem Restore (`mk != nil`), wird nur `<name>_restore` gelöscht, `startModule` entfällt (nur `db` läuft weiter); die Meldung sagt, dass das Modul ausbleibt, und nennt `mk.restoreCommand()`. `restoreVolume` bekommt `mk` mit.
- `core/internal/supervisor/backup_sqlite.go`: `restoreVolume(…, mk)`: Bei ausstehendem Restore startet der Fehlerweg nach `clearStopMark`/`compose down` das Modul nie, auch wenn eine Stopp-Markierung da war; nach entferntem Volume nennt die Meldung den Restore-Befehl aus `update.json` statt des Sicherheits-Backups (das `checkPendingRestore` ohnehin ablehnen würde, weil es jünger als das Update ist).
- `core/internal/supervisor/update_test.go`: neuer `TestRestorePendingFails` (postgres: `pg_restore` scheitert; sqlite: `compose down` scheitert bzw. `volume rm` scheitert, jeweils mit gesetzter Stopp-Markierung) – Exit 1, kein `up`/`up imkerei` in `seq`, Markierung bleibt mit gleichem Backup, Meldung nennt den Befehl; bei postgres wird `DROP DATABASE IF EXISTS "imkerei_restore"` ausgeführt. Ohne den Fix schlägt der Test fehl (geprüft).
- `docs/supervisor.md`: Absatz „Restore ausstehend“ um den gescheiterten Restore ergänzt.
Prüfungen: ./scripts/check – grün (`.cache/check-r3.log`). `TestIntegrationUpdate` mit echtem Docker auf dem Host: PASS in 16 s (`.cache/integration-update-r3.log`), nur eigene Ressourcen `it-<zufall>`, keine Reste.
Review-Punkte:
- Security 2 Befund 1 (mittel, Postgres-Restore startet Modul): behoben wie verlangt.
- Andere Fehlerwege von `backupRestore` bei ausstehendem Restore geprüft: Alle Fehler vor `ComposeStopService` (postgres) bzw. vor dem Sicherheits-Backup (sqlite) ändern nichts und starten nichts. `startModule` nach erfolgreichem Restore: scheitert der Start, bleibt die Markierung (so in Runde 2), der Restore ist wiederholbar. sqlite `compose down`-Fehler und Fehler nach entferntem Volume: jetzt nie ein Start bei `mk != nil` (s. o.). Verbleibender Weg: Scheitert das Sicherheits-Backup vor dem sqlite-Restore, startet `backupVolume` das Modul nur dann wieder, wenn es bei Beginn lief – im Zustand „Restore ausstehend“ läuft es nicht (`start` ist gesperrt), es sei denn, jemand hat es mit Docker von Hand gestartet; dann stellt der Fehlerweg nur den Zustand von vorher wieder her. Bewusst nicht geändert, weil `backupVolume` auch für normale Backups gilt.
Hinweise für Reviewer:
- Die Meldung bei postgres lautet „restore of module <id> failed; its database is unchanged: <Ursache>. The module stays stopped until the backup from before the update is restored: vos-supervisor backup restore <datei> --identity - --yes“, ggf. plus Fehler beim Löschen von `_restore`.
