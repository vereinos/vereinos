# Build backup-restore-14ef

## Runde 1 (Etappe a)
Status: FERTIG (Etappe a)
Commits:
- 10602a345 Restore a core backup from the browser: core and vos-upgrade
- cbed757c3 Add vos-core-restore path and service units

Geändert:
- `core/internal/backuprestore/` (neu): `backuprestore.go` Manager (Sitzung, Upload, Prüfen im Hintergrund, Apply, Beobachten von request.json, Ingest von result.json, Aufräumen, Purge `before-restore-*`), `status.go` GET-Antwort und Liste der Kern-Backups, `http.go` API unter `/api/v1/system/backup/restore`, `preview.go` Vorschau und wer anmelden kann, `identity.go` Typ für die Identität (`[redacted]` in String/GoString/Format/LogValue/JSON), `extract.go` Entpacken und Kopie prüfen (aus `vos-core backup` hierher verschoben, CLI nutzt es weiter), `freespace_*.go` freier Platz.
- `core/internal/restoreproto/` (neu): gemeinsames Protokoll Kern ↔ vos-upgrade restore (Pfade, Request/State/Result/Staged/Before, Codes, ID-/Konto-Prüfung).
- `core/cmd/vos-core/backuprestore_wiring.go` (neu): Manager mit Backup-Verzeichnis, core.key, `restore_upload_max_mb`, busy = Kern-Update oder laufender Supervisor-Auftrag; Purge-Job.
- `core/cmd/vos-core/restore_staged.go` (neu): `vos-core backup restore-staged --id [--account] [--rollback]`.
- `core/cmd/vos-core/main.go`: Manager bauen, Start (Aufräumen, Ingest), Run (Leerlauf), API einhängen, Purge-Job, Usage.
- `core/cmd/vos-core/backup.go`: nutzt `backuprestore.Extract/CheckCoreCopy`, Unterbefehl `restore-staged`, `moveInto` als gemeinsamer Helfer.
- `core/cmd/vos-core/stand_wiring.go`: neuer Konfigschlüssel im Stand.
- `core/cmd/vos-upgrade/restore.go` (neu), `main.go` (Unterbefehl `restore`, `forRestore`), `run.go` (Health-Prüfung `startHealthy` und `runLogged` für beide Abläufe nutzbar), `sys_*.go` (`dirBelow`).
- `core/internal/config/`: `restore_upload_max_mb` / `VOS_RESTORE_UPLOAD_MAX_MB` (1–4096, Standard 4096).
- `packaging/systemd/vos-core-restore.{path,service}` (neu), `tmpfiles.conf` (`/var/lib/vos-core-restore`, `f /run/vos-core-upgrade.lock`), `build-deb`, `maintscripts/{postinst,prerm,postrm}`, `check-units` (17 Units, Sandbox-Zeilen, Exposure ≤ vos-core + 0,4), `packaging_test.go`.
- `docs/architektur.md`: Ausnahme Identität im Arbeitsspeicher mit Begründung und Restrisiko (Abschnitt 9), Hinweis in Abschnitt 2 und 8. `docs/konfiguration.md`: neue Zeile. `docs/installation.md`: Dienst `vos-core-restore` und Zeile in der Bewertungstabelle (vorgezogen aus Etappe c, weil die Unit hier entsteht).
- Tests: `backuprestore_test.go`, `restore_staged_test.go`, `vos-upgrade/restore_test.go`, `config/restore_test.go`, Anpassungen in `edit_test.go`, `run_test.go`, `packaging_test.go`.

Prüfungen: `./scripts/check` – grün (gofmt, vet, alle Go-Tests, Paket-Tests, shellcheck; web übersprungen, pnpm fehlt lokal). `systemd-analyze security --offline=true` lokal (systemd 255): vos-core.service 1,5, vos-core-restore.service 1,6, vos-core-upgrade.service 6,3. `systemd-analyze verify` der neuen Units ohne Befund außer „vos-upgrade nicht installiert“ (erwartet außerhalb des Pakets). `check-units` selbst läuft nur in `scripts/release` (Debian-13-Container) und wurde nicht ausgeführt.

