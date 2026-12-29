# Backup und Wiederherstellung

Ein Plattenschaden, ein Bedienfehler oder ein missglücktes Update dürfen den Verein nicht alle Daten kosten. VereinOS sichert deshalb mit je einem Befehl:

- **den Kern** (`vos-core backup …`): die Datenbank `core.db` mit Mitgliedern, Konten, Rollen und Prüfprotokoll, den Schlüssel `core.key` und die PDFs im [Postfach](postfach.md);
- **jedes Modul mit eigener Datenbank** (`vos-supervisor backup …`): bei `database: "postgres"` die PostgreSQL-Datenbank des Moduls, bei `database: "sqlite"` das ganze Datenvolume (Datenbank samt WAL und die Dateien daneben, etwa Anhänge).

**Kern-Backup ist Pflicht für `spenden`:** Die Doppel der Zuwendungsbestätigungen (Modul `spenden`) sind mit einem Schlüssel aus `core.key` verschlüsselt. Ohne `core.key` – also ohne Kern-Backup – sind sie verloren, auch wenn das Backup des Moduls vorliegt (siehe [Was ein neuer Schlüssel kostet](#was-ein-neuer-schlüssel-kostet)).

Die Sicherungen sind **verschlüsselt**, und der Server selbst kann sie nicht entschlüsseln. Dafür gibt es ein Schlüsselpaar: Mit dem öffentlichen Teil (Empfänger, `age1pq1…`) verschlüsselt der Server; den geheimen Teil (Identität, `AGE-SECRET-KEY-PQ-1…`) bewahrt der Vorstand auf, **nie auf dem Server**. Wer den Server übernimmt, kann also auch keine alten Sicherungen lesen.

Mit dem Debian-Paket sichern zwei systemd-Timer Kern und Module jede Nacht (siehe [Zeitplan](#zeitplan)); dafür braucht es nur einmal den Schlüssel. Den richtet die Administration in der Oberfläche ein (**Verwaltung → Backup**, siehe [Einrichten in der Verwaltung](#einrichten-in-der-verwaltung)) oder im Terminal; dieselbe Seite zeigt den [Stand](#status-in-der-verwaltung) und warnt, wenn ein Backup fehlt. Eine [Kopie außer Haus](#kopie-außer-haus) per WebDAV überträgt der Server jede Nacht selbst, wenn sie einmal eingerichtet ist (im Browser unter **Verwaltung → Backup** oder im Terminal); SFTP und S3 folgen später. Ohne sie die Dateien von Hand außer Haus kopieren (siehe unten).

## Einmalig: Schlüssel einrichten

### Einrichten in der Verwaltung

Wer `core.modules.manage` hat, findet unter **Verwaltung → Backup** den Assistenten „Backup einrichten“, solange es `/etc/vereinos/backup-recipients.txt` nicht gibt (auf dem Handy gesperrt, siehe [Nur am Computer](nur-am-computer.md)). Denselben Assistenten öffnet der Einrichtungsassistent des Vereins im Schritt 5 „Verein absichern“ auf derselben Seite, ohne Befehl; dort schließt „Jetzt nicht“ nur den Assistenten, die Karte auf der Startseite bleibt. Ohne `core.modules.manage`, mit einer unbrauchbaren Empfängerdatei oder wenn der Stand nicht lesbar ist, verweist die Karte im Schritt 5 auf Verwaltung → Backup; mit Schlüssel bestätigt sie nur. Der Assistent hat vier Schritte:

1. **Erklärung:** was die Identität ist und warum sie in den Passwortmanager und auf Papier gehört. „Später“ (in jedem Schritt) schließt den Assistenten – solange es eine Identität gibt, deren letzte 4 Zeichen nicht bestätigt sind, erst nach einer Rückfrage, auch nach Speichern und Drucken: ob die Datei wirklich ankam oder der Drucker druckte, sieht die Seite nicht –, die Karte auf der Startseite der Verwaltung bleibt; „Jetzt nicht“ blendet diese Karte in diesem Browser aus (`localStorage`), das Warnbanner der Backup-Seite bleibt.
2. **Schlüssel erzeugen:** `POST /api/v1/system/backup/keygen` erzeugt mit `backup.GenerateKeyPair` ein hybrides Paar nur im Arbeitsspeicher und antwortet einmal mit `{identity, recipient, created}` (`Cache-Control: no-store`). Der Kern speichert nichts davon, nicht in der Datenbank, keiner Datei, keinem Log und nicht im Prüfprotokoll (der Aufruf ändert nichts). Erlaubt nur, solange die Empfängerdatei fehlt (sonst `409 key_exists`), nie aus einem Web-Terminal (`403 not_in_terminal`). Die Oberfläche zeigt die Identität mit der Warnung, dass sie beim Schließen verloren geht, und bietet „Kopieren“ (nur auf Klick in die Zwischenablage, für den Passwortmanager; leeren kann die Seite sie danach nicht), „Als Datei speichern“ (`vereinos-backup-identitaet-<datum>.txt`, im Browser erzeugt, Inhalt wie bei `keygen`, dazu ein Kommentar mit der Adresse des Servers) und „Drucken“ (nur Schlüsselzeile, Datum, Adresse des Servers und Hinweis). Die Identität liegt nur im Zustand des Assistenten, nie in `localStorage`, `sessionStorage` oder der Adresse.
3. **Bestätigen:** die letzten 4 Zeichen der Schlüsselzeile abtippen (Groß- und Kleinschreibung egal). Bis hierher hat der Browser nichts an den Server geschickt.
4. **Eintragen** mit frischer Bestätigung (Passkey): `POST /api/v1/system/backup/recipient {recipient}` prüft, dass genau ein öffentlicher Schlüssel von age kommt (`age1pq1…` oder `age1…`, eine Zeile, sonst `400 invalid_recipient`), schreibt `backup.key_requested` ins Prüfprotokoll (Akteur das Konto, Ziel `backup/recipients`, Detail `type` = `pq` oder `x25519`, nie der Schlüssel) und legt ihn dann atomar als `<data_dir>/backup-key/request.txt` ab (Ordner `0700`, Datei `0600`). Der Eintrag kommt zuerst, damit nichts ohne Protokoll beim root-Dienst ankommt; scheitert danach das Schreiben, folgt `backup.key_request_failed` mit demselben Ziel und Detail, und die Antwort ist `500`. Ohne frische Bestätigung `403 reauth_required`, mit vorhandener Empfängerdatei `409 key_exists`. Danach fragt die Oberfläche jede Sekunde `GET /api/v1/system/backup`, bis `key` = `ok` ist; nach 30 Sekunden ohne `ok` meldet sie, dass der Server den Schlüssel nicht übernommen hat, bietet „Seite neu laden“ an und nennt erst dann `sudo vos-core backup keygen` als Ausweg, mit dem Hinweis, dass dann nur dessen neue Identität gilt. Den Befehl zeigt sie nur in diesem Fall; bei `invalid_recipient` bietet sie „Neu beginnen“ (neues Schlüsselpaar), bei `key_exists` „Seite neu laden“, bei anderen Fehlern erneut „Eintragen“.

**Root-Teil:** Den Kern lässt das Paket nicht in `/etc` schreiben, und eine Empfängerdatei, die nicht `root` gehört, lehnen die Backups ab. Deshalb wartet `vos-backup-key.path` (`PathExists=/var/lib/vereinos/backup-key/request.txt`) auf die Anfrage und startet `vos-backup-key.service` (root, `oneshot`, ohne Netz, `ProtectSystem=strict`, schreiben nur in `/etc/vereinos` und den Anfrageordner, einzige Capability `CAP_DAC_OVERRIDE`). Der ruft `vos-core backup install-recipient --request /var/lib/vereinos/backup-key/request.txt` auf; das prüft streng:

- Der Anfrageordner ist ein echtes Verzeichnis (kein Symlink) des Dienstbenutzers `vereinos` (`--owner`); gelesen und gelöscht wird nur darin (`os.Root`), auch wenn der Kern dort Symlinks anlegt.
- Die Anfrage ist eine reguläre Datei, kein Symlink, gehört `vereinos`, ist höchstens 8 KiB groß und enthält genau eine Empfängerzeile ohne Kommentar.
- `/etc/vereinos/backup-recipients.txt` entsteht mit `O_EXCL`, Rechten `0644` und `root` als Besitzer, mit demselben Inhalt und Kommentar wie bei `keygen`. Gibt es die Datei schon, bleibt sie bytegleich.

Die Anfrage wird in jedem Fall gelöscht, sobald ihr Ordner geprüft und der geöffnete Ordner derselbe ist (nicht zwischendurch getauscht), auch nach einer Ablehnung (Exit-Code 2). Der Supervisor-Socket wird dafür nicht genutzt: Der Supervisor läuft als `vereinos-supervisor`, nicht als root.

**Restrisiko:** Ein übernommener Kern kann auf diesem Weg einen eigenen öffentlichen Schlüssel eintragen, aber nur, solange es noch **keine** Empfängerdatei gibt; eine vorhandene ändert der Root-Teil nie. Wer den Kern übernommen hat, liest die Live-Daten ohnehin. Ein Schlüssel, der nicht aus dem eigenen Assistenten stammt, fällt spätestens beim [Prüfen](#prüfen) eines Backups mit der eigenen Identität auf.

### Im Terminal

```sh
sudo vos-core backup keygen
```

Der Befehl erzeugt ein Schlüsselpaar und

- schreibt den **öffentlichen Schlüssel** nach `/etc/vereinos/backup-recipients.txt` (Rechte `0644`, damit Kern und Supervisor ihn lesen; das gilt auch bei einer strengen `umask` wie `077`). Gibt es die Datei schon, ändert er nichts und endet mit Exit-Code 2. Ein anderer Pfad geht mit `--recipients <datei>`;
- gibt die **Identität** (den geheimen Schlüssel) **nur auf dem Bildschirm** aus, nirgends sonst. Sie sieht so aus:

  ```
  # VereinOS backup identity, created: 2026-10-26T03:15:00Z
  AGE-SECRET-KEY-PQ-1…
  ```

**Jetzt sofort aufbewahren**, an zwei Orten:

1. im **Passwortmanager** des Vereins (beide Zeilen als Notiz), und
2. **auf Papier** beim Vorstand: die Zeile `AGE-SECRET-KEY-PQ-1…` (77 Zeichen) ausdrucken oder abschreiben und zu den Vereinsunterlagen legen.

Nie auf diesem Server, nie in einer E-Mail, nie in Git. **Ohne die Identität ist jedes Backup wertlos**; wer sie hat, kann alle Backups lesen. Danach den Bildschirm leeren (`clear`). Zum Prüfen und Wiederherstellen legt man sie nur kurz in eine Datei mit Rechten `0600` (und löscht sie danach) oder gibt sie über die Standardeingabe (`--identity -`).

**Mehrere Personen:** In der Empfängerdatei darf je Zeile ein öffentlicher Schlüssel stehen (Zeilen mit `#` sind Kommentare), z. B. einer für den Vorstand und einer für den Kassenwart. Jede der zugehörigen Identitäten kann dann jedes neue Backup öffnen. Einen weiteren Schlüssel erzeugt man auf einem anderen Rechner mit `age-keygen -pq` (age ab 1.3) oder mit `vos-core backup keygen --recipients /tmp/neu.txt` und hängt dessen Zeile `age1pq1…` an `/etc/vereinos/backup-recipients.txt` an. Alte Backups bleiben nur mit den alten Schlüsseln lesbar.

**Schlüsselarten:** Standard ist der hybride Post-Quanten-Schlüssel (`age1pq1…`, ML-KEM-768 mit X25519), weil Sicherungen mit personenbezogenen Daten lange außer Haus liegen können. Klassische Schlüssel (`age1…`, X25519) werden ebenfalls angenommen, aber nicht gemischt mit Post-Quanten-Schlüsseln in einer Datei (das verweigert age).

Die Empfängerdatei muss `root` (oder dem ausführenden Benutzer) gehören und darf für Gruppe und andere nicht schreibbar sein: Sonst könnte jemand einen eigenen Schlüssel ergänzen und alle künftigen Backups lesen. Ist das nicht so, endet jeder Lauf mit Exit-Code 2 und nennt `sudo chmod 644` bzw. `sudo chown root` (unter Windows gibt es diese Prüfung nicht).

**Lesbar für Kern und Supervisor:** Beide laufen als eigene Benutzer (`vereinos`, `vereinos-supervisor`) und lesen die Datei für ihre Backups. Sie enthält nur öffentliche Schlüssel, `0644` ist deshalb richtig. Wurde sie von Hand mit strengeren Rechten angelegt (etwa `0600`), scheitert das Backup vor einem Modul-Update: Der Auftrag endet mit dem Code `recipients_unreadable`, und die Verwaltung zeigt den Befehl `sudo chmod 644 /etc/vereinos/backup-recipients.txt`. Fehlt die Datei oder enthält sie keinen Schlüssel, heißt der Code weiter `no_recipients`. Schon vorher prüft der Kern die Datei mit seinen eigenen Rechten: Die Modulübersicht (`GET /api/v1/modules`) nennt den Zustand als `backup_key` (`ok`, `missing`, `unreadable` oder `invalid`, nie Inhalt oder Pfad), und der Dialog „Auf … aktualisieren“ zeigt bei einem Modul mit eigenen Daten vorab einen Hinweis mit dem passenden Befehl. Starten lässt sich das Update trotzdem; ob das Backup klappt, entscheidet der Supervisor.

## Status in der Verwaltung

**Verwaltung → Backup** (`core.system.read` oder `core.modules.manage`, auf dem Handy lesbar) zeigt je Teil, dem Kern und jedem Modul mit eigener Datenbank, das letzte Ergebnis, das Alter des neuesten vollständigen Backups und ein Warnbanner. Die Daten kommen aus `GET /api/v1/system/backup` (Paket `core/internal/backupstatus`):

```json
{"level": "warning", "key": "ok", "supervisor": "ok", "grace": false,
 "parts": [{"part": "core", "last_ok": "2026-11-19T03:15:00Z", "last_run": "2026-11-19T03:15:00Z",
            "result": "ok", "code": "", "age_hours": 9, "warning": false},
           {"part": "imkerei", "last_ok": null, "last_run": "2026-11-19T03:40:00Z",
            "result": "failed", "code": "failed", "age_hours": null, "warning": true}],
 "offsite": {"configured": true, "last_run": "2026-11-19T05:20:00Z", "result": "ok", "code": "",
             "last_ok": "2026-11-19T05:20:00Z", "unreadable": false}}
```

- `last_ok` ist die Zeit des neuesten Backups, dessen `.sha256` daneben liegt; `last_run`, `result` und `code` stammen aus dem Laufmarker (unten). Nur Modul-IDs, Zeiten und Codes, keine Pfade, keine personenbezogenen Daten.
- `level` = `off`, solange die Empfängerdatei nicht `ok` ist (`key` ist `backup.RecipientsState`); `warning`, wenn ein Teil kein vollständiges Backup jünger als **48 Stunden** hat oder sein letzter Lauf `failed` ist; `unknown`, wenn der Supervisor nicht antwortet (der Kern wird trotzdem bewertet, eine Warnung des Kerns geht vor); sonst `ok`.
- **Schonfrist:** Ist die Empfängerdatei jünger als 48 Stunden (`grace`), warnt kein Teil: Das erste nächtliche Backup kommt erst noch.
- Module: jedes installierte mit `database: "postgres"`, SQLite-Module, sobald es ein Backup oder einen Laufmarker gibt. Backups entfernter Module zählen nicht.
- Kernordner: `VOS_BACKUP_DIR`, sonst `/var/backups/vereinos/core`.
- `offsite`: Stand der [Kopie außer Haus](#kopie-außer-haus); beeinflusst `level` nicht.

Solange die Backups `off` sind, zeigt die Startseite der Verwaltung denen mit `core.modules.manage` eine Karte „Noch keine Backups“ mit „Backup einrichten“ und „Jetzt nicht“.

**Laufmarker:** `vos-core backup create` und `vos-supervisor backup create` (auch `--all`, je Modul) schreiben nach jedem Versuch `<out_dir>/.status/<core|module-<id>>.json` = `{"at": "…", "result": "ok|failed", "code": "…"}` (Ordner `0700`, Datei `0600`, atomar, kein Pfad, kein Fehlertext). Codes des Kerns: `no_recipients`, `recipients_unreadable`, `locked`, `interrupted`, `failed`; der Supervisor nimmt die Codes seiner Aufträge. Ein Marker entsteht erst, wenn der Zielordner geprüft ist; übersprungene Module (gestoppte Datenbank, keine eigene) und ein Lauf ohne Empfängerdatei, den `ExecCondition=` gar nicht startet, hinterlassen keinen. Bei `--all` mit falscher Empfängerdatei endet der Lauf vor dem ersten Modul, ebenfalls ohne Marker. Ein Marker, der sich nicht schreiben lässt, steht im Log und ändert den Exit-Code nicht.

**Für die Übersicht des Systems** fasst `Report.Summary()` den Bericht in vier Werte: `Configured` (Empfängerdatei `ok`), `LastSuccess` (das neueste vollständige Backup des Teils, dessen neuestes am ältesten ist; leer, solange ein Teil keins hat), `LastFailure` und `FailureCode` (der jüngste fehlgeschlagene Lauf eines Teils).

## Ablageorte

Kern und Supervisor laufen unter verschiedenen Benutzern und sehen die Daten des anderen nicht. Darum gibt es zwei Ordner:

| Ordner | Besitzer | schreibt |
| --- | --- | --- |
| `/var/backups/vereinos/core` | `vereinos` (Dienstbenutzer des Kerns) | `vos-core backup create` |
| `/var/backups/vereinos/modules` | `vereinos-supervisor` | `vos-supervisor backup create` |

Beide brauchen Rechte `0700`. Das Debian-Paket legt sie an; bei anderen Installationen von Hand:

```sh
sudo install -d -m 0755 /var/backups/vereinos
sudo install -d -m 0700 -o vereinos /var/backups/vereinos/core
sudo install -d -m 0700 -o vereinos-supervisor /var/backups/vereinos/modules
```

Ein anderer Ordner geht mit `--out-dir <ordner>` oder der Umgebungsvariable `VOS_BACKUP_DIR` (die Statusanzeige liest nur `VOS_BACKUP_DIR`, siehe [Status](#status-in-der-verwaltung)). Die Befehle legen den Ordner nie selbst an und prüfen ihn wie den Zustandsordner des Supervisors: ein echtes Verzeichnis (kein Symlink), das dem ausführenden Benutzer gehört und Gruppe und anderen keine Rechte gibt. Sonst Exit-Code 2 mit dem passenden `chmod`.

## Sichern

Mit dem Paket genügt `sudo systemctl start vos-core-backup vos-supervisor-backup` (siehe [Zeitplan](#zeitplan)). Die Befehle darunter sind dieselben, von Hand:

```sh
sudo -u vereinos vos-core backup create
sudo -u vereinos-supervisor vos-supervisor backup create imkerei     # ein Modul
sudo -u vereinos-supervisor vos-supervisor backup create --all       # alle Module mit eigener Datenbank
```

Auf der Standardausgabe steht nur der Pfad der neuen Datei (bei `--all` eine Zeile je Modul), z. B. `/var/backups/vereinos/core/vereinos-core-20261026T031500Z.tar.age` (Zeit in UTC). Daneben liegt `…tar.age.sha256`. Der Supervisor braucht wie bei allen Befehlen `DOCKER_HOST` für rootless Docker (siehe [Supervisor](supervisor.md)).

| Option | Wirkung |
| --- | --- |
| `--out-dir <ordner>` | Zielordner, sonst `VOS_BACKUP_DIR`, sonst die Ordner oben; bei `vos-supervisor backup restore` der Ordner für das Vorher-Backup eines SQLite-Moduls |
| `--keep-days N` | Backups älter als N Tage löschen (Standard 14, 1 bis 3650) |
| `--recipients <datei>` | Empfängerdatei, sonst `/etc/vereinos/backup-recipients.txt`; auch bei `vos-supervisor backup restore` (Vorher-Backup) |
| `--dir <ordner>` | nur `vos-supervisor`: Zustandsordner wie bei den anderen Befehlen |
| `--all` | nur `vos-supervisor`: alle installierten Module mit eigener Datenbank statt einer `<id>` |

**Kern:** Der Befehl läuft als Besitzer von `core.db` (sonst Exit-Code 2 mit dem passenden `sudo -u`, wie bei `vos-core recover`), auch während der Kern läuft. Er öffnet die Datenbank ohne Migrationen (ist ihr Schema neuer als das Programm: Exit-Code 2), schreibt mit `VACUUM INTO` einen konsistenten Schnappschuss in einen privaten Ordner `<data_dir>/.backup-<zeit>-…/` (`0700`) und packt ihn zusammen mit `core.key` und genau den PDFs, die der Schnappschuss in `inbox_documents` nennt. Der Schnappschuss enthält keine freien Seiten, also auch keine Reste gelöschter Daten. Der private Ordner wird immer gelöscht, auch nach einem Fehler; Reste eines abgebrochenen Laufs entfernt der nächste. Verschwindet währenddessen ein PDF (Frist abgelaufen), versucht der Befehl es einmal neu, sonst Exit-Code 1. Danach steht `backup.create` im [Prüfprotokoll](datenschutz/pruefprotokoll.md) (Akteur `system/cli`, Ziel `backup/<dateiname>`, Details `size`, `schema_version`); dieser Eintrag liegt naturgemäß nicht im Backup selbst. Zwei gleichzeitige Läufe verhindert die Sperre `<data_dir>/backup.lock`.

**Zwischendateien und Speicherbedarf (Kern):** Braucht SQLite beim Sortieren, bei großen Änderungen oder beim Umbau einer Tabelle während eines Updates Platz für Zwischenschritte, legt es dafür Dateien neben `core.db` in `<data_dir>` an und löscht sie selbst wieder. Sie liegen nie im Backup. Der Arbeitsspeicher bleibt dadurch auch bei großen Datenbanken klein: Gemessen mit 494 MB brauchten `vos-core backup create` 37 MB und der Neuaufbau der größten Tabelle 21 MB. Dafür muss auf der Platte kurz zusätzlich Platz frei sein: für den Schnappschuss etwa so viel, wie `core.db` groß ist, bei einem großen Umbau auch mehr. Wer die Zwischendateien woanders haben will, setzt `SQLITE_TMPDIR` in der Umgebung des Kerns; der Ordner muss privat sein, denn sie können Personendaten enthalten.

**Modul mit PostgreSQL:** Das Modul muss installiert sein und sein Dienst `db` laufen und `healthy` sein, sonst Exit-Code 1 mit dem Hinweis `vos-supervisor start <id>`. Der Supervisor nimmt seine Sperrdatei und ruft `pg_dump --format=custom` im Container `vos-db-<id>-postgres` auf (Anmeldung als `postgres` am Socket im Container, ohne Passwort; höchstens 30 Minuten). Der Abzug liegt kurz unverschlüsselt in `<dir>/backup-tmp/` (`0700`) und wird danach immer gelöscht. Die Zugangsdaten aus `secrets/<id>` kommen nie ins Backup: Bei einer Neuinstallation entstehen neue, und die Rolle legt das Init-Skript an. Das Modul läuft während des Backups weiter.

**Modul mit SQLite** („cold backup“ wie beim Home Assistant Supervisor): Ein solches Modul legt alles in sein Volume `vos-mod-<id>-data` unter `/data`, die SQLite-Datei samt `-wal`/`-shm` und Dateien daneben. Der Supervisor sichert das ganze Volume:

1. Sperrdatei nehmen, Reste eines abgebrochenen Laufs in `<dir>/backup-tmp/` löschen.
2. Läuft das Modul, legt er die Markierung `<dir>/backup-tmp/stopped-<id>` (`0600`) an, hält nur dessen Dienst an (ein Relay für die Oberfläche läuft weiter) und wartet, bis alle Container des Dienstes stehen: Er fragt den Zustand alle 0,5 s ab, schickt nach der Hälfte der Wartezeit den Stopp noch einmal und gibt nach 30 s mit „module <id> did not stop (state: …)“ samt Containername, Wartezeit und Neustartzähler auf. Ein Neustartzähler über 0 heißt, dass Docker den Container wieder gestartet hat; sonst wirkte der Stopp nicht. Ein angehaltenes Modul bleibt, wie es ist.
3. `docker cp` liest `/data` aus dem angehaltenen Container in eine Datei `<dir>/backup-tmp/volume-*` (`0600`, höchstens 30 Minuten). Ein Filter nimmt dabei nur Ordner und reguläre Dateien, setzt den Besitzer auf `65532:65532` und entfernt setuid-, setgid- und sticky-Bits. Symlinks, Hardlinks und Geräte gehören nicht in ein Modulvolume und fallen weg; das Log nennt nur ihre Anzahl.
4. War das Modul an, startet er dessen Dienst wieder, wartet, bis er läuft (auch nach Strg+C oder `SIGTERM`), und löscht die Markierung. Erst danach verschlüsselt er die Kopie als Eintrag `volume.tar` und löscht sie.

**Hart abgebrochener Lauf** (`SIGKILL`, Stromausfall, Zeitlimit der Unit) zwischen Schritt 2 und 4: Der Container bleibt aus, und wegen `restart: unless-stopped` startet Docker ihn auch nach einem Neustart nicht. Die Markierung bleibt aber liegen. Der nächste `create`-Lauf für das Modul (auch `--all`) und `vos-supervisor serve` beim Start sehen sie, starten das Modul wieder (Log `warn` „an interrupted backup left the module stopped; starting it again“) und löschen sie. Scheitert der Start, bleibt die Markierung für den nächsten Versuch, und `create` endet nach dem Backup mit Exit-Code 1. `vos-supervisor stop <id>` und `remove` löschen die Markierung: Ein absichtlich angehaltenes Modul bleibt aus. Die Sperrdatei eines hart abgebrochenen Laufs muss die Administration wie sonst auch selbst entfernen, bevor der nächste Lauf beginnt.

Das Modul ist also für die Dauer der lokalen Kopie nicht erreichbar, bei 5 GB (Höchstmenge des Chats) etwa eine Minute, mit dem Zeitplan nachts. Dafür sind Datenbank, WAL und Anhänge im selben Stand; selbst wenn das Modul beim Anhalten hart beendet wurde, ist die Kopie absturzkonsistent, und SQLite spielt das WAL beim nächsten Öffnen nach. Ein Online-Backup mit `VACUUM INTO` ginge nur mit `sqlite3` im Container, den die schlanken Modul-Images nicht haben, und erfasste die Anhänge nicht. Der Supervisor öffnet die Moduldatenbank nie selbst. Scheitert die Kopie, startet das Modul wieder und es entsteht keine Datei (Exit-Code 1). Scheitert nur der Neustart, ist das Backup trotzdem geschrieben; Exit-Code 1 mit „module did not start“.

**Alle Module (`--all`):** Empfängerdatei und Zielordner prüft der Befehl einmal vorab; ist dort etwas falsch, endet er mit Exit-Code 2, bevor er ein Modul anfasst. Dann sichert er jedes installierte Modul mit `database: "postgres"` oder `"sqlite"` nacheinander, genau wie `create <id>` (Sperrdatei und Rotation je Modul); SQLite-Module auch, wenn sie angehalten sind. Übersprungen werden Module ohne eigene Datenbank (Log `info`) und PostgreSQL-Module, deren `db` nicht läuft, etwa nach `vos-supervisor stop` (Log `warn` „db not running, skipped; older backups kept“): Die Rotation läuft nur nach einem erfolgreichen Backup, also bleiben deren alte Backups liegen. Läuft `db`, ist aber nicht `healthy`, oder scheitern Sperrdatei, `pg_dump` oder `docker cp`, ist das ein Fehler; die übrigen Module werden trotzdem gesichert. Am Ende steht auf stderr `backed up N, skipped M, failed: <ids>` (ohne Fehler `failed: none`), Exit-Code `0` ohne Fehler, sonst `1`. Ohne installierte Module: Exit-Code `0` mit Hinweis.

**Vor einem Update** (`vos-supervisor update`) sichert der Supervisor das Modul wie `create`, nur ohne Rotation, und legt zusätzlich einen lokalen **Schnappschuss** an: bei SQLite behält er die gefilterte Kopie aus Schritt 3 unverschlüsselt als `<dir>/modules/<id>/snapshot/volume.tar` (`0700`/`0600`, ihre SHA-256 in `update.json`), bei PostgreSQL kopiert er die Datenbank im eigenen `db` nach `<name>_preupdate` (Eigentümer `postgres`, `CONNECT` für andere entzogen, die Rolle des Moduls kommt also nicht heran). Startet die neue Version nicht, spielt der Supervisor den Schnappschuss selbst zurück, ganz ohne Identität, und die alte Version läuft mit ihren Daten von vor dem Update wieder. Was seit dem Beginn des Updates im Modul gelöscht wurde, ist danach wieder da; die Ausgabe nennt den Zeitpunkt, und die Administration führt diese Löschungen erneut aus, wie nach einem Restore. Nur wenn der Schnappschuss fehlt oder beschädigt ist, braucht es das verschlüsselte Backup (siehe [Supervisor, Update](supervisor.md#update)). Der Schnappschuss wird nie ins Backup-Ziel kopiert und sofort nach dem Rückweg gelöscht. Nach einem gelungenen Update bleibt er **bis zu 7 Tage** für den [Rückbau](supervisor.md#rückbau) stehen (in der Oberfläche „Vorige Version“ auf der Seite des Moduls): Innerhalb dieser Zeit bringt der Supervisor die alte Version mit den Daten vom Beginn des Updates zurück, ebenfalls ohne Identität. Was seitdem im Modul eingetragen oder geändert wurde, ist danach weg, und was darin gelöscht wurde, ist wieder da; nach einem Rückbau aus der Oberfläche löscht der Kern Mitglieder und Konten, die seit dem Beginn des Updates gelöscht wurden, in diesem Modul selbst erneut, nach einem Rückbau auf der Kommandozeile die Administration. Den Schnappschuss eines abgelaufenen Rückbaus und einen verwaisten löscht spätestens der nächste nächtliche `create`-Lauf, außerdem der Start von `vos-supervisor serve` und das nächste `update` des Moduls; das nächste Update und `remove` beenden den Rückbau auch vorher. Für die Dauer des Updates und des Rückbaus braucht das Modul also doppelten Platz; reicht er nicht, scheitert das Update, ohne etwas zu ändern.

**Aufräumen (Rotation):** Nach jedem erfolgreichen Backup löscht der Befehl im Zielordner Backups derselben Art (Kern, bzw. genau dieses Modul) samt `.sha256`, die älter als `--keep-days` Tage sind; maßgeblich ist die Zeit im Dateinamen. Die **3 neuesten bleiben immer**, auch wenn sie älter sind (etwa nach einer längeren Pause). Andere Module und fremde Dateien im Ordner fasst er nie an.

## Zeitplan

Das Debian-Paket bringt drei Timer mit, die bei der Installation eingeschaltet werden:

| Timer | startet | Uhrzeit (Ortszeit des Servers) |
| --- | --- | --- |
| `vos-core-backup.timer` | `vos-core-backup.service`: `vos-core backup create` als `vereinos` | 3:00 bis 4:00 |
| `vos-supervisor-backup.timer` | `vos-supervisor-backup.service`: `vos-supervisor backup create --all` als `vereinos-supervisor` | 3:30 bis 4:30 |
| `vos-backup-offsite.timer` | `vos-backup-offsite.service`: `vos-core backup offsite push` als `vereinos-offsite`, nur wenn eingerichtet ([Kopie außer Haus](#kopie-außer-haus)) | 5:00 bis 6:00 |

Jeder Server wartet nach der vollen Stunde eine feste, zufällige Zeit bis zu einer Stunde (`RandomizedDelaySec=1h`, `FixedRandomDelay=yes`), damit nicht alle Server eines Anbieters in derselben Minute sichern. War der Server zur geplanten Zeit aus, holt systemd den Lauf nach dem Start nach (`Persistent=true`). Die Läufe geben dem Betrieb Vorrang (`Nice=10`, `IOSchedulingClass=idle`, `CPUWeight=20`).

**Ohne Schlüssel** (`/etc/vereinos/backup-recipients.txt` fehlt oder ist leer) gilt ein Lauf als übersprungen, nicht als fehlgeschlagen. Im Journal steht dann jede Nacht `backups are off: no recipients in /etc/vereinos/backup-recipients.txt; set them up with: sudo vos-core backup keygen (docs/backup.md)`. Ist die Datei da, aber falsch (Rechte, Format), endet der Lauf mit Exit-Code 2 und gilt als fehlgeschlagen. `vos-supervisor-backup` braucht einen laufenden `vos-docker` und startet ihn nie selbst; läuft er nicht, schlägt der Lauf sichtbar fehl.

```sh
sudo systemctl start vos-core-backup vos-supervisor-backup   # jetzt sichern, kehrt nach dem Lauf zurück
systemctl list-timers 'vos-*'                                # nächster und letzter Lauf
sudo journalctl -u vos-core-backup -u vos-supervisor-backup  # Dateien, Übersprungenes, Fehler
sudo systemctl disable --now vos-supervisor-backup.timer     # Zeitplan abschalten; bleibt auch nach Updates aus
```

**Vor dem Paket-Update** startet das Paket selbst beide Dienste nacheinander, bevor es etwas austauscht (`preinst`, nur bei einem Update, nicht bei der Erstinstallation). Es nutzt dieselben gehärteten Units wie der Zeitplan, also dieselben Benutzer, dieselbe Sandbox, dasselbe Ziel und dieselbe Rotation (`VOS_BACKUP_KEEP_DAYS`); es entstehen keine anderen Daten als nachts. Läuft der nächtliche Lauf gerade, wartet das Update auf ihn. Scheitert ein Backup, bricht das Update ab, und die installierte Version läuft weiter. Ohne Schlüssel, ohne laufenden `vos-docker` (dann nur der Kern) oder mit `VOS_UPGRADE_WITHOUT_BACKUP=1` läuft das Update mit einer Warnung ohne (dieses) Backup weiter. Einzelheiten: [Installation, Update](installation.md#update).

**Aufbewahrung ändern** (Standard 14 Tage) mit einem Drop-in, ohne die Unit neu zu schreiben:

```sh
sudo systemctl edit vos-core-backup        # ebenso vos-supervisor-backup
```

```ini
[Service]
Environment=VOS_BACKUP_KEEP_DAYS=30
```

Eine andere Uhrzeit geht ebenso mit `sudo systemctl edit vos-core-backup.timer` (`[Timer]`, `OnCalendar=` leer und dann neu setzen). Liegt `data_dir` des Kerns nicht in `/var/lib/vereinos`, braucht `vos-core-backup` per Drop-in `ReadWritePaths=<data_dir>`.

Bei anderen Installationen (ohne Paket) die Befehle oben per eigenem Timer oder Cron-Eintrag aufrufen, als die jeweiligen Dienstbenutzer.

## Kopie außer Haus

Die Backups liegen zunächst auf derselben Platte wie die Daten. Gegen Plattenschaden, Diebstahl oder Brand kopiert der Server jede Nacht alle vollständigen Backups (Kern und Module, je mit `.sha256`) selbst auf einen **WebDAV-Speicher** an einem anderen Ort: eine Nextcloud, eine Hetzner Storage Box, ein NAS (Synology u. a.). Die Dateien sind mit age verschlüsselt; der Speicheranbieter kann sie so wenig lesen wie der Server selbst. SFTP und S3 folgen später.

### Einrichten im Browser

Wer `core.modules.manage` hat, richtet die Kopie unter **Verwaltung → Backup**, Abschnitt „Kopie außer Haus“, mit einem Assistenten ein: Adresse des Ordners → Benutzer und Passwort → „Verbindung testen“ (mit der Aufbewahrung, Standard 30 Tage, eingeklappt) → „Speichern“ mit frischer Bestätigung (Passkey) → „Wird übernommen …“ bis zum Ergebnis. „Speichern“ geht erst nach einem gelungenen Test mit genau diesen Angaben. „Ziel ändern“ verlangt alle Angaben neu (das Passwortfeld ist immer leer), „Abschalten“ fragt vorher. „Später“ merkt Adresse, Benutzer und Aufbewahrung in `sessionStorage` des Tabs, nie das Passwort; „Jetzt nicht“ blendet den Hinweis aus (`localStorage`), der Assistent bleibt erreichbar. Die [Hilfeseite](hilfe/de/backup-ausser-haus.md) erklärt das für Nicht-Techniker.

Ablauf auf dem Server, nach dem Muster des Backup-Schlüssels (`vos-backup-key.path`):

1. **Verbindungstest im Kern** (`POST /api/v1/system/backup/offsite/test` mit `{url, user, password}` → `{code}`): `offsite.NewClient` und `PROPFIND` mit `Depth: 0`, Codes wie unten, `ok` bei `207`. Der Kern hat das Passwort für diese Anfrage ohnehin im Speicher und hat Netz; der root-Dienst bleibt ohne Netz. **SSRF-Schutz:** Die Ziel-IP wird beim Verbinden geprüft (`net.Dialer.Control`, nach der Namensauflösung und vor `connect`, also auch gegen DNS-Rebinding): Loopback, Link-Local (auch `169.254.169.254`), unspezifiziert, `0.0.0.0/8`, Broadcast und Multicast ergeben `address_refused`, ohne dass eine Verbindung entsteht. Private Netze (ein NAS im Vereinsheim) bleiben erlaubt. Höchstens 10 Tests je Konto und Minute (`429 rate_limited`). Die Antwort ist nur ein Code, nie Text oder Body des Ziels. Höchstens 20 Sekunden.
2. **Speichern** (`POST …/offsite` mit `{url, user, password, keep_days, replace}`, frische Bestätigung, nicht aus dem Web-Terminal, sonst `403 reauth_required`): Sperrdatei vorhanden → `409 locked`; eine Anfrage läuft → `409 pending`; Ziel eingerichtet und `replace: false` → `409 exists`. Dann testet der Kern erneut (gescheitert → `422` mit dem Code) und schreibt die Anfrage `{"v":1,"id","action":"set","url","user","password","keep_days","replace"}` (`id` 128 bit Zufall) als `/run/vereinos/offsite-setup/request.json`, `0600`, höchstens 8 KiB. `/run/vereinos` ist das `RuntimeDirectory=` von `vos-core.service` (`0700`, tmpfs): Das Passwort kommt nie auf eine Platte. Die Datei erscheint auf einmal und vollständig (temporäre Datei, dann `link(2)`, das wie `O_EXCL|O_NOFOLLOW` scheitert, wenn der Name schon existiert). Antwort `202 {id}`. **Abschalten** (`POST …/offsite/off`) ebenso mit `{"v":1,"id","action":"off"}`; ohne Einrichtung `409 not_configured`.
3. **`vos-backup-offsite-setup.path`** startet `vos-backup-offsite-setup.service` (root, `oneshot`, ohne Netz), also `vos-core backup offsite install-request --request /run/vereinos/offsite-setup/request.json`. Er prüft die Anfrage wie aus fremder Hand: reguläre Datei, kein Symlink, Ordner und Datei gehören `vereinos`, höchstens 8 KiB, strenges JSON ohne unbekannte Felder, `Config.Check`. Die Anfrage entfernt er **in jedem Fall**. Mit Sperrdatei lehnt er ab (`locked`). `set` schreibt `/etc/vereinos/backup-offsite.json` atomar `0600`, eine vorhandene nur mit `replace: true` (sonst `exists`), dazu die Zielübersicht; `off` entfernt Einrichtung und Übersicht. Bei beiden entfernt er `/var/lib/vereinos-offsite/status.json`: Der alte Stand gehört zum alten Ziel. Ergebnis in `/run/vos-backup-offsite-setup/result.json` (`0644`): `{"id","at","action","result":"ok|failed","code":"ok|invalid|exists|locked|failed"}`.
4. **Ergebnis:** `GET /api/v1/system/backup` zeigt `offsite.setup = {id, state, code}` der letzten Anfrage seit dem Start des Kerns (nur im Speicher). `state` wird erst `ok` oder `failed`, wenn `result.json` dieselbe `id` trägt. Holt der Dienst die Anfrage nicht innerhalb von 60 Sekunden ab, löscht der Kern sie (`not_taken`). Eine liegen gebliebene Anfrage von vor einem Neustart des Kerns ersetzt er nach 60 Sekunden.

Ohne systemd (Entwicklung, Browserprüfung) fehlt `$RUNTIME_DIRECTORY`; der Kern nimmt dann `<data_dir>/run/` und warnt beim Start einmal im Log, dass das kein RAM-Dateisystem ist. Dort holt kein root-Dienst ab: Eine Anfrage endet nach 60 Sekunden als `not_taken`.

**Zielübersicht** `/etc/vereinos/backup-offsite.target.json` (root, `0644`): `{"host","keep_days","at"}`, kein Pfad, kein Benutzer (er kann personenbezogen sein), kein Passwort. Sie schreiben `install-request` und `vos-core backup offsite setup`. Der Kern zeigt daraus Host und Aufbewahrung.

**Sperrdatei:** Existiert `/etc/vereinos/backup-offsite.lock` (`sudo touch /etc/vereinos/backup-offsite.lock`), lehnt der root-Dienst jede Anfrage aus dem Browser mit `locked` ab; der Kern sieht sie per `Lstat` und zeigt den Assistenten nicht, nur einen Hinweis auf die Sperre. Das Terminal bleibt der Weg.

**Prüfprotokoll:** `backup.offsite_requested` (Akteur das Konto, Ziel `backup/offsite`, Details `action`, `replace`) und `backup.offsite_result` (Details `action`, `code`). Lässt sich die Anfrage danach nicht ablegen (Schreibfehler oder noch eine Anfrage von vor einem Neustart), folgt `backup.offsite_request_failed` mit demselben Akteur, Ziel und denselben Details. Nie URL, Benutzer oder Passwort.

### Einrichten im Terminal

Einmal im Terminal des Servers, als root. Den Zielordner vorher auf dem Speicher anlegen (bei Nextcloud am besten mit einem eigenen App-Passwort, bei der Storage Box mit einem Unterkonto, das nur diesen Ordner sieht):

```sh
read -rs PW && printf '%s\n' "$PW" | sudo vos-core backup offsite setup \
  --url https://cloud.example.org/remote.php/dav/files/verein/vereinos-backups/ \
  --user verein --password-stdin --keep-days 30; unset PW
```

| Option | Wirkung |
| --- | --- |
| `--url <https-url>` | WebDAV-Ordner, nur `https://`, ohne Benutzer, Passwort, `?…` und `#…` in der Adresse |
| `--user <name>` | Benutzer beim Speicher |
| `--password-stdin` | Passwort als eine Zeile von der Standardeingabe; als Argument geht es nie (es stünde sonst in der Prozessliste und der Shell-Historie) |
| `--keep-days N` | Kopien außer Haus älter als N Tage löschen (Standard 30, 1 bis 3650) |
| `--replace` | eine vorhandene Einrichtung ersetzen; ohne bleibt sie Byte für Byte, wie sie ist |

Beispiele für `--url` (der Ordner muss schon existieren):

- Nextcloud: `https://cloud.example.org/remote.php/dav/files/<benutzer>/vereinos-backups/`
- Hetzner Storage Box (WebDAV im Konto eingeschaltet): `https://u12345.your-storagebox.de/vereinos-backups/` bzw. für ein Unterkonto `https://u12345-sub1.your-storagebox.de/vereinos-backups/`
- NAS, etwa Synology (WebDAV-Server, HTTPS-Port 5006): `https://nas.example.org:5006/vereinos-backups/`

Der Befehl schreibt auch die Zielübersicht (siehe oben). Die Hilfeseite [Kopie außer Haus](hilfe/de/backup-ausser-haus.md) erklärt das Einrichten, die Codes mit Handgriffen und das Abschalten für Nicht-Techniker.

Der Befehl prüft die Verbindung (`PROPFIND` mit `Depth: 0` auf den Ordner, Antwort `207` nötig) und schreibt erst dann `/etc/vereinos/backup-offsite.json` (root, `0600`, atomar) mit `{type: "webdav", url, user, password, keep_days}`. Gelingt die Verbindung nicht, endet er mit Exit-Code `1`, nennt den Code (Tabelle unten) und schreibt nichts. Falscher Aufruf, nicht root, `http://` oder eine vorhandene Datei ohne `--replace`: Exit-Code `2`. Ausschalten: im Browser „Abschalten“, oder `sudo rm /etc/vereinos/backup-offsite.json /etc/vereinos/backup-offsite.target.json` (die Kopien auf dem Speicher bleiben).

### Ablauf

`vos-backup-offsite.timer` startet jede Nacht zwischen **5:00 und 6:00 Uhr** (Ortszeit, fester Zufallsversatz je Server, Nachholen nach dem Einschalten wie bei den Backups) `vos-backup-offsite.service`, also `vos-core backup offsite push`:

1. Beide Ordner lesen (`/var/backups/vereinos/core` und `/modules`). Genommen werden nur reguläre Dateien, deren Name ein Backup-Name ist und deren `.sha256` daneben liegt: keine Symlinks, keine `.part`, keine fremden Namen.
2. Den Zielordner auflisten (`PROPFIND` mit `Depth: 1`). Reste eines abgebrochenen Laufs (`<backup>.vos-upload`) löscht er zuerst.
3. **Nie überschreiben:** Liegt ein Backup oder seine `.sha256` auf dem Ziel schon mit anderer Größe, überträgt er gar nichts, rotiert nicht und endet mit `remote_conflict`. Liegen Backup und `.sha256` dort beide mit gleicher Größe, holt er die `.sha256` mit `GET` (höchstens 1 KiB) und vergleicht ihren Inhalt mit der lokalen; ist er anders, endet der Lauf ebenso vor dem ersten `PUT` mit `remote_conflict`. Grenze: Ein am Ziel verändertes Backup mit unveränderter `.sha256` und gleicher Größe erkennt der Dienst nicht; dafür müsste er das Backup zurücklesen und nachrechnen (`vos-core backup verify` mit einer heruntergeladenen Kopie). Im normalen Ablauf kommt das nicht vor (ein endgültiger Name entsteht nur nach geprüfter Größe); es deutet auf ein lokal ausgetauschtes Backup hin. Auch `MOVE` ersetzt nie (`Overwrite: F`).
4. Älteste zuerst: Fehlt ein Backup auf dem Ziel, lädt er es als `<name>.vos-upload` hoch (gestreamt, mit `Content-Length`), prüft dessen Größe per `PROPFIND` und benennt es mit `MOVE` um; danach dieselbe Folge für die `.sha256`. So gibt es unter dem endgültigen Namen nie eine halbe Datei. Nicht `.part`: Diesen Namen sperrt Nextcloud. Ein Backup, das die Rotation (5.) sofort wieder löschen würde, und eines mit einer Zeit mehr als einen Tag in der Zukunft lädt er gar nicht erst hoch.
5. **Erst wenn alle Übertragungen gelungen sind**, rotiert er auf dem Ziel je Art (Kern, je Modul) wie lokal: Backups samt `.sha256`, deren Zeit im Namen älter als `keep_days` ist, löscht er; die **3 neuesten bleiben immer**. Backups mit einer Zeit mehr als einen Tag in der Zukunft bleiben liegen, zählen aber nicht zu den neuesten. Eine `.sha256`, deren Backup fehlt, löscht er mit. Fremde Dateien im Ordner fasst er nie an. Nach einem Fehler im selben Lauf rotiert er nicht. Die Anzahl gelöschter Backups steht im Journal.

Bricht ein Lauf ab, holt der nächste alles nach, was fehlt. Prüfsummen auf dem Ziel rechnet er nicht nach (WebDAV kann das nicht einheitlich); die Größe prüft er nach jeder Datei, die `.sha256` liegt daneben, und `sha256sum -c` prüft eine heruntergeladene Kopie ohne Schlüssel.

```sh
sudo systemctl start vos-backup-offsite     # jetzt übertragen, kehrt nach dem Lauf zurück
vos-core backup offsite status              # letzter Lauf, letzte gelungene Übertragung
sudo journalctl -u vos-backup-offsite       # Art, Anzahl, Bytes, Dauer, Code
```

Ohne `/etc/vereinos/backup-offsite.json` gilt ein Lauf als übersprungen (`ConditionPathExists=`; ohne die Bedingung würde schon `LoadCredential=` an der fehlenden Datei scheitern), bei einer leeren Datei ebenso mit dem Hinweis im Journal.

**Status:** Nach jedem Lauf mit Einrichtung schreibt der Dienst `/var/lib/vereinos-offsite/status.json` (Ordner `0755`, Datei `0644`, atomar): `{"at": "…", "result": "ok|failed", "code": "…", "last_ok": "…|null", "uploaded": N}`. `last_ok` bleibt nach einem Fehlschlag erhalten. Keine URL, kein Benutzer, kein Pfad. Codes:

| Code | Bedeutung |
| --- | --- |
| `config_invalid` | Einrichtung fehlt im Dienst, ist unlesbar oder ungültig (Exit-Code 2) |
| `unreachable` | Name nicht auflösbar, Verbindung abgelehnt, kein Netz |
| `tls` | Zertifikat ungültig (nur System-CAs; abschalten lässt sich die Prüfung nicht) |
| `timeout` | keine Antwort in 2 Minuten, oder ein Upload kam 5 Minuten nicht voran |
| `auth` | HTTP 401 oder 403 |
| `not_found` | HTTP 404 oder 409 (Ordner fehlt) |
| `quota` | HTTP 507 oder 413 |
| `redirect` | HTTP 3xx; Weiterleitungen folgt er nie |
| `size_mismatch` | Größe nach dem Upload falsch; die `.vos-upload` wird gelöscht |
| `server` | HTTP 5xx, unlesbare oder über 8 MiB große `PROPFIND`-Antwort |
| `local_read` | Backup-Ordner oder Datei lokal nicht lesbar |
| `remote_conflict` | Ein Name liegt auf dem Ziel schon mit anderer Größe, eine `.sha256` mit anderem Inhalt (oder `MOVE` meldet HTTP 412); nichts übertragen, nichts ersetzt |
| `address_refused` | Die Adresse löst auf Loopback, Link-Local, unspezifiziert oder Multicast auf (Test im Browser, `setup` und jeder Lauf) |
| `failed` | alles andere |

**Anzeige:** `GET /api/v1/system/backup` enthält `offsite = {configured, last_run, result, code, last_ok, unreadable, target, locked, setup}`; `target = {host, keep_days}` oder `null`. `configured` heißt: Die Einrichtungsdatei existiert als reguläre Datei; der Kern schaut sie nur an (`Lstat`), lesen kann und darf er sie nicht. Verwaltung → Backup zeigt den Abschnitt „Kopie außer Haus“, der Systemzustand die Prüfung `backup_offsite` ([Systemzustand](systemzustand.md)). Auf die Stufe `level` der Backups wirkt die Kopie nicht.

### Sicherheit

- **Zugangsdaten** stehen nur in der root-Datei `0600`. Der Kern behält das Passwort nach dem Einrichten im Browser nicht und kann es nie zurücklesen: Es lebt nur im Arbeitsspeicher während der Anfrage und höchstens 60 Sekunden in `/run/vereinos` (tmpfs, `0600`); bricht der Kern beim Schreiben ab, entfernt er die temporären Dateien `.request.json.*` (nur reguläre Dateien, nie Symlinks) beim nächsten Start und vor jedem neuen Schreiben jene, die älter als 60 Sekunden sind, überall als `offsite.Secret` (gibt sich in Logs und Fehlertexten als `[redacted]` aus); nie in Datenbank, Logs, Prüfprotokoll oder Antworten. systemd gibt sie dem Dienst per `LoadCredential=` (als `$CREDENTIALS_DIRECTORY/offsite`); nie in Datenbank, Kern-Prozess, Argumenten, Umgebung, Logs, Prüfprotokoll oder Statusdatei. Ein übernommener `vos-core` kann die Kopien außer Haus also weder lesen noch löschen.
- **Eigener Benutzer** `vereinos-offsite` mit genau einer Capability, `CAP_DAC_READ_SEARCH`, damit er die Backup-Ordner (`0700` von `vereinos` bzw. `vereinos-supervisor`) lesen kann, ohne Mitglied einer Gruppe zu sein.
- **Sichtbarkeit:** Weil diese Capability jede Datei lesbar macht, sieht der Dienst sonst fast nichts: `/var` ist ein leeres tmpfs mit nur den beiden Backup-Ordnern (nur lesend) und seinem Statusordner; `/home`, `/root`, `/etc/shadow`, `/etc/gshadow`, `/etc/sudoers`, `/etc/ssh`, `/etc/ssl/private`, `/etc/vereinos`, `/etc/credstore` und die Sockets von Supervisor und Docker sind verborgen. Sichtbar bleiben CA-Zertifikate und Namensauflösung.
- **Netzsperre:** Netz nur `AF_INET`/`AF_INET6` (und `AF_UNIX` fürs Journal); `IPAddressDeny=link-local multicast` sperrt Link-Local (auch `169.254.169.254`) und Multicast im Kernel. Loopback sperrt die Unit bewusst nicht, damit die Namensauflösung über jeden lokalen Resolver geht (systemd-resolved auf `127.0.0.53`, unbound, dnsmasq oder Pi-hole auf `127.0.0.1`/`::1`). Die HTTPS-Verbindungen zum Ziel prüft der Dienst selbst beim Verbindungsaufbau (`net.Dialer.Control`, nach der Namensauflösung, also auch nach DNS-Rebinding): Loopback, Link-Local, unspezifiziert und Multicast, auch IPv4-gemappt, ergeben `address_refused`, ohne dass eine Verbindung entsteht; das gilt für jede Anfrage eines Laufs (PROPFIND, GET, PUT, DELETE) und für `setup`. Private Netze (NAS im Vereinsnetz) bleiben erreichbar. Ein SSH-Tunnel auf diesen Server (`127.0.0.1`) geht deshalb nicht; ein Speicher außerhalb ist über ein VPN erreichbar. In Containern ohne BPF-Unterstützung für Cgroups (etwa unprivilegiertes LXC) setzt systemd `IPAddressDeny=` nur mit einer Warnung im Journal nicht durch; die Prüfung im Dienst gilt dort trotzdem.
- **HTTP:** Weiterleitungen werden nie verfolgt; das Passwort (Basic-Auth) geht nur an Schema, Host und Port der eingerichteten URL; kein Proxy aus der Umgebung. `PROPFIND`-Antworten höchstens 8 MiB, XML ohne DTD und externe Entitäten (`encoding/xml`).
- **Logs** nur Art, Anzahl, Bytes, Dauer und Code; Fehlertexte nennen nur Vorgang, Code und HTTP-Status, nie URL, Benutzer oder Passwort.
- **Restrisiko:** Wer root auf dem Server hat, kann die Einrichtungsdatei lesen und die Kopien außer Haus löschen. Wer Kern oder Supervisor übernimmt, kann die echten Kopien über die Rotation verdrängen: Er legt jede Nacht gültig benannte, unbrauchbare Backups in die Backup-Ordner; nach `keep_days` sind auf dem Ziel nur noch diese übrig. (Namen mit einer Zeit in der Zukunft zählen bei der Rotation nicht zu den neuesten und werden nicht hochgeladen; überschrieben wird nie.) Gegen beides hilft nur ein Ziel mit Versionierung oder Papierkorb (Nextcloud) bzw. Schnappschüssen (Storage Box), deren Dauer der Server nicht ändern kann. **Empfehlung:** einschalten.

#### Was ein übernommener Kern sieht

Ehrlich: **Während des Einrichtens im Browser** schützt nichts das Passwort vor einem bereits übernommenen Kern. TLS endet im Kern, die Seite liefert der Kern aus, und der Kern testet selbst. Er kann außerdem jederzeit das Ziel abschalten oder auf ein eigenes umstellen; künftige Kopien bleiben age-verschlüsselt, alte Kopien am alten Ziel bleiben unberührt.

Geschützt ist: Ein **später** übernommener Kern kann gespeicherte Zugangsdaten nicht lesen (root-Datei, Kern mit `ProtectSystem=strict`, kein Rücklesen per API) und keine Kopie außer Haus löschen.

Empfehlungen: ein eigenes Unterkonto nur für den Backup-Ordner (Storage-Box-Unterkonto, Nextcloud-App-Passwort) und Versionierung oder Papierkorb am Ziel. Wer dem Kern das nicht zutraut, richtet im Terminal ein und legt die Sperrdatei an.

**Ohne Paket oder ohne WebDAV** bleibt der Weg von Hand, etwa vom Laptop des Vorstands:

```sh
scp 'admin@verein.example:/var/backups/vereinos/core/vereinos-core-*' ./vereinos-backups/
cd vereinos-backups && sha256sum -c vereinos-core-20261026T031500Z.tar.age.sha256
```

Solche Kopien löscht der Verein selbst nach seiner Frist (siehe [Datenschutz](datenschutz/backup.md)).

## Prüfen

```sh
vos-core backup verify /var/backups/vereinos/core/vereinos-core-20261026T031500Z.tar.age
vos-core backup verify <datei> --identity ~/identitaet.txt
vos-supervisor backup verify <datei> --identity -        # Identität einfügen, dann Strg+D
```

- **Ohne Identität** prüft der Befehl nur die `.sha256` und sagt dazu, dass der Inhalt ungeprüft ist. Gibt es keine `.sha256`, endet er mit Exit-Code 2.
- **Mit Identität** entschlüsselt er alles und prüft: Authentisierung jedes Blocks durch age (auch ein abgeschnittenes Ende), Aufbau des Archivs und die SHA-256 jedes Eintrags. Beim Kern schreibt er die Datenbankkopie in einen privaten Temp-Ordner, prüft sie mit `PRAGMA integrity_check`, gibt die Schemaversion aus und löscht die Kopie wieder. Bei einem SQLite-Modul prüft `vos-supervisor` auch den inneren Aufbau von `volume.tar` wie beim Wiederherstellen (sonst Exit-Code 3); die Datenbank darin öffnet er nicht. Er verändert nichts und braucht weder Dienstbenutzer noch Konfiguration.

Am besten einmal im Monat ein Backup auf dem Laptop mit der Identität prüfen: Nur ein geprüftes Backup ist ein Backup.

## Wiederherstellen

### Im Browser

Ein Kern-Backup stellt die Administration unter *Verwaltung → Backup → Wiederherstellen* wieder her, am Computer, ohne Terminal. Die Bedienung für Vereine erklärt die Hilfeseite [Backup wiederherstellen](hilfe/de/backup-wiederherstellen.md). Nötig sind beide Rechte `core.modules.manage` und `core.accounts.manage` (die Wiederherstellung setzt Zugänge und Funktionen zurück). Module stellt nur das Terminal wieder her (siehe [Modul](#modul)).

**Ablauf.**

1. **Quelle:** ein Kern-Backup im Backup-Verzeichnis des Servers (`VOS_BACKUP_DIR`, nur reguläre Dateien mit gültigem Namen) oder ein Upload (höchstens `restore_upload_max_mb`, Standard 4 GiB; davor prüft der Kern, ob doppelte Größe plus 256 MiB frei sind). Der Upload landet in `<data_dir>/core-restore/<id>/upload.tar.age` (`0700`/`0600`), sein Dateiname wird nicht gespeichert. Es gibt höchstens eine Sitzung gleichzeitig.
2. **Prüfen:** Mit der eingefügten Identität prüft der Kern im Hintergrund wie `verify` (bei einem Backup des Servers zuerst die `.sha256`) und entpackt nach `<data_dir>/core-restore/<id>/staged/`. Die Identität liegt nur im Arbeitsspeicher dieses Laufs ([Ausnahme in der Architektur](architektur.md)). Das hochgeladene Archiv wird danach gelöscht.
3. **Vorschau:** Datum, Versionen, Vereinsname und Zahlen aus der Kopie, ob es dieselbe Installation ist (`core.key`), ob der eigene Zugang im Backup Administration hat und ob sich danach überhaupt jemand anmelden kann (sonst gesperrt). Ein Backup einer **anderen Installation** nimmt der Kern nur auf einem frisch eingerichteten Server an (keine Mitglieder, höchstens ein Zugang), mit abgetipptem Vereinsnamen; sonst bleibt nur der Weg im Terminal.
4. **Auftrag** nach frischer Bestätigung (Passkey, nicht aus dem Web-Terminal, nicht während Kern-Update, Transport oder Modulauftrag): Der Kern schreibt `backup.restore_requested` ins Prüfprotokoll und dann `<data_dir>/core-restore/request.json`. Holt der root-Dienst den Auftrag nicht in 60 s ab (Entwicklung, Browserprüfung), löscht der Kern ihn wieder: `not_taken`, nichts geändert.
5. **`vos-core-restore.service`** (root, gestartet von `vos-core-restore.path`, gleiche Sperre `/run/vos-core-upgrade.lock` wie das Kern-Update): Vorher-Backup über `vos-core-backup.service`, wenn ein Schlüssel eingerichtet ist (scheitert es: `refused`/`backup_failed`, nichts geändert); `systemctl stop vos-core`; Markierung `/var/lib/vos-core-restore/inflight`; als `vereinos` `vos-core backup restore-staged --id <id>` (alter Stand nach `before-restore-<zeit>/`, Löschungen seit dem Backup in die Warteschlange, **alle Sitzungen und Anmelde-Token gelöscht**, Passkeys und TOTP bleiben); `systemctl start vos-core`; Gesundheitsprüfung wie beim Kern-Update → `restored`.
6. **Rückweg** bei einem Fehler ab `inflight` oder nach einem Stromausfall: anhalten, `restore-staged --rollback --id <id>`, starten → `rolled_back`. Scheitert auch das, bleibt der Kern aus: `rollback_failed`, das Protokoll nennt die Befehle für die Handarbeit.

Das Ergebnis liegt in `/var/lib/vos-core-restore/result.json` und `log/<id>.log` (lesbar für die Gruppe `vereinos`), der Kern übernimmt es als `backup.restore_result` ins Prüfprotokoll und zeigt es als Karte auf der Seite *Backup* mit Protokoll zum Herunterladen. Ergebniscodes: `bad_request`, `busy` (gleichzeitig lief ein Kern-Update; nichts geändert), `backup_failed`, `core_failed`, `restore_failed`, `health_timeout`, `interrupted`, `rollback_stop`, `rollback_restore`, `rollback_start`.

**Folgen.** Alles seit dem Backup ist ersetzt, auch was seitdem beendet wurde: gesperrte Zugänge, widerrufene Einladungen und Links für Gäste gelten wieder und müssen erneut gesperrt bzw. widerrufen werden. Gelöschte Mitglieder und Zugänge löscht der Kern selbst erneut, gelöschte Dokumente nicht. Module behalten ihre Daten. `before-restore-<zeit>/` löscht der Kern nach 7 Tagen (auch nach einer Wiederherstellung im Terminal).

**Rückweg gescheitert.** Scheitert der Rückweg beim Zurücklegen der Daten (`rollback_restore`), kann `data_dir` halb getauscht sein. Dann schreibt der Dienst `/var/lib/vos-core-restore/blocked`, und `vos-core` verweigert den Start (Exit-Code 2, auch nach einem Neustart des Servers), bis jemand die Daten von Hand zurückgelegt hat:

```sh
sudo runuser -u vereinos -- vos-core backup restore-staged --rollback --id <id>
sudo rm -f /var/lib/vos-core-restore/blocked
sudo systemctl start vos-core
```

Die `<id>` und den Ordner `before-restore-<zeit>/` nennt das Protokoll (`/var/lib/vos-core-restore/log/<id>.log`). Scheitert nur das Anhalten oder der Start nach dem Rückweg (`rollback_stop`, `rollback_start`), gibt es keine Markierung: Die Daten liegen dann schon wieder vollständig da, und `journalctl -u vos-core` nennt den Grund.

**Grenzen.** Kein Upload in Teilen: Ein Reverse-Proxy davor muss große Uploads durchlassen (nginx: `client_max_body_size`). Ein übernommener Kern sieht die Identität (Restrisiko in der [Architektur](architektur.md)). Die Browserprüfung (`--core`) prüft den Weg bis zum Auftrag, ohne `vos-upgrade` und systemd: Den Austausch prüfen Go-Tests mit nachgestelltem System und ein Lauf auf Debian 13 ([Abnahme in der Debian-VM](abnahme-debian-vm.md)).

### Kern

```sh
sudo systemctl stop vereinos
sudo -u vereinos vos-core backup restore /var/backups/vereinos/core/vereinos-core-20261026T031500Z.tar.age --identity - --replace
sudo systemctl start vereinos
```

1. Der Kern hält beim Start eine Sperre auf `<data_dir>/core.lock`. Läuft er, endet `restore` mit Exit-Code 1 „stop vos-core first“. Solange `restore` läuft, startet umgekehrt kein Kern. (Unter Windows gibt es diese Sperre nicht; der Befehl erinnert nur daran, den Kern anzuhalten.)
2. Das Backup wird vollständig geprüft wie bei `verify` und dabei in einen privaten Ordner `<data_dir>/.restore-…/` entpackt. Ist das Schema neuer als das Programm: Exit-Code 2 „update vos-core first“.
3. Gibt es schon Daten (`core.db`, `core.key` oder `inbox/`), ist `--replace` Pflicht (sonst Exit-Code 2). Dann verschiebt der Befehl `core.db`, `core.db-wal`, `core.db-shm`, `core.key` und `inbox/` nach `<data_dir>/before-restore-<zeit>/` (`0700`), **gelöscht wird nichts**.
4. Die Dateien aus dem Backup kommen per Umbenennen an ihren Platz, dann öffnet der Befehl die Datenbank. Ein älteres Schema migriert dabei vorwärts wie beim Start.
5. Er schreibt `backup.restore` ins Prüfprotokoll (Ziel `backup/<dateiname>`, Details `created_at` des Backups und `schema_version`).
6. Gibt es `before-restore-<zeit>/core.db`, öffnet er sie nur lesend und übernimmt jede Löschung von Mitgliedern und Konten (`member.erase`, `account.delete`), die dort nach `created_at` des Backups steht, in die Tabelle `erasure_replays`. Er schreibt `erasure.replay_queued` (Ziel `backup/<dateiname>`, Detail `count`) und gibt die Zahl aus. Beim nächsten Start löscht der Kern diese Mitglieder und Konten erneut, bevor er etwas anderes tut (siehe [Löschung über Kern und Module](datenschutz/loeschung.md#nach-einer-wiederherstellung)). Lässt sich die alte Datenbank nicht lesen, endet der Befehl mit Exit-Code 1; das Backup ist dann schon eingespielt, die Löschungen müssen von Hand erneut ausgeführt werden.
7. Er nennt die nächsten Schritte.

In allen Fehlerfällen bis Schritt 3 bleibt `data_dir` unverändert. Danach:

- **Kern starten** (`sudo systemctl start vereinos`) und anmelden.
- **Alles nach dem Zeitpunkt des Backups fehlt**: Änderungen, neue Mitglieder, Dokumente. Auch **Löschungen** seit diesem Zeitpunkt sind rückgängig gemacht. Gelöschte Mitglieder und Konten löscht der Kern beim Start selbst erneut (Schritt 6, nur mit `before-restore-<zeit>/core.db`); den Stand zeigt das Löschprotokoll unter *Verwaltung → Löschungen*. Gelöschte Dokumente und alles, was ohne alten Stand wiederhergestellt wurde, müssen von Hand erneut gelöscht werden; das verlangt der Datenschutz (Art. 17 DSGVO). Welche Mitglieder und Konten es waren, zeigt sonst das Prüfprotokoll im alten Stand mit den Einträgen `member.erase` und `account.delete`.
- **`before-restore-<zeit>/` löschen**, sobald alles läuft: Der Ordner enthält personenbezogene Daten. Der Befehl nennt das passende `rm -r`.

`vos-core audit verify` und `vos-core inbox verify` melden danach einen intakten Stand, denn `core.key` kommt aus demselben Backup. Codes der Authenticator-Apps gelten weiter.

### Modul

```sh
sudo -u vereinos-supervisor vos-supervisor backup restore /var/backups/vereinos/modules/vereinos-module-imkerei-20261026T032000Z.tar.age --identity ~/identitaet.txt
```

- Das Modul muss installiert sein, in der Version des Backups oder einer neueren (sonst Exit-Code 2 mit dem passenden `install`-Hinweis). Ein älteres Backup spielt der Befehl mit einer Warnung ein; das Modul migriert seine Daten beim Start vorwärts.
- Zuerst kommt die Sicherheitsabfrage wie bei `remove --purge` (Modul-ID eintippen; ohne Terminal oder mit `--identity -` ist `--yes` nötig), dann die Sperrdatei und die vollständige Prüfung. Ein beschädigtes Backup endet hier mit Exit-Code 3, und an der Datenbank ändert sich nichts.
- Dann hält der Supervisor nur den Dienst des Moduls an (`db` läuft weiter), legt eine neue Datenbank `<name>_restore` an (Eigentümer ist die Rolle des Moduls, `CONNECT` für alle anderen entzogen) und spielt den Abzug mit `pg_restore --single-transaction --exit-on-error -h 127.0.0.1 -U <name>` direkt aus dem entschlüsselten Strom ein; unverschlüsselt liegt dabei nichts auf der Platte. `pg_restore` meldet sich dabei als Modulrolle selbst an (TCP im Container, `scram-sha-256`), nicht als Superuser `postgres`: Ein manipulierter Abzug hat so nur die Rechte, die das Modul ohnehin hat (`RESET ROLE` oder `COPY … TO PROGRAM` scheitern), und kann nur in der Datenbank des Moduls etwas anrichten. Das Passwort der Modulrolle liest der Supervisor dafür aus `secrets/<id>/db_password` und gibt es nur über die Umgebung weiter (`docker exec -e PGPASSWORD` ohne Wert), nie als Argument, nie in Log oder Backup.
- **Schlägt das fehl**, löscht er `<name>_restore`, startet das Modul wieder und endet mit Exit-Code 1: Die alten Daten bleiben unverändert. Die Meldungen von `pg_restore` gibt er nicht aus (sie können Datensätze zitieren); sie stehen im Log der Datenbank (`docker logs vos-db-<id>-postgres`).
- **Sonst** benennt er in einem Schritt `<name>` in `<name>_old` und `<name>_restore` in `<name>` um, löscht `<name>_old`, startet das Modul und wartet wie `start` höchstens 30 Sekunden.

**Modul mit SQLite:** Version, Sicherheitsabfrage, Sperrdatei wie oben. Weil der Befehl vorher den aktuellen Stand sichert, braucht er Empfängerdatei und Zielordner wie `create` (`--recipients`, `--out-dir`); fehlen sie oder sind sie falsch, endet er gleich mit Exit-Code 2.

1. **Prüfen:** vollständig wie bei `verify`, dazu der innere Aufbau von `volume.tar`: nur Ordner und reguläre Dateien, keine Namen mit `..` oder `/` am Anfang, keine doppelten Einträge, jeder Ordner vor seinem Inhalt. Sonst Exit-Code 3, nichts geändert. Weil age nicht beweist, wer ein Backup erstellt hat, schreibt der Befehl das Archiv beim Einspielen ohnehin neu (Besitzer `65532`, keine setuid-Bits), damit `docker cp` nichts außerhalb von `/data` anlegen kann.
2. **Vorher-Backup:** Er sichert das aktuelle Volume wie `create` in den Zielordner, ohne alte Backups zu löschen; das Modul bleibt danach angehalten. Scheitert das oder danach `docker compose down`, startet das Modul wieder, wenn es vorher lief (Exit-Code 1, nichts geändert); ein vorher angehaltenes Modul bleibt aus. Wartet das Modul nach einem zurückgenommenen Update auf genau diesen Restore („restore pending“), startet der Befehl es bei einem Fehler nie, auch nicht, wenn jemand es von Hand gestartet hat. Die Markierung `stopped-<id>` löscht er vor `docker compose down`, damit ein hart abgebrochener Restore nach dem Löschen des Volumes das Modul nicht mit leeren Daten startet.
3. **Volume ersetzen:** `docker compose down`, `docker volume rm vos-mod-<id>-data`, dann legt `docker compose up --no-start` Container und Volume neu an. Docker füllt das leere Volume wie bei der Installation aus dem Image; Dateien, die das Image in `/data` mitbringt, sind danach also wieder da.
4. **Einspielen:** Ein zweiter Lesedurchgang schreibt `volume.tar` direkt aus dem entschlüsselten Strom per `docker cp -a` nach `/data`; unverschlüsselt liegt dabei nichts auf der Platte. Die SHA-256 muss zur Prüfsumme im Backup passen.
5. **Starten:** Das Modul startet; die Ausgabe nennt die Datei des Vorher-Backups. Es ist ein normales Backup des Moduls. Liegt es im Standard-Zielordner (ohne `--out-dir`, oder `--out-dir` gleich `VOS_BACKUP_DIR` bzw. dem Ordner oben), fällt es mit `--keep-days` wie die anderen weg, sobald der nächtliche Lauf dort rotiert. In einem anderen Ordner löscht es niemand: Die Ausgabe fordert dann dazu auf, die Datei zu löschen, sobald sie nicht mehr gebraucht wird.

**Fehler nach dem Löschen des Volumes** (Schritte 3 und 4): Exit-Code 1, und das Modul **bleibt aus**, damit es nicht mit leeren Daten startet. Die Meldung nennt das Vorher-Backup und den Befehl, es einzuspielen. Denselben Restore noch einmal auszuführen ist gefahrlos. Ein PostgreSQL-Backup lässt sich nicht auf ein SQLite-Modul einspielen und umgekehrt (Exit-Code 2).

Auch hier fehlt alles nach dem Zeitpunkt des Backups, und Löschungen seit damals müssen im Modul erneut ausgeführt werden.

### Auf einem leeren System

Nach einem Totalausfall in dieser Reihenfolge:

1. **Paket installieren** und einrichten wie beim ersten Mal, aber noch kein Konto anlegen ([Konfiguration](konfiguration.md)). Die Backups vom Laptop zurück auf den Server kopieren, z. B. nach `/var/backups/vereinos/core` und `/var/backups/vereinos/modules` (Besitzer und Rechte wie oben).
2. **Kern anhalten:** `sudo systemctl stop vereinos`.
3. **Kern wiederherstellen:** `sudo -u vereinos vos-core backup restore <kern-backup> --identity - --replace` (die Identität aus dem Passwortmanager einfügen, dann Strg+D). `--replace` ist nötig, wenn der Kern schon einmal gestartet war.
4. **Kern starten:** `sudo systemctl start vereinos`, anmelden, prüfen.
5. **Module installieren**, jedes in der Version aus dem Backup (`vos-supervisor backup verify <datei> --identity …` nennt sie): `vos-supervisor install --manifest <module.json dieser Version>`. Ist sie die Version aus dem Katalog, besser `vos-supervisor install --catalog-id <id>`: Mit `--manifest` gilt das Modul bis zum nächsten Update als von Hand installiert ([Herkunft](supervisor.md#herkunft)), und der Kern entzieht ihm die [Fähigkeiten](modul-faehigkeiten.md#wechsel-der-herkunft), etwa den Offline-Betrieb, die für das Modul aus dem Katalog erlaubt waren; die Verwaltung erlaubt sie in der Modulansicht neu.
6. **Module wiederherstellen:** `vos-supervisor backup restore <modul-backup> --identity …` je Modul.
7. Gelöschtes erneut löschen (siehe oben) und die Kopie außer Haus wieder einrichten.

Ohne VereinOS lässt sich ein Backup im Notfall mit dem Programm [age](https://age-encryption.org) (ab Version 1.3 für `age1pq1…`) entpacken: `age -d -i identitaet.txt vereinos-core-….tar.age | tar x`. Darin liegen `manifest.json`, die Daten und `checksums.json`.

## core.key verloren oder ersetzt

`<data_dir>/core.key` legt der Kern nur beim **ersten Start** an, also wenn es noch keine `core.db` gibt. Fehlt der Schlüssel später, startet der Kern nicht (Exit-Code 2, systemd versucht es nicht erneut) und nennt diesen Abschnitt:

```
vos-core: /var/lib/vereinos/core.key is missing, but /var/lib/vereinos/core.db exists, so this is not the first start.
```

Ein stiller neuer Schlüssel würde ohne Warnung die Daten unten unbrauchbar machen. Darum zuerst den alten zurückholen; einen neuen gibt es nur ausdrücklich mit `vos-core --new-core-key`.

### Was ein neuer Schlüssel kostet

Mit einem neuen `core.key` gehen verloren bzw. müssen neu eingerichtet werden:

- **Verschlüsselte Felder in Modulen mit `data_key`** sind unlesbar, z. B. die IBAN im Beitragsmodul (siehe [Datenschlüssel für Module](../sdk/datenschluessel.md)). SEPA-Mandate müssen neu erfasst werden.
- **Doppel der Zuwendungsbestätigungen im Modul `spenden`** sind verloren: Das Modul speichert jede ausgestellte Bestätigung nur verschlüsselt mit einem aus `core.key` abgeleiteten Schlüssel, § 50 Abs. 7 EStDV verlangt sie aber 10 Jahre lang. Ein Modul-Backup von `spenden` allein hilft dann nicht. Deshalb stellt `spenden` erst Bestätigungen aus, wenn die Einrichtung das Häkchen „Kern-Backup mit `core.key` eingerichtet“ gesetzt hat (Entscheidung E13 im [Konzept](konzept-spenden.md)), und meldet einen anderen Schlüssel mit `409 key_changed`.
- **Belege unter alten Pseudonymen** lassen sich keinem Mitglied mehr zuordnen.
- **TOTP:** Jede Authenticator-App muss neu eingerichtet werden (*Einstellungen → Konto → Sicherheit*: entfernen, dann neu einrichten).
- **Prüfprotokoll:** Die Kette ist ab hier gebrochen; `vos-core audit verify` meldet den Bruch am ältesten Eintrag, der noch mit dem alten Schlüssel verkettet ist (siehe [Konfiguration](konfiguration.md#corekey-und-backup)).
- **Anmeldung bei Modulen:** Der Kern signiert mit einem neuen OIDC-Schlüssel und vergibt neue paarweise `sub`. Module sehen also neue Konten.
- **Externe Anmeldung:** Die Client-Secrets externer Anbieter müssen neu gesetzt werden (`vos-core external-login set`).
- Ein **Update eines Moduls mit `data_key`** endet mit `data_key_changed`.

Passkeys, Sitzungen, Mitglieder und alle übrigen Daten in `core.db` bleiben erhalten.

### Den alten Schlüssel zurückholen

Jedes Kern-Backup enthält `core.key`. Weil sich der Schlüssel nie ändert (es gibt keine Rotation), passt der aus dem neuesten Kern-Backup.

**(a) Ganzes Kern-Backup einspielen.** Einfach, aber alles seit dem Backup fehlt danach (siehe [Wiederherstellen, Kern](#kern)):

```sh
sudo -u vereinos vos-core backup restore /var/backups/vereinos/core/vereinos-core-<zeit>.tar.age --identity - --replace
sudo systemctl start vereinos
```

**(b) Nur den Schlüssel aus dem neuesten Kern-Backup holen.** `core.db` bleibt, wie sie ist. Auf dem Rechner mit der Identität (nie auf dem Server):

```sh
vos-core backup verify vereinos-core-<zeit>.tar.age --identity ~/identitaet.txt   # erst prüfen
age -d -i ~/identitaet.txt vereinos-core-<zeit>.tar.age | tar x core.key
```

Dann `core.key` auf den Server kopieren (z. B. mit `scp` in das eigene Home) und dort einsetzen:

```sh
sudo install -m 600 -o vereinos core.key /var/lib/vereinos/core.key
rm core.key                     # auf dem Server und auf dem Rechner mit der Identität
sudo systemctl start vereinos
```

`/var/lib/vereinos` ist `data_dir` des Debian-Pakets; bei anderen Installationen den eigenen Ordner nehmen. Die Datei muss genau 32 Bytes haben und `vereinos` gehören (Rechte `0600`), sonst startet der Kern nicht.

**Nach einem Totalausfall** gilt die Reihenfolge aus [Auf einem leeren System](#auf-einem-leeren-system): das Kern-Backup einspielen, **bevor** der Kern zum ersten Mal startet. Sonst legt er als Erststart einen neuen Schlüssel an; Module mit `data_key` meldet der Supervisor dann mit `data_key_changed`.

### Letzter Ausweg: neuer Schlüssel

Nur wenn kein Backup den Schlüssel hat:

```sh
sudo systemctl stop vereinos
sudo -u vereinos vos-core --new-core-key
sudo systemctl start vereinos
```

Der Befehl läuft nur als Besitzer von `core.db` (sonst Exit-Code 2 mit dem passenden `sudo -u`) und nur bei angehaltenem Kern (Sperre `core.lock`, sonst Exit-Code 1 „stop vos-core first“). Einen vorhandenen `core.key` überschreibt er nie (Exit-Code 2 „core.key exists; nothing changed“). Auf stderr nennt er die Folgen von oben und die nächsten Schritte: Kern starten, TOTP neu einrichten, Module mit `data_key` neu installieren oder ihre Daten neu erfassen, Client-Secrets externer Anbieter neu setzen.

**Achtung:** Ein `--new-core-key` lässt sich nicht einfach rückgängig machen. Taucht der alte Schlüssel später doch auf, bringt er die alten Daten zurück, aber alles, was inzwischen mit dem neuen eingerichtet wurde (neu eingerichtetes TOTP, neu erfasste Mandate, neue Client-Secrets), geht dann seinerseits verloren.

### Schnappschüsse am Supervisor vorbei

VM- und Volume-Schnappschüsse (etwa in Proxmox) setzen keine Restore-Markierung `restored_at` für die Module, denn sie laufen am Supervisor vorbei. Nach dem Zurückspielen eines solchen Schnappschusses erkennt VereinOS also nicht, dass Daten älter sind als zuvor: Beiträge und Lastschriften dann von Hand gegen den Kontoauszug prüfen.

## Kopie vor einem Kern-Update

Ein [Kern-Update mit Rückweg](installation.md#automatisch-mit-rückweg) braucht zusätzlich zum verschlüsselten Vorher-Backup (`preinst`) eine Kopie von `core.db`, die der Server **ohne** die Identität wieder einsetzen kann. Dafür ruft `vos-upgrade` bei gestopptem Kern als `vereinos` auf:

```sh
vos-core update snapshot [--id <update>]                     # gibt den SHA-256 der Kopie aus
vos-core update restore-snapshot --sha256 <hash> [--id <update>]   # nur nach einem gescheiterten Update
```

- `snapshot` schreibt mit `VACUUM INTO` nach `<data_dir>/update-snapshot/core.db` (Ordner `0700`, Datei `0600`) und daneben `snapshot.json` mit Zeitpunkt, SHA-256 und Version. Er hält dabei `core.lock` und `backup.lock`; läuft der Kern, endet er mit Exit-Code 1. Die Datenbank öffnet er ohne Migration.
- `restore-snapshot` läuft mit dem Programm der **alten** Version (nach dem Zurückspielen ihres Pakets), ebenfalls unter `core.lock` (Kern läuft: Exit-Code 1). Stimmt der SHA-256 der Kopie nicht, endet er mit Exit-Code 2 und ändert nichts. Sonst verschiebt er `core.db`, `core.db-wal` und `core.db-shm` der neuen Version nach `<data_dir>/before-rollback-<zeit>/` (`0700`), setzt die Kopie ein, stellt wie [beim Restore](#kern) die Löschungen von Mitgliedern und Konten seit dem Zeitpunkt der Kopie in die Warteschlange (`erasure.replay_queued`, Ziel `core_update/<id>`), schreibt `core_update.rolled_back` ins Prüfprotokoll und gibt die Zahl der erneuten Löschungen aus.

Nach einem erfolgreichen Update, einem Rückweg oder einer Ablehnung löscht `vos-upgrade` die Kopie sofort; ebenso, wenn er ohne Auftrag und ohne `inflight` startet und eine Kopie findet (etwa nach einem Stromausfall zwischen Kopie und `inflight`). Nur nach `rollback_failed` bleibt sie für die Handarbeit liegen. Eine liegen gebliebene Kopie löscht der Kern in seiner täglichen Bereinigung 7 Tage nach ihrem Zeitpunkt in `snapshot.json` (fehlt die Datei, nach dem Änderungszeitpunkt des Ordners), aber nur, wenn kein Update läuft (kein `request.json`, kein `state.json`, kein `inflight`). Bis dahin erreichen Löschungen nach Art. 17 DSGVO die Kopie nicht; wer sie früher loswerden will, löscht `<data_dir>/update-snapshot/` von Hand, sobald der Kern wieder läuft. `before-rollback-<zeit>/` löscht der Kern nach 7 Tagen selbst (tägliche Bereinigung); bis dahin liegt dort die Datenbank der neueren Version mit allen Änderungen seit der Kopie, etwa für den Fall, dass jemand doch etwas daraus braucht. `core.key` und die PDFs des Postfachs bleiben beim Rückweg, wie sie sind: Ein Update ändert den Schlüssel nicht, und PDFs, die nach der Kopie hinzukamen, nennt die alte Datenbank nicht.

## Format

- Dateiname `vereinos-<art>-<UTC-Zeit>.tar.age`, Art `core` oder `module-<id>`, Zeit wie `20261026T031500Z`.
- Inhalt: ein unkomprimiertes tar, verschlüsselt mit [age](https://age-encryption.org) (Spezifikation C2SP) an alle Empfänger der Empfängerdatei. Zuerst `manifest.json` (`format: 1`, `kind`, `created_at`, `program_version`; beim Kern `schema_version`; beim Modul `id`, `version`, `digest` und bei PostgreSQL `postgres_digest`), dann die Daten (`core.db`, `core.key`, `inbox/<sha256>.pdf` bzw. `database.pgdump` oder bei SQLite-Modulen `volume.tar`), zuletzt `checksums.json` mit der SHA-256 jedes Eintrags. Das Format bleibt `1`; die Art eines Modul-Backups erkennt man am Eintrag.
- `volume.tar` ist ein unkomprimiertes tar des Volumes mit Namen relativ zu `/data`: nur Ordner und reguläre Dateien, jeder Ordner vor seinem Inhalt, Besitzer `65532:65532`, ohne setuid-, setgid- und sticky-Bits. Im Notfall entpackt `tar x` es ohne VereinOS.
- Daneben `<datei>.sha256` im Format von `sha256sum`.
- Geschrieben wird über `.part`-Dateien mit `fsync` und Umbenennen; Rechte `0600`. Ein abgebrochener Lauf hinterlässt keine `.part`-Datei.

**Grenze:** age verschlüsselt an öffentliche Schlüssel und beweist darum nicht, *wer* ein Backup erstellt hat; jeder, der den öffentlichen Schlüssel kennt, kann eine passende Datei bauen. Darum nur Backups einspielen, die aus dem eigenen Backup-Ordner oder der eigenen Kopie außer Haus stammen.

**Warum age und keine eigene Verschlüsselung:** Mit öffentlichen Empfängerschlüsseln verschlüsseln Kern und Supervisor, ohne ein Geheimnis zu teilen, und der Server kann nichts entschlüsseln. Ein eigenes Format aus AES-GCM wäre selbst gebaute Kryptografie (Aufteilen in Blöcke, Erkennen abgeschnittener Dateien). age ist spezifiziert, authentisiert jeden 64-KiB-Block und erkennt ein abgeschnittenes Ende. Vorbild sind restic und borg mit fertigem, geprüftem Format. Die Bibliothek `filippo.io/age` (BSD-3-Clause) ist die einzige neue Abhängigkeit.

## Exit-Codes

Wie bei `vos-core audit verify`: `0` Erfolg, `1` Laufzeitfehler (Docker, Platte, Kern läuft, Datenbank nicht bereit), `2` Aufruf, Konfiguration, Benutzer, Rechte, Version, keine passende Identität, fehlende oder leere Empfängerdatei, `3` Backup beschädigt (Prüfsumme, Authentisierung, abgeschnitten, `integrity_check`).

## Logs

Die Kopie außer Haus loggt nur Art, Anzahl, Bytes, Dauer und Code (siehe [Kopie außer Haus](#sicherheit)). Ins Log (stderr) der Backups kommen nur Art, Modul-ID, Dateiname, Größe, Dauer, bei SQLite-Modulen die Ausfalldauer (`downtime`) und die Anzahl übersprungener Einträge, und die Art eines Fehlers; nie Inhalte, Pfade oder Dateinamen aus einem Volume, Pfade von Zugangsdaten oder Schlüssel. Meldungen von `docker cp` gibt der Supervisor darum nicht aus. Die Identität steht in keiner Datei, die die Befehle schreiben, in keinem Log und nicht auf stderr. Datenschutz: [Verarbeitungsverzeichnis Backup](datenschutz/backup.md).
