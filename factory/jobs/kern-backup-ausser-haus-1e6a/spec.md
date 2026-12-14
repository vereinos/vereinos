# Kern K3-i: Backup automatisch außer Haus per WebDAV, Anzeige der letzten Übertragung

## Ziel
Die verschlüsselten Backups aus K1 liegen auf derselben Platte wie die Daten; gegen Plattenschaden, Diebstahl oder Brand muss heute jemand nachts von Hand `scp` aufrufen. Danach kopiert der Server jede Nacht alle vollständigen Backups (Kern und Module) selbst auf einen WebDAV-Speicher (Nextcloud, Hetzner Storage Box, NAS). Verwaltung → Backup und der Systemzustand zeigen, wann die letzte Übertragung gelang.

## Umfang
Entscheidungen (Annahmen):
- **Erster Zieltyp ist WebDAV**: nur `net/http` + `encoding/xml`, **keine neue Abhängigkeit**, deckt Nextcloud, Storage Box und Synology ab. SFTP bräuchte über `golang.org/x/crypto/ssh` (schon im Modul) hinaus `github.com/pkg/sftp` als neue Abhängigkeit oder einen eigenen SFTP-v3-Client; S3 geht mit SigV4 in der Standardbibliothek. Beides: Später.
- **Zugangsdaten nicht in der Datenbank und nicht im Kern-Prozess**: `/etc/vereinos/backup-offsite.json` (root, `0600`), an den Upload-Dienst nur per systemd `LoadCredential=`. Ein übernommener `vos-core` (am Netz) kann die Kopien außer Haus so weder lesen noch löschen. **Migration 0047 wird nicht gebraucht und zurückgegeben.**
- **Einrichten in K3-i nur im Terminal als root**; ein Assistent in der Oberfläche folgt (Später), weil er einen Root-Teil wie `vos-backup-key.path` braucht.
- Die Backup-Ordner gehören `vereinos` bzw. `vereinos-supervisor` (je `0700`). Hochladen übernimmt ein eigener Systembenutzer `vereinos-offsite` mit nur `CAP_DAC_READ_SEARCH`, der im Dienst außer den Backup-Ordnern (nur lesend), seinem Statusordner, CA-Zertifikaten und Namensauflösung nichts sieht.

Bauteile:
- `core/internal/offsite` (neu): Konfiguration `{type:"webdav", url, user, password, keep_days}` lesen/prüfen; WebDAV-Client (`PROPFIND` Depth 0/1, `PUT`, `MOVE`, `DELETE`); `Push(ctx, dirs, cfg)`; Status schreiben/lesen.
- CLI `vos-core backup offsite setup --url <https-url> --user <name> --password-stdin [--keep-days 30]` (nur root; Passwort nie als Argument; prüft die Verbindung per `PROPFIND` Depth 0 auf den Zielordner; schreibt die Datei atomar; vorhandene nur mit `--replace`). `vos-core backup offsite push` (für den Dienst; liest `$CREDENTIALS_DIRECTORY/offsite`). `vos-core backup offsite status` (Statusdatei lesbar ausgeben).
- Ablauf `push`: beide Ordner (`/var/backups/vereinos/core`, `/modules`) lesen; nur reguläre Dateien, deren Name `backup.ParseFileName` erfüllt und deren `.sha256` daneben liegt; keine Symlinks, keine `.part`. Ziel flach im Zielordner. Fehlt eine Datei dort oder hat eine andere Größe: `PUT <name>.vos-upload` gestreamt mit `Content-Length` (nicht `.part`, das sperrt Nextcloud), Größe per `PROPFIND` prüfen, `MOVE` auf den Namen, danach dieselbe Folge für `.sha256`. Älteste zuerst. Verwaiste `*.vos-upload` räumt der nächste Lauf weg. Erst wenn alle Übertragungen gelungen sind: Rotation außer Haus je Art wie `backup.Rotate` (älter als `keep_days`, 1–3650, Standard 30; die 3 neuesten bleiben; fremde Dateien nie).
- Statusdatei `/var/lib/vereinos-offsite/status.json` (`StateDirectory`, Ordner `0755`, Datei `0644`, atomar): `{"at","result":"ok|failed","code","last_ok","uploaded"}`; keine URL, kein Benutzer, keine Pfade. Codes: `config_invalid`, `unreachable`, `tls`, `timeout`, `auth`, `not_found`, `quota`, `redirect`, `size_mismatch`, `server`, `local_read`, `failed`.
- Packaging: `vos-backup-offsite.service` (oneshot, `User=vereinos-offsite`, `AmbientCapabilities=`/`CapabilityBoundingSet=CAP_DAC_READ_SEARCH`, `LoadCredential=offsite:/etc/vereinos/backup-offsite.json`, `ExecCondition` wie K1: ohne Datei „übersprungen“, `TemporaryFileSystem=`/`BindReadOnlyPaths=` so, dass `/var/lib/vereinos*`, `/etc/shadow`, `/home` nicht sichtbar sind, `RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6`, `Nice=10`, `IOSchedulingClass=idle`, `TimeoutStartSec=6h`) und `.timer` (05:00, `RandomizedDelaySec=1h`, `FixedRandomDelay=yes`, `Persistent=true`, eingeschaltet wie die K1-Timer); Eintrag in `sysusers.conf`; Tests in `packaging/packaging_test.go`, `check-units`.
- `backupstatus`: `Report.offsite = {configured, last_run, result, code, last_ok}`; `configured` = `/etc/vereinos/backup-offsite.json` existiert als reguläre Datei (nur `Lstat`, nie lesen). `syshealth`: neue Prüfung `backup_offsite` über eine `OffsiteSource`.
- Oberfläche `web/app/src/pages/admin-backup.tsx`: Abschnitt „Außer Haus“ (Stand, letzte gelungene Übertragung, Fehlertext je Code) bzw. Hinweis mit Link zur Hilfe; Texte de + en; Hilfe `docs/hilfe/{de,en}`.
- Doku: `docs/backup.md` („Kopie außer Haus“ neu, Zeitplan, Logs), `docs/datenschutz/backup.md`, `docs/systemzustand.md`.

