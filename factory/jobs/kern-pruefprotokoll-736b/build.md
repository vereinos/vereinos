# Build kern-pruefprotokoll-736b

## Runde 1
Status: FERTIG
Commits: 162669d core: add append-only audit log package
Geändert:
- `core/internal/store/migrations/0002_audit_log.sql` – Tabelle `audit_log` (STRICT, AUTOINCREMENT, CHECKs, 3 Indizes) und die Trigger gegen UPDATE und gegen DELETE von Einträgen unter 90 Tagen. **Beim Merge nach dem Mitglieder-Job in `0003_audit_log.sql` umbenennen** (nur Dateiname ändern, Inhalt nicht – die Prüfsumme hängt am Inhalt). Im Worktree als 0002 benannt, weil der Runner lückenlose Nummern verlangt und kein Platzhalter angelegt werden sollte. Ohne Umbenennung schlägt nach dem Merge jeder Store-Test mit „duplicate migration version 0002“ fehl, das fällt also sicher auf.
- `core/internal/audit/audit.go` – `New`/`Options`/Fristkonstanten, `Entry`/`Actor`/`Target`/`Record`, `Append`/`AppendTx`, Prüfung (`ErrInvalidEntry`), `List`/`Filter`, `ListBySubject`, `Purge`.
- `core/internal/audit/doc.go` – Paketdoku (Englisch): Regel „nur IDs, Feldnamen ja, Feldwerte nein“, Zweck, Frist, Trigger-Grenzen, Verhalten bei Löschung.
- `core/internal/audit/audit_test.go` – tabellengetriebene Tests für alle Akzeptanzkriterien 2–9 (mit `storetest.New`).
- `docs/datenschutz/pruefprotokoll.md` – Verarbeitungsverzeichnis-Eintrag (21 Zeilen).
Prüfungen: ./scripts/check – grün (Go per Docker; `.cache/` danach wieder entfernt, Worktree sauber)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- AK 1: Im Worktree ist `SchemaVersion` = 2; mit dem Mitglieder-Job und nach der Umbenennung ergibt sich 3. Die Store-Tests prüfen generisch gegen die höchste eingebettete Migration.
- Paket-Uhr (`Log.now`) und Trigger (SQLite-`'now'`) nutzen beide die Systemuhr. Die Tests starten die Paket-Uhr deshalb bei der echten aktuellen Zeit (in einer Nicht-UTC-Zone, um die UTC-Umwandlung mitzuprüfen) und verschieben sie nur nach hinten.
- `Purge` löscht und schreibt `audit.purge` in **einer** Transaktion (über `store.Tx`), also keine Löschung ohne Eintrag. `audit.purge` wird auch bei 0 gelöschten Einträgen geschrieben (Nachweis, dass die Bereinigung lief; so verstehe ich „hängt danach selbst an“). Der Checkpoint läuft nach dem Commit; meldet SQLite `busy`, wird gewarnt, nicht abgebrochen. Das slog-Log enthält nur Anzahl und Frist in Tagen.
- `Since` ist inklusiv, `Until` exklusiv. Beide werden auf ganze Sekunden aufgerundet, damit der Vergleich mit den sekundengenauen `at`-Werten exakt ist (getestet mit Bruchteilen).
- `ListBySubject` sucht `actor_id = ? OR target_id = ?` (ohne Zieltyp, weil IDs opak sind) und durchsucht keine Details. Die Paketdoku verlangt deshalb, die ID der betroffenen Person ins Ziel zu schreiben. Die von der Spec vorgegebenen Indizes decken `target_id` allein nicht ab (Index `(target_type, target_id)`), die Abfrage kann für `target_id` also scannen. Bei Vereinsgrößen unkritisch; falls gewünscht, später ein Index `(target_id)` in einer neuen Migration.
- Zusätzlich zur Spec: IDs und Detailwerte müssen gültiges UTF-8 sein, Zeichenzahlen werden in Runen gezählt, `ListBySubject("")` liefert einen Fehler (sonst würde die leere Ziel-ID alle Einträge ohne Ziel treffen), `New(nil, …)` und `AppendTx(…, nil, …)` liefern Fehler, negative Frist liefert einen Fehler, Frist 0 bedeutet Standard. Fehlermeldungen der Prüfung enthalten keine Werte (könnten Personendaten sein), nur Feldnamen und Grenzen.
- Nicht angefasst: `core/internal/members`, `core/internal/access`, `main.go`, `server.go`, `docs/architektur.md`.

