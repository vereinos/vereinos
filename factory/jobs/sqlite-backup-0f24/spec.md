# Supervisor: Backup und Wiederherstellung für SQLite-Module

## Ziel
Module mit `database: "sqlite"` (bald Chat und Imkerei) legen alles in ihr Volume `vos-mod-<id>-data`: SQLite-Datei samt `-wal`/`-shm` und Dateien daneben, etwa die Anhänge des Chats. Heute bricht `vos-supervisor backup create` bei ihnen mit „not supported yet“ ab, und der nächtliche Timer überspringt sie. Danach sichert der Supervisor das ganze Volume konsistent, verschlüsselt mit age wie die PostgreSQL-Module, und kann es prüfen und wiederherstellen.

## Umfang
**Entscheidung: kurz anhalten und kopieren („cold backup“ wie beim Home Assistant Supervisor).** Der Dienst `<id>` wird angehalten, `/data` wird mit `docker cp` aus dem angehaltenen Container gelesen, danach startet der Dienst wieder. Begründung:
- `VACUUM INTO` oder die Online-Backup-API brauchen ein `sqlite3` im Container. Die Modul-Images sind distroless und haben keins.
- Der Supervisor darf fremde Datenbanken nicht selbst öffnen (Architektur 5, docs/supervisor.md). Zudem kennt er unter rootless Docker den Host-Pfad des Volumes nicht.
- Ein Online-Schnappschuss der Datenbank wäre nicht konsistent zu den Anhängen daneben.
- Ein angehaltener Dienst hat Datenbank, WAL und Anhänge in einem gemeinsamen Stand. Auch nach `SIGKILL` beim Stoppen ist die Kopie absturzkonsistent, und SQLite spielt das WAL beim Öffnen nach.
- Es braucht kein Hilfs-Image, keinen Pull und keine neue Lieferkette.
- Nachteil: Das Modul fällt nachts für die Dauer der lokalen Kopie aus (5 GB Chat-Höchstmenge: etwa eine Minute). Verschlüsselt wird erst nach dem Neustart.

Dateien und Bausteine:
- **`core/internal/supervisor/docker.go`** bekommt neue Methoden im Interface `Docker`, in `CLI` und im Test-Fake:
  - `CopyFrom(ctx, container, path, w, timeout)` = `docker cp <c>:/data -`
  - `CopyTo(ctx, container, path, r, timeout)` = `docker cp -a - <c>:/data`
  - `ComposeCreate(ctx, project, file)` = `compose up --no-start --no-build`
  Den Container des Dienstes liefert `ComposePS`. Gibt es ihn nicht („not created“), legt `ComposeCreate` ihn an, ohne ihn zu starten.
- **`core/internal/supervisor/backup_sqlite.go`** (neu) mit `create` für ein SQLite-Modul:
  1. Sperrdatei nehmen, Reste in `backup-tmp/` löschen (`dump-*` und neu `volume-*`).
  2. Läuft der Dienst `<id>`: `ComposeStopService`, danach prüfen, dass er wirklich steht.
  3. `CopyFrom` in eine Datei `backup-tmp/volume-*` (`0600`) schreiben, Zeitlimit 30 min. Dabei normalisiert ein Go-Filter mit `archive/tar` den Strom: Präfix `data/` weg, nur Ordner und reguläre Dateien, Besitzer `65532:65532`, Modus `& 0o777`. Symlinks und Sondertypen werden übersprungen, im Log steht nur ihre Anzahl `warn`.
  4. War der Dienst vorher an: `startModule` (wie bisher, wartet). Das Aufräumen läuft mit `context.WithoutCancel`, also auch nach `SIGTERM`.
  5. `backup.Create` mit Eintrag `volume.tar` (statt `database.pgdump`), danach Rotation. Den Temp-Datei-Weg gibt es schon, er wird immer gelöscht.
  Ein Modul, das vorher angehalten war, wird gesichert und bleibt aus.
- **`backup.go`**:
  - `create <id>` und `--all` wählen den Weg nach dem Feld `database` des gespeicherten `module.json` (`storedDatabase`).
  - `--all` sichert SQLite-Module, auch angehaltene. „not supported yet“ entfällt, außer für Module ohne Datenbank (weiter Log `info` und übersprungen).
