# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
1. [niedrig] `modules/imkerei/internal/store/batches.go:359-392` (`createReplay`) – `want := slices.Sorted(slices.Values(hiveIDs))` vergleicht gegen die geladenen `have`-Zeilen ohne vorherige Duplikat-Entfernung. Enthält `hiveIDs` ein Volk doppelt (z. B. ein erneuter Klick mit fehlerhaft gebautem Body), antwortet eine echte Wiederholung mit `409` statt mit dem heutigen `400` „Duplicate hiveId“, weil `createReplay` vor der Duplikat-Prüfung läuft. Spec und Store-Test decken diesen Randfall nicht ab (nur „more hives“ mit Duplikat gegen eine *bestehende, nicht doppelte* Menge wird getestet → korrekt `ErrIDTaken`). Betrifft nur einen am Client ohnehin nicht vorkommenden Fall (die Oberfläche baut `hiveIds` nie mit Duplikaten); daher niedrige Einstufung, aber ein kurzer Kommentar oder Test würde die Annahme festhalten.
2. [niedrig] `modules/imkerei/internal/store/migrations/0011_batch_skip_action.sql` – der zusätzliche `UNIQUE INDEX` ist eine sinnvolle Abweichung (im Dokument begründet) und wird durch `TestMigration0011`/`TestBatchReplay` sowie den Nebenläufigkeits-Pfad über `requireRole`-Transaktionen abgedeckt. Kein Normänderungsbedarf, nur zur Kenntnis: Die Spec nennt den Index nicht, die Abweichung ist aber dokumentiert und technisch begründet (vermeidet Tabellenscan je `skip`).

Beide Befunde sind inhaltlich Kleinigkeiten ohne Auswirkung auf die Akzeptanzkriterien; keine hoch/mittel eingestuften Probleme gefunden.

## Prüfung gegen Spec/Build
- Alle zehn Akzeptanzkriterien sind durch benannte, tabellengetriebene Tests abgedeckt (`TestBatchReplay`, `TestMigration0011`, `TestBatchCreateReplay`, `TestBatchStepReplay`, `log_test.go`, `batch.test.tsx`); Reihenfolge Rechte→Wiederholung→Validierung ist in Store und Tests konsistent nachgewiesen.
- Migration 0011 ist additiv (`ALTER TABLE … ADD COLUMN` + partieller `UNIQUE INDEX`), rückwärtskompatibel mit 0006–0010-Daten, in `TestMigration0011` geprüft inkl. Funktionsfähigkeit alter Batches mit den neuen Schritten.
- Idempotenz-Logik (`ErrReplay`/`ErrIDTaken`) folgt konsequent dem bestehenden Muster aus `inspections.go`/`quickchecks.go`; `writeReplayable` vermeidet Code-Duplizierung zwischen `createBatch`, `startBatch`, `skipBatchHive`.
- Eignung für 2g-ii-b: Die serverseitige Idempotenz (client-vergebene `id`/`actionId`, `200` bei Wiederholung, `409` bei Kollision) deckt genau das, was eine Warteschlange mit Wiederholung bei verlorener Antwort braucht; `last_skip_id` ist bewusst personenfrei und nicht in `/vos/records`/`/vos/export` – passt zur in „Später“ skizzierten Offline-Warteschlange.
- Sicherheits-/Datenschutzkriterien eingehalten: Rechteprüfung kommt vor jeder Wiederholungsprüfung (Store-Code und Tests `TestBatchCreateReplay` zeigen dies explizit für alle vier Schritte), `actionId`/`id` erscheinen nicht in Logs (`log_test.go` erweitert).
- Einfachheit/Konventionen: keine neue Abhängigkeit, `apiNoBody` wird wiederverwendet statt verdoppelt (im Build-Dokument begründete, sinnvolle Abweichung von der Spec-Formulierung), `decodeOptional` ist eine kleine, zweckgebundene Ergänzung ohne Überabstraktion.
- Ressourcen: `createReplay`/`SkipBatchHive`-Lookup über `last_skip_id` laufen innerhalb der ohnehin offenen Transaktion, kein Polling, der Unique-Index verhindert einen Tabellenscan je `skip`.

Urteil: OK