## Runde 2
Status: FERTIG
Commits: b953ebd audit: block REPLACE and seq reuse, page ListBySubject
Geändert:
- `core/internal/store/migrations/0002_audit_log.sql` – dritter Trigger `audit_log_no_replace` (BEFORE INSERT). Er lehnt jedes Insert ab, dessen ausdrückliche `seq` schon gespeichert ist (`EXISTS …`, wie im Review vorgeschlagen) oder schon einmal vergeben war (`NEW.seq BETWEEN 1 AND sqlite_sequence.seq`, also Wiederverwendung nach Purge). `recursive_triggers` bleibt aus. Dateiname weiter 0002, die Umbenennung auf 0003 macht der Orchestrator beim Merge.
- `core/internal/audit/audit.go` – neue Signatur `ListBySubject(ctx, id, beforeSeq int64, limit int)` zum Blättern; `beforeSeq <= 0` beginnt beim neuesten Eintrag. Im Doc-Kommentar von `Purge` steht jetzt, dass bei einem reinen Checkpoint-Fehler `n` zusammen mit dem Fehler zurückkommt.
- `core/internal/audit/audit_test.go` – die AK-4-Tabelle `TestTriggers` hat 16 Fälle und prüft jetzt den Fehlertext (nicht nur „irgendein Fehler“) und dass der ursprüngliche Eintrag unverändert ist. Neu: `TestTriggerSeqNotReused`; `TestListBySubject` mit Blätterfällen; `TestListBySubjectPagesPastMaxLimit` (2003 Treffer in 3 Seiten, vollständig, richtige Reihenfolge).
- `core/internal/audit/doc.go` – Liste der Trigger und ihrer Grenzen ergänzt (DROP TRIGGER, sqlite_sequence), Regel „Auskunft blättert, bis eine Seite kürzer als limit ist“.
- `docs/datenschutz/pruefprotokoll.md` – „nicht überschrieben“ und „Auskunft vollständig, seitenweise“ ergänzt (weiter 21 Zeilen).
Prüfungen: ./scripts/check – grün (Go per Docker; `.cache/` danach entfernt, Worktree sauber)
Review-Punkte:
- Security 1 [mittel] REPLACE-Umgehung – behoben. Durchgeprüfte Wege, jeder als Tabellenfall in `TestTriggers`:
  - Durch den neuen Trigger blockiert: `INSERT OR REPLACE` (auch bei Einträgen über 100 Tage alt), `REPLACE`, Insert mit bestehender `seq`, `INSERT OR IGNORE`, UPSERT `ON CONFLICT DO UPDATE` und `ON CONFLICT DO NOTHING`.
  - Schon vorher durch den UPDATE-Trigger blockiert, jetzt mit Test belegt: `UPDATE … SET seq = …` und `UPDATE OR REPLACE`.
  - Durch den DELETE-Trigger blockiert: `DELETE FROM audit_log` ohne WHERE. Die Truncate-Optimierung von SQLite ist bei vorhandenen Triggern abgeschaltet, der Test belegt das.
  - Wiederverwendung einer gelöschten Nummer per ausdrücklicher `seq` nach `Purge`: blockiert, Test `TestTriggerSeqNotReused`.
  - Erlaubt bleibt ein Insert mit neuer, höherer `seq` (Positivfall in der Tabelle). Das ist ein Anhängen.
  - Gegenprobe: Mit abgeschalteter Trigger-Bedingung schlagen die 6 Insert-Fälle fehl, mit abgeschalteter Wiederverwendungs-Klausel `TestTriggerSeqNotReused`.
  - Nicht abgedeckt, weil per Trigger nicht abfangbar und laut Spec bewusst außerhalb des Schutzziels: DDL (`DROP TRIGGER`/`DROP TABLE`/`ALTER TABLE`), Schreiben in `sqlite_sequence` (darauf erlaubt SQLite keine Trigger) und `writable_schema`. Ebenso bleibt das Anhängen gefälschter, rückdatierter Zeilen per Roh-SQL möglich. Eine Sperre über `at` würde die ersetzbare Paket-Uhr brechen, die die Tests brauchen. Fälschung ist ein Thema für die spätere HMAC-Kette, Abschnitt „Später“ der Spec. In `doc.go` vermerkt.