## Nicht im Umfang
SFTP, S3, mehrere Ziele, Einrichten im Browser, Wiederherstellen direkt vom Ziel, Bandbreitenbegrenzung, Prüfsumme auf dem Ziel nachrechnen (WebDAV kann das nicht einheitlich), zusätzliche Verschlüsselung (die Dateien sind schon age-verschlüsselt), Benachrichtigung über einen eigenen Weg (läuft über `syshealth`).

## Akzeptanzkriterien
1. `setup` ohne root, mit `http://`, mit Benutzer/Query/Fragment in der URL, ohne Passwort auf stdin oder mit `--keep-days` außerhalb 1–3650: Exit 2, nichts geschrieben. Gültig: Verbindung geprüft (`207` nötig, sonst Exit 1 mit Code), Datei atomar mit `0600`/root; vorhandene Datei ohne `--replace` bleibt bytegleich (Test mit `httptest.NewTLSServer`).
2. `push` gegen einen WebDAV-Fake überträgt alle vollständigen Backups beider Ordner samt `.sha256` in der Folge `.vos-upload` → Größenprüfung → `MOVE`; ein zweiter Lauf überträgt nichts (Test).
3. Dateien ohne `.sha256`, `.part`-Dateien, Symlinks und fremde Namen werden nie übertragen (tabellengetriebener Test).
4. Bricht ein `PUT` ab, existiert auf dem Ziel keine Datei mit endgültigem Namen; der nächste Lauf entfernt die `.vos-upload` und überträgt neu (Test).
5. Rotation außer Haus löscht je Art nur eigene Backups älter als `keep_days`, behält die 3 neuesten, fasst fremde Dateien nie an und läuft nach einem Fehler im selben Lauf gar nicht (Test).
6. Fehler werden auf die Codes in „Umfang“ abgebildet (401/403, 404/409, 507, 5xx, Weiterleitung, Zeitlimit, TLS-Fehler, falsche Größe); Weiterleitungen werden nie verfolgt, `Authorization` geht nur an Host und Port der konfigurierten URL (Test je Code).
7. Nach jedem Lauf mit Konfiguration steht in der Statusdatei `at`, `result`, `code`, `last_ok` (bleibt nach Fehlschlag erhalten) und `uploaded`; sie enthält weder URL noch Benutzer noch Pfad (Test).
8. Ein eindeutiges Testpasswort taucht in keinem Log, keiner Ausgabe, keinem Fehlertext und keiner Statusdatei auf, in allen Erfolgs- und Fehlerpfaden von `setup` und `push` (Test).
9. `packaging_test.go` prüft Unit und Timer wie in „Umfang“ (Benutzer, einzige Capability, `LoadCredential`, Sichtbarkeit der Pfade, `ExecCondition`, Zeitplan); `check-units` ist grün. Abnahme auf der Debian-VM (`docs/abnahme-debian-vm.md` ergänzen): `systemctl start vos-backup-offsite` überträgt auf eine Storage Box oder Nextcloud; `systemd-run -p User=vereinos-offsite …` mit denselben Pfad-Einstellungen kann `/var/lib/vereinos/core.db` und `/etc/shadow` nicht lesen.
10. `GET /api/v1/system/backup` enthält `offsite`; ohne Konfigurationsdatei `configured:false`, ohne Statusdatei `last_run:null` (Handler-Test).
11. `syshealth` `backup_offsite`: nicht eingerichtet ok `offsite_off`; letzter Fehlschlag nach `last_ok` error `offsite_failed` (Detail `code`); `last_ok` älter als 48 h warn `offsite_stale`, älter als 7 Tage error; eingerichtet, aber noch nie gelungen: warn `offsite_missing`; Datei unlesbar unknown `backup_unreadable` (Tabellentest).
12. Verwaltung → Backup zeigt den Abschnitt „Außer Haus“ für jeden Zustand aus Kriterium 10/11 (vitest); `./scripts/browsercheck --core` ohne Befunde; `./scripts/check` grün; alle neuen Texte de + en.

