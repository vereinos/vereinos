# Code-Review Runde 3
Prüfungen: ./scripts/check – grün (gofmt, vet, alle Tests inkl. `core/internal/audit` 0.672s, Modul-Manifeste); Worktree nach dem Lauf unverändert.

## Befunde

Keine.

## Nachvollzug der Runde-3-Änderung

Geprüfter Diff `b953ebd..dc49e12`:
- `core/internal/store/migrations/0002_audit_log.sql` – `seq` trägt jetzt `CHECK (seq > 0)`; der Insert-Trigger (neu `audit_log_seq_in_order`) lehnt jede ausdrückliche `seq` ab, die nicht `1 + max(sqlite_sequence.seq, max(seq))` ist.
  - Reihenfolge BEFORE-Trigger vor CHECK in SQLite bestätigt die Logik: bei `seq = -1` bzw. `0` ist `NEW.seq > 0` falsch, der Trigger greift nicht, aber die CHECK-Bedingung schlägt fehl (`badSeq`-Fälle in `TestTriggers`) – kein Widerspruch zum vorher gefundenen Security-1-Mangel aus Runde 2.
  - Für `seq = MaxInt64`, Sprünge (`?+2`) und `INSERT OR REPLACE` mit `MaxInt64` greift der Trigger selbst (alle als `appendOnly` erwartet, Fälle vorhanden).
  - `max(seq)` zusätzlich zu `sqlite_sequence` ist eine sinnvolle Absicherung gegen eine manipulierte `sqlite_sequence`-Zeile; Kosten bleiben O(log n) dank Primärschlüsselindex auf `seq`.
  - Migrationskommentar nennt jetzt explizit das undokumentierte `-1`-Verhalten unter den geprüften Treiberversionen (3.45, 3.54) – das in Runde 2 als niedriger Befund genannte Risiko ist damit sichtbarer gemacht und bleibt fail-safe (blockiert im Zweifel normale Appends statt stillschweigend Duplikate zuzulassen).
- `core/internal/audit/audit_test.go` – `TestTriggers` um 9 Fälle erweitert (Text-/Real-Koerzierung einer bestehenden `seq`, `-1`, `0`, Sprung, `MaxInt64` pur und per `REPLACE`, nächste Nummer, `NULL`). Nach **jedem** Fall – auch den erfolgreichen – prüft der Test zusätzlich, dass ein nachfolgendes `Append` gelingt und eine höhere `seq` erhält; das deckt genau das in der vorigen Runde offene Risiko ab, dass ein zu strenger Trigger normale Inserts blockiert.
- `core/internal/audit/doc.go` – Beschreibung konsistent auf „nur die nächste freie Nummer, CHECK seq ≥ 1“ angepasst.

Die in `build.md` beschriebenen Gegenproben (CHECK entfernt, `NEW.seq > 0 AND` entfernt, Trigger aus Runde 2 ohne CHECK, `WHEN 0`) sind plausibel und decken genau die Fälle ab, die sie laut Beschreibung reproduzieren sollen; mit den vorliegenden, grün laufenden Tests ist die Behauptung nachvollziehbar, auch ohne jede Gegenprobe selbst erneut auszuführen.

## Prüfung gegen Akzeptanzkriterien

- AK 1: Migration bleibt bewusst `0002` im Worktree – wie vorgegeben kein Befund.
- AK 2–9: weiterhin durch die tabellengetriebenen Tests abgedeckt; Runde 3 verschärft ausschließlich AK 4/AK 9 (Trigger-Härtung gegen Sprünge und negative/Null-`seq`), ohne bestehende Abdeckung zu verringern. Keine Verhaltensänderung bei `Append`, `List`, `ListBySubject`, `Purge`.
- Aus Runde 2 offene niedrige Befunde: Treiberversion im SQL-Kommentar vermerkt (Code 2-1, übernommen) – erledigt. `ListBySubject`-Scan über `target_id` (Security 2, Runde 1/2) unverändert, weiterhin spec-konform und als Hinweis für später vermerkt, kein neuer Mangel.

## Einfachheit / Stabilität / Ressourcen

- Keine neue Abhängigkeit, keine neue Abstraktion; die Trigger-Bedingung ist reine SQL-Arithmetik, kein zusätzlicher Code-Pfad in Go.
- Kein Polling, keine unbegrenzten Schleifen; `MAX(seq)` wird vom SQLite-Planer über den Primärschlüssel-Index statt per Tabellenscan aufgelöst.
- Fehlerpfade bleiben mit `%w`/`ErrInvalidEntry` gekapselt; keine Personendaten in Fehlermeldungen, Kommentaren oder `slog`.
- Trigger-Änderung ist rein additiv/verschärfend, beeinflusst keine anderen Pakete; Blast Radius bleibt auf `audit_log` beschränkt.

Urteil: OK
