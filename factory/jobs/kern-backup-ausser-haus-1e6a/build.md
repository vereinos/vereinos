## Runde 1
Status: FERTIG
Commits: 19e383d Copy backups off-site to WebDAV nightly (K3-i) (davor `git merge main`, schnell vorgespult auf d1bd3e8)
Geändert:
- `core/internal/offsite/` (neu): `config.go` Konfiguration lesen/prüfen/atomar schreiben (`0600`, ohne `--replace` per `os.Link`, damit nichts überschrieben wird), `Secret` druckt sich als `[redacted]`; `webdav.go` Client (PROPFIND 0/1, PUT gestreamt mit `Content-Length` und Stillstands-Abbruch nach 5 min, MOVE, DELETE), keine Weiterleitungen, Basic-Auth nur an Schema+Host der URL, kein Proxy, 8 MiB-Grenze, Fehler → Codes; `push.go` Ablauf `.vos-upload` → Größe → MOVE, älteste zuerst, Reste aufräumen, Rotation je Art erst nach vollem Erfolg; `status.go` Statusdatei (`0644`, atomar, `last_ok` bleibt); `offsitetest/` WebDAV-Fake für die Tests beider Pakete.
- `core/cmd/vos-core/offsite.go`: `vos-core backup offsite setup|push|status`; `backup.go` verdrahtet den Unterbefehl.
- `core/internal/backupstatus`: `Report.offsite` und `Source.Offsite` (Konfig nur `Lstat`); beeinflusst `level` nicht.
- `core/internal/syshealth`: Prüfung `backup_offsite` (`OffsiteSource`), Codes `offsite_off|missing|stale|failed`, Benachrichtigungstexte de/en (Art `system.backup`); `syshealth_wiring.go` hängt sie an.
- `packaging/`: `vos-backup-offsite.service`/`.timer`, Benutzer in `sysusers.conf`, build-deb/postinst/prerm/postrm, `packaging_test.go` (Unit, Sichtbarkeit, ExecCondition, Timer), `check-units` (13 Units, Zeilen, Exposure ≤ vos-core).
- `web/app`: Abschnitt „Kopie außer Haus“ in `admin-backup.tsx` (Zustände off/unknown/pending/failed/stale/ok), `lib/backup.ts` (`offsiteView`), Systemseite kennt `backup_offsite`, Texte de+en, vitest je Zustand; e2e-Abläufe `core/backup` und `core/system` ergänzt.
- Doku: `docs/backup.md` („Kopie außer Haus“ neu, Zeitplan, Status-JSON, Logs), `docs/datenschutz/backup.md` (AV-Vertrag, Frist `keep_days`, Restrisiko), `docs/systemzustand.md`, `docs/installation.md` (purge), `docs/abnahme-debian-vm.md`, neue Hilfeseite `docs/hilfe/{de,en}/backup-ausser-haus.md`.
Prüfungen: ./scripts/check – grün (`# skipped 0`, „all checks passed“). `./scripts/browsercheck --core --flow core/system` – grün (4/4). `./scripts/browsercheck --core --flow core/backup` – 3 Läufe, jeweils nur der bekannte, zeitabhängige Schritt „Backup: Server übernimmt den Schlüssel nicht“ rot (mobile bzw. desktop-hell, wechselnd; steht als offener Punkt in `factory/backlog.md` Z. 754, betrifft den Assistenten aus K1, nicht diesen Job). Der neue Schritt „Backup: Kopie außer Haus“ ist in allen vier Projekten grün, ohne CSP-, Konsolen- oder axe-Befund.
Review-Punkte: – (Runde 1)

Abweichungen von der Spec (begründet):
- **`ConditionPathExists=` zusätzlich zu `ExecCondition=`.** `LoadCredential=` mit fehlender absoluter Quelldatei lässt die Unit scheitern, bevor `ExecCondition` überhaupt läuft (systemd `exec-credential.c`). Ohne Einrichtung wird der Lauf darum per Unit-Bedingung übersprungen; `ExecCondition` prüft `test -s %d/offsite` und überspringt eine leere Datei mit Hinweis. Im Debian-13-Container (systemd 257) geprüft: ohne Datei `ConditionResult=no`, leere Datei „Skipped due to exec-condition“ mit Hinweis.
- **Hilfe als eigene Seite `backup-ausser-haus`** statt Abschnitt in `backup.md`: der Hilfetest begrenzt Seiten auf 60 Zeilen. `backup.md` verweist darauf.
- **`offsite.unreadable`** zusätzlich im Report, damit die Seite den Zustand „Statusdatei unlesbar“ (AK 11) zeigen kann.
- **`quota` auch für HTTP 413**, nicht nur 507.
- Backups, die die Rotation außer Haus sofort wieder löschen würde (lokal älter als `keep_days`, nicht unter den 3 neuesten), werden gar nicht erst hochgeladen – sonst bei `keep_days` < lokaler Frist jede Nacht hoch- und wieder gelöscht.
- Zusätzlich verborgen (wegen `CAP_DAC_READ_SEARCH` liest der Dienst sonst jede Datei): `/etc/gshadow`, `/etc/sudoers*`, `/etc/ssh`, `/etc/ssl/private`, `/etc/vereinos`, `/etc/credstore*`, Sockets von Supervisor/Docker; `/var` als leeres tmpfs mit nur den Backup-Ordnern (ro) und dem Statusordner (`BindPaths=`).

