# Kern K3-ii: Kopie außer Haus im Browser einrichten, testen und abschalten

## Ziel
Seit K3-i kopiert der Server Backups nachts per WebDAV außer Haus, eingerichtet wird das aber nur mit `sudo` im Terminal, das die meisten Vereins-Admins nicht haben. Danach richtet eine Person mit `core.modules.manage` das Ziel unter Verwaltung → Backup in einem Assistenten ein, testet die Verbindung vorher, ändert oder schaltet es ab. Das Passwort liegt danach nur in der root-Datei aus K3-i; der Kern behält es nicht und kann es nie zurücklesen.

## Umfang
Entscheidungen (Annahmen):
- **Muster wie K1 (`vos-backup-key.path`)**: Kern schreibt eine Anfrage, ein kleiner root-Dienst ohne Netz übernimmt sie mit eigenen Prüfungen und löscht sie in jedem Fall. **Keine Migration**, nichts in `core.db`.
- **Anfrage nur im RAM-Dateisystem**: `vos-core.service` bekommt `RuntimeDirectory=vereinos` (`0700`); Anfrage `/run/vereinos/offsite-setup/request.json` (`0600`, `O_EXCL|O_NOFOLLOW`, ≤ 8 KiB): `{"v":1,"id","action":"set|off","url","user","password","keep_days","replace"}`. `id` = 128 bit Zufall. Ohne `$RUNTIME_DIRECTORY` (Entwicklung) nimmt der Kern `<data_dir>/run/` und loggt das einmal als Warnung. Eine nicht übernommene Anfrage löscht der Kern nach 60 s (Ergebnis `not_taken`).
- **Verbindungstest macht der Kern**, nicht der root-Dienst: Der Kern hat das Passwort ohnehin im Speicher und hat Netz; der root-Dienst bleibt bei `PrivateNetwork=yes`. Der Test nutzt `offsite.NewClient` + `CheckFolder` (PROPFIND Depth 0, Codes aus K3-i). Vor dem Schreiben der Anfrage testet der Kern erneut.
- **SSRF-Schutz beim Test**: Ziel-IP wird beim Verbinden geprüft (`net.Dialer.Control`, auch gegen DNS-Rebinding): Loopback, Link-Local (inkl. `169.254.169.254`), unspezifiziert, Multicast → Code `address_refused`. Private Netze (NAS im Vereinsheim) bleiben erlaubt. Höchstens 10 Tests je Konto und Minute (`429 rate_limited`). Antwort nur ein Code, nie Text oder Body des Ziels.
- **Sperre für Vorsichtige**: Existiert `/etc/vereinos/backup-offsite.lock` (root legt sie per `sudo touch` an), lehnt der root-Dienst jede Browser-Anfrage mit `locked` ab; der Kern sieht das per `Lstat` und zeigt den Assistenten dann nicht.
- **SFTP und S3 passen nicht mehr hinein** (je eigener Client, Host-Key-Pinning bzw. SigV4 und eigene Akzeptanzkriterien) → Später.

