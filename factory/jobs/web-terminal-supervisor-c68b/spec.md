# Web-Terminal 21d: lesende `vos-supervisor`-Befehle in der Shell

## Ziel
Admins sehen im Web-Terminal (21a–c) bisher nicht, welche Module laufen und welche Backups es gibt; dafür brauchten sie SSH. Danach gibt es in der Shell `vos-supervisor list`, `status <id>` und `backup list [<id>]`. Die Befehle laufen nur über den Kern mit den Rechten des Kontos und nie direkt zum Supervisor. Die ändernden Befehle (`start`, `stop`, `backup create`) brauchen eine frische Bestätigung, die es im Terminal noch nicht gibt. Sie kommen als 21e, siehe „Später“.

## Umfang
Grundlage: Entscheidungen 2026-11-10 im Backlog, Entwurf in `factory/jobs/web-terminal-048c/spec.md` („Später“). Keine Migration (0037 gehört MCP 29a), keine neue Abhängigkeit, `core/internal/mcp` bleibt unberührt.
- **Bestand genutzt:** `list` und `status` brauchen keinen neuen Endpunkt. `GET /api/v1/modules` (`core/internal/modules/handler.go`, Recht `core.system.read` oder `core.modules.manage`) liefert schon ID, Name, Version, Zustand, Installationszeit, URL, Anmeldung, Störung und Ressourcen. `status <id>` filtert diese Antwort in `vos`.
- **Supervisor, `serve`:** neuer fester Endpunkt `GET /v1/backups` (`core/internal/supervisor/backups.go`). Es gelten dieselben Regeln wie bei `/v1/modules`: Peer-Prüfung, Host `supervisor`, genauer Pfad, nur `GET` (sonst `405`). Der Endpunkt liest den Backup-Ordner, den auch `backup create` ohne `--out-dir` nimmt (`backup.OutDir("", env.Getenv, backup.DefaultModulesDir)`), ohne Unterordner und ohne Symlinks zu folgen (`Lstat`, nur reguläre Dateien). Er nimmt nur Namen, die `backup.ParseFileName` mit Art `module-<gültige ID>` erkennt, also keine `.part`- und keine `.sha256`-Dateien. Antwort `200 {"backups":[{"module","file","size","created_at"}]}`, sortiert vom neuesten zum ältesten, höchstens 200 Einträge, ohne Pfad. Fehlt der Ordner, ist die Liste leer. Ist er nicht lesbar, antwortet der Endpunkt `503 backups_unavailable` und schreibt eine Log-Zeile ohne Pfad. Der Endpunkt öffnet keine Datei; Größe und Zeit kommen aus `Lstat` bzw. aus dem Namen.
- **Kern:** `GET /api/v1/modules/backups[?module=<id>]` im Modul-Handler. Rechte wie bei `list`. Eine ungültige ID ergibt `400 invalid_request`. Ohne Supervisor kommt `503 supervisor_off`, bei Fehlern `503 supervisor_unavailable`. Neue Methode `Backups(ctx)` am `modules.Client`, die die Antwort prüft: Jeder Dateiname wird mit `backup.ParseFileName` erneut geprüft, Modul und Name müssen zusammenpassen, die Größe ist ≥ 0, höchstens 200 Einträge, sonst Fehler. Den Filter auf das Modul setzt der Kern. `Cache-Control: no-store`. Kein Eintrag ins Prüfprotokoll, weil der Endpunkt nur liest (wie `list`).
- **`vos` als `vos-supervisor`** (`core/cmd/vos/supervisor.go`): Ist `filepath.Base(argv[0])` gleich `vos-supervisor`, läuft ein eigener Befehlssatz mit derselben Sitzung (`session.json`) und Adresse (`--url`/`VOS_URL`) wie `vos`:
  - `list [--json]`: Tabelle `ID  VERSION  STATE`. Bei `supervisor: off|unavailable` folgt ein Hinweis auf stderr.
  - `status <id> [--json]`: Name (en, sonst de), Version, Zustand, installiert seit, URL, Anmeldung, Störung, Speicher und CPU. Ein unbekanntes Modul ergibt `module <id> is not installed` und Exit 1.
  - `backup list [<id>] [--json]`: Tabelle `MODULE  FILE  SIZE  CREATED` (UTC, Größe lesbar formatiert).
  - `help`, `-h`, `--help`.
  - `start`, `stop` und `backup create` ergeben Exit 2 mit dem Hinweis „not available in the web terminal yet; use the module overview in the browser“.
  - Gesperrt sind `install`, `update`, `remove`, `backup restore`, `backup verify`, `logs`, `serve`, `relay` und `terminal-agent`. Sie ergeben Exit 2 mit „not available in the web terminal; use the browser or SSH on the server“.
  - Jede andere Option (`--dir`, `--out-dir`, `--recipients`, …) ist ein Bedienfehler mit Exit 2.
  - Exit-Codes und Fehlermeldungen (`describe`) wie bei `vos`.