Im Container geprüft (Debian 13, systemd 257, privilegiert, echtes `vos-core`-Binary): Bedingungen wie oben; mit Konfiguration liest der Dienst die `0700`-Backup-Ordner von `vereinos` über die Capability, schreibt `status.json` (`0644`, Ordner `0755`) mit `code: unreachable` gegen ein absichtlich totes Ziel; `/var/lib/vereinos/core.db` fehlt im Dienst, `/etc/shadow`, `/etc/gshadow` sind leer, `/home`, `/root`, `/etc/vereinos` leer und unzugänglich; Capabilities genau `0x4` (`CAP_DAC_READ_SEARCH`). `systemd-analyze verify` sauber, Exposure 1.5 (= vos-core.service).

Nur auf der VM prüfbar (`docs/abnahme-debian-vm.md`, Abschnitt 9 ergänzt):
- `LoadCredential=` selbst: Im Docker-Container stellt systemd keine Credentials bereit (auch `systemd-run -p LoadCredential=…` liefert ein leeres Verzeichnis), dort habe ich es per Drop-in umgangen. Ob der Dienst die Datei über `$CREDENTIALS_DIRECTORY/offsite` bekommt und `ExecCondition` mit `%d` sie sieht, zeigt erst die VM.
- Echte Übertragung auf eine Storage Box oder Nextcloud (Nextcloud-Eigenheiten bei `MOVE`/`PROPFIND`, Storage-Box-Pfade).
- `systemd-run -p User=vereinos-offsite …` mit den Pfad-Einstellungen gegen `core.db` und `/etc/shadow` (Befehle stehen in der Abnahme).

Hinweise für Reviewer:
- Passwort-Lecks: `Secret`-Typ, Fehlertexte nur Vorgang/Code/Status (`offsite.Error`), Log nur Art/Anzahl/Bytes/Dauer/Code; Tests `TestOffsiteSetupRefuses`, `TestOffsitePush` (auch falsches Passwort), `TestErrorsWithoutSecrets`, `TestParseConfig` (fmt/slog).
- `setup` prüft „vorhandene Datei ohne `--replace`“ vor dem Lesen des Passworts und vor der Verbindung (Exit 2, bytegleich).
- Läuft ein lokales Backup-Rotieren genau während eines Uploads, endet der Lauf mit `local_read`; die nächste Nacht holt nach (Timer 5:00 nach den Backups 3:00–4:30).
- `config_invalid` deckt auch ein fehlendes/unlesbares Credential ab.