### Ergebnistabelle (Abnahmekriterien Etappe a)

| # | Kriterium | Test | Ergebnis |
| --- | --- | --- | --- |
| 1 | Upload: leer/zu groß/kein Platz/abgebrochen → Code, nichts bleibt; 411 ohne Content-Length; Datei 0600, Ordner 0700; zweite Sitzung 409 | `TestUpload`, `TestHTTP/upload` | grün |
| 1 | Name `../x`, Symlink, fremder Pfad, Modul-Backup, absoluter Pfad → `invalid_name` (400); Liste nur reguläre Kern-Backups mit `.sha256`-Kennzeichen | `TestLocalNames`, `TestHTTP/prepare` | grün |
| 2 | Prepare: falsche Identität (`no_identity_match`, Upload bleibt), ungültige (`invalid_identity`), Modul-Backup (`not_core`), Schema zu neu, abgeschnitten, Prüfsumme `.sha256` falsch, Tar mit `../`, absolutem Pfad, Symlink, unbekanntem Eintrag, ohne echte DB → `corrupt`; Staging gelöscht, data_dir unverändert | `TestPrepareRefuses`, `TestPrepareLocal` | grün |
| 2 | Identität in keinem Log (erfasster slog) und keiner Datei; Upload nach dem Entpacken gelöscht; Body > 8 KiB → 413 | `assertNoSecret` in allen Prepare-Tests, `TestIdentityRedacted`, `TestPrepareUpload`, `TestHTTP/prepare` | grün |
| 3 | Vorschau: Zahlen, Vereinsname, Versionen, `same_installation`, `you_exist` je Konto, `can_sign_in`; niemand mit Passkey → `nobody_can_sign_in` (422); andere Installation auf frischem Kern → Vereinsname tippen (`club_name_mismatch`), auf benutztem Kern → `other_installation` | `TestPrepareLocal`, `TestPreviewInstallations` | grün |
| 4 | DELETE löscht Ordner; Leerlauf 60 min; Start räumt auf, aber nicht bei inflight/state/request | `TestUpload`, `TestSweepAndStartKeepRestore`, `TestIngest` | grün |
| 5 | Apply: fehlendes Recht 403, nicht frisch `reauth_required`, Web-Terminal `not_in_terminal`, busy 409; Audit vor request.json (und kein request.json, wenn Audit scheitert); request.json `{v,id,account}` 0600; nach Frist `not_taken` + `backup.restore_result`, Sitzung wieder `ready`; übernommen → `running` | `TestHTTP/apply`, `TestApplyTaken` | grün |
| 6 | vos-upgrade restore: restored (mit/ohne Empfänger), refused/backup_failed, restore-staged scheitert → rolled_back, Health scheitert / kein started.json → rolled_back, inflight nach Neustart → rolled_back/interrupted, Rollback scheitert → rollback_failed (Kern bleibt aus, Befehle im Log), schlechter Request (8 Fälle) → refused/bad_request | `TestRestoreFlows`, `TestRestoreInterrupted`, `TestRestoreBadRequest`, `TestRestoreNothingToDo` | grün |
| 7 | restore-staged: Daten ersetzt, `before-restore-<zeit>/` 0700, Sitzungen und Tokens leer, Löschungen seit dem Backup neu eingereiht, Audit `backup.restore` mit `via: browser`; `--rollback` byte-gleich zurück, auch nach halbem Tausch; falsches before.json abgelehnt | `TestRestoreStaged`, `TestRestoreStagedRollbackHalfway` | grün |
| 7 | result.json einmal je ID als `backup.restore_result`, Log in GET | `TestIngest` | grün |
| 8 | Purge `before-restore-*` nach 7 Tagen, nicht während eines Restores | `TestPurgeBeforeRestore` | grün |
| – | Units: Pfade, Sandbox, tmpfiles, Maintainer-Skripte, 17 Units | `TestRestoreUnits`, `TestUnitsInPackage`, `TestUpgradeServiceOnlyOnRemove` | grün |

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Keine Migration.** Sitzungen leben nur im Speicher; ein Neustart des Kerns beendet sie (Ordner geht beim nächsten Start, außer ein Restore läuft).
- **Identität:** `Identity` ist ein eigener Typ; der Handler leert den JSON-Body nach dem Dekodieren (`clear`), `Prepare` ruft `Forget`, die `age.Identity`-Liste wird nach dem Entpacken geleert. Go-Strings lassen sich nicht sicher überschreiben; das steht als Restrisiko in `docs/architektur.md`.
- **Upload-Zeitlimits:** global bleiben ReadTimeout/WriteTimeout 30 s; `stallReader` schiebt Read- und Write-Deadline vor jedem Read um 5 min (bzw. +1 min) weiter, d. h. nur ein Upload ohne Fortschritt bricht ab.
- **Lokales Backup** ist nicht durch `restore_upload_max_mb` begrenzt (nur Platzprüfung 2× Größe + 256 MiB); die Grenze gilt dem Upload. So steht es auch in `docs/konfiguration.md`.
- **Busy:** Kern-Update (Status-Fehler zählt als busy) oder laufender Supervisor-Auftrag; ein nicht antwortender Supervisor gilt als nicht busy, damit eine Wiederherstellung nach Totalausfall möglich bleibt (gelogged).
- **Sign-in-Tabellen:** `sessions` (inkl. Gerätesitzungen, Spalte `remember`), `oidc_tokens`, `mcp_tokens`, `recovery_tokens`. Passkeys und TOTP bleiben.
- **Rollback-Fix:** Beim Lesen der Löschungen aus der alten `core.db` entstehen im before-Ordner `-wal`/`-shm`; `--rollback` holt nur zurück, was in `before.json` als vorhanden stand, und löscht den Rest.
- **vos-core-restore.service** ist nur offline geprüft (systemd 255, Exposure 1,6). Nicht auf einem echten Debian 13 geprüft: ob `runuser` unter `NoNewPrivileges=yes`, `CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_SETUID CAP_SETGID` und `SystemCallFilter=@system-service` sauber zu `vereinos` wechselt (PAM: pam_rootok, pam_limits, pam_unix). `docs/installation.md` sagt für `vos-core-upgrade`, `runuser` vertrage `NoNewPrivileges=` nicht – das betrifft dort vor allem die Maintainer-Skripte; für runuser als root sollte es gehen, muss aber in Etappe c (oder vom Maintainer auf einem Testserver) bestätigt werden. Notfalls `NoNewPrivileges=` entfernen und `check-units`/Test anpassen.
- Der Wert 1,6 in `docs/installation.md` ist mit systemd 255 gemessen, die Tabelle nennt 257; `check-units` prüft beim Release mit 257.
- `restore-staged`-Ausgabe (stderr: Pfade, Fehlermeldungen) landet im Log von vos-upgrade, das die Oberfläche zeigt; Personendaten enthält sie nicht.

