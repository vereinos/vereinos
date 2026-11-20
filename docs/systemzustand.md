# Systemzustand

*Verwaltung → System* zeigt Admins, wie es dem Server geht, ohne Shell: eine Ampel je Prüfung, eine lesbare Fehlerliste und Benachrichtigungen an die Rolle `admin`. Paket `core/internal/syshealth`, Verdrahtung in `core/cmd/vos-core/syshealth_wiring.go`, Hilfe für Admins unter [`hilfe/de/system.md`](hilfe/de/system.md).

## Prüfungen

Jede Prüfung liefert `Check{ID, Level, Code, Since, Detail}`. `Level` ist `ok`, `warn`, `error` oder `unknown`. Die Gesamtstufe ist die schlechteste aus `ok`, `warn` und `error`; `unknown` färbt die Ampel nicht. `Since` ist der Zeitpunkt, seit dem Stufe und Code gleich sind (im Speicher, nach einem Neustart ab dem ersten Lauf). Jede Prüfung hat ein Zeitlimit von 10 Sekunden; `statfs` läuft dafür in einer eigenen Goroutine, deren Ergebnis nach dem Zeitlimit verworfen wird (ein hängender Mount blockiert so keinen späteren Lauf, die Goroutine endet erst, wenn der Mount antwortet). Je Pfad ist höchstens ein `statfs` offen: Läuft der vorige noch, meldet die Prüfung sofort unknown `disk_unreadable` und startet keinen weiteren Aufruf, damit ein dauerhaft hängender Mount nicht je Lauf einen blockierten Thread hinzufügt. Logs nennen bei einer fehlgeschlagenen Quelle nur die Art (`timeout`, `canceled`, `unreachable`, `permission`, `network`, `failed`), nie den Fehlertext mit Socket-Pfad, Datei oder URL.

| Prüfung | Quelle | Stufen und Codes |
|---|---|---|
| `backup` | `BackupSource` (Backup-Status aus K1, `backupstatus.Report.Summary`) | nie gelaufen oder nicht eingerichtet: warn `backup_missing`; älter als 48 h: warn `backup_stale`, älter als 7 Tage: error `backup_stale`; letzter Fehlschlag nach dem letzten Erfolg: error `backup_failed`; Quelle nicht lesbar: unknown `backup_unreadable` |
| `backup_offsite` | `OffsiteSource` (Statusdatei von `vos-backup-offsite`, `backupstatus.Source.Offsite`) | nicht eingerichtet: ok `offsite_off` (freiwillig); letzter Fehlschlag nach der letzten gelungenen Übertragung (oder noch keine): error `offsite_failed` mit Detail `code` (und `days` seit der letzten gelungenen); eingerichtet, aber noch nie gelungen: warn `offsite_missing`; letzte gelungene älter als 48 h: warn `offsite_stale`, älter als 7 Tage: error; Statusdatei nicht lesbar: unknown `backup_unreadable`. Benachrichtigungen mit derselben Art wie `backup` (`system.backup`) |
| `tls` | `certs.Status` | `tls: "off"`: ok `tls_off` (eigener Reverse-Proxy); ein Host `paused`: error `tls_paused`; Zertifikat endet in unter 14 Tagen: warn `tls_expiring`, unter 3 Tagen oder abgelaufen: error; bestellt ohne Zertifikat: ok `tls_pending` |
| `disk` | `statfs` auf `data_dir` und `/var/lib/vereinos-docker` (Datenordner des rootless Docker aus `vos-docker.service`) | ab 85 % belegt oder unter 2 GiB frei: warn `disk_low`; ab 95 % oder unter 500 MiB: error. Es zählt das Dateisystem, dem es am schlechtesten geht. Fehlt der Docker-Ordner (Entwicklung), entfällt er; ist ein Pfad nicht lesbar: unknown `disk_unreadable`; ohne `statfs` (Windows): unknown `disk_unsupported` |
| `modules` | Supervisor (`/v1/modules`, Katalog) | je Modul, das nicht läuft oder `unhealthy` ist: error `module_down` mit Modul-ID; je Modul mit `update_available`: warn `module_update`; Supervisor nicht erreichbar: error `supervisor_unreachable`; ohne `supervisor_socket`: unknown `supervisor_off`. Ein Modul mitten im Update oder im Zustand `starting` zählt nicht (Startschonfrist); bleibt ein Modul dauerhaft in `starting`, meldet die Systemseite das nicht – das zeigt nur *Verwaltung → Module* |
| `core_update` | `UpdateSource{Latest(ctx) (version, kind, err)}` | noch keine Quelle: unknown `update_not_configured`; später: warn `core_update_available`, bei `kind: security` error |

Der Supervisor kennt kein „deaktiviert“: Jedes installierte Modul gilt als aktiviert. Die Schwellen sind Konstanten im Paket.