Bauteile:
- `core/internal/offsite`: `ParseRequest`/`WriteRequest` (strenges JSON, `DisallowUnknownFields`), `InstallRequest(reqPath, cfgPath, lockPath, targetPath, resultDir, statusDir)`, Ergebnisdatei `{"id","at","action","result":"ok|failed","code"}`, Zielübersicht `/etc/vereinos/backup-offsite.target.json` (`0644`, root) `{"host","keep_days","at"}` – kein Pfad, kein Benutzer, kein Passwort. `vos-core backup offsite setup` (K3-i) schreibt die Übersicht ebenfalls.
- CLI `vos-core backup offsite install-request --request <pfad>` (nur root, nur für den Dienst): prüft Datei (regulär, kein Symlink, Eigentümer `vereinos`, ≤ 8 KiB), entfernt sie immer, prüft per `Config.Check`, `set` schreibt atomar `0600` (vorhandene nur bei `replace:true`, sonst `exists`), `off` entfernt Konfiguration und Übersicht; bei `set` und `off` entfernt er `/var/lib/vereinos-offsite/status.json` (alter Stand gehört zum alten Ziel). Codes: `ok`, `invalid`, `exists`, `locked`, `failed`.
- Packaging: `vos-backup-offsite-setup.path` (`PathExists=/run/vereinos/offsite-setup/request.json`) und `.service` (oneshot, root, `CapabilityBoundingSet=CAP_DAC_OVERRIDE`, `ProtectSystem=strict`, `ReadWritePaths=/etc/vereinos /run/vereinos/offsite-setup /var/lib/vereinos-offsite`, `PrivateNetwork=yes`, `RuntimeDirectory=vos-backup-offsite-setup` `0755` mit `RuntimeDirectoryPreserve=yes` für `result.json` `0644`, Härtung wie `vos-backup-key.service`); build-deb, postinst/prerm/postrm, `packaging_test.go`, `check-units`.
- `backupstatus`: `POST /api/v1/system/backup/offsite/test` `{url,user,password}` → `{code}`; `POST …/offsite` `{url,user,password,keep_days,replace}` → `202 {id}`; `POST …/offsite/off` → `202 {id}`. `Report.offsite` zusätzlich `target {host,keep_days}|null`, `locked`, `setup {id,state:"pending|ok|failed|not_taken",code}|null` (letzte eigene Anfrage, nur im Speicher). Prüfprotokoll `backup.offsite_requested` (Detail `action`, `replace`) und `backup.offsite_result` (`action`, `code`).
- Oberfläche `admin-backup.tsx` + neue Komponente `offsite-wizard.tsx`, `lib/backup.ts`; Texte de + en; Hilfe `docs/hilfe/{de,en}/backup-ausser-haus.md` (Browser zuerst, Terminal als Alternative, Sperrdatei).
- Doku: `docs/backup.md`, `docs/datenschutz/backup.md`, `docs/abnahme-debian-vm.md`, Abschnitt „Was ein übernommener Kern sieht“ (siehe Sicherheit).

## Nicht im Umfang
SFTP, S3, mehrere Ziele, „Jetzt übertragen“, Test der gespeicherten Verbindung ohne erneute Passworteingabe, Löschen der Kopien auf dem Ziel beim Abschalten, Ende-zu-Ende-Verschlüsselung des Passworts am Kern vorbei.

## Akzeptanzkriterien
1. `…/offsite/test` gegen `httptest.NewTLSServer`: `207` → `ok`; 401, 404, Weiterleitung, TLS-Fehler, `http://`, Benutzer in URL → passender Code aus K3-i; Ziel `127.0.0.1`, `::1`, `169.254.169.254` und ein Name, der auf Loopback auflöst → `address_refused` ohne Verbindungsaufbau; 11. Test in einer Minute → `429` (Handler-Tests).
2. `test`, `offsite` und `off` brauchen `core.modules.manage`; `offsite` und `off` zusätzlich frische Bestätigung und keinen Web-Terminal-Kontext (`403 reauth_required`), sonst nichts geschrieben (Test).
3. `POST …/offsite` testet erneut, schreibt bei Erfolg die Anfrage `0600` in den Laufzeitordner, antwortet `202 {id}`; läuft schon eine Anfrage → `409 pending`; Sperrdatei vorhanden → `409 locked`; Zielübersicht vorhanden und `replace:false` → `409 exists` (Test).
4. Nicht übernommene Anfrage ist nach 60 s gelöscht, `setup.state = not_taken` (Test mit Uhr).
5. `install-request` (Tabellentest): gültiges `set` → Konfiguration bytegleich mit der Ausgabe von `WriteConfig`, `0600`; Symlink, fremder Eigentümer, > 8 KiB, unbekanntes Feld, ungültige URL → `invalid`, nichts geschrieben; vorhandene Konfiguration ohne `replace` bzw. Sperrdatei → `exists`/`locked`, Konfiguration bytegleich; `off` entfernt Konfiguration und Übersicht; Anfrage ist in jedem Fall weg; `result.json` trägt die `id`.
6. `GET /api/v1/system/backup` liefert `target`, `locked` und `setup`; `setup.state` wechselt auf `ok`/`failed` erst bei `result.json` mit derselben `id` (Handler-Test).
7. Ein eindeutiges Testpasswort steht nach allen Erfolgs- und Fehlerpfaden von `test`, `offsite`, `off`, `install-request` in keinem Log, keiner Antwort, keinem Prüfprotokoll-Eintrag, `result.json`, Übersicht oder Statusdatei; im Dateisystem nur in der root-Konfiguration (Test).
8. `packaging_test.go` prüft Path/Service (root-Rechte, einzige Capability, kein Netz, beschreibbare Pfade, `RuntimeDirectory`) und `RuntimeDirectory=vereinos` in `vos-core.service`; `check-units` grün.
9. Assistent (vitest): Schritte Ziel → Zugang → Test → Speichern; „Speichern“ erst nach gelungenem Test aktiv; Fehlercodes mit Handlungshinweis; „Später“ merkt den Stand ohne Passwort, „Jetzt nicht“ blendet den Hinweis aus, Start jederzeit über Verwaltung → Backup.
10. Eingerichtet (vitest): zeigt Host und Aufbewahrung, „Ziel ändern“ verlangt alle Angaben neu (Passwortfeld immer leer, `autocomplete="new-password"`), „Abschalten“ mit Bestätigungsdialog; bei `locked` nur Hinweis auf die Sperre.
11. `./scripts/browsercheck --core` mit neuem Ablauf „Backup: Kopie außer Haus einrichten“ (Fake-Ziel, root-Dienst simuliert) ohne Befunde; `./scripts/check` grün; alle Texte de + en.
12. VM-Abnahme (`docs/abnahme-debian-vm.md`): Einrichten im Browser gegen Storage Box oder Nextcloud, danach `systemctl start vos-backup-offsite` überträgt; `sudo -u vereinos cat /etc/vereinos/backup-offsite.json` scheitert; nach „Abschalten“ wird der Dienst übersprungen; mit Sperrdatei lehnt der Browser-Weg ab.

