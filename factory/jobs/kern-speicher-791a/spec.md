# Kern-Speicher: SQLite mit vorwärts laufenden Migrationen

## Ziel
Der Kern braucht für Mitglieder, Rollen, Prüfprotokoll usw. einen eigenen, robusten Speicher, bevor die erste fachliche Tabelle entsteht. Heute gibt es keinen. Danach gibt es das Paket `core/internal/store`: Es öffnet eine SQLite-Datei mit sicheren Einstellungen, spielt eingebettete Migrationen nur vorwärts ein, kapselt Transaktionen und bringt einen Test-Helfer mit. Spätere Jobs fügen nur noch SQL-Dateien hinzu.

**Entscheidung: SQLite für Kerndaten, PostgreSQL bleibt für Module.**
- *Stabilität:* Der Kern startet und antwortet auch dann, wenn der Postgres-Container hängt, aktualisiert wird oder fehlt. Er ist die Stelle, die Module verwaltet und reparieren muss, und darf deshalb nicht von deren Infrastruktur abhängen.
- *Betrieb/Ressourcen:* eine Datei, kein Dienst und keine Zugangsdaten. Das spart RAM auf dem 4-GB-VPS. Ein Backup vor dem Transport ist `VACUUM INTO`, ein Rollback heißt Datei zurücklegen. Entwickler brauchen kein Docker.
- *Last:* Ein Verein hat Hunderte bis wenige Tausend Mitglieder und kaum parallele Schreibzugriffe. SQLite mit WAL reicht dafür um Größenordnungen.
- *Modulgrenze:* Getrennte Datenbanken erzwingen technisch, was Abschnitt 4 fordert: keine Fremdschlüssel und keine Abfragen über Modulgrenzen.
- *Dagegen:* nur ein Schreiber gleichzeitig, kein Netzwerkzugriff. Beides braucht der Kern nicht. Wird es doch nötig, bleibt der Zugriff auf `database/sql` und Standard-SQL beschränkt.

**Treiber: `modernc.org/sqlite` (cgo-frei, aktuell v1.61.0 mit SQLite 3.54.1, BSD-3).**
`mattn/go-sqlite3` braucht cgo. Dann bräuchte man einen C-Compiler pro Zielsystem: Cross-Compile nach arm64 nur mit Cross-Toolchain, unter Windows mit MinGW. Unser `scripts/go-run` mit `golang:1-alpine` hat keinen gcc. Außerdem gäbe es keine statischen Binaries für das Debian-Paket. modernc baut mit `CGO_ENABLED=0` für linux/amd64, linux/arm64, windows und darwin. Der Nachteil: Rechenlastige Abfragen sind etwa 1,3- bis 2-mal langsamer, Ein-/Ausgabe ist gleich schnell. Bei Vereinsgrößen spielt das keine Rolle. `ncruces/go-sqlite3` (WASM/wazero) ist ebenfalls cgo-frei, aber langsamer und braucht pro Verbindung eine eigene Sandbox mit Speicher. Lieferkette: modernc zieht `modernc.org/{libc,mathutil,memory}`, `golang.org/x/sys` und einige kleine Hilfsmodule nach. Die Commit-Nachricht nennt sie alle mit Begründung.

## Umfang
- `go.mod`/`go.sum`: `modernc.org/sqlite` mit fester Version. Sonst keine neuen Abhängigkeiten, auch keine Migrations-Bibliothek.
- `core/internal/store/store.go`:
  - `Open(ctx, path string) (*Store, error)`, `(*Store).Close() error`, `(*Store).DB() *sql.DB`.
  - `Open` legt das Elternverzeichnis mit `0700` an. Die Datei wird vorab mit `0600` erzeugt. SQLite übernimmt diese Rechte für `-wal` und `-shm`.
  - Danach führt `Open` die Migrationen aus.