- **Image:** Das Terminal-Image bekommt den Symlink `usr/bin/vos-supervisor` → `vos` (`terminal.go`). Der Inhalts-Hash und damit der Tag ändern sich dadurch von selbst. `/vos-supervisor` (der Agent) bleibt außerhalb des `PATH`.
- **Doku:**
  - `docs/supervisor.md`:
    - im Abschnitt „Terminal“ ein neuer Unterabschnitt „Supervisor-Befehle in der Shell“ mit Positivliste, Sperrliste und Begründung, Weg und Rechten;
    - `GET /v1/backups` unter „Schnittstelle für den Kern“, `GET /api/v1/modules/backups` unter „Verwaltung im Kern“;
    - unter „Restrisiken“, „Ausbruch“ genauer: UID 65532 im Container ist am Host eine Sub-UID. UID 0 im Container wäre unter rootless Docker `vereinos-supervisor` selbst. Das Terminal läuft deshalb nie als 0.
  - `docs/cli.md`: Abschnitt zu `vos-supervisor` im Web-Terminal.
  - In `vos help` ein Satz zu `vos-supervisor` im Terminal.
- **Mitnahmen aus 048c:**
  - AK 3 in `factory/jobs/web-terminal-048c/spec.md` (Haupt-Repo, nicht in Git) heißt künftig „`wget` und `nc` scheitern ohne Netz“.
  - `TestIntegrationBackupSQLite` liest den Archivpfad aus einer geänderten Ausgabezeile. Der Test soll ihn robust ermitteln, zum Beispiel per Glob im `--out-dir`.

## Nicht im Umfang
`start`, `stop`, `backup create` (21e); Backups des Kerns (`/var/backups/vereinos/core`, gehört `vos-core`); Inhalte, Prüfsummen oder Schlüssel von Backups; Container-Logs; Knöpfe in der Modulübersicht; alte `vos-terminal`-Images aufräumen.

## Akzeptanzkriterien
1. Tabellengetriebener Test für `GET /v1/backups` mit Testordner: gültige Namen zweier Module, `.part`, `.sha256`, fremder Name, Symlink, Unterordner und ungültige ID. Nur die gültigen erscheinen, sortiert und ohne Pfad. Bei 250 Dateien kommen 200. Ohne Ordner ist die Liste leer, ein nicht lesbarer Ordner ergibt `503 backups_unavailable`. `POST` ergibt `405`, ein falscher Host `403 not_for_supervisor`.
2. Test für `modules.Client.Backups`: Ein Name, der nicht zum Modul passt, eine negative Größe, mehr als 200 Einträge und unbekannte Felder mit Pfaden (Feld `path`) werden abgewiesen bzw. nicht weitergegeben.
3. Handler-Test `GET /api/v1/modules/backups`: Ohne Sitzung kommt `401`. Ohne beide Rechte kommt `403`. Mit `core.system.read` allein und mit `core.modules.manage` allein kommt `200`. `?module=../x` ergibt `400`. Der Filter wirkt. Ohne Supervisor kommt `503 supervisor_off`, bei einem Fehler `503 supervisor_unavailable`. Es entsteht kein Eintrag im Prüfprotokoll.
4. Test (`core/cmd/vos`) mit `argv[0]` `vos-supervisor` gegen einen Testserver: `list`, `status <id>` und `backup list [<id>]` liefern die erwarteten Tabellen und mit `--json` gültiges JSON. Jeder Befehl der Sperrliste, `start`, `stop`, `backup create`, `--dir x list` und ein unbekannter Befehl ergeben Exit 2 und schicken **keine** Anfrage an den Server. Unter dem Namen `vos` bleibt alles wie bisher.
5. Über `core.sock` eines Terminals (Test in `core/internal/terminal` oder Verdrahtung) liefert `GET /api/v1/modules/backups` mit dem Terminal-Token `200`, mit Cookie `401`.
6. Der Integrationstest des Terminals (Docker) prüft zusätzlich: `command -v vos-supervisor` ergibt `/usr/bin/vos-supervisor`, `vos-supervisor install x` endet mit Exit 2, `/vos-supervisor` liegt nicht im `PATH`. Der Test-Vergleich der Image-Inhalte enthält den Symlink.
7. `TestIntegrationBackupSQLite` ist mit lokalem Go und Docker grün.
8. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Die Grenze ist der Kern, nicht `vos`. Die Positivliste in `vos` ist nur Bedienung. Der Container bekommt keinen neuen Kanal. Über `core.sock` gelten Terminal-Token, Recht und Pfadfilter aus 21b unverändert.
- `core.terminal.use` braucht es schon, um das Terminal zu öffnen; für die Abfrage selbst prüft der Kern nur `core.system.read` oder `core.modules.manage`, wie in der Oberfläche.
- Backup-Dateinamen enthalten nur die Modul-ID und eine Zeit, keine personenbezogenen Daten. Der Supervisor gibt weder Pfade noch Inhalte noch Prüfsummen heraus, und er liest keine Datei.
- Keine Logs mit Befehlszeilen (Entscheidung 2). Neue Daten werden nicht gespeichert, daher gibt es keine Löschfrist.

