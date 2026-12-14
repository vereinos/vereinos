## Runde 1
Status: FERTIG
Commits: f3f0954 Set up the backup key in the web UI, show backup status
(vorher `git merge main`: Fast-forward, nur factory/backlog.md)

Geändert:
- core/internal/backup/keys.go – `GenerateKeyPair(now)`, `KeyPair.IdentityFile`, `RecipientsFile`, `ParseRecipient` (genau ein age-Empfänger pq|x25519, Fehler nennen den Schlüssel nie); `Keygen` nutzt sie, CLI unverändert; `ErrRecipientsExist`.
- core/internal/backup/install.go – `InstallRecipient`: Anfrageordner kein Symlink und Besitzer = Dienstbenutzer, Lesen/Löschen nur über `os.Root`, Anfrage regulär/kein Symlink/Besitzer/≤ 8 KiB/eine Zeile, `O_EXCL` 0644, Anfrage wird immer gelöscht (sobald der Ordner geprüft ist).
- core/internal/backup/runs.go – Laufmarker `.status/<kind>.json` (0700/0600, atomar, Code-Muster `^[a-z][a-z0-9_]{0,39}$`), `ReadRuns`, `NewestComplete` (nur mit `.sha256`).
- core/cmd/vos-core/backup.go – `backup install-recipient --request … [--recipients] [--owner vereinos]`; `create` prüft den Zielordner jetzt vorn und schreibt nach jedem Versuch den Marker (Codes no_recipients, recipients_unreadable, locked, interrupted, failed).
- core/internal/supervisor/backup.go, backups.go – Marker je Modul (einzeln und `--all`, Code = Job-Code); `GET /v1/backups` mit `checksum` je Backup und `last_runs`.
- core/internal/modules/backups.go – `Client.BackupOverview` prüft `last_runs` (ID, result, Code-Muster, Zeit, max. einer je Modul, ≤ 200), sonst ganze Antwort `ErrInvalid` → 503.
- core/internal/backupstatus/ (neu) – `Source.Report(ctx)` (ok|warning|off|unknown, Parts, 48 h, Schonfrist, Supervisor weg → unknown mit Kern-Teil), `Report.Summary()`; Handler `GET /api/v1/system/backup`, `POST …/keygen`, `POST …/recipient` (frisch, Audit `backup.key_requested`, Anfrage `<data_dir>/backup-key/request.txt` 0600).
- core/cmd/vos-core/backup_wiring.go, main.go – Verdrahtung (Kernordner `VOS_BACKUP_DIR`, sonst Standard).
- core/internal/auth/desktop_view.go, web/app/src/lib/desktop-only.ts – Bereich `backup`.
- packaging/systemd/vos-backup-key.{path,service} (neu), build-deb, postinst/prerm/postrm, check-units, packaging_test.go – Units nach Muster `vos-core-upgrade.path`, Service root, oneshot, ohne Netz, `ProtectSystem=strict`, nur `/etc/vereinos` und Anfrageordner schreibbar, `CapabilityBoundingSet=CAP_DAC_OVERRIDE` (Exposure offline 0.9 < vos-core 1.5).
- web/app: lib/backup.ts, pages/admin-backup.tsx, components/backup-setup-dialog.tsx (4 Schritte, Identität nur im Komponentenzustand, Datei/Druckansicht, letzte 4 Zeichen, Eintragen mit Reauth, 30-s-Warten), admin-home.tsx (Erinnerungskarte bei `off`, „Jetzt nicht“ per localStorage), destinations.ts (Kachel), app.tsx (Route), index.css (Druckansicht nur Schlüsselblatt), Locales de/en, Tests.
- web/e2e/flows/core/backup.spec.ts – Ablauf `core/backup` (echter keygen, Eintragen gespielt).
- Doku: docs/backup.md (Einrichten in der Verwaltung, Status, Laufmarker, Restrisiko), supervisor-schnittstelle.md, nur-am-computer.md, datenschutz/backup.md, datenschutz/pruefprotokoll.md, installation.md, browserpruefung.md, hilfe/{de,en}/backup.md und am-computer.md.