- Pragmas auf **jeder** Verbindung über DSN `_pragma`: `journal_mode(WAL)`, `foreign_keys(1)`, `busy_timeout(5000)`, `synchronous(NORMAL)`, `secure_delete(1)` (gelöschte Daten werden überschrieben, Art. 17).
- `_txlock=immediate`, damit Schreibtransaktionen nicht mit `SQLITE_BUSY` beim Hochstufen der Sperre abbrechen.
- Annahme: ein `*sql.DB` mit `SetMaxOpenConns(4)`. WAL erlaubt parallele Leser.
- `(*Store).Tx(ctx, fn func(*sql.Tx) error) error`:
  - `fn` liefert nil: Commit.
  - Fehler: Rollback, der Fehler wird mit `%w` eingepackt weitergegeben.
  - Panic: erst Rollback, dann die Panic erneut auslösen.
- `core/internal/store/migrate.go`:
  - Migrationen kommen per `embed.FS` aus `migrations/NNNN_name.sql`. Nummern beginnen bei 1 und sind lückenlos, sonst gibt es einen Fehler.
  - Jede Migration läuft in einer eigenen Transaktion, zusammen mit dem Eintrag in `schema_migrations(version INTEGER PRIMARY KEY, name TEXT NOT NULL, checksum TEXT NOT NULL, applied_at TEXT NOT NULL) STRICT`. Die Prüfsumme ist SHA-256 über den Dateiinhalt, die Zeit steht in UTC im Format RFC 3339.
  - Die Version wird innerhalb der Transaktion neu gelesen. Starten zwei Prozesse gleichzeitig, wird trotzdem nichts doppelt eingespielt.
  - Keine Down-Migrationen.
  - Kennt die Datenbank eine höhere Version als das Binary, bricht `Open` mit `ErrSchemaTooNew` ab. Hat sich die Prüfsumme einer bereits eingespielten Migration geändert, bricht `Open` mit `ErrMigrationChanged` ab.
  - Intern gibt es `migrate(ctx, db, fs.FS)`, damit Tests eigene Migrationen über `fstest.MapFS` einspeisen können.
  - `(*Store).SchemaVersion(ctx) (int, error)`.
- `migrations/0001_schema_meta.sql`: legt nur `schema_migrations` an (bzw. ist ein No-op, wenn der Runner die Tabelle selbst anlegt). Keine fachlichen Tabellen.
- `core/internal/store/doc.go`: kurze Konventionen für künftige Migrationen:
  - nur additiv
  - `STRICT`-Tabellen
  - Zeiten als UTC-Text
  - keine Fremdschlüssel auf Moduldaten
- `core/internal/store/storetest/storetest.go`: `New(t testing.TB) *store.Store` öffnet eine Datei in `t.TempDir()` mit allen Migrationen und registriert `Close` in `t.Cleanup`. Bewusst kein `:memory:`, weil sonst jede Pool-Verbindung eine eigene Datenbank hätte.
- Tests tabellengetrieben in `store_test.go` und `migrate_test.go`.
- Log mit `slog.Info` pro eingespielter Migration (Version, Name).

## Nicht im Umfang
- Verdrahtung in `core/cmd/vos-core/main.go` und Konfigurationsschlüssel für den Pfad. Das kommt nach dem Merge von `kern-konfiguration`.
- Fachliche Tabellen (Mitglieder, Rollen, Prüfprotokoll), Repositories, Health-Endpunkt-Erweiterung.
- Backup/Restore, Sicherungskopie vor Migrationen, Verschlüsselung der Datei.
- PostgreSQL-Anbindung für Module, Änderungen an `docs/architektur.md`.

