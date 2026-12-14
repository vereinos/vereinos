## Runde 1
Status: FERTIG
Commits: d7254df terminal: read-only vos-supervisor commands in the shell (21d)
Geändert:
- `core/internal/supervisor/backups.go` (neu): `GET /v1/backups`, liest den Ordner aus `backup.OutDir("", env.Getenv, backup.DefaultModulesDir)` per `Lstat`/`ReadDir`, nur reguläre Dateien mit `ParseFileName` → `module-<id>`, neueste zuerst, höchstens 200, ohne Pfad; fehlender Ordner = leere Liste, unlesbar/kein Verzeichnis/Symlink = `503 backups_unavailable` mit Log-Zeile ohne Pfad (nur Art des Problems).
- `core/internal/supervisor/serve.go`: Route `BackupsPath` (nur `GET`, sonst 405), Backup-Ordner einmal beim Start bestimmt.
- `core/internal/supervisor/backups_test.go` (neu): AK 1 tabellengetrieben (zwei Module, `.part`, `.sha256`, fremder Name, Kern-Backup, leere und ungültige ID, Symlink, Unterordner; 250 → 200; ohne Ordner; unlesbar/Datei/Symlink → 503; POST/DELETE → 405; falscher Host → 403) plus Verdrahtung über `serve` mit `VOS_BACKUP_DIR`.
- `core/internal/supervisor/serve_test.go`: `startServeEnv` übernimmt ein gesetztes `Getenv`; Pfad-/Methodenfälle für `/v1/backups`.
- `core/internal/modules/backups.go` (neu): `Client.Backups` (jeder Name erneut per `ParseFileName`, Art muss `module-<module>` sein, Größe vorhanden und ≥ 0, ≤ 200 Einträge, sonst `ErrInvalid` für die ganze Antwort; nur `module/file/size` werden gelesen, Zeit aus dem Namen) und Handler `GET /api/v1/modules/backups[?module=<id>]`.
- `core/internal/modules/handler.go`: Rechteprüfung von `list` als `mayRead` herausgezogen und für Backups genutzt; `Supervisor`-Interface um `Backups`.
- `core/internal/modules/backups_test.go` (neu), `handler_test.go` (Fake um `Backups`): AK 2 und 3.
- `core/internal/terminal/terminaltest/terminaltest.go`: Fake-Supervisor beantwortet `GET /v1/backups`.
- `core/cmd/vos-core/terminal_wiring_test.go`: AK 5 – `GET /api/v1/modules/backups` über `core.sock` mit Terminal-Token 200, mit Cookie 401.
- `core/cmd/vos/supervisor.go` (neu), `main.go`: `runArgv` wählt per `filepath.Base(argv[0]) == "vos-supervisor"` den eigenen Befehlssatz; `list`, `status`, `backup list`, `help`; `start`/`stop`/`backup create` und Sperrliste Exit 2 ohne Anfrage; Ausgabe über `printable`. Fehlerausgabe von `runContext` als `exitCode(err, prog, usage, stderr)` geteilt; `parseRange` für 0–1 Argumente; Satz zu `vos-supervisor` in `vos help`.
- `core/cmd/vos/supervisor_test.go` (neu): AK 4 (Tabellen, `--json` gültig, Sperrliste/`start`/`stop`/`backup create`/`--dir x list`/unbekannt → Exit 2 ohne Anfrage, Name `vos` unverändert, `humanSize`).
- `core/internal/supervisor/terminal.go`, `terminal_test.go`: Symlink `usr/bin/vos-supervisor` → `vos` im Image; Tar-Test prüft ihn.
- `core/internal/supervisor/integration_terminal_test.go`: AK 6 (`command -v vos-supervisor` = `/usr/bin/vos-supervisor`, `ls -l /usr/bin` zeigt den Symlink, `vos-supervisor install x` Exit 2, `PATH` ohne `/`, `.` oder leeren Eintrag); `command -v vos-supervisor` steht nicht mehr in der Liste der Befehle, die scheitern müssen.
- `core/internal/supervisor/integration_backup_sqlite_test.go`: AK 7 – Archiv und Vorher-Backup per Glob im `--out-dir` statt aus stdout (die Zeile „The data from before the restore is in …“ endet bei einem Ordner außerhalb der Rotation mit „. The nightly …“, nicht mit „;“).
- `docs/supervisor.md`: „Backups lesen“ unter „Schnittstelle für den Kern“, Backups-Absatz unter „Verwaltung im Kern“, Image-Tabelle, neuer Unterabschnitt „Supervisor-Befehle in der Shell“ (Positivliste, Noch-nicht-Liste, Sperrliste mit Begründung, Weg, Rechte, Datenschutz), Restrisiko „Ausbruch“ präzisiert (UID 65532 = Sub-UID, UID 0 wäre `vereinos-supervisor`, daher nie 0), „Was ein übernommener Kern tun kann“ ergänzt.
- `docs/cli.md`: Abschnitt „`vos-supervisor` im Web-Terminal“ und Hinweis in der Einleitung.

Prüfungen: ./scripts/check – grün (inkl. web, nach `pnpm install --frozen-lockfile`). Zusätzlich mit Go 1 (golang:1, glibc) und Docker des Hosts: `go test ./core/internal/supervisor -run '^(TestIntegrationBackupSQLite|TestIntegrationTerminal)$' -count=1` – beide PASS (Protokoll `WT/.cache/integration.log`). Die Tests nutzen nur eigene Ressourcen (eigene Scope-Labels/IDs, räumen Image-Tags selbst auf).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- `factory/jobs/web-terminal-048c/spec.md` (AK 3) wurde wie verlangt nicht angefasst; `core/internal/mcp` ebenfalls nicht.
- `Client.Backups` verwirft bei einem einzigen kaputten Eintrag die ganze Antwort (Spec: „sonst Fehler“), anders als `Modules`/`Catalog`, die einzelne Einträge weglassen. `created_at` des Supervisors wird ignoriert, die Zeit kommt aus dem geprüften Dateinamen.
- `status` und `list` geben den Hinweis zu `supervisor: off|unavailable` beide auf stderr aus (Spec nennt ihn nur bei `list`).
- Unbekannte Optionen vor dem Befehl (`--dir x list`) ergeben „unknown option“ mit Hilfe; nach dem Befehl die Fehlermeldung des `flag`-Pakets. Beide Exit 2, keine Anfrage.
- `vos-supervisor` erkennt den Namen exakt (`filepath.Base`), ohne `.exe`-Sonderfall.
- Ist der Backup-Ordner selbst ein Symlink, antwortet `serve` mit `503 backups_unavailable`, passend zu `backup.CheckDir`, das Symlinks ablehnt.
