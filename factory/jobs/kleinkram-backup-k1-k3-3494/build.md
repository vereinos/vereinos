## Runde 1
Status: FERTIG
Commits: 99b44e14 backup: harden off-site push, clean logs, clearer setup texts
Geändert:
- `core/internal/backupstatus/handler.go`: zweiter Audit-Eintrag `backup.key_request_failed` (gleiches Ziel/Detail, nie der Schlüssel), wenn `writeRequest` scheitert; Kommentar zur Reihenfolge; Logs nur `kind`; `offsite.CleanStaleRequests` beim Bauen des Handlers.
- `core/internal/backupstatus/backupstatus.go`, `offsite.go`: alle `"err", err` → `"kind", errKind(err)`; eigene kleine `errKind` (timeout, canceled, not_found, permission, unreachable, failed). `unreachable` über `*net.OpError`/ECONNREFUSED statt `net.Error`, weil `syscall.Errno` selbst `net.Error` erfüllt (sonst würde jeder Dateifehler „unreachable“).
- `core/cmd/vos-core/{main,backup_wiring,syshealth_wiring}.go`: `newBackupStatus` einmal in `newCore` als `c.backups`, Backup-API und syshealth teilen die Quelle.
- `core/internal/offsite/request.go`: `CleanStaleRequests(dir)` (nur reguläre Dateien `.request.json.*` direkt in `dir`, Lstat, kein Symlink, symlinkter Ordner wird abgelehnt); `WriteRequest` räumt solche älter als 60 s weg.
- `core/internal/offsite/webdav.go`: `Client.Get(ctx, name, max)`; `push.go`: Vorabvergleich holt bei gleich großem Archiv + `.sha256` die `.sha256` (≤ 1 KiB) und endet bei anderem Inhalt vor dem ersten PUT mit `remote_conflict`; `offsitetest` kann GET.
- `packaging/systemd/vos-backup-offsite.service`: `IPAddressDeny=localhost link-local multicast`, `IPAddressAllow=127.0.0.53/32`; `packaging_test.go` und `check-units` prüfen beides (weiter 15 Units).
- `web/ui/src/theme.ts`, `tokens.css`: genau ein Token `warning` (feste Bernstein-Tonpalette, Ton 40 hell / 80 dunkel; hell `#865300`), `--color-warning`/`text-warning`.
- `web/app/src/pages/admin-system.tsx`: `text-warning` für `warn`, beide Statuszeilen `empty:sr-only`.
- `web/app/src/components/backup-setup-dialog.tsx`: Speichern/Drucken setzen `kept` nicht mehr; Kommentar angepasst.
- `web/app/src/components/offsite-wizard.tsx`: `<details>` der Aufbewahrung offen bei `keepError`; `pages/admin-backup.tsx`: Passwort-Hinweis nach „Später“ (bis zum nächsten Öffnen, `role="status"`, kein Schließen), Ziel mit `wrap-anywhere`.
- `web/app/src/locales/{de,en}.json`: `system.code.structure_*` ohne Web-Terminal/Vereinsstruktur, mit Seite „Transport“; `backup.offsite.code.failed` ohne „darunter/below“; `backup.setup.discard.text` passt zum neuen Verhalten; neu `backup.offsite.passwordNote`.
- `docs/hilfe/{de,en}/backup.md`, `backup-ausser-haus.md`: Modulverwaltung/Protokoll statt Supervisor/Journal, „Später“-Satz neu, keine zitierte englische Meldung, voller Befehl mit `--replace` als Codeblock; Sperrdatei-Befehl inline (Seiten bleiben ≤ 60 Zeilen); `remote_conflict` nennt die Prüfsumme.
- `docs/backup.md`, `docs/datenschutz/{backup,pruefprotokoll}.md`: Prüfsummenvergleich mit Grenze, `key_request_failed`, Aufräumen der Anfragedateien, Netzsperre, Rückfrage bei „Später“.
- Tests: `handler_test.go` (`TestRecipientWriteFails`), `backupstatus_test.go` (`TestLogsCarryNoErrorTexts`, `TestErrKind`), `syshealth_wiring_test.go` (`TestBackupStatusBuiltOnce`), `request_unix_test.go` (`TestCleanStaleRequests`), `offsite_test.go` (`TestRemoteConflict` + gleiche Größe/anderer Inhalt, `Get`, zweiter Lauf in `TestPush` nur PROPFIND + GETs), `docs/hilfe/hilfe_test.go` (`TestWording`), `theme.test.ts`, `admin-system.test.tsx`, `admin-backup.test.tsx`, `offsite-wizard.test.tsx`, Browser-Abläufe `core/backup` (Passwort-Hinweis) und `core/system` (Warn-Token).
Prüfungen: ./scripts/check – grün (nach `pnpm install --frozen-lockfile`). `./scripts/browsercheck --core --flow core/backup` und `--flow core/system` – grün (Exit 0, je 4/4). `check-units` im debian:13-Container gegen das 2026.11.13-amd64-Paket mit der neuen Offsite-Unit (alle anderen Units identisch mit dem Worktree): verify ok, `vos-backup-offsite.service` Exposure 1.5 (≤ vos-core 1.5). Ein volles `./scripts/release` lief nicht.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `errKind` weicht bewusst von syshealth ab (`not_found` statt `unreachable` für fehlende Dateien, kein `network`; Spec-Liste). syshealth hat denselben `net.Error`-Fehlgriff (Errno → `network`); dort nicht angefasst, weil nicht im Umfang.
- Logs: auch handler.go und offsite.go in backupstatus loggen jetzt nur `kind`, nicht nur backupstatus.go.
- Der Offsite-Speichern-Weg (`backup.offsite_requested`) hat dieselbe Lücke wie zuvor der Schlüssel (Audit vor dem Schreiben, kein Folgeeintrag bei Fehler). Nicht im Umfang; Kandidat fürs Backlog.
- Vergleich der Prüfsumme: jeder Lauf macht jetzt ein GET je vollständig vorhandenem Backup (bei 14 Tagen × Module eine dreistellige Zahl kleiner Anfragen). Eine lokale `.sha256` > 1 KiB gilt als `remote_conflict` (kommt aus `vos-core backup create` nie vor).
- `<details open>` ist nur gesetzt, solange `keepError` gesetzt ist; sobald der Fehler verschwindet, klappt React den Abschnitt wieder zu.
- Passwort-Hinweis erscheint nach jedem „Später“ (auch bei „Ziel ändern“), auch wenn noch kein Passwort eingegeben war.