- **`verify --identity`** prüft bei einem Eintrag `volume.tar` auch den inneren Aufbau. Ungültig sind: Typen außer Ordner/Datei, Namen ohne `fs.ValidPath`, Duplikate, eine Datei unter einer Datei. Das ergibt Exit 3.
- **`restore`** für SQLite-Module:
  1. Sicherheitsabfrage, Sperrdatei und Versionsprüfung wie bisher.
  2. Vollständige Prüfung samt innerem Aufbau.
  3. Ein **Vorher-Backup** des aktuellen Volumes über den create-Weg, **ohne Rotation**, mit Empfängerdatei und Zielordner wie `create` (`--recipients`, `--out-dir` auch bei `restore`).
  4. `ComposeDown`, `VolumeRemove(vos-mod-<id>-data)`, `ComposeCreate` (das leere Volume wird wie bei der Installation aus dem Image befüllt).
  5. Zweiter Lesedurchgang: Der normalisierte Strom geht direkt an `CopyTo`, unverschlüsselt liegt nichts auf der Platte. Der SHA-256 von `volume.tar` wird gegen die Prüfsumme verglichen.
  6. `startModule`.
  Ausgabe und Hinweis „Löschungen wiederholen“ wie bei PostgreSQL. Ein PostgreSQL-Backup lässt sich nicht auf ein SQLite-Modul einspielen und umgekehrt (Exit 2).
- **Fehler nach `VolumeRemove`:** Exit 1, das Modul bleibt aus (es startet nicht mit leerem Volume). Die Meldung nennt die Datei des Vorher-Backups und den Befehl, sie einzuspielen. Den Restore erneut auszuführen ist gefahrlos.
- **Doku:** `docs/backup.md`, Abschnitt Backup in `docs/supervisor.md` (Satz „Nur postgres“ ersetzen), `docs/datenschutz/backup.md` (Betroffene, Inhalt Modul-Backup, `backup-tmp/volume-*`, kurzer nächtlicher Ausfall).
- **Kein neues Format:** `backup.Manifest` bleibt gleich (Format 1). Die Art erkennt man am Eintrag. Paket `backup` nur ändern, falls ein Helfer fehlt.

## Nicht im Umfang
Hot-Backup durch das Modul (Hook/Endpunkt), Ausschlüsse (Caches), Kompression, inkrementelle Backups, Prüfung des freien Platzes vorab, automatisches Zurückspielen des Vorher-Backups, Oberfläche, Änderungen an Timer/Units (`--all` nimmt SQLite-Module von selbst mit), `modules/chat` und `modules/imkerei`.