## Sicherheit & Datenschutz
- **Was ein übernommener Kern sieht (ehrlich, so in `docs/backup.md`)**: Während des Einrichtens nichts schützt das Passwort vor einem bereits übernommenen Kern: TLS endet im Kern, die Seite liefert der Kern aus, der Kern testet selbst. Er kann außerdem jederzeit das Ziel abschalten oder auf ein eigenes umstellen (künftige Kopien bleiben age-verschlüsselt, alte Kopien am alten Ziel bleiben unberührt). Geschützt ist: ein **später** übernommener Kern kann gespeicherte Zugangsdaten nicht lesen (root-Datei, Kern mit `ProtectSystem=strict`, kein Rücklesen per API), und keine Kopie außer Haus löschen. Empfehlungen: eigenes Unterkonto nur für den Backup-Ordner (Storage-Box-Unterkonto, Nextcloud-App-Passwort), Versionierung/Papierkorb am Ziel; wer dem Kern das nicht zutraut, richtet im Terminal ein und legt die Sperrdatei an.
- Passwort nur im RAM des Kerns für die Dauer der Anfrage und ≤ 60 s in `/run` (tmpfs, `0600`); `offsite.Secret` überall; nie in DB, Logs, Prüfprotokoll, Antworten. Rechte wie AK 2.
- Root-Dienst: kein Netz, eine Capability, liest nur den Anfrageordner, schreibt nur die genannten Pfade; Eingaben wie aus fremder Hand geprüft.
- Datenschutz: Benutzername des Ziels kann personenbezogen sein → nicht in Übersicht, Report oder Protokoll. Neuer Verarbeiter wie K3-i (AV-Vertrag-Hinweis bleibt).

## Bedienung
Assistent in Verwaltung → Backup, Abschnitt „Kopie außer Haus“, wenn nicht eingerichtet: Kurztext mit Beispielen (Nextcloud, Storage Box, NAS) → Adresse → Benutzer und Passwort (Passwort-Manager-tauglich) → Aufbewahrung (Standard 30 Tage, eingeklappt) → „Verbindung testen“ → „Speichern“ mit Passkey-Bestätigung → „Wird übernommen …“ bis `ok`/Fehler. „Später“ und „Jetzt nicht“ wie beim Schlüssel-Assistenten aus K1. Material-3-Tokens, 360 px, alle Texte über i18n.

## Vorbild
K1 (`vos-backup-key.path`); Home Assistant (Backup-Orte mit Verbindungsprüfung beim Anlegen, Zugangsdaten nie wieder angezeigt); systemd `LoadCredential`.

## Später
K3-iii SFTP (`pkg/sftp` vs. eigener SFTP-v3-Client auf `x/crypto/ssh`, Host-Key-Pinning im Assistenten); K3-iv S3 (SigV4, Object Lock); „Jetzt übertragen“ und Test der gespeicherten Verbindung über einen Dienst als `vereinos-offsite`; Benachrichtigung bei Zieländerung über einen Weg außerhalb des Kerns; mehrere Ziele.