## Runde 2
Status: FERTIG
Commits: 51e16c0c offsite: refuse local targets in the client, not in the unit
Geändert:
- `packaging/systemd/vos-backup-offsite.service`: nur noch `IPAddressDeny=link-local multicast`, kein `localhost`, kein `IPAddressAllow` (lokaler Resolver auf 127.0.0.1/::1/127.0.0.53 geht wieder); Kommentar richtiggestellt.
- `packaging/packaging_test.go`, `packaging/check-units`: erwarten die neue Zeile, `IPAddressAllow=` ist verboten.
- `core/cmd/vos-core/offsite.go`: `offsiteClientOptions` hat in Produktion `CheckAddress: offsite.CheckPublicAddress`, also für `setup` und jeden `push` (PROPFIND, GET, PUT, DELETE, gleicher Transport/Dialer); CLI-Hinweis für `address_refused`.
- `core/internal/offsite/webdav.go`: Kommentare zu `CodeAddressRefused`/`CheckPublicAddress` (gilt jetzt für Test, Setup und Push).
- `core/internal/backupstatus/offsite.go`: Folgeeintrag `backup.offsite_request_failed` (gleicher Akteur, Ziel, Details), wenn die Anfrage nicht geschrieben wird, auch bei `ErrRequestPending` (Anfrage von vor einem Neustart).
- `web/app/src/components/offsite-wizard.tsx`, `pages/admin-backup.tsx`: `onLater(hadPassword)`; Passwort-Hinweis nur, wenn ein Passwort eingegeben war.
- `web/app/src/components/backup-setup-dialog.tsx`, Locales: Satz `backup.setup.key.next` im Schritt „Schlüssel“ (erst die Bestätigung der 4 Zeichen gilt als gesichert); `backup.setup.discard.text` nach UX-Vorschlag (de/en, kein „vernichten/destroy“).
- Doku: `docs/backup.md` (Härtung: Unit sperrt Link-Local/Multicast, Loopback offen für lokalen Resolver, Prüfung beim Verbindungsaufbau im Dienst, Hinweis LXC ohne BPF; `address_refused` gilt für Test, `setup` und jeden Lauf; Audit `offsite_request_failed`), `docs/datenschutz/backup.md` (dito), `docs/hilfe/{de,en}/backup-ausser-haus.md` (`address_refused` nicht mehr „nur beim Test im Browser“), `docs/hilfe/{de,en}/backup.md` („wegwerfen“ statt „vernichten“, „(englisch)“ beim Zitat).
- Tests: `TestOffsiteRefusesLocalTarget` (Produktionsoptionen: setup und push gegen 127.0.0.1 → `address_refused`, der Fake sieht keine Anfrage), `TestCheckPublicAddress` um IPv4-gemappte Fälle ergänzt (Tabellentest: Loopback, Link-Local, unspezifiziert, Multicast, v4/v6/gemappt abgelehnt; 10/8, 172.16/12, 192.168/16, fd00::/8, gemappt 192.168 erlaubt), `TestOffsiteRequestWriteFails`, `TestOffsiteStaleRequest` prüft den Folgeeintrag bei Pending, `offsite-wizard.test.tsx` (kein Hinweis bei „Später“ ohne Passwort), `admin-backup.test.tsx` (Satz im Schritt Schlüssel), Browser-Ablauf `core/backup` (erst „Später“ ohne Passwort ohne Hinweis, dann mit Passwort mit Hinweis).
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --core --flow core/backup` – grün (Exit 0, 4/4). `check-units` im debian:13-Container (systemd + procps wie scripts/release) gegen das 2026.11.13-amd64-Paket mit allen Units aus dem Worktree: verify ok, `vos-backup-offsite.service` Exposure 1.5 (≤ vos-core 1.5), 15 Units.
Review-Punkte:
- Orchestrator 1 (Unit nur `link-local multicast`): behoben.
- Orchestrator 2 (Prüfung beim Verbindungsaufbau im Push-Client, eigene Fehlerart): behoben über das bestehende `Dialer.Control` + `CheckPublicAddress`. Als Fehlerart dient der vorhandene Code `address_refused` statt eines neuen `target_local`: Er hat schon Statustext (de/en: „zeigt auf den Server selbst oder auf ein Netz, das nicht erlaubt ist … neu einrichten“), steht in `offsite.Codes`, Oberfläche, Hilfe und Doku; ein zweiter Code für dieselbe Ursache hätte nur Texte verdoppelt. Gilt für Get und jede andere Anfrage, weil alle über denselben Transport laufen; Namensauflösung ist nicht betroffen. Private Netze bleiben erlaubt.
- Orchestrator 3 / Security 1+2 (Doku): behoben; der Drop-in für lokale Resolver entfällt, weil Loopback nicht mehr gesperrt ist; LXC-Fall in docs/backup.md genannt.
- Security 3 / Code 4 (Folge-Audit Offsite): behoben. Abweichend vom Vorschlag „außer CodePending“ auch bei Pending, weil auch dann keine Anfrage existiert (der Fall tritt nur mit einer Anfragedatei von vor einem Neustart auf; die In-Memory-Prüfung davor schreibt gar kein Audit).
- UX 1 (Discard-Text): behoben. UX 2 (Hinweis im Schritt Schlüssel): behoben. UX 3 (Passwort-Hinweis nur mit Passwort): behoben. UX 4: „(englisch)“ ergänzt.
- Code 1 (`*net.DNSError` in errKind): nicht übernommen, kein reiner Text-/Doku-Punkt und als „akzeptabel“ markiert; backupstatus löst keine Namen auf (nur Unix-Sockets/Dateien). Code 2/3, UI 1–4: kein Handlungsbedarf laut Review.
Hinweise für Reviewer:
- `setup` im Terminal (root) lehnt jetzt ebenfalls Loopback-Ziele ab; wer bisher z. B. über einen SSH-Tunnel auf `https://127.0.0.1:…` gesichert hat, bekommt `address_refused` (Hilfe nennt: NAS im Vereinsnetz geht).
- Ohne BPF-Cgroups (unprivilegiertes LXC) greift die Unit-Sperre für Link-Local/Multicast nicht; die Prüfung im Dienst schon.
- Tests in `core/cmd/vos-core` ersetzen `offsiteClientOptions` ganz (Fake auf 127.0.0.1); nur `TestOffsiteRefusesLocalTarget` nimmt den Produktionswert.