## Akzeptanzkriterien
Go-Tests mit dem Test-Fake für Docker, tabellengetrieben, ohne Docker:
1. `create <id>`, laufendes SQLite-Modul: Aufrufreihenfolge `ComposeStopService(id)` → `CopyFrom(…, "/data")` → `ComposeUp` → Datei geschrieben. Das Backup enthält `manifest.json`, `volume.tar`, `checksums.json`. In `volume.tar`: Präfix weg, Besitzer 65532, Symlink fehlt, im Log `warn` mit Anzahl 1. stdout zeigt den Pfad, `backup-tmp/` ist danach leer.
2. Angehaltenes SQLite-Modul: weder Stop noch Start, das Backup entsteht. Fehlt der Container: erst `ComposeCreate`, kein Start.
3. `CopyFrom` scheitert oder ctx wird abgebrochen: Das Modul wird wieder gestartet. Es entsteht weder `.tar.age` noch `.part` noch eine Temp-Datei, Exit 1. Scheitert nur der Neustart: Das Backup ist geschrieben, Exit 1 mit „module did not start“.
4. Ein liegengebliebenes `backup-tmp/volume-x` wird von `create` und `restore` gleich nach der Sperre gelöscht.
5. `--all` mit einem PostgreSQL-, zwei SQLite-Modulen (eins läuft, eins angehalten) und einem Modul ohne DB: 3 Pfade auf stdout, `backed up 3, skipped 1, failed: none`, Exit 0, kein „not supported yet“ im Log.
6. `verify --identity`: Ein gültiges SQLite-Backup ergibt „backup intact … module <id>“. `volume.tar` mit Symlink, `../x`, absolutem Pfad oder doppeltem Namen ergibt Exit 3.
7. `restore`, Erfolgsfall: Reihenfolge Prüfung → Vorher-Backup (neue Datei im Zielordner) → `ComposeDown` → `VolumeRemove("vos-mod-<id>-data")` → `ComposeCreate` → `CopyTo` (Inhalt gleich dem Original) → `ComposeUp`, Exit 0.
8. `restore` mit beschädigtem Backup: Exit 3, kein ändernder Docker-Aufruf (kein Stop, Down oder Remove). Ohne Empfängerdatei: Exit 2 vor jeder Änderung. Backup einer neueren Version: Exit 2. PostgreSQL-Backup auf SQLite-Modul (und umgekehrt): Exit 2.
9. `CopyTo` scheitert: Exit 1, kein `ComposeUp`, die Meldung nennt den Pfad des Vorher-Backups. Ein zweiter `restore` mit Fake-Erfolg endet mit Exit 0.
10. Das Vorher-Backup rotiert nicht: Ein 30 Tage altes Backup im Zielordner (`--keep-days 14`, 4 neuere) ist nach dem Restore noch da.
11. WAL-Test mit `modernc.org/sqlite` (schon Abhängigkeit, nur im Test): Datenbank im WAL-Modus, Zeilen nicht gecheckpointet. Der Ordner geht als Tar durch Filter, Backup und Restore-Filter in einen neuen Ordner, und dort sind alle Zeilen lesbar.
12. Datenschutz: Ein Dateiname `mitglied-erika.txt` im Volume taucht weder im Log noch auf stderr auf, weder bei Erfolg noch bei Fehler.
13. Optional, Integration (übersprungen mit `-short` oder ohne Docker), Muster `integration_backup_test.go`:
    - busybox-Testmodul mit `database: "sqlite"`, Image legt `/data` mit Besitzer 65532 an.
    - Dateien schreiben, `create`, eine Datei ändern und eine löschen, `restore`.
    - Danach: alter Inhalt da, Besitzer 65532, Modul läuft.
14. `./scripts/check` ist grün. `TestNoCoreImports` gilt unverändert.

## Sicherheit & Datenschutz
- Der Supervisor öffnet keine Moduldatenbank. Er nutzt nur Docker im Kontext des eigenen Moduls (`docker cp` auf dessen Container und Volume) und fasst keine fremden Docker-Objekte an.
- Ein Backup ist nicht authentisiert (age). Darum wird der innere Tar vor jeder Änderung geprüft und beim Einspielen neu geschrieben: keine Symlinks, Hardlinks, Geräte oder `..`, Besitzer fest 65532, keine setuid-Bits. So kann `docker cp` nichts außerhalb von `/data` schreiben.
- Klartext auf der Platte gibt es nur kurz als `backup-tmp/volume-*` (`0700`-Ordner, `0600`). Die Datei wird immer gelöscht, Reste eines harten Abbruchs löscht der nächste Lauf. Restore liest aus dem Strom. Das Vorher-Backup ist verschlüsselt und fällt unter die normale Frist (`--keep-days`).
- Logs enthalten nur Modul-ID, Dateiname des Backups, Größe, Dauer, Ausfalldauer, Anzahl übersprungener Einträge und Fehlerart, nie Pfade oder Namen aus dem Volume.

## Bedienung
Keine Oberfläche. CLI-Meldungen auf Englisch wie die übrigen des Supervisors.

## Vorbild
Home Assistant Supervisor: Add-ons im „cold backup“ (anhalten, Daten-Ordner als Tar, starten); `backup: hot` und `backup_exclude` kommen später. YunoHost: vor dem Restore ein Sicherheits-Backup des aktuellen Stands.

## Später
- Hot-Backup per Manifest-Schalter, bei dem das Modul selbst `VACUUM INTO` macht.
- Ausschlüsse.
- Platzprüfung vorab.
- Automatisches Zurückspielen des Vorher-Backups.
- Backups vor Updates/Transport (#19/#20).
