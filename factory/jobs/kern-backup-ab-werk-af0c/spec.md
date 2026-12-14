# Kern K1: Backup ab Werk – Schlüssel in der Oberfläche, Status und 48-h-Warnung

## Ziel
Auf einem frisch installierten Server läuft heute kein Backup, bis jemand per SSH `sudo vos-core backup keygen` ausführt; das merkt nur, wer das Journal liest. Danach richtet die Administration den Backup-Schlüssel in der Verwaltung ein, bekommt die Identität einmalig zum Speichern/Drucken, sieht je Teil (Kern, jedes Modul mit Datenbank) den letzten Lauf und wird gewarnt, wenn kein gültiges Backup jünger als 48 h ist.

## Umfang
- **Schlüssel erzeugen (Kern, ohne root):** `POST /api/v1/system/backup/keygen` erzeugt mit `age.GenerateHybridIdentity` ein Paar nur im Speicher und antwortet einmal `{identity, recipient}` (`Cache-Control: no-store`). Nichts wird gespeichert; nur erlaubt, solange `backup.RecipientsState` = `missing` (sonst `409 key_exists`). Logik als neue Funktion `backup.GenerateKeyPair(now)`; `Keygen` nutzt sie weiter (CLI unverändert).
- **Öffentlichen Schlüssel eintragen (root über Path-Unit, Vorbild `vos-core-upgrade.path`):** `POST /api/v1/system/backup/recipient {recipient}` (frische Bestätigung) prüft: genau ein von age akzeptierter Empfänger; schreibt ihn atomar nach `<data_dir>/backup-key/request.txt` (`0600` → für root lesbar). Neue Units `packaging/systemd/vos-backup-key.path` (`PathExists=`) und `vos-backup-key.service` (root, oneshot, Sandbox wie upgrade, ohne Netz) rufen `vos-core backup install-recipient --request <datei>`: kein Symlink, Besitzer = Dienstbenutzer des Kerns, ≤ 8 KiB, genau eine Empfängerzeile; schreibt `/etc/vereinos/backup-recipients.txt` mit `O_EXCL`, `0644`, root (gleicher Inhalt/Kommentar wie `Keygen`), löscht die Anfrage immer. Existiert die Datei schon: nichts ändern. Der Kern fragt danach `RecipientsState` ab; nach 30 s ohne `ok` meldet die Oberfläche `install_timeout` und nennt `sudo vos-core backup keygen` als Ausweg. Der Supervisor-Socket wird dafür **nicht** genutzt: Der Supervisor läuft als `vereinos-supervisor`, nicht als root, und eine nicht root-eigene Empfängerdatei lehnen die Backups ab.
- **Laufmarker:** `vos-core backup create` und `vos-supervisor backup create` (auch `--all`, je Modul) schreiben nach jedem Versuch `<out_dir>/.status/<core|module-<id>>.json` = `{"at","result":"ok|failed","code"}` (`0600`, atomar, kein Pfad, kein Fehlertext). `GET /v1/backups` des Supervisors liefert zusätzlich `last_runs: [{module, at, result, code}]`; der Kern prüft sie wie die Dateinamen.
- **Statusquelle für K2:** neues Paket `core/internal/backupstatus`, `func (s *Source) Report(ctx) Report` mit `Level` ∈ `ok|warning|off|unknown` und `Parts[]` (`part` = `core` oder Modul-ID, `last_ok` (neueste Datei samt `.sha256`), `last_run`, `result`, `code`, `age_hours`). Regeln: `off` = Empfängerdatei nicht `ok`; `warning` = ein Teil hat kein OK-Backup jünger als 48 h, oder letzter Lauf `failed` (Schonfrist: kein Teil warnt, solange die Empfängerdatei jünger als 48 h ist); `unknown` = Supervisor nicht erreichbar (Kern trotzdem bewertet). Endpunkt `GET /api/v1/system/backup` (`core.system.read` oder `core.modules.manage`). Kernordner: `VOS_BACKUP_DIR`, sonst `/var/backups/vereinos/core`.
- **Oberfläche:** Seite `pages/admin-backup.tsx` (`/verwaltung/backup`, Eintrag in der Verwaltung): Statuskarte, Tabelle je Teil (OK/Fehler/„noch keins“, Alter), Warnbanner bei `warning`/`off`. Assistent „Backup einrichten“ (siehe Bedienung). Erinnerungskarte auf `admin-home.tsx`, solange `off`. Bereich `backup` in `DESKTOP_ONLY_AREAS` und `auth.DesktopViewAreas` (sperrt Einrichten).
- **Prüfprotokoll:** `backup.key_requested` (Akteur Konto, Ziel `backup/recipients`, Detail `type` = `pq|x25519`), nie Schlüssel. `keygen` wird nicht protokolliert (ändert nichts).
- Doku: `docs/backup.md`, `docs/supervisor-schnittstelle.md`, `docs/nur-am-computer.md`, `docs/datenschutz/backup.md`; Hilfe `docs/hilfe/{de,en}/backup.md`; i18n de+en; Browserprüfungs-Ablauf `core/backup`. Keine Kern-Migration.