Prüfungen:
- Go (gofmt, vet, alle Tests inkl. packaging), Modul-Manifeste, `pnpm -r typecheck`, `pnpm --filter @vereinos/e2e unit` (59/59, skipped 0): grün.
- `./scripts/browsercheck --core --flow core/backup`: grün, 4/4 Darstellungen, Exit 0 (.cache/browsercheck/20261119T142548Z).
- `./scripts/check` gesamt: rot, aber nur durch 5-s-Timeouts von vitest bei Load 130–180 (parallele Fabrik-Jobs), wechselnd in unberührten Paketen (web/chat `mute.test.tsx` bzw. `files.test.tsx`, `pnpm -r` bricht dort ab). Jede betroffene Datei einzeln grün (chat files 34/34, mute 9/9; app export-access, admin-group, admin-modules, roles-editor, admin-modules-update 54+/alle grün; admin-backup 12/12). Bitte bei normaler Last einmal `./scripts/check` wiederholen.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Adapter für K2** (BackupSource{Configured, LastSuccess, LastFailure, FailureCode}): `src, _ := newBackupStatus(c)` (core/cmd/vos-core/backup_wiring.go), dann
  `s := src.Report(ctx).Summary()` → `Configured: s.Configured, LastSuccess: s.LastSuccess, LastFailure: s.LastFailure, FailureCode: s.FailureCode`. `LastSuccess` ist das neueste vollständige Backup des Teils, dessen neuestes am ältesten ist (Null, solange ein Teil keins hat); `LastFailure/FailureCode` der jüngste fehlgeschlagene Lauf eines Teils. `Source` ist zustandslos, ein zweites Exemplar ist unbedenklich.
- Identität: nur in der keygen-Antwort (`no-store`) und im React-State; Tests prüfen Datenverzeichnis/Schlüsselordner unverändert, Log ohne Schlüssel, kein Audit-Eintrag, kein Storage-Eintrag. Abbruch vor „Eintragen“ sendet nichts (vitest).
- Keygen ist ohne frische Bestätigung erlaubt (Spec: Frische nur beim Eintragen), aber nie aus dem Web-Terminal (`403 not_in_terminal`); recipient aus dem Terminal → `reauth_required`.
- Audit vor dem Schreiben der Anfrage; scheitert das Audit, wird nichts geschrieben (Test).
- `install-recipient` löscht die Anfrage nicht, wenn schon der Anfrageordner abgelehnt wird (Symlink/fremder Besitzer): Löschen durch einen fremden Ordner wäre der eigentliche Angriff. Bewusste Abweichung von „löscht die Anfrage immer“, dokumentiert in docs/backup.md.
- Existierende Empfängerdatei → Exit 2 (Anfrage verweigert), Datei bytegleich.
- Laufmarker: kein Marker bei `--all` mit falscher Empfängerdatei (vor dem ersten Modul), bei übersprungenen Modulen und bei ExecCondition-Skip; dokumentiert. SQLite-Module erscheinen im Status erst mit erstem Backup/Marker (der Supervisor meldet `database` nur für postgres).
- Antwort von `POST …/recipient` ist `202 {}` (JSON, weil `apiCall` leere 202 nicht annimmt).
- Kein Kern-Migration, keine neue Abhängigkeit.
- Akzeptanzkriterium 4 (Ablauf auf der VM: Assistent → `systemctl start vos-core-backup` → `verify --identity`) ist hier nicht ausführbar; nach dem Merge auf der VM prüfen.