### Offene Punkte für Etappe b (Oberfläche)
- Abschnitt „Wiederherstellen“ auf `admin-backup.tsx`, Assistent `backup-restore-dialog.tsx`, `lib/backup-restore.ts`, Texte de/en (inkl. „Später“/„Jetzt nicht“).
- API: `GET/DELETE /api/v1/system/backup/restore`, `POST …/upload` (roher Body, Content-Length), `POST …/prepare` `{source, name?, identity}` → 202 `{id}`, dann GET pollen (`session.state`: uploading, uploaded, preparing, ready, failed, requested, running; `session.code`; `progress.done/total`; `preview`), `POST …/apply` `{id, club_name?}` → 202; danach startet der Kern neu, die Oberfläche muss die Abmeldung (alle Sitzungen gelöscht) und anschließend `result` (outcome, code, step, log) zeigen.
- Fehlercodes für Texte: `busy`, `no_space`, `too_large`, `length_required`, `incomplete`, `invalid_name`, `invalid_identity`, `invalid_request`, `no_identity_match`, `corrupt`, `not_core`, `schema_too_new`, `other_installation`, `nobody_can_sign_in`, `club_name_mismatch`, `not_ready`, `not_found`, `reauth_required`, `not_in_terminal`, `not_taken`; Ergebnis-Codes `bad_request`, `backup_failed`, `core_failed`, `restore_failed`, `health_timeout`, `interrupted`, `request_failed`, `rollback_stop|restore|start`.
- `available: false` (kein vos-upgrade, z. B. Entwicklung) sollte die Oberfläche vor dem Bestätigen anzeigen.