## Nicht im Umfang
Schlüssel ersetzen/weitere Empfänger in der Oberfläche; Ablage außer Haus; Wiederherstellung in der Oberfläche; Benachrichtigung per Mail/Push; Änderungen am Einrichtungsassistenten `setup.tsx`.

## Akzeptanzkriterien
1. `POST …/keygen` ohne Empfängerdatei liefert Identität (`AGE-SECRET-KEY-PQ-1…`) und passenden `age1pq1…`; mit Datei `409`; ohne Recht `403`. Test: Datenverzeichnis und `/etc` danach unverändert, Log-Ausgabe enthält den Schlüssel nicht.
2. `POST …/recipient` ohne frische Bestätigung `403 reauth_required`; mit ungültigem oder zwei Empfängern `400`; sonst Anfragedatei `0600` und Eintrag `backup.key_requested`.
3. `install-recipient` (tabellengetrieben): Symlink, fremder Besitzer, zu groß, kein/zwei Empfänger → Exit 2, nichts geschrieben, Anfrage gelöscht; gültig → Datei `0644`, `RecipientsState` = `ok`; vorhandene Datei bleibt bytegleich.
4. `packaging/check-units` und Paket-Tests: beide Units installiert und aktiviert, Service als root ohne Netz; Ablauf auf der VM: Assistent → nächstes `systemctl start vos-core-backup` erzeugt ein Backup, das `vos-core backup verify --identity` mit der heruntergeladenen Datei besteht.
5. Laufmarker: erfolgreicher und fehlgeschlagener `create` (Kern, Modul, `--all`) schreiben `ok` bzw. `failed`+Code; `GET /v1/backups` liefert `last_runs`, ungültige Einträge verwirft der Kern (`503`).
6. `backupstatus` (tabellengetrieben, feste Uhr): off / ok / 47 h ok / 49 h warning / letzter Lauf failed / Schonfrist / Supervisor weg → `unknown` mit Kern-Teil.
7. Assistent: Identität nur im Komponentenzustand (Test: kein `localStorage`/`sessionStorage`-Eintrag), Abbruch vor „Eintragen“ sendet nichts; Bestätigung verlangt die letzten 4 Zeichen der Schlüsselzeile.
8. Seite zeigt je Teil Status und Alter, Banner bei `warning`/`off`; auf dem Handy ist „Einrichten“ gesperrt (Hinweis „Nur am Computer“), Lesen frei.
9. Alle neuen Texte in de und en (`pnpm test` prüft Schlüssel); Hilfeseite verlinkt; `./scripts/browsercheck --core` mit Ablauf `core/backup` grün (360 px/Desktop, hell/dunkel, axe), `./scripts/check` grün.

## Sicherheit & Datenschutz
- Identität existiert nur im RAM des Kerns während einer Anfrage und im Browser-Zustand; nie in DB, Datei, Log, Prüfprotokoll, Antwort-Cache. Fehlertexte nennen keinen Schlüssel.
- Root-Teil nimmt nur einen öffentlichen Schlüssel an, strikt geprüft; ein übernommener Kern kann höchstens einen eigenen Empfänger setzen, solange **keine** Datei existiert (bewusstes Restrisiko, dokumentieren; vorhandene Datei wird nie geändert).
- Rechte: Status `core.system.read`|`core.modules.manage`; Erzeugen/Eintragen `core.modules.manage` + frische Bestätigung beim Eintragen.
- Statusdaten enthalten nur Modul-IDs, Zeiten, Codes – keine personenbezogenen Daten, keine Pfade. Modulgrenzen unberührt.

## Bedienung
Assistent „Backup einrichten“ (4 Schritte): 1. Erklärung (was, warum Papier + Passwortmanager), 2. „Schlüssel erzeugen“ → Identität anzeigen, Knöpfe „Als Datei speichern“ (Blob, `vereinos-backup-identitaet-<datum>.txt`) und „Drucken“ (Druckansicht nur mit Schlüsselzeile, Datum, Hinweis), deutliche Warnung „Geht verloren, wenn du dieses Fenster schließt“, 3. Bestätigen (letzte 4 Zeichen eintippen), 4. „Eintragen“ mit Passkey → Fortschritt bis `ok`. „Später“ schließt (Karte bleibt), „Jetzt nicht“ blendet die Startseiten-Karte in diesem Browser aus; der Banner auf der Backup-Seite bleibt. Alle Texte über i18n, Material-3-Tokens.

## Vorbild
Home Assistant (Backup-Verschlüsselungsschlüssel einmalig zum Herunterladen/Ausdrucken, Warnung „letztes Backup zu alt“); eigener Vorläufer `vos-core-upgrade.path` für root-Schritte.

## Später
- Notfallblatt zum Ausdrucken (Ort der Identität, Admins, Befehle für Neuaufbau).
- Wiederherstellungsprobe mit Erinnerung (vierteljährlich; braucht gespeichertes Datum → Migration 0048) – Prüfung möglichst auf dem Laptop, nicht mit Identität auf dem Server.
- Schlüssel wechseln / weitere Empfänger in der Oberfläche; Benachrichtigung bei `warning`.