## Runde 2
Status: FERTIG
Commits: a19009c Merge branch 'main' into factory/kern-backup-ab-werk-af0c; 03ce139 Backup assistant: Later on every step, clearer install errors
Geändert:
- web/app/src/components/backup-setup-dialog.tsx – „Später“ (`data-backup-later`) in Schritt 2 (vor und nach dem Erzeugen), 3 und 4 (gesperrt nur während des Wartens); Rückfrage „Identität verwerfen?“ (Verwerfen und schließen / Zurück zur Identität) bei Später oder Escape, solange eine Identität weder gespeichert, gedruckt noch per 4 Zeichen bestätigt ist; Fehler als Code (`keyExists|invalid|timeout|failed`, `data-backup-problem`): Terminal-Befehl nur bei `timeout`, dort mit „Nur diese neue gilt dann …“ und HelpLink `/hilfe/backup#schluessel`; `invalid` → „Neu beginnen“ (neues Paar), `keyExists`/`timeout` → „Seite neu laden“ (schließt und lädt den Stand), `failed` → erneut „Eintragen“; `role="alert"` an der Warnung entfernt (doppelte Ansage); Druckblatt mit „Server: <host>“.
- web/app/src/lib/backup.ts – `identityFile`/`downloadIdentity` mit optionalem Kommentar `# server: <host>`.
- web/app/src/pages/admin-backup.tsx – Statusicon `text-error` bei off/warning; Hilfelink „Wo das Protokoll des Servers steht“ (#stand) bei Fehlern ohne eigenen Grund.
- locales de/en – neue Texte (Rückfrage, Neu beginnen, Seite neu laden, Timeout in kurzen Sätzen, Server auf dem Blatt); „Supervisor“ → „Die Module lassen sich gerade nicht abfragen“, „Journal“ → „Protokoll des Servers“; Startseitenkarte ohne „fünf Minuten“, dafür „geht nur am Computer“.
- core/internal/backup/install.go – `defer root.Remove` erst nach `root.Stat(".")`, zusätzlich `os.SameFile` mit dem per Lstat geprüften Ordner; `openRequestDir` als Test-Naht.
- core/internal/backup/install_unix_test.go – `TestInstallRecipientDirSwapped`: Ordner zwischen Prüfung und Öffnen getauscht → ErrUsage, nichts gelöscht, nichts geschrieben (schlägt mit dem alten Code fehl).
- web/app/src/pages/admin-backup.test.tsx – Tests: Later in Schritt 2/3, Rückfrage per Escape und Später, Später nach Speichern schließt sofort, je Fehler (failed/invalid/keyExists) Knopf und kein Befehl, Timeout mit Befehl+Hilfe (Fake-Timer), Server auf Blatt und in Datei.
- web/e2e/flows/core/backup.spec.ts – Bildschirmstand „Rückfrage vor dem Verwerfen“, neuer Ablauf „Server übernimmt den Schlüssel nicht“ (page.clock, 31 s vorgespult).
- docs/hilfe/{de,en}/backup.md – Später/Jetzt nicht (nur dieser Browser), Karte am Handy, Timeout-Weg mit „nur die neue Identität gilt“ (innerhalb der 60-Zeilen-Grenze); docs/backup.md – Rückfrage, Fehlerknöpfe, Server auf Blatt/Datei, Löschen nur bei gleichem Ordner.
Prüfungen: ./scripts/check – grün (2. Lauf; 1. Lauf rot nur durch vitest-Timeout in unberührtem web/chat sse.test.tsx bei Load ~115), `# skipped 0`. `./scripts/browsercheck --core --flow core/backup` – grün, 4/4, 12 Tests, Exit 0 (.cache/browsercheck/20261119T145323Z).
Review-Punkte:
- UI 1 (mittel, Später in Schritt 2–4): behoben, mit Rückfrage.
- UI 2 (niedrig, doppeltes role=alert): behoben (role entfernt, Fokus auf Überschrift bleibt).
- UI 3 (niedrig, Icon-Farbe): behoben.
- UI 4 (niedrig, Canvas im Druck): kein Handlungsbedarf laut Review.
- UX 1 (mittel, Befehl nur bei Timeout): behoben; key_exists → „Seite neu laden“, failed → erneut „Eintragen“.
- UX 2 (mittel, Timeout-Text): behoben, kurze Sätze, „Datei und Ausdruck vernichten“, Link #schluessel.
- UX 3 (mittel, Neu beginnen): behoben.
- UX 4 (niedrig, Jargon): behoben, plus Hilfelink #stand.
- UX 5 (niedrig, Rückfrage beim Schließen): behoben (gleiche Rückfrage wie Später).
- UX 6/7 (niedrig, Hilfe Später/Jetzt nicht, Kartentext): behoben.
- UX 8 (niedrig, Server auf dem Blatt): behoben über `window.location.host` (Blatt und Datei-Kommentar).
- Security 1 (niedrig, defer Remove): behoben, mit SameFile-Prüfung und Test.
- Code 1–4 (niedrig): keine Änderung nötig; AK 4 (VM) weiter nach Merge prüfen.
Hinweise für Reviewer:
- „Bestätigt“ (4 Zeichen richtig) zählt als gesichert: danach schließt Später ohne Rückfrage.
- Die Rückfrage ersetzt den Inhalt desselben `<dialog>` (kein verschachtelter Dialog); Escape in der Rückfrage führt zurück zur Identität.
- „Seite neu laden“ ruft onDone (Dialog zu, Stand neu laden), kein voller Seiten-Reload.