- Security 2 [niedrig] ListBySubject kappt still – behoben durch einen `beforeSeq`-Parameter, nicht nur durch Doku. Begründung: Eine Auskunft nach Art. 15 muss vollständig sein, und das soll die API ermöglichen, statt sich auf eine Doku-Regel zu verlassen. Die Kappung bei `MaxLimit` gilt pro Seite weiter, damit bleibt der Speicher begrenzt. Abweichung von der Spec-Signatur `ListBySubject(ctx, id, limit)`: Es gibt noch keine Aufrufer, und `beforeSeq` funktioniert wie `Filter.BeforeSeq`.
- Code 1 [niedrig] Purge gibt n und Fehler zurück – Verhalten bewusst beibehalten, aber dokumentiert. Die Löschung samt `audit.purge` ist zu diesem Zeitpunkt schon committet. Würde `Purge` dann 0 melden, wäre das falsch, und `n` mit Fehler entspricht der `io.Writer`-Konvention.
Hinweise für Reviewer:
- `NEW.seq` ist in BEFORE-INSERT-Triggern ohne ausdrückliche `seq` laut SQLite-Doku „undefiniert“. Mit modernc/SQLite 3.54.1 ist der Wert gemessen `-1`, deshalb greift `BETWEEN 1 AND …` nicht. Sollte sich das je ändern, schlagen sofort alle Append-Tests fehl.
- Der Trigger liest `sqlite_sequence`. Solange noch nie eine Nummer vergeben wurde, ist die Obergrenze NULL und die Bedingung damit nicht erfüllt.
- Die Migration ist vor dem Merge geändert, ihre Prüfsumme also neu. Das ist unkritisch, weil 0002/0003 noch nirgends angewendet wurde.

## Runde 3
Status: FERTIG
Commits: dc49e12 audit: require positive seq, allow only the next number
Geändert:
- `core/internal/store/migrations/0002_audit_log.sql` – Die Spalte heißt jetzt `seq INTEGER PRIMARY KEY AUTOINCREMENT CHECK (seq > 0)`. Der Insert-Trigger heißt neu `audit_log_seq_in_order` (vorher `audit_log_no_replace`) und hat diese Bedingung: `WHEN NEW.seq > 0 AND NEW.seq <> 1 + max(coalesce(sqlite_sequence.seq, 0), coalesce(max(seq), 0))`. Eine ausdrückliche `seq` ist also nur noch erlaubt, wenn sie genau die Nummer ist, die AUTOINCREMENT ohnehin als nächste vergeben würde. Der Dateiname bleibt 0002.
- `core/internal/audit/audit_test.go` – `TestTriggers` hat 9 neue Fälle: seq -1 und 0 (CHECK), Sprung um eine Nummer, MaxInt64 (auch per `INSERT OR REPLACE`), bestehende seq als Text und als Real, nächste Nummer und NULL (beide erlaubt). Nach **jedem** Fall prüft der Test jetzt, dass ein normales `Append` noch gelingt und eine höhere Nummer bekommt.
- `core/internal/audit/doc.go` – Die Beschreibung des Triggers ist angepasst (nur die nächste freie Nummer, CHECK seq ≥ 1).
Prüfungen: ./scripts/check – grün (Go per Docker; `.cache/` danach entfernt, Worktree sauber)
Review-Punkte:
- Security 1 [mittel] seq = -1 legt das Protokoll still – behoben wie vorgeschlagen mit `CHECK (seq > 0)`. Explizites -1 und 0 scheitern mit „CHECK constraint failed: seq > 0“, danach gelingt `Append` (Test). Außerdem fällt die `EXISTS`-Klausel weg, die den Fehler erst ausgelöst hat (siehe unten). Ohne CHECK würde eine gespeicherte -1 also normale Appends nicht mehr blockieren.
- Security 2 [niedrig] seq = MaxInt64 erschöpft AUTOINCREMENT – behoben. Der Trigger lehnt jede ausdrückliche `seq` ab, die nicht die nächste Nummer ist, also auch Sprünge. Getestet sind `? + 2`, MaxInt64 und MaxInt64 per `INSERT OR REPLACE`, jeweils mit `Append` danach.
- Robustheit (Auftrag des Orchestrators): Der Trigger hängt nicht mehr davon ab, dass `NEW.seq` bei einem Insert ohne seq genau -1 ist. Er funktioniert, solange der undokumentierte Wert NULL ist, ≤ 0 ist oder der tatsächlich neuen Nummer entspricht. Nur ein anderer positiver Wert würde normale Appends blockieren, und dann würden sofort alle Append-Tests rot (fail-safe). Ganz ohne `NEW.seq` kommt ein BEFORE-Trigger nicht aus, und ein AFTER-Trigger kann nicht unterscheiden, ob die seq ausdrücklich angegeben war. Ich habe mich gegen „jede ausdrückliche seq > 0 ablehnen“ entschieden, weil diese Variante wieder voll auf `NEW.seq ≤ 0` angewiesen wäre. Die nächste Nummer ausdrücklich anzugeben ist harmlos, es ist ein normales Anhängen.
- Warum `max(seq)` zusätzlich zu `sqlite_sequence` im Trigger steht: AUTOINCREMENT vergibt `max(sqlite_sequence, max(rowid)) + 1`, und der Trigger rechnet genauso. Fehlt die Zeile in `sqlite_sequence` (manipuliert), wäre die erlaubte Nummer sonst 1, und `INSERT OR REPLACE` mit seq 1 könnte Eintrag 1 ersetzen. Der Abruf läuft über den Rowid-Baum, kostet also O(log n).
- Gegenproben (Migration jeweils vorübergehend geändert, danach wiederhergestellt):
  - ohne CHECK → die Fälle „seq -1“ und „seq 0“ schlagen fehl;
  - ohne `NEW.seq > 0 AND` → jedes `Append` schlägt fehl (belegt, dass der Wächter für implizite Inserts nötig ist);
  - Trigger aus Runde 2 ohne CHECK → zusätzlich „skipping a seq“, „max seq“ und „insert or replace with max seq“ schlagen fehl;
  - Trigger aus (`WHEN 0`) → alle REPLACE-, Upsert-, Wiederverwendungs- und Sprungfälle sowie `TestTriggerSeqNotReused` schlagen fehl.
