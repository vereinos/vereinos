# Backup und Wiederherstellung, verschlüsselt: Kern + PostgreSQL-Module (#17)

## Ziel
Ein Verein auf einem Debian-VPS verliert heute bei einem Plattenschaden, einem Bedienfehler oder einem missglückten Update alles: Kerndaten (`core.db`, `core.key`, Postfach-PDFs) und Moduldaten (PostgreSQL je Modul). Danach gibt es je einen Befehl zum Sichern, Prüfen und Wiederherstellen von Kern und Modulen. Die Sicherungen sind verschlüsselt, und der Server selbst kann sie nicht entschlüsseln. Darauf bauen Timer, Transport (#19) und Updates (#20) später auf.

## Umfang
**Wer sichert was** (Benutzer und Modulgrenzen bleiben getrennt): Der Kern sichert als `vereinos` seine eigenen Daten; der Supervisor öffnet die Kerndatenbank nie. Der Supervisor sichert als `vereinos-supervisor` die Moduldatenbanken per `pg_dump` im Container `db`; der Kern spricht nie mit Docker. Das ergibt zwei getrennte Dateien je Lauf, weil zwei Benutzer schreiben und keiner die Daten des anderen sieht.
- **Neues Paket `core/internal/backup`** (gemeinsam, ohne Importe aus store/auth/supervisor; in `supervisor/imports_test.go` freigeben). Es enthält Format, Ver- und Entschlüsselung, Prüfsummen, Rotation, Prüfung der Ordner und Schlüsselerzeugung.
- **Format:** `vereinos-<art>-<UTC 20261026T031500Z>.tar.age`, Art `core` oder `module-<id>`. Inhalt ist ein unkomprimiertes tar: zuerst `manifest.json` (`format: 1`, `kind`, `created_at`, Programmversion; Kern: `schema_version`; Modul: `id`, `version`, `digest`, PostgreSQL-Image-Digest), dann die Daten, zuletzt `checksums.json` (SHA-256 je Eintrag). Daneben liegt `<datei>.sha256` im `sha256sum`-Format (Transportprüfung ohne Schlüssel). Geschrieben wird über `.part`, `fsync` und Umbenennen; Dateien `0600`.
- **Verschlüsselung: [age](https://age-encryption.org) (`filippo.io/age`, neue Abhängigkeit).** Begründung im Commit: Mit Empfängerschlüsseln (öffentlich) verschlüsseln beide Dienste, ohne ein Geheimnis zu teilen. Das Gegenstück (Identität) liegt **nie** auf dem Server und nie im Backup. Ein eigenes Streaming-Format aus AES-GCM wäre selbst gebaute Krypto (Chunking, Abschneiden). age ist spezifiziert (C2SP), authentisiert jeden Block und erkennt abgeschnittene Dateien. Im Notfall lässt sich ein Backup ohne VereinOS entschlüsseln: `age -d -i key | tar x`. Standard ist der hybride Post-Quanten-Typ (`age1pq1…`, ML-KEM-768+X25519), weil personenbezogene Sicherungen lange außer Haus liegen können; `age1…` (X25519) wird ebenfalls angenommen.
- **Empfängerdatei** `/etc/vereinos/backup-recipients.txt` (root, `0644`, eine Zeile je Empfänger, `#`-Kommentare; mehrere Empfänger erlaubt, z. B. Vorstand und Kassenwart). Abweichender Pfad über `--recipients`. Fehlt die Datei oder ist sie leer: Exit-Code 2 mit Hinweis auf `keygen`.
- **`vos-core backup keygen [--recipients <datei>]`** (in der Regel mit `sudo`): Erzeugt ein PQ-Schlüsselpaar und schreibt den Empfänger mit `O_EXCL` in die Datei; eine vorhandene Datei wird nicht überschrieben (Exit-Code 2). Die Identität geht **nur auf stdout**, dazu auf stderr der Hinweis zur Aufbewahrung: Passwortmanager und Papier beim Vorstand, nie auf diesem Server; ohne sie ist jedes Backup wertlos.
- **`vos-core backup create [--out-dir <ordner>] [--keep-days N]`** als Besitzer von `core.db` (Prüfung wie bei `recover`). Ablauf:
  1. Store ohne Migrationen öffnen; ist das Schema neuer als das Programm: Exit-Code 2.
  2. `VACUUM INTO` in einen privaten Ordner `<data_dir>/.backup-<ts>/` (`0700`, wird immer entfernt, alte Reste beim nächsten Lauf). Der Schnappschuss ist konsistent und enthält keine freien Seiten mit gelöschten Daten.
  3. Dazu `core.key` und **nur die PDFs, die der Schnappschuss in `inbox_documents` nennt**. Fehlt eine davon (gerade abgelaufen), den Lauf einmal wiederholen, sonst Exit-Code 1.
  4. Prüfprotokoll-Eintrag `backup.create` (Akteur `system/cli`, Ziel ist der Dateiname).
  5. Auf stdout steht nur der absolute Pfad der neuen Datei (für Skripte und #19).
- **`vos-core backup verify <datei> [--identity <datei>|-]`:** Ohne Identität wird nur die `.sha256` geprüft, und die Ausgabe sagt, dass der Inhalt ungeprüft ist. Mit Identität: vollständig entschlüsseln, tar und `checksums.json` prüfen, die Datenbankkopie in einem privaten Temp-Ordner mit `PRAGMA integrity_check` prüfen und die Schemaversion ausgeben. Nichts wird verändert.
- **`vos-core backup restore <datei> --identity <datei>|- [--replace]`:**
  1. `<data_dir>/core.lock` prüfen. Der Kern hält beim Start ein `flock` darauf; läuft er, Exit-Code 1 „stop vos-core first“. Unter Windows nur ein Hinweis.
  2. Vollständig prüfen wie `verify`; ein Schema neuer als das Programm ergibt Exit-Code 2 „update vos-core first“.
  3. Gibt es schon `core.db`, ist `--replace` Pflicht. Dann werden `core.db`, `-wal`, `-shm`, `core.key` und `inbox/` nach `<data_dir>/before-restore-<ts>/` (`0700`) verschoben, nicht gelöscht.
  4. Die neuen Dateien per Umbenennen einsetzen und den Store öffnen. Ältere Schemata migrieren dabei vorwärts wie beim Start.
  5. Eintrag `backup.restore` mit `created_at` der Sicherung schreiben und die Hinweise ausgeben: Kern starten; Änderungen und Löschungen nach `created_at` fehlen; den alten Ordner nach der Kontrolle löschen.
- **`vos-supervisor backup create <id>`, `backup verify <datei> [--identity]`, `backup restore <datei> --identity … [--yes]`** (neu in `core/internal/supervisor/backup.go`, Eintrag `backup` im Verteiler von `supervisor.go`). Die Optionen `--out-dir`, `--keep-days`, `--recipients` und `--dir` gelten wie beim Kern. Nur Module mit `database: "postgres"`; bei `sqlite`-Modulen Exit-Code 2 „not supported yet“.
  - *create:* Sperrdatei; `db` muss laufen und `healthy` sein (sonst Exit-Code 1 mit `vos-supervisor start <id>`). `docker exec vos-db-<id>-postgres pg_dump --format=custom -U postgres -d <name>` (Peer-Anmeldung am Socket, ohne Passwort, Zeitlimit 30 Minuten) schreibt in eine Temp-Datei unter `<dir>/backup-tmp/` (`0700`, danach gelöscht). Danach wird verschlüsselt, wie oben. Zugangsdaten aus `secrets/<id>` kommen nie ins Backup: Bei einer Neuinstallation entstehen neue, und die Rolle legt `initdb` an.
  - *restore:* Das Modul muss installiert sein, mit gleicher oder neuerer Version als im Backup (sonst Exit-Code 2 mit dem passenden `install`-Hinweis). Eine ältere Sicherung wird mit Warnung eingespielt; das Modul migriert beim Start vorwärts. Ablauf: Sicherheitsabfrage wie bei `remove --purge`, Sperrdatei, vollständige Prüfung, Dienst `<id>` anhalten (`db` läuft weiter), dann Datenbank `<name>_restore` (Eigentümer `<name>`, `REVOKE CONNECT … FROM PUBLIC`) anlegen und `pg_restore --single-transaction --exit-on-error` per `docker exec -i` aus dem entschlüsselten Strom einspielen. Bei einem Fehler wird `<name>_restore` gelöscht, das Modul wieder gestartet und mit Exit-Code 1 beendet; die alten Daten bleiben unverändert. Sonst: umbenennen (`<name>` → `<name>_old`, `<name>_restore` → `<name>`), `<name>_old` löschen, Modul starten und wie `start` 30 s warten.
- **Rotation** nach jedem erfolgreichen `create`: Gelöscht werden Dateien derselben Art im Zielordner (samt `.sha256`), die älter als `--keep-days` sind (Standard 14 wie Stockkarte). Die 3 neuesten bleiben immer; fremde Dateien werden nie angefasst.
- **Ablageorte (Annahme, die Ordner legt das Debian-Paket an, Folgejob):** `/var/backups/vereinos/core` (Besitzer `vereinos`) und `/var/backups/vereinos/modules` (Besitzer `vereinos-supervisor`), je `0700`, sonst `VOS_BACKUP_DIR`. Prüfung wie beim Zustandsordner (kein Symlink, eigener Besitzer, keine Rechte für Gruppe und andere, sonst Exit-Code 2 mit `chmod`). Den Elternordner legen die Befehle nicht an.
- **Exit-Codes** (wie `audit verify`): `0` Erfolg, `1` Laufzeitfehler (Docker, Platte, Kern läuft), `2` Aufruf, Konfiguration, Benutzer, Rechte, Version, keine passende Identität, `3` Backup beschädigt (Prüfsumme, Authentisierung, abgeschnitten, `integrity_check`).
- **Doku:** neu `docs/backup.md` (Schlüssel, Befehle, Wiederherstellung auf leerem System in dieser Reihenfolge: Paket installieren, Kern anhalten, `backup restore` Kern, Kern starten, Module in Backup-Version installieren, `backup restore` je Modul; Kopie außer Haus von Hand per `scp`) und `docs/datenschutz/backup.md`. Anpassen: `docs/konfiguration.md` (Abschnitt „core.key und Backup“), `docs/supervisor.md` (Befehle, „Backups (#17) … gibt es noch nicht“), `docs/mitglieder.md` (Zeile zu Backup-Fristen), `docs/cli.md`.

## Nicht im Umfang
Zeitplan und systemd-Timer, Ablage außer Haus (S3, SFTP), Oberfläche, Module mit `sqlite`-Volume, Mitsichern von `core.json` und `state.json` (gehört zum „Stand“, #19), Kompression, Wiederholen von Löschungen nach der Wiederherstellung, Migrationen.

## Akzeptanzkriterien
1. Tests für `backup`: Ein Round-Trip (create, dann verify mit Identität) ergibt Exit-Code 0. Ein geändertes Byte, eine abgeschnittene Datei oder eine falsche `checksums.json` ergeben Exit-Code 3. Eine fremde Identität ergibt Exit-Code 2. Eine leere oder fehlende Empfängerdatei ergibt Exit-Code 2.
2. Die Identität steht in keiner erzeugten Datei, keinem Log und nicht auf stderr. Ein Test sucht in Archiv, `.sha256` und Logausgabe nach `AGE-SECRET-KEY`.
3. Ablauf im Kern-Test: Mitglied, TOTP-Konto und Postfach-PDF anlegen, `create`, Daten ändern, `restore --replace`. Danach sind die alten Daten zurück, `audit verify` und `inbox verify` melden intakt, ein TOTP-Code wird angenommen, `backup.restore` steht im Prüfprotokoll, und der vorherige Stand liegt in `before-restore-<ts>/`.
4. `restore` bei gehaltenem `core.lock` ergibt Exit-Code 1, mit einem Backup neueren Schemas Exit-Code 2, ohne `--replace` auf vorhandene Daten Exit-Code 2. In allen drei Fällen bleibt `data_dir` byte-gleich.
5. `create` als falscher Benutzer und mit einem Zielordner mit `0755` oder Symlink ergibt Exit-Code 2; nach jedem Lauf (auch nach einem Fehler) gibt es keinen Ordner `.backup-*` und keine `.part`-Datei mehr.
6. Rotation (tabellengetrieben): Gelöscht wird nur, was älter als N Tage ist, die 3 neuesten bleiben immer, andere Arten oder Module und fremde Dateien bleiben unberührt.
7. Integrationstest Supervisor (Docker, wie `integration_postgres_test.go`): Tabelle mit Zeile, `backup create`, Zeile löschen, `restore --yes`. Danach ist die Zeile wieder da, das Modul läuft und meldet sich als Modulrolle an. Ein manipuliertes Backup ergibt Exit-Code 3, und die Datenbank bleibt unverändert. Ein `pg_restore`-Fehler lässt die alten Daten unverändert und das Modul läuft. Nach jedem Lauf gibt es kein `backup-tmp/*` mehr.
8. `restore` auf ein Modul mit älterer installierter Version ergibt Exit-Code 2; auf ein `sqlite`-Modul `create` mit Exit-Code 2.
9. `./scripts/check` ist grün; `go.mod` enthält `filippo.io/age`, mit Begründung im Commit.

## Sicherheit & Datenschutz
- **Schlüssel:** Der Server kennt nur Empfängerschlüssel und kann kein eigenes Backup lesen, ein Angreifer mit Root also auch keine alten. `--identity -` liest von stdin, die Identität wird nie gespeichert. Ihre Aufbewahrung beschreibt `docs/backup.md` wie bei `core.key`.
- **`core.key` liegt im verschlüsselten Kern-Backup** (für Laien gilt: vollständig wiederherstellbar oder gar nicht). Damit ersetzt diese Spec die bisherige Empfehlung „getrennt aufbewahren“; siehe Offene Fragen.
- **Klartext auf der Platte** gibt es nur kurz: in privaten `0700`-Ordnern des jeweiligen Dienstbenutzers, im selben Schutz wie die Originaldaten, und immer wieder entfernt. Weder Supervisor noch Kern lesen fremde Dateien.
- **Logs:** nur Art, Modul-ID, Dateiname, Größe, Dauer und Fehlerart; nie Inhalte, Pfade von Secrets oder Schlüssel.
- **Personenbezogene Daten in Backups:** Zweck ist die Wiederherstellung (DSGVO Art. 32), die Löschfrist ist `--keep-days` (Standard 14 Tage). Gelöschte Mitglieder bleiben bis zur Rotation in alten Backups. Nach einer Wiederherstellung müssen alle Löschungen seit `created_at` erneut ausgeführt werden; `restore` sagt das. Ein Eintrag fürs Verarbeitungsverzeichnis kommt nach `docs/datenschutz/backup.md`. `before-restore-<ts>/` enthält personenbezogene Daten; der Hinweis zum Löschen ist Pflicht.
- **Rechte:** CLI nur lokal auf dem Server; kein neuer HTTP-Endpunkt, kein neuer Socket-Endpunkt.

## Bedienung
Keine Oberfläche in diesem Job. CLI-Texte englisch, Doku deutsch und für Laien geschrieben, mit kopierbaren Befehlen.

## Vorbild
YunoHost `backup`/`restore` (ein Archiv je App, Wiederherstellung setzt installierte App voraus); Stockkarte `ops/server/backup.sh` (`pg_dump` im Container, 14 Tage, Datei auf dieselbe Platte, darum Kopie außer Haus); age statt eigener Krypto wie bei restic/borg mit fertigem, geprüftem Format.

## Später
systemd-Timer und Einbindung ins Debian-Paket; Lauf-ID über Kern und Module (orchestriert für #19, Backups vor Transport von der Rotation ausnehmen); Ablage außer Haus (SFTP/S3); Oberfläche mit Assistent „Backup-Schlüssel einrichten“; `sqlite`-Module über `docker cp` bei angehaltenem Modul; Wiederholen von Löschungen nach der Wiederherstellung aus dem Prüfprotokoll; automatisches Aufräumen von `before-restore-*`; Konfiguration und Stand mitsichern; Hinweis im Dashboard, wenn das letzte Backup älter als X Tage ist.

## Offene Fragen
1. **`core.key` ins verschlüsselte Backup?** Bisher empfiehlt `docs/konfiguration.md`, ihn getrennt aufzubewahren. Vorschlag: ja, standardmäßig mitsichern. Die Verschlüsselung mit der Offline-Identität ersetzt die Trennung, und Laien vergessen die separate Kopie.
2. **Neue Abhängigkeit `filippo.io/age`** (zieht `filippo.io/hpke`, `edwards25519`, `nistec`, `x/term` nach) und PQ-Empfänger als Standard. Vorschlag: ja, statt eines eigenen AES-GCM-Formats aus der Standardbibliothek; Begründung siehe Umfang.

## Entscheidungen des Maintainers (2026-10-26)

1. `core.key` liegt standardmäßig im verschlüsselten Kern-Backup (Vorschlag angenommen). `docs/konfiguration.md` („core.key und Backup“) entsprechend anpassen.
2. Neue Abhängigkeit `filippo.io/age` mit Post-Quanten-Empfängern als Standard (Vorschlag angenommen). Begründung im Commit (Lieferkette, CRA), Lizenz (BSD-3-Clause) vermerken.
