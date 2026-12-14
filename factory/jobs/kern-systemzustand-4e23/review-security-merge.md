# Security-Review Merge mit K1 (1235113)

Umfang: nur die neue Anbindung `backupStatus` (core/cmd/vos-core/syshealth_wiring.go) an `backupstatus.Source`, Wegfall von `syshealth.AuditBackups`, Rechte des Systemzustands.

## Befunde
1. [niedrig] core/internal/backupstatus/backupstatus.go:136,170,176 – `Report` loggt rohe Fehlertexte (`"err", err`), z. B. `open <Backup-Ordner>: permission denied` oder Fehler des Supervisor-Clients. Durch den Adapter läuft `Report` jetzt zusätzlich alle 15 Minuten (`syshealth.Interval`), also tauchen Pfade öfter im Kern-Log auf. Das sind weder Geheimnisse noch personenbezogene Daten und der Fehler bleibt im Server-Log (er erreicht weder Antwort noch Benachrichtigung). Er weicht aber von der Regel in syshealth ab (`errKind`: in Logs nur die Fehlerart). → Optional in einem späteren K1-Job auch in backupstatus nur die Fehlerart loggen. Kein Blocker.

## Ohne Befund geprüft
- Antwort und Fehlerliste: Der Adapter übernimmt nur `Configured`, `LastSuccess`, `LastFailure` und `FailureCode` aus `Report.Summary()`. Pfade, der Inhalt der Recipients-Datei und Fehlertexte gehören nicht zu `Summary`. `BackupState` gibt immer `nil` als Fehler zurück, deshalb kann kein Fehlertext von backupstatus über syshealth geloggt werden.
- `FailureCode` ist doppelt abgesichert. An der Quelle lässt `backup.ReadRuns` nur gültige Laufmarken durch, für Module prüft `modules/backups.go:99` `Run.Valid()`. Beide verlangen `^[a-z][a-z0-9_]{0,39}$`, `FailedRun` macht aus einem ungültigen Code `failed`. In syshealth filtert `clean()` die Details anschließend gegen `detailKeys` und `^[A-Za-z0-9._-]{1,64}$`. Die Benachrichtigungen (notify.go:74) lesen nur `Detail["module"]` aus den bereinigten Details.
- Module-IDs gelangen nicht in den Backup-Check, weil `backupCheck` nur `code` und `days` setzt.
- Schlüssel: `Configured` ist nur das Ergebnis von `RecipientsState == RecipientsOK`. Der Recipients-Inhalt wird nicht ausgegeben.
- Rechte: Die Systemzustand-API verlangt weiterhin `access.SystemRead` (syshealth/http.go:66). Dieser Merge ändert weder syshealth/http.go noch das Paket access. Für die Backup-Seite, auf die der Hinweis jetzt verlinkt, gelten `SystemRead` oder `ModulesManage` zum Lesen und nur `ModulesManage` zum Einrichten und Ändern (backupstatus/handler.go:113/124/154). Wer nur `core.system.read` hat, bekommt also keine Schreibrechte dazu.
- Modulgrenzen: Der Adapter erreicht den Supervisor nur über den bestehenden Unix-Socket-Client (`modules.NewClient`). Es gibt keinen neuen Zugang für Module.
- Wegfall von AuditBackups: Es bleibt keine Quelle mit Lesezugriff aufs Audit-Log zurück. `newBackupStatus` gibt seinen Fehler jetzt zurück, statt ihn zu verwerfen.
- Tests: `TestBackupStatusAdapter`, `./core/internal/syshealth` und `./core/internal/backupstatus` sind grün.
- Lieferkette: Es gibt keine neuen Abhängigkeiten.

Urteil: OK