### Offene Punkte für Etappe c (E2E und Doku)
- Browserprüfung `--core`; `docs/backup.md` (Abschnitt „Im Browser“, Datenschutz, Units), `docs/datenschutz/backup.md`, Hilfe `backup-wiederherstellen.md` (de, en). `docs/installation.md` hat Dienst und Tabellenzeile schon; Wert mit systemd 257 nachmessen.
- Echte Probe von `vos-core-restore.service` auf Debian 13 (runuser in der Sandbox, siehe oben), `check-units` im Release-Lauf.

Status: FERTIG (Etappe a)

## Runde 2 (Etappe a)
Status: FERTIG (Etappe a)
Commits: 325b5031b Address review of the core restore (round 2)

Geändert:
- `core/internal/backuprestore/preview.go`: `ClubNameRequired` nur, wenn das fremde Backup einen Vereinsnamen hat; `coreInUse` als gemeinsame Zählung.
- `core/internal/backuprestore/backuprestore.go`: `Apply` setzt `requested` unter der Sperre und schreibt Audit und Datei ohne sie (`submit`), prüft bei fremdem Backup die Zählung erneut; `Run` tickt alle 10 s (Ingest + Aufräumen); `Ingest` merkt sich Änderungszeit und Größe von result.json und fragt das Prüfprotokoll nur bei einer neuen Datei ab.
- `core/internal/backuprestore/status.go`: GET ohne Ingest und ohne Aufräumen, nur Datei- und Speicherzugriffe.
- `core/cmd/vos-core/backup.go`, `update.go`, `restore_staged.go`: `queueReplays` bekommt den Akteur; restore-staged nutzt das auslösende Konto, CLI und Update weiter `cli`. `signInTables` um `oidc_codes` und `mcp_codes` ergänzt. Neu `checkRestorePhase`.
- `core/cmd/vos-core/main.go`: vos-core startet nicht (Exit 2 mit Hinweis), solange `inflight` existiert und `state.json` fehlt, unlesbar ist oder die Phase `restoring`/`rolling_back` hat.
- `core/cmd/vos-upgrade/restore.go`: `state.json` (Phase `checking`) vor dem Löschen von request.json; bis 5 min auf die Sperre warten, danach `refused/busy` und request.json weg; unlesbares state.json → ID aus dem einzigen `before.json`, sonst Befehle von Hand auf stderr; nach `--rollback` Phase `starting` vor dem Start (sonst verweigerte der Kern nach S4 den Start); `byHand` nutzt den gemeinsamen Text `rollbackByHand`.
- `core/internal/restoreproto`: Code `busy`.
- `packaging/build-deb`: Kommentar gekürzt und korrigiert.
- Tests: `TestPreviewInstallations` (ohne Vereinsnamen, Kern inzwischen benutzt), `TestStatusReadsOnly`, `TestRestoreStaged` (Akteur der Löschungen), `TestCheckRestorePhase`, `TestRestoreLocked`, `TestRestoreInterruptedWithoutState`, in `TestRestoreFlows` Reihenfolge state.json/request.json und keine Kernstarts in den gesperrten Phasen.

