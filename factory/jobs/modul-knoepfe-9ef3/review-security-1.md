# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: `POST /api/v1/modules/{id}/start|stop` und `POST /api/v1/modules/backups` laufen über `manage()` (`core/internal/modules/manage.go:101`, `access.ModulesManage` auf dem Server) und `freshForWeb` (`actions.go:96`, Browser ohne frische Sitzung → `403 reauth_required`, bevor der Body gelesen wird). Die Oberfläche blendet nur aus; neue Wege oder Rechte gibt es nicht. Modul-ID per `manifest.ValidID` geprüft, Backup-Body strikt (`DisallowUnknownFields`, genau eins von `module`/`all`, kein Rest nach dem JSON).
- Sperren bei `update`/`restore_pending` greifen auf dem Server: `startInstalled` → `lockInstalled(…, true)` → `refuseWhileUpdating`; Backup in `backup.go:274` ebenfalls `refuseWhileUpdating` (Code `updating`). Anhalten bleibt erlaubt (`lockInstalled(…, false)`), wie in der Spezifikation. Die Sperre in der Oberfläche ist nur zusätzlich.
- Feld `update`: der Supervisor gibt nur die Phase aus (`status.go` `updatePhase`), keine Versionen, Digests oder Backup-Pfade aus der Markierung. Ein Lesefehler zählt als `updating` (sicherer Fall). Der Kern bildet unbekannte Werte auf `updating` ab (`client.go` `updatePhase`), die Oberfläche ebenso (`toUpdate`, auch `null`). Für nicht verwaltete Module ist es immer `""`. Die Liste bleibt hinter `core.system.read`/`core.modules.manage` (`mayRead`).
- `no_recipients`: Sentinel `ErrNoRecipients` nur bei fehlender oder schlüsselloser Empfängerdatei. Falsche Rechte oder ein falscher Besitzer bleiben `ErrUsage` ohne Code, werden also nicht als „Schlüssel fehlt“ verschleiert. Zum Kern geht nur der Code; die Meldung mit dem Dateipfad bleibt im Supervisor (Wire-Job hat kein Meldungsfeld). Der Kern lehnt unbekannte Codes ab (`wireJob.check`, Allowlist `jobCodes`), die Oberfläche hat eine eigene Allowlist `JOB_CODES`.
- Modulgrenzen: kein neuer Weg zum Supervisor. Der Kern spricht weiter nur über den vorhandenen Socket-Client (`/v1/modules`, `/v1/jobs`), die Oberfläche nur mit `/api/v1/modules…`. Module berühren dieses Feature nicht.
- Eingaben und Oberfläche: Pfade mit `encodeURIComponent`, kein `dangerouslySetInnerHTML`, Hilfe-Links über `helpHref` mit festen Zielen.
- Geheimnisse und DSGVO: keine neuen personenbezogenen Daten, kein Logging von Personendaten. Die neue Log-Warnung enthält nur Modul-ID und Fehler. Prüfprotokoll `module.*_requested`/`job_started` bleibt unverändert.
- Lieferkette: keine neuen Abhängigkeiten (Go und web).
- Tests: `go test` für `backup`, `modules` und `supervisor` grün.

Urteil: OK