## Runde 2
Status: FERTIG
Commits: 8171371 Merge branch 'main' into factory/kern-backup-ausser-haus-1e6a; e9d14b3 Never replace off-site copies; explain each failure code
Geändert:
- `core/internal/offsite/webdav.go`: `MOVE` mit `Overwrite: F`; HTTP 412 → neuer Code `remote_conflict` (in `Codes`, damit Statusdatei ihn annimmt).
- `core/internal/offsite/push.go`: Vorabvergleich aller zu sendenden Backups – liegt Archiv oder `.sha256` auf dem Ziel schon mit anderer Größe, endet der Lauf vor dem ersten `PUT` mit `remote_conflict`, ohne Rotation; `.sha256` wird nur noch hochgeladen, wenn sie fehlt; Zeitstempel > now + 1 Tag (`FutureSlack`) werden nicht hochgeladen und zählen bei der Rotation nicht zu den 3 neuesten (bleiben aber liegen); verwaiste `.sha256` (Backup fehlt, nicht behalten) löscht die Rotation mit; Info-Log „rotation removed backups“ mit `count`; `hasKey` entfernt.
- `core/internal/offsite/offsitetest`: Fake beachtet `Overwrite: F` (412 bei vorhandenem Ziel).
- `core/internal/offsite/offsite_test.go`: `TestRemoteConflict` (Archiv bzw. `.sha256` lokal mit anderer Größe untergeschoben → nur `PROPFIND`, Kopie außer Haus bytegleich; `Move` ersetzt nie), Rotation „leftover checksum files“ (inkl. Log-Anzahl) und „dated in the future“, 412 in der Code-Tabelle.
- `web/app/src/locales/{de,en}.json`: jeder Fehlercode mit Handlungshinweis, `remote_conflict` neu; `off` sagt „vorerst nur im Terminal, bitte die Person, die den Server betreut; Assistent geplant“; `pending` nennt 5–6 Uhr statt „kommende Nacht“; `stale` ohne feste 48 Stunden; Prüfungsname „Kopie außer Haus“ (auch `core/internal/i18n`, Abnahme-Doku) statt „Backup außer Haus“.
- `web/app/src/lib/backup.ts`, `admin-backup.tsx`, `admin-backup.test.tsx`: Code `remote_conflict`, `MAX_AGE_HOURS`-Import entfällt, vitest-Fall für `remote_conflict` und neue Texte.
- `docs/hilfe/{de,en}/backup-ausser-haus.md` (51 Zeilen): Satz zu Terminal/Betreuung/Assistent, Platzhalter ADRESSE/BENUTZER, Beispiele Nextcloud/Storage Box/NAS, Hinweis auf `sudo`-Passwort und englische Ausgabe, Abschnitte „Wenn es nicht klappt“ (Code → Ursache → Handgriff) und „Abschalten“, Restrisiko Verdrängung.
- `docs/backup.md`: Ablauf mit „Nie überschreiben“, Zukunfts-Zeitstempel, verwaiste `.sha256`, Code `remote_conflict` in der Tabelle, Beispiel-URLs im Setup-Abschnitt, Restrisiko Verdrängung über die Rotation + Empfehlung Versionierung/Papierkorb; veralteten Satz „Ablage außer Haus folgt später“ in der Einleitung korrigiert. `docs/datenschutz/backup.md`: dasselbe Restrisiko und Empfehlung.
Prüfungen: ./scripts/check – grün (`# skipped 0`, „all checks passed“). `./scripts/browsercheck --core --flow core/system` – grün (4/4). `./scripts/browsercheck --core --flow core/backup` – „Backup: Kopie außer Haus“ in allen vier Projekten grün; rot nur der bekannte, separat bearbeitete Schritt „Server übernimmt den Schlüssel nicht“ (mobile-hell, Zeitlimit).
Review-Punkte:
- Security 1 (hoch, Überschreiben): behoben wie verlangt (`Overwrite: F`, 412 → `remote_conflict`, Vorabprüfung ohne Upload und ohne Rotation, Test bytegleich). Eigener Code statt `size_mismatch`, weil die Ursache (untergeschobenes Backup) und der Handgriff andere sind.
- Security 2 (niedrig, Verdrängung): Restrisiko in beiden Dokus und auf der Hilfeseite, Versionierung/Papierkorb empfohlen; Zukunfts-Zeitstempel umgesetzt (weder hochgeladen noch bei den 3 neuesten gezählt).
- UX 1 (mittel, Handlungshinweise): behoben für alle Codes, de + en.
- UX 2 (mittel, Hilfe „Wenn es nicht klappt“/Abschalten): behoben.
- UX 3 (mittel, Terminal/Assistent/Betreuung): behoben in Hilfe und Text `backup.offsite.off`.
- UX 4 (niedrig, Platzhalter, Beispiele, Ordner muss existieren, sudo-Passwort): behoben. UX 5 (englische CLI-Ausgabe): Satz in der Hilfe. UX 6: keine Änderung nötig (laut Review). UX 7 (`pending`): behoben; Einheiten Tage/Stunden bleiben (harmlos laut Review).
- Code 1 (verwaiste `.sha256`): behoben. Code 2 (Rotation loggen): behoben. Code 3 (`hasKey`): behoben. Code 4 (`Overwrite: T`): durch Security 1 erledigt.
- UI 1: kein Handlungsbedarf. UI 2 (`role="alert"`): bleibt nur beim Zustand „fehlgeschlagen“, der in `syshealth` immer `error` ist; „zu alt“, „wartet“, „aus“ haben keine Rolle. Ein echter Fehlschlag soll gemeldet werden. UI 3 (48 Stunden): Text ohne feste Schwelle. UI 4 (Begriffe): einheitlich „Kopie außer Haus“ / „Off-site copy“.
Abweichung/Korrektur der Spec: Der Satz in „Umfang → Ablauf push“ „Fehlt eine Datei dort **oder hat eine andere Größe**: PUT …“ gilt nicht mehr. Richtig: Nur eine fehlende Datei wird hochgeladen; ein vorhandener endgültiger Name mit anderer Größe wird nie ersetzt, der Lauf endet dann ohne Übertragung und ohne Rotation mit `remote_conflict` (zusätzlicher Code zur Liste in „Umfang“). Ebenso werden Backups mit Zeitstempel > now + 1 Tag nicht hochgeladen und bei „die 3 neuesten bleiben“ nicht mitgezählt.
Hinweise für Reviewer:
- Gleich große, aber inhaltlich andere Dateien erkennt der Dienst nicht (WebDAV-Prüfsummen nicht einheitlich, Spec „Nicht im Umfang“); dagegen schützt nur, dass nie ersetzt wird.
- Rennen zwischen Vorabprüfung und `MOVE` fängt `Overwrite: F` ab (412 → `remote_conflict`); getestet direkt über `Client.Move`.
- VM-Abnahme: Nextcloud und Storage Box müssen auf `Overwrite: F` mit 412 antworten (RFC 4918); in `docs/abnahme-debian-vm.md` steht der Lauf weiterhin, ein zweiter Lauf darf nichts übertragen.