Prüfungen: `./scripts/check` – grün (web übersprungen, pnpm fehlt lokal). `go test -race` mit cgo im lokal vorhandenen Image `golang:1` (Go 1.27.3): `core/internal/backuprestore`, `core/cmd/vos-upgrade` und in `core/cmd/vos-core` die Tests `RestoreStaged|CheckRestorePhase` – alle grün, keine Races.

Review-Punkte:
- Code 1 (mittel, Backup ohne Vereinsnamen): behoben. Hat das fremde Backup keinen Namen, entfällt das Abtippen. Es bleibt die frische Bestätigung, und nach S1 muss der Kern beim Apply noch unbenutzt sein. Eine zusätzliche Ersatz-Bestätigung habe ich nicht eingebaut: Auf einem frischen Kern geht nichts verloren, und die Oberfläche (Etappe b) zeigt die Vorschau ohnehin vor dem Bestätigen.
- Code 2 (mittel, GET mit Nebenwirkungen): behoben (siehe oben). Ein Ergebnis ohne Neustart des Kerns (z. B. `backup_failed`) erscheint im GET sofort, weil `result` direkt aus der Datei kommt. Ins Prüfprotokoll geht es spätestens nach 10 s.
- Code 3 (Akteur beim Replay): behoben.
- Code 4 (errLocked): behoben. Warten bis 5 min, dann `refused/busy`; ein unterbrochener Restore wird nie verworfen, sondern endet mit Exit 1 und Hinweis.
- Code 5 (unlesbares state.json): behoben. Rückweg mit der ID aus `before.json`, sonst Befehle.
- Code 6 (Sperre während Append): behoben.
- Code 7 (Kommentar build-deb): behoben.
- Code 8 (`-race`): ausgeführt, grün.
- Security 1 (Zählung im Apply): behoben. Ein inzwischen benutzter Kern ergibt `other_installation`, die Sitzung wird `failed` und das Staging gelöscht, ohne Prüfprotokolleintrag.
- Security 2 (`oidc_codes`, `mcp_codes`): behoben. Einladungen, Gastlinks und Sperren seit dem Backup gehören in Etappe c in Hilfe und Vorschau-Text (siehe offene Punkte).
- Security 3 (setPhase vor removeBelow): behoben, mit Test.
- Security 4 (Start im Einrichtungsmodus): behoben, mit Test. Auch ohne lesbares state.json verweigert der Kern bei `inflight` den Start. vos-upgrade setzt die Phasen so, dass seine eigenen Starts (Gesundheitsprüfung, nach Rückweg, `startAgain` vor `inflight`) erlaubt bleiben.

Hinweise für Reviewer:
- S4 und vos-upgrade hängen zusammen: `rollback()` setzt jetzt `starting` vor `startAndCheck`. Ein Abbruch genau dort führt beim nächsten Lauf zu `interrupted` mit Schritt `start` und einem zweiten Rückweg. Der ist idempotent, denn ohne `before.json` passiert nichts.
- Lässt die Administration `inflight` nach einem fehlgeschlagenen Rückweg von Hand stehen, startet vos-core nicht. `rollback_failed` entfernt `inflight` selbst, die Befehle stehen im Log.
- `vos-core.service` braucht Lesezugriff auf `/var/lib/vos-core-restore` (0750 root:vereinos). Das gilt wie für `/var/lib/vos-core-upgrade`, die Unit habe ich nicht geändert.
- Weiter offen aus Runde 1: echte Probe von `runuser` unter `NoNewPrivileges=yes` auf Debian 13 und `check-units` im Release-Lauf.

Offene Punkte für Etappe c (neu): In Hilfe und Vorschau sagen, dass alles seit dem Backup ersetzt wird, auch Sperren von Zugängen, widerrufene Einladungen und Gastlinks. Fehlercode `busy` als Ergebnis von vos-upgrade erklären.

Status: FERTIG (Etappe a)