## Vorbild
Home Assistant: Die `ha`-CLI im Add-on „Terminal & SSH“ spricht mit Token mit der Supervisor-API und nicht mit Docker. Davon übernehmen wir den Weg über eine API mit Rechteprüfung und eine kleine, feste Befehlsliste.

## Später
- **21e – ändernde Befehle `start <id>`, `stop <id>` und `backup create <id>|--all`.** Der Supervisor bekommt neue Auftragsarten in `/v1/jobs` (`start`, `stop`, `backup` mit `module` oder `all`, `busy`, Zeitlimit). Es gibt sie bisher nur als CLI und nicht über `serve`. Der Kern bekommt `POST /api/v1/modules/{id}/start|stop` und `POST /api/v1/modules/backups`, jeweils mit `core.modules.manage` und frischer Bestätigung. Ins Protokoll kommt `module.start_requested`, `stop_requested` bzw. `backup_requested` mit `via: "terminal"`, geschrieben vor dem Aufruf.
- **Empfehlung für die frische Bestätigung im Terminal: Bestätigung je Aktion im Browser neben dem Terminal.** Ablauf:
  1. `vos-supervisor stop x` schickt die Anfrage.
  2. Der Kern legt eine offene Bestätigung an: im Speicher, höchstens eine je Terminal, 2 Minuten gültig.
  3. Über den bestehenden WebSocket schickt der Kern `{"type":"confirm","id","action","module"}`.
  4. Die Terminal-Seite zeigt einen Dialog: „Im Terminal angefordert: Modul x anhalten“, mit „Bestätigen“ und „Ablehnen“.
  5. „Bestätigen“ geht mit der Browser-Sitzung an `POST /api/v1/terminal/confirmations/{id}`. Der Endpunkt prüft Origin und die Sitzung, die das Terminal geöffnet hat, und braucht eine frische Bestätigung; sonst läuft der bestehende Reauth-Dialog mit Passkey oder TOTP.
  6. Erst dann führt der Kern **genau diese** Aktion aus. `vos` wartet per Abfrage auf das Ergebnis.

  Der Terminal-Token wird dabei nie frisch.
  
  Dagegen sprechen zwei Gründe bei einem TOTP-Code in `vos` über einen Reauth-Endpunkt auf `core.sock`:
  - Erstens machte der Code das Token für 10 Minuten für **alle** Aktionen frisch, die eine frische Bestätigung verlangen (Admin-Rollen, Sperren, KI), und zwar für jeden Prozess in der Shell. Ein eingefügtes Skript reichte dafür. Ein Code, der durch die PTY läuft, ist zudem für Prozesse der Shell lesbar.
  - Zweitens gehen Passkeys in einer PTY nicht.

  Dagegen spricht beim „Terminal für 10 Minuten frisch machen“: Das bestätigt keine bestimmte Aktion. Vorbild für die Bestätigung je Aktion sind polkit, `pkexec` und die sudo-Abfrage von Cockpit in der Oberfläche.
- Knöpfe Start/Stop/Backup in der Modulübersicht über dieselben Kern-Endpunkte.