`Detail` enthält nur Schlüssel einer Positivliste (`area`, `code`, `days`, `free_mib`, `kind`, `module`, `percent`, `version`) mit kurzen Werten aus `[A-Za-z0-9._-]`; alles andere fällt weg. Hosts und Pfade erscheinen nirgends.

## Lauf und Abruf

Der Kern prüft eine Minute nach dem Start und dann alle 15 Minuten. `GET /api/v1/system/health` (Recht `core.system.read`, sonst 401 bzw. 403) liefert den zuletzt gerechneten Bericht, beim ersten Abruf rechnet er. `?refresh=1` rechnet neu, höchstens einmal pro Minute; sonst kommt der letzte Bericht. Ein Abruf schickt keine Benachrichtigung. Bricht der Client die Anfrage ab, laufen die Prüfungen trotzdem zu Ende (`context.WithoutCancel`), damit kein Bericht aus abgebrochenen Prüfungen als Scheinfehler gespeichert wird.

```json
{
  "status": "warn",
  "checked_at": "2026-11-18T12:00:00Z",
  "checks": [
    {"id": "backup", "level": "warn", "code": "backup_stale", "since": "2026-11-18T11:00:00Z", "detail": {"days": "3"}},
    {"id": "modules", "level": "error", "code": "module_down", "since": "2026-11-18T11:45:00Z", "detail": {"module": "chat"}}
  ],
  "events": [{"at": "2026-11-18T11:45:00Z", "area": "modules", "code": "module_down"}]
}
```

`vos system health [--refresh] [--json]` zeigt dasselbe als Tabelle; Exit 0 bei `ok` (und `unknown`), 1 bei `warn` oder `error`.

## Fehlerliste

Ein Ringpuffer im Speicher mit den letzten 100 Ereignissen `{at, area, code}`, neueste zuerst, ohne Texte, Pfade, Hosts oder Personen. Er geht beim Neustart verloren. Einträge entstehen, wenn eine Prüfung nach `warn` oder `error` wechselt (also auch bei einem fehlgeschlagenen Backup oder pausierten Zertifikaten), und bei den Ablehnungen eines Transports `structure_conflict`, `structure_invalid` und `too_many_structure_steps` (Bereich `transport`, `transport.Options.Refused`). Die Oberfläche übersetzt die Codes; da Ereignisse kein `detail` haben, nutzt die Fehlerliste für Codes mit Platzhaltern eigene Texte (`system.event.<code>`, sonst `system.code.<code>`).

## Benachrichtigungen

Nur der Hintergrundlauf benachrichtigt: Quelle `core.system`, Arten `system.backup`, `system.tls`, `system.disk`, `system.module`, `system.update`, Empfänger alle aktiven Konten mit der Rolle `admin`, Wichtigkeit `high` bei error und `normal` bei warn, Link `/verwaltung/system`. Titel und Text (de, en) stammen aus `core/internal/i18n` (`system.notify.*`) und nennen nur Prüfung, Stufe und Modul-ID.

Die Entprellung braucht keine Migration: Der Idempotenz-Schlüssel ist `system.<prüfung>[.<modul>].<stufe>.<ISO-Jahr>-W<Woche>`, etwa `system.modules.chat.error.2026-W47`. Über `notification_keys` (7 Tage) meldet sich ein Zustand höchstens einmal pro ISO-Woche, auch über Neustarts. Ein Wechsel von warn nach error hat einen neuen Schlüssel und meldet sich sofort. Die Rückkehr nach ok meldet nichts. Fristen der Benachrichtigungen: [Datenschutz](datenschutz/benachrichtigungen.md).

## Oberfläche

`web/app/src/pages/admin-system.tsx`: Gesamtampel mit Symbol und Text, je Prüfung eine Zeile mit Symbol, Stufe, Text, „Seit“ und Link (Backup → Backup-Seite, Zertifikate → Domain, Module → Module, Supervisor, Speicherplatz und VereinOS-Update → Hilfe), darunter die Fehlerliste. Ohne Backup ein Hinweis mit „Backup einrichten“ (Assistent der Backup-Seite), „Später“ (die Erinnerung des Backup-Assistenten auf der Startseite der Verwaltung bleibt) und „Jetzt nicht“ (blendet auch diese Erinnerung aus); die Wahl liegt im `localStorage` des Geräts, und der Hinweis sagt das. „Jetzt prüfen“ meldet über eine Statuszeile „Wird geprüft …“, danach „Geprüft.“ oder innerhalb der Minutensperre „Gerade erst geprüft.“ (gleiches `checked_at`). Die Kachel „System“ auf der Startseite der Verwaltung trägt die Gesamtstufe als Text.

## Später

Kern-Updates aus einer signierten Release-Info (K2-ii), dauerhafte Fehlerliste, einstellbare Schwellen, Mail an Admins.
