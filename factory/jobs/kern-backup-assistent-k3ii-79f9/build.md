## Runde 1
Status: FERTIG
Commits: c1898f48 Set up the off-site copy in the web UI (K3-ii)
(vorher `git merge main`: Fast-Forward auf 7dec524, ohne Konflikte)

Geändert:
- `core/internal/offsite/request.go` (neu): Anfrageformat `Request` (`ParseRequest` strikt mit `DisallowUnknownFields`, `WriteRequest`), `NewRequestID` (128 bit), `SetupResult` (result.json), Zielübersicht `Target` (`WriteTarget`/`ReadTarget`, nur host/keep_days/at), `Locked` (Lstat), Pfadkonstanten.
- `core/internal/offsite/install.go` (neu): `InstallRequest(InstallPaths, owner, now)` – root-Teil: Ordner und Datei per `os.Root`, Lstat + SameFile, Eigentümer, ≤ 8 KiB, Anfrage in jedem Fall entfernt, Sperrdatei → `locked`, `set` per `WriteConfig` (+Übersicht), `off` entfernt Konfiguration + Übersicht, beide entfernen status.json; Ergebnis mit id nach `ResultDir`. Die Signatur weicht von der Spec ab (Struct statt 6 Strings, plus `owner` und `now`), weil Eigentümerprüfung und Zeitstempel nötig sind.
- `core/internal/offsite/owner_{unix,other}.go` (neu): uid einer Datei, Windows ohne Eigentümer.
- `core/internal/offsite/webdav.go`: `ClientOptions.CheckAddress` → `net.Dialer.Control` (nach DNS, vor connect), `CheckPublicAddress` (Loopback, Link-Local inkl. 169.254.169.254, unspezifiziert, 0.0.0.0/8, Broadcast, Multicast; IPv4-mapped entpackt), Code `address_refused`.
- `core/internal/backupstatus/offsite.go` (neu): `POST …/offsite/test`, `POST …/offsite`, `POST …/offsite/off`, Ratenbegrenzung (10/Konto/Minute), Setup-Zustand im Speicher, `sweep` (Ergebnis mit gleicher id → ok/failed; nach 60 s Anfrage löschen → not_taken, auch per `time.AfterFunc`), Prüfprotokoll `backup.offsite_requested`/`backup.offsite_result`, liegen gebliebene Anfrage (> 60 s, nach Kern-Neustart) wird ersetzt.
- `core/internal/backupstatus/{backupstatus,handler}.go`: `Offsite.target/locked/setup`, Optionen `OffsiteTarget`, `OffsiteLock`, `RunDir`, `SetupResult`, `Offsite` (Client-Optionen, Standard `CheckPublicAddress`, 20 s).
- `core/cmd/vos-core/offsite.go`: `vos-core backup offsite install-request --request … [--owner]` (nur root, Ergebnis nach `$RUNTIME_DIRECTORY`); `setup` schreibt die Zielübersicht.
- `core/cmd/vos-core/backup_wiring.go`: `RunDir` aus `$RUNTIME_DIRECTORY`, sonst `<data_dir>/run` mit einmaliger Warnung beim Aufbau der API.
- Tests: `offsite/request_unix_test.go` (AK 5 Tabellentest, ParseRequest, WriteRequest inkl. Symlink, SSRF-Tabelle, Listener auf 127.0.0.1 bekommt bei IP und `localhost` keine Verbindung), `backupstatus/offsite_test.go` (AK 1–4, 6, 7 mit `httptest.NewTLSServer`/offsitetest und gestellter Uhr), `cmd/vos-core/offsite_test.go` (install-request, Übersicht aus `setup`).
- `packaging/systemd/vos-backup-offsite-setup.{path,service}` (neu), `vos-core.service` (`RuntimeDirectory=vereinos`, `0700`), `build-deb`, `postinst`/`prerm`/`postrm`, `packaging_test.go` (`TestOffsiteSetupUnits`, Zählung 15), `check-units` (Block für den neuen Dienst, 15 Units).
- Oberfläche: `components/offsite-wizard.tsx` (neu: Assistent Ziel → Zugang → Test → Speichern, `OffsiteOffDialog`), `pages/admin-backup.tsx` (Abschnitt mit Einrichten/Ziel ändern/Abschalten, Sperre, Hinweis), `lib/backup.ts` (API, Typen, Entwurf in `sessionStorage` ohne Passwort, „Jetzt nicht“ in `localStorage`), Texte de + en, `offsite-wizard.test.tsx` (neu, AK 9/10), `admin-backup.test.tsx` (geänderter Text).
- `web/e2e/flows/core/backup.spec.ts`: Ablauf „Backup: Kopie außer Haus einrichten“.
- Doku: `docs/backup.md` (Einrichten im Browser/Terminal, Sperrdatei, „Was ein übernommener Kern sieht“, `address_refused`), `docs/datenschutz/backup.md`, `docs/installation.md` (Units), `docs/abnahme-debian-vm.md` (K3-ii-Schritte), `docs/hilfe/{de,en}/backup-ausser-haus.md` (Browser zuerst, Terminal, Sperre; auf ≤ 60 Zeilen gekürzt, wie der Hilfetest verlangt).

