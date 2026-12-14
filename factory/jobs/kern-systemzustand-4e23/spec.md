# Kern K2-i: Verwaltung → System mit Ampel und Warnungen an Admins

## Ziel
Admins merken heute erst, dass etwas klemmt, wenn der Verein es merkt: Backup veraltet, Zertifikat pausiert, Platte voll, Modul gestört. Fehlercodes wie `structure_*` verweisen auf `journalctl`, und das setzt eine Shell voraus. Danach zeigt *Verwaltung → System* den Zustand als Ampel und eine lesbare Fehlerliste. Bei Gelb oder Rot erhalten Admins eine Kern-Benachrichtigung, die sich höchstens einmal pro Woche wiederholt.

## Umfang
- **Neues Paket `core/internal/syshealth`**: `Check{ID, Level (ok|warn|error|unknown), Code, Since, Detail map[string]string}`. Der Aufbau entspricht `Service.Report(ctx) Report{Checks, Events, CheckedAt}`. Prüfungen (Schwellen als Konstanten):
  - `backup` über die **Schnittstelle für K1**:
    ```go
    type BackupState struct { Configured bool; LastSuccess, LastFailure time.Time; FailureCode string }
    type BackupSource interface { BackupState(ctx context.Context) (BackupState, error) }
    ```
    Bis K1 kommt, liest eine Übergangsquelle den letzten `backup.create` aus dem Prüfprotokoll. Nie gelaufen ergibt warn `backup_missing`. Älter als 48 h ergibt warn `backup_stale`, älter als 7 Tage error. Liegt der letzte Fehlschlag nach dem letzten Erfolg, gilt error `backup_failed`. K1 ersetzt nur die Quelle.
  - `tls` aus `certs.Status`: `paused` ergibt error. Läuft ein Zertifikat in weniger als 14 Tagen ab, gilt warn, bei weniger als 3 Tagen error. Ist TLS aus (eigener Reverse-Proxy), gilt ok mit Hinweis.
  - `disk` per `statfs` für das Datenverzeichnis des Kerns und das Docker-Datenverzeichnis (rootless, Pfad aus der Konfiguration bzw. Standard des Pakets). warn ab 85 % belegt oder unter 2 GiB frei, error ab 95 % oder unter 500 MiB frei. `statfs_other.go` liefert `unknown`.
  - `modules` aus `modules.Client.Modules`: Ist ein installiertes, aktiviertes Modul nicht `running` oder `unhealthy`, gilt error `module_down` mit Modul-ID. Ist der Supervisor nicht erreichbar, gilt error `supervisor_unreachable`. Für `update_available` aus dem Katalog gibt es ein warn `module_update` (damit erledigt sich die „Erinnerung an verfügbare Updates“ aus dem Backlog, Zeile 407).
  - `core_update` über die Schnittstelle `UpdateSource{ Latest(ctx) (version, kind string, err error) }`. In diesem Job gibt es keine Implementierung, die Prüfung steht auf `unknown` „noch nicht eingerichtet“ (siehe Später).
- **Fehlerliste**: Ringpuffer im Speicher mit den letzten 100 Ereignissen `{at, area, code}`, ohne Texte, Pfade, Hosts oder Personen. Er geht beim Neustart verloren, das steht so in der Hilfe. Einträge kommen aus Statuswechseln der Prüfungen nach warn/error und aus den Transport-Fehlern `structure_conflict`, `structure_invalid`, `too_many_structure_steps` sowie `backup`/`tls`-Fehlschlägen. Die Oberfläche übersetzt Codes über i18n.
- **Hintergrundlauf** im Kern alle 15 min (Ticker wie in `main.go`, mit Zeitlimit je Prüfung). Abgerufen wird der zuletzt gerechnete Bericht, `?refresh=1` rechnet neu (höchstens einmal pro Minute).
- **Benachrichtigungen**: Quelle `core.system`, Arten `system.backup|tls|disk|module|update`, Empfänger `Recipient{Role: "admin"}`, `Importance` high bei error, normal bei warn. Titel und Text de+en kommen aus `core/internal/i18n` und tragen nur Prüfung, Stufe und Modul-ID. Der Link führt auf `/verwaltung/system`. **Entprellung ohne Migration** über `Notification.Key = "system.<check>[.<modul>].<level>.<ISO-Jahr-Woche>"`: Ein Zustand meldet sich höchstens einmal pro Woche, auch über Neustarts hinweg (`notification_keys`, KeyTTL 7 Tage). Die Rückkehr nach ok meldet nichts.
- **API**: `GET /api/v1/system/health` mit `core.system.read`. **CLI**: `vos system health` (Tabelle, `--json`). Exit 0 bei ok, 1 bei warn/error.
- **Oberfläche**: Seite `web/app/src/pages/admin-system.tsx` (Bereich `system` in der Verwaltung, Kachel auf der Admin-Startseite mit Gesamtampel). Je Prüfung eine Zeile mit Ampel-Symbol, Text, Seit und Handlungshinweis samt Link (Backup → Hilfe backup, TLS → Domain, Modul → Module). Darunter die Fehlerliste (Zeit, Bereich, verständlicher Text zum Code). Material-3-Tokens. Die Ampel steht nie nur in Farbe, sondern immer mit Symbol und Text.
- **Hilfe** `docs/hilfe/{de,en}/system.md`. Die Hinweise in `transport-struktur.md` verweisen auf die Fehlerliste statt auf `journalctl`. Backlog-Zeile 328 (TLS-Benachrichtigung) wird als erledigt markiert.
- Keine Kern-Migration nötig.

