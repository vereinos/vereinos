# Build kern-speicher-791a

## Runde 1
Status: FERTIG
Commits: f6ffc0a Add core SQLite store with forward-only migrations
Geändert:
- `go.mod`, `go.sum`: `modernc.org/sqlite v1.61.0` als einzige direkte Abhängigkeit. Die transitiven Module und ihre Lizenzen stehen mit Begründung in der Commit-Nachricht.
- `core/internal/store/store.go`: `Open`/`Close`/`DB`/`Tx`/`SchemaVersion`. Ordner wird mit 0700 und Datei mit 0600 angelegt. Die Pragmas kommen fest per DSN `_pragma`, dazu `_txlock=immediate`, `SetMaxOpenConns(4)` (Idle ebenfalls 4, damit Verbindungen nicht ständig neu aufgebaut werden). `inTx` wird von `Tx` und dem Runner gemeinsam genutzt.
- `core/internal/store/migrate.go`: `migrate(ctx, db, fs.FS)` mit Prüfung der Dateinamen, Lücken und Duplikate, Bootstrap von `schema_migrations` (STRICT), Vorprüfung auf `ErrSchemaTooNew`/`ErrMigrationChanged`, je Migration eine eigene IMMEDIATE-Transaktion, in der die Version neu gelesen wird. SHA-256, `applied_at` in UTC nach RFC 3339, `slog.Info` mit Version und Name.
- `core/internal/store/migrations/0001_schema_meta.sql`: dasselbe `CREATE TABLE IF NOT EXISTS schema_migrations` wie der Runner, also ein No-op, der Version 1 belegt.
- `core/internal/store/doc.go`: Konventionen für Migrationen (additiv, STRICT, UTC-Text, keine Fremdschlüssel auf Moduldaten).
- `core/internal/store/storetest/storetest.go`: `New(t)` nutzt eine Datei in `t.TempDir()` und registriert `Close` in `t.Cleanup`.
- Tests: `store_test.go`, `migrate_test.go`, `storetest/storetest_test.go`, tabellengetrieben.
Prüfungen: ./scripts/check – grün. Zusätzlich `go test -count=10 ./core/internal/store/...` grün. `CGO_ENABLED=0 go build ./...` gelingt für linux/amd64, linux/arm64, windows/amd64 und darwin/arm64 (direkt per `docker run golang:1-alpine` mit gesetzten Variablen, weil `scripts/go-run` keine GOOS/GOARCH durchreicht).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abdeckung der Akzeptanzkriterien:
  - AK3: `TestOpenCreatesDirectoryAndFile` prüft auch die Rechte von `-wal` und `-shm` (0600).
  - AK4: `TestPragmasOnEveryConnection` prüft auf zwei gleichzeitig gehaltenen `db.Conn` zusätzlich `synchronous` = 1.
  - AK5: `TestReopenAppliesNothing`.
  - AK6: `TestMigrate`.
  - AK7: `TestMigrateRefuses` über `migrate`, `TestOpenRefusesForeignSchema` über `Open`.
  - AK8: `TestMigrateConcurrently`, 5 Runden mit je zwei eigenen Pools, die zwei Prozesse nachbilden.
  - AK9: `TestTx`.
  - AK10: `storetest_test.go`.
- Der DSN hat bewusst kein `file:`-Präfix. Dann gibt modernc den Pfad unverändert an SQLite weiter, ohne URI-Auswertung. Pfade mit `?` werden abgelehnt, weil der Treiber den DSN am ersten `?` trennt. Abgelehnt werden auch `""` und `:memory:`. Der Pfad wird vorher absolut gemacht.
- Bestehende Ordner und Dateien werden nicht nachträglich auf 0700/0600 gesetzt. Die Spec verlangt nur das Anlegen, und z. B. `/var/lib/vereinos` gehört später dem Paket.
- `checkApplied` vergleicht nur Prüfsummen, keine Namen. Wird eine Datei bei gleichem Inhalt umbenannt, gilt das nicht als Änderung.
- `migrate` ignoriert Nicht-`.sql`-Dateien. `.sql`-Dateien mit falschem Namensmuster ergeben einen Fehler.
- `-race` läuft in `./scripts/check` nicht, weil das Alpine-Image ohne gcc kein cgo kann. Die Nebenläufigkeit deckt der Test über echte SQLite-Sperren ab.