Prüfungen:
- `./scripts/check` – grün auf dem Commit c1898f48, `# skipped 0`, app-vitest 2257 bestanden (ohne Wiederholung).
- `./scripts/browsercheck --core --flow core/backup` – grün 4/4 (erster Lauf: Befund „Ziel < 48 px“ am `<summary>` der Aufbewahrung, behoben mit `min-h-12` wie in `totp-dialog.tsx`).
- `./scripts/browsercheck --core --flow core/system` – grün 4/4.
- `packaging/check-units` im debian:13-Container gegen ein mit `build-deb` gebautes Paket (Platzhalter-Programme): `systemd-analyze verify` aller 15 Units ok, `vos-backup-offsite-setup.service` Exposure 0.9 (vos-core 1.5).
- `go test ./packaging/` grün.

Review-Punkte: – (Runde 1)

Entscheidungen / Abweichungen:
- Anfrage wird als temporäre Datei geschrieben und per `link(2)` unter `request.json` veröffentlicht statt direkt mit `O_EXCL|O_NOFOLLOW`: gleiche Semantik (scheitert, wenn der Name in irgendeiner Form existiert, folgt keinem Symlink), aber die Path-Unit sieht nie eine halbe Datei (wie K1 mit rename).
- `ReadWritePaths=… -/var/lib/vereinos-offsite` mit „-“: der Ordner entsteht erst mit dem ersten Lauf des Upload-Dienstes (`StateDirectory=`); ohne „-“ würde der Setup-Dienst vorher am Namespace scheitern.
- Antworten: `test` immer `200 {code}` (ungültige Angaben → `config_invalid`, zählen nicht zur Rate); `offsite` bei gescheitertem Zweittest `422 {error:<code>}`; `off` ohne Einrichtung `409 not_configured` (Spec nannte das nicht).
- „Später“ merkt Adresse, Benutzer, Aufbewahrung in `sessionStorage` (nur der Tab, Datensparsamkeit: der Benutzer kann personenbezogen sein), nie das Passwort. „Jetzt nicht“ blendet den hervorgehobenen Hinweis aus; der Knopf bleibt.
- Kein Desktop-Zwang wie bei K1 (kein Schlüssel zum Speichern/Drucken); der Assistent läuft auf 360 px.
- Ein spätes Ergebnis mit derselben id überschreibt `not_taken` noch (ehrlicher Stand); dann stehen zwei `backup.offsite_result`-Einträge im Prüfprotokoll.
- Browserprüfung: Der echte Kern beantwortet den Test mit `https://127.0.0.1/…` (echtes `address_refused`), danach spielen `page.route` ein funktionierendes Ziel und den root-Dienst (wie beim K1-Schlüsselablauf).

Hinweise für Reviewer:
- SSRF: `ClientOptions.control` in `webdav.go`; Push (`vos-backup-offsite`) nutzt die Prüfung bewusst nicht (Spec: nur der Test).
- Fremder Eigentümer der Anfragedatei lässt sich ohne root nicht erzeugen: Der Testfall läuft nur als root (`TestInstallRequestForeignDir`); ohne root wird der Fall „fremder Ordner“ geprüft (dann wird nichts angefasst, auch nicht gelöscht – wie K1).
- Passwort-Freiheit (AK 7): Logs, Antworten, Prüfprotokoll, result.json, Übersicht, Statusordner, Laufzeit- und Datenordner werden im Handler-Test nach dem Testpasswort durchsucht.

Nur auf der VM prüfbar (`docs/abnahme-debian-vm.md`, K3-ii):
- Path-Unit löst bei `/run/vereinos/offsite-setup/request.json` aus; `RuntimeDirectory=vereinos` (tmpfs, 0700) und `/run/vos-backup-offsite-setup` (0755, bleibt) entstehen wie erwartet; root mit `CAP_DAC_OVERRIDE` kann den 0700-Ordner von vereinos lesen und löschen.
- Echte Einrichtung gegen Storage Box/Nextcloud, danach `systemctl start vos-backup-offsite` überträgt; `sudo -u vereinos cat /etc/vereinos/backup-offsite.json` scheitert; „Abschalten“ → Dienst übersprungen; Sperrdatei → Browser-Weg `locked`; gestoppte Path-Unit → `not_taken` nach 60 s.
- `ProtectSystem=strict` des Kerns lässt Lesen von `/run/vos-backup-offsite-setup/result.json` und `/etc/vereinos/backup-offsite.target.json` zu.
