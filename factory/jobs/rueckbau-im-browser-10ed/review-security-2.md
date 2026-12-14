# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 ist behoben. `reserveRollback` ruft unter `h.updates` zuerst `replaceableUpdate` auf (core/internal/modules/rollback.go:104, 117-140). Eine vorhandene Zeile wird über `settleLocked` mit den aktuellen Aufträgen abgeglichen. Bleibt danach eine Zeile, deren `job_id` der Supervisor kennt, antwortet der Server mit `409 busy`. Das gilt für ein laufendes Update und für ein gelungenes, dessen Manifest noch nicht übernommen ist. `busy` kommt auch, wenn die Aufträge oder die Zeile nicht lesbar sind (fail closed). Ersetzt wird nur eine Zeile ohne bekannten Auftrag. Das ist genau der Fall „abgebrochenes Update“, und es lässt sich keine Zeile eines laufenden Auftrags mehr verdrängen. Die Prüfung liegt auf dem Server, nicht in der Oberfläche.
- Kein neues Zeitfenster: `h.updates` wird von der Prüfung bis zum Speichern der `job_id` durchgehend gehalten. Eine Zeile mit leerer `job_id` kann also nicht von einem parallelen Start stammen.
- Neuer Test `TestRollbackPendingUpdate` (läuft / gelungen, aber nicht übernommen / Aufträge nicht lesbar / unbekannt) deckt alle Zweige ab. Bei `busy` werden kein Auftrag gestartet und keine Zeile verändert.
- `RunReplays` im Hintergrund (core/internal/modules/updates.go:315-330): Vorher wird in derselben Transaktion eingereiht und `erase_since` geleert. Fällt die Goroutine aus (Fehler, Zeitlimit, Neustart des Kerns), bleiben die Einträge in `erasure_replays` und werden beim nächsten Start ausgeführt (main.go:380). Es geht keine Löschung verloren. Die Goroutine nutzt `context.WithoutCancel` und hat ein Zeitlimit von 10 Minuten. `replaying` sorgt dafür, dass nur eine Goroutine auf einmal löscht, Goroutinen entstehen nur je erfolgreichem Rückbau mit Daten. Gleichzeitige Läufe mit dem Start-Replay schaden nicht, weil `replayErasures` idempotent ist (`ErrNotFound` wird zu `Enqueue`). Hängende Module blockieren `h.updates` nicht mehr.
- Logs: Neue Meldungen enthalten nur Modul-ID, Version, Job-ID und Fehler, keine personenbezogenen Daten.
- Supervisor: Die Zeiten in CLI-Warnung und Erfolgsausgabe stehen jetzt in Ortszeit (`localTime`). Die Ausgabe ist nur lokal sichtbar und ändert keine Logik. Der Hinweis auf das Nachholen der Löschungen nach einem CLI-Rückbau ist vorhanden.
- Lieferkette: keine neuen Abhängigkeiten.
- Tests: `go test ./core/internal/modules/ ./core/internal/supervisor/` und `go test -run Rollback ./core/cmd/vos-core/` grün. `-race` ist im Docker-Image ohne cgo nicht verfügbar.

Urteil: OK