## Akzeptanzkriterien
1. `./scripts/check` ist grün.
2. `CGO_ENABLED=0 go build ./...` gelingt für `GOOS/GOARCH` linux/amd64, linux/arm64 und windows/amd64.
3. `Open` auf einen neuen Pfad in einem nicht vorhandenen Unterordner legt Ordner und Datei an. Danach ist `SchemaVersion` = höchste eingebettete Version. Unter Unix gilt: Datei-Modus `0600`, Ordner `0700`.
4. Ein Test liest über `DB()` die Werte `PRAGMA journal_mode` = `wal`, `foreign_keys` = 1, `busy_timeout` = 5000 und `secure_delete` = 1. Das wird auf mindestens zwei gleichzeitig gehaltenen Verbindungen (`db.Conn`) geprüft.
5. Ein zweites `Open` auf dieselbe Datei spielt nichts erneut ein: Die Anzahl der Zeilen in `schema_migrations` bleibt gleich.
6. `migrate` mit `fstest.MapFS` prüft folgende Fälle:
   - Eine fehlerhafte zweite Migration hinterlässt Version 1 und keine Teilreste ihrer Tabellen.
   - Lücke (`0001`, `0003`) ergibt einen Fehler.
   - Doppelte Nummer ergibt einen Fehler.
   - Eine Migration mit mehreren Anweisungen wird vollständig ausgeführt.
7. Hat eine Datenbank eine höhere Version als die bekannten Migrationen, liefert sie `errors.Is(err, store.ErrSchemaTooNew)`. Eine geänderte, bereits eingespielte Migration liefert `ErrMigrationChanged`.
8. Zwei Goroutinen rufen gleichzeitig `migrate` auf dieselbe neue Datei auf. Beide sind erfolgreich, und jede Version steht genau einmal in `schema_migrations`.
9. `Tx`: Nach einem Fehler und nach einer Panic ist die Änderung zurückgerollt, die Panic wird erneut ausgelöst. Bei Erfolg ist die Änderung sichtbar.
10. `storetest.New` liefert einen migrierten Speicher. Nach dem Test ist er geschlossen: Ein Test mit `t.Run` beweist, dass `DB().Ping` danach fehlschlägt.
11. Der Commit nennt die neue Abhängigkeit mit Version, alle transitiven Module und die Begründung (CRA).

## Sicherheit & Datenschutz
- Die Datei wird künftig personenbezogene Daten enthalten. Deshalb gelten die Rechte `0600`/`0700`, und `secure_delete` ist an, damit Löschungen nicht als Reste in freien Seiten bleiben.
- Löschfristen gelten je Datenart in späteren Jobs, die Mechanik hier speichert noch nichts Personenbezogenes.
- Logs enthalten nur Pfad, Versionen und Migrationsnamen, nie Zeileninhalte oder SQL-Parameter.
- Pragmas sind fest im Code verankert, nicht aus Eingaben zusammengesetzt. Der Pfad kommt nur vom Aufrufer (später die Konfiguration) und wird nicht aus Anfragen übernommen.
- Modulgrenze: Das Paket liegt unter `core/internal/` und ist für Module nicht importierbar. Module bekommen nie Zugriff auf die Kern-Datei.

## Vorbild
Home Assistant Recorder: SQLite als Standard, Schemaversion in einer eigenen Tabelle, Migrationen nur vorwärts. Bei einer Datenbank aus einer neueren Version startet der Recorder nicht, statt sie zu beschädigen. Übernommen werden die Versionstabelle, „nur vorwärts“ und der harte Abbruch bei einem zu neuen Schema. Die Rückkehr zu einer älteren Version läuft über das Backup (Architektur Abschnitt 8).

## Später
- Verdrahtung in `vos-core` mit dem Pfad aus `core/internal/config` (Standard z. B. `/var/lib/vereinos/core.db`), Speicherprüfung in `/vos/health`.
- Sicherungskopie per `VACUUM INTO` vor ausstehenden Migrationen, Backup-Befehl für den Supervisor, `PRAGMA quick_check` beim Start.
- Architektur-Dokument um „Kerndaten in SQLite, Moduldaten in PostgreSQL“ ergänzen. Das ist eine Menschenentscheidung.
- Optional getrennte Pools für Leser und Schreiber, falls Messungen Sperrkonflikte zeigen.