## Runde 2
Status: FERTIG
Commits: fd44907 Truncate the WAL on reset so deleted data leaves no copies
Geändert:
- `core/internal/store/store.go`: `journal_size_limit(0)` kommt zu den festen DSN-Pragmas. Der Kommentar zu `secure_delete` nennt jetzt auch die WAL-Datei und erklärt, warum beide Pragmas nötig sind.
- `core/internal/store/store_test.go`: Neuer Test `TestDeletedDataLeavesNoTrace`. `TestPragmasOnEveryConnection` prüft zusätzlich `journal_size_limit` = 0 auf beiden Verbindungen.
- `core/internal/store/doc.go`: Abschnitt „Deleted data“ ergänzt. Er beschreibt, wann gelöschte Bytes verschwinden. Wer personenbezogene Daten löscht und sie sofort aus den Dateien haben muss (z. B. vor einer Dateisicherung), schließt mit `PRAGMA wal_checkpoint(TRUNCATE)` ab.
Prüfungen: ./scripts/check – grün. Zusätzlich lief `go test ./core/internal/store/... -count=3` grün und der neue Test mit `-count=30` stabil.
Review-Punkte:
- Security 1 (mittel, WAL-Reste): behoben. Der neue Test bildet die Nachstellung aus dem Review ab: Zeile mit Marker einfügen, Checkpoint (der Marker steht danach nachweislich in `core.db`, als Vorbedingung geprüft), `DELETE`, Checkpoint, weiterer Schreibzugriff (WAL-Reset), Checkpoint. Danach dürfen weder `core.db` noch `core.db-wal` den Marker enthalten. Der Test liest die Dateien bei geöffnetem Store, weil das Schließen die WAL-Datei selbst aufräumen und den Befund verdecken würde. Er nutzt bewusst nur `PASSIVE`-Checkpoints, damit er das Pragma prüft und nicht ein explizites `TRUNCATE`. Gegenprobe ohne `journal_size_limit(0)`: Der Test scheitert mit „core.db-wal still contains deleted data (24752 bytes)“, die Pragma-Prüfung meldet -1.
- Security 2 (niedrig, Fremdcode-Lizenzen): nicht in diesem Job umgesetzt, laut Review nicht blockierend. **Folgepunkt für den SBOM-Job (CycloneDX je Release):** Die Hinweisdateien `LICENSE-3RD-PARTY.md` aus `modernc.org/sqlite@v1.61.0` und `modernc.org/libc@v1.79.0` müssen in die Release-Notices. Sie decken musl libc (MIT), go-netdb (MIT), Teile aus NixOS/nixpkgs (MIT), Go-Quellen (BSD-3) und die SQLite-Amalgamation (public domain) ab. Das muss vor dem ersten ausgelieferten Binary (Debian-Paket oder Image) erledigt sein.
- Code 1 (niedrig, `SetMaxIdleConns`): begründet beibehalten, die Begründung steht in Runde 1. Der Reviewer sieht keinen Änderungsbedarf.
- Code 2 (niedrig, Rechte bestehender Ordner und Dateien): begründet beibehalten, siehe Runde 1. Die Spec verlangt nur das Anlegen.
Hinweise für Reviewer:
- `journal_size_limit(0)` kürzt die WAL-Datei nicht sofort beim Checkpoint, sondern erst beim nächsten WAL-Reset. Das ist der erste Schreibzugriff nach einem vollständigen Checkpoint. Bis dahin können gelöschte Bytes in `-wal` stehen. Deshalb gibt es den Hinweis auf `wal_checkpoint(TRUNCATE)` in `doc.go`. Eine Pflicht daraus machen spätere Lösch-Jobs, z. B. `/vos/erase`.
- Die Datei `-wal` bleibt bestehen, nur mit 0 Byte bzw. nur mit den neuen Frames. Die Rechteprüfung auf 0600 in `TestOpenCreatesDirectoryAndFile` gilt also weiter.
- Mehr Schreiblast entsteht nicht: Durch das Kürzen beim Reset wächst die Datei danach neu, bei Vereinsgrößen ist das vernachlässigbar.