## Nicht im Umfang
Signierte Release-Info, Erkennung von Kern-Updates, Unterscheidung Sicherheits- oder Funktionsupdate, `install.sh` (unattended-upgrades, Firewall), Selbstheilung, Mails an Admins und Schwellen, die der Admin einstellt.

## Akzeptanzkriterien
1. Tabellengetriebene Tests in `syshealth` decken jede Prüfung mit Grenzwerten ab (48 h, 7 d, 14 d, 3 d, 85/95 %, 2 GiB/500 MiB, `paused`, Modul `exited`/`unhealthy`, Supervisor weg). Uhr, Statfs, Zertifikats- und Modulquelle sind injiziert.
2. Die Übergangsquelle für Backups liefert aus Prüfprotokoll-Einträgen den letzten Erfolg (Test mit `store` im Speicher). Ein Fake von `BackupSource` ersetzt sie ohne weitere Änderung (Test).
3. Ein Lauf mit warn erzeugt genau eine Benachrichtigung für Konten mit Rolle `admin`. Ein zweiter Lauf in derselben ISO-Woche erzeugt keine, ein Lauf in der Folgewoche erzeugt wieder eine. Ein Wechsel warn→error erzeugt sofort eine (Test).
4. Benachrichtigungen, Fehlerliste und Logs enthalten keine Hostnamen, Pfade, Konto- oder Mitglieds-IDs (Test prüft Titel, Text und Events auf bekannte Werte).
5. `GET /api/v1/system/health` liefert 401 ohne Sitzung und 403 ohne `core.system.read`. Mit dem Recht kommt das dokumentierte JSON. `refresh=1` rechnet innerhalb von 60 s nur einmal (Test).
6. Ein Transport-Fehler `structure_conflict` erscheint in der Fehlerliste mit Zeit und Code. Der Puffer behält höchstens 100 Einträge (Test).
7. `vos system health` zeigt die Tabelle bzw. `--json` und endet mit Exit 0/1 (Test der CLI gegen einen Fake-Server).
8. Die Seite zeigt Ampel, Hinweise und Fehlerliste. Vitest deckt ok, warn, error, `unknown` und den Fehler 403 ab. `i18ncheck` ist grün für de+en (Seite, Codes, Kern-Texte der Benachrichtigungen).
9. `./scripts/browsercheck --core` ist für `/verwaltung/system` grün: 360 px und Desktop, hell und dunkel, CSP, axe ohne Verstöße.
10. `./scripts/check` ist grün. Die Hilfe `system.md` in de+en ist vorhanden und von der Seite aus verlinkt.

## Sicherheit & Datenschutz
- Lesen nur mit `core.system.read`, Benachrichtigungen nur an die Rolle `admin`. Module sehen nichts davon und erhalten keinen neuen Modul-Endpunkt.
- Es entstehen keine neuen personenbezogenen Daten. Die Benachrichtigungen unterliegen den bestehenden Fristen (90 Tage, `docs/datenschutz/benachrichtigungen.md`). Die Fehlerliste liegt nur im Speicher.
- `Detail` enthält nur Werte aus einer Positivliste (Prozent, Tage, Modul-ID, Code). Hostnamen und Pfade erscheinen nur in der Antwort an berechtigte Admins und nie in Benachrichtigungen oder Logs.
- `statfs` und das Lesen des Docker-Pfads laufen ohne zusätzliche Rechte. Ist der Pfad nicht lesbar, wird die Prüfung `unknown`, nicht error.

## Bedienung
Die Seite ist kein Assistent. Steht `backup` auf `backup_missing`, zeigt die Seite einen Hinweis mit „Später“ (erinnert auf der Startseite) und „Jetzt nicht“ (blendet den Hinweis aus) und verweist auf den Backup-Assistenten aus K1. Solange K1 fehlt, verweist er auf die Hilfe backup. Alle Texte laufen über i18n (de+en), auch die Code-Texte der Fehlerliste.

## Vorbild
Home Assistant „Repairs“/System-Health: Jede Prüfung liefert Stufe, Code und Handlungshinweis, die Oberfläche übersetzt. Cockpit-Übersicht: eine Seite mit Ampel je Bereich.

## Später
- **K2-ii Kern-Update verfügbar**: signierte Release-Info (`release.json` mit Version, `kind: security|feature` und Datum, signiert wie `SHA256SUMS`, erzeugt von `scripts/release`) an fester Adresse unter `release_url`. Eine `UpdateSource`-Implementierung in `coreupdate` prüft sie täglich. Sicherheitsupdates melden sich als error mit `Importance` high (CRA).
- **K2-iii install.sh**: unattended-upgrades (nur Sicherheits-Updates von Debian) und eine Firewall (nftables, 22/80/443 offen) jeweils mit Rückfrage. `--yes` übernimmt die Empfehlung, `--no-unattended`/`--no-firewall` sind das Opt-out. Beides ist idempotent und erkennt vorhandene ufw/nftables-Regeln, ohne sie zu überschreiben. Die Systemseite zeigt, ob beides aktiv ist.
- Fehlerliste dauerhaft speichern (Migration ab 0048) und weitere Quellen anschließen (Kern-Update-Ergebnis, Import).
- Schwellen einstellbar, Mail an Admins zusätzlich zur Benachrichtigung, Benachrichtigung „behoben“.
