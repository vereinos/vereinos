# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Meldung des Builders); selbst geprüft: `go test -count=1 ./modules/imkerei/...` grün, vitest in web/imkerei (alle 75 Dateien, 2091 Tests, `--testTimeout=60000`, darunter tasks.test.tsx) grün.
## Befunde
1. [niedrig] modules/imkerei/internal/store/tasks.go (DueTaskNotices) – IDs per GROUP_CONCAT mit "," getrennt und per Split zerlegt. Das trägt nur, solange IDs kein Komma enthalten (heute generierte IDs) → optional im Kommentar festhalten.
2. [niedrig] modules/imkerei/internal/store/tasks_test.go – Der Fehlercode 2067 wird nur indirekt durch den bestehenden ErrTaskOpen-Test (Zeile 243) abgedeckt, das genügt, weil der Test die Verzweigung durchläuft → kein Handlungsbedarf.
3. [niedrig] MarkTasksNotified – Eine Transaktion mit einem UPDATE je ID; die Menge ist je Bienenstand klein, `AND notified_on IS NULL` macht den Lauf wiederholbar. Kein Handlungsbedarf.

Geprüft ohne Befund: MarkTasksNotified markiert nur gezählte IDs, ein nach dem Zählen entstandener Task bleibt offen (Test deckt es ab). Die UNIQUE-Erkennung über `*sqlite.Error` per `errors.As` ist robust; `modernc.org/sqlite` steht schon in go.mod. tasknotify nutzt `len(TaskIDs)` und die IDs. Folgeschritte planen: Knopf nur bei abgeschlossener Ernte mit Volk, offline gesperrt, `key` baut den Assistenten neu auf, Bestätigung als `role=status`; Tests decken Nach-„Jetzt nicht“, gesperrtes „Übernehmen“ und die Ernte ohne Volk ab. Das Meldungs-Zeitlimit räumt den Timer im Effekt auf und startet bei neuer Meldung neu. „Rückgängig“ nach „Nicht nötig“ ist umgesetzt und getestet.
Urteil: OK