## Sicherheit & Datenschutz
- Nur die age-verschlüsselten `.tar.age` und `.sha256` verlassen den Server; der Server kann sie nicht entschlüsseln, der Speicheranbieter auch nicht.
- Zugangsdaten: nur root-Datei `0600` → `LoadCredential`; nie in DB, Kern-Prozess, Argumenten, Umgebung, Logs, Prüfprotokoll oder Statusdatei. Nur HTTPS mit System-CAs, keine Option zum Abschalten der Zertifikatsprüfung.
- Upload-Dienst: eigener Benutzer, eine Capability, kein Zugriff auf Kerndaten, Supervisor-Zustand oder Docker; Logs nur Art, Anzahl, Bytes, Dauer, Code (wie K1 „Logs“).
- Lesen der Statusanzeige: `core.system.read` oder `core.modules.manage` wie K1. `PROPFIND`-Antworten höchstens 8 MiB, XML ohne externe Entitäten.
- Datenschutz: neuer Speicherort bei einem Auftragsverarbeiter (AV-Vertrag nötig, Hinweis in `docs/datenschutz/backup.md`); Löschfrist außer Haus = `keep_days` (Standard 30 Tage, Rotation durch den Server); Löschungen nach Art. 17 erreichen die Kopien erst mit deren Rotation (wie lokal).
- Restrisiko (dokumentieren): Wer root auf dem Server hat, kann die Kopien außer Haus löschen; Schutz dagegen ist ein Ziel mit Versionierung/Papierkorb (Nextcloud, Storage-Box-Schnappschüsse).

## Bedienung
Kein Assistent in K3-i. Abschnitt „Außer Haus“ auf Verwaltung → Backup: eingerichtet → „Letzte Übertragung: vor 6 Stunden“ bzw. Fehlerkarte mit verständlichem Text je Code und Hinweis auf `sudo journalctl -u vos-backup-offsite`; nicht eingerichtet → kurzer Hinweis „Noch keine Kopie außer Haus“ mit Link zur Hilfe (Befehl `sudo vos-core backup offsite setup …`). Material-3-Tokens, auf dem Handy lesbar, alle Texte über i18n.

## Vorbild
Home Assistant (Backup-Orte als eigene „Agents“, je Ort „zuletzt hochgeladen“), restic/rclone (unter Zwischennamen hochladen, dann umbenennen; idempotentes Nachholen), systemd-Credentials für Geheimnisse statt Konfigurationsdatei des Dienstes.

## Später
K3-ii Einrichten im Browser (Assistent mit „Später“/„Jetzt nicht“, Root-Teil wie `vos-backup-key.path`, Verbindungstest); K3-iii SFTP (Abwägung `pkg/sftp` vs. eigener SFTP-v3-Client auf `x/crypto/ssh`, Host-Key-Pinning); K3-iv S3 (SigV4 per `net/http`, Object Lock); mehrere Ziele; Bandbreitenlimit; „Jetzt übertragen“-Knopf; Prüfen einer Kopie außer Haus (`verify` nach Download).
