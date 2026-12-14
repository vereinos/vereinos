# Security-Review Runde 2
## Befunde
1. [niedrig] core/internal/store/doc.go:18-22 – Die Abhilfe für Befund 1 aus Runde 1 wirkt, beseitigt die Reste aber erst nach einem Checkpoint. Ohne Checkpoint bleibt die gelöschte Zeile in `core.db` stehen, bis der Auto-Checkpoint nach 1000 WAL-Seiten läuft. Bei einem Verein mit wenig Schreiblast kann das Tage dauern. Nachgestellt in einer Kopie des Worktrees: Marker einfügen, `PASSIVE`-Checkpoint, `DELETE`, danach 50 kleine Schreibzugriffe ohne Checkpoint. Ergebnis: `core.db` enthält den Marker, `core.db-wal` ist sauber. `doc.go` beschreibt `wal_checkpoint(TRUNCATE)` nur als Möglichkeit („needs the bytes gone immediately“) und nicht als Pflicht. Außerdem steht dort nicht, dass der Checkpoint scheitern kann, wenn gleichzeitig ein Leser aktiv ist (Ergebnis `busy=1` oder Ablauf des Kontexts). Heute speichert der Kern noch nichts Personenbezogenes, deshalb blockiert das nicht. → In `doc.go` als Regel festschreiben: „Code that erases personal data ends with `PRAGMA wal_checkpoint(TRUNCATE)` and treats busy≠0 or an error as a failed erasure (retry).“ Diese Pflicht samt Test in die Spec des Lösch-Jobs (`/vos/erase`) aufnehmen.
2. [niedrig] Weiterhin offen aus Runde 1 (Befund 2): Die Hinweisdateien `LICENSE-3RD-PARTY.md` aus `modernc.org/sqlite@v1.61.0` und `modernc.org/libc@v1.79.0` fehlen in den Release-Notices. Der Folgepunkt für den SBOM-Job steht in build.md. → Erledigen, bevor das erste Binary ausgeliefert wird.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 ist behoben: `journal_size_limit(0)` steht fest in `pragmas` (store.go:26-34) und gilt damit für jede Pool-Verbindung. Der Kommentar nennt jetzt auch die WAL-Datei.
- Der Test sichert die Behebung ab: `TestDeletedDataLeavesNoTrace` stellt die Nachstellung aus Runde 1 nach. Er prüft die Vorbedingung, dass der Marker nach dem Checkpoint in `core.db` steht. Er nutzt nur `PASSIVE`-Checkpoints, prüft `busy`/`log`/`checkpointed` und liest beide Dateien bei offenem Store. `TestPragmasOnEveryConnection` prüft `journal_size_limit` = 0 auf zwei gleichzeitig gehaltenen Verbindungen.
- Gegenprobe in einer Kopie des Worktrees, ohne `journal_size_limit(0)`: Der neue Test scheitert („core.db-wal still contains deleted data (24752 bytes)“), die Pragma-Prüfung meldet -1. Der Test erkennt eine Regression also.
- Weitere Fälle mit Fix und `PASSIVE`-Checkpoint plus folgendem Schreibzugriff nachgestellt, beide Dateien sauber:
  - Teil-Löschung `DELETE … WHERE` mit Index auf der Spalte, andere Zeilen bleiben stehen
  - `UPDATE`, das den Wert überschreibt
  - Das Rezept aus `doc.go` (`DELETE`, dann `wal_checkpoint(TRUNCATE)`) säubert beide Dateien sofort.
- Tests: `./scripts/check` ist grün. `go test -count=1 ./core/internal/store/...` ist grün. Der neue Test und der Pragma-Test liefen je 20-mal grün.
- Lieferkette: `go.mod` und `go.sum` sind in Runde 2 unverändert, es gibt keine neue Abhängigkeit. Die Lizenz- und Schwachstellenprüfung aus Runde 1 gilt weiter.
- Gesamtstand unverändert gegenüber Runde 1:
  - DSN und Pragmas sind fest im Code, der Pfad hat kein `file:`-Präfix, `?` wird abgelehnt.
  - Rechte 0700/0600 auch für `-wal` und `-shm`.
  - Migrationen kommen nur aus `embed.FS`, Werte in `schema_migrations` werden parametrisiert geschrieben.
  - `ErrSchemaTooNew` und `ErrMigrationChanged` greifen.
  - `Tx` rollt bei Fehler und bei Panic zurück.
  - Logs enthalten nur Version und Namen.
  - Modulgrenze über `internal/`.
  - Keine Endpunkte und keine Container, daher keine Zugriffs-, Header- oder Container-Fragen.
- DSGVO: Der Test-Marker ist ein fiktiver Musterdatensatz („Erika Mustermann“), es stehen keine echten Daten im Repo.
Urteil: OK