- Code 2-1 [niedrig, kein Blocker] Treiberversion im SQL vermerken – übernommen. Der Migrationskommentar nennt jetzt das undokumentierte Verhalten (-1 in SQLite 3.45 und 3.54) und die Bedingungen, unter denen der Trigger trotzdem funktioniert.
Hinweise für Reviewer:
- Die Prüfsumme der Migration ist wieder neu. Unkritisch, weil 0002/0003 noch nirgends angewendet wurde. Beim Merge weiter in `0003_audit_log.sql` umbenennen.
- Bei einem mehrzeiligen Insert mit ausdrücklichen, lückenlos fortlaufenden Nummern geht jede Zeile durch, weil der Trigger die eben eingefügte Zeile über `max(seq)` sieht. Auch das ist nur ein Anhängen.
- `.cache/go/mod` enthält schreibgeschützte Verzeichnisse. Zum Aufräumen ist `chmod -R u+w .cache` vor `rm -rf` nötig.

## Merge mit main und Umbenennung
Status: FERTIG
Commits:
- ca67fae Merge branch 'main' into factory/kern-pruefprotokoll-736b
- eba6f86 audit: renumber migration to 0003 after members
Konflikte: keine. `git merge main` lief automatisch durch, weil `0002_members.sql` und `0002_audit_log.sql` verschiedene Dateien sind. Im Merge-Commit allein gibt es deshalb zwei Migrationen mit Nummer 0002, und der Store lehnt das ab. Erst der folgende Umbenennungs-Commit macht die Reihe lückenlos.
Geändert:
- `core/internal/store/migrations/0002_audit_log.sql` → `0003_audit_log.sql`: nur per `git mv` umbenannt, Inhalt identisch (sha256 b0ee6430…c9f9fa vorher und nachher, git zeigt 100 % Umbenennung).
- `core/internal/audit/audit_test.go`: neuer `TestAuditLogMigration` prüft `SchemaVersion >= 3` und dass `schema_migrations` Version 3 als `audit_log` führt. Er ist analog zu `TestMembersTable` gebaut, der Version 2 = `members` prüft.
- `core/internal/audit/audit.go`: Der Kommentar zu den Aufbewahrungsgrenzen nennt jetzt die Datei `0003_audit_log.sql`.
- `docs/datenschutz/pruefprotokoll.md`: Unter „Technik“ steht jetzt die Migration `0003_audit_log.sql`.
- Davor stand die Nummer 0002 bzw. SchemaVersion 2 nirgends fest im Code für das Prüfprotokoll: Tests, `doc.go` und das Datenschutzdokument nannten keine Nummer, und `store_test` nimmt die höchste eingebettete Version. Deshalb musste nichts von 0002 auf 0003 umgeschrieben werden. Die beiden Ergänzungen oben halten die neue Nummer fest.
Prüfungen: ./scripts/check – grün. Der Web-Teil wurde übersprungen, weil pnpm bzw. node_modules fehlen.
- Gezielt mit `-count=1` gelaufen: `TestAuditLogMigration`, `TestMembersTable`, `TestOpenCreatesDirectoryAndFile` (SchemaVersion = höchste eingebettete Version, also 3) und `TestEmbeddedMigrationsAreValid` (der Loader verlangt 0001..n ohne Lücken und Dubletten). Alle sind grün.
- Die Migrationen 0001 schema_meta, 0002 members und 0003 audit_log laufen gemeinsam in einem Store.
Review-Punkte: keine. Es war ein Sonderauftrag, vom Menschen freigegeben.
Hinweise für Reviewer: Bisher ist keine Migration 0002/0003 produktiv angewendet worden. Die Umbenennung ändert also an keiner bestehenden Datenbank eine Prüfsumme.
